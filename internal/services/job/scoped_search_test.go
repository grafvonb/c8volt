// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package job_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/incident"
	"github.com/grafvonb/c8volt/internal/services/job"
	"github.com/grafvonb/c8volt/internal/services/job/completion"
	"github.com/grafvonb/c8volt/internal/services/processdefinition"
	"github.com/grafvonb/c8volt/internal/services/processinstance"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPurgeSkipListenersScopedRound verifies native discovery, approved tenant selection and exact
// payload-free completion through both supported adapters on test-owned HTTP endpoints.
func TestPurgeSkipListenersScopedRound(t *testing.T) {
	const root = "9007199254740992"
	const child = "9007199254740993"
	const stale = "9007199254741000"
	const target = "9007199254741001"
	for _, version := range []toolx.CamundaVersion{toolx.V89, toolx.V810} {
		for _, mode := range []string{"single owner", "multiple owners", "repeated cursor", "approved tenant"} {
			t.Run(string(version)+"/"+mode, func(t *testing.T) {
				owners := []string{root}
				targetOwner := root
				var ownerFilter any = root
				if mode == "multiple owners" {
					owners = []string{child, root, child}
					targetOwner = child
					ownerFilter = map[string]any{"$in": []any{root, child}}
				}
				tenant := "tenant"
				var opts []services.CallOption
				if mode == "approved tenant" {
					tenant = "reviewed"
					opts = append(opts, services.WithPurgeCancellationListenerTenant(tenant))
				}
				row := func(key, owner, tenant, kind, event, state string) string {
					return fmt.Sprintf(`{"jobKey":%q,"processInstanceKey":%q,"tenantId":%q,"kind":%q,"listenerEventType":%q,"state":%q}`,
						key, owner, tenant, kind, event, state)
				}
				targetRow := row(target, targetOwner, tenant, "TASK_LISTENER", "CANCELING", "CREATED")
				var calls atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					call := calls.Add(1)
					w.Header().Set("Content-Type", "application/json")
					switch call {
					case 1, 2, 3:
						assert.Equal(t, "POST /jobs/search", r.Method+" "+r.URL.Path)
						var body struct {
							Filter map[string]any
							Page   struct{ After string }
						}
						assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
						if call == 3 {
							assert.Equal(t, map[string]any{"jobKey": target}, body.Filter)
							fmt.Fprintf(w, `{"items":[%s],"page":{"totalItems":1}}`, targetRow)
							return
						}
						assert.Equal(t, map[string]any{"processInstanceKey": ownerFilter, "tenantId": tenant,
							"kind": "TASK_LISTENER", "listenerEventType": "CANCELING"}, body.Filter)
						if call == 1 {
							assert.Empty(t, body.Page.After)
							// This raw page has no matching rows but still requires continuation.
							fmt.Fprintf(w, `{"items":[%s,%s,%s],"page":{"totalItems":6,"endCursor":"next"}}`,
								row("4", root, tenant, "TASK_LISTENER", "COMPLETING", "UNKNOWN"),
								row("5", root, "foreign", "TASK_LISTENER", "CANCELING", "CREATED"),
								row("6", root, tenant, "BPMN_ELEMENT", "CANCELING", "CREATED"))
							return
						}
						assert.Equal(t, "next", body.Page.After)
						cursor := ""
						if mode == "repeated cursor" {
							cursor = `,"endCursor":"next"`
						}
						fmt.Fprintf(w, `{"items":[%s,%s,%s],"page":{"totalItems":6%s}}`,
							row("0"+stale, root, tenant, "TASK_LISTENER", "CANCELING", "CREATED"),
							row(stale, root, tenant, "TASK_LISTENER", "CANCELING", "CREATED"), targetRow, cursor)
					case 4:
						assert.Equal(t, "POST /jobs/"+target+"/completion", r.Method+" "+r.URL.Path)
						var payload map[string]any
						assert.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
						assert.Len(t, payload, 1)
						assert.Equal(t, map[string]any{}, payload["variables"])
						w.WriteHeader(http.StatusNoContent)
					default:
						t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
						http.Error(w, "unexpected request", http.StatusInternalServerError)
					}
				}))
				defer server.Close()
				cfg := testConfig()
				cfg.App.CamundaVersion = version
				cfg.App.Tenant = "tenant"
				cfg.APIs.Camunda.BaseURL = server.URL
				raw, err := job.New(cfg, server.Client(), nil)
				require.NoError(t, err)
				api := job.NewWithProcessScope(raw, nil, nil, nil, cfg)
				batch, err := api.PrepareJobCompletionBatch(t.Context(), d.CompletionRequest{Selection: d.CompletionSelection{
					Mode: d.CompletionSelectionSearch, InputForm: d.CompletionInputFilters, BatchSize: 3,
					ProcessScope: &d.ProcessScopeRequest{Keys: owners},
					Filter:       d.CompletionFilter{Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"},
				}}, opts...)
				require.EqualValues(t, 2, calls.Load())
				if mode == "repeated cursor" {
					require.ErrorIs(t, err, d.ErrMalformedResponse)
					_, subset, narrowErr := completion.NarrowCancellationListenerBatch(batch, owners, tenant, nil)
					require.ErrorIs(t, narrowErr, d.ErrValidation)
					_, executeErr := api.ExecuteJobCompletionBatch(t.Context(), subset, 1)
					require.ErrorIs(t, executeErr, d.ErrValidation)
					require.EqualValues(t, 2, calls.Load())
					return
				}
				require.NoError(t, err)
				pending, subset, err := completion.NarrowCancellationListenerBatch(batch, owners, tenant, func(key string) bool { return key == stale })
				require.NoError(t, err)
				require.Equal(t, []string{stale, target}, toolx.MapSlice(pending, func(c d.CompletionCandidate) string { return c.Key }))
				report, err := api.ExecuteJobCompletionBatch(t.Context(), subset, 1, opts...)
				require.NoError(t, err)
				require.Len(t, report.Outcomes, 1)
				require.Equal(t, target, report.Outcomes[0].Candidate.Key)
				require.Equal(t, targetOwner, report.Outcomes[0].Candidate.ProcessInstanceKey)
				require.Equal(t, d.CompletionSubmissionAccepted, report.Outcomes[0].Submission.Status)
				require.EqualValues(t, 4, calls.Load())
			})
		}
	}
}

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

// TestJobProcessScopeCompletionNative proves preparation and execution use only job endpoints.
func TestJobProcessScopeCompletionNative(t *testing.T) {
	for _, version := range []toolx.CamundaVersion{toolx.V88, toolx.V89, toolx.V810} {
		t.Run(string(version), func(t *testing.T) {
			var calls atomic.Int32
			row := `{"jobKey":"1","processDefinitionId":"order","processDefinitionKey":"2","processInstanceKey":"3","state":"CREATED"}`
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "POST /jobs/search":
					var body struct{ Filter map[string]any }
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Errorf("decode job search: %v", err)
					}
					if calls.Load() == 1 && body.Filter["processDefinitionId"] != "order" ||
						calls.Load() != 1 && body.Filter["jobKey"] != "1" {
						t.Errorf("wrong job filter: %v", body.Filter)
					}
					observed := row
					if calls.Load() == 2 {
						observed = strings.Replace(row, `"order"`, `"drifted"`, 1)
					}
					_, _ = w.Write([]byte(`{"items":[` + observed + `],"page":{"totalItems":1}}`))
				case "POST /jobs/1/completion":
					w.WriteHeader(http.StatusNoContent)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					http.Error(w, "unexpected request", 500)
				}
			}))
			defer server.Close()
			cfg := testConfig()
			cfg.App.CamundaVersion = version
			cfg.APIs.Camunda.BaseURL = server.URL
			raw, err := job.New(cfg, server.Client(), nil)
			require.NoError(t, err)
			api := job.NewWithProcessScope(raw, nil, nil, nil, cfg)
			filter := &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{BpmnProcessId: "order"}}
			request := d.CompletionRequest{Selection: d.CompletionSelection{
				Mode: d.CompletionSelectionSearch, InputForm: d.CompletionInputFilters,
				ProcessScope: &d.ProcessScopeRequest{Search: filter},
			}}
			_, err = raw.PrepareJobCompletionBatch(t.Context(), request)
			require.ErrorIs(t, err, d.ErrValidation)
			require.Zero(t, calls.Load())
			batch, err := api.PrepareJobCompletionBatch(t.Context(), request)
			require.NoError(t, err)
			require.Len(t, batch.Candidates, 1)
			require.EqualValues(t, 1, calls.Load())
			filter.Filter.BpmnProcessId = "changed"
			edited := batch
			edited.Selection.ProcessScope = nil
			_, err = api.ExecuteJobCompletionBatch(t.Context(), edited, 1)
			require.ErrorIs(t, err, d.ErrValidation)
			require.EqualValues(t, 1, calls.Load())
			report, err := api.ExecuteJobCompletionBatch(t.Context(), batch, 1)
			require.ErrorIs(t, err, d.ErrPrecondition)
			require.Equal(t, d.CompletionOutcomeScopeChanged, report.Outcomes[0].Reason)
			require.EqualValues(t, 2, calls.Load())
			report, err = api.ExecuteJobCompletionBatch(t.Context(), batch, 1)
			require.NoError(t, err)
			require.Equal(t, 1, report.Counts.Accepted)
			require.EqualValues(t, 4, calls.Load())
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
// preserved partial results and explicit rejection of missing upstream dependencies.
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

// TestJobProcessScopeWireTotals exercises the generated decoders across all
// adapters, including a capped terminal page that only works with a known total.
func TestJobProcessScopeWireTotals(t *testing.T) {
	const empty = `{"items":[],"page":{"totalItems":0}}`
	const match = `{"items":[{"jobKey":"1","processDefinitionId":"order"}],"page":{"totalItems":0,"hasMoreTotalItems":true,"endCursor":"more"}}`
	for _, version := range []toolx.CamundaVersion{toolx.V88, toolx.V89, toolx.V810} {
		t.Run(string(version), func(t *testing.T) {
			for _, tt := range []struct {
				name, response string
				late, invalid  bool
			}{
				{name: "explicit zero", response: empty},
				{name: "explicit capped zero after a match", late: true, response: `{"items":[],"page":{"totalItems":0,"hasMoreTotalItems":true}}`},
				{name: "missing page", response: `{"items":[]}`, invalid: true},
				{name: "null page", response: `{"items":[],"page":null}`, invalid: true},
				{name: "missing total", response: `{"items":[],"page":{}}`, invalid: true},
				{name: "null total", response: `{"items":[],"page":{"totalItems":null}}`, invalid: true},
				{name: "later missing page", late: true, response: `{"items":[]}`, invalid: true},
				{name: "later null page", late: true, response: `{"items":[],"page":null}`, invalid: true},
				{name: "later null total", late: true, response: `{"items":[],"page":{"totalItems":null}}`, invalid: true},
				{name: "later capped page without total", late: true, response: `{"items":[],"page":{"hasMoreTotalItems":true}}`, invalid: true},
			} {
				t.Run(tt.name, func(t *testing.T) {
					var calls atomic.Int32
					server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.Method != http.MethodPost || r.URL.Path != "/jobs/search" {
							t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
							http.Error(w, "unexpected endpoint", http.StatusBadRequest)
							return
						}
						w.Header().Set("Content-Type", "application/json")
						if calls.Add(1) == 1 && tt.late {
							fmt.Fprint(w, match)
							return
						}
						fmt.Fprint(w, tt.response)
					}))
					t.Cleanup(server.Close)
					cfg := testConfig()
					cfg.App.CamundaVersion = version
					cfg.APIs.Camunda.BaseURL = server.URL
					raw, err := job.New(cfg, server.Client(), nil)
					require.NoError(t, err)
					api := job.NewWithProcessScope(raw, nil, nil, nil, cfg)
					query := d.JobSearchQuery{ProcessScope: &d.ProcessScopeRequest{
						Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{BpmnProcessId: "order"}},
					}}
					result, err := api.SearchJobs(t.Context(), query)
					if tt.invalid {
						require.ErrorIs(t, err, d.ErrMalformedResponse)
					} else {
						require.NoError(t, err)
					}
					if tt.late {
						require.Len(t, result.Items, 1)
						require.Equal(t, "1", result.Items[0].Key)
						require.EqualValues(t, 2, calls.Load())
					} else {
						require.Empty(t, result.Items)
						require.EqualValues(t, 1, calls.Load())
						if tt.invalid {
							legacy, err := api.SearchJobs(t.Context(), d.JobSearchQuery{})
							require.NoError(t, err)
							require.Empty(t, legacy.Items)
						}
					}
				})
			}
		})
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

// TestJobProcessScopeEmptyUpstreamSearch requires authoritative empty discovery before skipping every job read.
func TestJobProcessScopeEmptyUpstreamSearch(t *testing.T) {
	for _, version := range []toolx.CamundaVersion{toolx.V88, toolx.V89, toolx.V810} {
		for _, route := range []string{"instance", "definition"} {
			t.Run(string(version)+"/"+route, func(t *testing.T) {
				var calls atomic.Int32
				cfg := testConfig()
				cfg.App.Tenant = "tenant"
				cfg.App.CamundaVersion = version
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					call := calls.Add(1)
					want := "/process-instances/search"
					if route == "definition" {
						want = "/process-definitions/search"
					}
					if !assert.Equal(t, want, r.URL.Path) || !assert.Equal(t, http.MethodPost, r.Method) {
						http.Error(w, "unexpected endpoint", 500)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					if call == 5 {
						fmt.Fprint(w, `{"items":[],"page":{}}`)
						return
					}
					fmt.Fprint(w, `{"items":[],"page":{"totalItems":0}}`)
				}))
				defer server.Close()
				cfg.APIs.Camunda.BaseURL = server.URL
				definitions, err := processdefinition.New(cfg, server.Client(), nil)
				require.NoError(t, err)
				instances, err := processinstance.New(cfg, server.Client(), nil)
				require.NoError(t, err)
				api := job.NewWithProcessScope(nil, definitions, instances, nil, cfg)
				filter := d.ProcessInstanceFilter{State: d.StateActive}
				if route == "definition" {
					filter = d.ProcessInstanceFilter{BpmnProcessId: "order", ProcessVersionTag: "live"}
				}
				query := d.JobSearchQuery{Limit: 7, ProcessScope: &d.ProcessScopeRequest{Search: &d.ProcessScopeSearch{Filter: filter}}}
				result, err := api.SearchJobs(t.Context(), query)
				require.NoError(t, err)
				require.Equal(t, []d.Job{}, result.Items)
				require.EqualValues(t, 7, result.Limit)
				pages, err := api.SearchJobsPages(t.Context(), query, func(d.JobSearchPageStep) (d.JobSearchPageAction, error) {
					t.Fatal("empty upstream scope must not invent a job page")
					return d.JobSearchPageActionStop, nil
				})
				require.NoError(t, err)
				require.Equal(t, []d.Job{}, pages.Items)
				require.Zero(t, pages.Pages)
				request := d.JobPageRequest{From: 3, Size: 2, After: "caller"}
				page, err := api.SearchJobsPage(t.Context(), query, request)
				require.NoError(t, err)
				require.Equal(t, request, page.Request)
				require.Equal(t, d.ProcessInstanceOverflowStateNoMore, page.OverflowState)
				require.Zero(t, page.RawItemCount)
				count, err := api.SearchJobsTotal(t.Context(), query)
				require.NoError(t, err)
				require.Zero(t, count)
				require.EqualValues(t, 4, calls.Load())

				result, err = api.SearchJobs(t.Context(), query)
				require.ErrorIs(t, err, d.ErrMalformedResponse)
				require.Empty(t, result.Items)
				require.EqualValues(t, 5, calls.Load())
			})
		}
	}
}

// TestJobProcessScopeDefinitionDiscovery exhausts version/tag pages before issuing a native key-set query.
func TestJobProcessScopeDefinitionDiscovery(t *testing.T) {
	for _, version := range []toolx.CamundaVersion{toolx.V88, toolx.V89, toolx.V810} {
		t.Run(string(version), func(t *testing.T) {
			var definitionCalls, jobCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("unexpected method %s", r.Method)
					http.Error(w, "unexpected method", 500)
					return
				}
				var body struct {
					Filter map[string]any
					Page   struct {
						Limit int32
						After string
					}
				}
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
					http.Error(w, "bad request", 400)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/process-definitions/search":
					definitionCalls.Add(1)
					assert.Equal(t, map[string]any{
						"processDefinitionId": "order", "version": float64(3), "versionTag": "stable", "tenantId": "tenant",
					}, body.Filter)
					assert.EqualValues(t, processdefinition.MaxResultSize, body.Page.Limit)
					switch body.Page.After {
					case "":
						fmt.Fprint(w, `{"items":[
							{"processDefinitionKey":"10","processDefinitionId":"order","version":3,"versionTag":"stable","tenantId":"tenant"},
							{"processDefinitionKey":"20","processDefinitionId":"order","version":4,"versionTag":"stable","tenantId":"tenant"},
							{"processDefinitionKey":"30","processDefinitionId":"order","version":3,"versionTag":"old","tenantId":"tenant"},
							{"processDefinitionKey":"40","processDefinitionId":"other","version":3,"versionTag":"stable","tenantId":"tenant"},
							{"processDefinitionKey":"50","processDefinitionId":"order","version":3,"versionTag":"stable","tenantId":"outside"}
						],"page":{"totalItems":6,"endCursor":"definitions-a"}}`)
					case "definitions-a":
						fmt.Fprint(w, `{"items":[],"page":{"totalItems":6,"endCursor":"definitions-b"}}`)
					case "definitions-b":
						fmt.Fprint(w, `{"items":[
							{"processDefinitionKey":"10","processDefinitionId":"order","version":3,"versionTag":"stable","tenantId":"tenant"},
							{"processDefinitionKey":"2","processDefinitionId":"order","version":3,"versionTag":"stable","tenantId":"tenant"}
						],"page":{"totalItems":6}}`)
					default:
						t.Errorf("unexpected definition cursor %q", body.Page.After)
						http.Error(w, "unexpected cursor", 500)
					}
				case "/jobs/search":
					assert.Equal(t, jobCalls.Add(1)*3, definitionCalls.Load())
					assert.Equal(t, map[string]any{
						"processDefinitionId": "order", "processDefinitionKey": map[string]any{"$in": []any{"2", "10"}},
						"type": "work", "tenantId": "tenant",
					}, body.Filter)
					fmt.Fprint(w, `{"items":[
						{"jobKey":"1","processDefinitionId":"order","processDefinitionKey":"20","type":"work","tenantId":"tenant"},
						{"jobKey":"2","processDefinitionId":"order","processDefinitionKey":"2","type":"work","tenantId":"tenant"},
						{"jobKey":"3","processDefinitionId":"other","processDefinitionKey":"10","type":"work","tenantId":"tenant"},
						{"jobKey":"4","processDefinitionId":"order","processDefinitionKey":"10","type":"work","tenantId":"tenant"}
					],"page":{"totalItems":4}}`)
				default:
					t.Errorf("unexpected endpoint %s", r.URL.Path)
					http.Error(w, "unexpected endpoint", 500)
				}
			}))
			defer server.Close()
			cfg := testConfig()
			cfg.App.Tenant = "tenant"
			cfg.App.CamundaVersion = version
			cfg.APIs.Camunda.BaseURL = server.URL
			raw, err := job.New(cfg, server.Client(), nil)
			require.NoError(t, err)
			definitions, err := processdefinition.New(cfg, server.Client(), nil)
			require.NoError(t, err)
			api := job.NewWithProcessScope(raw, definitions, unusedInstanceScopePort{}, unusedIncidentScopePort{}, cfg)
			query := d.JobSearchQuery{Type: "work", BatchSize: 4, Limit: 1, ProcessScope: &d.ProcessScopeRequest{
				Search: &d.ProcessScopeSearch{Filter: d.ProcessInstanceFilter{
					BpmnProcessId: "order", ProcessVersion: 3, ProcessVersionTag: "stable", State: d.StateAll,
				}},
			}}
			result, err := api.SearchJobs(t.Context(), query, services.WithIgnoreTenant(), services.WithStat())
			require.NoError(t, err)
			require.Equal(t, []string{"2"}, toolx.MapSlice(result.Items, func(item d.Job) string { return item.Key }))
			total, err := api.SearchJobsTotal(t.Context(), query)
			require.NoError(t, err)
			require.EqualValues(t, 2, total)
			require.EqualValues(t, 6, definitionCalls.Load())
			require.EqualValues(t, 2, jobCalls.Load())
		})
	}
}

// TestJobProcessScopeInstanceDiscovery preserves every native instance predicate,
// traverses sparse and duplicate pages, then intersects only the retained instance keys.
func TestJobProcessScopeInstanceDiscovery(t *testing.T) {
	for _, version := range []toolx.CamundaVersion{toolx.V88, toolx.V89, toolx.V810} {
		t.Run(string(version), func(t *testing.T) {
			var instanceCalls, jobCalls atomic.Int32
			const date = "2026-01-02T00:00:00Z"
			filter := d.ProcessInstanceFilter{
				BpmnProcessId: "order", ProcessVersion: 3, ProcessVersionTag: "stable", State: d.StateActive,
				ParentKey: "11", StartDateAfter: date, EndDateBefore: date, HasIncident: toolx.Ptr(true),
				VariableFilters: d.ProcessInstanceVariableFilterSet{Clauses: []d.ProcessInstanceVariableFilterClause{
					{Name: "payment", Operator: d.ProcessInstanceVariableFilterOperatorLike, Value: "due*"},
				}},
			}
			if version == toolx.V810 {
				filter.BusinessId = toolx.Ptr(" literal,.* ")
				filter.State = d.StateSuspended
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("unexpected method %s", r.Method)
					http.Error(w, "unexpected method", 500)
					return
				}
				var body struct {
					Filter map[string]any
					Page   struct {
						Limit int32
						After string
					}
				}
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
					http.Error(w, "bad request", 400)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/process-instances/search":
					instanceCalls.Add(1)
					assert.EqualValues(t, 1000, body.Page.Limit)
					want := map[string]any{
						"processDefinitionId": "order", "processDefinitionVersion": float64(3), "processDefinitionVersionTag": "stable",
						"tenantId": "tenant", "state": string(filter.State), "parentProcessInstanceKey": "11", "hasIncident": true,
						"startDate": map[string]any{"$gte": date}, "endDate": map[string]any{"$lte": date, "$exists": true},
						"variables": []any{map[string]any{"name": "payment", "value": map[string]any{"$like": "due*"}}},
					}
					if filter.BusinessId != nil {
						want["businessId"] = *filter.BusinessId
					}
					assert.Equal(t, want, body.Filter)
					switch body.Page.After {
					case "":
						fmt.Fprint(w, `{"items":[
							{"processInstanceKey":"10","parentProcessInstanceKey":"11","tenantId":"tenant","hasIncident":true},
							{"processInstanceKey":"12","tenantId":"tenant","hasIncident":true},
							{"processInstanceKey":"20","parentProcessInstanceKey":"11","tenantId":"outside","hasIncident":true}
						],"page":{"totalItems":4,"endCursor":"instances-a"}}`)
					case "instances-a":
						fmt.Fprint(w, `{"items":[],"page":{"totalItems":4,"endCursor":"instances-b"}}`)
					case "instances-b":
						fmt.Fprint(w, `{"items":[
							{"processInstanceKey":"10","parentProcessInstanceKey":"11","tenantId":"tenant","hasIncident":true},
							{"processInstanceKey":"2","parentProcessInstanceKey":"11","tenantId":"tenant","hasIncident":true}
						],"page":{"totalItems":4}}`)
					default:
						t.Errorf("unexpected instance cursor %q", body.Page.After)
						http.Error(w, "unexpected cursor", 500)
					}
				case "/jobs/search":
					jobCalls.Add(1)
					assert.EqualValues(t, 3, instanceCalls.Load())
					assert.Equal(t, map[string]any{
						"processDefinitionId": "order", "processInstanceKey": map[string]any{"$in": []any{"2", "10"}},
						"type": "work", "tenantId": "tenant",
					}, body.Filter)
					fmt.Fprint(w, `{"items":[
						{"jobKey":"1","processDefinitionId":"order","processInstanceKey":"20","type":"work","tenantId":"tenant"},
						{"jobKey":"2","processDefinitionId":"order","processInstanceKey":"2","type":"work","tenantId":"tenant"},
						{"jobKey":"3","processDefinitionId":"other","processInstanceKey":"10","type":"work","tenantId":"tenant"},
						{"jobKey":"4","processDefinitionId":"order","processInstanceKey":"10","type":"work","tenantId":"tenant"}
					],"page":{"totalItems":4}}`)
				default:
					t.Errorf("unexpected endpoint %s", r.URL.Path)
					http.Error(w, "unexpected endpoint", 500)
				}
			}))
			defer server.Close()
			cfg := testConfig()
			cfg.App.Tenant = "tenant"
			cfg.App.CamundaVersion = version
			cfg.APIs.Camunda.BaseURL = server.URL
			raw, err := job.New(cfg, server.Client(), nil)
			require.NoError(t, err)
			instances, err := processinstance.New(cfg, server.Client(), nil)
			require.NoError(t, err)
			api := job.NewWithProcessScope(raw, unusedDefinitionScopePort{}, instances, unusedIncidentScopePort{}, cfg)
			result, err := api.SearchJobs(t.Context(), d.JobSearchQuery{Type: "work", BatchSize: 4, ProcessScope: &d.ProcessScopeRequest{
				Search: &d.ProcessScopeSearch{Filter: filter, LocalFilters: d.ProcessInstanceSearchLocalFilters{ChildrenOnly: true, IncidentsOnly: true}},
			}}, services.WithIgnoreTenant())
			require.NoError(t, err)
			require.Equal(t, []string{"2", "4"}, toolx.MapSlice(result.Items, func(item d.Job) string { return item.Key }))
			require.EqualValues(t, 3, instanceCalls.Load())
			require.EqualValues(t, 1, jobCalls.Load())
		})
	}
}
