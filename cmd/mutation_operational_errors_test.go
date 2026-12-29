// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/grafvonb/c8volt/c8volt/ferrors"
	"github.com/grafvonb/c8volt/c8volt/incident"
	"github.com/grafvonb/c8volt/c8volt/process"
	"github.com/grafvonb/c8volt/c8volt/task"
	"github.com/grafvonb/c8volt/config"
	"github.com/grafvonb/c8volt/internal/exitcode"
	"github.com/grafvonb/c8volt/testx"
	"github.com/grafvonb/c8volt/toolx/logging"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

const mutationOperationalHelper = "TestMutationOperationalInvocationHelper"
const mutationPrivateBody = `{"message":"POST PUT https://mutation-private.invalid/backend-key-private body-private","access_token":"mutation-token-private"}`

// TestOperationalErrorIncident requires failure-first envelopes and bounded configured diagnostics.
func TestOperationalErrorIncident(t *testing.T) { runMutationOperationalMatrix(t, "incident") }

// TestOperationalErrorProcessVariables keeps partial root writes and one ERROR at every logger level.
func TestOperationalErrorProcessVariables(t *testing.T) { runMutationOperationalMatrix(t, "process") }

// TestOperationalErrorUserTaskVariables preserves task outcomes without conflating shared scope writes.
func TestOperationalErrorUserTaskVariables(t *testing.T) { runMutationOperationalMatrix(t, "task") }

// runMutationOperationalMatrix detects direct prints, repeated raw failures and lost error exits
// through actual commands, facades and adapters backed by a rejecting transport.
func runMutationOperationalMatrix(t *testing.T, area string) {
	isolateRequestRateEnvironment(t)
	for _, format := range []string{"plain-time", "json"} {
		for _, route := range []string{"configured", "inherited", "logger"} {
			for _, mode := range []string{"normal", "verbose", "quiet", "warn", "error", "debug-flag", "debug-config", "quiet-debug", "json", "quiet-json", "keys"} {
				if area == "incident" && mode == "keys" {
					continue
				}
				t.Run(format+"/"+route+"/"+mode, func(t *testing.T) {
					args, level := []string{}, "info"
					switch mode {
					case "verbose":
						args = append(args, "--verbose")
					case "quiet":
						args = append(args, "--quiet")
					case "warn", "error":
						level = mode
					case "debug-flag":
						args = append(args, "--debug")
					case "debug-config":
						level = "debug"
					case "quiet-debug":
						level = "debug"
						args = append(args, "--quiet", "--debug")
					case "json":
						args = append(args, "--json")
					case "quiet-json":
						args = append(args, "--quiet", "--json")
					case "keys":
						args = append(args, "--keys-only")
					}
					out, stderr, logs, counts := runMutationOperationalInvocation(t, area, "partial", format, level, route, args, exitcode.NotFound)
					require.Empty(t, stderr)
					records := bulkCompletionDiagnosticRecords(t, logs, format)
					var errors, infos, debugs []string
					for _, record := range records {
						switch record[0] {
						case "ERROR":
							errors = append(errors, record[1])
						case "INFO":
							infos = append(infos, record[1])
						case "DEBUG":
							debugs = append(debugs, record[1])
						}
					}
					machine := mode == "json" || mode == "quiet-json"
					if machine {
						envelope := decodeSingleProcessInstanceOutcomeEnvelope(t, out)
						require.Equal(t, "failed", envelope["outcome"])
						require.Equal(t, "not_found", envelope["class"])
						items := requireJSONItems(t, requireJSONObject(t, envelope["payload"])["items"], 3)
						require.Equal(t, "submitted", requireJSONObject(t, items[0])["status"])
						require.Equal(t, "mutation_failed", requireJSONObject(t, items[1])["status"])
						require.Contains(t, out, "body-private")
						require.Empty(t, errors)
					} else {
						if mode == "keys" {
							require.Equal(t, "101\n", out)
						} else {
							require.Empty(t, out)
						}
						require.Len(t, errors, 1)
						prefix := map[string]string{"incident": "resolve incidents:", "process": "update process-instance variables:", "task": "update user-task variables:"}[area]
						require.True(t, strings.HasPrefix(errors[0], prefix), errors)
						require.Contains(t, errors[0], "mutation failed: 2")
						require.Less(t, len(errors[0]), 450)
						if mode == "quiet" || mode == "warn" || mode == "error" || mode == "quiet-debug" {
							require.Empty(t, infos)
						}
						for _, bad := range []string{"POST", "PUT", "mutation-private.invalid", "backend-key-private", "body-private", "mutation-token-private", "/v2/"} {
							require.NotContains(t, out, bad)
							require.NotContains(t, errors[0], bad)
						}
					}
					debug := mode == "debug-flag" || mode == "debug-config"
					if debug {
						require.NotEmpty(t, debugs)
						require.Contains(t, logs, "api #")
					} else {
						require.Empty(t, debugs)
					}
					for _, bad := range []string{"mutation-private.invalid", "body-private", "mutation-token-private", "mutation-cookie-private", "backend-key-private"} {
						require.NotContains(t, logs, bad)
					}
					if !debug {
						require.NotContains(t, logs, "/v2/")
						require.NotContains(t, logs, "POST")
						require.NotContains(t, logs, "PUT")
					}
					want := map[string]int{"incident": 6, "process": 9, "task": 8}[area]
					require.Len(t, counts, want, "rendering must add no requests")
				})
			}
		}
	}
}

// runMutationOperationalInvocation captures a distinct logger sink and dispatch evidence even after os.Exit.
func runMutationOperationalInvocation(t *testing.T, area, scenario, format, level, route string, flags []string, wantExit int) (string, string, string, []string) {
	t.Helper()
	cfg := writeRawTestConfig(t, fmt.Sprintf("app: {camunda_version: \"8.10\", no_version_check: true, backoff: {max_retries: 1}}\nauth: {mode: none}\napis: {camunda_api: {base_url: \"http://mutation-fixture.invalid\"}}\nlog: {level: %s, format: %s}\n", level, format))
	capture, countsPath := filepath.Join(t.TempDir(), "logs"), filepath.Join(t.TempDir(), "counts")
	args := append([]string{"--config", cfg, "--no-indicator", "--backoff-max-retries", "1"}, flags...)
	if area == "incident" {
		args = append(args, "resolve", "incident")
	} else {
		noun := "pi"
		if area == "task" {
			noun = "ut"
		}
		args = append(args, "--auto-confirm", "update", noun, "--set-vars", `{"approved":true}`)
	}
	keys := "101,102,103"
	if area == "incident" {
		keys = "2251799813685101,2251799813685102,2251799813685103"
	}
	args = append(args, "--key", keys, "--workers", "1")
	if scenario != "confirmation" && scenario != "confirmed" {
		args = append(args, "--no-wait")
	}
	if strings.TrimSuffix(scenario, "-writer") == "dryrun" || scenario == "dryrun-failure" {
		args = append(args, "--dry-run")
	}
	if scenario == "failfast" {
		args = append(args, "--fail-fast")
	}
	out, stderr, runErr := testx.RunCmdSubprocessInDirWithSeparateOutputs(t, mutationOperationalHelper, "", map[string]string{
		"C8VOLT_TEST_COMMAND_ARGS": marshalRootArgsForEnv(t, args), "C8VOLT_TEST_MUTATION_AREA": area, "C8VOLT_TEST_MUTATION_SCENARIO": scenario, "C8VOLT_TEST_MUTATION_ROUTE": route, "C8VOLT_TEST_MUTATION_LOG": capture, "C8VOLT_TEST_MUTATION_COUNTS": countsPath,
	}, "")
	logs, err := os.ReadFile(capture)
	require.NoError(t, err)
	if wantExit == 0 {
		require.NoError(t, runErr)
	} else {
		requireCommandExitCode(t, runErr, wantExit)
	}
	data, err := os.ReadFile(countsPath)
	require.NoError(t, err)
	var counts []string
	require.NoError(t, json.Unmarshal(data, &counts))
	return out, stderr, string(logs), counts
}

// mutationOperationalTransport supplies only named fixture endpoints and never reaches a network.
type mutationOperationalTransport struct {
	mu                         sync.Mutex
	area, scenario, countsPath string
	counts                     []string
	written                    map[string]bool
}

// RoundTrip retains real HTTP error conversion, shared scopes and exact request counts.
func (f *mutationOperationalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.counts = append(f.counts, req.Method+" "+req.URL.Path)
	data, _ := json.Marshal(f.counts)
	if err := os.WriteFile(f.countsPath, data, 0600); err != nil {
		return nil, err
	}
	if req.URL.Host != "mutation-fixture.invalid" {
		return nil, fmt.Errorf("unexpected fixture host")
	}
	status, body := 200, ""
	path := req.URL.Path
	switch {
	case req.Method == "GET" && strings.HasPrefix(path, "/v2/incidents/"):
		key := strings.TrimPrefix(path, "/v2/incidents/")
		state := "ACTIVE"
		if f.scenario == "noop" || (f.written[key] && f.scenario != "confirmation") {
			state = "RESOLVED"
		}
		body = incidentResultJSON(key, "301", state)
		if f.scenario == "dryrun-failure" && !strings.HasSuffix(key, "101") {
			status, body = 404, mutationPrivateBody
		}
	case req.Method == "GET" && strings.HasPrefix(path, "/v2/process-instances/"):
		key := strings.TrimPrefix(path, "/v2/process-instances/")
		body = fmt.Sprintf(`{"processInstanceKey":%q,"processDefinitionId":"demo","processDefinitionKey":"9001","state":"ACTIVE"}`, key)
	case req.Method == "GET" && strings.HasPrefix(path, "/v2/user-tasks/"):
		key := strings.TrimPrefix(path, "/v2/user-tasks/")
		body = fmt.Sprintf(`{"userTaskKey":%q,"state":"CREATED","elementId":"approve","processInstanceKey":"301","elementInstanceKey":"501","processDefinitionKey":"401","tenantId":"tenant-a"}`, key)
	case req.Method == "POST" && (path == "/v2/variables/search" || strings.HasSuffix(path, "/effective-variables/search")):
		var key string
		if f.area == "process" {
			var input struct {
				Filter struct {
					Key string `json:"processInstanceKey"`
				} `json:"filter"`
			}
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
				return nil, err
			}
			key = input.Filter.Key
		} else {
			key = strings.Split(path, "/")[3]
			if key != "101" {
				key = "102"
			}
		}
		value := "false"
		if (f.written[key] && f.scenario != "confirmation") || f.scenario == "noop" {
			value = "true"
		}
		processKey := key
		if f.area == "task" {
			processKey = "301"
		}
		body = fmt.Sprintf(`{"items":[{"name":"approved","value":%q,"variableKey":"601","processInstanceKey":%q,"scopeKey":%q,"tenantId":"tenant-a"}],"page":{"totalItems":1,"hasMoreTotalItems":false}}`, value, processKey, key)
	case req.Method == "PUT" && strings.HasSuffix(path, "/variables"), req.Method == "POST" && strings.HasSuffix(path, "/resolution"):
		key := strings.Split(path, "/")[3]
		if f.scenario != "success" && f.scenario != "confirmed" && f.scenario != "confirmation" && (!strings.HasSuffix(key, "101") || f.scenario == "all" || f.scenario == "failfast") {
			status, body = 404, mutationPrivateBody
		} else {
			f.written[key] = true
			status = 204
		}
	default:
		return nil, fmt.Errorf("unexpected fixture request: %s %s", req.Method, path)
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}, "Set-Cookie": {"session=mutation-cookie-private"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

// TestMutationOperationalInvocationHelper executes the actual command with leaf, inherited
// or independently retained logger destinations; unexpected targets fail closed.
func TestMutationOperationalInvocationHelper(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	require.Equal(t, mutationOperationalHelper, os.Getenv(testx.CmdSubprocessNameEnv))
	area := os.Getenv("C8VOLT_TEST_MUTATION_AREA")
	scenario := os.Getenv("C8VOLT_TEST_MUTATION_SCENARIO")
	fixture := &mutationOperationalTransport{area: area, scenario: strings.TrimSuffix(scenario, "-writer"), countsPath: os.Getenv("C8VOLT_TEST_MUTATION_COUNTS"), written: map[string]bool{}}
	require.NoError(t, os.WriteFile(fixture.countsPath, []byte("[]"), 0600))
	http.DefaultTransport = fixture
	var args []string
	require.NoError(t, json.Unmarshal([]byte(os.Getenv("C8VOLT_TEST_COMMAND_ARGS")), &args))
	sink, err := os.Create(os.Getenv("C8VOLT_TEST_MUTATION_LOG"))
	require.NoError(t, err)
	root := Root()
	root.SetOut(os.Stdout)
	if strings.HasSuffix(scenario, "-writer") {
		root.SetOut(&mutationPartialWriter{fixture: fixture})
	}
	root.SetErr(os.Stderr)
	leaf := map[string]*cobra.Command{"incident": resolveIncidentCmd, "process": updateProcessInstanceCmd, "task": updateUserTaskCmd}[area]
	if strings.HasPrefix(scenario, "boundary-") {
		// Service-independent boundary cases supplement the real adapter matrix:
		// error evidence remains authoritative even with absent or all-success items.
		leaf.Run = func(cmd *cobra.Command, args []string) { runMutationBoundaryResult(t, cmd, area, scenario) }
	}
	route := os.Getenv("C8VOLT_TEST_MUTATION_ROUTE")
	if route == "configured" {
		leaf.SetErr(sink)
	} else {
		root.SetErr(sink)
	}
	if route == "logger" {
		preRun := root.PersistentPreRunE
		root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
			err := preRun(cmd, args)
			root.SetErr(os.Stderr)
			cmd.SetErr(os.Stderr)
			return err
		}
	}
	selected, err := executeCommandWithMigrationContext(root, args)
	if err != nil {
		handleBootstrapError(selected, err)
	}
	os.Exit(0)
}

// mutationPartialWriter fails after a genuine partial result and records every attempt.
type mutationPartialWriter struct{ fixture *mutationOperationalTransport }

// Write makes a second envelope attempt observable independently of stdout decoding.
func (w *mutationPartialWriter) Write(data []byte) (int, error) {
	w.fixture.mu.Lock()
	defer w.fixture.mu.Unlock()
	w.fixture.counts = append(w.fixture.counts, "WRITE")
	counts, _ := json.Marshal(w.fixture.counts)
	if err := os.WriteFile(w.fixture.countsPath, counts, 0600); err != nil {
		return 0, err
	}
	n := min(17, len(data))
	_, _ = os.Stdout.Write(data[:n])
	return n, errors.New("PUT https://writer-private.invalid body-private")
}

// TestOperationalErrorMutationEdges checks complete failure, fail-fast, dry-run lookup
// failure, original exit suppression and accepted-but-unconfirmed work through execution.
func TestOperationalErrorMutationEdges(t *testing.T) {
	isolateRequestRateEnvironment(t)
	for _, area := range []string{"incident", "process", "task"} {
		for _, scenario := range []string{"all", "failfast", "confirmation", "dryrun-failure"} {
			if scenario == "dryrun-failure" && area != "incident" {
				continue
			}
			for _, mode := range []string{"human", "json", "quiet-json", "suppressed", "keys"} {
				if mode == "keys" && area == "incident" {
					continue
				}
				t.Run(area+"/"+scenario+"/"+mode, func(t *testing.T) {
					flags := []string{}
					want := exitcode.NotFound
					if scenario == "confirmation" {
						want = exitcode.Error
					}
					switch mode {
					case "json":
						flags = []string{"--json"}
					case "quiet-json":
						flags = []string{"--json", "--quiet", "--automation"}
					case "suppressed":
						flags = []string{"--no-err-codes", "--json"}
						want = 0
					case "keys":
						flags = []string{"--keys-only", "--quiet"}
					}
					out, stderr, logs, counts := runMutationOperationalInvocation(t, area, scenario, "json", "info", "logger", flags, want)
					require.Empty(t, stderr)
					records := bulkCompletionDiagnosticRecords(t, logs, "json")
					if mode == "human" || mode == "keys" {
						failures := 0
						for _, r := range records {
							if r[0] == "ERROR" {
								failures++
								require.NotContains(t, r[1], "body-private")
								require.NotContains(t, r[1], "mutation-private.invalid")
							}
						}
						require.Equal(t, 1, failures)
						wantKeys := ""
						if mode == "keys" && area == "process" && scenario == "confirmation" {
							wantKeys = "101\n102\n103\n"
						}
						require.Equal(t, wantKeys, out)
					} else {
						e := decodeSingleProcessInstanceOutcomeEnvelope(t, out)
						require.Equal(t, "failed", e["outcome"])
						require.Empty(t, records)
						payload := requireJSONObject(t, e["payload"])
						itemCount := 3
						if area == "incident" && scenario == "failfast" {
							itemCount = 1
						}
						items := requireJSONItems(t, payload["items"], itemCount)
						for _, raw := range items {
							item := requireJSONObject(t, raw)
							if scenario == "confirmation" {
								require.Equal(t, "confirmation_failed", item["status"])
								require.Equal(t, true, item["mutationAccepted"])
							}
							if scenario == "dryrun-failure" {
								require.Equal(t, false, item["mutationSubmitted"])
							}
						}
						if scenario == "dryrun-failure" {
							require.Equal(t, true, payload["dryRun"])
							require.Equal(t, false, payload["mutationSubmitted"])
						}
					}
					writes := 0
					for _, request := range counts {
						if strings.HasPrefix(request, "PUT ") || strings.HasSuffix(request, "/resolution") {
							writes++
						}
					}
					wantWrites := 3
					if area == "task" {
						wantWrites = 2
					}
					if scenario == "failfast" {
						wantWrites = 1
					}
					if scenario == "dryrun-failure" {
						wantWrites = 0
					}
					require.Equal(t, wantWrites, writes)
				})
			}
		}
	}
}

// TestOperationalErrorMutationWriterFailure preserves the operation exit and never retries a result write.
func TestOperationalErrorMutationWriterFailure(t *testing.T) {
	isolateRequestRateEnvironment(t)
	for _, area := range []string{"incident", "process", "task"} {
		for _, scenario := range []string{"partial-writer", "success-writer", "dryrun-writer", "noop-writer"} {
			for _, mode := range []string{"json", "keys"} {
				if mode == "keys" && (area == "incident" || scenario == "noop-writer") {
					continue
				}
				t.Run(area+"/"+scenario+"/"+mode, func(t *testing.T) {
					flag := "--json"
					if mode == "keys" {
						flag = "--keys-only"
					}
					want := exitcode.NotFound
					if scenario != "partial-writer" {
						want = exitcode.Error
					}
					out, stderr, logs, counts := runMutationOperationalInvocation(t, area, scenario, "json", "info", "logger", []string{flag}, want)
					require.Empty(t, stderr)
					records := bulkCompletionDiagnosticRecords(t, logs, "json")
					prefix := map[string]string{"incident": "resolve incidents", "process": "update process-instance variables", "task": "update user-task variables"}[area]
					require.Equal(t, [][2]string{{"ERROR", prefix + ": could not write result"}}, records)
					writes := 0
					for _, call := range counts {
						if call == "WRITE" {
							writes++
						}
					}
					require.Equal(t, 1, writes)
					if mode == "json" {
						require.Len(t, out, 17)
						require.False(t, json.Valid([]byte(out)))
					} else {
						require.Equal(t, "101\n", out)
					}
				})
			}
		}
	}
}

// runMutationBoundaryResult exercises the same post-service view/error boundary with
// otherwise unreachable empty/all-success errors and untrusted status/message strings.
func runMutationBoundaryResult(t *testing.T, cmd *cobra.Command, area, scenario string) {
	t.Helper()
	log, err := logging.FromContext(cmd.Context())
	require.NoError(t, err)
	cfg, err := config.FromContext(cmd.Context())
	require.NoError(t, err)
	operationErr := ferrors.WrapClass(ferrors.ErrConflict, errors.New(mutationPrivateBody))
	var renderErr error
	var summary, operation string
	switch area {
	case "incident":
		results := incident.ResolutionResults{}
		if scenario == "boundary-success" {
			results.Items = []incident.ResolutionResult{{IncidentKey: "101", Status: incident.ResolutionStatusConfirmed, MutationAccepted: true}}
			results.Total = 1
			results.Confirmed = 1
		}
		renderErr = renderIncidentResolutionResults(cmd, results, operationErr)
		summary = formatIncidentResolutionFailure(results, operationErr)
		operation = "resolve incidents"
	case "process":
		results := process.ProcessInstanceVariableUpdateResults{}
		if scenario == "boundary-success" {
			results.Items = []process.ProcessInstanceVariableUpdateResult{{Key: "101", Status: process.ProcessInstanceVariableUpdateStatusConfirmed, MutationAccepted: true}}
		}
		renderErr = renderUpdateProcessInstanceVariableFailure(cmd, results, operationErr)
		summary = formatProcessInstanceVariableFailure(results, operationErr)
		operation = "update process-instance variables"
	case "task":
		results := task.UserTaskVariableUpdateResults{}
		if scenario == "boundary-success" {
			results.Items = []task.UserTaskVariableUpdateResult{{Key: "101", Status: task.UserTaskVariableUpdateStatusConfirmed, MutationAccepted: true}}
		}
		renderErr = renderUpdateUserTaskVariableFailure(cmd, results, operationErr)
		summary = formatUserTaskVariableFailure(results, operationErr)
		operation = "update user-task variables"
	}
	finishMutationResult(cmd, log, cfg.App.NoErrCodes, operationErr, renderErr, operation, summary)
}

// TestOperationalErrorMutationBoundary verifies missing items or successful items cannot override an operation error.
func TestOperationalErrorMutationBoundary(t *testing.T) {
	isolateRequestRateEnvironment(t)
	for _, area := range []string{"incident", "process", "task"} {
		for _, scenario := range []string{"boundary-empty", "boundary-success"} {
			for _, mode := range []string{"human", "json"} {
				t.Run(area+"/"+scenario+"/"+mode, func(t *testing.T) {
					flags := []string{}
					if mode == "json" {
						flags = append(flags, "--json")
					}
					out, stderr, logs, counts := runMutationOperationalInvocation(t, area, scenario, "json", "info", "logger", flags, exitcode.Conflict)
					require.Empty(t, stderr)
					require.Empty(t, counts)
					if mode == "json" {
						e := decodeSingleProcessInstanceOutcomeEnvelope(t, out)
						require.Equal(t, "failed", e["outcome"])
						require.Equal(t, "conflict", e["class"])
						payload := requireJSONObject(t, e["payload"])
						if scenario == "boundary-empty" {
							require.NotContains(t, payload, "items")
						} else {
							require.Len(t, payload["items"], 1)
						}
						require.Empty(t, logs)
					} else {
						require.Empty(t, out)
						errors := []string{}
						for _, r := range bulkCompletionDiagnosticRecords(t, logs, "json") {
							if r[0] == "ERROR" {
								errors = append(errors, r[1])
							}
						}
						require.Len(t, errors, 1)
						require.Contains(t, errors[0], "operation failed: 1; conflict")
						require.NotContains(t, logs, "body-private")
					}
				})
			}
		}
	}
}
