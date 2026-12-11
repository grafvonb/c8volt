// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/grafvonb/c8volt/c8volt/foptions"
	"github.com/grafvonb/c8volt/c8volt/job"
	"github.com/grafvonb/c8volt/consts"
	"github.com/grafvonb/c8volt/internal/exitcode"
	"github.com/grafvonb/c8volt/testx"
	"github.com/grafvonb/c8volt/testx/activitysink"
	"github.com/stretchr/testify/require"
)

// TestGetJobCommand_HumanOutput preserves the existing command contract with advisory-aware fixtures.
func TestGetJobCommand_HumanOutput(t *testing.T) {
	var requests []string
	srv := newJobLookupServer(t, "8.8", &requests, `{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":2,"deadline":"2026-05-08T10:15:00Z","processInstanceKey":"2251799813711000","elementInstanceKey":"2251799813711001","errorCode":"PAYMENT_ERROR","errorMessage":"worker failed","tenantId":"tenant-a"}],"page":{"totalItems":1,"hasMoreTotalItems":false}}`)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.8")

	output := executeRootForJobTest(t, "--config", cfgPath, "get", "job", "--key", "2251799813711967")

	require.Equal(t, []string{"POST /v2/jobs/search"}, requests)
	require.Equal(t, "2251799813711967 tenant-a FAILED pi:2251799813711000 ei:2251799813711001 r:2 d:2026-05-08T10:15:00.000 ec:PAYMENT_ERROR err:worker failed\n", output)
}

// TestGetJobCommand_HTTPFallbackActivityUsesCommandContext verifies job search preserves fallback activity.
func TestGetJobCommand_HTTPFallbackActivityUsesCommandContext(t *testing.T) {
	resetHTTPFallbackActivityRenderMode(t)
	sink := &activitysink.Sink{}
	cmd := newHTTPFallbackActivityCommand(sink)
	api := jobActivityAPI{}

	_, _, err := searchJobsWithPaging(cmd, api, job.SearchRequest{BatchSize: 1, Limit: 1})
	require.NoError(t, err)

	requireHTTPFallbackActivityStarts(t, sink, "searching jobs")
}

// TestGetJobCommand_HumanOutputKeepsLongErrorMessageInlineByDefault preserves the existing command contract with advisory-aware fixtures.
func TestGetJobCommand_HumanOutputKeepsLongErrorMessageInlineByDefault(t *testing.T) {
	longMessage := "Process instance could not be deleted. Error: Failed DELETE to https://example.invalid/orchestration/v1/process-instances/6755399441384051, due to Unsuccessful response: Code 400, body: {\"status\":400,\"message\":\"Process instances needs to be in one of the states [COMPLETED, CANCELED]\"}"
	var requests []string
	response := `{"items":[{"jobKey":"2251799814014237","state":"FAILED","retries":0,"deadline":"2026-04-23T01:07:49Z","processInstanceKey":"2251799814014230","elementInstanceKey":"2251799814014236","errorMessage":` + strconv.Quote(longMessage) + `,"tenantId":"tenant-a"}],"page":{"totalItems":1,"hasMoreTotalItems":false}}`
	srv := newJobLookupServer(t, "8.9", &requests, response)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.9")

	output := executeRootForJobTest(t, "--config", cfgPath, "get", "job", "--key", "2251799814014237")

	require.Equal(t, []string{"POST /v2/jobs/search"}, requests)
	require.Equal(t, "2251799814014237 tenant-a FAILED pi:2251799814014230 ei:2251799814014236 r:0 d:2026-04-23T01:07:49.000 err:"+longMessage+"\n", output)
}

// TestGetJobCommand_HumanOutputTruncatesErrorMessageWhenLimitIsSet preserves the existing command contract with advisory-aware fixtures.
func TestGetJobCommand_HumanOutputTruncatesErrorMessageWhenLimitIsSet(t *testing.T) {
	var requests []string
	response := `{"items":[{"jobKey":"2251799814014237","state":"FAILED","retries":0,"errorMessage":"Process instance could not be deleted","tenantId":"tenant-a"}],"page":{"totalItems":1,"hasMoreTotalItems":false}}`
	srv := newJobLookupServer(t, "8.9", &requests, response)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.9")

	output := executeRootForJobTest(t, "--config", cfgPath, "get", "job", "--key", "2251799814014237", "--error-message-limit", "16")

	require.Equal(t, []string{"POST /v2/jobs/search"}, requests)
	require.Equal(t, "2251799814014237 tenant-a FAILED r:0 err:Process instance...\n", output)
}

func TestGetJobCommand_RejectsJSONErrorMessageLimit(t *testing.T) {
	root := Root()
	resetCommandTreeFlags(root)
	resetGetJobFlagState()
	t.Cleanup(func() {
		resetCommandTreeFlags(root)
		resetGetJobFlagState()
		flagViewAsJson = false
	})

	flagViewAsJson = true
	flagGetJobKey = "2251799814014237"
	require.NoError(t, getJobCmd.Flags().Set("error-message-limit", "16"))

	err := validateGetJobFlags(getJobCmd)

	require.Error(t, err)
	require.Contains(t, err.Error(), "--error-message-limit cannot be combined with --json")
}

// TestGetJobCommand_JSONOutput preserves the existing command contract with advisory-aware fixtures.
func TestGetJobCommand_JSONOutput(t *testing.T) {
	var requests []string
	srv := newJobLookupServer(t, "8.8", &requests, `{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":2,"processInstanceKey":"2251799813711000","elementInstanceKey":"2251799813711001","tenantId":"tenant-a"}],"page":{"totalItems":1,"hasMoreTotalItems":false}}`)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.8")

	output := executeRootForJobTest(t, "--config", cfgPath, "--json", "get", "job", "--key", "2251799813711967")

	require.Equal(t, []string{"POST /v2/jobs/search"}, requests)
	var envelope map[string]any
	require.NoError(t, json.Unmarshal([]byte(output), &envelope))
	require.Equal(t, string(OutcomeSucceeded), envelope["outcome"])
	require.Equal(t, "get job", envelope["command"])
	job := requireJSONObject(t, envelope["payload"])
	require.Equal(t, "2251799813711967", job["key"])
	require.Equal(t, "FAILED", job["state"])
	require.Equal(t, float64(2), job["retries"])
	require.Equal(t, "2251799813711000", job["processInstanceKey"])
	require.Equal(t, "2251799813711001", job["elementInstanceKey"])
	require.Equal(t, "tenant-a", job["tenantId"])
}

func TestGetJobCommand_KeyedLookupRejectsSearchFiltersBeforeLookup(t *testing.T) {
	root := Root()
	resetCommandTreeFlags(root)
	resetGetJobFlagState()
	t.Cleanup(func() {
		resetCommandTreeFlags(root)
		resetGetJobFlagState()
	})

	flagGetJobKey = "2251799813711967"
	flagGetJobState = "FAILED"
	require.NoError(t, getJobCmd.Flags().Set("state", "FAILED"))

	err := validateGetJobFlags(getJobCmd)

	require.Error(t, err)
	require.Contains(t, err.Error(), "--key cannot be combined with job search filters: --state")
}

// TestGetJobCommand_SearchModeAcceptsNoKey verifies omitted --key now selects
// bounded list/search mode instead of the old keyed-only validation path.
func TestGetJobCommand_SearchModeAcceptsNoKey(t *testing.T) {
	var bodies []map[string]any
	srv := newJobSearchServer(t, "8.9", &bodies, `{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":0,"type":"payment-worker","worker":"worker-a","kind":"BPMN_ELEMENT","processInstanceKey":"2251799813711000","elementInstanceKey":"2251799813711001","elementId":"charge-card","tenantId":"tenant-a"}],"page":{"totalItems":1,"hasMoreTotalItems":false}}`)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.9")

	output := executeRootForJobTest(t, "--config", cfgPath, "get", "job", "--state", "failed", "--type", "payment-worker", "--pi-key", "2251799813711000", "--element-instance-key", "2251799813711001", "--element-id", "charge-card", "--worker", "worker-a", "--retries", "0", "--kind", "bpmn_element", "--listener-event-type", "unspecified", "--limit", "1")

	require.Equal(t, "2251799813711967 tenant-a BPMN_ELEMENT charge-card FAILED tp:payment-worker worker:worker-a pi:2251799813711000 ei:2251799813711001 r:0\nfound: 1\n", output)
	require.Len(t, bodies, 1)
	filter := requireJSONObject(t, bodies[0]["filter"])
	require.Equal(t, "FAILED", filter["state"])
	require.Equal(t, "payment-worker", filter["type"])
	require.Equal(t, "2251799813711000", filter["processInstanceKey"])
	require.Equal(t, "2251799813711001", filter["elementInstanceKey"])
	require.Equal(t, "charge-card", filter["elementId"])
	require.Equal(t, "worker-a", filter["worker"])
	require.Equal(t, float64(0), filter["retries"])
	require.Equal(t, "BPMN_ELEMENT", filter["kind"])
	require.Equal(t, "UNSPECIFIED", filter["listenerEventType"])
	page := requireJSONObject(t, bodies[0]["page"])
	require.Equal(t, float64(1), page["limit"])
}

// TestGetJobCommand_SearchModeBatchSizeShorthandPagesUntilComplete preserves the existing command contract with advisory-aware fixtures.
func TestGetJobCommand_SearchModeBatchSizeShorthandPagesUntilComplete(t *testing.T) {
	var bodies []map[string]any
	srv := newJobSearchServerResponses(t, "8.9", &bodies,
		`{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":0}],"page":{"totalItems":2,"hasMoreTotalItems":false}}`,
		`{"items":[{"jobKey":"2251799813711968","state":"FAILED","retries":1}],"page":{"totalItems":2,"hasMoreTotalItems":false}}`,
	)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.9")

	output := executeRootForJobTest(t, "--config", cfgPath, "--auto-confirm", "get", "job", "-n", "2")

	require.Contains(t, output, "2251799813711967")
	require.Contains(t, output, "2251799813711968")
	require.Contains(t, output, "found: 2")
	require.Len(t, bodies, 2)
	page := requireJSONObject(t, bodies[0]["page"])
	require.Equal(t, float64(2), page["limit"])
	require.Equal(t, float64(0), page["from"])
	page = requireJSONObject(t, bodies[1]["page"])
	require.Equal(t, float64(2), page["limit"])
	require.Equal(t, float64(1), page["from"])
}

// TestGetJobCommand_DeclinedPagingUsesCommandStderr verifies the caller passes its stderr writer and stops before another job page.
func TestGetJobCommand_DeclinedPagingUsesCommandStderr(t *testing.T) {
	var bodies []map[string]any
	srv := newJobSearchServerResponses(t, "8.9", &bodies,
		`{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":0}],"page":{"totalItems":2,"hasMoreTotalItems":true}}`,
		`{"items":[{"jobKey":"2251799813711968","state":"FAILED","retries":1}],"page":{"totalItems":2,"hasMoreTotalItems":false}}`,
	)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.9")

	prevConfirm := confirmCmdOrAbortFn
	confirmCmdOrAbortFn = func(writer io.Writer, autoConfirm bool, prompt string) error {
		_, err := writer.Write([]byte("job paging prompt writer\n"))
		require.NoError(t, err)
		require.False(t, autoConfirm)
		require.Contains(t, prompt, "More matching jobs remain")
		return localPreconditionError(ErrCmdAborted)
	}
	t.Cleanup(func() { confirmCmdOrAbortFn = prevConfirm })

	stdout, stderr := executeRootForJobTestWithSeparateOutputs(t,
		"--config", cfgPath,
		"--keys-only",
		"get", "job",
		"--batch-size", "1",
	)

	require.Len(t, bodies, 1)
	require.Equal(t, "2251799813711967\n", stdout)
	require.Equal(t, "job paging prompt writer\n", stderr)
}

// TestGetJobCommand_SearchModeLimitShorthandCapsPagedSearch preserves the existing command contract with advisory-aware fixtures.
func TestGetJobCommand_SearchModeLimitShorthandCapsPagedSearch(t *testing.T) {
	var bodies []map[string]any
	srv := newJobSearchServerResponses(t, "8.9", &bodies,
		`{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":0}],"page":{"totalItems":2,"hasMoreTotalItems":false}}`,
		`{"items":[{"jobKey":"2251799813711968","state":"FAILED","retries":1}],"page":{"totalItems":2,"hasMoreTotalItems":false}}`,
	)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.9")

	output := executeRootForJobTest(t, "--config", cfgPath, "get", "job", "-n", "1", "-l", "1")

	require.Contains(t, output, "2251799813711967")
	require.NotContains(t, output, "2251799813711968")
	require.Contains(t, output, "found: 1")
	require.Len(t, bodies, 1)
	page := requireJSONObject(t, bodies[0]["page"])
	require.Equal(t, float64(1), page["limit"])
	require.Equal(t, float64(0), page["from"])
}

// TestGetJobCommand_SearchVerboseProgress verifies paged job search reports durable progress away from stdout.
func TestGetJobCommand_SearchVerboseProgress(t *testing.T) {
	var bodies []map[string]any
	srv := newJobSearchServerResponses(t, "8.9", &bodies,
		`{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":0},{"jobKey":"2251799813711968","state":"FAILED","retries":1}],"page":{"totalItems":3,"hasMoreTotalItems":true}}`,
		`{"items":[{"jobKey":"2251799813711969","state":"FAILED","retries":2}],"page":{"totalItems":3,"hasMoreTotalItems":false}}`,
	)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.9")

	output := executeRootForJobTest(t, "--config", cfgPath, "--verbose", "--auto-confirm", "get", "job", "--batch-size", "2")

	require.Len(t, bodies, 2)
	firstPage := requireJSONObject(t, bodies[0]["page"])
	require.Equal(t, float64(2), firstPage["limit"])
	require.Equal(t, float64(0), firstPage["from"])
	secondPage := requireJSONObject(t, bodies[1]["page"])
	require.Equal(t, float64(2), secondPage["limit"])
	require.Equal(t, float64(2), secondPage["from"])
	require.Contains(t, output, "job search scope: matched at least 3 jobs; page size: 2; discovery pages: at least 2")
	require.Contains(t, output, "discovering jobs, page 1/~2, 2 seen")
	require.Contains(t, output, "discovering jobs, page 2/2, 3 seen")
	require.Contains(t, output, "found: 3")
}

// TestGetJobCommand_ScopedVerboseProgress keeps raw backend totals out of scoped match counts.
func TestGetJobCommand_ScopedVerboseProgress(t *testing.T) {
	unrelated := strings.Replace(scopedJobRow, `"order"`, `"unrelated"`, 1)
	cfg := newScopeReadFixture(t, "8.9", scopeReadExchange{
		path: "/v2/jobs/search", filter: map[string]any{"processDefinitionId": "order"},
		response: `{"items":[` + unrelated + `,` + scopedJobRow + `],"page":{"totalItems":2}}`,
	})
	stdout, stderr := executeRootForJobTestWithSeparateOutputs(t, "--config", cfg, "--verbose", "--auto-confirm",
		"--tenant", "tenant-a", "get", "job", "-b", "order")
	require.Equal(t, "2251799813711967 tenant-a CREATED pi:2251799813711000 r:0\nfound: 1\n", stdout)
	require.Contains(t, bulkCompletionDiagnosticRecords(t, stderr, "plain-time"),
		[2]string{"INFO", "job search scope: matched an unknown number of jobs; page size: 1000"})
	require.NotContains(t, stderr, "matched 2 jobs")
}

// TestGetJobCommand_SearchModeTotalUsesReportedCount preserves the existing command contract with advisory-aware fixtures.
func TestGetJobCommand_SearchModeTotalUsesReportedCount(t *testing.T) {
	var bodies []map[string]any
	srv := newJobSearchServer(t, "8.8", &bodies, `{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":0},{"jobKey":"2251799813711968","state":"FAILED","retries":1}],"page":{"totalItems":10,"hasMoreTotalItems":false}}`)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.8")

	output := executeRootForJobTest(t, "--config", cfgPath, "get", "job", "--batch-size", "2", "--total")

	require.Equal(t, "10\n", output)
	require.Len(t, bodies, 1)
	page := requireJSONObject(t, bodies[0]["page"])
	require.Equal(t, float64(2), page["limit"])
	require.Equal(t, float64(0), page["from"])
}

func TestGetJobCommand_SearchModeNormalizesEnumFilters(t *testing.T) {
	req := jobSearchRequestForTest(t, " failed ", " bpmn_element ", " completing ")

	require.Equal(t, "FAILED", req.State)
	require.Equal(t, "BPMN_ELEMENT", req.Kind)
	require.Equal(t, "COMPLETING", req.ListenerEventType)
	require.Equal(t, int32(1000), req.BatchSize)
	require.Zero(t, req.Limit)
}

// TestGetJobCommand_SearchModeJSONOutput keeps searched job output as one
// stable result envelope for machine consumers.
func TestGetJobCommand_SearchModeJSONOutput(t *testing.T) {
	var bodies []map[string]any
	srv := newJobSearchServer(t, "8.8", &bodies, `{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":0,"tenantId":"tenant-a"}],"page":{"totalItems":1,"hasMoreTotalItems":false}}`)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.8")

	output := executeRootForJobTest(t, "--config", cfgPath, "--json", "get", "job", "--state", "FAILED", "--limit", "1")

	require.Len(t, bodies, 1)
	var envelope map[string]any
	require.NoError(t, json.Unmarshal([]byte(output), &envelope))
	require.Equal(t, string(OutcomeSucceeded), envelope["outcome"])
	payload := requireJSONObject(t, envelope["payload"])
	items := payload["items"].([]any)
	require.Len(t, items, 1)
	first := requireJSONObject(t, items[0])
	require.Equal(t, "2251799813711967", first["key"])
	require.Equal(t, "FAILED", first["state"])
	require.Equal(t, float64(0), first["retries"])
	require.Equal(t, float64(1), payload["limit"])
}

func jobSearchRequestForTest(t *testing.T, state string, kind string, listenerEventType string) job.SearchRequest {
	t.Helper()
	root := Root()
	resetCommandTreeFlags(root)
	resetGetJobFlagState()
	t.Cleanup(func() {
		resetCommandTreeFlags(root)
		resetGetJobFlagState()
	})

	flagGetJobState = state
	flagGetJobKind = kind
	flagGetJobListenerEvent = listenerEventType
	require.NoError(t, getJobCmd.Flags().Set("state", state))
	require.NoError(t, getJobCmd.Flags().Set("kind", kind))
	require.NoError(t, getJobCmd.Flags().Set("listener-event-type", listenerEventType))
	require.NoError(t, validateGetJobFlags(getJobCmd))
	return newGetJobSearchRequest(getJobCmd)
}

// TestGetJobCommand_SearchModeJSONOutputIncludesEmptyItems keeps empty search
// results explicit for machine consumers.
func TestGetJobCommand_SearchModeJSONOutputIncludesEmptyItems(t *testing.T) {
	var bodies []map[string]any
	srv := newJobSearchServer(t, "8.8", &bodies, `{"items":[],"page":{"totalItems":0,"hasMoreTotalItems":false}}`)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.8")

	output := executeRootForJobTest(t, "--config", cfgPath, "--json", "get", "job", "--state", "FAILED", "--limit", "1")

	require.Len(t, bodies, 1)
	var envelope map[string]any
	require.NoError(t, json.Unmarshal([]byte(output), &envelope))
	payload := requireJSONObject(t, envelope["payload"])
	items, ok := payload["items"].([]any)
	require.True(t, ok, "items should be present as an empty array")
	require.Empty(t, items)
	require.Equal(t, float64(1), payload["limit"])
}

// TestGetJobCommand_SearchModeKeysOnlyOutput emits only job keys so discovery
// can feed later pipeline commands without row text.
func TestGetJobCommand_SearchModeKeysOnlyOutput(t *testing.T) {
	var bodies []map[string]any
	srv := newJobSearchServer(t, "8.9", &bodies, `{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":0},{"jobKey":"2251799813711968","state":"FAILED","retries":1}],"page":{"totalItems":2,"hasMoreTotalItems":false}}`)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.9")

	output := executeRootForJobTest(t, "--config", cfgPath, "--keys-only", "get", "job", "--state", "FAILED", "--limit", "2")

	require.Equal(t, "2251799813711967\n2251799813711968\n", output)
	require.Len(t, bodies, 1)
}

// TestGetJobCommand_SearchMachineOutputStaysProgressFree verifies job progress can be routed later without corrupting JSON or key streams.
func TestGetJobCommand_SearchMachineOutputStaysProgressFree(t *testing.T) {
	t.Run("json", func(t *testing.T) {
		var bodies []map[string]any
		srv := newJobSearchServerResponses(t, "8.9", &bodies,
			`{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":0,"tenantId":"tenant-a"}],"page":{"totalItems":2,"hasMoreTotalItems":true}}`,
			`{"items":[{"jobKey":"2251799813711968","state":"FAILED","retries":1,"tenantId":"tenant-a"}],"page":{"totalItems":2,"hasMoreTotalItems":false}}`,
		)
		t.Cleanup(srv.Close)
		cfgPath := writeTestConfigForVersion(t, srv.URL, "8.9")

		stdout, stderr := executeRootForJobTestWithSeparateOutputs(t,
			"--config", cfgPath,
			"--json",
			"get", "job",
			"--batch-size", "1",
		)

		require.Len(t, bodies, 2)
		require.Empty(t, stderr)
		require.NotContains(t, stdout, "scope:")
		require.NotContains(t, stdout, "page size:")
		require.NotContains(t, stdout, "discovering jobs")
		var envelope map[string]any
		require.NoError(t, json.Unmarshal([]byte(stdout), &envelope))
		payload := requireJSONObject(t, envelope["payload"])
		items := payload["items"].([]any)
		require.Len(t, items, 2)
	})

	t.Run("keys only", func(t *testing.T) {
		var bodies []map[string]any
		srv := newJobSearchServer(t, "8.9", &bodies, `{"items":[{"jobKey":"2251799813711967","state":"FAILED","retries":0},{"jobKey":"2251799813711968","state":"FAILED","retries":1}],"page":{"totalItems":2,"hasMoreTotalItems":false}}`)
		t.Cleanup(srv.Close)
		cfgPath := writeTestConfigForVersion(t, srv.URL, "8.9")

		stdout, stderr := executeRootForJobTestWithSeparateOutputs(t,
			"--config", cfgPath,
			"--keys-only",
			"get", "job",
			"--state", "FAILED",
			"--limit", "2",
		)

		require.Len(t, bodies, 1)
		require.Empty(t, stderr)
		require.Equal(t, "2251799813711967\n2251799813711968\n", stdout)
		require.NotContains(t, stdout, "scope:")
		require.NotContains(t, stdout, "page size:")
	})
}

// TestGetJobCommand_SearchValidationRejectsInvalidValues proves search filters
// fail locally for enum, key, count, and limit violations.
func TestGetJobCommand_SearchValidationRejectsInvalidValues(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func()
		want  string
	}{
		{name: "state", setup: func() { flagGetJobState = "OPEN" }, want: `invalid value for --state: "OPEN"`},
		{name: "kind", setup: func() { flagGetJobKind = "SERVICE_TASK" }, want: `invalid value for --kind: "SERVICE_TASK"`},
		{name: "listener event", setup: func() { flagGetJobListenerEvent = "DONE" }, want: `invalid value for --listener-event-type: "DONE"`},
		{name: "element key", setup: func() { flagGetJobElementKey = "not-a-key" }, want: `--element-instance-key value "not-a-key" is not a valid key`},
		{name: "retries", setup: func() {
			flagGetJobRetries = -1
			require.NoError(t, getJobCmd.Flags().Set("retries", "-1"))
		}, want: "--retries must be non-negative"},
		{name: "limit", setup: func() {
			flagGetJobLimit = 0
			require.NoError(t, getJobCmd.Flags().Set("limit", "0"))
		}, want: "--limit must be positive integer"},
		{name: "total json", setup: func() {
			flagGetJobTotal = true
			flagViewAsJson = true
		}, want: "--total cannot be combined with --json"},
		{name: "total keys only", setup: func() {
			flagGetJobTotal = true
			flagViewKeysOnly = true
		}, want: "--total cannot be combined with --keys-only"},
		{name: "total limit", setup: func() {
			flagGetJobTotal = true
			flagGetJobLimit = 10
			require.NoError(t, getJobCmd.Flags().Set("limit", "10"))
		}, want: "--total cannot be combined with --limit"},
		{name: "batch size", setup: func() {
			flagGetJobBatchSize = 0
			require.NoError(t, getJobCmd.Flags().Set("batch-size", "0"))
		}, want: "invalid value for --batch-size"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := Root()
			resetCommandTreeFlags(root)
			resetGetJobFlagState()
			t.Cleanup(func() {
				resetCommandTreeFlags(root)
				resetGetJobFlagState()
				flagViewAsJson = false
				flagViewKeysOnly = false
			})
			tc.setup()

			err := validateGetJobFlags(getJobCmd)

			require.Error(t, err)
			require.Contains(t, err.Error(), tc.want)
		})
	}
}

// TestGetJobCommand_DoesNotRegisterFlowNodeAliases protects the job-specific
// element terminology required by the CLI contract.
func TestGetJobCommand_DoesNotRegisterFlowNodeAliases(t *testing.T) {
	for _, name := range []string{"flow-node", "flow-node-id", "fni", "fni-key"} {
		require.Nil(t, getJobCmd.Flags().Lookup(name), "job command must not expose --%s", name)
	}
}

// TestGetJobCommand_NotFoundExitsWithNotFound preserves the existing command contract with advisory-aware fixtures.
func TestGetJobCommand_NotFoundExitsWithNotFound(t *testing.T) {
	for _, tc := range []struct {
		name string
		json bool
	}{
		{name: "human"},
		{name: "json", json: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests []string
			srv := newJobLookupServer(t, "8.8", &requests, `{"items":[],"page":{"totalItems":0,"hasMoreTotalItems":false}}`)
			t.Cleanup(srv.Close)
			cfgPath := writeTestConfigForVersion(t, srv.URL, "8.8")

			env := map[string]string{"C8VOLT_TEST_CONFIG": cfgPath}
			if tc.json {
				env["C8VOLT_TEST_JSON"] = "1"
			}
			output, err := testx.RunCmdSubprocess(t, "TestGetJobCommand_NotFoundExitsWithNotFoundHelper", env)
			require.Error(t, err)

			exitErr, ok := err.(*exec.ExitError)
			require.True(t, ok)
			require.Equal(t, exitcode.NotFound, exitErr.ExitCode())
			require.Equal(t, []string{"POST /v2/jobs/search"}, requests)
			require.Contains(t, string(output), "resource not found")
			require.Contains(t, string(output), "job missing-job was not found or is not visible to the configured tenant")
			if tc.json {
				var envelope map[string]any
				require.NoError(t, json.Unmarshal(output, &envelope))
				require.Equal(t, "not_found", envelope["class"])
			}
		})
	}
}

func TestGetJobCommand_NotFoundExitsWithNotFoundHelper(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}

	prevArgs := os.Args
	t.Cleanup(func() { os.Args = prevArgs })
	os.Args = []string{"c8volt", "--config", os.Getenv("C8VOLT_TEST_CONFIG"), "get", "job", "--key", "missing-job"}
	if os.Getenv("C8VOLT_TEST_JSON") == "1" {
		os.Args = []string{"c8volt", "--config", os.Getenv("C8VOLT_TEST_CONFIG"), "--json", "get", "job", "--key", "missing-job"}
	}

	Execute()
}

// newJobLookupServer keeps fixture setup aligned with the invocation's advisory version check.
func newJobLookupServer(t *testing.T, version string, requests *[]string, response string) *httptest.Server {
	t.Helper()
	return newIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveVersionCheckTopology(w, r, version) {
			return
		}

		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/v2/jobs/search", r.URL.Path)
		*requests = append(*requests, r.Method+" "+r.URL.Path)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		filter := requireJSONObject(t, body["filter"])
		require.NotEmpty(t, filter["jobKey"])
		for name, value := range filter {
			if name == "jobKey" {
				continue
			}
			require.Nil(t, value, "keyed lookup should not send %s filter", name)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
}

// newJobSearchServer captures raw search request JSON for command-level search
// assertions while returning a generated-client compatible response.
func newJobSearchServer(t *testing.T, version string, bodies *[]map[string]any, response string) *httptest.Server {
	t.Helper()
	return newJobSearchServerResponses(t, version, bodies, response)
}

// newJobSearchServerResponses returns one response per request and keeps the
// final response sticky when a test issues more calls than expected.
func newJobSearchServerResponses(t *testing.T, version string, bodies *[]map[string]any, responses ...string) *httptest.Server {
	t.Helper()
	return newIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveVersionCheckTopology(w, r, version) {
			return
		}

		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/v2/jobs/search", r.URL.Path)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		*bodies = append(*bodies, body)
		responseIndex := len(*bodies) - 1
		if responseIndex >= len(responses) {
			responseIndex = len(responses) - 1
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(responses[responseIndex]))
	}))
}

// jobActivityAPI records the fallback activity that the HTTP-backed job facade would emit.
type jobActivityAPI struct {
	job.API
}

// SearchJobsPages records job-search fallback activity before returning one completed page.
func (jobActivityAPI) SearchJobsPages(ctx context.Context, request job.SearchRequest, visitor job.SearchPageVisitor, opts ...foptions.FacadeOption) (job.SearchPagesResult, error) {
	recordHTTPFallbackActivity(ctx, "searching jobs")
	page := job.Page{
		Items:         []job.Job{{Key: "2251799813711967", State: "FAILED"}},
		Request:       job.PageRequest{Size: request.BatchSize},
		OverflowState: job.OverflowStateNoMore,
	}
	if _, err := visitor(job.SearchPageStep{Page: page, CumulativeCount: 1, LimitReached: true}); err != nil {
		return job.SearchPagesResult{}, err
	}
	return job.SearchPagesResult{Items: page.Items, Limit: request.Limit, Pages: 1}, nil
}

func executeRootForJobTest(t *testing.T, args ...string) string {
	t.Helper()

	resetGetJobFlagState()
	resetUpdateJobFlagState()
	t.Cleanup(func() {
		resetGetJobFlagState()
		resetUpdateJobFlagState()
	})

	root := Root()
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetErr(buf)
	root.SetArgs(args)
	resetCommandTreeFlags(root)
	resetDeployCommandContextForTest(root)
	resetGetJobFlagState()
	resetUpdateJobFlagState()

	_, err := root.ExecuteC()
	require.NoError(t, err)
	return buf.String()
}

// executeRootForJobTestWithSeparateOutputs lets progress-contract tests inspect stdout independently from stderr.
func executeRootForJobTestWithSeparateOutputs(t *testing.T, args ...string) (string, string) {
	t.Helper()

	resetGetJobFlagState()
	resetUpdateJobFlagState()
	t.Cleanup(func() {
		resetGetJobFlagState()
		resetUpdateJobFlagState()
	})

	root := Root()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs(args)
	resetCommandTreeFlags(root)
	resetDeployCommandContextForTest(root)
	resetGetJobFlagState()
	resetUpdateJobFlagState()

	_, err := root.ExecuteC()
	require.NoError(t, err)
	return stdout.String(), stderr.String()
}

func resetGetJobFlagState() {
	flagGetJobKey = ""
	flagGetJobState = ""
	flagGetJobType = ""
	flagGetJobElementKey = ""
	flagGetJobElementID = ""
	flagGetJobWorker = ""
	flagGetJobRetries = 0
	flagGetJobKind = ""
	flagGetJobListenerEvent = ""
	flagGetJobBatchSize = consts.MaxPISearchSize
	flagGetJobLimit = 0
	flagGetJobTotal = false
	flagGetErrorMessageLimit = 0
}

// TestGetJobCommand_SearchTenantScope verifies root tenant resolution reaches all supported search adapters.
func TestGetJobCommand_SearchTenantScope(t *testing.T) {
	for _, version := range []string{"8.8", "8.9", "8.10"} {
		for _, tc := range []struct {
			name       string
			flags      []string
			wantTenant string
		}{
			{name: "configured", wantTenant: "tenant-a"},
			{name: "override", flags: []string{"--tenant", "tenant-b"}, wantTenant: "tenant-b"},
			{name: "empty", flags: []string{"--tenant", ""}},
			{name: "all", flags: []string{"--all-tenants"}},
		} {
			t.Run(version+"/"+tc.name, func(t *testing.T) {
				var bodies []map[string]any
				tenant := tc.wantTenant
				if tenant == "" {
					tenant = "tenant-c"
				}
				srv := newJobSearchServer(t, version, &bodies, `{"items":[{"jobKey":"1","tenantId":"`+tenant+`"}],"page":{"totalItems":1}}`)
				t.Cleanup(srv.Close)
				cfgPath := writeTestConfigForVersion(t, srv.URL, version)
				cfg, err := os.ReadFile(cfgPath)
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(cfgPath, []byte(strings.Replace(string(cfg), "app:\n", "app:\n  tenant: tenant-a\n", 1)), 0o600))
				args := append([]string{"--config", cfgPath}, tc.flags...)
				args = append(args, "get", "job", "--total")
				stdout, stderr := executeRootForJobTestWithSeparateOutputs(t, args...)
				require.Equal(t, "1\n", stdout)
				require.Empty(t, stderr)
				require.Len(t, bodies, 1)
				filter := requireJSONObject(t, bodies[0]["filter"])
				if tc.wantTenant == "" {
					require.NotContains(t, filter, "tenantId")
				} else {
					require.Equal(t, tc.wantTenant, filter["tenantId"])
				}
			})
		}
	}
}

// TestGetJobCommand_SearchSparseCursor keeps machine results intact while traversing an empty backend page.
func TestGetJobCommand_SearchSparseCursor(t *testing.T) {
	for _, version := range []string{"8.8", "8.9", "8.10"} {
		for _, mode := range []string{"--keys-only", "--json"} {
			t.Run(version+"/"+mode, func(t *testing.T) {
				var bodies []map[string]any
				srv := newJobSearchServerResponses(t, version, &bodies,
					`{"items":[],"page":{"totalItems":1,"endCursor":"next"}}`,
					`{"items":[{"jobKey":"1","tenantId":"tenant-a"}],"page":{"totalItems":1}}`,
				)
				t.Cleanup(srv.Close)
				cfgPath := writeTestConfigForVersion(t, srv.URL, version)
				stdout, stderr := executeRootForJobTestWithSeparateOutputs(t, "--config", cfgPath, mode, "get", "job", "--batch-size", "2")
				require.Empty(t, stderr)
				require.Len(t, bodies, 2)
				require.Equal(t, map[string]any{"after": "next", "limit": float64(2)}, requireJSONObject(t, bodies[1]["page"]))
				if mode == "--keys-only" {
					require.Equal(t, "1\n", stdout)
				} else {
					decoder := json.NewDecoder(strings.NewReader(stdout))
					var envelope ResultEnvelope[job.SearchResult]
					require.NoError(t, decoder.Decode(&envelope))
					require.Equal(t, OutcomeSucceeded, envelope.Outcome)
					require.Len(t, envelope.Payload.Items, 1)
					require.ErrorIs(t, decoder.Decode(new(any)), io.EOF)
				}
			})
		}
	}
}

// TestGetJobCommand_IncompleteSearch rejects contradictory empty discovery instead of printing success.
func TestGetJobCommand_IncompleteSearch(t *testing.T) {
	var bodies []map[string]any
	srv := newJobSearchServer(t, "8.9", &bodies, `{"items":[],"page":{"totalItems":100,"hasMoreTotalItems":true}}`)
	t.Cleanup(srv.Close)
	cfgPath := writeTestConfigForVersion(t, srv.URL, "8.9")
	output, err := testx.RunCmdSubprocess(t, "TestGetJobCommand_IncompleteSearchHelper", map[string]string{"C8VOLT_TEST_CONFIG": cfgPath})
	require.Error(t, err)
	require.Len(t, bodies, 1)
	decoder := json.NewDecoder(bytes.NewReader(output))
	var envelope map[string]any
	require.NoError(t, decoder.Decode(&envelope))
	require.Equal(t, string(OutcomeFailed), envelope["outcome"])
	require.Contains(t, string(output), "incomplete job search")
	require.ErrorIs(t, decoder.Decode(new(any)), io.EOF)
}

// TestGetJobCommand_IncompleteSearchHelper runs the real command exit path in a subprocess.
func TestGetJobCommand_IncompleteSearchHelper(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	previous := os.Args
	t.Cleanup(func() { os.Args = previous })
	os.Args = []string{"c8volt", "--config", os.Getenv("C8VOLT_TEST_CONFIG"), "--json", "get", "job"}
	Execute()
}
