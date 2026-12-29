// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"encoding/json"
	"testing"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/stretchr/testify/require"
)

// TestConvertProcessDefinitionSuspendedStatistics keeps the duplicated ops
// projection consistent with process statistics, including availability and omission.
func TestConvertProcessDefinitionSuspendedStatistics(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		suspended int64
		supported bool
		want      string
	}{
		{"supported", 3, true, `{"canceled":0,"completed":0,"incidents":0,"active":2,"suspended":3,"suspendedCountSupported":true}`},
		{"supported zero", 0, true, `{"canceled":0,"completed":0,"incidents":0,"active":2,"suspendedCountSupported":true}`},
		{"unavailable", 0, false, `{"canceled":0,"completed":0,"incidents":0,"active":2}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unfinished := int64(5)
			source := d.ProcessDefinition{Key: "123", Statistics: &d.ProcessDefinitionStatistics{
				Active: 2, Suspended: tc.suspended, SuspendedCountSupported: tc.supported, Unfinished: &unfinished,
			}}
			converted := fromDomainProcessDefinition(source)
			require.NotNil(t, converted.Statistics)
			require.Equal(t, int64(2), converted.Statistics.Active)
			require.Equal(t, tc.suspended, converted.Statistics.Suspended)
			require.Equal(t, tc.supported, converted.Statistics.SuspendedCountSupported)
			raw, err := json.Marshal(converted.Statistics)
			require.NoError(t, err)
			require.JSONEq(t, tc.want, string(raw))
		})
	}
	require.Nil(t, fromDomainProcessDefinition(d.ProcessDefinition{Key: "123"}).Statistics)
}

// TestConvertDeleteProcessDefinitionUnfinished retains cleanup evidence in the
// duplicated ops item projection without introducing purge aggregation behavior.
func TestConvertDeleteProcessDefinitionUnfinished(t *testing.T) {
	source := d.DeleteProcessDefinitionPlanItem{Key: "pd", ActiveProcessInstanceCount: 2, ActiveProcessInstanceKeys: []string{"a"}, SuspendedProcessInstanceCount: 3, SuspendedCountSupported: true, UnfinishedProcessInstanceCount: 5, UnfinishedProcessInstanceKeys: []string{"a", "s"}}
	item := fromDomainDeleteProcessDefinitionPlanItem(source)
	require.Equal(t, int64(2), item.ActiveProcessInstances())
	require.Equal(t, int64(5), item.UnfinishedProcessInstances())
	require.Equal(t, int64(3), item.SuspendedProcessInstanceCount)
	require.True(t, item.SuspendedCountSupported)
	require.Equal(t, source.UnfinishedProcessInstanceKeys, item.UnfinishedProcessInstanceKeys)
	item.UnfinishedProcessInstanceKeys[0] = "changed"
	require.Equal(t, "a", source.UnfinishedProcessInstanceKeys[0])
}

// TestProcessInstanceBusinessIDConversion preserves observed absence/empty values and owns copied pointers.
func TestProcessInstanceBusinessIDConversion(t *testing.T) {
	t.Parallel()
	for _, value := range []*string{nil, new(string), func() *string { s := " new,\"ID\"\n "; return &s }()} {
		source := d.ProcessInstance{Key: "101", BusinessId: value}
		got := fromDomainProcessInstance(source)
		require.Equal(t, value, got.BusinessId)
		if value != nil {
			require.NotSame(t, value, got.BusinessId)
		}
		plan := fromDomainDryRunPIKeyExpansion(d.DryRunPIKeyExpansion{SelectedFinalState: []d.ProcessInstance{source}, RequiresCancelBeforeDelete: []d.ProcessInstance{source}})
		require.Equal(t, value, plan.SelectedFinalState[0].BusinessId)
		require.Equal(t, value, plan.RequiresCancelBeforeDelete[0].BusinessId)
	}
}

// TestPurgeSkipListenersConversion detaches nested display and approval data and keeps approval off the wire.
// TestPurgeSkipListenersConversion checks that editing either view cannot change the audit or approval.
func TestPurgeSkipListenersConversion(t *testing.T) {
	t.Parallel()
	count := int64(3)
	item := d.DeleteProcessDefinitionPlanItem{Key: "10", UnfinishedProcessInstanceKeys: []string{"101"}, CancellationPlan: d.DryRunPIKeyExpansion{
		Collected: []string{"101", "102"}, TenantEvidence: d.TenantEvidence{ResolvedTenantIDs: []string{"test"}},
	}}
	definition := d.ProcessDefinition{Key: "10", Statistics: &d.ProcessDefinitionStatistics{Unfinished: &count}}
	scope := d.AllProcessDefinitionsPurgeScope{
		Discovery:  d.ProcessDefinitionDiscoveryResult{CandidateProcessDefinitions: []d.ProcessDefinition{definition}},
		DeletePlan: d.AllProcessDefinitionsPurgeDeletePlan{Items: []d.DeleteProcessDefinitionPlanItem{item}},
		Families:   []d.ProcessInstanceMutationFamily{{RootKey: "101", Keys: []string{"101", "102"}, Items: []d.ProcessInstance{{Key: "101"}, {Key: "102", ParentKey: "101"}}}},
	}
	approval := d.NewAllProcessDefinitionsPurgeApproval(scope)
	report := &d.PurgeListenerReport{Status: d.OpsWorkflowStepStatusBlocked, Items: []d.PurgeListenerOutcome{
		{JobKey: "701", ProcessInstanceKey: "101", Submission: d.CompletionSubmissionAccepted, Observation: d.CompletionObservationCompleted},
	}, RootOutcomes: []d.PurgeRootOutcome{{RootKey: "101", Request: "failed", StatusCode: 409, ObservedState: d.StateCanceled, Resolution: "already_stopped"}}}
	clone := report.Clone()
	domainResult := d.AllProcessDefinitionsPurgeResult{
		Request:      d.AllProcessDefinitionsPurgeRequest{SkipListeners: true, ApprovedPlan: approval},
		ApprovedPlan: approval, Discovery: scope.Discovery, DeletePlan: scope.DeletePlan, Listeners: report,
		Report:   d.AllProcessDefinitionsPurgeReport{SkipListeners: true, Listeners: report, DeletePlan: scope.DeletePlan},
		Deletion: d.AllProcessDefinitionsPurgeDeletionResult{HistoryStarted: true, HistoryStatus: d.OpsWorkflowStepStatusFailed},
	}
	public := fromDomainAllProcessDefinitionsPurgeResult(domainResult)
	report.Items[0].JobKey = "999"
	report.RootOutcomes[0].RootKey = "999"
	scope.DeletePlan.Items[0].UnfinishedProcessInstanceKeys[0] = "999"
	scope.Families[0].Keys[0] = "999"
	count = 9
	require.Equal(t, "701", public.Listeners.Items[0].JobKey)
	require.Equal(t, "101", clone.RootOutcomes[0].RootKey)
	require.Equal(t, PurgeRootOutcome{RootKey: "101", Request: "failed", StatusCode: 409, ObservedState: "CANCELED", Resolution: "already_stopped"}, public.Listeners.RootOutcomes[0])
	public.Listeners.RootOutcomes[0].RootKey = "801"
	require.Equal(t, "101", public.Report.Listeners.RootOutcomes[0].RootKey)
	public.Listeners.Items[0].JobKey = "801"
	public.DeletePlan.Items[0].CancellationPlan.Collected[0] = "801"
	require.Equal(t, "701", public.Report.Listeners.Items[0].JobKey)
	require.Equal(t, "101", public.Report.DeletePlan.Items[0].CancellationPlan.Collected[0])
	require.Equal(t, "101", scope.DeletePlan.Items[0].CancellationPlan.Collected[0])
	require.NotSame(t, approval, public.ApprovedPlan.evidence)
	roundTripApproval := toDomainAllProcessDefinitionsPurgeRequest(public.Request).ApprovedPlan
	require.NotSame(t, public.Request.ApprovedPlan.evidence, roundTripApproval)
	detached, ok := roundTripApproval.Scope()
	require.True(t, ok)
	require.Equal(t, []string{"101"}, detached.DeletePlan.Items[0].UnfinishedProcessInstanceKeys)
	require.Equal(t, []string{"101", "102"}, []string(detached.Families[0].Keys))
	require.EqualValues(t, 3, *detached.Discovery.CandidateProcessDefinitions[0].Statistics.Unfinished)
	raw, err := json.Marshal(public)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"skipListeners":true`)
	require.Contains(t, string(raw), `"historyStarted":true`)
	require.Contains(t, string(raw), `"historyStatus":"failed"`)
	require.Contains(t, string(raw), `"submission":"accepted","observation":"completed"`)
	require.NotContains(t, string(raw), "ApprovedPlan")
	require.NotContains(t, string(raw), "approvedPlan")
	var decoded AllProcessDefinitionsPurgeResult
	require.NoError(t, json.Unmarshal(raw, &decoded))
	require.Nil(t, decoded.ApprovedPlan)
	require.Nil(t, decoded.Request.ApprovedPlan)
	require.Equal(t, public.Listeners, decoded.Listeners)
	old, err := json.Marshal(fromDomainAllProcessDefinitionsPurgeResult(d.AllProcessDefinitionsPurgeResult{}))
	require.NoError(t, err)
	for _, field := range []string{"skipListeners", "listeners", "rootOutcomes", "historyStarted", "historyStatus", "approvedPlan"} {
		require.NotContains(t, string(old), field)
	}
}
