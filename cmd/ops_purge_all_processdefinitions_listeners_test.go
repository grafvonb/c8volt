// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/grafvonb/c8volt/internal/exitcode"
	"github.com/grafvonb/c8volt/testx"
	"github.com/stretchr/testify/require"
)

const purgeListenerDefinitionKey = "2251799813685123"
const purgeListenerOwnerKey = "2251799813685321"
const purgeListenerChildKey = "2251799813685322"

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
	version, failAt                                string
	nested, workerWins, deferred                   bool
	canceled, completed, deleted                   bool
	retryCode                                      int
	reconciled                                     bool
	secondCompleted                                bool
	historyDeleted                                 map[string]bool
	interruptReady                                 chan struct{}
	observed                                       map[string]string
	round, plans, definitionReads, definitionPages int
	events                                         testx.SafeSlice[string]
}

// serve records mutations and the observations that release history deletion.
func (f *purgeListenerCommandFixture) serve(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	version := f.version
	if version == "" {
		version = "8.10"
	}
	if serveVersionCheckTopology(w, r, version) {
		return
	}
	if version == "8.8" {
		t.Errorf("unsupported purge issued %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	const empty = `{"items":[],"page":{"totalItems":0}}`
	definition := opsAllProcessDefinitionsPurgeDefinitionJSON(purgeListenerDefinitionKey, "invoice", 1)
	state := "ACTIVE"
	if f.nested && version == "8.10" {
		state = "SUSPENDED"
	}
	if f.canceled && f.retryCode == http.StatusConflict {
		state = "ACTIVE"
	}
	if f.nested && f.secondCompleted || !f.nested && f.completed && !f.rejectJobs {
		state = "TERMINATED"
	}
	rootState := state
	if f.canceled && f.failAt == "root deadline" {
		rootState = "ACTIVE"
	}
	if f.canceled && f.retryCode == http.StatusNotFound && f.failAt != "active 404" && f.failAt != "root deadline" {
		rootState = "TERMINATED"
	}
	row := opsAllProcessDefinitionsPurgeProcessInstanceJSON(purgeListenerOwnerKey, purgeListenerOwnerKey, purgeListenerDefinitionKey, rootState)
	seed := row
	if f.nested {
		row = opsAllProcessDefinitionsPurgeProcessInstanceJSON(purgeListenerOwnerKey, purgeListenerOwnerKey, "10", rootState)
		child := opsAllProcessDefinitionsPurgeProcessInstanceJSON(purgeListenerChildKey, purgeListenerOwnerKey, purgeListenerDefinitionKey, state)
		seed = strings.TrimSuffix(child, "}") + fmt.Sprintf(`,"parentProcessInstanceKey":%q}`, purgeListenerOwnerKey)
	}
	write := func(body string) {
		_, err := io.WriteString(w, body)
		require.NoError(t, err)
	}
	page := func(items ...string) {
		write(fmt.Sprintf(`{"items":[%s],"page":{"totalItems":%d}}`, strings.Join(items, ","), len(items)))
	}
	job := func(key, state string) string {
		owner := purgeListenerOwnerKey
		if f.nested && key == "701" {
			owner = purgeListenerChildKey
		}
		return fmt.Sprintf(`{"jobKey":%q,"processInstanceKey":%q,"tenantId":"tenant","kind":"TASK_LISTENER","listenerEventType":"CANCELING","state":%q}`, key, owner, state)
	}
	reject := func(code int) {
		w.WriteHeader(code)
		write(fmt.Sprintf(`{"detail":%q}`, purgeListenerBackendDetail))
	}
	switch r.Method + " " + r.URL.Path {
	case "POST /v2/process-definitions/search":
		f.definitionPages++
		var body struct{ Page map[string]any }
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.True(t, f.sparse)
		if body.Page["after"] == nil {
			write(`{"items":[],"page":{"totalItems":1,"endCursor":"sparse"}}`)
		} else {
			require.Equal(t, "sparse", body.Page["after"])
			page(definition)
		}
	case "GET /v2/process-definitions/" + purgeListenerDefinitionKey:
		f.definitionReads++
		if f.deleted {
			f.events.Append("confirm definitions")
			if f.failAt == "definition visibility" {
				reject(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNotFound)
			write("{}")
		} else {
			write(definition)
		}
	case "POST /v2/process-instances/search":
		var body struct{ Filter, Page map[string]any }
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		if parent := body.Filter["parentProcessInstanceKey"]; parent != nil {
			require.False(t, f.canceled, "execution may not rediscover approved children")
			if f.nested && parent == purgeListenerOwnerKey {
				page(seed)
			} else {
				if f.nested {
					require.Equal(t, purgeListenerChildKey, parent)
				} else {
					require.Equal(t, purgeListenerOwnerKey, parent)
				}
				write(empty)
			}
			return
		}
		require.Equal(t, purgeListenerDefinitionKey, body.Filter["processDefinitionKey"])
		stateFilter := body.Filter["state"]
		union, _ := stateFilter.(map[string]any)
		switch {
		case f.noFamily:
			write(empty)
		case body.Page["limit"] != float64(1):
			require.False(t, f.canceled, "execution may not rediscover approved seeds")
			f.plans++
			if f.failAt == "planning" {
				reject(http.StatusBadRequest)
				return
			}
			page(seed)
		case f.canceled && (union["$in"] != nil || version == "8.9" && stateFilter == "ACTIVE"):
			f.events.Append("drain")
			require.True(t, f.completed)
			if f.nested {
				require.Equal(t, "TERMINATED", state)
				require.Equal(t, 6, f.round)
			} else {
				require.Equal(t, 2, f.round)
			}
			write(empty)
		case !f.canceled && (stateFilter == state || union["$in"] != nil):
			page(seed)
		default:
			write(empty)
		}
	case "GET /v2/process-instances/" + purgeListenerOwnerKey, "GET /v2/process-instances/" + purgeListenerChildKey:
		key := strings.TrimPrefix(r.URL.Path, "/v2/process-instances/")
		require.True(t, f.nested || key == purgeListenerOwnerKey)
		if f.canceled && f.retryCode != 0 && key == purgeListenerOwnerKey && !f.reconciled {
			f.reconciled = true
			f.events.Append("reconcile " + rootState)
			if f.failAt == "unreadable root" {
				reject(http.StatusForbidden)
				return
			}
		}
		if f.nested && f.canceled && f.round < 6 {
			if f.observed == nil {
				f.observed = make(map[string]string)
			}
			f.observed[key] = state
			if key == purgeListenerOwnerKey {
				f.observed[key] = rootState
			}
		}
		if f.historyDeleted[key] {
			f.events.Append("confirm history " + key)
			w.WriteHeader(http.StatusNotFound)
			write("{}")
		} else if key == purgeListenerChildKey {
			write(seed)
		} else {
			write(row)
		}
	case "POST /v2/process-instances/" + purgeListenerOwnerKey + "/cancellation":
		require.False(t, f.canceled)
		f.canceled = true
		f.events.Append("cancel")
		if f.failAt == "cancellation" {
			reject(http.StatusBadRequest)
			return
		}
		if f.retryCode != 0 {
			reject(f.retryCode)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	case "POST /v2/jobs/search":
		var body struct{ Filter, Page map[string]any }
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
				require.True(t, f.rejectJobs || f.nested && key == "702")
				if f.workerWins || f.secondCompleted {
					f.secondCompleted = true
					page(job(key, "COMPLETED"))
				} else {
					page(job(key, "CREATED"))
				}
			default:
				t.Errorf("unexpected exact listener key %s", key)
				w.WriteHeader(http.StatusInternalServerError)
			}
			return
		}
		var scope any = purgeListenerOwnerKey
		if f.nested {
			scope = map[string]any{"$in": []any{purgeListenerOwnerKey, purgeListenerChildKey}}
		}
		require.Equal(t, map[string]any{"processInstanceKey": scope, "kind": "TASK_LISTENER", "listenerEventType": "CANCELING"}, body.Filter)
		if after := body.Page["after"]; after != nil && after != "" {
			require.Equal(t, "final", after)
			require.Equal(t, "final page", f.failAt)
			require.Equal(t, 6, f.round)
			f.events.Append("search final page")
			reject(http.StatusBadRequest)
			return
		}
		if f.nested {
			require.Equal(t, map[string]string{purgeListenerOwnerKey: rootState, purgeListenerChildKey: state}, f.observed, "each search needs fresh observations of both members")
			clear(f.observed)
		}
		f.round++
		f.events.Append(fmt.Sprintf("search %d", f.round))
		if f.interruptReady != nil && f.round == 2 {
			close(f.interruptReady)
			<-r.Context().Done()
			return
		}
		switch {
		case f.nested:
			switch f.round {
			case 1, 2:
				require.NotEqual(t, "TERMINATED", state)
				write(empty)
			case 3:
				page(job("701", "CREATED"))
			case 4:
				page(job("701", "CREATED"), job("702", "CREATED"))
			case 5:
				require.Equal(t, "TERMINATED", state)
				page(job("702", "CREATED"))
			case 6:
				if f.failAt == "final page" {
					write(`{"items":[],"page":{"totalItems":1,"endCursor":"final"}}`)
				} else {
					write(empty)
				}
			default:
				t.Errorf("unexpected listener round %d", f.round)
				reject(http.StatusInternalServerError)
			}
		case f.round == 1:
			page(job("701", "CREATED"))
		case f.round == 2 && f.rejectJobs:
			page(job("702", "CREATED"), job("703", "CREATED"))
		case f.failAt == "root deadline":
			write(empty)
		case f.round == 2:
			write(empty)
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
		} else if f.nested {
			require.Equal(t, "702", key)
			require.False(t, f.secondCompleted, "never replay or submit after a worker wins")
			f.secondCompleted = true
			w.WriteHeader(http.StatusNoContent)
		} else {
			require.True(t, f.rejectJobs)
			reject(http.StatusBadRequest)
		}
	case "POST /v2/process-instances/" + purgeListenerOwnerKey + "/deletion", "POST /v2/process-instances/" + purgeListenerChildKey + "/deletion":
		require.True(t, f.completed)
		require.False(t, f.rejectJobs)
		key := strings.Split(r.URL.Path, "/")[3]
		if f.nested {
			require.Equal(t, "TERMINATED", state)
			require.Equal(t, 6, f.round)
			require.NotEqual(t, "final page", f.failAt)
			f.events.Append("delete history " + key)
		} else {
			require.Equal(t, purgeListenerOwnerKey, key)
			f.events.Append("delete history")
		}
		if f.failAt == "history conflict" {
			reject(http.StatusConflict)
			return
		}
		if f.historyDeleted == nil {
			f.historyDeleted = make(map[string]bool)
		}
		f.historyDeleted[key] = true
		w.WriteHeader(http.StatusNoContent)
	case "POST /v2/resources/" + purgeListenerDefinitionKey + "/deletion":
		require.True(t, f.noFamily || (f.completed && !f.rejectJobs))
		f.events.Append("delete definitions")
		f.deleted = true
		batch := "null"
		if f.nested && !f.deferred {
			batch = `{"batchOperationKey":"900"}`
		}
		write(fmt.Sprintf(`{"resourceKey":%q,"batchOperation":%s}`, purgeListenerDefinitionKey, batch))
	case "GET /v2/batch-operations/900":
		require.True(t, f.nested && !f.deferred && f.deleted)
		f.events.Append("confirm batch")
		write(`{"batchOperationKey":"900","state":"COMPLETED"}`)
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
				f := &purgeListenerCommandFixture{retryCode: http.StatusConflict}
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
				rootOutcome := "root cancellation: rootKey=" + purgeListenerOwnerKey + " request=failed statusCode=409 observedState=TERMINATED resolution=already_stopped"
				completion := "completion: 1 root stopped (1 root reconciled after request errors); 1 cancellation listener completed; process-instance history deletion: submitted; submitted 1 process definition (--no-wait)"
				if tc.suppressed {
					require.Empty(t, infos, stderr)
					require.NotContains(t, stderr, outcome)
					require.NotContains(t, stderr, rootOutcome)
					require.NotContains(t, stderr, completion)
				} else if tc.preview {
					require.Contains(t, infos, "cancellation listener scope: 1 affected process instance(s) across 1 root(s)")
					require.Contains(t, infos, purgeListenerPreviewNotice)
					require.Empty(t, f.events.Snapshot())
				} else {
					require.Equal(t, 1, strings.Count(stderr, completion))
					require.Condition(t, func() bool {
						for _, line := range infos {
							if strings.HasPrefix(line, completion) {
								return true
							}
						}
						return false
					})
					require.NotContains(t, stderr, "stage progress:")
					require.NotContains(t, stderr, "cancellation listeners: confirmed (")
					require.NotContains(t, stderr, "root cancellation: confirmed")
					if tc.verbose {
						require.Contains(t, infos, outcome)
						require.Contains(t, infos, rootOutcome)
					} else {
						require.NotContains(t, stderr, "jobKey=701")
						require.NotContains(t, stderr, rootOutcome)
					}
				}
				require.NotContains(t, stderr, purgeListenerBackendDetail)
				require.NotContains(t, stderr, server.URL)
			})
		}
	}
}

// TestPurgeSkipListenersConfirmedCompletion summarizes reconciled requests
// after confirmed history and definition deletion without repeating stage facts.
func TestPurgeSkipListenersConfirmedCompletion(t *testing.T) {
	f := &purgeListenerCommandFixture{retryCode: http.StatusConflict}
	server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.serve(t, w, r) }))
	t.Cleanup(server.Close)
	args := []string{"--config", definitionDeleteLogConfig(t, server.URL, "plain-time", false), "ops", "purge", "all-process-definitions",
		"--key", purgeListenerDefinitionKey, "--force", "--skip-listeners", "--auto-confirm"}
	stdout, stderr, err := runDefinitionDeleteTerminal(t, args, "configured", nil)
	require.NoError(t, err, stdout+stderr)
	require.Empty(t, stdout)
	completion := "completion: 1 root stopped (1 root reconciled after request errors); 1 cancellation listener completed; 1 process-instance history deleted; removed 1 process definition"
	require.Equal(t, 1, strings.Count(stderr, completion), stderr)
	require.NotContains(t, stderr, "stage progress:")
	require.NotContains(t, stderr, "root cancellation: confirmed")
	require.NotContains(t, stderr, "cancellation listeners: confirmed (")
	require.NotContains(t, stderr, "delete plan: planned")
	require.NotContains(t, stderr, "candidate process definitions:")
}

// TestPurgeSkipListenersCommandFailureOutput checks partial evidence and compact
// configured diagnostics after one accepted completion and two rejected jobs.
func TestPurgeSkipListenersCommandFailureOutput(t *testing.T) {
	for _, format := range []string{"plain-time", "json"} {
		for i, tc := range []struct {
			name                      string
			flags                     []string
			configDebug, debug, quiet bool
			verbose, warn             bool
			machine                   bool
		}{
			{name: "normal"},
			{name: "verbose", flags: []string{"--verbose"}, verbose: true},
			{name: "quiet", flags: []string{"--verbose", "--quiet"}, quiet: true},
			{name: "WARN", flags: []string{"--verbose", "--log-level", "warn"}, warn: true},
			{name: "debug flag", flags: []string{"--debug"}, debug: true},
			{name: "configured debug", configDebug: true, debug: true},
			{name: "quiet JSON", flags: []string{"--quiet", "--json"}, quiet: true, machine: true},
		} {
			t.Run(format+"/"+tc.name, func(t *testing.T) {
				f := &purgeListenerCommandFixture{rejectJobs: true, retryCode: http.StatusConflict}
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
				requirePurgeListenerExit(t, err, exitcode.InvalidArgs, stdout+stderr)
				require.Equal(t, []string{"cancel", "reconcile ACTIVE", "search 1", "complete 701", "search 2", "complete 702", "complete 703"}, f.events.Snapshot())
				var errors, debug, infos []string
				for _, record := range bulkCompletionDiagnosticRecords(t, stderr, format) {
					switch record[0] {
					case "ERROR":
						errors = append(errors, record[1])
					case "DEBUG":
						debug = append(debug, record[1])
					case "INFO":
						require.False(t, tc.quiet || tc.warn)
						infos = append(infos, record[1])
					case "WARN":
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
					require.Contains(t, strings.Join(debug, "\n"), "POST /v2/process-instances/"+purgeListenerOwnerKey+"/cancellation")
					require.Contains(t, strings.Join(debug, "\n"), "status=409")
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
				require.Equal(t, []any{map[string]any{"rootKey": purgeListenerOwnerKey, "request": "failed", "statusCode": float64(409),
					"observedState": "ACTIVE", "resolution": "unresolved"}}, listeners["rootOutcomes"])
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
					row := "root cancellation: rootKey=" + purgeListenerOwnerKey + " request=failed statusCode=409 observedState=ACTIVE resolution=unresolved"
					if tc.verbose {
						require.Contains(t, infos, row)
					} else {
						require.NotContains(t, stderr, row)
					}
				}
			})
		}
	}
}

// TestPurgeSkipListenersCommandDefinitiveRootFailure preserves the original
// POST class, even when the fresh read has a different failure class.
func TestPurgeSkipListenersCommandDefinitiveRootFailure(t *testing.T) {
	for _, tc := range []struct {
		name, scenario, class, reason string
		status, exit                  int
	}{
		{"unreadable root after 404", "unreadable root", "not_found", "observation_failed", http.StatusNotFound, exitcode.NotFound},
		{"unreadable root after 409", "unreadable root", "conflict", "observation_failed", http.StatusConflict, exitcode.Conflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &purgeListenerCommandFixture{retryCode: tc.status, failAt: tc.scenario}
			server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.serve(t, w, r) }))
			stdout, stderr, err := runPurgeListenerSubprocess(t, writeTestConfigForVersion(t, server.URL, "8.10"), []string{
				"ops", "purge", "apd", "--key", purgeListenerDefinitionKey, "--force", "--skip-listeners", "--no-wait", "--auto-confirm", "--json", "--quiet",
			})
			requirePurgeListenerExit(t, err, tc.exit, stdout+stderr)
			require.Empty(t, stderr)
			envelope, payload := purgeListenerCommandPayload(t, stdout, "failed")
			require.Equal(t, tc.class, envelope["class"])
			observed := "ACTIVE"
			if tc.status == http.StatusNotFound {
				observed = "TERMINATED"
			}
			require.Equal(t, []string{"cancel", "reconcile " + observed}, f.events.Snapshot())
			listeners := requireJSONObject(t, payload["listeners"])
			require.Equal(t, "root_cancellation", listeners["blocker"])
			root := map[string]any{"rootKey": purgeListenerOwnerKey, "request": "failed", "statusCode": float64(tc.status),
				"resolution": "blocked", "reason": tc.reason}
			require.Equal(t, []any{root}, listeners["rootOutcomes"])
			deletion := requireJSONObject(t, payload["deletion"])
			require.NotContains(t, deletion, "historyStarted")
			require.NotContains(t, deletion, "items")
		})
	}
}

// TestPurgeSkipListenersCommandRootDeadline verifies both output modes retain
// partial work and use the timeout exit, not the earlier conflict exit.
func TestPurgeSkipListenersCommandRootDeadline(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusConflict} {
		for _, mode := range []string{"human", "JSON"} {
			t.Run(fmt.Sprintf("%d %s", status, mode), func(t *testing.T) {
				t.Parallel()
				f := &purgeListenerCommandFixture{retryCode: status, failAt: "root deadline"}
				server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.serve(t, w, r) }))
				reportPath := filepath.Join(t.TempDir(), "deadline.json")
				args := []string{"ops", "purge", "apd", "--key", purgeListenerDefinitionKey, "--force", "--skip-listeners",
					"--no-wait", "--auto-confirm", "--quiet", "--report-file", reportPath}
				if mode == "JSON" {
					args = append(args, "--json")
				}
				stdout, stderr, err := testx.RunCmdSubprocessSeparate(t, "TestOpsPurgeAllProcessDefinitionsCommandHelper", map[string]string{
					"C8VOLT_TEST_CONFIG":                definitionDeleteLogConfig(t, server.URL, "json", false),
					"C8VOLT_TEST_ALL_PD_PURGE_ARGS":     marshalOpsPurgeAllProcessDefinitionsArgsForEnv(t, args),
					"C8VOLT_TEST_ALL_PD_PURGE_DEADLINE": "5s",
				})
				requirePurgeListenerExit(t, err, exitcode.Timeout, stdout+stderr)
				events := f.events.Snapshot()
				require.GreaterOrEqual(t, len(events), 5)
				require.Equal(t, []string{"cancel", "reconcile ACTIVE", "search 1", "complete 701"}, events[:4])
				for _, event := range events[4:] {
					require.True(t, strings.HasPrefix(event, "search "), event)
				}
				var audit map[string]any
				require.NoError(t, json.Unmarshal([]byte(readReportFile(t, reportPath)), &audit))
				listeners := requireJSONObject(t, audit["listeners"])
				deletion := requireJSONObject(t, audit["deletion"])
				require.NotContains(t, deletion, "historyStarted")
				require.NotContains(t, deletion, "items")
				require.Equal(t, "root_cancellation", listeners["blocker"])
				require.EqualValues(t, 1, listeners["attemptedCount"])
				require.EqualValues(t, 1, listeners["observedCompletedCount"])
				require.Equal(t, []any{map[string]any{"rootKey": purgeListenerOwnerKey, "request": "failed", "statusCode": float64(status),
					"observedState": "ACTIVE", "resolution": "unresolved", "reason": "deadline_exceeded"}}, listeners["rootOutcomes"])
				if mode == "JSON" {
					require.Empty(t, stderr)
					envelope, payload := purgeListenerCommandPayload(t, stdout, "failed")
					require.Equal(t, "timeout", envelope["class"])
					require.Contains(t, fmt.Sprint(envelope["detail"]), purgeListenerBackendDetail)
					require.Equal(t, listeners, payload["listeners"])
					require.Equal(t, deletion, payload["deletion"])
				} else {
					require.Empty(t, stdout)
					require.Equal(t, [][2]string{{"ERROR", fmt.Sprintf(
						"process-definition purge failed during root cancellation (%.0f completed search round(s), 1 attempted, 1 accepted, 1 observed completed). deletion requests started (history false, definitions 0). 1 approved root(s) still active at the purge deadline; check cancellation before retrying",
						listeners["rounds"],
					)}}, bulkCompletionDiagnosticRecords(t, stderr, "json"))
					for _, transport := range []string{server.URL, "POST", "body-only-secret", "private.invalid", "token=password"} {
						require.NotContains(t, stderr, transport)
					}
				}
			})
		}
	}
}

// TestPurgeSkipListenersCommandAuditFailure keeps workflow evidence and its
// original classification independent of whether the report could be saved.
func TestPurgeSkipListenersCommandAuditFailure(t *testing.T) {
	for _, tc := range []struct {
		name             string
		flags            []string
		blocked, machine bool
		exit             int
	}{
		{name: "protected JSON", blocked: true, machine: true, exit: exitcode.InvalidArgs},
		{name: "protected quiet", blocked: true, flags: []string{"--quiet"}, exit: exitcode.InvalidArgs},
		{name: "protected exit override", blocked: true, machine: true, flags: []string{"--no-err-codes"}},
		{name: "write failure after success JSON", machine: true, exit: exitcode.Error},
		{name: "write failure after success quiet", flags: []string{"--quiet"}, exit: exitcode.Error},
		{name: "write failure after success verbose", flags: []string{"--verbose"}, exit: exitcode.Error},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := &purgeListenerCommandFixture{rejectJobs: tc.blocked}
			server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.serve(t, w, r) }))
			t.Cleanup(server.Close)
			dir := t.TempDir()
			reportPath := filepath.Join(dir, "missing", "purge.json")
			const previous = "previous audit\n"
			if tc.blocked {
				reportPath = filepath.Join(dir, "purge.json")
				require.NoError(t, os.WriteFile(reportPath, []byte(previous), 0o600))
			}
			args := []string{"ops", "purge", "apd", "--key", purgeListenerDefinitionKey, "--force", "--skip-listeners",
				"--no-wait", "--auto-confirm", "--workers=1", "--report-file", reportPath}
			if tc.machine {
				args = append(args, "--json")
			}
			stdout, stderr, err := runPurgeListenerSubprocess(t, definitionDeleteLogConfig(t, server.URL, "json", false), append(args, tc.flags...))
			requirePurgeListenerExit(t, err, tc.exit, stdout+stderr)
			if tc.blocked {
				require.Equal(t, previous, readReportFile(t, reportPath))
				require.Equal(t, []string{"cancel", "search 1", "complete 701", "search 2", "complete 702", "complete 703"}, f.events.Snapshot())
			} else {
				require.NoFileExists(t, reportPath)
				require.Equal(t, []string{"cancel", "search 1", "complete 701", "search 2", "drain", "delete history", "delete definitions"}, f.events.Snapshot())
			}
			if !tc.machine {
				require.Empty(t, stdout)
				want := "process-definition purge: audit report could not be written (purge outcome deleted, deletion submitted); cancellation listeners: confirmed (2 completed search round(s), 1 attempted, 1 accepted, 1 observed completed); process-instance history deletion: submitted"
				if tc.blocked {
					want = "process-definition purge failed during listener completion (2 completed search round(s), 3 attempted, 1 accepted, 1 observed completed). deletion requests started (history false, definitions 0). gateway HTTP 400: request rejected; check the selected profile and service configuration; audit report could not be written"
				}
				records := bulkCompletionDiagnosticRecords(t, stderr, "json")
				if len(tc.flags) > 0 && tc.flags[0] == "--verbose" {
					require.Contains(t, records, [2]string{"INFO", "cancellation listener: jobKey=701 processInstanceKey=" + purgeListenerOwnerKey + " submission=accepted observation=completed"})
					records = slices.DeleteFunc(records, func(record [2]string) bool { return record[0] != "ERROR" })
				}
				require.Equal(t, [][2]string{{"ERROR", want}}, records)
				require.NotContains(t, stderr, "report: written")
				return
			}
			require.Empty(t, stderr)
			if tc.blocked {
				envelope, payload := purgeListenerCommandPayload(t, stdout, "invalid")
				require.Equal(t, "invalid_input", envelope["class"])
				detail := requireJSONObject(t, envelope["detail"])
				require.Contains(t, detail["message"], purgeListenerBackendDetail)
				require.Contains(t, detail["message"], "write audit report: report file already exists")
				require.EqualValues(t, 3, requireJSONObject(t, payload["listeners"])["attemptedCount"])
				require.NotContains(t, requireJSONObject(t, payload["deletion"]), "submitted")
			} else {
				envelope, payload := purgeListenerCommandPayload(t, stdout, "failed")
				require.Contains(t, requireJSONObject(t, envelope["detail"])["message"], "write ops purge all process definitions audit report")
				require.Equal(t, "deleted", payload["outcome"])
				require.Equal(t, "confirmed", requireJSONObject(t, payload["listeners"])["status"])
				require.Equal(t, "submitted", requireJSONObject(t, payload["deletion"])["status"])
			}
		})
	}
}

func TestPurgeSkipListenersHistoryConflictDiagnostics(t *testing.T) {
	for _, version := range []string{"8.9", "8.10"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			f := &purgeListenerCommandFixture{version: version, nested: true, failAt: "history conflict"}
			server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.serve(t, w, r) }))
			t.Cleanup(server.Close)
			args := []string{"ops", "purge", "apd", "--key", purgeListenerDefinitionKey, "--force", "--skip-listeners",
				"--auto-confirm", "--workers=1", "--verbose"}
			stdout, stderr, err := runPurgeListenerSubprocess(t, writeTestConfigForVersion(t, server.URL, version), args)
			requirePurgeListenerExit(t, err, exitcode.Conflict, stdout+stderr)
			require.Empty(t, stdout)
			require.NotContains(t, stderr, "use --force")
			require.Equal(t, 1, strings.Count(stderr, "ERROR process-definition purge failed during instance history deletion"))
			require.Equal(t, []string{"cancel", "search 1", "search 2", "search 3", "complete 701", "search 4",
				"complete 702", "search 5", "search 6", "drain", "delete history " + purgeListenerChildKey}, f.events.Snapshot())
		})
	}
}

// TestPurgeSkipListenersCommandTrace runs the real CLI against a cross-definition
// family and verifies that explicit no-wait changes only deletion confirmations.
func TestPurgeSkipListenersCommandTrace(t *testing.T) {
	for _, tc := range []struct {
		name, version, failAt        string
		noWait, deferred, workerWins bool
		exit, retryCode              int
	}{
		{name: "8.9 wait", version: "8.9"},
		{name: "8.9 no-wait", version: "8.9", noWait: true},
		{name: "8.10 wait", version: "8.10"},
		{name: "8.10 no-wait", version: "8.10", noWait: true},
		{name: "8.9 retry reconciles a stopped root", version: "8.9", retryCode: http.StatusNotFound, noWait: true},
		{name: "8.9 retry reconciles after late listeners", version: "8.9", retryCode: http.StatusNotFound, failAt: "active 404"},
		{name: "8.10 retry reconciles after late listeners", version: "8.10", retryCode: http.StatusConflict},
		{name: "8.10 deferred and worker win", version: "8.10", deferred: true, workerWins: true},
		{name: "8.9 missing batch", version: "8.9", deferred: true, exit: exitcode.Error},
		{name: "8.9 missing batch no-wait", version: "8.9", deferred: true, noWait: true, exit: exitcode.Error},
		{name: "incomplete search wait", version: "8.10", failAt: "final page", exit: exitcode.InvalidArgs},
		{name: "incomplete search no-wait", version: "8.10", failAt: "final page", noWait: true, exit: exitcode.InvalidArgs},
		{name: "history conflict", version: "8.10", failAt: "history conflict", exit: exitcode.Conflict},
		{name: "definition visibility", version: "8.10", failAt: "definition visibility", exit: exitcode.Error},
		{name: "cancellation rejected", version: "8.9", failAt: "cancellation", exit: exitcode.InvalidArgs},
		{name: "partial planning", version: "8.10", failAt: "planning", exit: exitcode.InvalidArgs},
		{name: "8.8 unsupported", version: "8.8", exit: exitcode.Error},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := &purgeListenerCommandFixture{version: tc.version, nested: true, deferred: tc.deferred, failAt: tc.failAt, workerWins: tc.workerWins, retryCode: tc.retryCode}
			server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.serve(t, w, r) }))
			t.Cleanup(server.Close)
			reportName := "trace.json"
			if tc.noWait {
				reportName = "trace.md"
			}
			reportPath := filepath.Join(t.TempDir(), reportName)
			args := []string{"ops", "purge", "all-process-definitions", "--key", purgeListenerDefinitionKey, "--force", "--skip-listeners",
				"--auto-confirm", "--workers=1", "--quiet", "--json", "--report-file", reportPath}
			if tc.noWait {
				args = append(args, "--no-wait")
			}
			stdout, stderr, err := runPurgeListenerSubprocess(t, writeTestConfigForVersion(t, server.URL, tc.version), args)
			requirePurgeListenerExit(t, err, tc.exit, stdout+stderr)
			require.Empty(t, stderr)
			outcome := "succeeded"
			if tc.exit == exitcode.InvalidArgs {
				outcome = "invalid"
			} else if tc.exit != 0 {
				outcome = "failed"
			}
			envelope, payload := purgeListenerCommandPayload(t, stdout, outcome)
			if tc.version == "8.8" {
				require.Equal(t, "unsupported", envelope["class"])
				require.Empty(t, f.events.Snapshot())
				return
			}
			listeners := requireJSONObject(t, payload["listeners"])
			deletion := requireJSONObject(t, payload["deletion"])
			require.Equal(t, tc.noWait, deletion["noWait"] == true)
			audit := readReportFile(t, reportPath)
			info, err := os.Stat(reportPath)
			require.NoError(t, err)
			require.Zero(t, info.Mode().Perm()&0o077)
			if !tc.noWait {
				var report map[string]any
				require.NoError(t, json.Unmarshal([]byte(audit), &report))
				require.Equal(t, "ops.all-process-definitions.v1", report["schemaVersion"])
				require.Equal(t, listeners, report["listeners"])
				require.Equal(t, deletion, report["deletion"])
			}
			var want []string
			noDefinitionSubmission := func() {
				for _, absent := range []string{"submitted", "confirmed", "items", "submittedProcessDefinitionKeys"} {
					require.NotContains(t, deletion, absent)
				}
			}
			if tc.failAt == "planning" || tc.failAt == "cancellation" {
				noDefinitionSubmission()
				require.NotContains(t, deletion, "historyStarted")
				require.NotContains(t, listeners, "items")
				if tc.failAt == "planning" {
					require.Equal(t, "incomplete_scope", listeners["blocker"])
					require.Empty(t, f.events.Snapshot())
					require.Equal(t, []any{purgeListenerDefinitionKey}, requireJSONObject(t, payload["discovery"])["candidateProcessDefinitionKeys"])
				} else {
					require.Equal(t, "root_cancellation", listeners["blocker"])
					require.Equal(t, []string{"cancel"}, f.events.Snapshot())
				}
				return
			}
			plan := requireJSONObject(t, payload["deletePlan"])
			if tc.version == "8.10" {
				require.Equal(t, true, plan["suspendedCountSupported"])
				require.EqualValues(t, 1, plan["suspendedProcessInstanceCount"])
			} else {
				require.NotContains(t, plan, "suspendedCountSupported")
			}
			want = []string{"cancel", "search 1", "search 2", "search 3", "complete 701", "search 4"}
			attempts, secondSubmission := 2, "accepted"
			if tc.workerWins {
				attempts, secondSubmission = 1, "not_submitted"
			} else {
				want = append(want, "complete 702")
			}
			want = append(want, "search 5", "search 6")
			if tc.retryCode != 0 {
				firstState := "ACTIVE"
				if tc.retryCode == http.StatusNotFound && tc.failAt != "active 404" {
					firstState = "TERMINATED"
				}
				want = slices.Insert(want, 1, "reconcile "+firstState)
				require.Equal(t, []any{map[string]any{
					"rootKey": purgeListenerOwnerKey, "request": "failed", "statusCode": float64(tc.retryCode),
					"observedState": "TERMINATED", "resolution": "already_stopped",
				}}, listeners["rootOutcomes"])
				require.Equal(t, listeners, requireJSONObject(t, payload["report"])["listeners"])
				if tc.noWait {
					require.Contains(t, audit, fmt.Sprintf("rootKey=%s request=failed statusCode=%d observedState=TERMINATED resolution=already_stopped", purgeListenerOwnerKey, tc.retryCode))
				}
			}
			require.EqualValues(t, 1, listeners["rootCount"])
			require.EqualValues(t, 2, listeners["instanceCount"])
			require.EqualValues(t, attempts, listeners["attemptedCount"])
			require.EqualValues(t, attempts, listeners["acceptedCount"])
			require.EqualValues(t, 2, listeners["observedCompletedCount"])
			rows, ok := listeners["items"].([]any)
			require.True(t, ok)
			require.Len(t, rows, 2)
			for i, job := range []struct{ key, owner, submission string }{
				{"701", purgeListenerChildKey, "accepted"}, {"702", purgeListenerOwnerKey, secondSubmission},
			} {
				row := requireJSONObject(t, rows[i])
				require.Equal(t, job.key, row["jobKey"])
				require.Equal(t, job.owner, row["processInstanceKey"])
				require.Equal(t, job.submission, row["submission"])
				require.Equal(t, "completed", row["observation"])
				if tc.noWait {
					require.Contains(t, audit, fmt.Sprintf("jobKey=%s processInstanceKey=%s submission=%s observation=completed", job.key, job.owner, job.submission))
				}
			}
			if tc.failAt == "final page" {
				require.Equal(t, append(want, "search final page"), f.events.Snapshot())
				require.Equal(t, "listener_search", listeners["blocker"])
				require.EqualValues(t, 5, listeners["rounds"])
				require.Equal(t, "skipped", deletion["historyStatus"])
				require.NotContains(t, deletion, "historyStarted")
				noDefinitionSubmission()
				if tc.noWait {
					require.Contains(t, audit, "- History Started: false\n")
					require.NotContains(t, audit, "key="+purgeListenerDefinitionKey+" ok=")
				}
				return
			}
			require.EqualValues(t, 6, listeners["rounds"])
			require.Equal(t, "confirmed", listeners["status"])
			require.Equal(t, true, deletion["historyStarted"])
			want = append(want, "drain", "delete history "+purgeListenerChildKey)
			if tc.failAt == "history conflict" {
				require.Equal(t, want, f.events.Snapshot())
				require.Equal(t, "failed", deletion["historyStatus"])
				noDefinitionSubmission()
				return
			}
			if !tc.noWait {
				want = append(want, "confirm history "+purgeListenerChildKey)
			}
			want = append(want, "delete history "+purgeListenerOwnerKey)
			if !tc.noWait {
				want = append(want, "confirm history "+purgeListenerOwnerKey)
			}
			want = append(want, "delete definitions")
			if !tc.noWait && (tc.version != "8.9" || !tc.deferred) {
				if !tc.deferred {
					want = append(want, "confirm batch")
				}
				want = append(want, "confirm definitions")
			}
			require.Equal(t, want, f.events.Snapshot())
			require.Equal(t, []any{purgeListenerDefinitionKey}, deletion["submittedProcessDefinitionKeys"])
			items, ok := deletion["items"].([]any)
			require.True(t, ok)
			require.Len(t, items, 1)
			item := requireJSONObject(t, items[0])
			require.Equal(t, purgeListenerDefinitionKey, item["key"])
			require.EqualValues(t, 200, item["statusCode"])
			require.Equal(t, tc.exit == 0, item["ok"] == true)
			if tc.deferred {
				require.NotContains(t, item, "batchOperationKey")
			} else {
				require.Equal(t, "900", item["batchOperationKey"])
				if tc.noWait {
					require.NotContains(t, item, "batchState")
				} else {
					require.Equal(t, "COMPLETED", item["batchState"])
				}
			}
			require.Equal(t, tc.exit == 0 && !tc.noWait, deletion["confirmed"] == true)
			if tc.noWait && tc.exit == 0 {
				require.Equal(t, "submitted", deletion["status"])
				require.Contains(t, audit, "- History Status: submitted\n")
				require.Contains(t, audit, "key="+purgeListenerDefinitionKey+" ok=true ")
			} else if tc.exit != 0 {
				require.Equal(t, "failed", deletion["status"])
			}
		})
	}
}

// TestPurgeSkipListenersCommandInterrupted cancels the caller while a fresh
// search is in flight, after a completion was accepted but not yet observed.
func TestPurgeSkipListenersCommandInterrupted(t *testing.T) {
	f := &purgeListenerCommandFixture{interruptReady: make(chan struct{})}
	server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/test-interrupt" {
			select {
			case <-f.interruptReady:
				w.WriteHeader(http.StatusNoContent)
			case <-r.Context().Done():
			}
			return
		}
		f.serve(t, w, r)
	}))
	t.Cleanup(server.Close)
	reportPath := filepath.Join(t.TempDir(), "interrupted.json")
	args := []string{"ops", "purge", "apd", "--key", purgeListenerDefinitionKey, "--force", "--skip-listeners", "--auto-confirm",
		"--quiet", "--json", "--report-file", reportPath}
	stdout, stderr, err := testx.RunCmdSubprocessSeparate(t, "TestOpsPurgeAllProcessDefinitionsCommandHelper", map[string]string{
		"C8VOLT_TEST_CONFIG":                     writeTestConfigForVersion(t, server.URL, "8.10"),
		"C8VOLT_TEST_ALL_PD_PURGE_ARGS":          marshalOpsPurgeAllProcessDefinitionsArgsForEnv(t, args),
		"C8VOLT_TEST_ALL_PD_PURGE_INTERRUPT_URL": server.URL + "/test-interrupt",
	})
	requirePurgeListenerExit(t, err, exitcode.Error, stdout+stderr)
	require.Empty(t, stderr)
	envelope, payload := purgeListenerCommandPayload(t, stdout, "failed")
	require.Equal(t, "local_precondition", envelope["class"])
	listeners := requireJSONObject(t, payload["listeners"])
	require.Equal(t, "listener_search", listeners["blocker"])
	require.EqualValues(t, 1, listeners["attemptedCount"])
	require.EqualValues(t, 1, listeners["acceptedCount"])
	require.Zero(t, listeners["observedCompletedCount"])
	require.Equal(t, []string{"cancel", "search 1", "complete 701", "search 2"}, f.events.Snapshot())
	deletion := requireJSONObject(t, payload["deletion"])
	require.NotContains(t, deletion, "historyStarted")
	require.NotContains(t, deletion, "items")
	var audit map[string]any
	require.NoError(t, json.Unmarshal([]byte(readReportFile(t, reportPath)), &audit))
	require.Equal(t, listeners, audit["listeners"])
	require.Equal(t, deletion, audit["deletion"])
}

func runPurgeListenerSubprocess(t *testing.T, cfg string, args []string) (string, string, error) {
	t.Helper()
	return testx.RunCmdSubprocessSeparate(t, "TestOpsPurgeAllProcessDefinitionsCommandHelper", map[string]string{
		"C8VOLT_TEST_CONFIG": cfg, "C8VOLT_TEST_ALL_PD_PURGE_ARGS": marshalOpsPurgeAllProcessDefinitionsArgsForEnv(t, args),
	})
}

func requirePurgeListenerExit(t *testing.T, err error, code int, output string) {
	t.Helper()
	if code == 0 {
		require.NoError(t, err, output)
		return
	}
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	require.Equal(t, code, exitErr.ExitCode(), output)
}
