// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package v88_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/grafvonb/c8volt/config"
	camundav88 "github.com/grafvonb/c8volt/internal/clients/camunda/v88/camunda"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	v88 "github.com/grafvonb/c8volt/internal/services/incident/v88"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/require"
)

type mockIncidentClient struct {
	getIncident                    func(context.Context, camundav88.IncidentKey, ...camundav88.RequestEditorFn) (*camundav88.GetIncidentResponse, error)
	resolveIncident                func(context.Context, camundav88.IncidentKey, camundav88.ResolveIncidentJSONRequestBody, ...camundav88.RequestEditorFn) (*camundav88.ResolveIncidentResponse, error)
	searchIncidents                func(context.Context, camundav88.SearchIncidentsJSONRequestBody, ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error)
	searchProcessInstanceIncidents func(context.Context, string, camundav88.SearchProcessInstanceIncidentsJSONRequestBody, ...camundav88.RequestEditorFn) (*camundav88.SearchProcessInstanceIncidentsResponse, error)
}

func (m mockIncidentClient) GetIncidentWithResponse(ctx context.Context, key camundav88.IncidentKey, reqEditors ...camundav88.RequestEditorFn) (*camundav88.GetIncidentResponse, error) {
	return m.getIncident(ctx, key, reqEditors...)
}

func (m mockIncidentClient) ResolveIncidentWithResponse(ctx context.Context, key camundav88.IncidentKey, body camundav88.ResolveIncidentJSONRequestBody, reqEditors ...camundav88.RequestEditorFn) (*camundav88.ResolveIncidentResponse, error) {
	return m.resolveIncident(ctx, key, body, reqEditors...)
}

func (m mockIncidentClient) SearchIncidentsWithResponse(ctx context.Context, body camundav88.SearchIncidentsJSONRequestBody, reqEditors ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error) {
	return m.searchIncidents(ctx, body, reqEditors...)
}

func (m mockIncidentClient) SearchProcessInstanceIncidentsWithResponse(ctx context.Context, key string, body camundav88.SearchProcessInstanceIncidentsJSONRequestBody, reqEditors ...camundav88.RequestEditorFn) (*camundav88.SearchProcessInstanceIncidentsResponse, error) {
	return m.searchProcessInstanceIncidents(ctx, key, body, reqEditors...)
}

func TestResolveIncidentMapsAcceptedResponse(t *testing.T) {
	t.Parallel()

	svc := newTestService(t, mockIncidentClient{
		resolveIncident: func(_ context.Context, key camundav88.IncidentKey, body camundav88.ResolveIncidentJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.ResolveIncidentResponse, error) {
			require.Equal(t, "2251799813685249", key)
			require.Nil(t, body.OperationReference)
			return &camundav88.ResolveIncidentResponse{HTTPResponse: testHTTPResponse(http.StatusNoContent), Body: nil}, nil
		},
	})

	got, err := svc.ResolveIncident(context.Background(), "2251799813685249")

	require.NoError(t, err)
	require.Equal(t, d.IncidentResolutionResponse{
		Key:        "2251799813685249",
		Ok:         true,
		StatusCode: http.StatusNoContent,
		Status:     "204 No Content",
	}, got)
}

func TestGetIncidentMapsDetail(t *testing.T) {
	t.Parallel()

	svc := newTestService(t, mockIncidentClient{
		getIncident: func(_ context.Context, key camundav88.IncidentKey, _ ...camundav88.RequestEditorFn) (*camundav88.GetIncidentResponse, error) {
			require.Equal(t, "2251799813685249", key)
			jobKey := "2251799813685251"
			return &camundav88.GetIncidentResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200: &camundav88.IncidentResult{
					IncidentKey:          new("2251799813685249"),
					ProcessInstanceKey:   new("2251799813685250"),
					TenantId:             new("tenant-a"),
					State:                new(camundav88.IncidentResultStateACTIVE),
					ErrorType:            new(camundav88.IncidentResultErrorTypeJOBNORETRIES),
					ErrorMessage:         new("no retries left"),
					ElementId:            new("task-a"),
					ElementInstanceKey:   new("2251799813685252"),
					JobKey:               &jobKey,
					ProcessDefinitionKey: new("2251799813685253"),
					ProcessDefinitionId:  new("order-process"),
				},
			}, nil
		},
	})

	got, err := svc.GetIncident(context.Background(), "2251799813685249")

	require.NoError(t, err)
	require.Equal(t, d.ProcessInstanceIncidentDetail{
		IncidentKey:          "2251799813685249",
		ProcessInstanceKey:   "2251799813685250",
		TenantId:             "tenant-a",
		State:                "ACTIVE",
		ErrorType:            "JOB_NO_RETRIES",
		ErrorMessage:         "no retries left",
		ElementId:            "task-a",
		ElementInstanceKey:   "2251799813685252",
		JobKey:               "2251799813685251",
		ProcessDefinitionKey: "2251799813685253",
		ProcessDefinitionId:  "order-process",
	}, got)
}

func TestSearchIncidentsPageKeepsAdapterBoundaryElementFields(t *testing.T) {
	t.Parallel()

	svc := newTestService(t, mockIncidentClient{
		searchIncidents: func(_ context.Context, body camundav88.SearchIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error) {
			requireIncidentRequestOmitsFilter(t, body)
			return &camundav88.SearchIncidentsResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200: &camundav88.IncidentSearchQueryResult{
					Items: new([]camundav88.IncidentResult{{
						IncidentKey:        new("2251799813685249"),
						ProcessInstanceKey: new("2251799813685250"),
						State:              new(camundav88.IncidentResultStateACTIVE),
						ElementId:          new("task-a"),
						ElementInstanceKey: new("2251799813685252"),
					}}),
					Page: camundav88.SearchQueryPageResponse{TotalItems: 1},
				},
			}, nil
		},
	})

	got, err := svc.SearchIncidentsPage(context.Background(), d.IncidentFilter{}, d.IncidentPageRequest{Size: 10})

	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	require.Equal(t, "task-a", got.Items[0].ElementId)
	require.Equal(t, "2251799813685252", got.Items[0].ElementInstanceKey)
}

func TestWaitForIncidentResolvedPollsUntilNotFound(t *testing.T) {
	t.Parallel()

	attempts := 0
	svc := newTestService(t, mockIncidentClient{
		getIncident: func(_ context.Context, key camundav88.IncidentKey, _ ...camundav88.RequestEditorFn) (*camundav88.GetIncidentResponse, error) {
			attempts++
			if attempts == 1 {
				return &camundav88.GetIncidentResponse{
					HTTPResponse: testHTTPResponse(http.StatusOK),
					JSON200:      &camundav88.IncidentResult{IncidentKey: new(key), State: new(camundav88.IncidentResultStateACTIVE)},
				}, nil
			}
			return &camundav88.GetIncidentResponse{HTTPResponse: testHTTPResponse(http.StatusNotFound), Body: []byte(`{"message":"not found"}`)}, nil
		},
	})

	got, err := svc.WaitForIncidentResolved(context.Background(), "2251799813685249")

	require.NoError(t, err)
	require.True(t, got.Ok)
	require.Equal(t, "2251799813685249", got.Key)
	require.Equal(t, 2, attempts)
}

// TestWaitForProcessInstanceIncidentsResolvedPollsInitialSetOnly waits only for incidents selected at the start.
func TestWaitForProcessInstanceIncidentsResolvedPollsInitialSetOnly(t *testing.T) {
	t.Parallel()

	attempts := 0
	svc := newTestService(t, mockIncidentClient{
		searchProcessInstanceIncidents: func(_ context.Context, key string, body camundav88.SearchProcessInstanceIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchProcessInstanceIncidentsResponse, error) {
			require.Equal(t, "2251799813685250", key)
			requireIncidentRequestOmitsFilter(t, body)
			require.NotNil(t, body.Page)
			attempts++
			items := []camundav88.IncidentResult{
				{IncidentKey: new("other"), ProcessInstanceKey: new("2251799813685250"), State: new(camundav88.IncidentResultStateACTIVE)},
				{IncidentKey: new("resolved-target"), ProcessInstanceKey: new("2251799813685250"), State: new(camundav88.IncidentResultStateRESOLVED)},
			}
			if attempts == 1 {
				items = append(items, camundav88.IncidentResult{IncidentKey: new("2251799813685249"), ProcessInstanceKey: new("2251799813685250"), State: new(camundav88.IncidentResultStateACTIVE)})
			}
			return &camundav88.SearchProcessInstanceIncidentsResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200:      &camundav88.IncidentSearchQueryResult{Items: new(items), Page: camundav88.SearchQueryPageResponse{TotalItems: int64(len(items))}},
			}, nil
		},
	})

	got, err := svc.WaitForProcessInstanceIncidentsResolved(context.Background(), "2251799813685250", []string{"2251799813685249"})

	require.NoError(t, err)
	require.True(t, got.Ok)
	require.Equal(t, "2251799813685250", got.Key)
	require.Equal(t, 2, attempts)
}

// TestSearchProcessInstanceIncidentsUsesRequestedStateScope filters direct ownership and requested states locally.
func TestSearchProcessInstanceIncidentsUsesRequestedStateScope(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		option   services.CallOption
		wantKeys []string
	}{
		{name: "default active", wantKeys: []string{"active"}},
		{name: "pending", option: services.WithIncidentState("pending"), wantKeys: []string{"pending"}},
		{name: "resolved", option: services.WithIncidentState("resolved"), wantKeys: []string{"resolved"}},
		{name: "resolved uppercase", option: services.WithIncidentState("RESOLVED"), wantKeys: []string{"resolved"}},
		{name: "migrated", option: services.WithIncidentState("migrated"), wantKeys: []string{"migrated"}},
		{name: "unknown", option: services.WithIncidentState("unknown"), wantKeys: []string{"unknown"}},
		{name: "all", option: services.WithIncidentState("all"), wantKeys: []string{"active", "pending", "resolved", "migrated", "unknown"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc := newTestService(t, mockIncidentClient{
				searchProcessInstanceIncidents: func(_ context.Context, key string, body camundav88.SearchProcessInstanceIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchProcessInstanceIncidentsResponse, error) {
					require.Equal(t, "2251799813685250", key)
					requireIncidentRequestOmitsFilter(t, body)
					require.NotNil(t, body.Page)
					return &camundav88.SearchProcessInstanceIncidentsResponse{
						HTTPResponse: testHTTPResponse(http.StatusOK),
						JSON200: &camundav88.IncidentSearchQueryResult{Page: camundav88.SearchQueryPageResponse{TotalItems: 6}, Items: new([]camundav88.IncidentResult{
							{IncidentKey: new("active"), ProcessInstanceKey: new("2251799813685250"), State: new(camundav88.IncidentResultStateACTIVE)},
							{IncidentKey: new("pending"), ProcessInstanceKey: new("2251799813685250"), State: new(camundav88.IncidentResultStatePENDING)},
							{IncidentKey: new("resolved"), ProcessInstanceKey: new("2251799813685250"), State: new(camundav88.IncidentResultStateRESOLVED)},
							{IncidentKey: new("migrated"), ProcessInstanceKey: new("2251799813685250"), State: new(camundav88.IncidentResultStateMIGRATED)},
							{IncidentKey: new("unknown"), ProcessInstanceKey: new("2251799813685250"), State: new(camundav88.IncidentResultState("UNKNOWN"))},
							{IncidentKey: new("child-active"), ProcessInstanceKey: new("child"), State: new(camundav88.IncidentResultStateACTIVE)},
						})},
					}, nil
				},
			})

			opts := []services.CallOption{}
			if tt.option != nil {
				opts = append(opts, tt.option)
			}
			got, err := svc.SearchProcessInstanceIncidents(context.Background(), "2251799813685250", opts...)

			require.NoError(t, err)
			require.Equal(t, tt.wantKeys, incidentDetailKeys(got))
		})
	}
}

func TestSearchProcessInstanceIncidentsPaginatesBeforeLocalFiltering(t *testing.T) {
	t.Parallel()

	var fromValues []int32
	svc := newTestService(t, mockIncidentClient{
		searchProcessInstanceIncidents: func(_ context.Context, key string, body camundav88.SearchProcessInstanceIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchProcessInstanceIncidentsResponse, error) {
			require.Equal(t, "2251799813685250", key)
			requireIncidentRequestOmitsFilter(t, body)
			require.NotNil(t, body.Page)
			page, err := body.Page.AsOffsetPagination()
			require.NoError(t, err)
			require.NotNil(t, page.From)
			fromValues = append(fromValues, *page.From)

			items := []camundav88.IncidentResult{{IncidentKey: new("skip-first-page"), ProcessInstanceKey: new("2251799813685250"), State: new(camundav88.IncidentResultStateACTIVE), ErrorType: new(camundav88.IncidentResultErrorTypeJOBNORETRIES), ErrorMessage: new("no retries left")}}
			pageResp := camundav88.SearchQueryPageResponse{TotalItems: 2}
			if *page.From > 0 {
				items = []camundav88.IncidentResult{{IncidentKey: new("match-second-page"), ProcessInstanceKey: new("2251799813685250"), State: new(camundav88.IncidentResultStateACTIVE), ErrorType: new(camundav88.IncidentResultErrorTypeIOMAPPINGERROR), ErrorMessage: new("Intentional mapping failure")}}
			}
			return &camundav88.SearchProcessInstanceIncidentsResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200:      &camundav88.IncidentSearchQueryResult{Items: new(items), Page: pageResp},
			}, nil
		},
	})

	got, err := svc.SearchProcessInstanceIncidents(context.Background(), "2251799813685250",
		services.WithIncidentErrorType("io_mapping_error"),
		services.WithIncidentErrorMessage("intentional"),
	)

	require.NoError(t, err)
	require.Equal(t, []int32{0, 1}, fromValues)
	require.Equal(t, []string{"match-second-page"}, incidentDetailKeys(got))
}

func TestSearchIncidentsPageUsesTopLevelEndpointAndLocalCompatibilityFilters(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, 5, 9, 10, 0, 0, 0, time.UTC)
	svc := newTestService(t, mockIncidentClient{
		searchIncidents: func(_ context.Context, body camundav88.SearchIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error) {
			requireIncidentRequestOmitsFilter(t, body)
			require.NotNil(t, body.Page)
			page, err := body.Page.AsOffsetPagination()
			require.NoError(t, err)
			require.NotNil(t, page.From)
			require.EqualValues(t, 25, *page.From)
			require.NotNil(t, page.Limit)
			require.EqualValues(t, 10, *page.Limit)

			return &camundav88.SearchIncidentsResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200: &camundav88.IncidentSearchQueryResult{
					Items: new([]camundav88.IncidentResult{
						{IncidentKey: new("skip-state"), ProcessInstanceKey: new("pi-a"), State: new(camundav88.IncidentResultStateACTIVE), ErrorType: new(camundav88.IncidentResultErrorTypeIOMAPPINGERROR), ErrorMessage: new("intentional"), ElementId: new("task-a"), ElementInstanceKey: new("fni-a"), CreationTime: new(createdAt), ProcessDefinitionKey: new("pd-key"), ProcessDefinitionId: new("pd-id")},
						{IncidentKey: new("match"), ProcessInstanceKey: new("pi-a"), State: new(camundav88.IncidentResultStateRESOLVED), ErrorType: new(camundav88.IncidentResultErrorTypeIOMAPPINGERROR), ErrorMessage: new("Intentional failure"), ElementId: new("task-a"), ElementInstanceKey: new("fni-a"), CreationTime: new(createdAt), ProcessDefinitionKey: new("pd-key"), ProcessDefinitionId: new("pd-id")},
						{IncidentKey: new("skip-key"), ProcessInstanceKey: new("pi-a"), State: new(camundav88.IncidentResultStateRESOLVED), ErrorType: new(camundav88.IncidentResultErrorTypeIOMAPPINGERROR), ErrorMessage: new("Intentional failure"), ElementId: new("task-a"), ElementInstanceKey: new("fni-a"), CreationTime: new(createdAt), ProcessDefinitionKey: new("pd-key"), ProcessDefinitionId: new("pd-id")},
					}),
					Page: camundav88.SearchQueryPageResponse{TotalItems: 3},
				},
			}, nil
		},
	})

	got, err := svc.SearchIncidentsPage(context.Background(), d.IncidentFilter{
		Keys:                 []string{"match"},
		State:                "resolved",
		ErrorType:            "io_mapping_error",
		ErrorMessage:         "intentional",
		ProcessInstanceKey:   "pi-a",
		ProcessDefinitionKey: "pd-key",
		ProcessDefinitionId:  "pd-id",
		ElementId:            "task-a",
		ElementInstanceKey:   "fni-a",
		CreationTimeAfter:    "2026-05-09T09:00:00Z",
		CreationTimeBefore:   "2026-05-09T11:00:00Z",
	}, d.IncidentPageRequest{From: 25, Size: 10})

	require.NoError(t, err)
	require.Equal(t, d.IncidentPageRequest{From: 25, Size: 10}, got.Request)
	require.Nil(t, got.ReportedTotal)
	require.Equal(t, []string{"match"}, incidentDetailKeys(got.Items))
}

func TestSearchIncidentsPaginatesMessageFilteringBeyondFirstPage(t *testing.T) {
	t.Parallel()

	var fromValues []int32
	svc := newTestService(t, mockIncidentClient{
		searchIncidents: func(_ context.Context, body camundav88.SearchIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error) {
			requireIncidentRequestOmitsFilter(t, body)
			require.NotNil(t, body.Page)
			page, err := body.Page.AsOffsetPagination()
			require.NoError(t, err)
			require.NotNil(t, page.From)
			fromValues = append(fromValues, *page.From)

			items := []camundav88.IncidentResult{
				{IncidentKey: new("skip-first-page"), ProcessInstanceKey: new("pi-a"), State: new(camundav88.IncidentResultStateACTIVE), ErrorMessage: new("No retries left")},
			}
			pageResp := camundav88.SearchQueryPageResponse{TotalItems: 2}
			if *page.From > 0 {
				items = []camundav88.IncidentResult{
					{IncidentKey: new("match-second-page"), ProcessInstanceKey: new("pi-b"), State: new(camundav88.IncidentResultStateACTIVE), ErrorMessage: new("INTENTIONAL failure")},
				}
			}
			return &camundav88.SearchIncidentsResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200:      &camundav88.IncidentSearchQueryResult{Items: new(items), Page: pageResp},
			}, nil
		},
	})

	got, err := svc.SearchIncidents(context.Background(), d.IncidentFilter{
		State:        "active",
		ErrorMessage: "intentional",
	}, 1)

	require.NoError(t, err)
	require.Equal(t, []int32{0, 1}, fromValues)
	require.Equal(t, []string{"match-second-page"}, incidentDetailKeys(got))
}

// TestSearchIncidentsStopsAtRequestedSizeAfterLocalFiltering proves v8.8
// collected incident search owns the caller cap even when one page has more
// locally matched rows than the requested result size.
func TestSearchIncidentsStopsAtRequestedSizeAfterLocalFiltering(t *testing.T) {
	t.Parallel()

	var requests []camundav88.SearchIncidentsJSONRequestBody
	svc := newTestService(t, mockIncidentClient{
		searchIncidents: func(_ context.Context, body camundav88.SearchIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error) {
			requests = append(requests, body)
			requireIncidentRequestOmitsFilter(t, body)
			return &camundav88.SearchIncidentsResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200: &camundav88.IncidentSearchQueryResult{
					Items: new([]camundav88.IncidentResult{
						{IncidentKey: new("match-a"), ProcessInstanceKey: new("pi-a"), State: new(camundav88.IncidentResultStateACTIVE), ErrorMessage: new("intentional failure")},
						{IncidentKey: new("match-b"), ProcessInstanceKey: new("pi-b"), State: new(camundav88.IncidentResultStateACTIVE), ErrorMessage: new("intentional failure")},
					}),
					Page: camundav88.SearchQueryPageResponse{TotalItems: 2},
				},
			}, nil
		},
	})

	got, err := svc.SearchIncidents(context.Background(), d.IncidentFilter{
		ErrorMessage: "intentional",
	}, 1)

	require.NoError(t, err)
	require.Len(t, requests, 1)
	requireIncidentSearchPageJSON(t, requests[0], 0, 1)
	require.Equal(t, []string{"match-a"}, incidentDetailKeys(got))
}

func TestSearchIncidentsPaginatesStateAndTypeFilteringBeyondFirstPage(t *testing.T) {
	t.Parallel()

	var fromValues []int32
	svc := newTestService(t, mockIncidentClient{
		searchIncidents: func(_ context.Context, body camundav88.SearchIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error) {
			requireIncidentRequestOmitsFilter(t, body)
			require.NotNil(t, body.Page)
			page, err := body.Page.AsOffsetPagination()
			require.NoError(t, err)
			require.NotNil(t, page.From)
			fromValues = append(fromValues, *page.From)

			items := []camundav88.IncidentResult{
				{IncidentKey: new("skip-first-page"), ProcessInstanceKey: new("pi-a"), State: new(camundav88.IncidentResultStateRESOLVED), ErrorType: new(camundav88.IncidentResultErrorTypeJOBNORETRIES)},
			}
			pageResp := camundav88.SearchQueryPageResponse{TotalItems: 2}
			if *page.From > 0 {
				items = []camundav88.IncidentResult{
					{IncidentKey: new("match-second-page"), ProcessInstanceKey: new("pi-b"), State: new(camundav88.IncidentResultStateACTIVE), ErrorType: new(camundav88.IncidentResultErrorTypeIOMAPPINGERROR)},
				}
			}
			return &camundav88.SearchIncidentsResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200:      &camundav88.IncidentSearchQueryResult{Items: new(items), Page: pageResp},
			}, nil
		},
	})

	got, err := svc.SearchIncidents(context.Background(), d.IncidentFilter{
		State:     "active",
		ErrorType: "io_mapping_error",
	}, 1)

	require.NoError(t, err)
	require.Equal(t, []int32{0, 1}, fromValues)
	require.Equal(t, []string{"match-second-page"}, incidentDetailKeys(got))
}

func TestSearchIncidentsPaginatesCreationTimeFilteringBeyondFirstPage(t *testing.T) {
	t.Parallel()

	var fromValues []int32
	svc := newTestService(t, mockIncidentClient{
		searchIncidents: func(_ context.Context, body camundav88.SearchIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error) {
			requireIncidentRequestOmitsFilter(t, body)
			require.NotNil(t, body.Page)
			page, err := body.Page.AsOffsetPagination()
			require.NoError(t, err)
			require.NotNil(t, page.From)
			fromValues = append(fromValues, *page.From)

			items := []camundav88.IncidentResult{
				{IncidentKey: new("skip-first-page"), ProcessInstanceKey: new("pi-a"), State: new(camundav88.IncidentResultStateACTIVE), CreationTime: new(time.Date(2026, 5, 9, 8, 59, 0, 0, time.UTC))},
			}
			pageResp := camundav88.SearchQueryPageResponse{TotalItems: 2}
			if *page.From > 0 {
				items = []camundav88.IncidentResult{
					{IncidentKey: new("match-second-page"), ProcessInstanceKey: new("pi-b"), State: new(camundav88.IncidentResultStateACTIVE), CreationTime: new(time.Date(2026, 5, 9, 10, 0, 0, 0, time.UTC))},
				}
			}
			return &camundav88.SearchIncidentsResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200:      &camundav88.IncidentSearchQueryResult{Items: new(items), Page: pageResp},
			}, nil
		},
	})

	got, err := svc.SearchIncidents(context.Background(), d.IncidentFilter{
		State:             "active",
		CreationTimeAfter: "2026-05-09T09:00:00Z",
	}, 1)

	require.NoError(t, err)
	require.Equal(t, []int32{0, 1}, fromValues)
	require.Equal(t, []string{"match-second-page"}, incidentDetailKeys(got))
}

func TestSearchIncidentsDateOnlyCreationTimeBeforeUsesInclusiveDay(t *testing.T) {
	t.Parallel()

	svc := newTestService(t, mockIncidentClient{
		searchIncidents: func(_ context.Context, body camundav88.SearchIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error) {
			requireIncidentRequestOmitsFilter(t, body)
			return &camundav88.SearchIncidentsResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200: &camundav88.IncidentSearchQueryResult{
					Items: new([]camundav88.IncidentResult{
						{IncidentKey: new("match-end-of-day"), ProcessInstanceKey: new("pi-a"), State: new(camundav88.IncidentResultStateACTIVE), CreationTime: new(time.Date(2026, 5, 10, 23, 0, 0, 0, time.UTC))},
						{IncidentKey: new("skip-next-day"), ProcessInstanceKey: new("pi-b"), State: new(camundav88.IncidentResultStateACTIVE), CreationTime: new(time.Date(2026, 5, 11, 0, 0, 0, 0, time.UTC))},
					}),
					Page: camundav88.SearchQueryPageResponse{TotalItems: 2},
				},
			}, nil
		},
	})

	got, err := svc.SearchIncidents(context.Background(), d.IncidentFilter{
		State:              "active",
		CreationTimeBefore: "2026-05-10",
	}, 10)

	require.NoError(t, err)
	require.Equal(t, []string{"match-end-of-day"}, incidentDetailKeys(got))
}

func TestSearchIncidentsC8voltCreationTimestampIsUTC(t *testing.T) {
	t.Parallel()

	svc := newTestService(t, mockIncidentClient{
		searchIncidents: func(_ context.Context, body camundav88.SearchIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error) {
			requireIncidentRequestOmitsFilter(t, body)
			return &camundav88.SearchIncidentsResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200: &camundav88.IncidentSearchQueryResult{
					Items: new([]camundav88.IncidentResult{
						{IncidentKey: new("match"), ProcessInstanceKey: new("pi-a"), State: new(camundav88.IncidentResultStateACTIVE), CreationTime: new(time.Date(2026, 5, 25, 20, 9, 11, 100000000, time.UTC))},
						{IncidentKey: new("skip-before"), ProcessInstanceKey: new("pi-b"), State: new(camundav88.IncidentResultStateACTIVE), CreationTime: new(time.Date(2026, 5, 25, 20, 9, 10, 999000000, time.UTC))},
					}),
					Page: camundav88.SearchQueryPageResponse{TotalItems: 2},
				},
			}, nil
		},
	})

	got, err := svc.SearchIncidents(context.Background(), d.IncidentFilter{
		State:             "active",
		CreationTimeAfter: "2026-05-25T20:09:11.000",
	}, 10)

	require.NoError(t, err)
	require.Equal(t, []string{"match"}, incidentDetailKeys(got))
}

func TestSearchIncidentsPageDoesNotSendBrokenV88FilterShapeForLocalFilters(t *testing.T) {
	t.Parallel()

	svc := newTestService(t, mockIncidentClient{
		searchIncidents: func(_ context.Context, body camundav88.SearchIncidentsJSONRequestBody, _ ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error) {
			requireIncidentRequestOmitsFilter(t, body)
			require.NotNil(t, body.Page)
			return &camundav88.SearchIncidentsResponse{
				HTTPResponse: testHTTPResponse(http.StatusOK),
				JSON200: &camundav88.IncidentSearchQueryResult{
					Items: new([]camundav88.IncidentResult{
						{
							IncidentKey:          new("match"),
							ProcessInstanceKey:   new("pi-a"),
							ProcessDefinitionKey: new("pd-key"),
							ProcessDefinitionId:  new("pd-id"),
							ElementId:            new("task-a"),
							ElementInstanceKey:   new("fni-a"),
							State:                new(camundav88.IncidentResultStateACTIVE),
							ErrorType:            new(camundav88.IncidentResultErrorTypeJOBNORETRIES),
							ErrorMessage:         new("intentional failure"),
						},
					}),
					Page: camundav88.SearchQueryPageResponse{TotalItems: 1},
				},
			}, nil
		},
	})

	got, err := svc.SearchIncidentsPage(context.Background(), d.IncidentFilter{
		State:                "active",
		ErrorType:            "job_no_retries",
		ErrorMessage:         "intentional",
		ProcessInstanceKey:   "pi-a",
		ProcessDefinitionKey: "pd-key",
		ProcessDefinitionId:  "pd-id",
		ElementId:            "task-a",
		ElementInstanceKey:   "fni-a",
	}, d.IncidentPageRequest{Size: 10})

	require.NoError(t, err)
	require.Equal(t, []string{"match"}, incidentDetailKeys(got.Items))
}

func requireIncidentSearchPageJSON(t *testing.T, body camundav88.SearchIncidentsJSONRequestBody, wantFrom int32, wantLimit int32) {
	t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))
	page := got["page"].(map[string]any)
	require.Equal(t, float64(wantFrom), page["from"])
	require.Equal(t, float64(wantLimit), page["limit"])
}

func incidentDetailKeys(items []d.ProcessInstanceIncidentDetail) []string {
	keys := make([]string, 0, len(items))
	for _, item := range items {
		keys = append(keys, item.IncidentKey)
	}
	return keys
}

func TestResolveIncidentMapsHTTPError(t *testing.T) {
	t.Parallel()

	svc := newTestService(t, mockIncidentClient{
		resolveIncident: func(context.Context, camundav88.IncidentKey, camundav88.ResolveIncidentJSONRequestBody, ...camundav88.RequestEditorFn) (*camundav88.ResolveIncidentResponse, error) {
			return &camundav88.ResolveIncidentResponse{HTTPResponse: testHTTPResponse(http.StatusConflict), Body: []byte(`{"message":"already resolving"}`)}, nil
		},
	})

	got, err := svc.ResolveIncident(context.Background(), "2251799813685249")

	require.Error(t, err)
	require.ErrorIs(t, err, d.ErrConflict)
	require.False(t, got.Ok)
	require.Equal(t, http.StatusConflict, got.StatusCode)
}

func newTestService(t *testing.T, client mockIncidentClient) *v88.Service {
	t.Helper()
	cfg := &config.Config{
		App: config.App{
			CamundaVersion: toolx.V88,
			Backoff: config.BackoffConfig{
				Strategy:     config.BackoffFixed,
				InitialDelay: time.Millisecond,
				MaxRetries:   3,
				Timeout:      50 * time.Millisecond,
			},
		},
		APIs: config.APIs{Camunda: config.API{BaseURL: "http://localhost:8080/v2"}},
	}
	svc, err := v88.New(cfg, &http.Client{}, slog.Default(), v88.WithClientCamunda(client))
	require.NoError(t, err)
	return svc
}

func testHTTPResponse(status int) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(statusCodeOrOK(status))),
		Body:       io.NopCloser(nil),
		Request:    &http.Request{Method: http.MethodPost, URL: &url.URL{Scheme: "http", Host: "localhost", Path: "/v2/incidents/1/resolution"}},
	}
}

func statusCodeOrOK(status int) int {
	if status == 0 {
		return http.StatusOK
	}
	return status
}

var _ v88.GenIncidentClientCamunda = mockIncidentClient{}

// A missing filter must stay absent on the wire for both incident search requests.
func requireIncidentRequestOmitsFilter(t *testing.T, body any) {
	t.Helper()
	data, err := json.Marshal(body)
	require.NoError(t, err)
	var request map[string]any
	require.NoError(t, json.Unmarshal(data, &request))
	require.NotContains(t, request, "filter")
}

func TestSearchIncidentsRejectsUnavailableRootFilterBeforeRequest(t *testing.T) {
	t.Parallel()
	svc := newTestService(t, mockIncidentClient{
		searchIncidents: func(context.Context, camundav88.SearchIncidentsJSONRequestBody, ...camundav88.RequestEditorFn) (*camundav88.SearchIncidentsResponse, error) {
			t.Fatal("unsupported root filter must not send a request")
			return nil, nil
		},
	})
	page, err := svc.SearchIncidentsPage(context.Background(), d.IncidentFilter{RootProcessInstanceKey: "root-a"}, d.IncidentPageRequest{Size: 10})
	require.ErrorIs(t, err, d.ErrUnsupported)
	require.Contains(t, err.Error(), "unavailable in Camunda 8.8")
	require.Empty(t, page.Items)
}
