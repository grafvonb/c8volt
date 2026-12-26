// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/grafvonb/c8volt/c8volt/ops"
	"github.com/stretchr/testify/require"
)

// TestPurgeSkipListenersReportViews compares typed Markdown and JSON evidence
// across preview, refusal, no work and deletion outcomes.
func TestPurgeSkipListenersReportViews(t *testing.T) {
	const previewWarning = "Completing CANCELING task listeners skips their handler logic. Cancellation can create more listener jobs after this preview."
	for _, tc := range []struct {
		name        string
		listeners   *ops.PurgeListenerReport
		deletion    ops.AllProcessDefinitionsPurgeDeletionResult
		wantRows    []string
		wantWarning bool
		transport   bool
	}{
		{name: "disabled"},
		{name: "empty", listeners: &ops.PurgeListenerReport{Status: "skipped"}, deletion: ops.AllProcessDefinitionsPurgeDeletionResult{HistoryStatus: "skipped"}},
		{name: "preview", listeners: &ops.PurgeListenerReport{Status: "planned", RootCount: 1, InstanceCount: 3}, wantWarning: true},
		{name: "refusal", listeners: &ops.PurgeListenerReport{Status: "skipped", RootCount: 1, InstanceCount: 3}, deletion: ops.AllProcessDefinitionsPurgeDeletionResult{Status: "confirmation_failed", HistoryStatus: "skipped"}, wantWarning: true},
		{
			name: "worker race and confirmed deletion",
			listeners: &ops.PurgeListenerReport{
				Status: "confirmed", RootCount: 1, InstanceCount: 3, Rounds: 3,
				AttemptedCount: 1, AcceptedCount: 1, ObservedCompletedCount: 2,
				RootOutcomes: []ops.PurgeRootOutcome{{RootKey: "101", Request: "failed", StatusCode: 409, ObservedState: "TERMINATED", Resolution: "already_stopped"}},
				Items: []ops.PurgeListenerOutcome{
					{JobKey: "702", ProcessInstanceKey: "101", Submission: "not_submitted", Observation: "completed"},
					{JobKey: "701", ProcessInstanceKey: "102", Submission: "accepted", Observation: "completed"},
				},
			},
			deletion: ops.AllProcessDefinitionsPurgeDeletionResult{Status: "confirmed", Submitted: true, Confirmed: true, HistoryStarted: true, HistoryStatus: "confirmed"},
			wantRows: []string{
				"rootKey=101 request=failed statusCode=409 observedState=TERMINATED resolution=already_stopped",
				"jobKey=702 processInstanceKey=101 submission=not_submitted observation=completed",
				"jobKey=701 processInstanceKey=102 submission=accepted observation=completed",
			},
		},
		{
			name: "blocked after partial work",
			listeners: &ops.PurgeListenerReport{
				Status: "blocked", Blocker: "root_cancellation", RootCount: 1, InstanceCount: 2, Rounds: 2,
				AttemptedCount: 2, AcceptedCount: 1, ObservedCompletedCount: 1,
				RootOutcomes: []ops.PurgeRootOutcome{{RootKey: "101", Request: "failed", StatusCode: 409, ObservedState: "ACTIVE", Resolution: "unresolved", Reason: "deadline_exceeded"}},
				Items: []ops.PurgeListenerOutcome{
					{JobKey: "701", ProcessInstanceKey: "102", Submission: "accepted", Observation: "completed"},
					{JobKey: "703", ProcessInstanceKey: "102", Submission: "rejected", Observation: "not_completed", Reason: "rejected"},
				},
			},
			deletion:  ops.AllProcessDefinitionsPurgeDeletionResult{Status: "skipped", HistoryStatus: "skipped", NoWait: true},
			transport: true,
			wantRows: []string{
				"rootKey=101 request=failed statusCode=409 observedState=ACTIVE resolution=unresolved reason=deadline_exceeded",
				"jobKey=701 processInstanceKey=102 submission=accepted observation=completed",
				"jobKey=703 processInstanceKey=102 submission=rejected observation=not_completed reason=rejected",
			},
		},
		{
			name:      "submitted without waiting",
			listeners: &ops.PurgeListenerReport{Status: "confirmed", RootCount: 1, InstanceCount: 1, Rounds: 1},
			deletion:  ops.AllProcessDefinitionsPurgeDeletionResult{Status: "submitted", Submitted: true, HistoryStarted: true, HistoryStatus: "submitted", NoWait: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := ops.AllProcessDefinitionsPurgeReport{
				SchemaVersion: "ops.all-process-definitions.v1", SkipListeners: tc.listeners != nil,
				NoWait: tc.deletion.NoWait, Listeners: tc.listeners, Deletion: tc.deletion,
			}
			if tc.wantWarning {
				report.Notices = []ops.AllProcessDefinitionsPurgeNotice{{Code: "cancellation_listener_bypass", Severity: "warning", Message: previewWarning}}
			}
			if tc.transport {
				report.Errors = []string{purgeListenerBackendDetail}
			}
			markdown, err := renderOpsPurgeAllProcessDefinitionsMarkdownReport(report, nil)
			require.NoError(t, err)
			raw, err := renderOpsPurgeAllProcessDefinitionsJSONReport(report)
			require.NoError(t, err)
			var data ops.AllProcessDefinitionsPurgeReport
			require.NoError(t, json.Unmarshal(raw, &data))
			require.Equal(t, report, data)
			md := string(markdown)
			require.Contains(t, md, "- Schema Version: ops.all-process-definitions.v1\n")
			if tc.transport {
				require.Contains(t, md, "- Run Errors: see the cancellation listener blocker above; use --debug for transport diagnostics\n")
				require.NotContains(t, md, purgeListenerBackendDetail)
				require.Equal(t, []string{purgeListenerBackendDetail}, data.Errors)
			}
			if tc.listeners == nil {
				for _, field := range []string{"skipListeners", "listeners", "historyStarted", "historyStatus"} {
					require.NotContains(t, string(raw), `"`+field+`"`)
				}
				require.NotContains(t, md, "## Cancellation Listeners")
				require.NotContains(t, md, "Skip Listeners")
				require.NotContains(t, md, "History Status")
				return
			}
			require.Contains(t, md, "- Skip Listeners: true\n")
			section := strings.Index(md, "## Cancellation Listeners\n")
			deletion := strings.Index(md, "## Deletion\n")
			require.GreaterOrEqual(t, section, 0)
			require.Greater(t, deletion, section)
			listeners := md[section:deletion]
			require.Contains(t, listeners, "- Status: "+string(tc.listeners.Status)+"\n")
			for label, count := range map[string]int{
				"Roots": tc.listeners.RootCount, "Affected Process Instances": tc.listeners.InstanceCount,
				"Completed Search Rounds": tc.listeners.Rounds, "Attempted": tc.listeners.AttemptedCount,
				"Accepted": tc.listeners.AcceptedCount, "Observed Completed": tc.listeners.ObservedCompletedCount,
			} {
				require.Contains(t, listeners, fmt.Sprintf("- %s: %d\n", label, count))
			}
			require.Equal(t, tc.wantWarning, strings.Contains(md, previewWarning))
			if len(tc.listeners.RootOutcomes) == 0 {
				require.NotContains(t, listeners, "Root Outcomes")
				require.NotContains(t, string(raw), `"rootOutcomes"`)
			}
			order := 0
			for _, row := range tc.wantRows {
				index := strings.Index(listeners, row)
				require.Greater(t, index, order)
				order = index
			}
			if tc.listeners.Blocker != "" {
				require.Contains(t, listeners, "- Blocker: "+tc.listeners.Blocker+"\n")
			}
			if tc.deletion.HistoryStatus != "" {
				require.Contains(t, md[deletion:], "- History Status: "+string(tc.deletion.HistoryStatus)+"\n")
			}
			if tc.deletion.NoWait {
				require.Contains(t, md[deletion:], "- No Wait: true\n")
			}
		})
	}
}
