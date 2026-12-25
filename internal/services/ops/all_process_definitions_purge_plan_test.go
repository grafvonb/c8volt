// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"context"
	"errors"
	"testing"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	pitraversal "github.com/grafvonb/c8volt/internal/services/processinstance/traversal"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/require"
)

// TestPurgeSkipListenersDiscovery uses isolated pages to prove raw ordering, bounded discovery and failure evidence.
func TestPurgeSkipListenersDiscovery(t *testing.T) {
	t.Parallel()
	more := d.ProcessInstanceOverflowStateHasMore
	end := d.ProcessInstanceOverflowStateNoMore
	denied := errors.New("page failed")
	for _, tc := range []struct {
		name       string
		filter     d.ProcessDefinitionFilter
		limit      int32
		pages      []d.ProcessDefinitionPage
		pageErr    error
		wantErr    error
		keys       []string
		duplicates []string
	}{
		{name: "raw order and sparse page", pages: []d.ProcessDefinitionPage{
			{Items: []d.ProcessDefinition{{Key: "30", TenantId: "tenant"}}, OverflowState: more, EndCursor: "first"},
			{OverflowState: more, EndCursor: "sparse"},
			{Items: []d.ProcessDefinition{{Key: "20", TenantId: "tenant"}, {Key: "30", TenantId: "tenant"}}, OverflowState: end},
		}, keys: []string{"30", "20"}, duplicates: []string{"30"}},
		{name: "intentional cap", limit: 1, pages: []d.ProcessDefinitionPage{
			{Items: []d.ProcessDefinition{{Key: "30", TenantId: "tenant"}, {Key: "20", TenantId: "tenant"}}, OverflowState: more, EndCursor: "first"},
		}, keys: []string{"30"}},
		{name: "latest after traversal", limit: 1, filter: d.ProcessDefinitionFilter{BpmnProcessId: "invoice", IsLatestVersion: true}, pages: []d.ProcessDefinitionPage{
			{Items: []d.ProcessDefinition{{Key: "20", TenantId: "tenant", BpmnProcessId: "invoice", ProcessVersion: 1}}, OverflowState: more, EndCursor: "first"},
			{Items: []d.ProcessDefinition{{Key: "30", TenantId: "tenant", BpmnProcessId: "invoice", ProcessVersion: 2}}, OverflowState: end},
		}, keys: []string{"30"}},
		{name: "repeated cursor", pages: []d.ProcessDefinitionPage{
			{OverflowState: more, EndCursor: "loop"}, {OverflowState: more, EndCursor: "loop"},
		}, wantErr: d.ErrMalformedResponse},
		{name: "contradictory total", pages: []d.ProcessDefinitionPage{
			{OverflowState: end, ReportedTotal: &d.ProcessDefinitionReportedTotal{Kind: d.ProcessDefinitionReportedTotalKindExact, Count: 1}},
		}, wantErr: d.ErrMalformedResponse},
		{name: "failed later page", pages: []d.ProcessDefinitionPage{
			{Items: []d.ProcessDefinition{{Key: "20", TenantId: "tenant"}}, OverflowState: more, EndCursor: "first"},
		}, pageErr: denied, wantErr: denied, keys: []string{"20"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls, stats, progress int
			definitions := map[string]d.ProcessDefinition{}
			pd := stubProcessDefinitionAPI{
				searchProcessDefinitionsPage: func(_ context.Context, filter d.ProcessDefinitionFilter, req d.ProcessDefinitionPageRequest, _ ...services.CallOption) (d.ProcessDefinitionPage, error) {
					require.Equal(t, tc.filter, filter)
					require.EqualValues(t, 3, req.Size)
					calls++
					if calls > len(tc.pages) {
						require.Error(t, tc.pageErr)
						return d.ProcessDefinitionPage{}, tc.pageErr
					}
					page := tc.pages[calls-1]
					page.Request = req
					for _, row := range page.Items {
						definitions[row.Key] = row
					}
					return page, nil
				},
				getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
					require.True(t, services.ApplyCallOptions(opts).WithStat)
					stats++
					row := definitions[key]
					row.Statistics = &d.ProcessDefinitionStatistics{}
					return row, nil
				},
			}
			api := NewWithProcessDefinitionPurge(stubProcessInstanceAPI{}, nil, pd, stubResourceAPI{})
			out, err := api.PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{
				SkipListeners: true, Selection: tc.filter, Limit: tc.limit, BatchSize: 3,
				Progress: func(e d.OpsProgressEvent) {
					if e.Page != nil {
						progress++
					}
				},
			}, services.WithDryRun(), services.WithForce(), services.WithNoWait())
			require.Equal(t, tc.keys, append([]string(nil), out.Discovery.CandidateProcessDefinitionKeys...))
			require.Equal(t, tc.duplicates, append([]string(nil), out.Discovery.DuplicateCandidateProcessDefinitionKeys...))
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, out.ApprovedPlan)
				require.Zero(t, stats)
				require.False(t, out.Discovery.Complete)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, out.ApprovedPlan)
			require.Equal(t, len(tc.pages), progress)
			require.Equal(t, len(tc.keys), stats)
			require.Equal(t, tc.limit > 0, out.Discovery.Limited)
			require.True(t, out.Request.DryRun)
			require.True(t, out.Report.DryRun)
			require.True(t, out.Report.Force)
			require.True(t, out.Report.NoWait)
			require.NotSame(t, out.Listeners, out.Report.Listeners)
		})
	}
}

// TestPurgeSkipListenersFreezesSharedFamily checks seed ownership and a single expansion for a shared root.
func TestPurgeSkipListenersFreezesSharedFamily(t *testing.T) {
	t.Parallel()
	root := d.ProcessInstance{Key: "101", ProcessDefinitionKey: "10", TenantId: "tenant", State: d.StateActive}
	child := d.ProcessInstance{Key: "102", ParentKey: "101", ProcessDefinitionKey: "20", TenantId: "tenant", State: d.StateActive}
	for _, tc := range []struct {
		name    string
		edit    func(*pitraversal.Result)
		count   int64
		wantErr error
	}{
		{name: "complete", count: 1},
		{name: "missing descendant", count: 1, edit: func(r *pitraversal.Result) { r.Keys = r.Keys[:1]; delete(r.Chain, "102") }, wantErr: d.ErrPrecondition},
		{name: "cycle", count: 1, edit: func(r *pitraversal.Result) { p := r.Chain["101"]; p.ParentKey = "102"; r.Chain["101"] = p }, wantErr: d.ErrPrecondition},
		{name: "conflicting parent", count: 1, edit: func(r *pitraversal.Result) { p := r.Chain["102"]; p.ParentKey = "103"; r.Chain["102"] = p }, wantErr: d.ErrPrecondition},
		{name: "foreign tenant", count: 1, edit: func(r *pitraversal.Result) { p := r.Chain["102"]; p.TenantId = "foreign"; r.Chain["102"] = p }, wantErr: d.ErrPrecondition},
		{name: "missing ancestor evidence", count: 1, edit: func(r *pitraversal.Result) { r.MissingAncestors = []pitraversal.MissingAncestor{{Key: "100"}} }, wantErr: d.ErrPrecondition},
		{name: "count exceeds frozen membership", count: 2, wantErr: d.ErrMalformedResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pd := stubProcessDefinitionAPI{
				searchProcessDefinitionsPage: func(_ context.Context, _ d.ProcessDefinitionFilter, req d.ProcessDefinitionPageRequest, _ ...services.CallOption) (d.ProcessDefinitionPage, error) {
					return d.ProcessDefinitionPage{Request: req, Items: []d.ProcessDefinition{{Key: "20", TenantId: "tenant"}, {Key: "10", TenantId: "tenant"}}, OverflowState: d.ProcessInstanceOverflowStateNoMore}, nil
				},
				getProcessDefinition: func(_ context.Context, key string, _ ...services.CallOption) (d.ProcessDefinition, error) {
					return d.ProcessDefinition{Key: key, TenantId: "tenant", Statistics: &d.ProcessDefinitionStatistics{Active: tc.count}}, nil
				},
			}
			var walks int
			pi := stubProcessInstanceAPI{
				searchPage: func(_ context.Context, f d.ProcessInstanceFilter, req d.ProcessInstancePageRequest, _ ...services.CallOption) (d.ProcessInstancePage, error) {
					selected := root
					if f.ProcessDefinitionKey == "20" {
						selected = child
					}
					return d.ProcessInstancePage{Request: req, Items: []d.ProcessInstance{selected}, OverflowState: d.ProcessInstanceOverflowStateNoMore}, nil
				},
				ancestryResult: func(_ context.Context, key string, _ ...services.CallOption) (pitraversal.Result, error) {
					keys := []string{"101"}
					chain := map[string]d.ProcessInstance{"101": root}
					if key == "102" {
						keys = []string{"102", "101"}
						chain["102"] = child
					}
					return pitraversal.Result{StartKey: key, RootKey: "101", Keys: keys, Chain: chain, Outcome: pitraversal.OutcomeComplete}, nil
				},
				descendantsResult: func(_ context.Context, key string, _ ...services.CallOption) (pitraversal.Result, error) {
					walks++
					r := pitraversal.Result{StartKey: key, RootKey: key, Keys: []string{"101", "102"}, Chain: map[string]d.ProcessInstance{"101": root, "102": child}, Outcome: pitraversal.OutcomeComplete}
					if tc.edit != nil {
						tc.edit(&r)
					}
					return r, nil
				},
			}
			api := NewWithProcessDefinitionPurge(pi, nil, pd, stubResourceAPI{})
			out, err := api.PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{SkipListeners: true, Force: true, DryRun: true})
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, out.ApprovedPlan)
				require.False(t, out.Deletion.Submitted)
				return
			}
			require.NoError(t, err)
			require.Equal(t, 1, walks)
			require.Equal(t, 1, out.Listeners.RootCount)
			require.Equal(t, 2, out.Listeners.InstanceCount)
			require.EqualValues(t, 2, out.DeletePlan.AffectedProcessInstanceCount)
			require.Len(t, out.Notices, 1)
			frozen, _ := out.ApprovedPlan.Scope()
			require.Len(t, frozen.Families, 1)
			require.Equal(t, child, frozen.Families[0].Items[1])
			out.DeletePlan.Items[0].UnfinishedProcessInstanceKeys[0] = "999"
			frozen.Families[0].Items[1].TenantId = "edited"
			frozen, _ = out.ApprovedPlan.Scope()
			require.Equal(t, child, frozen.Families[0].Items[1])
			require.Equal(t, []string{"102"}, frozen.DeletePlan.Items[0].UnfinishedProcessInstanceKeys)
		})
	}
}

// TestPurgeSkipListenersEmptyApproval distinguishes a reviewed no-op from missing or incompatible evidence.
func TestPurgeSkipListenersEmptyApproval(t *testing.T) {
	t.Parallel()
	var discovered int
	pd := stubProcessDefinitionAPI{
		searchProcessDefinitionsPage: func(_ context.Context, _ d.ProcessDefinitionFilter, req d.ProcessDefinitionPageRequest, _ ...services.CallOption) (d.ProcessDefinitionPage, error) {
			discovered++
			return d.ProcessDefinitionPage{Request: req, OverflowState: d.ProcessInstanceOverflowStateNoMore}, nil
		},
	}
	ctx := context.Background()
	api := NewWithWorkflowDependencies(nil, purgeApprovalTenantAPI{tenant: "first"}, nil, pd, stubResourceAPI{}, toolx.V89)
	request := d.AllProcessDefinitionsPurgeRequest{SkipListeners: true, Force: true, DryRun: true, Limit: 1, BatchSize: 7}
	preview, err := api.PurgeAllProcessDefinitions(ctx, request)
	require.NoError(t, err)
	require.True(t, preview.Discovery.Complete)
	require.Empty(t, preview.Discovery.CandidateProcessDefinitionKeys)
	require.NotNil(t, preview.ApprovedPlan)
	require.Equal(t, d.OpsWorkflowStepStatusSkipped, preview.Listeners.Status)
	request.ApprovedPlan = preview.ApprovedPlan
	request.DryRun = false
	applied, err := api.PurgeAllProcessDefinitions(ctx, request)
	require.NoError(t, err)
	require.True(t, applied.Discovery.Complete)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomePlanned, applied.Outcome)
	require.False(t, applied.Deletion.Submitted)
	require.Nil(t, applied.ApprovedPlan)

	for _, tc := range []struct {
		name    string
		tenant  string
		version toolx.CamundaVersion
		edit    func(*d.AllProcessDefinitionsPurgeRequest)
	}{
		{name: "selector", edit: func(r *d.AllProcessDefinitionsPurgeRequest) { r.Selection.BpmnProcessId = "different" }},
		{name: "limit", edit: func(r *d.AllProcessDefinitionsPurgeRequest) { r.Limit++ }},
		{name: "batch size", edit: func(r *d.AllProcessDefinitionsPurgeRequest) { r.BatchSize++ }},
		{name: "wait choice", edit: func(r *d.AllProcessDefinitionsPurgeRequest) { r.NoWait = true }},
		{name: "missing evidence", edit: func(r *d.AllProcessDefinitionsPurgeRequest) { r.ApprovedPlan = &d.AllProcessDefinitionsPurgeApproval{} }},
		{name: "edited completion", edit: func(r *d.AllProcessDefinitionsPurgeRequest) {
			scope, _ := r.ApprovedPlan.Scope()
			scope.Discovery.Complete = false
			r.ApprovedPlan = d.NewAllProcessDefinitionsPurgeApproval(scope)
		}},
		{name: "changed tenant", tenant: "second"},
		{name: "changed version", version: toolx.V810},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edited := request
			if tc.edit != nil {
				tc.edit(&edited)
			}
			tenant, version := tc.tenant, tc.version
			if tenant == "" {
				tenant = "first"
			}
			if version == "" {
				version = toolx.V89
			}
			candidate := NewWithWorkflowDependencies(nil, purgeApprovalTenantAPI{tenant: tenant}, nil, pd, stubResourceAPI{}, version)
			result, err := candidate.PurgeAllProcessDefinitions(ctx, edited)
			require.ErrorIs(t, err, d.ErrValidation)
			require.Nil(t, result.ApprovedPlan)
			require.False(t, result.Deletion.Submitted)
		})
	}
	require.Equal(t, 1, discovered)
}

type purgeApprovalTenantAPI struct {
	stubProcessInstanceAPI
	tenant string
}

// ProcessInstanceSearchTenant models changing the configured discovery tenant between calls.
func (a purgeApprovalTenantAPI) ProcessInstanceSearchTenant(opts ...services.CallOption) string {
	if services.ApplyCallOptions(opts).IgnoreTenant {
		return ""
	}
	return a.tenant
}

// TestPurgeSkipListenersExplicitDefinition keeps technical-key lookup separate from filtered discovery.
func TestPurgeSkipListenersExplicitDefinition(t *testing.T) {
	t.Parallel()
	const key = "9223372036854775807"
	var lookups, deletes int
	var unfinished int64
	pd := stubProcessDefinitionAPI{getProcessDefinition: func(_ context.Context, got string, opts ...services.CallOption) (d.ProcessDefinition, error) {
		require.Equal(t, key, got)
		lookups++
		cfg := services.ApplyCallOptions(opts)
		ret := d.ProcessDefinition{Key: key, TenantId: "explicit"}
		if cfg.WithStat {
			require.True(t, cfg.IgnoreTenant)
			ret.Statistics = &d.ProcessDefinitionStatistics{Active: unfinished}
		}
		return ret, nil
	}}
	resource := stubResourceAPI{delete: func(_ context.Context, got string, opts ...services.CallOption) (d.ResourceDeleteResponse, error) {
		require.Equal(t, key, got)
		require.True(t, services.ApplyCallOptions(opts).NoWait)
		deletes++
		return d.ResourceDeleteResponse{Ok: true}, nil
	}}
	api := NewWithProcessDefinitionPurge(purgeApprovalTenantAPI{tenant: "configured"}, nil, pd, resource)
	request := d.AllProcessDefinitionsPurgeRequest{Selection: d.ProcessDefinitionFilter{Key: key}, Force: true, DryRun: true, SkipListeners: true, NoWait: true}
	preview, err := api.PurgeAllProcessDefinitions(context.Background(), request)
	require.NoError(t, err)
	require.Equal(t, 2, lookups)
	require.True(t, preview.Discovery.Complete)
	require.Zero(t, preview.Discovery.Pages)
	require.Equal(t, []string{key}, []string(preview.Discovery.CandidateProcessDefinitionKeys))
	require.Equal(t, []string{"explicit"}, preview.DeletePlan.TenantEvidence.ResolvedTenantIDs)
	request.DryRun = false
	request.ApprovedPlan = preview.ApprovedPlan
	unfinished = 1
	partial, err := api.PurgeAllProcessDefinitions(context.Background(), request)
	require.ErrorIs(t, err, d.ErrPrecondition)
	require.Equal(t, 3, lookups)
	require.Zero(t, deletes)
	require.Equal(t, preview.DeletePlan.CandidateProcessDefinitionKeys, partial.DeletePlan.CandidateProcessDefinitionKeys)
	require.False(t, partial.Deletion.Submitted)
	require.Equal(t, "definition_drain", partial.Listeners.Blocker)

	unfinished = 0
	applied, err := api.PurgeAllProcessDefinitions(context.Background(), request)
	require.NoError(t, err)
	require.Equal(t, 4, lookups)
	require.Equal(t, 1, deletes)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeDeleted, applied.Outcome)
	require.Equal(t, d.OpsWorkflowStepStatusSkipped, applied.Listeners.Status)
	require.Equal(t, d.OpsWorkflowStepStatusSkipped, applied.Deletion.HistoryStatus)
	require.Equal(t, d.OpsWorkflowStepStatusSubmitted, applied.Deletion.Status)
}
