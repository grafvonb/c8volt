// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package job

import (
	"context"
	"testing"

	"github.com/grafvonb/c8volt/consts"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/incident"
	"github.com/grafvonb/c8volt/internal/services/processinstance"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestJobProcessScopeNativeClassification verifies normalized scope provenance and the native routes.
func TestJobProcessScopeNativeClassification(t *testing.T) {
	keys := []string{" 9007199254740993 ", "9007199254740993", "9007199254740992"}
	compiled, err := compileJobProcessScope(d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{Keys: keys}}, "tenant", toolx.V88)
	require.NoError(t, err)
	require.Equal(t, d.JobScopeNative, compiled.Strategy)
	require.Equal(t, []string{"9007199254740992", "9007199254740993"}, compiled.InstanceKeys)
	require.Equal(t, compiled.InstanceKeys, compiled.Request.Keys)
	require.Equal(t, "tenant", compiled.DiscoveryTenant)
	require.Nil(t, compiled.DefinitionKeys)
	require.Nil(t, compiled.DefinitionEvidence)
	require.Nil(t, compiled.InstanceEvidence)
	keys[0] = "9007199254740994"
	compiled.Request.Keys[0] = keys[0]
	require.Equal(t, "9007199254740992", compiled.InstanceKeys[0])

	for _, tt := range []struct {
		filter d.ProcessInstanceFilter
		id     string
		key    string
	}{
		{filter: d.ProcessInstanceFilter{BpmnProcessId: "order", State: "all"}, id: "order"},
		{filter: d.ProcessInstanceFilter{ProcessDefinitionKey: "9007199254740993"}, key: "9007199254740993"},
	} {
		compiled, err := compileJobProcessScope(d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{
			Search: &d.ProcessScopeSearch{Filter: tt.filter},
		}}, "", toolx.V89)
		require.NoError(t, err)
		require.Equal(t, d.JobScopeNative, compiled.Strategy)
		require.Equal(t, tt.id, compiled.DefinitionID)
		require.Equal(t, tt.key, compiled.DefinitionKey)
		require.Nil(t, compiled.InstanceKeys)
		require.Empty(t, compiled.Request.Search.Filter.State)
	}
}

// TestJobProcessScopeResidualClassification makes each non-native predicate select its required resolution route.
func TestJobProcessScopeResidualClassification(t *testing.T) {
	for name, filter := range map[string]d.ProcessInstanceFilter{
		"state": {State: "active"}, "business ID": {BusinessId: toolx.Ptr("literal")},
		"start after": {StartDateAfter: "2026-01-02T00:00:00Z"}, "start before": {StartDateBefore: "2026-01-02T00:00:00Z"},
		"end after": {EndDateAfter: "2026-01-02T00:00:00Z"}, "end before": {EndDateBefore: "2026-01-02T00:00:00Z"},
		"parent": {ParentKey: "9007199254740993"}, "has parent": {HasParent: toolx.Ptr(false)},
		"has incident": {HasIncident: toolx.Ptr(false)},
		"variables": {VariableFilters: d.ProcessInstanceVariableFilterSet{Clauses: []d.ProcessInstanceVariableFilterClause{
			{Name: "x", Operator: d.ProcessInstanceVariableFilterOperatorExists, Exists: toolx.Ptr(false)},
		}}},
	} {
		t.Run(name, func(t *testing.T) {
			filter.BpmnProcessId, filter.ProcessVersion = "order", 2
			scope, err := compileJobProcessScope(d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{Search: &d.ProcessScopeSearch{Filter: filter}}}, "tenant", toolx.V810)
			require.NoError(t, err)
			require.Equal(t, d.JobScopeInstanceSearch, scope.Strategy)
			require.Equal(t, "order", scope.DefinitionID)
			require.EqualValues(t, 2, scope.Request.Search.Filter.ProcessVersion)
		})
	}
	for _, local := range []d.ProcessInstanceSearchLocalFilters{
		{ChildrenOnly: true}, {RootsOnly: true}, {OrphanChildrenOnly: true},
		{IncidentsOnly: true}, {DirectIncidentsOnly: true}, {NoIncidentsOnly: true},
		{DirectIncidentsOnly: true, IncidentState: "pending", IncidentErrorType: "JOB_NO_RETRIES", IncidentErrorMessage: "message"},
	} {
		scope, err := compileJobProcessScope(d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{Search: &d.ProcessScopeSearch{LocalFilters: local}}}, "", toolx.V810)
		require.NoError(t, err)
		require.Equal(t, d.JobScopeInstanceSearch, scope.Strategy)
	}
	for _, filter := range []d.ProcessInstanceFilter{
		{BpmnProcessId: "order", ProcessVersion: 2},
		{BpmnProcessId: "order", ProcessVersionTag: "live", State: d.StateAll},
	} {
		scope, err := compileJobProcessScope(d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{Search: &d.ProcessScopeSearch{Filter: filter}}}, "", toolx.V810)
		require.NoError(t, err)
		require.Equal(t, d.JobScopeDefinitionLookup, scope.Strategy)
		require.Nil(t, scope.DefinitionKeys)
	}
}

// TestJobProcessScopeValidation proves malformed and conflicting requests fail before backend use.
func TestJobProcessScopeValidation(t *testing.T) {
	for _, query := range []d.JobSearchQuery{
		{ProcessScope: &d.ProcessScopeRequest{}},
		{CompiledScope: &d.CompiledJobScope{DefinitionID: "order"}},
		{ProcessScope: &d.ProcessScopeRequest{Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{BpmnProcessId: "order", State: " "}}}},
		{ProcessScope: &d.ProcessScopeRequest{Keys: []string{}}},
		{ProcessScope: &d.ProcessScopeRequest{Keys: []string{"invalid"}}},
		{ProcessScope: &d.ProcessScopeRequest{Keys: []string{"9007199254740993"}, Search: &d.ProcessScopeSearch{}}},
		{ProcessScope: &d.ProcessScopeRequest{Search: &d.ProcessScopeSearch{}}},
		{ProcessScope: &d.ProcessScopeRequest{Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{ProcessVersion: 1}}}},
		{ProcessScope: &d.ProcessScopeRequest{Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{Key: "9007199254740993"}}}},
		{ProcessScope: &d.ProcessScopeRequest{Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{BpmnProcessId: "order", ProcessDefinitionKey: "9007199254740993"}}}},
		{Key: "1", ProcessScope: &d.ProcessScopeRequest{Keys: []string{"9007199254740993"}}},
		{ProcessInstanceKey: "9007199254740992", ProcessScope: &d.ProcessScopeRequest{Keys: []string{"9007199254740993"}}},
	} {
		_, err := compileJobProcessScope(query, "", toolx.V810)
		require.ErrorIs(t, err, d.ErrValidation, "%+v", query)
	}
	for _, version := range []toolx.CamundaVersion{toolx.V88, toolx.V89} {
		for _, filter := range []d.ProcessInstanceFilter{{State: " suspended "}, {BusinessId: toolx.Ptr("order")}} {
			_, err := compileJobProcessScope(d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{Search: &d.ProcessScopeSearch{Filter: filter}}}, "", version)
			require.ErrorIs(t, err, d.ErrUnsupported)
		}
	}
	neutral, err := compileJobProcessScope(d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{
		Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{State: "all"}},
	}}, "", toolx.V810)
	require.NoError(t, err)
	require.Nil(t, neutral)
}

// TestJobProcessScopeRequiredFacts distinguishes absent or malformed facts from valid nonmatches.
func TestJobProcessScopeRequiredFacts(t *testing.T) {
	matcher := newScopedJobMatcher(d.JobSearchQuery{CompiledScope: &d.CompiledJobScope{
		DefinitionKey: "9007199254740993",
		InstanceKeys:  []string{"9007199254740994"},
	}})
	for _, tt := range []struct {
		name       string
		definition *string
		instance   string
		want       bool
		malformed  bool
	}{
		{name: "both match", definition: toolx.Ptr("9007199254740993"), instance: "9007199254740994", want: true},
		{name: "other definition", definition: toolx.Ptr("9007199254740992"), instance: "9007199254740994"},
		{name: "other instance", definition: toolx.Ptr("9007199254740993"), instance: "9007199254740992"},
		{name: "absent definition", instance: "9007199254740994", malformed: true},
		{name: "malformed definition", definition: toolx.Ptr("9007199254740993.0"), instance: "9007199254740994", malformed: true},
		{name: "absent instance", definition: toolx.Ptr("9007199254740993"), malformed: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			matched, err := matcher.processScope.Matches(d.Job{ProcessDefinitionKey: tt.definition, ProcessInstanceKey: tt.instance})
			if tt.malformed {
				require.ErrorIs(t, err, d.ErrMalformedResponse)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tt.want, matched)
		})
	}
}

// TestJobProcessScopeInstanceProof checks native definition-key pushdown and detached instance evidence.
func TestJobProcessScopeInstanceProof(t *testing.T) {
	businessID := "literal"
	needle := d.ProcessInstanceFilter{ProcessDefinitionKey: "31", BusinessId: &businessID, State: d.StateSuspended}
	svc := processScopedJobs{version: toolx.V810, tenant: "tenant", instances: scopeInstanceTestPort{
		fetch: func(_ context.Context, filter d.ProcessInstanceFilter, req d.ProcessInstancePageRequest, opts ...services.CallOption) (d.ProcessInstancePage, error) {
			require.Equal(t, needle, filter)
			require.Equal(t, d.ProcessInstancePageRequest{Size: consts.MaxPISearchSize}, req)
			cfg := services.ApplyCallOptions(opts)
			require.False(t, cfg.IgnoreTenant)
			require.True(t, cfg.Verbose)
			require.True(t, cfg.RequireExplicitProcessInstanceContinuation)
			return d.ProcessInstancePage{
				Request: req, OverflowState: d.ProcessInstanceOverflowStateNoMore,
				Items: []d.ProcessInstance{{Key: "9007199254740993", TenantId: "tenant"}},
			}, nil
		},
	}}
	query := d.JobSearchQuery{Limit: 1, BatchSize: 1, ProcessScope: &d.ProcessScopeRequest{
		Search: &d.ProcessScopeSearch{Filter: needle},
	}}
	scope, err := svc.resolveJobProcessScope(t.Context(), query, services.WithIgnoreTenant(), services.WithVerbose())
	require.NoError(t, err)
	require.Equal(t, d.JobScopeInstanceSearch, scope.Strategy)
	require.Equal(t, []string{"9007199254740993"}, scope.InstanceKeys)
	require.Equal(t, "31", scope.DefinitionKey)
	require.Nil(t, scope.DefinitionKeys)
	require.Nil(t, scope.DefinitionEvidence)
	proof := scope.InstanceEvidence
	require.NotNil(t, proof)
	require.Equal(t, d.ProcessInstanceSearchCompletionExhausted, proof.Completion)
	require.EqualValues(t, 1, proof.Pages)
	require.Zero(t, proof.Request.SearchRequest.Limit)
	require.False(t, proof.Request.SearchRequest.DirectIncidentIndex)
	require.Equal(t, "tenant", proof.Request.SearchRequest.DiscoveryTenant)
	require.Equal(t, []d.TenantEvidenceTarget{{Key: "9007199254740993", TenantID: "tenant"}}, proof.TenantEvidence.Targets)
	businessID = "caller edit"
	require.Equal(t, "literal", *scope.Request.Search.Filter.BusinessId)
	*scope.Request.Search.Filter.BusinessId = "compiled edit"
	require.Equal(t, "literal", *proof.Request.SearchRequest.Filter.BusinessId)
	proof.Keys[0] = "edited"
	require.Equal(t, []string{"9007199254740993"}, scope.InstanceKeys)
}

// TestJobProcessScopeFailsClosedAfterPriorMatches blocks read and completion job discovery after upstream failures.
func TestJobProcessScopeFailsClosedAfterPriorMatches(t *testing.T) {
	for _, tt := range []struct {
		name string
		want error
	}{
		{name: "unknown continuation", want: d.ErrMalformedResponse},
		{name: "ambiguous terminal", want: d.ErrMalformedResponse},
		{name: "repeated cursor", want: d.ErrMalformedResponse},
		{name: "nonadvancing cursor", want: d.ErrMalformedResponse},
		{name: "contradictory total", want: d.ErrMalformedResponse},
		{name: "malformed key", want: d.ErrMalformedResponse},
		{name: "variable search", want: d.ErrUnavailable},
		{name: "orphan lookup", want: d.ErrConflict},
		{name: "incident lookup", want: d.ErrUnavailable},
		{name: "canceled", want: context.Canceled},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			search := d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{State: d.StateActive}}
			if tt.name == "variable search" {
				search.Filter.VariableFilters.Clauses = []d.ProcessInstanceVariableFilterClause{
					{Name: "payment", Operator: d.ProcessInstanceVariableFilterOperatorLike, Value: "due*"},
				}
			}
			if tt.name == "orphan lookup" {
				search.LocalFilters.OrphanChildrenOnly = true
			}
			if tt.name == "incident lookup" {
				search.LocalFilters = d.ProcessInstanceSearchLocalFilters{
					DirectIncidentsOnly: true, IncidentState: "pending", IncidentErrorType: "JOB_NO_RETRIES", IncidentErrorMessage: "blocked",
				}
			}
			calls := 0
			api := &processScopedJobs{version: toolx.V810, tenant: "tenant", instances: scopeInstanceTestPort{
				fetch: func(_ context.Context, filter d.ProcessInstanceFilter, req d.ProcessInstancePageRequest, _ ...services.CallOption) (d.ProcessInstancePage, error) {
					calls++
					require.Equal(t, search.Filter, filter)
					page := d.ProcessInstancePage{Request: req, Items: []d.ProcessInstance{{Key: "1", TenantId: "tenant", ParentKey: "21"}}}
					switch calls {
					case 1:
						page.OverflowState, page.EndCursor = d.ProcessInstanceOverflowStateHasMore, "a"
					case 2:
						require.Equal(t, "a", req.After)
						page.OverflowState = d.ProcessInstanceOverflowStateNoMore
						page.Items[0].Key = "2"
						switch tt.name {
						case "unknown continuation":
							page.OverflowState = "unknown"
						case "ambiguous terminal":
							page.OverflowState, page.Items = d.ProcessInstanceOverflowStateIndeterminate, nil
						case "repeated cursor":
							page.OverflowState, page.EndCursor = d.ProcessInstanceOverflowStateHasMore, "a"
						case "nonadvancing cursor":
							page.OverflowState, page.Items = d.ProcessInstanceOverflowStateHasMore, nil
						case "contradictory total":
							page.ReportedTotal = &d.ProcessInstanceReportedTotal{Count: 3, Kind: d.ProcessInstanceReportedTotalKindExact}
						case "malformed key":
							page.Items[0].Key = "invalid"
						case "variable search":
							return d.ProcessInstancePage{}, tt.want
						case "canceled":
							cancel()
						}
					default:
						t.Fatal("incomplete scope must not issue another request")
					}
					return page, nil
				},
				orphans: func(items []d.ProcessInstance) ([]d.ProcessInstance, error) {
					require.True(t, search.LocalFilters.OrphanChildrenOnly)
					if items[0].Key == "2" {
						return nil, tt.want
					}
					return items, nil
				},
			}, incidents: scopeIncidentTestPort{fetch: func(key string, options *services.CallCfg) ([]d.ProcessInstanceIncidentDetail, error) {
				assert.True(t, search.LocalFilters.DirectIncidentsOnly)
				assert.Equal(t, "pending", options.IncidentState)
				assert.Equal(t, "JOB_NO_RETRIES", options.IncidentErrorType)
				assert.Equal(t, "blocked", options.IncidentErrorMessage)
				if key == "2" {
					return nil, tt.want
				}
				return []d.ProcessInstanceIncidentDetail{{ProcessInstanceKey: key}}, nil
			}}}
			result, err := api.SearchJobsPages(ctx, d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{Search: &search}}, nil)
			require.ErrorIs(t, err, tt.want)
			require.Empty(t, result.Items)
			require.Zero(t, result.Pages)
			require.Equal(t, 2, calls)

			ctx, cancel = context.WithCancel(t.Context())
			defer cancel()
			calls = 0
			api.API = scopeCompletionSearchGuard{t: t}
			batch, err := api.PrepareJobCompletionBatch(ctx, d.CompletionRequest{Selection: d.CompletionSelection{
				Mode: d.CompletionSelectionSearch, InputForm: d.CompletionInputFilters,
				ProcessScope: &d.ProcessScopeRequest{Search: &search},
			}})
			require.ErrorIs(t, err, tt.want)
			require.Equal(t, d.CompletionPreparationIncomplete, batch.Status)
			require.Empty(t, batch.Candidates)
			require.Zero(t, batch.PageCount)
			require.Equal(t, 2, calls)
		})
	}
}

// scopeCompletionSearchGuard rejects any job search before upstream discovery completes.
type scopeCompletionSearchGuard struct {
	API
	t *testing.T
}

// SearchJobsPage fails immediately if incomplete upstream discovery reaches transport.
func (s scopeCompletionSearchGuard) SearchJobsPage(context.Context, d.JobSearchQuery, d.JobPageRequest, ...services.CallOption) (d.JobSearchPage, error) {
	s.t.Fatal("completion searched jobs after incomplete process selection")
	return d.JobSearchPage{}, nil
}

// scopeInstanceTestPort permits only the discovery operations selected by the test.
type scopeInstanceTestPort struct {
	processinstance.API
	fetch   func(context.Context, d.ProcessInstanceFilter, d.ProcessInstancePageRequest, ...services.CallOption) (d.ProcessInstancePage, error)
	orphans func([]d.ProcessInstance) ([]d.ProcessInstance, error)
}

// ProcessInstanceSearchTenant models the configured discovery tenant.
func (s scopeInstanceTestPort) ProcessInstanceSearchTenant(opts ...services.CallOption) string {
	if services.ApplyCallOptions(opts).IgnoreTenant {
		return ""
	}
	return "tenant"
}

// ValidateProcessInstanceSearchFilter permits the test's filter without I/O.
func (s scopeInstanceTestPort) ValidateProcessInstanceSearchFilter(d.ProcessInstanceFilter) error {
	return nil
}

// ValidateProcessInstanceStates permits the states used by the selection tests.
func (s scopeInstanceTestPort) ValidateProcessInstanceStates(d.States) error { return nil }

// SearchForProcessInstancesPage forwards normalized criteria to the fixture.
func (s scopeInstanceTestPort) SearchForProcessInstancesPage(ctx context.Context, filter d.ProcessInstanceFilter, req d.ProcessInstancePageRequest, opts ...services.CallOption) (d.ProcessInstancePage, error) {
	return s.fetch(ctx, filter, req, opts...)
}

// FilterProcessInstanceWithOrphanParent delegates the optional local predicate.
func (s scopeInstanceTestPort) FilterProcessInstanceWithOrphanParent(_ context.Context, items []d.ProcessInstance, _ ...services.CallOption) ([]d.ProcessInstance, error) {
	return s.orphans(items)
}

// scopeIncidentTestPort permits per-instance incident matching without incident-index search.
type scopeIncidentTestPort struct {
	incident.API
	fetch func(string, *services.CallCfg) ([]d.ProcessInstanceIncidentDetail, error)
}

// SearchProcessInstanceIncidents forwards detail criteria to the fixture.
func (s scopeIncidentTestPort) SearchProcessInstanceIncidents(_ context.Context, key string, opts ...services.CallOption) ([]d.ProcessInstanceIncidentDetail, error) {
	return s.fetch(key, services.ApplyCallOptions(opts))
}
