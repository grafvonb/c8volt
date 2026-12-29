// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package job

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grafvonb/c8volt/c8volt/ferrors"
	"github.com/grafvonb/c8volt/c8volt/process"
	"github.com/grafvonb/c8volt/config"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	jsvc "github.com/grafvonb/c8volt/internal/services/job"
	"github.com/grafvonb/c8volt/internal/services/processdefinition"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/assert"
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

// TestJobProcessScopeFacadeDiscoveryPreservesFailure distinguishes upstream incomplete selection
// from a later job failure whose already selected job rows remain available to the caller.
func TestJobProcessScopeFacadeDiscoveryPreservesFailure(t *testing.T) {
	for _, failStage := range []string{"definition", "job"} {
		t.Run(failStage, func(t *testing.T) {
			var definitionCalls, jobCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !assert.Equal(t, http.MethodPost, r.Method) {
					http.Error(w, "unexpected method", 500)
					return
				}
				var body struct {
					Filter map[string]any
					Page   struct{ After string }
				}
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
					http.Error(w, "bad request", 400)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/process-definitions/search":
					assert.Equal(t, map[string]any{"processDefinitionId": "order", "versionTag": "stable", "tenantId": "tenant"}, body.Filter)
					switch definitionCalls.Add(1) {
					case 1:
						assert.Empty(t, body.Page.After)
						fmt.Fprint(w, `{"items":[{"processDefinitionKey":"31","processDefinitionId":"order","versionTag":"stable","tenantId":"tenant"}],"page":{"totalItems":2,"endCursor":"pd-a"}}`)
					case 2:
						assert.Equal(t, "pd-a", body.Page.After)
						if failStage == "definition" {
							w.WriteHeader(http.StatusServiceUnavailable)
							fmt.Fprint(w, `{"status":503,"detail":"definition discovery failed"}`)
							return
						}
						fmt.Fprint(w, `{"items":[{"processDefinitionKey":"32","processDefinitionId":"order","versionTag":"other","tenantId":"tenant"}],"page":{"totalItems":2}}`)
					default:
						t.Error("unexpected definition request")
						http.Error(w, "unexpected definition request", 500)
					}
				case "/jobs/search":
					assert.Equal(t, "job", failStage)
					assert.Equal(t, map[string]any{"processDefinitionId": "order", "processDefinitionKey": "31", "tenantId": "tenant"}, body.Filter)
					switch jobCalls.Add(1) {
					case 1:
						assert.Empty(t, body.Page.After)
						fmt.Fprint(w, `{"items":[{"jobKey":"1","processDefinitionId":"order","processDefinitionKey":"31","tenantId":"tenant"}],"page":{"totalItems":2,"endCursor":"job-a"}}`)
					case 2:
						assert.Equal(t, "job-a", body.Page.After)
						w.WriteHeader(http.StatusServiceUnavailable)
						fmt.Fprint(w, `{"status":503,"detail":"job discovery failed"}`)
					default:
						t.Error("unexpected job request")
						http.Error(w, "unexpected job request", 500)
					}
				default:
					t.Errorf("unexpected endpoint %s", r.URL.Path)
					http.Error(w, "unexpected endpoint", 500)
				}
			}))
			defer server.Close()
			cfg := &config.Config{}
			cfg.App.Tenant = "tenant"
			cfg.App.CamundaVersion = toolx.V810
			cfg.APIs.Camunda.BaseURL = server.URL
			raw, err := jsvc.New(cfg, server.Client(), nil)
			require.NoError(t, err)
			definitions, err := processdefinition.New(cfg, server.Client(), nil)
			require.NoError(t, err)
			api := New(jsvc.NewWithProcessScope(raw, definitions, nil, nil, cfg), nil)
			var steps []SearchPageStep
			result, err := api.SearchJobsPages(t.Context(), SearchRequest{BatchSize: 1, ProcessScope: &ProcessScopeRequest{
				Search: &ProcessScopeSearch{Filter: process.ProcessInstanceFilter{BpmnProcessId: "order", ProcessVersionTag: "stable"}},
			}}, func(step SearchPageStep) (SearchPageAction, error) {
				steps = append(steps, step)
				return SearchPageActionContinue, nil
			})
			require.ErrorIs(t, err, ferrors.ErrUnavailable)
			require.EqualValues(t, 2, definitionCalls.Load())
			if failStage == "definition" {
				require.Zero(t, jobCalls.Load())
				require.Zero(t, result.Pages)
				require.Empty(t, steps)
				require.Empty(t, result.Items)
			} else {
				require.EqualValues(t, 2, jobCalls.Load())
				require.EqualValues(t, 1, result.Pages)
				require.Len(t, result.Items, 1)
				require.Len(t, steps, 1)
				require.Equal(t, "1", result.Items[0].Key)
				require.Equal(t, result.Items, steps[0].Page.Items)
			}
		})
	}
}
