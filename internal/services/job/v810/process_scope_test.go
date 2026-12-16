// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package v810

import (
	"context"
	"testing"

	camundav810 "github.com/grafvonb/c8volt/internal/clients/camunda/v810/camunda"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/require"
)

// TestJobProcessScopeWire verifies generated equality/set filters and detached backend facts.
func TestJobProcessScopeWire(t *testing.T) {
	for _, tt := range []struct {
		scope *d.CompiledJobScope
		want  map[string]any
	}{
		{&d.CompiledJobScope{DefinitionID: "order", DefinitionKey: "9007199254740993"}, map[string]any{"processDefinitionId": "order", "processDefinitionKey": "9007199254740993"}},
		{&d.CompiledJobScope{DefinitionKeys: []string{"9007199254740993"}}, map[string]any{"processDefinitionKey": "9007199254740993"}},
		{&d.CompiledJobScope{DefinitionKeys: []string{"9007199254740992", "9007199254740993"}, InstanceKeys: []string{"9007199254740994", "9007199254740995"}}, map[string]any{
			"processDefinitionKey": map[string]any{"$in": []any{"9007199254740992", "9007199254740993"}},
			"processInstanceKey":   map[string]any{"$in": []any{"9007199254740994", "9007199254740995"}},
		}},
		{&d.CompiledJobScope{InstanceKeys: []string{"9007199254740993"}}, map[string]any{"processInstanceKey": "9007199254740993"}},
	} {
		svc := newJobServiceTest(t, &mockJobClient{searchJobsWithResponse: func(_ context.Context, body camundav810.SearchJobsJSONRequestBody, _ ...camundav810.RequestEditorFn) (*camundav810.SearchJobsResponse, error) {
			requireJobSearchFilterJSON(t, body, tt.want, 1)
			return &camundav810.SearchJobsResponse{
				HTTPResponse: okHTTPResponse(),
				JSON200: &camundav810.JobSearchQueryResult{
					Page: camundav810.SearchQueryPageResponse{TotalItems: 1},
					Items: []camundav810.JobSearchResult{{
						JobKey:               "1",
						ProcessDefinitionId:  toolx.Ptr(camundav810.ProcessDefinitionId("order")),
						ProcessDefinitionKey: toolx.Ptr(camundav810.ProcessDefinitionKey("9007199254740993")),
					}},
				},
			}, nil
		}})
		result, err := svc.SearchJobsPage(t.Context(), d.JobSearchQuery{CompiledScope: tt.scope}, d.JobPageRequest{Size: 1})
		require.NoError(t, err)
		require.Len(t, result.Items, 1)
		require.Equal(t, toolx.Ptr("order"), result.Items[0].ProcessDefinitionId)
		require.Equal(t, toolx.Ptr("9007199254740993"), result.Items[0].ProcessDefinitionKey)
	}
	for _, q := range []d.JobSearchQuery{
		{ProcessScope: &d.ProcessScopeRequest{Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{State: d.StateActive}}}},
		{CompiledScope: &d.CompiledJobScope{InstanceKeys: []string{}}},
		{CompiledScope: &d.CompiledJobScope{DefinitionKeys: []string{}}},
		{CompiledScope: &d.CompiledJobScope{DefinitionKeys: []string{"invalid"}}},
	} {
		_, err := newJobSearchFilter(q, "")
		require.ErrorIs(t, err, d.ErrValidation)
	}

	absent := fromJobSearchResult(camundav810.JobSearchResult{})
	require.Nil(t, absent.ProcessDefinitionId)
	require.Nil(t, absent.ProcessDefinitionKey)
}
