// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/grafvonb/c8volt/testx"
	"github.com/stretchr/testify/require"
)

const purgeListenerDefinitionKey = "2251799813685123"
const purgeListenerOwnerKey = "2251799813685321"

const purgeListenerPrompt = "process-definition purge: 1 candidate process definition(s), 1 affected process instance(s) across 1 root(s) will be deleted. Completing CANCELING task listeners skips their handler logic. Cancellation can create more listener jobs after confirmation.\nDo you want to proceed? [y/N]: "
const purgeListenerPreviewNotice = "Completing CANCELING task listeners skips their handler logic. Cancellation can create more listener jobs after this preview."
const purgeListenerBackendDetail = "POST https://private.invalid/listener body-only-secret resource-key-702 token=password"

// TestPurgeSkipListenersForceDependency verifies the invalid-input exit comes
// before version checks, discovery or prompts even on unattended invocations.
func TestPurgeSkipListenersForceDependency(t *testing.T) {
	var calls atomic.Int32
	server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)
	cfg := definitionDeleteLogConfig(t, server.URL, "plain-time", false)
	for _, mode := range []string{"--dry-run", "--auto-confirm", "--automation"} {
		t.Run(mode, func(t *testing.T) {
			args, err := json.Marshal([]string{"ops", "purge", "apd", "--skip-listeners", mode})
			require.NoError(t, err)
			stdout, stderr, err := testx.RunCmdSubprocessSeparate(t, "TestOpsPurgeAllProcessDefinitionsCommandHelper", map[string]string{
				"C8VOLT_TEST_ALL_PD_PURGE_ARGS": string(args), "C8VOLT_TEST_CONFIG": cfg,
			})
			var exitErr *exec.ExitError
			require.ErrorAs(t, err, &exitErr)
			require.Equal(t, 2, exitErr.ExitCode(), stdout+stderr)
			require.Empty(t, stdout)
			require.Regexp(t, `^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} ERROR invalid input: missing dependent flags: --skip-listeners requires --force\n$`, stderr)
			require.Zero(t, calls.Load())
		})
	}
}

// purgeListenerCommandFixture exposes one approved root and scripted listener
// work. Every unrecognized endpoint fails, including implicit expansion.
type purgeListenerCommandFixture struct {
	mu                                             sync.Mutex
	sparse, noFamily, rejectJobs                   bool
	canceled, completed, deleted                   bool
	round, plans, definitionReads, definitionPages int
	events                                         testx.SafeSlice[string]
}

// serve records mutations and the observations that release history deletion.
func (f *purgeListenerCommandFixture) serve(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	if serveVersionCheckTopology(w, r, "8.10") {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	const empty = `{"items":[],"page":{"totalItems":0}}`
	definition := opsAllProcessDefinitionsPurgeDefinitionJSON(purgeListenerDefinitionKey, "invoice", 1)
	state := "ACTIVE"
	if f.completed && !f.rejectJobs {
		state = "TERMINATED"
	}
	row := opsAllProcessDefinitionsPurgeProcessInstanceJSON(purgeListenerOwnerKey, purgeListenerOwnerKey, purgeListenerDefinitionKey, state)
	page := func(items ...string) {
		fmt.Fprintf(w, `{"items":[%s],"page":{"totalItems":%d}}`, strings.Join(items, ","), len(items))
	}
	job := func(key, state string) string {
		return fmt.Sprintf(`{"jobKey":%q,"processInstanceKey":%q,"tenantId":"tenant","kind":"TASK_LISTENER","listenerEventType":"CANCELING","state":%q}`, key, purgeListenerOwnerKey, state)
	}
	switch r.Method + " " + r.URL.Path {
	case "POST /v2/process-definitions/search":
		f.definitionPages++
		var body struct{ Page map[string]any }
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.True(t, f.sparse)
		if body.Page["after"] == nil {
			io.WriteString(w, `{"items":[],"page":{"totalItems":1,"endCursor":"sparse"}}`)
		} else {
			require.Equal(t, "sparse", body.Page["after"])
			page(definition)
		}
	case "GET /v2/process-definitions/" + purgeListenerDefinitionKey:
		f.definitionReads++
		if f.deleted {
			w.WriteHeader(http.StatusNotFound)
			f.events.Append("confirm definitions")
			io.WriteString(w, "{}")
		} else {
			io.WriteString(w, definition)
		}
	case "POST /v2/process-instances/search":
		var body struct{ Filter, Page map[string]any }
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		if parent := body.Filter["parentProcessInstanceKey"]; parent != nil {
			require.Equal(t, purgeListenerOwnerKey, parent)
			require.False(t, f.canceled, "execution may not rediscover approved children")
			io.WriteString(w, empty)
			return
		}
		require.Equal(t, purgeListenerDefinitionKey, body.Filter["processDefinitionKey"])
		stateFilter := body.Filter["state"]
		union, _ := stateFilter.(map[string]any)
		switch {
		case f.noFamily:
			io.WriteString(w, empty)
		case body.Page["limit"] != float64(1):
			require.False(t, f.canceled, "execution may not rediscover approved seeds")
			f.plans++
			page(row)
		case f.canceled && union["$in"] != nil:
			f.events.Append("drain")
			require.True(t, f.completed)
			require.Equal(t, 2, f.round)
			io.WriteString(w, empty)
		case !f.canceled && (stateFilter == "ACTIVE" || union["$in"] != nil):
			page(row)
		default:
			io.WriteString(w, empty)
		}
	case "GET /v2/process-instances/" + purgeListenerOwnerKey:
		io.WriteString(w, row)
	case "POST /v2/process-instances/" + purgeListenerOwnerKey + "/cancellation":
		require.False(t, f.canceled)
		f.canceled = true
		f.events.Append("cancel")
		w.WriteHeader(http.StatusAccepted)
	case "POST /v2/jobs/search":
		var body struct{ Filter map[string]any }
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.True(t, f.canceled)
		if key, exact := body.Filter["jobKey"].(string); exact {
			switch key {
			case "701":
				if f.completed {
					page(job(key, "COMPLETED"))
				} else {
					page(job(key, "CREATED"))
				}
			case "702", "703":
				require.True(t, f.rejectJobs)
				page(job(key, "CREATED"))
			default:
				t.Errorf("unexpected exact listener key %s", key)
				w.WriteHeader(http.StatusInternalServerError)
			}
			return
		}
		require.Equal(t, map[string]any{"processInstanceKey": purgeListenerOwnerKey, "kind": "TASK_LISTENER", "listenerEventType": "CANCELING"}, body.Filter)
		f.round++
		f.events.Append(fmt.Sprintf("search %d", f.round))
		switch {
		case f.round == 1:
			page(job("701", "CREATED"))
		case f.round == 2 && f.rejectJobs:
			page(job("702", "CREATED"), job("703", "CREATED"))
		case f.round == 2:
			io.WriteString(w, empty)
		default:
			t.Errorf("unexpected listener round %d", f.round)
			w.WriteHeader(http.StatusInternalServerError)
		}
	case "POST /v2/jobs/701/completion", "POST /v2/jobs/702/completion", "POST /v2/jobs/703/completion":
		key := strings.Split(r.URL.Path, "/")[3]
		var payload map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
		require.Equal(t, map[string]any{"variables": map[string]any{}}, payload)
		f.events.Append("complete " + key)
		if key == "701" {
			require.False(t, f.completed)
			f.completed = true
			w.WriteHeader(http.StatusNoContent)
		} else {
			require.True(t, f.rejectJobs)
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, `{"detail":%q}`, purgeListenerBackendDetail)
		}
	case "POST /v2/process-instances/" + purgeListenerOwnerKey + "/deletion":
		require.True(t, f.completed)
		require.False(t, f.rejectJobs)
		f.events.Append("delete history")
		w.WriteHeader(http.StatusNoContent)
	case "POST /v2/resources/" + purgeListenerDefinitionKey + "/deletion":
		require.True(t, f.noFamily || (f.completed && !f.rejectJobs))
		f.events.Append("delete definitions")
		f.deleted = true
		fmt.Fprintf(w, `{"resourceKey":%q,"batchOperation":null}`, purgeListenerDefinitionKey)
	default:
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// purgeListenerCommandPayload verifies that exactly one shared envelope is emitted.
func purgeListenerCommandPayload(t *testing.T, stdout, outcome string) (map[string]any, map[string]any) {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(stdout))
	var envelope map[string]any
	require.NoError(t, decoder.Decode(&envelope), stdout)
	require.ErrorIs(t, decoder.Decode(new(any)), io.EOF)
	require.Equal(t, outcome, envelope["outcome"])
	require.NotContains(t, strings.ToLower(stdout), "approvedplan")
	return envelope, requireJSONObject(t, envelope["payload"])
}

// TestPurgeSkipListenersCommandConsent verifies that the same approved scope is
// used after terminal consent, with no second discovery or confirmation.
func TestPurgeSkipListenersCommandConsent(t *testing.T) {
	for _, tc := range []struct {
		name, alias, destination, response string
		flags                              []string
		prompt, eof, abort, preview, empty bool
		sparse                             bool
	}{
		{name: "preview", alias: "all-pds", destination: "configured", preview: true, flags: []string{"--dry-run", "--quiet"}},
		{name: "yes", alias: "apd", destination: "inherited", prompt: true, response: "yes", sparse: true},
		{name: "no", alias: "all-pds", destination: "configured", prompt: true, response: "n", abort: true},
		{name: "default no", alias: "apd", destination: "inherited", prompt: true, abort: true},
		{name: "EOF", alias: "apd", destination: "configured", prompt: true, eof: true, abort: true},
		{name: "auto confirm", alias: "all-pds", destination: "configured", flags: []string{"--auto-confirm"}},
		{name: "yes with no families", alias: "all-pds", destination: "configured", prompt: true, response: "y", empty: true},
		{name: "automation with no families", alias: "apd", destination: "inherited", empty: true, flags: []string{"--automation"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &purgeListenerCommandFixture{sparse: tc.sparse, noFamily: tc.empty}
			server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.serve(t, w, r) }))
			t.Cleanup(server.Close)
			reportPath := filepath.Join(t.TempDir(), "audit.json")
			args := []string{"--config", definitionDeleteLogConfig(t, server.URL, "plain-time", false), "ops", "purge", tc.alias,
				"--force", "--skip-listeners", "--no-wait", "--json", "--report-file", reportPath}
			if tc.sparse {
				args = append(args, "-b", "invoice")
			} else {
				args = append(args, "--key", purgeListenerDefinitionKey)
			}
			args = append(args, tc.flags...)
			var exchanges []testx.CmdTerminalExchange
			prompt := purgeListenerPrompt
			if tc.empty {
				prompt = "process-definition purge: 1 candidate process definition(s), 0 affected process instance(s) will be deleted.\nDo you want to proceed? [y/N]: "
			}
			if tc.prompt {
				exchanges = []testx.CmdTerminalExchange{{
					Prompt: prompt, Response: tc.response, EndOfInput: tc.eof,
					BeforeResponse: func(stdout, stderr string) {
						require.Empty(t, stdout)
						require.Empty(t, f.events.Snapshot(), "the reviewed workflow must wait for consent")
					},
				}}
			}
			stdout, stderr, err := runDefinitionDeleteTerminal(t, args, tc.destination, exchanges)
			if tc.prompt {
				require.Equal(t, prompt, stderr)
			} else {
				require.Empty(t, stderr)
			}
			outcome := "succeeded"
			if tc.abort {
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				require.Equal(t, 1, exitErr.ExitCode())
				outcome = "failed"
			} else {
				require.NoError(t, err, stdout)
			}
			envelope, payload := purgeListenerCommandPayload(t, stdout, outcome)
			listeners := requireJSONObject(t, payload["listeners"])
			deletion := requireJSONObject(t, payload["deletion"])
			request := requireJSONObject(t, payload["request"])
			require.Equal(t, true, request["skipListeners"])
			require.Equal(t, true, request["noWait"])
			require.NotContains(t, request, "discoveredCandidateProcessDefinitionKeys")
			var report map[string]any
			require.NoError(t, json.Unmarshal([]byte(readReportFile(t, reportPath)), &report))
			require.Equal(t, "ops.all-process-definitions.v1", report["schemaVersion"])
			require.Equal(t, true, report["skipListeners"])
			require.Equal(t, true, report["noWait"])
			require.Equal(t, listeners, requireJSONObject(t, payload["report"])["listeners"])
			require.Equal(t, listeners, report["listeners"])
			require.Equal(t, deletion, report["deletion"])
			require.Contains(t, fmt.Sprint(payload["notices"]), purgeListenerPreviewNotice)
			f.mu.Lock()
			defer f.mu.Unlock()
			exactReads := 2 // Direct selection and impact confirmation.
			if tc.sparse {
				exactReads-- // Sparse selection comes from two pages.
				require.Equal(t, 2, f.definitionPages)
			} else {
				require.Zero(t, f.definitionPages)
			}
			if !tc.preview && !tc.abort {
				exactReads++ // Resource deletion verifies the frozen definition key.
			}
			require.Equal(t, exactReads, f.definitionReads)
			if tc.empty {
				require.Zero(t, f.plans)
				require.Equal(t, "skipped", listeners["status"])
				require.Equal(t, []string{"delete definitions"}, f.events.Snapshot())
				return
			}
			require.Equal(t, 1, f.plans)
			require.EqualValues(t, 1, listeners["rootCount"])
			require.EqualValues(t, 1, listeners["instanceCount"])
			switch {
			case tc.abort:
				require.Equal(t, "local_precondition", envelope["class"])
				require.Equal(t, "confirmation_failed", deletion["status"])
				require.Equal(t, "skipped", listeners["status"])
				require.NotContains(t, listeners, "items")
				require.Empty(t, f.events.Snapshot())
			case tc.preview:
				require.Equal(t, "planned", listeners["status"])
				require.NotContains(t, listeners, "items")
				require.NotContains(t, deletion, "submitted")
				require.Empty(t, f.events.Snapshot())
			default:
				require.Equal(t, "confirmed", listeners["status"])
				require.Equal(t, "submitted", deletion["historyStatus"])
				require.Equal(t, "submitted", deletion["status"])
				require.Equal(t, []string{"cancel", "search 1", "complete 701", "search 2", "drain", "delete history", "delete definitions"}, f.events.Snapshot())
			}
		})
	}
}

// TestPurgeSkipListenersCommandHumanOutput proves that summaries and verbose
// outcomes go through the selected logger and respect its severity threshold.
func TestPurgeSkipListenersCommandHumanOutput(t *testing.T) {
	for _, format := range []string{"plain-time", "json"} {
		for _, tc := range []struct {
			name, destination            string
			flags                        []string
			preview, verbose, suppressed bool
		}{
			{name: "preview", destination: "configured", preview: true, flags: []string{"--dry-run"}},
			{name: "success", destination: "inherited"},
			{name: "verbose", destination: "configured", verbose: true, flags: []string{"--verbose"}},
			{name: "WARN", destination: "inherited", suppressed: true, flags: []string{"--verbose", "--log-level", "warn"}},
			{name: "quiet", destination: "configured", suppressed: true, flags: []string{"--verbose", "--quiet"}},
		} {
			t.Run(format+"/"+tc.name, func(t *testing.T) {
				f := &purgeListenerCommandFixture{}
				server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.serve(t, w, r) }))
				t.Cleanup(server.Close)
				args := []string{"--config", definitionDeleteLogConfig(t, server.URL, format, false), "ops", "purge", "all-process-definitions",
					"--key", purgeListenerDefinitionKey, "--force", "--skip-listeners", "--no-wait", "--auto-confirm"}
				stdout, stderr, err := runDefinitionDeleteTerminal(t, append(args, tc.flags...), tc.destination, nil)
				require.NoError(t, err, stdout+stderr)
				require.Empty(t, stdout)
				var infos []string
				for _, record := range bulkCompletionDiagnosticRecords(t, stderr, format) {
					require.Contains(t, []string{"INFO", "WARN"}, record[0])
					if record[0] == "INFO" {
						infos = append(infos, record[1])
					}
				}
				outcome := "cancellation listener: jobKey=701 processInstanceKey=" + purgeListenerOwnerKey + " submission=accepted observation=completed"
				if tc.suppressed {
					require.Empty(t, infos, stderr)
					require.NotContains(t, stderr, outcome)
				} else if tc.preview {
					require.Contains(t, infos, "cancellation listener scope: 1 affected process instance(s) across 1 root(s)")
					require.Contains(t, infos, purgeListenerPreviewNotice)
					require.Empty(t, f.events.Snapshot())
				} else {
					require.Equal(t, 1, strings.Count(stderr, "cancellation listeners: confirmed (2 completed search round(s), 1 attempted, 1 accepted, 1 observed completed)"))
					require.Contains(t, infos, "process-instance history deletion: submitted")
					if tc.verbose {
						require.Contains(t, infos, outcome)
					} else {
						require.NotContains(t, stderr, "jobKey=701")
					}
				}
			})
		}
	}
}

// TestPurgeSkipListenersCommandFailureOutput checks partial evidence and compact
// configured diagnostics after one accepted completion and two rejected jobs.
func TestPurgeSkipListenersCommandFailureOutput(t *testing.T) {
	for _, format := range []string{"plain-time", "json"} {
		for i, tc := range []struct {
			name                      string
			flags                     []string
			configDebug, debug, quiet bool
			machine                   bool
		}{
			{name: "normal"},
			{name: "verbose", flags: []string{"--verbose"}},
			{name: "quiet", flags: []string{"--quiet"}, quiet: true},
			{name: "debug flag", flags: []string{"--debug"}, debug: true},
			{name: "configured debug", configDebug: true, debug: true},
			{name: "quiet JSON", flags: []string{"--quiet", "--json"}, quiet: true, machine: true},
		} {
			t.Run(format+"/"+tc.name, func(t *testing.T) {
				f := &purgeListenerCommandFixture{rejectJobs: true}
				server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.serve(t, w, r) }))
				t.Cleanup(server.Close)
				reportPath := filepath.Join(t.TempDir(), "failed.json")
				args := []string{"--config", definitionDeleteLogConfig(t, server.URL, format, tc.configDebug), "ops", "purge", "all-process-definitions",
					"--key", purgeListenerDefinitionKey, "--force", "--skip-listeners", "--no-wait", "--auto-confirm", "--workers", "1", "--report-file", reportPath}
				destination := "configured"
				if i%2 == 1 {
					destination = "inherited"
				}
				stdout, stderr, err := runDefinitionDeleteTerminal(t, append(args, tc.flags...), destination, nil)
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				require.Equal(t, 2, exitErr.ExitCode(), stdout+stderr)
				require.Equal(t, []string{"cancel", "search 1", "complete 701", "search 2", "complete 702", "complete 703"}, f.events.Snapshot())
				var errors, debug []string
				for _, record := range bulkCompletionDiagnosticRecords(t, stderr, format) {
					switch record[0] {
					case "ERROR":
						errors = append(errors, record[1])
					case "DEBUG":
						debug = append(debug, record[1])
					case "INFO", "WARN":
						require.False(t, tc.quiet)
					default:
						t.Errorf("unexpected severity %s", record[0])
					}
				}
				for _, secret := range []string{"body-only-secret", "private.invalid", "resource-key-702", "token=password"} {
					require.NotContains(t, stderr, secret)
				}
				if tc.debug {
					require.Contains(t, strings.Join(debug, "\n"), "POST /v2/jobs/702/completion")
					require.Contains(t, strings.Join(debug, "\n"), "status=400")
				} else {
					require.Empty(t, debug)
					require.NotContains(t, stderr, server.URL)
					require.NotContains(t, stderr, "POST")
					require.NotContains(t, stderr, "/v2/jobs/")
				}
				var audit map[string]any
				require.NoError(t, json.Unmarshal([]byte(readReportFile(t, reportPath)), &audit))
				listeners := requireJSONObject(t, audit["listeners"])
				require.Equal(t, "blocked", listeners["status"])
				require.Equal(t, "listener_completion", listeners["blocker"])
				require.EqualValues(t, 3, listeners["attemptedCount"])
				require.EqualValues(t, 1, listeners["acceptedCount"])
				require.EqualValues(t, 1, listeners["observedCompletedCount"])
				rows, ok := listeners["items"].([]any)
				require.True(t, ok)
				require.Len(t, rows, 3)
				for i, key := range []string{"701", "702", "703"} {
					row := requireJSONObject(t, rows[i])
					require.Equal(t, key, row["jobKey"])
					require.Equal(t, purgeListenerOwnerKey, row["processInstanceKey"])
					if i == 0 {
						require.Equal(t, "accepted", row["submission"])
						require.Equal(t, "completed", row["observation"])
					} else {
						require.Equal(t, "rejected", row["submission"])
					}
				}
				deletion := requireJSONObject(t, audit["deletion"])
				require.Equal(t, "skipped", deletion["historyStatus"])
				for _, absent := range []string{"historyStarted", "submitted", "items", "submittedProcessDefinitionKeys"} {
					require.NotContains(t, deletion, absent)
				}
				if tc.machine {
					require.Empty(t, stderr)
					envelope, payload := purgeListenerCommandPayload(t, stdout, "invalid")
					require.Equal(t, "invalid_input", envelope["class"])
					require.Contains(t, fmt.Sprint(envelope["detail"]), purgeListenerBackendDetail)
					require.Equal(t, listeners, payload["listeners"])
					require.Equal(t, deletion, payload["deletion"])
				} else {
					require.Empty(t, stdout)
					require.Equal(t, []string{"process-definition purge failed during listener completion (2 completed search round(s), 3 attempted, 1 accepted, 1 observed completed). deletion requests started (history false, definitions 0). gateway HTTP 400: request rejected; check the selected profile and service configuration"}, errors)
				}
			})
		}
	}
}
