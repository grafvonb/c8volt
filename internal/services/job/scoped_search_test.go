// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package job_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/incident"
	"github.com/grafvonb/c8volt/internal/services/job"
	"github.com/grafvonb/c8volt/internal/services/processdefinition"
	"github.com/grafvonb/c8volt/internal/services/processinstance"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestJobProcessScopeNativeSearch proves job-only traversal of sparse pages, final caps,
// defensive AND filters, unique counts and byte-exact key ordering across adapters.
func TestJobProcessScopeNativeSearch(t *testing.T) {
	for _, version := range []toolx.CamundaVersion{toolx.V88, toolx.V89, toolx.V810} {
		t.Run(string(version), func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/jobs/search" {
					t.Errorf("unexpected endpoint %s %s", r.Method, r.URL.Path)
					http.Error(w, "unexpected endpoint", 500)
					return
				}
				calls.Add(1)
				var body struct {
					Filter map[string]any
					Page   struct {
						Limit int32
						After string
					}
					Sort []struct{ Field, Order string }
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					http.Error(w, "bad request", 400)
					return
				}
				if body.Filter["processDefinitionId"] != "order" || body.Filter["type"] != "work" || body.Filter["tenantId"] != "tenant" ||
					body.Page.Limit != 3 || len(body.Sort) != 1 || body.Sort[0].Field != "jobKey" || body.Sort[0].Order != "ASC" {
					t.Errorf("unexpected native request %+v", body)
				}
				w.Header().Set("Content-Type", "application/json")
				switch body.Page.After {
				case "":
					fmt.Fprint(w, `{"items":[{"jobKey":"1","processDefinitionId":"other","type":"work","tenantId":"tenant"},{"jobKey":"2","processDefinitionId":"order","type":"other","tenantId":"tenant"},{"jobKey":"3","processDefinitionId":"order","type":"work","tenantId":"wrong"}],"page":{"totalItems":8,"endCursor":"a"}}`)
				case "a":
					fmt.Fprint(w, `{"items":[{"jobKey":"4","processDefinitionId":"order","type":"work","tenantId":"tenant"},{"jobKey":"4","processDefinitionId":"order","type":"work","tenantId":"tenant"},{"jobKey":"10","processDefinitionId":"order","type":"work","tenantId":"tenant"}],"page":{"totalItems":8,"endCursor":"b"}}`)
				case "b":
					fmt.Fprint(w, `{"items":[{"jobKey":"10","processDefinitionId":"order","type":"work","tenantId":"tenant"},{"jobKey":"9007199254740993","processDefinitionId":"order","type":"work","tenantId":"tenant"}],"page":{"totalItems":8}}`)
				default:
					t.Errorf("unexpected cursor %q", body.Page.After)
					http.Error(w, "unexpected cursor", 500)
				}
			}))
			defer server.Close()
			cfg := testConfig()
			cfg.App.Tenant = "tenant"
			cfg.App.CamundaVersion = version
			cfg.APIs.Camunda.BaseURL = server.URL
			raw, err := job.New(cfg, server.Client(), nil)
			require.NoError(t, err)
			api := job.NewWithProcessScope(raw, nil, nil, nil, cfg)
			query := d.JobSearchQuery{Type: "work", BatchSize: 3, Limit: 2, ProcessScope: &d.ProcessScopeRequest{
				Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{BpmnProcessId: "order"}},
			}}
			var steps []d.JobSearchPageStep
			result, err := api.SearchJobsPages(t.Context(), query, func(step d.JobSearchPageStep) (d.JobSearchPageAction, error) {
				steps = append(steps, step)
				return d.JobSearchPageActionContinue, nil
			}, services.WithIgnoreTenant())
			require.NoError(t, err)
			require.Equal(t, []string{"4", "10"}, toolx.MapSlice(result.Items, func(item d.Job) string { return item.Key }))
			require.Len(t, steps, 2)
			require.Empty(t, steps[0].Page.Items)
			require.EqualValues(t, 3, steps[0].Page.RawItemCount)
			require.EqualValues(t, 3, steps[0].Page.NextFrom)
			require.Equal(t, "a", steps[0].Page.EndCursor)
			require.EqualValues(t, 0, steps[0].CumulativeCount)
			require.True(t, steps[1].LimitReached)
			require.EqualValues(t, 2, calls.Load())

			total, err := api.SearchJobsTotal(t.Context(), query)
			require.NoError(t, err)
			require.EqualValues(t, 3, total)
			require.EqualValues(t, 5, calls.Load())

			result, err = api.SearchJobsPages(t.Context(), query, func(step d.JobSearchPageStep) (d.JobSearchPageAction, error) {
				require.Equal(t, "a", step.Page.EndCursor)
				return d.JobSearchPageActionStop, nil
			})
			require.NoError(t, err)
			require.Empty(t, result.Items)
			require.EqualValues(t, 1, result.Pages)
			require.EqualValues(t, 6, calls.Load())
		})
	}
}

// TestJobProcessScopeCompletionGuard rejects scoped preparation and edited execution plans before any I/O.
func TestJobProcessScopeCompletionGuard(t *testing.T) {
	for _, version := range []toolx.CamundaVersion{toolx.V88, toolx.V89, toolx.V810} {
		t.Run(string(version), func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				http.Error(w, "unexpected request", 500)
			}))
			defer server.Close()
			cfg := testConfig()
			cfg.App.CamundaVersion = version
			cfg.APIs.Camunda.BaseURL = server.URL
			raw, err := job.New(cfg, server.Client(), nil)
			require.NoError(t, err)
			for _, api := range []job.API{raw, job.NewWithProcessScope(raw, nil, nil, nil, cfg)} {
				for _, scope := range []*d.ProcessScopeRequest{
					{Keys: []string{"9007199254740993"}},
					{Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{BpmnProcessId: "order"}}},
					{Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{State: d.StateAll}}},
					{},
				} {
					selection := d.CompletionSelection{Mode: d.CompletionSelectionSearch, InputForm: d.CompletionInputFilters,
						Filter: d.CompletionFilter{Type: "work"}, ProcessScope: scope}
					batch, err := api.PrepareJobCompletionBatch(t.Context(), d.CompletionRequest{Selection: selection})
					require.ErrorIs(t, err, d.ErrValidation)
					require.Equal(t, d.CompletionPreparationIncomplete, batch.Status)

					batch = d.PreparedCompletionBatch{Selection: selection, Status: d.CompletionPreparationComplete,
						CompletionReason: d.CompletionReasonExhausted, PageCount: 1, ObservedCount: 1,
						TenantIDs: []string{""}, Candidates: []d.CompletionCandidate{{Key: "1", Type: "work"}}}
					_, err = api.ExecuteJobCompletionBatch(t.Context(), batch, 1)
					require.ErrorIs(t, err, d.ErrValidation)
				}
			}
			require.Zero(t, calls.Load())
		})
	}
}

// TestJobProcessScopeStandaloneAndLegacy verifies native membership and legacy singular equality
// on the same isolated adapter, with no existence probes or unrelated service calls.
func TestJobProcessScopeStandaloneAndLegacy(t *testing.T) {
	const key1 = "9007199254740992"
	const key2 = "9007199254740993"
	for _, tt := range []struct {
		name      string
		query     d.JobSearchQuery
		want      map[string]any
		ascending bool
		keys      []string
	}{
		{
			name: "legacy instance key", query: d.JobSearchQuery{ProcessInstanceKey: key1},
			want: map[string]any{"processInstanceKey": key1}, keys: []string{"1", "2", "3"},
		},
		{
			name: "neutral state", query: d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{
				Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{State: " all "}},
			}},
			want: map[string]any{}, keys: []string{"1", "2", "3"},
		},
		{
			name: "explicit instance keys", query: d.JobSearchQuery{Limit: 2, ProcessScope: &d.ProcessScopeRequest{Keys: []string{key2, key1, key1}}},
			want: map[string]any{"processInstanceKey": map[string]any{"$in": []any{key1, key2}}}, ascending: true, keys: []string{"2", "3"},
		},
		{
			name: "native definition key", query: d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{
				Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{ProcessDefinitionKey: key2}},
			}},
			want: map[string]any{"processDefinitionKey": key2}, ascending: true, keys: []string{"3"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodPost || r.URL.Path != "/jobs/search" {
					t.Errorf("unexpected endpoint %s %s", r.Method, r.URL.Path)
					http.Error(w, "unexpected endpoint", 500)
					return
				}
				var body struct {
					Filter map[string]any
					Sort   []struct{ Field, Order string }
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					http.Error(w, "bad request", 400)
					return
				}
				assert.Equal(t, tt.want, body.Filter)
				if tt.ascending {
					if assert.Len(t, body.Sort, 1) {
						assert.Equal(t, "jobKey", body.Sort[0].Field)
						assert.Equal(t, "ASC", body.Sort[0].Order)
					}
				} else {
					assert.Empty(t, body.Sort)
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"items":[{"jobKey":"1","processDefinitionKey":"7","processInstanceKey":"7"},{"jobKey":"2","processDefinitionKey":%q,"processInstanceKey":%q},{"jobKey":"3","processDefinitionKey":%q,"processInstanceKey":%q}],"page":{"totalItems":3}}`, key1, key1, key2, key2)
			}))
			defer server.Close()
			cfg := testConfig()
			cfg.App.Tenant = ""
			cfg.App.CamundaVersion = toolx.V810
			cfg.APIs.Camunda.BaseURL = server.URL
			raw, err := job.New(cfg, server.Client(), nil)
			require.NoError(t, err)
			api := job.NewWithProcessScope(raw, unusedDefinitionScopePort{}, unusedInstanceScopePort{}, unusedIncidentScopePort{}, cfg)
			page, err := api.SearchJobsPage(t.Context(), tt.query, d.JobPageRequest{Size: 3})
			require.NoError(t, err)
			require.Equal(t, tt.keys, toolx.MapSlice(page.Items, func(item d.Job) string { return item.Key }))
			require.EqualValues(t, 3, page.RawItemCount)
			require.EqualValues(t, 3, page.NextFrom)
			require.EqualValues(t, 1, calls.Load())
		})
	}
}

// TestJobProcessScopeIncompleteRead checks missing native facts, detached visitor data,
// preserved partial results and explicit rejection of unresolved upstream routes.
func TestJobProcessScopeIncompleteRead(t *testing.T) {
	cfg := testConfig()
	cfg.App.Tenant = "tenant"
	cfg.App.CamundaVersion = toolx.V810
	id := "order"
	fake := scopedSearchPort{pages: func(query d.JobSearchQuery, visitor d.JobSearchPageVisitor) error {
		require.NotNil(t, query.CompiledScope)
		require.Equal(t, id, query.CompiledScope.DefinitionID)
		for _, page := range [][]d.Job{
			{{Key: "1", ProcessDefinitionId: &id, TenantId: "tenant"}},
			{{Key: "2", TenantId: "tenant"}},
		} {
			_, err := visitor(d.JobSearchPageStep{Page: d.JobSearchPage{Items: page}})
			if err != nil {
				return err
			}
		}
		return nil
	}}
	api := job.NewWithProcessScope(fake, nil, nil, nil, cfg)
	query := d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{
		Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{BpmnProcessId: id}},
	}}
	result, err := api.SearchJobsPages(t.Context(), query, func(step d.JobSearchPageStep) (d.JobSearchPageAction, error) {
		require.Len(t, step.Page.Items, 1)
		*step.Page.Items[0].ProcessDefinitionId = "edited by caller"
		step.Page.Items[0].Key = "edited by caller"
		return d.JobSearchPageActionContinue, nil
	})
	require.ErrorIs(t, err, d.ErrMalformedResponse)
	require.EqualValues(t, 1, result.Pages)
	require.Len(t, result.Items, 1)
	require.Equal(t, toolx.Ptr("order"), result.Items[0].ProcessDefinitionId)
	require.Equal(t, "1", result.Items[0].Key)
	require.Equal(t, "order", id)
	items, err := api.SearchJobs(t.Context(), query)
	require.ErrorIs(t, err, d.ErrMalformedResponse)
	require.Equal(t, result.Items, items.Items)
	total, err := api.SearchJobsTotal(t.Context(), query)
	require.ErrorIs(t, err, d.ErrMalformedResponse)
	require.Zero(t, total)

	for _, filter := range []d.ProcessInstanceFilter{{BpmnProcessId: "order", ProcessVersion: 1}, {State: d.StateActive}} {
		query.ProcessScope.Search.Filter = filter
		// A zero raw port makes any accidental fallback fail the test immediately.
		unsupported := job.NewWithProcessScope(nil, nil, nil, nil, cfg)
		_, err := unsupported.SearchJobs(t.Context(), query)
		require.ErrorIs(t, err, d.ErrUnsupported)
	}
}

// scopedSearchPort permits only the raw paged search needed by the test.
type scopedSearchPort struct {
	job.API
	pages func(d.JobSearchQuery, d.JobSearchPageVisitor) error
}

// SearchJobsPages forwards test-owned raw page steps into scoped traversal.
func (s scopedSearchPort) SearchJobsPages(_ context.Context, query d.JobSearchQuery, visitor d.JobSearchPageVisitor, _ ...services.CallOption) (d.JobSearchPagesResult, error) {
	return d.JobSearchPagesResult{}, s.pages(query, visitor)
}

// Any method invoked on these supplied but unused upstream ports fails the test.
type unusedDefinitionScopePort struct{ processdefinition.API }
type unusedInstanceScopePort struct{ processinstance.API }
type unusedIncidentScopePort struct{ incident.API }
