// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package job

import (
	"testing"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/toolx"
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
			matched, err := matcher.matchesProcessScope(d.Job{ProcessDefinitionKey: tt.definition, ProcessInstanceKey: tt.instance})
			if tt.malformed {
				require.ErrorIs(t, err, d.ErrMalformedResponse)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tt.want, matched)
		})
	}
}
