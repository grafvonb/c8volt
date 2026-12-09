// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/grafvonb/c8volt/config"
	"github.com/grafvonb/c8volt/embedded"
	"github.com/grafvonb/c8volt/internal/services/auth/authenticator"
	"github.com/grafvonb/c8volt/internal/services/httpc"
	"github.com/grafvonb/c8volt/testx"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

// TestOperationalErrorLocalEmbed proves both local commands ignore malformed
// remote sources and preserve output/bytes without constructing remote services.
func TestOperationalErrorLocalEmbed(t *testing.T) {
	isolateRequestRateEnvironment(t)
	for _, source := range []string{"missing", "cookie", "oauth2", "base", "selected", "inactive", "env"} {
		for _, operation := range []string{"list", "export"} {
			t.Run(source+"/"+operation, func(t *testing.T) {
				content := "app: {camunda_version: '8.8'}\n"
				remote := "auth: {mode: broken}\nhttp: {request_rate: broken, timeout: [], retry_max: broken}\napp: {process_instance_page_size: broken, backoff: {max_retries: broken}}\napis: {camunda_api: {base_url: ':invalid'}}\n"
				switch source {
				case "cookie":
					content += "auth: {mode: cookie, cookie: {base_url: 'https://local-embed-auth.invalid', username: local-secret-user, password: local-secret-password}}\napis: {camunda_api: {base_url: 'https://local-embed-gateway.invalid'}}\n"
				case "oauth2":
					content += "auth: {mode: oauth2, oauth2: {token_url: 'https://local-embed-auth.invalid/token', client_id: local-secret-user, client_secret: local-secret-password}}\napis: {camunda_api: {base_url: 'https://local-embed-gateway.invalid'}}\n"
				case "base":
					content = remote
				case "selected", "inactive":
					content += "profiles:\n  dev:\n    " + strings.ReplaceAll(strings.TrimSpace(remote), "\n", "\n    ") + "\n"
					if source == "selected" {
						content += "active_profile: dev\n"
					}
				case "env":
					for _, key := range []string{"C8VOLT_HTTP_REQUEST_RATE", "C8VOLT_APP_BACKOFF_MAX_RETRIES", "C8VOLT_APP_PROCESS_INSTANCE_PAGE_SIZE"} {
						t.Setenv(key, "broken")
					}
				}
				outDir := t.TempDir()
				args := []string{"embed", operation}
				if operation == "export" {
					args = append(args, "--all", "--out", outDir)
				}
				stdout, stderr, logs := runLocalEmbedInvocation(t, content+"log: {format: plain}\n", args, "logger", 0)
				require.Empty(t, stderr)
				require.NotContains(t, stdout+logs, "local-secret")
				require.NotContains(t, stdout+logs, ".invalid")
				prefix := "C88_"
				if source == "base" {
					prefix = "C89_"
				}
				files, err := embedded.List()
				require.NoError(t, err)
				var expected []string
				for _, file := range files {
					if strings.HasPrefix(filepath.Base(file), prefix) {
						expected = append(expected, filepath.Base(file))
						if operation == "export" {
							want, err := fs.ReadFile(embedded.FS, file)
							require.NoError(t, err)
							got, err := os.ReadFile(filepath.Join(outDir, file))
							require.NoError(t, err)
							require.Equal(t, want, got)
						}
					}
				}
				if operation == "list" {
					require.Equal(t, strings.Join(expected, "\n")+"\n", stdout)
					require.Empty(t, logs)
				} else {
					require.Empty(t, stdout)
					require.Equal(t, [][2]string{{"INFO", fmt.Sprintf("exported %d embedded resource(s) to %q", len(expected), outDir)}}, localEmbedDiagnosticRecords(t, logs, "plain"))
				}
			})
		}
	}
}

// runLocalEmbedInvocation captures results, stderr, and a distinct logger sink;
// persisted markers survive command exits and catch any attempted remote work.
func runLocalEmbedInvocation(t *testing.T, content string, args []string, route string, exit int) (string, string, string) {
	t.Helper()
	cfg := writeRawTestConfig(t, content)
	capture, requests := filepath.Join(t.TempDir(), "log"), filepath.Join(t.TempDir(), "requests")
	stdout, stderr := runCommandErrorEnvelopeSubprocess(t, "TestLocalEmbedInvocationHelper", "", map[string]string{
		"C8VOLT_TEST_CONFIG": cfg, "C8VOLT_TEST_COMMAND_ARGS": marshalRootArgsForEnv(t, args), "C8VOLT_TEST_LOCAL_ROUTE": route,
		"C8VOLT_TEST_LOCAL_LOG": capture, "C8VOLT_TEST_LOCAL_REQUESTS": requests,
	}, "", exit)
	attempted, err := os.ReadFile(requests)
	require.NoError(t, err)
	require.Empty(t, attempted, "local commands must never dispatch HTTP")
	logs := stderr
	if route != "process" {
		data, err := os.ReadFile(capture)
		require.NoError(t, err)
		logs = string(data)
	} else {
		stderr = ""
	}
	return stdout, stderr, logs
}

// localEmbedRejectingTransport never delegates network access, even if bootstrap regresses.
type localEmbedRejectingTransport struct{ requests string }

// RoundTrip persists every attempted request before returning a fixture error.
func (r localEmbedRejectingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	_ = os.WriteFile(r.requests, []byte("unexpected remote request"), 0600)
	return nil, fmt.Errorf("local embed must not issue remote requests")
}

// TestLocalEmbedInvocationHelper exercises the real bootstrap/runner/exit path
// with a child-owned transport and independent command/logger destinations.
func TestLocalEmbedInvocationHelper(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	require.Equal(t, "TestLocalEmbedInvocationHelper", os.Getenv(testx.CmdSubprocessNameEnv))
	requests := os.Getenv("C8VOLT_TEST_LOCAL_REQUESTS")
	require.NoError(t, os.WriteFile(requests, nil, 0600))
	http.DefaultTransport = localEmbedRejectingTransport{requests: requests}
	var args []string
	require.NoError(t, json.Unmarshal([]byte(os.Getenv("C8VOLT_TEST_COMMAND_ARGS")), &args))
	args = append([]string{"--config", os.Getenv("C8VOLT_TEST_CONFIG")}, args...)
	root := Root()
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	leaf, _, err := root.Find(args)
	require.NoError(t, err)
	route := os.Getenv("C8VOLT_TEST_LOCAL_ROUTE")
	destination, err := os.Create(os.Getenv("C8VOLT_TEST_LOCAL_LOG"))
	require.NoError(t, err)
	switch route {
	case "configured":
		leaf.SetErr(destination)
	case "inherited", "logger":
		root.SetErr(destination)
	}
	before := root.PersistentPreRunE
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		err := before(cmd, args)
		if err == nil {
			_, httpErr := httpc.FromContext(cmd.Context())
			require.Error(t, httpErr, "local bootstrap must not install HTTP services")
			_, authErr := authenticator.FromContext(cmd.Context())
			require.Error(t, authErr, "local bootstrap must not install authentication")
			require.Nil(t, currentHTTPService)
			cfg, configErr := config.FromContext(cmd.Context())
			require.NoError(t, configErr)
			require.Zero(t, cfg.HTTP)
			require.Zero(t, cfg.Auth)
			require.Zero(t, cfg.APIs)
		}
		if route == "logger" {
			root.SetErr(os.Stderr)
			cmd.SetErr(os.Stderr)
		}
		return err
	}
	selected, err := executeCommandWithMigrationContext(root, args)
	if err != nil {
		handleBootstrapError(selected, err)
	}
	os.Exit(0)
}

// TestOperationalErrorLocalEmbedJSON preserves the existing list payload and EOF,
// including quiet and aliases; export selection remains a filesystem operation.
func TestOperationalErrorLocalEmbedJSON(t *testing.T) {
	isolateRequestRateEnvironment(t)
	for _, flags := range [][]string{{"--json"}, {"--json", "--quiet"}, {"--json", "--automation"}} {
		args := append([]string{"embed", "ls", "--with-paths"}, flags...)
		out, errOut, logs := runLocalEmbedInvocation(t, "{}", args, "configured", 0)
		require.Empty(t, errOut)
		require.Empty(t, logs)
		decoder := json.NewDecoder(strings.NewReader(out))
		var result struct {
			Outcome string   `json:"outcome"`
			Command string   `json:"command"`
			Payload []string `json:"payload"`
		}
		require.NoError(t, decoder.Decode(&result))
		require.ErrorIs(t, decoder.Decode(new(any)), io.EOF)
		all, err := embedded.List()
		require.NoError(t, err)
		var want []string
		for _, file := range all {
			if strings.HasPrefix(filepath.Base(file), "C89_") {
				want = append(want, file)
			}
		}
		require.Equal(t, "succeeded", result.Outcome)
		require.Equal(t, "embed list", result.Command)
		require.Equal(t, want, result.Payload)
	}
}

// localEmbedDiagnosticRecords validates every plain/structured record; direct
// writes and extra unframed diagnostics fail, even on the correct destination.
func localEmbedDiagnosticRecords(t *testing.T, output, format string) [][2]string {
	t.Helper()
	if format != "plain" {
		return bulkCompletionDiagnosticRecords(t, output, format)
	}
	records := [][2]string{}
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		parts := regexp.MustCompile(`^(\S+) (ERROR|WARN|INFO|DEBUG) (.*)$`).FindStringSubmatch(line)
		require.Len(t, parts, 4, "diagnostic bypassed logger: %s", line)
		_, err := time.Parse(time.RFC3339Nano, parts[1])
		require.NoError(t, err)
		records = append(records, [2]string{parts[2], parts[3]})
	}
	return records
}

// TestOperationalErrorLocalEmbedLogging locks export INFO/ERROR records across
// destinations, verbosity, suppression and both independent DEBUG controls.
func TestOperationalErrorLocalEmbedLogging(t *testing.T) {
	isolateRequestRateEnvironment(t)
	for _, format := range []string{"plain", "plain-time", "json"} {
		for _, route := range []string{"process", "configured", "inherited", "logger"} {
			for _, mode := range []string{"normal", "verbose", "quiet", "warn", "error", "debug-flag", "debug-config", "quiet-debug"} {
				for _, failure := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/%s/failure=%t", format, route, mode, failure), func(t *testing.T) {
						level := "info"
						args := []string{"embed", "export"}
						outDir := t.TempDir()
						if !failure {
							args = append(args, "--file", "processdefinitions/C88_SimpleUserTask.bpmn", "--out", outDir)
						}
						switch mode {
						case "verbose", "quiet":
							args = append(args, "--"+mode)
						case "warn", "error":
							level = mode
						case "debug-flag":
							args = append(args, "--debug")
						case "debug-config":
							level = "debug"
						case "quiet-debug":
							args = append(args, "--quiet", "--debug")
						}
						exit := 0
						if failure {
							exit = 2
						}
						out, stderr, logs := runLocalEmbedInvocation(t, fmt.Sprintf("http: {request_rate: broken}\nlog: {format: %s, level: %s}\n", format, level), args, route, exit)
						require.Empty(t, out)
						require.Empty(t, stderr)
						var summaries [][2]string
						debug := false
						for _, record := range localEmbedDiagnosticRecords(t, logs, format) {
							if record[0] == "DEBUG" {
								debug = true
							} else {
								summaries = append(summaries, record)
							}
						}
						require.Equal(t, mode == "debug-flag" || mode == "debug-config", debug)
						if failure {
							require.Equal(t, [][2]string{{"ERROR", "invalid input: missing dependent flags: either --all or at least one --file is required"}}, summaries)
						} else if mode == "quiet" || mode == "warn" || mode == "error" || mode == "quiet-debug" {
							require.Empty(t, summaries)
						} else {
							require.Equal(t, [][2]string{{"INFO", fmt.Sprintf("exported 1 embedded resource(s) to %q", outDir)}}, summaries)
						}
					})
				}
			}
		}
	}
}

// TestOperationalErrorLocalEmbedExportControls verifies local selection errors,
// exact/glob deduplication, cross-version exports, bytes and overwrite policy.
func TestOperationalErrorLocalEmbedExportControls(t *testing.T) {
	isolateRequestRateEnvironment(t)
	for _, tc := range []struct {
		name    string
		flags   []string
		message string
	}{
		{"no exact match", []string{"--file", "missing.bpmn"}, "invalid input: invalid flag value: embedded file \"missing.bpmn\" not found (case-insensitive); run 'embed list' to see all files"},
		{"bad glob", []string{"--file", "["}, "invalid input: invalid flag value: invalid pattern \"[\": syntax error in pattern"},
		{"no glob match", []string{"--file", "processdefinitions/absent*.bpmn"}, "invalid input: invalid flag value: pattern(s) [processdefinitions/absent*.bpmn] matched no embedded files; have you forgotten to quote them in the shell, or provide a pattern for folder like '*/*.bpmn'?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, logs := runLocalEmbedInvocation(t, "log: {format: json}", append([]string{"embed", "export"}, tc.flags...), "logger", 2)
			require.Empty(t, out+stderr)
			require.Equal(t, [][2]string{{"ERROR", tc.message}}, localEmbedDiagnosticRecords(t, logs, "json"))
		})
	}
	outDir := t.TempDir()
	selected := "processdefinitions/C810_SimpleUserTask.bpmn"
	args := []string{"embed", "extract", "--file", strings.ToUpper(selected), "--file", "processdefinitions/C810_SimpleUserTask.bpm?", "--out", outDir}
	content := "app: {camunda_version: '8.8'}\nlog: {format: json}"
	out, stderr, logs := runLocalEmbedInvocation(t, content, args, "configured", 0)
	require.Empty(t, out+stderr)
	require.Equal(t, [][2]string{{"INFO", fmt.Sprintf("exported 1 embedded resource(s) to %q", outDir)}}, localEmbedDiagnosticRecords(t, logs, "json"))
	dst := filepath.Join(outDir, selected)
	want, err := fs.ReadFile(embedded.FS, selected)
	require.NoError(t, err)
	got, err := os.ReadFile(dst)
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.NoError(t, os.WriteFile(dst, []byte("keep existing"), 0600))
	out, stderr, logs = runLocalEmbedInvocation(t, content, args, "logger", 1)
	require.Empty(t, out+stderr)
	require.Equal(t, [][2]string{{"ERROR", fmt.Sprintf("internal error: destination file %q exists; use --force to overwrite", dst)}}, localEmbedDiagnosticRecords(t, logs, "json"))
	got, err = os.ReadFile(dst)
	require.NoError(t, err)
	require.Equal(t, "keep existing", string(got))
	out, stderr, _ = runLocalEmbedInvocation(t, content, append(args, "--force"), "logger", 0)
	require.Empty(t, out+stderr)
	got, err = os.ReadFile(dst)
	require.NoError(t, err)
	require.Equal(t, want, got)
	// A regular file in place of the output directory gives a deterministic local
	// filesystem failure even when permissions would allow root to write anywhere.
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0600))
	out, stderr, logs = runLocalEmbedInvocation(t, content, []string{"embed", "export", "--all", "--out", blocker}, "logger", 1)
	require.Empty(t, out+stderr)
	records := localEmbedDiagnosticRecords(t, logs, "json")
	require.Len(t, records, 1)
	require.Equal(t, "ERROR", records[0][0])
	require.Contains(t, records[0][1], "create dir")
}

// TestOperationalErrorLocalEmbedValidation retains parse/local validation and
// remote-command controls without allowing a fallback path to contact a network.
func TestOperationalErrorLocalEmbedValidation(t *testing.T) {
	isolateRequestRateEnvironment(t)
	for _, operation := range []string{"list", "export"} {
		for _, tc := range []struct {
			name, content, message string
			flags                  []string
			exit                   int
		}{
			{"parse", "app: [", "read config file", nil, 1},
			{"profile", "active_profile: absent", "profile not found", nil, 2},
			{"version", "app: {camunda_version: ''}", "app.camunda_version", nil, 1},
			{"unsupported", "app: {camunda_version: 11}", "unknown Camunda version", nil, 1},
			{"log", "log: {level: broken}", "invalid log.level", nil, 1},
			{"format", "log: {format: broken}", "invalid log.format", nil, 1},
			{"syntax", "{}", "invalid", []string{"--automation=bad"}, 2},
			{"missing file", "{}", "read config file", []string{"--config", filepath.Join(t.TempDir(), "missing.yaml")}, 1},
			{"empty flag version", "{}", "app.camunda_version", []string{"--camunda-version="}, 1},
		} {
			t.Run(operation+"/"+tc.name, func(t *testing.T) {
				out, stderr, logs := runLocalEmbedInvocation(t, tc.content, append([]string{"embed", operation}, tc.flags...), "process", tc.exit)
				require.Empty(t, out+stderr)
				require.Contains(t, logs, tc.message)
				require.Equal(t, 1, strings.Count(logs, "ERROR"), "one bootstrap fallback error")
			})
		}
	}
	for _, args := range [][]string{{"embed", "deploy", "--all"}, {"get", "process-definition"}} {
		t.Run(strings.Join(args, "/"), func(t *testing.T) {
			out, stderr, logs := runLocalEmbedInvocation(t, "http: {request_rate: broken}", args, "process", 1)
			require.Empty(t, out+stderr)
			require.Contains(t, logs, "request_rate")
		})
	}
}

// TestOperationalErrorLocalEmbedPrecedence verifies profile/env/flag selection
// through both real command consumers, with an explicit cross-version override.
func TestOperationalErrorLocalEmbedPrecedence(t *testing.T) {
	isolateRequestRateEnvironment(t)
	for _, operation := range []string{"list", "export"} {
		for _, source := range []string{"profile", "env", "flag"} {
			t.Run(operation+"/"+source, func(t *testing.T) {
				content := "app: {camunda_version: '8.8'}\nactive_profile: dev\nprofiles: {dev: {app: {camunda_version: v89}, http: {request_rate: broken}}}\nlog: {format: json}"
				args := []string{"embed", operation}
				prefix := "C89_"
				if source == "env" || source == "flag" {
					t.Setenv("C8VOLT_APP_CAMUNDA_VERSION", "810")
					prefix = "C810_"
				}
				if source == "flag" {
					args = append(args, "--camunda-version=88")
					prefix = "C88_"
				}
				outDir := t.TempDir()
				if operation == "export" {
					args = append(args, "--all", "--out", outDir)
				}
				out, stderr, logs := runLocalEmbedInvocation(t, content, args, "logger", 0)
				require.Empty(t, stderr)
				if operation == "list" {
					require.Empty(t, logs)
					for _, line := range strings.Fields(out) {
						require.True(t, strings.HasPrefix(line, prefix), line)
					}
				} else {
					require.Empty(t, out)
					entries, err := os.ReadDir(filepath.Join(outDir, "processdefinitions"))
					require.NoError(t, err)
					require.NotEmpty(t, entries)
					for _, entry := range entries {
						require.True(t, strings.HasPrefix(entry.Name(), prefix), entry.Name())
					}
				}
			})
		}
	}
}

// TestOperationalErrorLocalEmbedRepeated verifies successive local invocations
// resolve fresh profiles/configuration and do not inherit a remote dependency.
func TestOperationalErrorLocalEmbedRepeated(t *testing.T) {
	isolateRequestRateEnvironment(t)
	root := Root()
	resetRequestRateCommandContexts(root)
	t.Cleanup(func() {
		resetCommandTreeFlags(root)
		resetRequestRateCommandContexts(root)
		root.SetOut(nil)
		root.SetErr(nil)
	})
	requests := filepath.Join(t.TempDir(), "requests")
	require.NoError(t, os.WriteFile(requests, nil, 0600))
	transport := http.DefaultTransport
	http.DefaultTransport = localEmbedRejectingTransport{requests: requests}
	t.Cleanup(func() { http.DefaultTransport = transport })
	for _, version := range []string{"8.8", "8.10", "8.9"} {
		cfgPath := writeRawTestConfig(t, fmt.Sprintf("active_profile: local\nprofiles: {local: {app: {camunda_version: %q}, http: {request_rate: broken}}}\nlog: {format: json}", version))
		for _, operation := range []string{"list", "export"} {
			resetCommandTreeFlags(root)
			var out, stderr strings.Builder
			root.SetOut(&out)
			root.SetErr(&stderr)
			args := []string{"--config", cfgPath, "embed", operation}
			if operation == "export" {
				args = append(args, "--all", "--out", t.TempDir())
			}
			leaf, err := executeCommandWithMigrationContext(root, args)
			require.NoError(t, err)
			cfg, err := config.FromContext(leaf.Context())
			require.NoError(t, err)
			require.Equal(t, version, string(cfg.App.CamundaVersion))
			require.Equal(t, "local", cfg.ActiveProfile)
			_, err = httpc.FromContext(leaf.Context())
			require.Error(t, err)
			_, err = authenticator.FromContext(leaf.Context())
			require.Error(t, err)
			require.Nil(t, currentHTTPService)
			if operation == "list" {
				require.Empty(t, stderr.String())
				require.Contains(t, out.String(), strings.ReplaceAll(version, ".", "")+"_SimpleUserTask.bpmn")
			} else {
				require.Empty(t, out.String())
				require.Len(t, localEmbedDiagnosticRecords(t, stderr.String(), "json"), 1)
			}
		}
		// Switching back to a remote command must still decode the invalid profile.
		resetCommandTreeFlags(root)
		_, err := executeCommandWithMigrationContext(root, []string{"--config", cfgPath, "get", "process-definition"})
		require.ErrorContains(t, err, "request_rate")
	}
	data, err := os.ReadFile(requests)
	require.NoError(t, err)
	require.Empty(t, data)
}
