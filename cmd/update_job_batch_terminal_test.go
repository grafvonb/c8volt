// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grafvonb/c8volt/internal/exitcode"
	"github.com/grafvonb/c8volt/testx"
	"github.com/stretchr/testify/require"
	"golang.org/x/term"
)

// Literal expectations deliberately do not reuse the production prompt builder.
const bulkCompletionTerminalPrompt = "You are about to complete 3 selected job(s); selection scope: tenant-a only; filters: type=cleanup. Completing a listener job acknowledges its work without executing its business logic.\nDo you want to proceed? [y/N]: "
const bulkCompletionTerminalReady = "test terminal input ready\n"

// TestBulkCompletionTerminalStreams proves real terminal decisions, inherited and
// command-specific error writers, file redirection, and prompt-free machine modes.
func TestBulkCompletionTerminalStreams(t *testing.T) {
	for _, assignment := range []bool{false, true} {
		t.Run(fmt.Sprint("assignment=", assignment), func(t *testing.T) { testBulkCompletionTerminalStreams(t, assignment) })
	}
}

// testBulkCompletionTerminalStreams applies the terminal contract to both payload variants.
func testBulkCompletionTerminalStreams(t *testing.T, assignment bool) {
	tests := []struct {
		name, destination, response string
		flags                       []string
		eof, decline, partial       bool
		redirect                    bool
	}{
		{name: "ordinary accepts inherited", destination: "inherited", response: "yes"},
		{name: "verbose accepts configured", destination: "configured", response: "y", flags: []string{"--verbose"}},
		{name: "redirected ordinary accepts configured", destination: "configured", redirect: true, response: "y"},
		{name: "redirected verbose accepts inherited", destination: "inherited", redirect: true, response: "y", flags: []string{"--verbose"}},
		{name: "decline configured", destination: "configured", response: "n", decline: true},
		{name: "blank defaults to no inherited", destination: "inherited", decline: true},
		{name: "EOF configured", destination: "configured", eof: true, decline: true},
		{name: "redirected EOF inherited", destination: "inherited", redirect: true, eof: true, decline: true},
		{name: "quiet accepts default stderr", response: "y", flags: []string{"--quiet"}},
		{name: "auto confirm human", destination: "configured", flags: []string{"--auto-confirm"}},
		{name: "automation human", destination: "inherited", flags: []string{"--automation"}},
		{name: "JSON auto confirm configured", destination: "configured", flags: []string{"--json", "--auto-confirm"}},
		{name: "JSON automation inherited", destination: "inherited", flags: []string{"--json", "--automation"}},
		{name: "quiet JSON redirected", destination: "inherited", redirect: true, flags: []string{"--quiet", "--json", "--auto-confirm"}},
		{name: "quiet JSON no wait", destination: "configured", flags: []string{"--quiet", "--json", "--automation", "--no-wait"}},
		{name: "ordinary preview inherited", destination: "inherited", flags: []string{"--dry-run"}},
		{name: "verbose preview configured", destination: "configured", flags: []string{"--dry-run", "--verbose"}},
		{name: "JSON preview inherited", destination: "inherited", flags: []string{"--json", "--dry-run"}},
		{name: "quiet JSON preview redirected", destination: "configured", redirect: true, flags: []string{"--quiet", "--json", "--dry-run"}},
		{name: "partial JSON configured", destination: "configured", partial: true, flags: []string{"--json", "--auto-confirm"}},
		{name: "partial quiet JSON redirected", destination: "inherited", partial: true, redirect: true, flags: []string{"--quiet", "--json", "--automation"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls, server := newBulkCompletionTerminalServer(t, false, tt.partial)
			args := bulkCompletionTerminalArgs(t, server.URL, false)
			if assignment {
				args = append(args, "--set-bid", "ORDER-123")
			}
			prompt := bulkCompletionTerminalPrompt
			if assignment {
				prompt = strings.Replace(prompt, "logic.\n", "logic. Requested business ID: \"ORDER-123\" (atomic completion).\n", 1)
			}
			args = append(args, tt.flags...)
			preview := slices.Contains(tt.flags, "--dry-run")
			jsonMode := slices.Contains(tt.flags, "--json")
			prompted := !preview && !slices.Contains(tt.flags, "--auto-confirm") && !slices.Contains(tt.flags, "--automation")
			var exchanges []testx.CmdTerminalExchange
			if prompted {
				exchanges = []testx.CmdTerminalExchange{{Prompt: prompt, Response: tt.response, EndOfInput: tt.eof}}
			}
			stdout, stderr, runErr := runBulkCompletionTerminal(t, args, tt.destination, tt.redirect, false, exchanges)
			if !jsonMode {
				prefix := ""
				if prompted {
					prefix = prompt
				}
				require.True(t, strings.HasPrefix(stderr, prefix))
				var diagnostics string
				stdout, diagnostics = assertBulkCompletionHumanLogs(t, stdout, strings.TrimPrefix(stderr, prefix))
				stderr = prefix + diagnostics
			}
			if tt.decline || tt.partial {
				var exitErr *exec.ExitError
				require.ErrorAs(t, runErr, &exitErr)
				require.NotZero(t, exitErr.ExitCode())
			} else {
				require.NoError(t, runErr, stderr)
			}

			// Keep prompts plain and exact; a decline must then emit exactly
			// one configured ERROR record, not a direct stderr print.
			wantStderr := ""
			if prompted {
				wantStderr = prompt
			}
			if tt.decline {
				require.True(t, strings.HasPrefix(stderr, wantStderr), stderr)
				records := bulkCompletionDiagnosticRecords(t, strings.TrimPrefix(stderr, wantStderr), "plain-time")
				require.Equal(t, [][2]string{{"ERROR", "job completion: aborted by user; no changes applied"}}, records)
			} else {
				require.Equal(t, wantStderr, stderr)
			}
			require.NotContains(t, stdout, "Do you want to proceed?")
			require.NotContains(t, stdout, "Continue?")

			accepted, unsatisfied, notStarted := 3, 0, 0
			status, outcome := "finished", "succeeded"
			if preview {
				status, accepted = "preview", 0
			} else if tt.decline {
				status, accepted, notStarted = "aborted", 0, 3
			} else if tt.partial {
				accepted, unsatisfied, outcome = 2, 1, "failed"
			} else if slices.Contains(tt.flags, "--no-wait") {
				outcome = "accepted"
			}
			if jsonMode {
				envelope := decodeBulkCompletionEnvelope(t, stdout)
				require.Equal(t, outcome, envelope["outcome"])
				payload := requireJSONObject(t, envelope["payload"])
				require.Equal(t, status, payload["status"])
				require.Equal(t, map[string]any{"selected": float64(3), "accepted": float64(accepted), "completed": float64(0), "unsatisfied": float64(unsatisfied), "notStarted": float64(notStarted)}, payload["counts"])
				if preview {
					require.Len(t, payload["candidates"], 3)
					require.NotContains(t, payload, "outcomes")
				} else {
					require.NotContains(t, payload, "candidates")
					rows := payload["outcomes"].([]any)
					require.Len(t, rows, 3)
					for i, value := range rows {
						row := requireJSONObject(t, value)
						require.Equal(t, strconv.Itoa(i+1), requireJSONObject(t, row["candidate"])["key"])
						disposition := "accepted"
						if tt.partial && i == 1 {
							disposition = "unsatisfied"
							require.Equal(t, "other_terminal", row["reason"])
							require.Equal(t, "not_submitted", requireJSONObject(t, row["submission"])["status"])
						} else {
							require.Equal(t, "accepted", requireJSONObject(t, row["submission"])["status"])
							require.Equal(t, "skipped", requireJSONObject(t, row["observation"])["status"])
						}
						require.Equal(t, disposition, row["disposition"])
					}
				}
			} else if slices.Contains(tt.flags, "--quiet") {
				require.Empty(t, stdout)
			} else {
				require.Contains(t, stdout, "selected job(s): 3\n")
				if preview {
					require.Contains(t, stdout, "Completing a listener job acknowledges its work without executing its business logic.\noutcome: preview; no changes applied\n")
				} else {
					require.Contains(t, stdout, fmt.Sprintf("outcome: %s; accepted %d; observed completed 0; unsatisfied %d; not started %d\n", status, accepted, unsatisfied, notStarted))
				}
				if slices.Contains(tt.flags, "--verbose") {
					require.Contains(t, stdout, "discovery: pages 3; batch size 1\n")
					require.Contains(t, stdout, "pi:2251799813711000")
				} else {
					require.NotContains(t, stdout, "discovery:")
					require.NotContains(t, stdout, "pi:")
				}
			}

			wantCalls := []string{"search:0", "search:1", "search:2"}
			if !preview && !tt.decline {
				for _, key := range []string{"1", "2", "3"} {
					wantCalls = append(wantCalls, "read:"+key)
					if !tt.partial || key != "2" {
						wantCalls = append(wantCalls, "submit:"+key)
					}
				}
			}
			require.Equal(t, wantCalls, calls.Snapshot(), "complete discovery, then one attempt per eligible frozen key")
		})
	}
}

// TestBulkCompletionTerminalEmpty keeps terminal stdin open for empty discovery
// and supplies canonical EOF for empty stdin; neither may request confirmation.
func TestBulkCompletionTerminalEmpty(t *testing.T) {
	for _, assignment := range []bool{false, true} {
		t.Run(fmt.Sprint("assignment=", assignment), func(t *testing.T) { testBulkCompletionTerminalEmpty(t, assignment) })
	}
}

// testBulkCompletionTerminalEmpty applies the terminal contract to both payload variants.
func testBulkCompletionTerminalEmpty(t *testing.T, assignment bool) {
	for _, stdin := range []bool{false, true} {
		for _, lifecycle := range []string{"normal", "dry-run", "no-wait"} {
			for _, mode := range []string{"human", "verbose", "quiet", "json", "quiet-json"} {
				t.Run(fmt.Sprintf("stdin=%t/%s/%s", stdin, lifecycle, mode), func(t *testing.T) {
					calls, server := newBulkCompletionTerminalServer(t, true, false)
					args := bulkCompletionTerminalArgs(t, server.URL, stdin)
					if assignment {
						args = append(args, "--set-bid", "ORDER-123")
					}
					if lifecycle != "normal" {
						args = append(args, "--"+lifecycle)
					}
					switch mode {
					case "verbose":
						args = append(args, "--verbose")
					case "quiet":
						args = append(args, "--quiet")
					case "json":
						args = append(args, "--json")
					case "quiet-json":
						args = append(args, "--quiet", "--json")
					}
					jsonMode := strings.Contains(mode, "json")
					if jsonMode && lifecycle != "dry-run" {
						// Preserve JSON mutation eligibility even when discovery
						// will later establish that no work exists.
						args = append(args, "--auto-confirm")
					}
					var exchanges []testx.CmdTerminalExchange
					wantStderr := ""
					if stdin {
						exchanges = []testx.CmdTerminalExchange{{Prompt: bulkCompletionTerminalReady, EndOfInput: true}}
						wantStderr = bulkCompletionTerminalReady
					}
					destination := "configured"
					if stdin {
						destination = "inherited"
					}
					stdout, stderr, runErr := runBulkCompletionTerminal(t, args, destination, jsonMode, stdin, exchanges)
					if !jsonMode {
						require.True(t, strings.HasPrefix(stderr, wantStderr))
						var diagnostics string
						stdout, diagnostics = assertBulkCompletionHumanLogs(t, stdout, strings.TrimPrefix(stderr, wantStderr))
						stderr = wantStderr + diagnostics
					}
					require.NoError(t, runErr, stderr)
					require.Equal(t, wantStderr, stderr)
					if stdin {
						require.Empty(t, calls.Snapshot())
					} else {
						require.Equal(t, []string{"search:0"}, calls.Snapshot())
					}
					if jsonMode {
						envelope := decodeBulkCompletionEnvelope(t, stdout)
						require.Equal(t, "succeeded", envelope["outcome"], "empty no-wait never claims acceptance")
						payload := requireJSONObject(t, envelope["payload"])
						require.Equal(t, map[string]any{"selected": float64(0), "accepted": float64(0), "completed": float64(0), "unsatisfied": float64(0), "notStarted": float64(0)}, payload["counts"])
						field, omitted, status := "outcomes", "candidates", "finished"
						if lifecycle == "dry-run" {
							field, omitted, status = "candidates", "outcomes", "preview"
						}
						require.Equal(t, status, payload["status"])
						require.Equal(t, []any{}, payload[field])
						require.NotContains(t, payload, omitted)
					} else if mode == "quiet" {
						require.Empty(t, stdout)
					} else {
						header, selection, scope, result := "job completion\n", "filters: type=cleanup\n", "selection scope: tenant-a only\n", "outcome: no matching jobs; no changes applied\n"
						tenantProvenance := "configured tenant: none\n--tenant \"tenant-a\" sets the tenant filter\n"
						if stdin {
							selection, scope, result = "selection: explicit keys\n", "selection scope: explicit resource keys; tenant filter not applied\n", "outcome: no selected jobs; no changes applied\n"
							tenantProvenance = ""
						}
						if lifecycle == "dry-run" {
							header = "dry run: job completion\n"
							result = "Completing a listener job acknowledges its work without executing its business logic.\noutcome: preview; no changes applied\n"
						}
						verbose := ""
						if mode == "verbose" && !stdin {
							verbose = "discovery: pages 1; batch size 1\n"
						}
						require.Equal(t, header+selection+tenantProvenance+scope+"selected job(s): 0\n"+verbose+result, stdout)
					}
				})
			}
		}
	}
}

// bulkCompletionTerminalArgs keeps all terminal scenarios on the real command,
// with serial execution making the expected HTTP sequence deterministic. Empty
// canonical variables preserve listener eligibility while exercising renamed input.
func bulkCompletionTerminalArgs(t *testing.T, serverURL string, stdin bool) []string {
	t.Helper()
	args := []string{"--config", writeTestConfigForVersion(t, serverURL, "8.10"), "--tenant", "tenant-a", "--no-indicator", "update", "job", "--complete", "--set-vars", `{}`, "--workers", "1"}
	if stdin {
		return append(args, "-")
	}
	return append(args, "--type", "cleanup", "--batch-size", "1")
}

// newBulkCompletionTerminalServer supplies three separate pages so a prompt
// between pages or before preparation completes cannot pass terminal acceptance.
func newBulkCompletionTerminalServer(t *testing.T, empty, partial bool) (*testx.SafeSlice[string], *httptest.Server) {
	t.Helper()
	calls := &testx.SafeSlice[string]{}
	server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveVersionCheckTopology(w, r, "8.10") {
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && r.URL.Path == "/v2/jobs/search" {
			var body struct {
				Filter map[string]any `json:"filter"`
				Page   struct {
					From int `json:"from"`
				} `json:"page"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode terminal search request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if key, ok := body.Filter["jobKey"].(string); ok {
				calls.Append("read:" + key)
				state := "CREATED"
				if partial && key == "2" {
					state = "CANCELED"
				}
				fmt.Fprintf(w, `{"items":[%s],"page":{"totalItems":1}}`, bulkCompletionRow(key, state))
				return
			}
			calls.Append("search:" + strconv.Itoa(body.Page.From))
			if empty {
				io.WriteString(w, `{"items":[],"page":{"totalItems":0}}`)
				return
			}
			if body.Page.From < 0 || body.Page.From >= 3 {
				t.Errorf("unexpected terminal discovery offset: %d", body.Page.From)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, `{"items":[%s],"page":{"totalItems":3}}`, bulkCompletionRow(strconv.Itoa(body.Page.From+1), "CREATED"))
			return
		}
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v2/jobs/") && strings.HasSuffix(r.URL.Path, "/completion") {
			calls.Append("submit:" + strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v2/jobs/"), "/completion"))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		t.Errorf("unexpected terminal workflow request: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)
	return calls, server
}

// runBulkCompletionTerminal checks the configured writer's independent file
// capture and returns redirected results without mixing them with control text.
func runBulkCompletionTerminal(t *testing.T, args []string, destination string, redirect, stdin bool, exchanges []testx.CmdTerminalExchange) (string, string, error) {
	t.Helper()
	return runJobCommandTerminal(t, "update", args, destination, redirect, stdin, exchanges)
}

// runJobCommandTerminal captures result and error streams for a job command with genuine terminal stdin.
func runJobCommandTerminal(t *testing.T, verb string, args []string, destination string, redirect, stdin bool, exchanges []testx.CmdTerminalExchange) (string, string, error) {
	t.Helper()
	encoded, err := json.Marshal(args)
	require.NoError(t, err)
	dir := t.TempDir()
	env := map[string]string{
		"C8VOLT_TERMINAL_JOB_ARGS":        string(encoded),
		"C8VOLT_TERMINAL_JOB_VERB":        verb,
		"C8VOLT_TERMINAL_JOB_DESTINATION": destination,
		"C8VOLT_TERMINAL_JOB_STDERR":      filepath.Join(dir, "stderr"),
	}
	if redirect {
		env["C8VOLT_TERMINAL_JOB_STDOUT"] = filepath.Join(dir, "stdout")
	}
	if stdin {
		env["C8VOLT_TERMINAL_JOB_STDIN"] = "1"
	}
	result := testx.NewCmdTerminalRunner().Run(t, testx.CmdTerminalRunRequest{
		ScopeTestName:         "TestJobCommandTerminalProcess",
		Env:                   env,
		Exchanges:             exchanges,
		CaptureTerminalOutput: destination == "terminal",
	})
	if !result.Supported {
		t.Skip(result.UnsupportedReason)
	}
	stderr := result.Stderr
	if destination == "terminal" {
		require.Empty(t, stderr, "diagnostics and activity must use the configured terminal writer")
		stderr = strings.ReplaceAll(result.TerminalOutput, "\r\n", "\n")
	} else if destination != "" {
		captured, err := os.ReadFile(env["C8VOLT_TERMINAL_JOB_STDERR"])
		require.NoError(t, err)
		require.Equal(t, result.Stderr, string(captured), "all control text must use the effective command error writer")
	}
	stdout := result.Stdout
	if redirect {
		require.Empty(t, stdout, "results must go to the redirected file")
		captured, err := os.ReadFile(env["C8VOLT_TERMINAL_JOB_STDOUT"])
		require.NoError(t, err)
		stdout = string(captured)
	}
	return stdout, stderr, result.Err
}

// TestJobCommandTerminalProcess runs only as an isolated helper; real
// terminal stdin and nonterminal stdout are asserted, never mocked.
func TestJobCommandTerminalProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" || os.Getenv(testx.CmdSubprocessNameEnv) != t.Name() {
		return
	}
	require.True(t, term.IsTerminal(int(os.Stdin.Fd())))
	require.False(t, term.IsTerminal(int(os.Stdout.Fd())))
	var args []string
	require.NoError(t, json.Unmarshal([]byte(os.Getenv("C8VOLT_TERMINAL_JOB_ARGS")), &args))
	root := Root()
	root.SetOut(os.Stdout)
	root.SetErr(nil)
	if path := os.Getenv("C8VOLT_TERMINAL_JOB_STDOUT"); path != "" {
		output, err := os.Create(path)
		require.NoError(t, err)
		defer output.Close()
		root.SetOut(output)
	}
	command, _, err := root.Find([]string{os.Getenv("C8VOLT_TERMINAL_JOB_VERB"), "job"})
	require.NoError(t, err)
	if destination := os.Getenv("C8VOLT_TERMINAL_JOB_DESTINATION"); destination == "terminal" {
		// The runner opens the terminal's slave descriptor for read and write.
		command.SetErr(os.Stdin)
	} else if destination != "" {
		capture, err := os.Create(os.Getenv("C8VOLT_TERMINAL_JOB_STDERR"))
		require.NoError(t, err)
		defer capture.Close()
		writer := io.MultiWriter(os.Stderr, capture)
		if destination == "configured" {
			command.SetErr(writer)
		} else {
			root.SetErr(writer)
			command.SetErr(nil)
		}
	}
	// A test-only readiness marker allows canonical EOF without introducing
	// product prompts or timing assumptions into empty stdin scenarios.
	if os.Getenv("C8VOLT_TERMINAL_JOB_STDIN") == "1" {
		fmt.Fprint(command.ErrOrStderr(), bulkCompletionTerminalReady)
	}
	root.SetArgs(args)
	if _, err := root.ExecuteC(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// TestJobProcessScopeTerminalActivity proves actual HTTP activity and the one
// durable failure record share the configured terminal without touching stdout.
func TestJobProcessScopeTerminalActivity(t *testing.T) {
	const key = "2251799813711967"
	cfg := newScopeReadFixture(t, "8.10",
		scopeReadExchange{path: "/v2/jobs/search", filter: map[string]any{"processDefinitionId": "order"}, response: scopedJobPage,
			// Hold the request past the activity writer's initial display delay.
			observe: func() { time.Sleep(650 * time.Millisecond) }},
		scopeReadExchange{path: "/v2/jobs/search", filter: map[string]any{"jobKey": key}, response: scopedJobPage},
		scopeReadExchange{path: "/v2/jobs/" + key + "/completion", status: 400, response: `{"title":"Bad Request","detail":"POST https://private.invalid body-marker lease-secret"}`},
	)
	args := []string{"--config", cfg, "--tenant", "tenant-a", "--no-version-check", "update", "job", "-b", "order", "--complete", "--auto-confirm"}
	stdout, stderr, err := runBulkCompletionTerminal(t, args, "terminal", true, false, nil)
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	require.Equal(t, 2, exitErr.ExitCode())
	require.Empty(t, stdout)
	activity, records, ok := strings.Cut(stderr, "\r")
	require.True(t, ok, stderr)
	require.Empty(t, activity)
	for _, marker := range []string{"private.invalid", "body-marker", "lease-secret", "POST", key} {
		require.NotContains(t, stderr, marker)
	}
	lastFrame := strings.LastIndex(records, "\r")
	require.GreaterOrEqual(t, lastFrame, 0)
	require.Contains(t, records[:lastFrame], "searching jobs")
	_, diagnostics := assertBulkCompletionHumanLogs(t, stdout, records[lastFrame+1:])
	require.Equal(t, [][2]string{{"ERROR", "job completion: 1 unsatisfied job(s); bad request (HTTP 400): 1"}}, bulkCompletionDiagnosticRecords(t, diagnostics, "plain-time"))
}

// TestJobProcessScopeCompletionTerminal confirms the selected batch and keeps empty scopes prompt-free.
func TestJobProcessScopeCompletionTerminal(t *testing.T) {
	definition := scopeReadExchange{path: "/v2/process-definitions/search", filter: map[string]any{"processDefinitionId": "order", "versionTag": "stable"},
		response: `{"items":[{"processDefinitionKey":"2251799813712000","processDefinitionId":"order","versionTag":"stable","tenantId":"tenant-a"}],"page":{"totalItems":1}}`}
	jobSearch := scopeReadExchange{path: "/v2/jobs/search", filter: map[string]any{"processDefinitionId": "order", "processDefinitionKey": "2251799813712000"}, response: scopedJobPage}
	recheck := scopeReadExchange{path: "/v2/jobs/search", filter: map[string]any{"jobKey": "2251799813711967"}, response: scopedJobPage}
	submit := scopeReadExchange{path: "/v2/jobs/2251799813711967/completion", status: 204}
	for _, test := range []struct {
		name, destination                                     string
		drift                                                 string
		flags                                                 []string
		empty, preview, confirm, decline, eof, auto, instance bool
	}{
		{name: "confirmed", destination: "configured", confirm: true},
		{name: "active instance listener confirmed", destination: "configured", confirm: true, instance: true},
		{name: "owner changed after approval", destination: "inherited", confirm: true, instance: true, drift: "owner"},
		{name: "native facts changed after approval", destination: "configured", confirm: true, drift: "definition"},
		{name: "declined", destination: "inherited", confirm: true, decline: true},
		{name: "instance EOF", destination: "configured", confirm: true, decline: true, eof: true, instance: true},
		{name: "quiet automation no wait", destination: "configured", flags: []string{"--quiet", "--automation", "--no-wait", "--json"}, auto: true},
		{name: "empty interactive no wait", destination: "inherited", flags: []string{"--no-wait"}, empty: true},
		{name: "empty quiet preview", destination: "configured", flags: []string{"--quiet", "--json", "--dry-run"}, empty: true, preview: true},
		{name: "empty machine no wait", destination: "inherited", flags: []string{"--json", "--no-wait", "--auto-confirm"}, empty: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var discovered, started atomic.Bool
			upstream, discoveryPage, recheckPage := definition, jobSearch, recheck
			scopeFlags := []string{"-b", "order", "--pd-version-tag", "stable"}
			scopeSummary := `bpmn-process-id="order"; pd-version-tag="stable"`
			if test.instance {
				scopeFlags = []string{"-b", "order", "--pi-state", "active", "--kind", "TASK_LISTENER", "--listener-event-type", "CANCELING"}
				scopeSummary = `kind=TASK_LISTENER; listener-event-type=CANCELING; bpmn-process-id="order"; pi-state="ACTIVE"`
				upstream = scopeReadExchange{path: "/v2/process-instances/search", filter: map[string]any{"processDefinitionId": "order", "state": "ACTIVE"},
					response: `{"items":[{"processInstanceKey":"2251799813711000","processDefinitionId":"order","state":"ACTIVE","tenantId":"tenant-a"}],"page":{"totalItems":1}}`}
				row := strings.TrimSuffix(scopedJobRow, "}") + `,"kind":"TASK_LISTENER","listenerEventType":"CANCELING"}`
				outside := strings.NewReplacer("2251799813711967", "2251799813711968", "2251799813711000", "2251799813711001").Replace(row)
				discoveryPage.filter = map[string]any{"processDefinitionId": "order", "processInstanceKey": "2251799813711000", "kind": "TASK_LISTENER", "listenerEventType": "CANCELING"}
				discoveryPage.response = `{"items":[` + row + "," + outside + `],"page":{"totalItems":2}}`
				recheckPage.response = `{"items":[` + row + `],"page":{"totalItems":1}}`
			}
			switch test.drift {
			case "owner":
				recheckPage.response = strings.Replace(recheckPage.response, "2251799813711000", "2251799813711001", 1)
			case "definition":
				recheckPage.response = strings.Replace(recheckPage.response, "2251799813712000", "2251799813712001", 1)
			}
			discoveryPage.observe = func() { discovered.Store(true) }
			recheckPage.observe = func() { started.Store(true) }
			sequence := []scopeReadExchange{upstream}
			if test.empty {
				sequence[0].response = emptyScopedPage
			} else {
				sequence = append(sequence, discoveryPage)
				if !test.decline {
					sequence = append(sequence, recheckPage)
					if test.drift == "" {
						sequence = append(sequence, submit)
					}
				}
			}
			cfg := newScopeReadFixture(t, "8.9", sequence...)
			args := []string{"--config", cfg, "--tenant", "tenant-a", "--no-indicator", "update", "job", "--complete"}
			args = append(args, scopeFlags...)
			args = append(args, test.flags...)
			prompt := ""
			var exchanges []testx.CmdTerminalExchange
			if test.confirm {
				prompt = fmt.Sprintf("You are about to complete 1 selected job(s); selection scope: tenant-a only; filters: %s. Completing a listener job acknowledges its work without executing its business logic.\nDo you want to proceed? [y/N]: ", scopeSummary)
				answer := "y"
				if test.decline {
					answer = "n"
				}
				exchanges = []testx.CmdTerminalExchange{{Prompt: prompt, Response: answer, EndOfInput: test.eof, BeforeResponse: func(stdout, stderr string) {
					require.True(t, discovered.Load(), "approval requires completed discovery")
					require.False(t, started.Load(), "job recheck must wait for approval")
					require.Empty(t, stdout)
					require.Equal(t, prompt, stderr)
				}}}
			}
			out, stderr, err := runBulkCompletionTerminal(t, args, test.destination, true, false, exchanges)
			if test.decline || test.drift != "" {
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				require.NotZero(t, exitErr.ExitCode())
			} else {
				require.NoError(t, err, stderr)
			}
			if slices.Contains(test.flags, "--json") {
				require.Empty(t, stderr)
				envelope := decodeBulkCompletionEnvelope(t, out)
				report := requireJSONObject(t, envelope["payload"])
				switch {
				case test.preview:
					require.Equal(t, "succeeded", envelope["outcome"])
					require.Equal(t, []any{}, report["candidates"])
					require.NotContains(t, report, "outcomes")
				case test.empty:
					require.Equal(t, "succeeded", envelope["outcome"])
					require.Equal(t, []any{}, report["outcomes"])
					require.NotContains(t, report, "candidates")
				case test.auto:
					require.Equal(t, "accepted", envelope["outcome"])
					require.Len(t, report["outcomes"], 1)
				}
				if test.empty {
					require.Equal(t, float64(0), report["pageCount"])
				}
				return
			}
			require.Empty(t, out)
			require.True(t, strings.HasPrefix(stderr, prompt), stderr)
			messages, errors := assertBulkCompletionHumanLogs(t, out, strings.TrimPrefix(stderr, prompt))
			if test.empty {
				require.Equal(t, "job completion\nfilters: bpmn-process-id=\"order\"; pd-version-tag=\"stable\"\nconfigured tenant: none\n--tenant \"tenant-a\" sets the tenant filter\nselection scope: tenant-a only\nselected job(s): 0\noutcome: no matching jobs; no changes applied\n", messages)
				require.Empty(t, errors)
			} else if test.decline {
				require.Equal(t, [][2]string{{"ERROR", "job completion: aborted by user; no changes applied"}}, bulkCompletionDiagnosticRecords(t, errors, "plain-time"))
			} else if test.drift != "" {
				require.Equal(t, [][2]string{{"ERROR", "job completion: 1 unsatisfied job(s); selection changed: 1"}}, bulkCompletionDiagnosticRecords(t, errors, "plain-time"))
			} else {
				require.Contains(t, messages, "outcome: finished; accepted 1")
				require.Empty(t, errors)
			}
		})
	}
}

// TestJobProcessScopeTerminalEmptyModes leaves real terminal stdin open without
// input, so an accidental prompt cannot masquerade as an immediate abort.
func TestJobProcessScopeTerminalEmptyModes(t *testing.T) {
	for _, version := range []string{"8.8", "8.9", "8.10"} {
		for _, route := range emptyJobScopes() {
			for _, mode := range []struct {
				name, destination string
				flags             []string
			}{
				{name: "normal", destination: "configured"},
				{name: "preview", destination: "inherited", flags: []string{"--dry-run"}},
				{name: "no wait", destination: "inherited", flags: []string{"--no-wait"}},
				{name: "quiet", destination: "configured", flags: []string{"--quiet", "--auto-confirm"}},
				{name: "quiet preview JSON", destination: "configured", flags: []string{"--quiet", "--json", "--dry-run"}},
				{name: "automation JSON", destination: "inherited", flags: []string{"--automation", "--json", "--no-wait"}},
				{name: "auto-confirm JSON", destination: "configured", flags: []string{"--auto-confirm", "--json"}},
			} {
				t.Run(version+"/"+route.name+"/"+mode.name, func(t *testing.T) {
					cfg := newScopeReadFixture(t, version, route.exchanges...)
					args := append([]string{"--config", cfg, "--tenant", "tenant-a", "--no-indicator", "update", "job", "--complete"}, route.flags...)
					stdout, stderr, err := runBulkCompletionTerminal(t, append(args, mode.flags...), mode.destination, true, false, nil)
					require.NoError(t, err, stderr)
					preview := slices.Contains(mode.flags, "--dry-run")
					if slices.Contains(mode.flags, "--json") {
						require.Empty(t, stderr)
						envelope := decodeBulkCompletionEnvelope(t, stdout)
						require.Equal(t, "succeeded", envelope["outcome"])
						payload := requireJSONObject(t, envelope["payload"])
						require.Equal(t, route.jobPages, payload["pageCount"])
						require.Equal(t, float64(0), payload["observedCount"])
						require.Equal(t, "exhausted", payload["completionReason"])
						require.Equal(t, map[string]any{"selected": float64(0), "accepted": float64(0), "completed": float64(0), "unsatisfied": float64(0), "notStarted": float64(0)}, payload["counts"])
						if preview {
							require.Equal(t, "preview", payload["status"])
							require.Equal(t, []any{}, payload["candidates"])
							require.NotContains(t, payload, "outcomes")
						} else {
							require.Equal(t, "finished", payload["status"])
							require.Equal(t, []any{}, payload["outcomes"])
							require.NotContains(t, payload, "candidates")
						}
						return
					}
					messages, diagnostics := assertBulkCompletionHumanLogs(t, stdout, stderr)
					require.Empty(t, diagnostics)
					if slices.Contains(mode.flags, "--quiet") {
						require.Empty(t, messages)
						return
					}
					header, result := "job completion\n", "outcome: no matching jobs; no changes applied\n"
					if preview {
						header = "dry run: job completion\n"
						result = "Completing a listener job acknowledges its work without executing its business logic.\noutcome: preview; no changes applied\n"
					}
					require.Equal(t, header+"filters: "+route.summary+"\nconfigured tenant: none\n--tenant \"tenant-a\" sets the tenant filter\nselection scope: tenant-a only\nselected job(s): 0\n"+result, messages)
				})
			}
		}
	}
}

// TestJobProcessScopeTerminalLateFailure proves an earlier match grants no
// permission to prompt or mutate when later discovery fails.
func TestJobProcessScopeTerminalLateFailure(t *testing.T) {
	for _, route := range []struct {
		name, version, path, row string
		flags                    []string
		candidates               int
	}{
		{name: "native jobs", version: "8.9", path: "/v2/jobs/search", row: scopedJobRow, flags: []string{"-b", "order"}, candidates: 1},
		{name: "definition metadata", version: "8.8", path: "/v2/process-definitions/search", flags: []string{"-b", "order", "--pd-version-tag", "stable"},
			row: `{"processDefinitionKey":"2251799813712000","processDefinitionId":"order","versionTag":"stable","tenantId":"tenant-a"}`},
		{name: "instance membership", version: "8.10", path: "/v2/process-instances/search", flags: []string{"--pi-state", "active"},
			row: `{"processInstanceKey":"2251799813711000","state":"ACTIVE","tenantId":"tenant-a"}`},
	} {
		for _, machine := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/json=%t", route.name, machine), func(t *testing.T) {
				cfg := newScopeReadFixture(t, route.version,
					scopeReadExchange{path: route.path, response: `{"items":[` + route.row + `],"page":{"totalItems":2,"endCursor":"more"}}`},
					scopeReadExchange{path: route.path, after: "more", status: 503, response: `{"title":"Service Unavailable","detail":"POST https://private.invalid body-marker lease-secret"}`},
				)
				args := append([]string{"--config", cfg, "--tenant", "tenant-a", "--no-indicator", "update", "job", "--complete"}, route.flags...)
				destination := "configured"
				if machine {
					args = append(args, "--json", "--automation", "--no-wait")
					destination = "inherited"
				}
				stdout, stderr, err := runBulkCompletionTerminal(t, args, destination, true, false, nil)
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				require.Equal(t, exitcode.Unavailable, exitErr.ExitCode())
				if machine {
					require.Empty(t, stderr)
					envelope := decodeBulkCompletionEnvelope(t, stdout)
					require.Equal(t, "failed", envelope["outcome"])
					require.Equal(t, "unavailable", envelope["class"])
					payload := requireJSONObject(t, envelope["payload"])
					require.Equal(t, "preparation_failed", payload["status"])
					require.NotContains(t, payload, "outcomes")
					items := payload["candidates"].([]any)
					require.Len(t, items, route.candidates)
					if route.candidates == 1 {
						require.Equal(t, "2251799813711967", requireJSONObject(t, items[0])["key"])
					}
				} else {
					messages, diagnostics := assertBulkCompletionHumanLogs(t, stdout, stderr)
					require.Contains(t, messages, fmt.Sprintf("preparation incomplete: %d observed candidate job(s); no changes applied", route.candidates))
					require.Equal(t, [][2]string{{"ERROR", "job completion: preparation failed (unavailable); no changes applied"}}, bulkCompletionDiagnosticRecords(t, diagnostics, "plain-time"))
					for _, marker := range []string{"POST", "private.invalid", "body-marker", "lease-secret", "Do you want to proceed?"} {
						require.NotContains(t, stderr, marker)
					}
				}
			})
		}
	}
}

// TestJobProcessScopeTerminalIncidentLateFailure requires a later lookup even
// after finding a direct match, and proves no job requests or prompts follow it.
func TestJobProcessScopeTerminalIncidentLateFailure(t *testing.T) {
	const owner = "2251799813711000"
	const incidents = "/v2/process-instances/" + owner + "/incidents/search"
	for _, version := range []string{"8.8", "8.9", "8.10"} {
		t.Run(version, func(t *testing.T) {
			cfg := newScopeReadFixture(t, version,
				scopeReadExchange{path: "/v2/process-instances/search", response: `{"items":[{"processInstanceKey":"` + owner + `","tenantId":"tenant-a","hasIncident":true}],"page":{"totalItems":1}}`},
				scopeReadExchange{path: incidents, response: `{"items":[{"incidentKey":"2251799813711721","processInstanceKey":"` + owner + `","tenantId":"tenant-a","state":"ACTIVE","errorType":"JOB_NO_RETRIES","errorMessage":"blocked"}],"page":{"totalItems":2,"endCursor":"later-incident"}}`},
				scopeReadExchange{path: incidents, after: "later-incident", status: http.StatusServiceUnavailable,
					response: `{"title":"Service Unavailable","detail":"POST https://private.invalid body-marker lease-secret"}`},
			)
			args := []string{"--config", cfg, "--tenant", "tenant-a", "--no-indicator", "update", "job", "--complete", "--direct-incidents-only", "--incident-error-message", "blocked"}
			stdout, stderr, err := runBulkCompletionTerminal(t, args, "configured", true, false, nil)
			var exitErr *exec.ExitError
			require.ErrorAs(t, err, &exitErr)
			require.Equal(t, exitcode.Unavailable, exitErr.ExitCode(), stderr)
			messages, diagnostics := assertBulkCompletionHumanLogs(t, stdout, stderr)
			require.Contains(t, messages, "preparation incomplete: 0 observed candidate job(s); no changes applied")
			require.Equal(t, [][2]string{{"ERROR", "job completion: preparation failed (unavailable); no changes applied"}}, bulkCompletionDiagnosticRecords(t, diagnostics, "plain-time"))
			for _, marker := range []string{"Do you want to proceed?", "POST", "private.invalid", "body-marker", "lease-secret", "later-incident"} {
				require.NotContains(t, stderr, marker)
			}
		})
	}
}

// TestJobProcessScopeTerminalMalformedDiscovery requires explicit, consistent
// exhaustion before inspection, count, or completion can succeed.
func TestJobProcessScopeTerminalMalformedDiscovery(t *testing.T) {
	const owner = "2251799813711000"
	const jobs = "/v2/jobs/search"
	const incidents = "/v2/process-instances/" + owner + "/incidents/search"
	instance := scopeReadExchange{path: "/v2/process-instances/search", response: `{"items":[{"processInstanceKey":"` + owner + `","tenantId":"tenant-a","hasIncident":true}],"page":{"totalItems":1}}`}
	const match = `{"incidentKey":"2251799813711721","processInstanceKey":"` + owner + `","tenantId":"tenant-a","state":"ACTIVE","errorMessage":"blocked"}`
	incidentFlags := []string{"--direct-incidents-only", "--incident-error-message", "blocked"}
	for _, tt := range []struct {
		name, version string
		flags         []string
		exchanges     []scopeReadExchange
		candidates    int
	}{
		{name: "first job page without metadata", version: "8.8", flags: []string{"-b", "order"},
			exchanges: []scopeReadExchange{{path: jobs, response: `{"items":[]}`}}},
		{name: "late capped job page without a total", version: "8.9", flags: []string{"-b", "order"}, candidates: 1,
			exchanges: []scopeReadExchange{
				{path: jobs, response: `{"items":[` + scopedJobRow + `],"page":{"totalItems":1,"hasMoreTotalItems":true,"endCursor":"more"}}`},
				{path: jobs, after: "more", response: `{"items":[],"page":{"hasMoreTotalItems":true}}`},
			}},
		{name: "later incident page with a null total", version: "8.10", flags: incidentFlags,
			exchanges: []scopeReadExchange{
				instance,
				{path: incidents, response: `{"items":[` + match + `],"page":{"totalItems":2,"endCursor":"more"}}`},
				{path: incidents, after: "more", response: `{"items":[],"page":{"totalItems":null}}`},
			}},
		{name: "capped terminal incident page at the lower bound", version: "8.10", flags: incidentFlags,
			exchanges: []scopeReadExchange{
				instance,
				{path: incidents, response: `{"items":[` + match + `],"page":{"totalItems":1,"hasMoreTotalItems":true,"endCursor":"more"}}`},
				{path: incidents, after: "more", response: `{"items":[],"page":{"totalItems":1,"hasMoreTotalItems":true}}`},
			}},
		{name: "later incident total contradicts the first total", version: "8.10", flags: incidentFlags,
			exchanges: []scopeReadExchange{
				instance,
				{path: incidents, response: `{"items":[` + match + `],"page":{"totalItems":2,"endCursor":"more"}}`},
				{path: incidents, after: "more", response: `{"items":[],"page":{"totalItems":1}}`},
			}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, mode := range []struct {
				name, verb string
				flags      []string
			}{
				{name: "JSON read", verb: "get", flags: []string{"--json"}},
				{name: "count", verb: "get", flags: []string{"--total"}},
				{name: "JSON completion", verb: "update", flags: []string{"--complete", "--json", "--automation", "--no-wait"}},
				{name: "interactive completion", verb: "update", flags: []string{"--complete"}},
			} {
				t.Run(mode.name, func(t *testing.T) {
					cfg := newScopeReadFixture(t, tt.version, tt.exchanges...)
					args := append([]string{"--config", cfg, "--tenant", "tenant-a", "--no-indicator", mode.verb, "job"}, tt.flags...)
					stdout, stderr, err := runJobCommandTerminal(t, mode.verb, append(args, mode.flags...), "configured", true, false, nil)
					var exitErr *exec.ExitError
					require.ErrorAs(t, err, &exitErr)
					require.Equal(t, exitcode.Error, exitErr.ExitCode(), stdout+stderr)
					switch mode.name {
					case "JSON read":
						require.Empty(t, stderr)
						envelope := decodeScopedJobEnvelope(t, stdout)
						require.Equal(t, OutcomeFailed, envelope.Outcome)
						require.Equal(t, "malformed_response", envelope.Class)
						if tt.candidates > 0 {
							require.Len(t, envelope.Payload.Items, 1)
							require.Equal(t, "2251799813711967", envelope.Payload.Items[0].Key)
						} else {
							require.Empty(t, envelope.Payload.Items)
						}
					case "count":
						require.Empty(t, stdout)
						require.Equal(t, [][2]string{{"ERROR", "get jobs total: malformed response"}}, bulkCompletionDiagnosticRecords(t, stderr, "plain-time"))
					case "JSON completion":
						require.Empty(t, stderr)
						envelope := decodeBulkCompletionEnvelope(t, stdout)
						require.Equal(t, "failed", envelope["outcome"])
						require.Equal(t, "malformed_response", envelope["class"])
						payload := requireJSONObject(t, envelope["payload"])
						require.Equal(t, "preparation_failed", payload["status"])
						require.NotContains(t, payload, "outcomes")
						require.Len(t, payload["candidates"], tt.candidates)
						if tt.candidates > 0 {
							require.Equal(t, "2251799813711967", requireJSONObject(t, payload["candidates"].([]any)[0])["key"])
						}
					default:
						require.NotContains(t, stderr, "Do you want to proceed?")
						messages, diagnostics := assertBulkCompletionHumanLogs(t, stdout, stderr)
						require.Contains(t, messages, fmt.Sprintf("preparation incomplete: %d observed candidate job(s); no changes applied", tt.candidates))
						require.Equal(t, [][2]string{{"ERROR", "job completion: preparation failed (malformed response); no changes applied"}}, bulkCompletionDiagnosticRecords(t, diagnostics, "plain-time"))
					}
				})
			}
		})
	}
}
