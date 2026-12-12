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
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/grafvonb/c8volt/c8volt/ferrors"
	"github.com/grafvonb/c8volt/c8volt/job"
	"github.com/grafvonb/c8volt/internal/exitcode"
	"github.com/grafvonb/c8volt/testx"
	"github.com/stretchr/testify/require"
)

// TestBulkCompletionFailureSummaryBounds keeps heterogeneous backlog failures
// bounded and excludes untrusted diagnostic/reason text from normal logs.
func TestBulkCompletionFailureSummaryBounds(t *testing.T) {
	raw := "POST https://private.invalid/secret body-only-secret\nforged log record"
	status := http.StatusBadRequest
	report := job.CompletionBatchReport{
		Status: job.CompletionBatchFinished,
		Counts: job.CompletionCounts{Unsatisfied: 6},
	}
	for _, reason := range []job.CompletionOutcomeReason{
		job.CompletionOutcomeRejected, job.CompletionOutcomeRejected,
		job.CompletionOutcomeScopeChanged, job.CompletionOutcomeOtherTerminal,
		job.CompletionOutcomeMissing, job.CompletionOutcomeReason(raw),
	} {
		report.Outcomes = append(report.Outcomes, job.CompletionOutcome{
			Disposition: job.CompletionDispositionUnsatisfied, Reason: reason,
			Submission: job.CompletionSubmission{HTTPStatus: &status, Diagnostic: raw},
		})
	}
	runErr := errors.Join(ferrors.ErrInvalidInput, errors.New(raw))
	require.Equal(t, "job completion: 6 unsatisfied job(s); bad request (HTTP 400): 2; selection changed: 1; already in another terminal state: 1; other failures: 2", formatJobCompletionFailure(report, runErr))
	// Unknown reasons must also stay safe when they are among the visible groups.
	report.Outcomes = report.Outcomes[5:]
	report.Counts.Unsatisfied = 1
	require.Equal(t, "job completion: 1 unsatisfied job(s); completion unresolved: 1", formatJobCompletionFailure(report, runErr))
	report.Status = job.CompletionBatchInterrupted
	report.Counts.NotStarted = 5
	require.Equal(t, "job completion: interrupted; 1 unsatisfied job(s); 5 not started; completion unresolved: 1", formatJobCompletionFailure(report, runErr))
}

// TestBulkCompletionDiagnosticLogging exercises real command failures and logger
// configuration against a test-owned server, including terminal writer routing.
func TestBulkCompletionDiagnosticLogging(t *testing.T) {
	const rejected = `{"title":"Bad Request","detail":"Request property [leaseToken] cannot be parsed; body-only-secret https://private.invalid/v2/jobs/9007199254999999 POST"}`
	for _, scenario := range []string{"8.8", "8.9", "8.10", "8.10-assignment", "8.9-scope", "8.8-instance", "8.10-definition"} {
		version, route, _ := strings.Cut(scenario, "-")
		var selector []string
		var upstream scopeReadExchange
		var jobFilter map[string]any
		switch route {
		case "scope":
			selector = []string{"--pi-key", "2251799813711000,2251799813711002"}
			jobFilter = map[string]any{"processInstanceKey": map[string]any{"$in": []any{"2251799813711000", "2251799813711002"}}}
		case "instance":
			selector = []string{"-b", "order", "--pi-state", "active"}
			upstream = scopeReadExchange{path: "/v2/process-instances/search", filter: map[string]any{"processDefinitionId": "order", "state": "ACTIVE"}, response: `{"items":[{"processInstanceKey":"2251799813711000","state":"ACTIVE","tenantId":"tenant-a"}],"page":{"totalItems":1}}`}
			jobFilter = map[string]any{"processDefinitionId": "order", "processInstanceKey": "2251799813711000"}
		case "definition":
			selector = []string{"-b", "order", "--pd-version-tag", "stable"}
			upstream = scopeReadExchange{path: "/v2/process-definitions/search", filter: map[string]any{"processDefinitionId": "order", "versionTag": "stable"}, response: `{"items":[{"processDefinitionKey":"2251799813712000","processDefinitionId":"order","versionTag":"stable","tenantId":"tenant-a"}],"page":{"totalItems":1}}`}
			jobFilter = map[string]any{"processDefinitionId": "order", "processDefinitionKey": "2251799813712000"}
		}
		for _, format := range []string{"plain-time", "json"} {
			for i, tc := range []struct {
				name                                                                          string
				flags                                                                         []string
				configuredDebug, debug, json, quiet, warn, partial, preparation, suppressExit bool
			}{
				{name: "normal"},
				{name: "verbose", flags: []string{"--verbose"}},
				{name: "quiet", flags: []string{"--quiet"}, quiet: true},
				{name: "warn configuration", warn: true},
				{name: "debug flag", flags: []string{"--debug"}, debug: true},
				{name: "debug configuration", configuredDebug: true, debug: true},
				{name: "quiet overrides debug", flags: []string{"--quiet", "--debug"}, configuredDebug: true, quiet: true},
				{name: "JSON", flags: []string{"--json"}, json: true},
				{name: "quiet JSON partial", flags: []string{"--quiet", "--json"}, json: true, quiet: true, partial: true},
				{name: "debug JSON partial", flags: []string{"--json", "--debug"}, json: true, debug: true, partial: true},
				{name: "partial verbose", flags: []string{"--verbose"}, partial: true},
				{name: "preparation", preparation: true},
				{name: "suppressed exit", flags: []string{"--no-err-codes"}, suppressExit: true},
			} {
				t.Run(scenario+"/"+format+"/"+tc.name, func(t *testing.T) {
					var writes, probes, upstreamReads, discoveries, lookups atomic.Int32
					keys := []string{completionAcceptanceKey(0), completionAcceptanceKey(1), completionAcceptanceKey(2), completionAcceptanceKey(3)}
					row := func(key string) string {
						return strings.TrimSuffix(bulkCompletionRow(key, "CREATED"), "}") + `,"processDefinitionId":"order","processDefinitionKey":"2251799813712000"}`
					}
					server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						w.Header().Set("Content-Type", "application/json")
						if r.URL.Path == "/v2/topology" {
							probes.Add(1)
							w.WriteHeader(403)
							io.WriteString(w, `{"detail":"POST https://private.invalid/secret body-only-secret leaseToken"}`)
							return
						}
						if upstream.path != "" && r.Method == http.MethodPost && r.URL.Path == upstream.path {
							upstreamReads.Add(1)
							var body struct{ Filter map[string]any }
							require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
							for field, want := range upstream.filter {
								require.Equal(t, want, body.Filter[field], field)
							}
							if tc.preparation {
								w.WriteHeader(http.StatusBadRequest)
								io.WriteString(w, rejected)
							} else {
								io.WriteString(w, upstream.response)
							}
							return
						}
						if r.Method == http.MethodPost && r.URL.Path == "/v2/jobs/search" && !tc.preparation {
							var body struct {
								Filter map[string]any `json:"filter"`
							}
							require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
							if key, ok := body.Filter["jobKey"].(string); ok {
								lookups.Add(1)
								fmt.Fprintf(w, `{"items":[%s],"page":{"totalItems":1}}`, row(key))
								return
							}
							discoveries.Add(1)
							for field, want := range jobFilter {
								require.Equal(t, want, body.Filter[field], field)
							}
							rows := []string{}
							for _, key := range keys {
								rows = append(rows, row(key))
							}
							fmt.Fprintf(w, `{"items":[%s],"page":{"totalItems":4}}`, strings.Join(rows, ","))
							return
						}
						if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/completion") {
							writes.Add(1)
							if tc.partial && strings.Contains(r.URL.Path, keys[0]) {
								w.WriteHeader(204)
								return
							}
						} else if !(tc.preparation && upstream.path == "" && r.URL.Path == "/v2/jobs/search") {
							t.Errorf("unexpected endpoint: %s %s", r.Method, r.URL.Path)
						}
						w.Header().Set("Set-Cookie", "SESSION=lease-secret-value; Path=/; HttpOnly")
						w.Header().Set("X-Request-Id", "lease-secret-value")
						w.Header().Set("X-Correlation-Id", "safe-completion-correlation")
						w.WriteHeader(400)
						io.WriteString(w, rejected)
					}))
					t.Cleanup(server.Close)
					cfg := writeTestConfigForVersion(t, server.URL, version)
					level := "info"
					if tc.configuredDebug {
						level = "debug"
					}
					if tc.warn {
						level = "warn"
					}
					file, err := os.OpenFile(cfg, os.O_APPEND|os.O_WRONLY, 0600)
					require.NoError(t, err)
					_, err = fmt.Fprintf(file, "log:\n  level: %s\n  format: %s\n", level, format)
					require.NoError(t, err)
					require.NoError(t, file.Close())
					args := []string{"--config", cfg, "--tenant", "tenant-a", "update", "job", "--complete", "--set-vars", `{}`, "--kind", "TASK_LISTENER", "--auto-confirm"}
					if route == "assignment" {
						args = append(args, "--set-bid", "ORDER-123")
					}
					args = append(args, selector...)
					args = append(args, tc.flags...)
					destination := "inherited"
					if i%2 == 1 {
						destination = "configured"
					}
					stdout, stderr, err := runBulkCompletionTerminal(t, args, destination, false, false, nil)
					if tc.suppressExit {
						require.NoError(t, err)
					} else {
						var exitErr *exec.ExitError
						require.ErrorAs(t, err, &exitErr)
						require.Equal(t, 2, exitErr.ExitCode())
					}
					accepted, failed := 0, 4
					if tc.partial {
						accepted, failed = 1, 3
					}
					expected := fmt.Sprintf("job completion: %d unsatisfied job(s); bad request (HTTP 400): %d", failed, failed)
					if tc.preparation {
						expected = "job completion: preparation failed (invalid input); no changes applied"
						require.Zero(t, writes.Load())
						require.Zero(t, lookups.Load())
					} else {
						require.Equal(t, int32(1), discoveries.Load())
						require.GreaterOrEqual(t, lookups.Load(), int32(4))
						require.Equal(t, int32(4), writes.Load())
					}
					if upstream.path != "" {
						require.Equal(t, int32(1), upstreamReads.Load())
					}
					require.Equal(t, int32(1), probes.Load())
					records := bulkCompletionDiagnosticRecords(t, stderr, format)
					warnings := []string{}
					errors := []string{}
					debugs := []string{}
					infos := []string{}
					for _, record := range records {
						switch record[0] {
						case "WARN":
							warnings = append(warnings, record[1])
						case "ERROR":
							errors = append(errors, record[1])
						case "DEBUG":
							debugs = append(debugs, record[1])
						case "INFO":
							infos = append(infos, record[1])
						default:
							t.Errorf("unexpected log level: %s", record[0])
						}
					}
					if tc.quiet {
						require.Empty(t, warnings)
					} else {
						require.Equal(t, []string{"version check: access denied; using configured " + version}, warnings)
					}
					if tc.json {
						require.Empty(t, errors)
						require.Empty(t, infos)
						envelope := decodeBulkCompletionEnvelope(t, stdout)
						require.Equal(t, "invalid_input", envelope["class"])
						require.Contains(t, requireJSONObject(t, envelope["detail"])["message"], "body-only-secret", "machine evidence must remain unchanged")
						if !tc.preparation {
							payload := requireJSONObject(t, envelope["payload"])
							require.Len(t, payload["outcomes"], 4)
							require.Equal(t, float64(accepted), requireJSONObject(t, payload["counts"])["accepted"])
						}
					} else {
						require.Equal(t, []string{expected}, errors)
						for _, key := range keys {
							require.NotContains(t, strings.Join(errors, "\n"), key, "aggregate errors must not leak per-key diagnostics")
						}
						require.Empty(t, stdout)
						if tc.quiet || tc.warn {
							require.Empty(t, infos)
						} else if !tc.preparation {
							require.Contains(t, strings.Join(infos, "\n"), fmt.Sprintf("outcome: failed; accepted %d; observed completed 0; unsatisfied %d; not started 0", accepted, failed))
						}
						for _, bad := range []string{server.URL, "/v2/jobs/", "POST", "body-only-secret", "leaseToken", "ERROR", "DEBUG"} {
							require.NotContains(t, stdout, bad)
						}
					}
					for _, marker := range []string{"body-only-secret", "private.invalid", "leaseToken", "lease-secret-value", "9007199254999999"} {
						require.NotContains(t, stderr, marker)
						if !tc.json {
							require.NotContains(t, stdout, marker)
						}
					}
					if tc.debug {
						require.NotEmpty(t, debugs)
						require.Contains(t, strings.Join(debugs, "\n"), "POST /v2/jobs/")
						require.Contains(t, strings.Join(debugs, "\n"), "status=400")
						require.Contains(t, strings.Join(debugs, "\n"), "correlation-id=safe-completion-correlation")
						require.NotContains(t, strings.Join(debugs, "\n"), "request-id=")
					} else {
						require.Empty(t, debugs)
						for _, bad := range []string{server.URL, "/v2/jobs/", "POST"} {
							require.NotContains(t, stderr, bad)
						}
					}
				})
			}
		}
	}
}

// TestBulkCompletionResultWriteFailure verifies a partial stdout write cannot
// replace a failed operation's exit or trigger another envelope or raw diagnostic.
func TestBulkCompletionResultWriteFailure(t *testing.T) {
	const version = "8.8"
	first, second, third := completionAcceptanceKey(0), completionAcceptanceKey(1), completionAcceptanceKey(2)
	row := func(key string) string { return bulkCompletionRow(key, "CREATED") }
	for _, tc := range []struct {
		name, status, class, collection string
		pages                           []completionAcceptancePage
		behavior                        map[string]string
		code, selected, accepted        int
	}{
		{name: "preparation", status: "preparation_failed", class: "invalid_input", collection: "candidates",
			pages: []completionAcceptancePage{{rows: []string{row(first)}, total: 2}, {status: http.StatusBadRequest}},
			code:  exitcode.InvalidArgs, selected: 1},
		{name: "execution", status: "finished", class: "conflict", collection: "outcomes",
			pages:    []completionAcceptancePage{{rows: []string{row(first), row(second), row(third)}, total: 3}},
			behavior: map[string]string{second: "409", third: "409"}, code: exitcode.Conflict, selected: 3, accepted: 1},
		{name: "preview", status: "preview", collection: "candidates",
			pages: []completionAcceptancePage{{rows: []string{row(first)}, total: 1}}, code: exitcode.Error, selected: 1},
	} {
		for _, format := range []string{"plain-time", "json"} {
			t.Run(tc.name+"/"+format, func(t *testing.T) {
				fixture, server := newCompletionAcceptanceServer(t, version, tc.pages, tc.behavior)
				args := []string{"--config", writeTestConfigForVersion(t, server.URL, version), "--log-format", format,
					"--tenant", "tenant-a", "--json", "update", "job", "--complete", "--type", "cleanup", "--workers", "1", "--set-vars", `{}`,
					"--no-wait", "--backoff-max-retries", "1", "--backoff-timeout", "2s"}
				if tc.name == "preview" {
					args = append(args, "--dry-run")
				} else {
					args = append(args, "--auto-confirm")
				}
				encoded, err := json.Marshal(args)
				require.NoError(t, err)
				dir := t.TempDir()
				attemptPath := filepath.Join(dir, "attempts.json")
				env := map[string]string{"C8VOLT_BATCH_ARGS": string(encoded), "C8VOLT_BATCH_WRITE_ATTEMPTS": attemptPath}
				// Use both a configured logger writer and the inherited stderr destination.
				if format == "json" {
					env["C8VOLT_BATCH_LOG_PATH"] = filepath.Join(dir, "diagnostics.log")
				}
				stdout, stderr, err := testx.RunCmdSubprocessSeparate(t, "TestBulkCompletionResultWriteFailureProcess", env)
				diagnostics := stderr
				if logPath := env["C8VOLT_BATCH_LOG_PATH"]; logPath != "" {
					require.Empty(t, stderr)
					logs, readErr := os.ReadFile(logPath)
					require.NoError(t, readErr)
					diagnostics = string(logs)
				}
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				attempt, readErr := os.ReadFile(attemptPath)
				require.NoError(t, readErr)
				envelope := decodeBulkCompletionEnvelope(t, string(attempt))
				require.Equal(t, string(attempt[:17]), stdout)
				payload := requireJSONObject(t, envelope["payload"])
				require.Equal(t, tc.status, payload["status"])
				if tc.class == "" {
					require.Equal(t, "succeeded", envelope["outcome"])
					require.NotContains(t, envelope, "class")
				} else {
					require.Equal(t, tc.class, envelope["class"])
				}
				rows := requireJSONItems(t, payload[tc.collection], tc.selected)
				counts := requireJSONObject(t, payload["counts"])
				require.Equal(t, float64(tc.selected), counts["selected"])
				require.Equal(t, float64(tc.accepted), counts["accepted"])
				fixture.mu.Lock()
				defer fixture.mu.Unlock()
				require.Equal(t, len(tc.pages), fixture.discovery)
				if tc.name == "execution" {
					requireCompletionAcceptancePartition(t, payload, []string{first, second, third})
					require.Equal(t, float64(2), counts["unsatisfied"])
					require.Equal(t, map[string]int{first: 1, second: 1, third: 1}, fixture.writes)
				} else {
					require.Equal(t, first, requireJSONObject(t, rows[0])["key"])
					require.Empty(t, fixture.writes)
					require.Empty(t, fixture.reads)
				}
				if exitErr.ExitCode() != tc.code {
					t.Errorf("exit code = %d, want %d", exitErr.ExitCode(), tc.code)
				}
				require.Equal(t, [][2]string{{"ERROR", "job completion: could not write result"}}, bulkCompletionDiagnosticRecords(t, diagnostics, format))
			})
		}
	}
}

// TestBulkCompletionResultWriteFailureProcess runs the complete command with a
// failing selected-format writer and the ordinary command logger bootstrap.
func TestBulkCompletionResultWriteFailureProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" || os.Getenv(testx.CmdSubprocessNameEnv) != t.Name() {
		return
	}
	var args []string
	require.NoError(t, json.Unmarshal([]byte(os.Getenv("C8VOLT_BATCH_ARGS")), &args))
	attempts, err := os.Create(os.Getenv("C8VOLT_BATCH_WRITE_ATTEMPTS"))
	require.NoError(t, err)
	root := Root()
	root.SetOut(jobCompletionPartialWriter{attempts: attempts})
	if logPath := os.Getenv("C8VOLT_BATCH_LOG_PATH"); logPath != "" {
		logs, err := os.Create(logPath)
		require.NoError(t, err)
		root.SetErr(logs)
	}
	cmd, err := executeCommandWithMigrationContext(root, args)
	if err != nil {
		handleBootstrapError(cmd, err)
	}
	os.Exit(0)
}

// jobCompletionPartialWriter records every attempted envelope so even an
// unsuccessful retry is visible to the parent process.
type jobCompletionPartialWriter struct{ attempts io.Writer }

// Write emits only the prefix the simulated destination accepted before failing.
func (w jobCompletionPartialWriter) Write(data []byte) (int, error) {
	if _, err := w.attempts.Write(data); err != nil {
		return 0, err
	}
	n, err := os.Stdout.Write(data[:min(17, len(data))])
	if err != nil {
		return n, err
	}
	return n, errors.New("POST https://writer-private.invalid/secret writer-body-only-secret")
}

// bulkCompletionDiagnosticRecords rejects plain writes masquerading as configured
// log records, checking each line rather than matching only an error substring.
func bulkCompletionDiagnosticRecords(t *testing.T, output, format string) [][2]string {
	t.Helper()
	records := [][2]string{}
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		if format == "json" {
			var record struct {
				Time    string `json:"time"`
				Level   string `json:"level"`
				Message string `json:"msg"`
			}
			require.NoError(t, json.Unmarshal([]byte(line), &record))
			require.NotEmpty(t, record.Time)
			records = append(records, [2]string{record.Level, record.Message})
		} else {
			match := regexp.MustCompile(`^\d{2}:\d{2}:\d{2}\.\d{3} (ERROR|DEBUG|INFO|WARN) (.*)$`).FindStringSubmatch(line)
			require.Len(t, match, 3, "diagnostic bypassed configured logger: %s", line)
			records = append(records, [2]string{match[1], match[2]})
		}
	}
	return records
}

// assertBulkCompletionHumanLogs first enforces the stream and logger contract,
// then extracts INFO messages for the existing exact wording assertions. The
// remaining stderr contains only the already-validated diagnostic records.
func assertBulkCompletionHumanLogs(t *testing.T, stdout, stderr string) (string, string) {
	t.Helper()
	require.Empty(t, stdout, "human completion output must use the configured logger")
	records := bulkCompletionDiagnosticRecords(t, stderr, "plain-time")
	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	var messages, diagnostics strings.Builder
	for i, record := range records {
		if record[0] == "INFO" {
			messages.WriteString(record[1] + "\n")
		} else {
			diagnostics.WriteString(lines[i] + "\n")
		}
	}
	return messages.String(), diagnostics.String()
}

// Successful summaries must use the configured logger too, including preview
// and verbose rows; logger format/level and destination cannot be bypassed.
func TestBulkCompletionSummaryLogging(t *testing.T) {
	for _, assignment := range []bool{false, true} {
		t.Run(fmt.Sprint("assignment=", assignment), func(t *testing.T) { testBulkCompletionSummaryLogging(t, assignment, false) })
	}
	t.Run("scoped", func(t *testing.T) { testBulkCompletionSummaryLogging(t, false, true) })
}

// testBulkCompletionSummaryLogging shares the full logger matrix for both payloads.
// Empty canonical variables retain the existing listener payload restriction.
func testBulkCompletionSummaryLogging(t *testing.T, assignment, scoped bool) {
	for _, format := range []string{"plain-time", "json"} {
		for _, level := range []string{"info", "warn"} {
			for _, flags := range [][]string{nil, {"--dry-run"}, {"--verbose"}, {"--quiet"}, {"--json"}, {"--quiet", "--json"}} {
				t.Run(format+"/"+level+"/"+strings.Join(flags, " "), func(t *testing.T) {
					_, server := newBulkCompletionFixture(t, "8.10", "normal")
					cfg := writeTestConfigForVersion(t, server.URL, "8.10")
					f, err := os.OpenFile(cfg, os.O_APPEND|os.O_WRONLY, 0600)
					require.NoError(t, err)
					_, err = fmt.Fprintf(f, "log:\n  level: %s\n  format: %s\n", level, format)
					require.NoError(t, err)
					require.NoError(t, f.Close())
					args := []string{"--config", cfg, "--tenant", "tenant-a", "update", "job", "--complete", "--set-vars", `{}`, "--type", "cleanup", "--auto-confirm"}
					if assignment {
						args = append(args, "--set-bid", "ORDER-123")
					}
					if scoped {
						args = append(args, "--pi-key", "2251799813711000,2251799813711002")
					}
					args = append(args, flags...)
					destination := "configured"
					if format == "json" {
						destination = "inherited"
					}
					stdout, stderr, err := runBulkCompletionTerminal(t, args, destination, true, false, nil)
					require.NoError(t, err, stderr)
					records := bulkCompletionDiagnosticRecords(t, stderr, format)
					mode := strings.Join(flags, " ")
					if strings.Contains(mode, "--json") {
						decodeBulkCompletionEnvelope(t, stdout)
						require.Empty(t, records)
						return
					}
					require.Empty(t, stdout)
					if level == "warn" || strings.Contains(mode, "--quiet") {
						require.Empty(t, records)
						return
					}
					messages := []string{}
					for _, record := range records {
						require.Equal(t, "INFO", record[0])
						messages = append(messages, record[1])
					}
					require.Contains(t, messages, "selected job(s): 1")
					if strings.Contains(mode, "--dry-run") {
						require.Contains(t, messages, "outcome: preview; no changes applied")
					} else {
						require.Contains(t, messages, "outcome: finished; accepted 1; observed completed 0; unsatisfied 0; not started 0")
					}
					if strings.Contains(mode, "--verbose") {
						require.Contains(t, strings.Join(messages, "\n"), "pi:2251799813711000")
					}
				})
			}
		}
	}
}
