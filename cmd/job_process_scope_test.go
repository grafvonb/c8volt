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
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/grafvonb/c8volt/c8volt/job"
	"github.com/grafvonb/c8volt/c8volt/process"
	"github.com/grafvonb/c8volt/internal/exitcode"
	"github.com/grafvonb/c8volt/testx"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

const (
	scopedJobRow    = `{"jobKey":"2251799813711967","processInstanceKey":"2251799813711000","processDefinitionId":"order","processDefinitionKey":"2251799813712000","tenantId":"tenant-a","state":"CREATED"}`
	scopedJobPage   = `{"items":[` + scopedJobRow + `],"page":{"totalItems":1}}`
	emptyScopedPage = `{"items":[],"page":{"totalItems":0}}`
)

// TestJobProcessScopeReadRoutes verifies each selector sends only the requests its route requires.
func TestJobProcessScopeReadRoutes(t *testing.T) {
	for _, tt := range []struct {
		name      string
		flags     []string
		discovery []scopeReadExchange
		jobFilter map[string]any
		Page      struct{ After string }
	}{
		{name: "definition ID", flags: []string{"-b", "order", "--pi-state", "ALL"}, jobFilter: map[string]any{"processDefinitionId": "order"}},
		{name: "definition key", flags: []string{"--pd-key", "2251799813712000"}, jobFilter: map[string]any{"processDefinitionKey": "2251799813712000"}},
		{name: "definition version and tag", flags: []string{"-b", "order", "--pd-version", "2", "--pd-version-tag", "stable"},
			discovery: []scopeReadExchange{{path: "/v2/process-definitions/search", filter: map[string]any{"processDefinitionId": "order", "version": float64(2), "versionTag": "stable"}, response: `{"items":[{"processDefinitionKey":"2251799813712000","processDefinitionId":"order","version":2,"versionTag":"stable","tenantId":"tenant-a"}],"page":{"totalItems":1}}`}},
			jobFilter: map[string]any{"processDefinitionKey": "2251799813712000", "processDefinitionId": "order"}},
		{name: "mixed instance state", flags: []string{"-b", "order", "--pi-state", "active"},
			discovery: []scopeReadExchange{{path: "/v2/process-instances/search", filter: map[string]any{"processDefinitionId": "order", "state": "ACTIVE"}, response: `{"items":[{"processInstanceKey":"2251799813711000","processDefinitionId":"order","state":"ACTIVE","tenantId":"tenant-a"}],"page":{"totalItems":1}}`}},
			jobFilter: map[string]any{"processDefinitionId": "order", "processInstanceKey": "2251799813711000"}},
		{name: "explicit set", flags: []string{"--pi-key", " 2251799813711001,2251799813711000", "--pi-key", "2251799813711001"},
			jobFilter: map[string]any{"processInstanceKey": map[string]any{"$in": []any{"2251799813711000", "2251799813711001"}}}},
		{name: "legacy instance key", flags: []string{"--pi-key", "2251799813711000"}, jobFilter: map[string]any{"processInstanceKey": "2251799813711000"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.jobFilter["state"] = "CREATED"
			cfg := newScopeReadFixture(t, "8.9", append(tt.discovery, scopeReadExchange{path: "/v2/jobs/search", filter: tt.jobFilter, response: scopedJobPage})...)
			stdout, stderr := executeRootForJobTestWithSeparateOutputs(t, append([]string{"--config", cfg, "--tenant", "tenant-a", "--keys-only", "get", "job", "-s", "created"}, tt.flags...)...)
			require.Equal(t, "2251799813711967\n", stdout)
			require.Empty(t, stderr)
		})
	}
}

// emptyJobScope covers both kinds of authoritative emptiness and a resolved
// nonempty scope whose job search ultimately finds no work.
type emptyJobScope struct {
	name, summary string
	flags         []string
	exchanges     []scopeReadExchange
	jobPages      float64
}

// emptyJobScopes shares the same route evidence between inspection and completion.
func emptyJobScopes() []emptyJobScope {
	native := scopeReadExchange{path: "/v2/jobs/search", filter: map[string]any{"processDefinitionId": "order"}, response: emptyScopedPage}
	definitions := scopeReadExchange{path: "/v2/process-definitions/search", filter: map[string]any{"processDefinitionId": "order", "versionTag": "stable"}, response: emptyScopedPage}
	instances := scopeReadExchange{path: "/v2/process-instances/search", filter: map[string]any{"state": "ACTIVE"}, response: emptyScopedPage}
	resolved := definitions
	resolved.response = `{"items":[{"processDefinitionKey":"2251799813712000","processDefinitionId":"order","versionTag":"stable","tenantId":"tenant-a"}],"page":{"totalItems":1}}`
	resolvedJobs := native
	resolvedJobs.filter = map[string]any{"processDefinitionId": "order", "processDefinitionKey": "2251799813712000"}
	return []emptyJobScope{
		{name: "native", summary: `bpmn-process-id="order"`, flags: []string{"-b", "order"}, exchanges: []scopeReadExchange{native}, jobPages: 1},
		{name: "definition", summary: `bpmn-process-id="order"; pd-version-tag="stable"`, flags: []string{"-b", "order", "--pd-version-tag", "stable"}, exchanges: []scopeReadExchange{definitions}},
		{name: "instance", summary: `pi-state="ACTIVE"`, flags: []string{"--pi-state", "active"}, exchanges: []scopeReadExchange{instances}},
		{name: "resolved without jobs", summary: `bpmn-process-id="order"; pd-version-tag="stable"`, flags: []string{"-b", "order", "--pd-version-tag", "stable"}, exchanges: []scopeReadExchange{resolved, resolvedJobs}, jobPages: 1},
	}
}

// TestJobProcessScopeReadEmptyModes proves exact empty read output across routes and versions.
func TestJobProcessScopeReadEmptyModes(t *testing.T) {
	for _, version := range []string{"8.8", "8.9", "8.10"} {
		for _, route := range emptyJobScopes() {
			for _, tt := range []struct {
				name  string
				flags []string
				want  string
			}{
				{name: "human", want: "found: 0\n"},
				{name: "quiet", flags: []string{"--quiet"}},
				{name: "keys", flags: []string{"--keys-only"}},
				{name: "total", flags: []string{"--total"}, want: "0\n"},
				{name: "quiet JSON", flags: []string{"--quiet", "--json", "--keys-only"}},
				{name: "quiet keys", flags: []string{"--quiet", "--keys-only"}},
				{name: "auto-confirm human", flags: []string{"--auto-confirm"}, want: "found: 0\n"},
				{name: "automated JSON", flags: []string{"--automation", "--json"}},
			} {
				t.Run(version+"/"+route.name+"/"+tt.name, func(t *testing.T) {
					cfg := newScopeReadFixture(t, version, route.exchanges...)
					args := append([]string{"--config", cfg, "--tenant", "tenant-a", "get", "job"}, route.flags...)
					stdout, stderr := executeRootForJobTestWithSeparateOutputs(t, append(args, tt.flags...)...)
					require.Empty(t, stderr)
					if slices.Contains(tt.flags, "--json") {
						envelope := decodeScopedJobEnvelope(t, stdout)
						require.Equal(t, OutcomeSucceeded, envelope.Outcome)
						require.Equal(t, []job.Job{}, envelope.Payload.Items)
						return
					}
					require.Equal(t, tt.want, stdout)
				})
			}
		}
	}
}

// scopeReadExchange describes one required call against a test-owned endpoint.
type scopeReadExchange struct {
	path, response string
	after          string
	from, jobSize  int
	filter         map[string]any
	headers        http.Header
	status         int
	observe        func()
}

// newScopeReadFixture checks request order, payload constraints and the absence of unexpected calls.
func newScopeReadFixture(t *testing.T, version string, exchanges ...scopeReadExchange) string {
	t.Helper()
	var mu sync.Mutex
	calls := 0
	server := newIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveVersionCheckTopology(w, r, version) {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		index := calls
		calls++
		if index >= len(exchanges) || r.Method != http.MethodPost || r.URL.Path != exchanges[index].path {
			t.Errorf("unexpected request %d: %s %s", index+1, r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		exchange := exchanges[index]
		if exchange.observe != nil {
			exchange.observe()
		}
		var request struct {
			Filter map[string]any
			Page   struct {
				After       string
				From, Limit int
			}
			Sort []map[string]string
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode %s: %v", r.URL.Path, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for field, want := range exchange.filter {
			if got := request.Filter[field]; !reflect.DeepEqual(want, got) {
				t.Errorf("request %d filter %s: got %v, expected %v", index+1, field, got, want)
			}
		}
		if request.Page.After != exchange.after {
			t.Errorf("request %d cursor: got %q, expected %q", index+1, request.Page.After, exchange.after)
		}
		if exchange.jobSize != 0 {
			if request.Page.From != exchange.from || request.Page.Limit != exchange.jobSize {
				t.Errorf("request %d page: got %+v, expected offset %d and size %d", index+1, request.Page, exchange.from, exchange.jobSize)
			}
			if !reflect.DeepEqual(request.Sort, []map[string]string{{"field": "jobKey", "order": "ASC"}}) {
				t.Errorf("request %d job order: got %v, expected jobKey ASC", index+1, request.Sort)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		for name, values := range exchange.headers {
			for _, value := range values {
				w.Header().Add(name, value)
			}
		}
		if exchange.status != 0 {
			w.WriteHeader(exchange.status)
		}
		fmt.Fprint(w, exchange.response)
	}))
	t.Cleanup(func() {
		server.Close()
		require.Equal(t, len(exchanges), calls)
	})
	return writeTestConfigForVersion(t, server.URL, version)
}

// TestJobProcessScopeReadInvalidInput verifies that parser conflicts fail before requests and keep the invalid exit class.
func TestJobProcessScopeReadInvalidInput(t *testing.T) {
	for _, tt := range []struct {
		flags []string
		want  string
	}{
		{[]string{"--key", "2251799813711967", "-b", "order"}, "--key cannot be combined"},
		{[]string{"-b", "order", "-"}, `unknown command "-"`},
		{[]string{"--pi-key", "2251799813711000", "--pi-state", "active"}, "--pi-key cannot be combined"},
		{[]string{"--pi-key", "2251799813711000,"}, "--pi-key value"},
		{[]string{"--pi-key", ""}, "--pi-key value"},
		{[]string{"--pi-key", "not-a-key"}, `--pi-key value "not-a-key" is not a valid key`},
		{[]string{"--pd-version", "2"}, "require --bpmn-process-id"},
		{[]string{"--pd-version-tag", "stable"}, "require --bpmn-process-id"},
		{[]string{"--pd-key", "2251799813712000", "-b", "order"}, "--pd-key is mutually exclusive"},
		{[]string{"--pd-key", "broken"}, "--pd-key value"},
		{[]string{"--parent-key", "broken"}, "--parent-key value"},
		{[]string{"--pi-state", "created"}, "invalid value for --pi-state"},
		{[]string{"--state", "active"}, "invalid value for --state"},
		{[]string{"-b", "order", "--element-instance-key", "0000000000000000"}, "is not a valid key"},
		{[]string{"--bid", ""}, "--bid requires a nonempty"},
		{[]string{"--roots-only", "--children-only"}, "using both --children-only and --roots-only"},
		{[]string{"--incidents-only", "--no-incidents-only"}, "using --incidents-only"},
		{[]string{"--incident-error-message", "blocked"}, "requires --direct-incidents-only"},
		{[]string{"--direct-incidents-only", "--incident-error-type", "broken"}, "invalid value for --incident-error-type"},
		{[]string{"--start-date-after", "02/01/2026"}, "expected YYYY-MM-DD"},
		{[]string{"--start-date-after", ""}, "expected YYYY-MM-DD"},
		{[]string{"--end-date-older-days", "-1"}, "expected non-negative integer"},
		{[]string{"--start-date-after", "2026-02-01", "--start-date-older-days", "0"}, "absolute and relative day filters cannot be combined"},
		{[]string{"--end-date-after", "2026-02-01", "--end-date-before", "2026-01-31"}, "invalid range"},
		{[]string{"--end-date-newer-days", "1", "--end-date-older-days", "2"}, "invalid range"},
		{[]string{"--var", "broken"}, "must use name=value syntax"},
		{[]string{"--total", "--limit", "3"}, "--total cannot be combined with --limit"},
		{[]string{"--total", "--keys-only"}, "--total cannot be combined with --keys-only"},
		{[]string{"--total", "--json"}, "--total cannot be combined with --json"},
	} {
		t.Run(strings.Join(tt.flags, "_"), func(t *testing.T) {
			cfg := newScopeReadFixture(t, "8.9")
			args := append([]string{"--config", cfg, "--no-version-check", "get", "job"}, tt.flags...)
			encoded, err := json.Marshal(args)
			require.NoError(t, err)
			stdout, stderr, err := testx.RunCmdSubprocessSeparate(t, "TestJobProcessScopeReadProcess", map[string]string{"C8VOLT_JOB_READ_ARGS": string(encoded)})
			var failed *exec.ExitError
			require.ErrorAs(t, err, &failed)
			require.Equal(t, exitcode.InvalidArgs, failed.ExitCode())
			if slices.Contains(tt.flags, "--json") {
				envelope := decodeScopedJobEnvelope(t, string(stdout))
				require.Equal(t, "invalid_input", envelope.Class)
				require.Contains(t, envelope.Detail.Message, tt.want)
				require.Empty(t, stderr)
			} else {
				require.Empty(t, stdout)
				// Positional arguments are rejected before Cobra prepares the command logger.
				if slices.Contains(tt.flags, "-") {
					require.Regexp(t, `^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} ERROR invalid input: unknown command "-" for "c8volt get job"\n$`, string(stderr))
					return
				}
				records := bulkCompletionDiagnosticRecords(t, string(stderr), "plain-time")
				require.Len(t, records, 1)
				require.Equal(t, "ERROR", records[0][0])
				require.Contains(t, records[0][1], tt.want)
			}
		})
	}
}

// TestJobProcessScopeExplicitBlankKey verifies the production exit and logger
// for conflicting key flags, before any backend request.
func TestJobProcessScopeExplicitBlankKey(t *testing.T) {
	for _, tt := range []struct {
		command []string
		want    string
	}{
		{[]string{"get", "job"}, "--key cannot be combined"},
		{[]string{"update", "job", "--complete"}, "without explicit job keys"},
	} {
		for _, key := range []string{"", " \t "} {
			t.Run(fmt.Sprintf("%s/%q", tt.command[0], key), func(t *testing.T) {
				server := newIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					t.Errorf("unexpected backend request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
				}))
				t.Cleanup(server.Close)
				cfg := writeTestConfigForVersion(t, server.URL, "8.9")
				args := append([]string{"--config", cfg}, tt.command...)
				args = append(args, "-b", "order", "--key", key)
				encoded, err := json.Marshal(args)
				require.NoError(t, err)
				capture := filepath.Join(t.TempDir(), "diagnostics.log")
				stdout, stderr, err := testx.RunCmdSubprocessSeparate(t, "TestFlagIntentMigrationProductionHelper", map[string]string{
					"C8VOLT_TEST_ARGS": string(encoded), "C8VOLT_TEST_DESTINATION": "leaf", "C8VOLT_TEST_CAPTURE": capture,
				})
				var failed *exec.ExitError
				require.ErrorAs(t, err, &failed)
				require.Equal(t, exitcode.InvalidArgs, failed.ExitCode())
				require.Empty(t, stdout)
				require.Empty(t, stderr)
				diagnostics, err := os.ReadFile(capture)
				require.NoError(t, err)
				records := bulkCompletionDiagnosticRecords(t, string(diagnostics), "plain-time")
				require.Len(t, records, 1)
				require.Equal(t, "ERROR", records[0][0])
				require.Contains(t, records[0][1], tt.want)
			})
		}
	}
}

// TestJobProcessScopeJobPredicateParity checks exact predicates through count,
// capped selection, preview, and rechecks before submission.
func TestJobProcessScopeJobPredicateParity(t *testing.T) {
	const first, second = "2251799813711967", "2251799813711968"
	for _, tt := range []struct {
		name    string
		options []string
		filter  map[string]string
	}{
		{
			name: "whitespace job type", options: []string{"--type", " "},
			filter: map[string]string{"type": " "},
		},
		{
			name: "padded literals and padded element key",
			options: []string{"--type", " cleanup ", "--worker", " worker ", "--element-id", " task ",
				"--element-instance-key", " 2251799813711001 "},
			filter: map[string]string{"type": " cleanup ", "worker": " worker ", "elementId": " task ",
				"elementInstanceKey": "2251799813711001"},
		},
		{
			name: "canonical element key", options: []string{"--element-instance-key", "2251799813711001"},
			filter: map[string]string{"elementInstanceKey": "2251799813711001"},
		},
		{
			name: "zero-padded element key", options: []string{"--element-instance-key", "0000000000000042"},
			filter: map[string]string{"elementInstanceKey": "42"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			filter := map[string]any{"processDefinitionId": "order"}
			row := strings.TrimSuffix(scopedJobRow, "}")
			for field, value := range tt.filter {
				filter[field] = value
				row += fmt.Sprintf(",%q:%q", field, value)
			}
			row += "}"
			var rows []string
			var drifted string
			for i, field := range []string{"type", "worker", "elementId", "elementInstanceKey"} {
				if value, ok := tt.filter[field]; ok {
					controlValue := strings.TrimSpace(value)
					if field == "elementInstanceKey" {
						controlValue = "2251799813711002"
					}
					control := strings.Replace(row, fmt.Sprintf("%q:%q", field, value), fmt.Sprintf("%q:%q", field, controlValue), 1)
					if drifted == "" {
						drifted = control
					}
					rows = append(rows, strings.Replace(control, first, strconv.FormatInt(2251799813711960+int64(i), 10), 1))
				}
			}
			rows = append(rows, row, strings.Replace(row, first, second, 1))
			discovery := scopeReadExchange{path: "/v2/jobs/search", filter: filter,
				response: fmt.Sprintf(`{"items":[%s],"page":{"totalItems":%d}}`, strings.Join(rows, ","), len(rows))}
			run := func(exchanges []scopeReadExchange, args ...string) string {
				t.Helper()
				cfg := newScopeReadFixture(t, "8.9", exchanges...)
				args = append(append([]string{"--config", cfg, "--tenant", "tenant-a"}, args...), "-b", "order")
				stdout, stderr := executeRootForJobTestWithSeparateOutputs(t, append(args, tt.options...)...)
				require.Empty(t, stderr)
				return stdout
			}
			require.Equal(t, first+"\n"+second+"\n", run([]scopeReadExchange{discovery}, "get", "job", "--keys-only"))
			require.Equal(t, first+"\n", run([]scopeReadExchange{discovery}, "get", "job", "--keys-only", "--limit", "1"))
			require.Equal(t, "2\n", run([]scopeReadExchange{discovery}, "get", "job", "--total"))

			preview := run([]scopeReadExchange{discovery}, "update", "job", "--complete", "--quiet", "--json", "--dry-run", "--limit", "1")
			payload := requireJSONObject(t, decodeBulkCompletionEnvelope(t, preview)["payload"])
			require.Equal(t, true, payload["limited"])
			candidates := payload["candidates"].([]any)
			require.Len(t, candidates, 1)
			require.Equal(t, first, requireJSONObject(t, candidates[0])["key"])

			lookup := scopeReadExchange{path: "/v2/jobs/search", filter: map[string]any{"jobKey": first},
				response: `{"items":[` + row + `],"page":{"totalItems":1}}`}
			submit := scopeReadExchange{path: "/v2/jobs/" + first + "/completion", status: http.StatusNoContent}
			executed := run([]scopeReadExchange{discovery, lookup, submit}, "update", "job", "--complete",
				"--quiet", "--json", "--auto-confirm", "--no-wait", "--limit", "1")
			require.Equal(t, "accepted", decodeBulkCompletionEnvelope(t, executed)["outcome"])

			lookup.response = `{"items":[` + drifted + `],"page":{"totalItems":1}}`
			cfg := newScopeReadFixture(t, "8.9", discovery, lookup)
			args := []string{"--config", cfg, "--tenant", "tenant-a", "update", "job", "--complete",
				"--quiet", "--json", "--auto-confirm", "--no-wait", "--limit", "1", "-b", "order"}
			stdout, stderr, err := runBulkCompletionTerminal(t, append(args, tt.options...), "configured", true, false, nil)
			require.Empty(t, stderr)
			payload = requireCompletionAcceptanceFailure(t, stdout, err)
			outcome := requireJSONObject(t, requireCompletionAcceptancePartition(t, payload, []string{first})[0])
			require.Equal(t, "scope_changed", outcome["reason"])
		})
	}
}

// TestJobProcessScopeReadProcess executes the public CLI entry point in a subprocess so exit classes are observable.
func TestJobProcessScopeReadProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" || os.Getenv(testx.CmdSubprocessNameEnv) != t.Name() {
		return
	}
	var args []string
	require.NoError(t, json.Unmarshal([]byte(os.Getenv("C8VOLT_JOB_READ_ARGS")), &args))
	os.Args = append([]string{"c8volt"}, args...)
	Execute()
	os.Exit(0)
}

// TestJobProcessScopeParsedPredicates checks typed filters, command-local isolation and one relative-date clock reading.
func TestJobProcessScopeParsedPredicates(t *testing.T) {
	cmd := &cobra.Command{}
	scope := registerJobProcessScopeFlags(cmd)
	untouched := &cobra.Command{}
	other := registerJobProcessScopeFlags(untouched)
	previous := relativeDayNow
	t.Cleanup(func() { relativeDayNow = previous })
	reads := 0
	relativeDayNow = func() time.Time {
		reads++
		return time.Date(2026, 12, 11, 23, 59, 59, 0, time.UTC).AddDate(0, 0, reads-1)
	}

	require.NoError(t, cmd.ParseFlags([]string{
		"-b", "order", "--pd-version", "2", "--pd-version-tag", "stable", "--pi-state", "CaNcElLeD",
		"--bid", " literal,*, value ", "--parent-key", "2251799813711002", "--children-only", "--orphan-children-only",
		"--start-date-newer-days", "3", "--start-date-older-days", "0",
		"--end-date-newer-days", "0", "--end-date-older-days", "0",
		"--direct-incidents-only", "--incident-error-type", "job_no_retries", "--incident-error-message", "blocked",
		"--var-exists", "department,owner", "--var", `region.$in=["us,west","eu"]`, "--var", "retries=0", "--var-like", "customer=smith*",
	}))
	request, err := scope.parse(cmd)
	require.NoError(t, err)
	require.Equal(t, 1, reads)
	require.Empty(t, request.Keys)
	require.Equal(t, process.ProcessInstanceFilter{
		BpmnProcessId: "order", ProcessVersion: 2, ProcessVersionTag: "stable", State: process.StateCanceled,
		BusinessId: new(" literal,*, value "), ParentKey: "2251799813711002", HasParent: new(true),
		StartDateAfter: "2026-12-08", StartDateBefore: "2026-12-11",
		EndDateAfter: "2026-12-11", EndDateBefore: "2026-12-11",
		VariableFilters: process.ProcessInstanceVariableFilterSet{Clauses: []process.ProcessInstanceVariableFilterClause{
			{Name: "department", Operator: process.ProcessInstanceVariableFilterOperatorExists, Exists: new(true), Source: "--var-exists"},
			{Name: "owner", Operator: process.ProcessInstanceVariableFilterOperatorExists, Exists: new(true), Source: "--var-exists"},
			{Name: "region", Operator: process.ProcessInstanceVariableFilterOperatorIn, Value: `["us,west","eu"]`, Source: "--var"},
			{Name: "retries", Operator: process.ProcessInstanceVariableFilterOperatorEq, Value: "0", Source: "--var"},
			{Name: "customer", Operator: process.ProcessInstanceVariableFilterOperatorLike, Value: "smith*", Source: "--var-like"},
		}},
	}, request.Search.Filter)
	require.Equal(t, process.ProcessInstanceSearchLocalFilters{
		ChildrenOnly: true, OrphanChildrenOnly: true, DirectIncidentsOnly: true, IncidentState: "ACTIVE",
		IncidentErrorType: "JOB_NO_RETRIES", IncidentErrorMessage: "blocked",
	}, request.Search.LocalFilters)
	next, err := other.parse(untouched)
	require.NoError(t, err)
	require.Nil(t, next)
}

// TestJobProcessScopeReadSparseCapAndTotal proves that sparse pages and duplicates do not consume the final matching cap.
func TestJobProcessScopeReadSparseCapAndTotal(t *testing.T) {
	for _, tt := range []struct {
		name  string
		flags []string
		want  string
		full  bool
	}{
		{"capped", []string{"--limit", "2", "--keys-only"}, "2251799813711967\n2251799813711968\n", false},
		{"total", []string{"--total"}, "3\n", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			native := map[string]any{"processDefinitionId": "order"}
			exchanges := []scopeReadExchange{
				{path: "/v2/jobs/search", filter: native, response: `{"items":[` + strings.Replace(scopedJobRow, `"order"`, `"different"`, 1) + `],"page":{"totalItems":5,"endCursor":"sparse"}}`},
				{path: "/v2/jobs/search", filter: native, response: `{"items":[` + scopedJobRow + `,` + scopedJobRow + `],"page":{"totalItems":5,"endCursor":"duplicate"}}`, after: "sparse"},
				{path: "/v2/jobs/search", filter: native, response: `{"items":[` + strings.Replace(scopedJobRow, "2251799813711967", "2251799813711968", 1) + `],"page":{"totalItems":5,"endCursor":"two"}}`, after: "duplicate"},
			}
			if tt.full {
				exchanges = append(exchanges, scopeReadExchange{path: "/v2/jobs/search", filter: native, response: `{"items":[` + strings.Replace(scopedJobRow, "2251799813711967", "2251799813711969", 1) + `],"page":{"totalItems":5}}`, after: "two"})
			}
			cfg := newScopeReadFixture(t, "8.9", exchanges...)
			stdout, stderr, err := runJobCommandTerminal(t, "get", append([]string{"--config", cfg, "--tenant", "tenant-a", "get", "job", "-b", "order", "--automation", "-n", "2"}, tt.flags...), "configured", true, false, nil)
			require.NoError(t, err, stderr)
			require.Empty(t, stderr)
			require.Equal(t, tt.want, stdout)
		})
	}
}

// TestJobProcessScopeReadTerminal verifies prompt-free exhaustion and plain-stderr paging with redirected stdout.
func TestJobProcessScopeReadTerminal(t *testing.T) {
	for _, destination := range []string{"configured", "inherited"} {
		t.Run(destination+"/empty", func(t *testing.T) {
			cfg := newScopeReadFixture(t, "8.9", scopeReadExchange{
				path: "/v2/process-definitions/search", filter: map[string]any{"processDefinitionId": "order", "version": float64(2)}, response: emptyScopedPage,
			})
			args := []string{"--config", cfg, "--tenant", "tenant-a", "get", "job", "-b", "order", "--pd-version", "2"}
			stdout, stderr, err := runJobCommandTerminal(t, "get", args, destination, true, false, nil)
			require.NoError(t, err, stderr)
			require.Empty(t, stderr)
			require.Equal(t, "found: 0\n", stdout)
		})
		t.Run(destination+"/decline", func(t *testing.T) {
			cfg := newScopeReadFixture(t, "8.9", scopeReadExchange{
				path: "/v2/jobs/search", filter: map[string]any{"processDefinitionId": "order"},
				response: `{"items":[` + scopedJobRow + `],"page":{"totalItems":2,"endCursor":"more"}}`,
			})
			args := []string{"--config", cfg, "--tenant", "tenant-a", "--keys-only", "--log-format", "json", "get", "job", "-b", "order", "-n", "1"}
			const prompt = "Fetched 1 job(s) on this page (1 loaded). More matching jobs remain.\nContinue? [y/N]: "
			stdout, stderr, err := runJobCommandTerminal(t, "get", args, destination, true, false, []testx.CmdTerminalExchange{{Prompt: prompt, Response: "n"}})
			require.NoError(t, err, stderr)
			require.Equal(t, prompt, stderr)
			require.Equal(t, "2251799813711967\n", stdout)
		})
	}
}

// decodeScopedJobEnvelope verifies the stable payload and rejects even one trailing record.
func decodeScopedJobEnvelope(t *testing.T, stdout string) ResultEnvelope[job.SearchResult] {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(stdout))
	var envelope ResultEnvelope[job.SearchResult]
	require.NoError(t, decoder.Decode(&envelope), stdout)
	require.Equal(t, "get job", envelope.Command)
	require.ErrorIs(t, decoder.Decode(new(any)), io.EOF)
	return envelope
}

// TestJobProcessScopeReadDiagnostics proves that both job and upstream failures keep their original exit and configured log routing.
func TestJobProcessScopeReadDiagnostics(t *testing.T) {
	const remoteKey = "2251799813719999"
	const response = `{"title":"Service Unavailable","detail":"POST https://private.invalid/v2/jobs/2251799813719999 body-marker","leaseToken":"lease-secret-value"}`
	for _, tt := range []struct {
		name, format, destination                                 string
		flags                                                     []string
		debug, configDebug, upstream, late, machine, suppressExit bool
	}{
		{name: "plain normal", format: "plain-time", destination: "configured"},
		{name: "structured verbose", format: "json", destination: "inherited", flags: []string{"--verbose"}, upstream: true},
		{name: "plain quiet", format: "plain-time", destination: "configured", flags: []string{"--quiet"}},
		{name: "structured debug flag", format: "json", destination: "configured", flags: []string{"--debug"}, debug: true, upstream: true},
		{name: "plain configured debug", format: "plain-time", destination: "inherited", debug: true, configDebug: true},
		{name: "partial JSON", format: "json", destination: "inherited", flags: []string{"--json", "--quiet"}, late: true, machine: true},
		{name: "suppressed exit", format: "plain-time", destination: "configured", flags: []string{"--no-err-codes"}, suppressExit: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := "/v2/jobs/search"
			selector := []string{"-b", "order"}
			if tt.upstream {
				path = "/v2/process-instances/search"
				selector = []string{"--pi-state", "active"}
			}
			failed := scopeReadExchange{
				path: path, status: http.StatusServiceUnavailable, response: response,
				headers: http.Header{
					"Set-Cookie":       {"SESSION=lease-secret-value; Path=/; HttpOnly"},
					"X-Request-Id":     {"trace-lease-secret-value"},
					"X-Correlation-Id": {"safe-scope-correlation"},
				},
			}
			var exchanges []scopeReadExchange
			if tt.late {
				exchanges = append(exchanges, scopeReadExchange{
					path: path, response: `{"items":[` + scopedJobRow + `],"page":{"totalItems":2,"endCursor":"more"}}`,
				})
				failed.after = "more"
			}
			cfg := newScopeReadFixture(t, "8.9", append(exchanges, failed)...)
			level := "info"
			if tt.configDebug {
				level = "debug"
			}
			file, err := os.OpenFile(cfg, os.O_APPEND|os.O_WRONLY, 0600)
			require.NoError(t, err)
			_, err = fmt.Fprintf(file, "log:\n  level: %s\n  format: %s\n", level, tt.format)
			require.NoError(t, err)
			require.NoError(t, file.Close())
			args := append([]string{"--config", cfg, "--tenant", "tenant-a", "get", "job", "--no-version-check"}, selector...)
			args = append(args, tt.flags...)
			stdout, stderr, err := runJobCommandTerminal(t, "get", args, tt.destination, false, false, nil)
			if tt.suppressExit {
				require.NoError(t, err)
			} else {
				var failed *exec.ExitError
				require.ErrorAs(t, err, &failed)
				require.Equal(t, exitcode.Unavailable, failed.ExitCode())
			}
			var errors, debugs []string
			for _, record := range bulkCompletionDiagnosticRecords(t, stderr, tt.format) {
				switch record[0] {
				case "ERROR":
					errors = append(errors, record[1])
				case "DEBUG":
					debugs = append(debugs, record[1])
				}
			}
			if tt.machine {
				require.Empty(t, errors)
				envelope := decodeScopedJobEnvelope(t, stdout)
				require.Equal(t, OutcomeFailed, envelope.Outcome)
				require.Equal(t, "unavailable", envelope.Class)
				require.Contains(t, envelope.Detail.Message, "body-marker")
				require.Len(t, envelope.Payload.Items, 1)
				require.Equal(t, "2251799813711967", envelope.Payload.Items[0].Key)
			} else {
				require.Empty(t, stdout)
				require.Equal(t, []string{"get jobs: gateway HTTP 503: service error; check service health and proxy logs"}, errors)
			}
			for _, marker := range []string{"private.invalid", "body-marker", remoteKey, "lease-secret-value"} {
				require.NotContains(t, stderr, marker)
			}
			if tt.debug {
				diagnostics := strings.Join(debugs, "\n")
				require.Contains(t, diagnostics, "POST "+path)
				require.Contains(t, diagnostics, "status=503")
				require.Contains(t, diagnostics, "correlation-id=safe-scope-correlation")
				require.NotContains(t, diagnostics, "request-id=")
			} else {
				require.Empty(t, debugs)
				require.NotContains(t, stderr, "POST")
				require.NotContains(t, stderr, path)
				require.NotContains(t, stderr, "127.0.0.1")
			}
		})
	}
}

// TestJobProcessScopeReadVersionRestrictions verifies compatibility errors before discovery can yield an empty result.
func TestJobProcessScopeReadVersionRestrictions(t *testing.T) {
	for _, version := range []string{"8.8", "8.9"} {
		for _, tt := range []struct {
			flags []string
			want  string
		}{
			{[]string{"--bid", "opaque,*"}, "get jobs: --bid requires Camunda 8.10"},
			{[]string{"--pi-state", "suspended"}, "get jobs: --pi-state suspended requires Camunda 8.10"},
		} {
			t.Run(version+"/"+tt.flags[0], func(t *testing.T) {
				cfg := newScopeReadFixture(t, version)
				args := append([]string{"--config", cfg, "get", "job", "-b", "order", "--no-version-check"}, tt.flags...)
				stdout, stderr, err := runJobCommandTerminal(t, "get", args, "configured", false, false, nil)
				require.Empty(t, stdout)
				var failed *exec.ExitError
				require.ErrorAs(t, err, &failed)
				require.Equal(t, exitcode.Error, failed.ExitCode())
				require.Equal(t, [][2]string{{"ERROR", tt.want}}, bulkCompletionDiagnosticRecords(t, stderr, "plain-time"))
			})
		}
	}
}

// TestJobProcessScopeInstancePredicateParity checks both command parsers, the
// wire mapping, and the same job membership after supporting incident lookups.
func TestJobProcessScopeInstancePredicateParity(t *testing.T) {
	const owner = "2251799813711000"
	jobRequest := scopeReadExchange{path: "/v2/jobs/search", filter: map[string]any{"processInstanceKey": owner}, response: scopedJobPage}
	check := func(t *testing.T, version string, selectors []string, upstream ...scopeReadExchange) {
		t.Helper()
		exchanges := append(upstream, jobRequest)
		readCfg := newScopeReadFixture(t, version, exchanges...)
		stdout, stderr := executeRootForJobTestWithSeparateOutputs(t, append([]string{"--config", readCfg, "--tenant", "tenant-a", "--keys-only", "get", "job"}, selectors...)...)
		require.Equal(t, "2251799813711967\n", stdout)
		require.Empty(t, stderr)
		previewCfg := newScopeReadFixture(t, version, exchanges...)
		preview, stderr := executeRootForJobTestWithSeparateOutputs(t, append([]string{"--config", previewCfg, "--tenant", "tenant-a", "--quiet", "--json", "update", "job", "--complete", "--dry-run"}, selectors...)...)
		require.Empty(t, stderr)
		envelope := decodeBulkCompletionEnvelope(t, preview)
		require.Equal(t, "succeeded", envelope["outcome"])
		payload := requireJSONObject(t, envelope["payload"])
		candidates := payload["candidates"].([]any)
		require.Len(t, candidates, 1)
		require.Equal(t, strings.TrimSuffix(stdout, "\n"), requireJSONObject(t, candidates[0])["key"])
	}
	t.Run("business identity dates relationships variables and state", func(t *testing.T) {
		const businessID = " literal,*, value "
		selectors := []string{"--bid", businessID, "--pi-state", "suspended", "--start-date-after", "2026-01-01", "--start-date-before", "2026-01-31",
			"--roots-only", "--no-incidents-only", "--var-like", "customer=smith*"}
		check(t, "8.10", selectors, scopeReadExchange{
			path: "/v2/process-instances/search",
			filter: map[string]any{
				"businessId": businessID, "state": "SUSPENDED", "hasIncident": false,
				"startDate": map[string]any{"$gte": "2026-01-01T00:00:00Z", "$lte": "2026-01-31T23:59:59.999999999Z"},
				"variables": []any{map[string]any{"name": "customer", "value": map[string]any{"$like": "smith*"}}},
			},
			response: `{"items":[{"processInstanceKey":"` + owner + `","businessId":"` + businessID + `","state":"SUSPENDED","hasIncident":false,"tenantId":"tenant-a","startDate":"2026-01-31T23:00:00Z"}],"page":{"totalItems":1}}`,
		})
	})

	for _, version := range []string{"8.8", "8.9", "8.10"} {
		t.Run(version+"/direct incident details", func(t *testing.T) {
			selectors := []string{"--direct-incidents-only", "--incident-error-type", "job_no_retries", "--incident-error-message", "blocked"}
			path := "/v2/process-instances/" + owner + "/incidents/search"
			var filter map[string]any
			if version != "8.8" {
				filter = map[string]any{"state": "ACTIVE", "errorType": "JOB_NO_RETRIES", "tenantId": "tenant-a"}
			}
			check(t, version, selectors,
				scopeReadExchange{path: "/v2/process-instances/search", response: `{"items":[{"processInstanceKey":"` + owner + `","tenantId":"tenant-a","hasIncident":true}],"page":{"totalItems":1}}`},
				scopeReadExchange{path: path, filter: filter, response: `{"items":[],"page":{"totalItems":2,"endCursor":"next-incident"}}`},
				scopeReadExchange{path: path, filter: filter, after: "next-incident",
					response: `{"items":[{"incidentKey":"2251799813711720","processInstanceKey":"` + owner + `","tenantId":"tenant-a","state":"ACTIVE","errorType":"JOB_NO_RETRIES","errorMessage":"unrelated failure"}],"page":{"totalItems":2,"endCursor":"last-incident"}}`},
				scopeReadExchange{path: path, filter: filter, after: "last-incident",
					response: `{"items":[{"incidentKey":"2251799813711721","processInstanceKey":"` + owner + `","tenantId":"tenant-a","state":"ACTIVE","errorType":"JOB_NO_RETRIES","errorMessage":"discovery BLOCKED"}],"page":{"totalItems":2}}`},
			)
		})
	}
}

// TestJobProcessScopeReadNativeEmpty requires an exhausted job search before reporting a native empty result.
func TestJobProcessScopeReadNativeEmpty(t *testing.T) {
	cfg := newScopeReadFixture(t, "8.8", scopeReadExchange{
		path: "/v2/jobs/search", filter: map[string]any{"processDefinitionId": "order"}, response: emptyScopedPage,
	})
	stdout, stderr := executeRootForJobTestWithSeparateOutputs(t, "--config", cfg, "--quiet", "--json",
		"get", "job", "-b", "order", "--limit", "3")
	require.Empty(t, stderr)
	envelope := decodeScopedJobEnvelope(t, stdout)
	require.Equal(t, OutcomeSucceeded, envelope.Outcome)
	require.Equal(t, job.SearchResult{Items: []job.Job{}, Limit: 3}, envelope.Payload)
}
