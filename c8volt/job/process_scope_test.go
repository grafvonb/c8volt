// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package job

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/grafvonb/c8volt/c8volt/ferrors"
	"github.com/grafvonb/c8volt/c8volt/process"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/require"
)

// TestJobProcessScopeFacadeConversion covers every public criterion and verifies copy and wire boundaries.
func TestJobProcessScopeFacadeConversion(t *testing.T) {
	input := &ProcessScopeRequest{Search: &ProcessScopeSearch{
		Filter: process.ProcessInstanceFilter{
			BusinessId: toolx.Ptr(" case-sensitive "), Key: "1", BpmnProcessId: "order", ProcessVersion: 5,
			ProcessVersionTag: "live", ProcessDefinitionKey: "2", StartDateAfter: "start-after", StartDateBefore: "start-before",
			EndDateAfter: "end-after", EndDateBefore: "end-before", State: process.StateSuspended, ParentKey: "3",
			HasParent: toolx.Ptr(true), HasIncident: toolx.Ptr(false),
			VariableFilters: process.ProcessInstanceVariableFilterSet{Clauses: []process.ProcessInstanceVariableFilterClause{
				{Name: "exists", Operator: "exists", Exists: toolx.Ptr(false), Source: "first"},
				{Name: "value", Operator: "like", Value: "order%", Source: "second"},
			}},
		},
		LocalFilters: process.ProcessInstanceSearchLocalFilters{
			ChildrenOnly: true, RootsOnly: true, OrphanChildrenOnly: true, IncidentsOnly: true, DirectIncidentsOnly: true,
			NoIncidentsOnly: true, IncidentState: "pending", IncidentErrorType: "type", IncidentErrorMessage: "message",
		},
	}}
	needle := "9007199254740993"
	selection := CompletionSelection{Filter: CompletionFilter{ProcessInstanceKey: needle}, ProcessScope: input}
	converted := toDomainCompletionSelection(selection)
	f := converted.ProcessScope.Search.Filter
	require.Equal(t, needle, converted.Filter.ProcessInstanceKey)
	require.Equal(t, d.ProcessInstanceFilter{
		BusinessId: toolx.Ptr(" case-sensitive "), Key: "1", BpmnProcessId: "order", ProcessVersion: 5,
		ProcessVersionTag: "live", ProcessDefinitionKey: "2", StartDateAfter: "start-after", StartDateBefore: "start-before",
		EndDateAfter: "end-after", EndDateBefore: "end-before", State: d.StateSuspended, ParentKey: "3",
		HasParent: toolx.Ptr(true), HasIncident: toolx.Ptr(false),
		VariableFilters: d.ProcessInstanceVariableFilterSet{Clauses: []d.ProcessInstanceVariableFilterClause{
			{Name: "exists", Operator: "exists", Exists: toolx.Ptr(false), Source: "first"},
			{Name: "value", Operator: "like", Value: "order%", Source: "second"},
		}},
	}, f)
	require.Equal(t, d.ProcessInstanceSearchLocalFilters(input.Search.LocalFilters), converted.ProcessScope.Search.LocalFilters)
	roundTrip := fromDomainCompletionSelection(converted)
	require.Equal(t, selection, roundTrip)
	*f.BusinessId = "changed"
	*f.HasParent = false
	*f.HasIncident = true
	*f.VariableFilters.Clauses[0].Exists = true
	f.VariableFilters.Clauses[1].Value = "different"
	require.Equal(t, selection, roundTrip)
	require.Equal(t, " case-sensitive ", *input.Search.Filter.BusinessId)
	require.True(t, *input.Search.Filter.HasParent)
	require.False(t, *input.Search.Filter.HasIncident)
	require.False(t, *input.Search.Filter.VariableFilters.Clauses[0].Exists)
	require.Equal(t, "order%", input.Search.Filter.VariableFilters.Clauses[1].Value)

	creation := time.Now()
	keys := []string{needle}
	zero := int32(0)
	api := New(fakeJobService{search: func(_ context.Context, query d.JobSearchQuery, _ ...services.CallOption) (d.JobSearchResult, error) {
		require.Equal(t, keys, query.ProcessScope.Keys)
		query.ProcessScope.Keys[0] = "changed"
		*query.Retries = 99
		return d.JobSearchResult{Items: []d.Job{{
			Key: needle, CreationTime: &creation, ProcessDefinitionId: toolx.Ptr("order"), ProcessDefinitionKey: toolx.Ptr("2"),
		}}}, d.ErrMalformedResponse
	}}, nil)
	result, err := api.SearchJobs(t.Context(), SearchRequest{ProcessScope: &ProcessScopeRequest{Keys: keys}, Retries: &zero})
	require.ErrorIs(t, err, ferrors.ErrMalformedResponse)
	require.Len(t, result.Items, 1)
	require.Equal(t, []string{needle}, keys)
	require.Zero(t, zero)
	wire, err := json.Marshal(result.Items[0])
	require.NoError(t, err)
	require.NotContains(t, string(wire), "processDefinition")
	*result.Items[0].CreationTime = time.Time{}
	require.False(t, creation.IsZero())

	wire, err = json.Marshal(CompletionSelection{ProcessScope: &ProcessScopeRequest{Keys: keys}})
	require.NoError(t, err)
	require.Contains(t, string(wire), `"processScope":{"keys":["9007199254740993"]}`)
	wire, err = json.Marshal(CompletionSelection{})
	require.NoError(t, err)
	require.NotContains(t, string(wire), "processScope")
	query := toDomainSearchRequest(SearchRequest{ProcessInstanceKey: needle})
	require.Equal(t, needle, query.ProcessInstanceKey)
	require.Nil(t, query.ProcessScope)
}
