// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package v88_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"testing"

	"github.com/grafvonb/c8volt/config"
	camundav88 "github.com/grafvonb/c8volt/internal/clients/camunda/v88/camunda"
	"github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	v88 "github.com/grafvonb/c8volt/internal/services/processdefinition/v88"
	"github.com/grafvonb/c8volt/testx/activitysink"
	activitylogging "github.com/grafvonb/c8volt/toolx/logging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockProcessDefinitionClient struct {
	mock.Mock
}

func (m *mockProcessDefinitionClient) SearchProcessDefinitionsWithResponse(ctx context.Context, body camundav88.SearchProcessDefinitionsJSONRequestBody, reqEditors ...camundav88.RequestEditorFn) (*camundav88.SearchProcessDefinitionsResponse, error) {
	args := m.Called(ctx, body)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav88.SearchProcessDefinitionsResponse), args.Error(1)
}

func (m *mockProcessDefinitionClient) GetProcessDefinitionWithResponse(ctx context.Context, key string, reqEditors ...camundav88.RequestEditorFn) (*camundav88.GetProcessDefinitionResponse, error) {
	args := m.Called(ctx, key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav88.GetProcessDefinitionResponse), args.Error(1)
}

func (m *mockProcessDefinitionClient) GetProcessDefinitionXMLWithResponse(ctx context.Context, key string, reqEditors ...camundav88.RequestEditorFn) (*camundav88.GetProcessDefinitionXMLResponse, error) {
	args := m.Called(ctx, key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav88.GetProcessDefinitionXMLResponse), args.Error(1)
}

func (m *mockProcessDefinitionClient) SearchProcessInstancesWithResponse(ctx context.Context, body camundav88.SearchProcessInstancesJSONRequestBody, reqEditors ...camundav88.RequestEditorFn) (*camundav88.SearchProcessInstancesResponse, error) {
	args := m.Called(ctx, body)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav88.SearchProcessInstancesResponse), args.Error(1)
}

// TestService_SearchProcessDefinitions verifies search results, errors, and older-version statistics without suspension queries.
func TestService_SearchProcessDefinitions(t *testing.T) {
	ctx := context.Background()
	mockErr := errors.New("search failed")

	tests := []struct {
		name          string
		setupMock     func(*mockProcessDefinitionClient)
		opts          []services.CallOption
		expectedError error
		assertResult  func(*testing.T, []domain.ProcessDefinition)
	}{
		{
			name: "Success without stats",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
					JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
						Items: new([]camundav88.ProcessDefinitionResult{makeProcessDefinitionResult("proc", "123", 2)}),
					},
				}
				m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return(resp, nil)
			},
			assertResult: func(t *testing.T, defs []domain.ProcessDefinition) {
				require.Len(t, defs, 1)
				assert.Equal(t, "proc", defs[0].BpmnProcessId)
				assert.Empty(t, defs[0].State)
				raw, err := json.Marshal(defs[0])
				require.NoError(t, err)
				assert.NotContains(t, string(raw), `"state"`)
			},
		},
		{
			name: "HTTP error",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusInternalServerError, "500"),
					Body:         []byte("boom"),
				}
				m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return(resp, nil)
			},
			expectedError: domain.ErrInternal,
		},
		{
			name: "Nil payload",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
				}
				m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return(resp, nil)
			},
			expectedError: domain.ErrMalformedResponse,
		},
		{
			name: "Client error",
			setupMock: func(m *mockProcessDefinitionClient) {
				m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return((*camundav88.SearchProcessDefinitionsResponse)(nil), mockErr)
			},
			expectedError: mockErr,
		},
		{
			name: "Stats requested",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
						Items: new([]camundav88.ProcessDefinitionResult{makeProcessDefinitionResult("proc", "123", 2)}),
					},
				}
				m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return(resp, nil)
				mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnumACTIVE, 11)
				mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnumCOMPLETED, 22)
				mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnum(domain.StateTerminated), 33)
				mockProcessInstanceIncidentCount(m, t, "123", "", 2)
			},
			opts: []services.CallOption{services.WithStat()},
			assertResult: func(t *testing.T, defs []domain.ProcessDefinition) {
				require.NotNil(t, defs[0].Statistics)
				assert.Equal(t, int64(11), defs[0].Statistics.Active)
				assert.Equal(t, int64(22), defs[0].Statistics.Completed)
				assert.Equal(t, int64(33), defs[0].Statistics.Canceled)
				assert.Equal(t, int64(2), defs[0].Statistics.Incidents)
				assert.True(t, defs[0].Statistics.IncidentCountSupported)
				assert.False(t, defs[0].Statistics.SuspendedCountSupported)
				assert.Zero(t, defs[0].Statistics.Suspended)
				assert.Nil(t, defs[0].Statistics.Unfinished)
			},
		},
		{
			name: "Stats capped total falls back to cursor paging",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
						Items: new([]camundav88.ProcessDefinitionResult{makeProcessDefinitionResult("proc", "123", 2)}),
					},
				}
				m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return(resp, nil)
				mockCappedProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnumACTIVE)
				mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnumCOMPLETED, 22)
				mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnum(domain.StateTerminated), 33)
				mockProcessInstanceIncidentCount(m, t, "123", "", 2)
			},
			opts: []services.CallOption{services.WithStat()},
			assertResult: func(t *testing.T, defs []domain.ProcessDefinition) {
				require.NotNil(t, defs[0].Statistics)
				assert.Equal(t, int64(3), defs[0].Statistics.Active)
				assert.Equal(t, int64(22), defs[0].Statistics.Completed)
				assert.Equal(t, int64(33), defs[0].Statistics.Canceled)
				assert.Equal(t, int64(2), defs[0].Statistics.Incidents)
			},
		},
		{
			name: "Stats retrieval fails",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
						Items: new([]camundav88.ProcessDefinitionResult{makeProcessDefinitionResult("proc", "123", 2)}),
					},
				}
				m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return(resp, nil)
				m.On("SearchProcessInstancesWithResponse", mock.Anything, mock.Anything).Return((*camundav88.SearchProcessInstancesResponse)(nil), mockErr)
			},
			opts:          []services.CallOption{services.WithStat()},
			expectedError: mockErr,
		},
		{
			name: "Stats missing payload fails",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
						Items: new([]camundav88.ProcessDefinitionResult{makeProcessDefinitionResult("proc", "123", 2)}),
					},
				}
				m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return(resp, nil)
				m.On("SearchProcessInstancesWithResponse", mock.Anything, mock.Anything).Return(&camundav88.SearchProcessInstancesResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-instances/search", http.StatusOK, "200"),
				}, nil)
			},
			opts:          []services.CallOption{services.WithStat()},
			expectedError: domain.ErrMalformedResponse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &mockProcessDefinitionClient{}
			if tt.setupMock != nil {
				tt := tt // capture
				tt.setupMock(m)
			}

			svc, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(m))
			require.NoError(t, err)
			defs, err := svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{BpmnProcessId: "proc"}, 25, tt.opts...)

			if tt.expectedError != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				require.NoError(t, err)
				if tt.assertResult != nil {
					tt.assertResult(t, defs)
				}
			}
			m.AssertExpectations(t)
		})
	}
}

// TestService_SearchProcessDefinitions_RequestsCanonicalSortAndNormalizesResults
// verifies v8.8 asks Camunda for the strongest stable order and still protects
// callers from shuffled backend results.
func TestService_SearchProcessDefinitions_RequestsCanonicalSortAndNormalizesResults(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav88.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
			Items: new([]camundav88.ProcessDefinitionResult{
				makeTenantProcessDefinitionResult("tenant-b", "order", "202", 9),
				makeTenantProcessDefinitionResult("tenant-a", "invoice", "10", 4),
				makeTenantProcessDefinitionResult("tenant-a", "invoice", "2", 4),
				makeTenantProcessDefinitionResult("tenant-a", "order", "111", 9),
				makeTenantProcessDefinitionResult("tenant-a", "order", "112", 10),
				makeTenantProcessDefinitionResult("tenant-b", "alpha", "301", 1),
			}),
		},
	}

	m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			body := args.Get(1).(camundav88.SearchProcessDefinitionsJSONRequestBody)
			assertV88ProcessDefinitionSort(t, body.Sort, []expectedV88Sort{
				{field: camundav88.ProcessDefinitionSearchQuerySortRequestFieldTenantId, order: camundav88.ASC},
				{field: camundav88.ProcessDefinitionSearchQuerySortRequestFieldProcessDefinitionId, order: camundav88.ASC},
				{field: camundav88.ProcessDefinitionSearchQuerySortRequestFieldVersion, order: camundav88.DESC},
				{field: camundav88.ProcessDefinitionSearchQuerySortRequestFieldProcessDefinitionKey, order: camundav88.ASC},
			})
		}).
		Return(resp, nil)

	svc, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(m))
	require.NoError(t, err)

	defs, err := svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25, services.WithIgnoreTenant())

	require.NoError(t, err)
	require.Len(t, defs, 6)
	assert.Equal(t, []string{"10", "2", "112", "111", "301", "202"}, processDefinitionKeys(defs))
	m.AssertExpectations(t)
}

func TestService_SearchProcessDefinitionsWithStat_PreservesCanonicalOrderAndStatisticsByKey(t *testing.T) {
	ctx := context.Background()
	expectedKeys := []string{"10", "2", "112", "111", "301", "202"}
	makeResp := func() *camundav88.SearchProcessDefinitionsResponse {
		return &camundav88.SearchProcessDefinitionsResponse{
			HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
			JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
				Items: new([]camundav88.ProcessDefinitionResult{
					makeTenantProcessDefinitionResult("tenant-b", "order", "202", 9),
					makeTenantProcessDefinitionResult("tenant-a", "invoice", "10", 4),
					makeTenantProcessDefinitionResult("tenant-a", "invoice", "2", 4),
					makeTenantProcessDefinitionResult("tenant-a", "order", "111", 9),
					makeTenantProcessDefinitionResult("tenant-a", "order", "112", 10),
					makeTenantProcessDefinitionResult("tenant-b", "alpha", "301", 1),
				}),
			},
		}
	}

	mNoStat := &mockProcessDefinitionClient{}
	mNoStat.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return(makeResp(), nil)
	svcNoStat, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(mNoStat))
	require.NoError(t, err)

	defsNoStat, err := svcNoStat.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25, services.WithIgnoreTenant())
	require.NoError(t, err)
	assert.Equal(t, expectedKeys, processDefinitionKeys(defsNoStat))
	mNoStat.AssertExpectations(t)

	mWithStat := &mockProcessDefinitionClient{}
	mWithStat.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return(makeResp(), nil)
	expectedStats := map[string]expectedProcessDefinitionStats{
		"10":  {active: 10, completed: 11, canceled: 12, incidents: 13},
		"2":   {active: 20, completed: 21, canceled: 22, incidents: 23},
		"112": {active: 112, completed: 113, canceled: 114, incidents: 115},
		"111": {active: 111, completed: 112, canceled: 113, incidents: 114},
		"301": {active: 301, completed: 302, canceled: 303, incidents: 304},
		"202": {active: 202, completed: 203, canceled: 204, incidents: 205},
	}
	for key, stats := range expectedStats {
		mockProcessDefinitionStats(mWithStat, t, key, "", stats)
	}
	svcWithStat, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(mWithStat))
	require.NoError(t, err)

	defsWithStat, err := svcWithStat.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25, services.WithIgnoreTenant(), services.WithStat())
	require.NoError(t, err)
	assert.Equal(t, processDefinitionKeys(defsNoStat), processDefinitionKeys(defsWithStat))
	for _, def := range defsWithStat {
		stats := expectedStats[def.Key]
		require.NotNil(t, def.Statistics, "missing statistics for key %s", def.Key)
		assert.Equal(t, stats.active, def.Statistics.Active, "active count for key %s", def.Key)
		assert.Equal(t, stats.completed, def.Statistics.Completed, "completed count for key %s", def.Key)
		assert.Equal(t, stats.canceled, def.Statistics.Canceled, "canceled count for key %s", def.Key)
		assert.Equal(t, stats.incidents, def.Statistics.Incidents, "incident count for key %s", def.Key)
		assert.True(t, def.Statistics.IncidentCountSupported, "incident support for key %s", def.Key)
	}
	mWithStat.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsWithStat_UsesActivityIndicator verifies stats retrieval exposes progress activity.
func TestService_SearchProcessDefinitionsWithStat_UsesActivityIndicator(t *testing.T) {
	sink := &activitysink.Sink{}
	ctx := activitylogging.ToActivityContext(context.Background(), sink)
	m := &mockProcessDefinitionClient{}
	resp := &camundav88.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
		JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
			Items: new([]camundav88.ProcessDefinitionResult{makeProcessDefinitionResult("proc", "123", 2)}),
		},
	}
	m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return(resp, nil)
	mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnumACTIVE, 11)
	mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnumCOMPLETED, 22)
	mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnum(domain.StateTerminated), 33)
	mockProcessInstanceIncidentCount(m, t, "123", "", 2)

	svc, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(m))
	require.NoError(t, err)

	_, err = svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{BpmnProcessId: "proc"}, 25, services.WithStat())

	require.NoError(t, err)
	started, stopped, msgs := sink.Snapshot()
	assert.Equal(t, 1, started)
	assert.Equal(t, 1, stopped)
	assert.Equal(t, []string{"getting pd stats proc (123)"}, msgs)
	assert.Equal(t, []string{
		"pd stats proc (123): active 11",
		"pd stats proc (123): completed 22",
		"pd stats proc (123): canceled 33",
		"pd stats proc (123): incidents 2",
	}, sink.Updates())
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsLatestForcesLatest preserves latest selection and unsupported suspended statistics.
func TestService_SearchProcessDefinitionsLatestForcesLatest(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav88.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
		JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
			Items: new([]camundav88.ProcessDefinitionResult{makeProcessDefinitionResult("proc", "123", 1)}),
		},
	}

	m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			body := args.Get(1).(camundav88.SearchProcessDefinitionsJSONRequestBody)
			require.NotNil(t, body.Filter.IsLatestVersion)
			assert.True(t, *body.Filter.IsLatestVersion)
			assert.Nil(t, body.Filter.TenantId)
			page, err := body.Page.AsCursorForwardPagination()
			require.NoError(t, err)
			assert.Equal(t, camundav88.EndCursor(""), page.After)
			assert.Equal(t, int32(1000), *page.Limit)
			require.NotNil(t, body.Sort)
			require.Len(t, *body.Sort, 2)
			assert.Equal(t, camundav88.ProcessDefinitionSearchQuerySortRequestFieldTenantId, (*body.Sort)[0].Field)
			assert.Equal(t, camundav88.ProcessDefinitionSearchQuerySortRequestFieldProcessDefinitionId, (*body.Sort)[1].Field)
		}).
		Return(resp, nil)
	mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnumACTIVE, 7)
	mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnumCOMPLETED, 8)
	mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnum(domain.StateTerminated), 9)
	mockProcessInstanceIncidentCount(m, t, "123", "", 0)

	svc, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(m))
	require.NoError(t, err)
	defs, err := svc.SearchProcessDefinitionsLatest(ctx, domain.ProcessDefinitionFilter{}, services.WithStat())

	require.NoError(t, err)
	require.Len(t, defs, 1)
	require.NotNil(t, defs[0].Statistics)
	assert.Equal(t, int64(7), defs[0].Statistics.Active)
	assert.Equal(t, int64(8), defs[0].Statistics.Completed)
	assert.Equal(t, int64(9), defs[0].Statistics.Canceled)
	assert.Zero(t, defs[0].Statistics.Incidents)
	assert.True(t, defs[0].Statistics.IncidentCountSupported)
	assert.False(t, defs[0].Statistics.SuspendedCountSupported)
	assert.Zero(t, defs[0].Statistics.Suspended)
	assert.Nil(t, defs[0].Statistics.Unfinished)
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsPage_LatestUsesNativeFilterSortAndCursorMetadata
// verifies v8.8 latest pages use native latest filtering, tenant/process
// backend ordering, cursor paging, and continuation metadata across pages.
func TestService_SearchProcessDefinitionsPage_LatestUsesNativeFilterSortAndCursorMetadata(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}
	firstEnd := camundav88.EndCursor("cursor-1")
	secondEnd := camundav88.EndCursor("cursor-2")
	firstResp := &camundav88.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
			Items: new([]camundav88.ProcessDefinitionResult{
				makeTenantProcessDefinitionResult("tenant-b", "invoice", "201", 4),
				makeTenantProcessDefinitionResult("tenant-a", "order", "101", 3),
			}),
			Page: camundav88.SearchQueryPageResponse{
				EndCursor:         &firstEnd,
				HasMoreTotalItems: new(true),
				TotalItems:        10000,
			},
		},
	}
	secondResp := &camundav88.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
			Items: new([]camundav88.ProcessDefinitionResult{
				makeTenantProcessDefinitionResult("tenant-b", "order", "202", 2),
			}),
			Page: camundav88.SearchQueryPageResponse{
				EndCursor:  &secondEnd,
				TotalItems: 3,
			},
		},
	}

	m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			body := args.Get(1).(camundav88.SearchProcessDefinitionsJSONRequestBody)
			assertV88LatestProcessDefinitionSearchBody(t, body, "", 2)
		}).
		Return(firstResp, nil).
		Once()
	m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			body := args.Get(1).(camundav88.SearchProcessDefinitionsJSONRequestBody)
			assertV88LatestProcessDefinitionSearchBody(t, body, "cursor-1", 2)
		}).
		Return(secondResp, nil).
		Once()

	svc, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(m))
	require.NoError(t, err)
	firstPage, err := svc.SearchProcessDefinitionsPage(ctx, domain.ProcessDefinitionFilter{IsLatestVersion: true}, domain.ProcessDefinitionPageRequest{Size: 2})
	require.NoError(t, err)
	secondPage, err := svc.SearchProcessDefinitionsPage(ctx, domain.ProcessDefinitionFilter{IsLatestVersion: true}, domain.ProcessDefinitionPageRequest{From: int32(len(firstPage.Items)), After: firstPage.EndCursor, Size: 2})

	require.NoError(t, err)
	assert.Equal(t, []string{"201", "101"}, processDefinitionKeys(firstPage.Items))
	assert.Equal(t, domain.ProcessInstanceOverflowStateHasMore, firstPage.OverflowState)
	assert.Equal(t, "cursor-1", firstPage.EndCursor)
	require.NotNil(t, firstPage.ReportedTotal)
	assert.Equal(t, int64(10000), firstPage.ReportedTotal.Count)
	assert.Equal(t, domain.ProcessDefinitionReportedTotalKindLowerBound, firstPage.ReportedTotal.Kind)
	assert.Equal(t, []string{"202"}, processDefinitionKeys(secondPage.Items))
	assert.Equal(t, domain.ProcessInstanceOverflowStateNoMore, secondPage.OverflowState)
	assert.Equal(t, "cursor-2", secondPage.EndCursor)
	require.NotNil(t, secondPage.ReportedTotal)
	assert.Equal(t, int64(3), secondPage.ReportedTotal.Count)
	assert.Equal(t, domain.ProcessDefinitionReportedTotalKindExact, secondPage.ReportedTotal.Kind)
	m.AssertExpectations(t)
}

func TestService_SearchProcessDefinitions_IncludesTenantFilterWhenConfigured(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav88.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
			Items: new([]camundav88.ProcessDefinitionResult{makeProcessDefinitionResult("proc", "123", 2)}),
		},
	}

	m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			body := args.Get(1).(camundav88.SearchProcessDefinitionsJSONRequestBody)
			require.NotNil(t, body.Filter)
			require.NotNil(t, body.Filter.TenantId)
			assert.Equal(t, "tenant-a", *body.Filter.TenantId)
		}).
		Return(resp, nil)

	cfg := testConfig()
	cfg.App.Tenant = "tenant-a"
	svc, err := v88.New(cfg, &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(m))
	require.NoError(t, err)

	_, err = svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25)
	require.NoError(t, err)
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitions_IncidentSearchIncludesTenantFilterWhenConfigured preserves tenant-scoped counts without adding suspension queries.
func TestService_SearchProcessDefinitions_IncidentSearchIncludesTenantFilterWhenConfigured(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav88.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
			Items: new([]camundav88.ProcessDefinitionResult{makeProcessDefinitionResult("proc", "123", 2)}),
		},
	}
	m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).Return(resp, nil)
	mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav88.ProcessInstanceStateEnumACTIVE, 4)
	mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav88.ProcessInstanceStateEnumCOMPLETED, 5)
	mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav88.ProcessInstanceStateEnum(domain.StateTerminated), 6)
	mockProcessInstanceIncidentCount(m, t, "123", "tenant-a", 1)

	cfg := testConfig()
	cfg.App.Tenant = "tenant-a"
	svc, err := v88.New(cfg, &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(m))
	require.NoError(t, err)

	defs, err := svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25, services.WithStat())
	require.NoError(t, err)
	require.Len(t, defs, 1)
	require.NotNil(t, defs[0].Statistics)
	assert.Equal(t, int64(1), defs[0].Statistics.Incidents)
	assert.True(t, defs[0].Statistics.IncidentCountSupported)
	assert.False(t, defs[0].Statistics.SuspendedCountSupported)
	assert.Zero(t, defs[0].Statistics.Suspended)
	assert.Nil(t, defs[0].Statistics.Unfinished)
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsPage_UsesNativePageMetadata protects cursor continuation for process-definition discovery.
func TestService_SearchProcessDefinitionsPage_UsesNativePageMetadata(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}
	end := camundav88.EndCursor("cursor-next")
	resp := &camundav88.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
			Items: new([]camundav88.ProcessDefinitionResult{makeProcessDefinitionResult("proc", "123", 2)}),
			Page: camundav88.SearchQueryPageResponse{
				EndCursor:         &end,
				HasMoreTotalItems: new(true),
				TotalItems:        10000,
			},
		},
	}
	m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			body := args.Get(1).(camundav88.SearchProcessDefinitionsJSONRequestBody)
			page, err := body.Page.AsCursorForwardPagination()
			require.NoError(t, err)
			assert.Equal(t, camundav88.EndCursor("cursor-prev"), page.After)
			require.NotNil(t, page.Limit)
			assert.Equal(t, int32(2), *page.Limit)
		}).
		Return(resp, nil)

	svc, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(m))
	require.NoError(t, err)
	page, err := svc.SearchProcessDefinitionsPage(ctx, domain.ProcessDefinitionFilter{}, domain.ProcessDefinitionPageRequest{After: "cursor-prev", Size: 2})

	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, domain.ProcessInstanceOverflowStateHasMore, page.OverflowState)
	assert.Equal(t, "cursor-next", page.EndCursor)
	require.NotNil(t, page.ReportedTotal)
	assert.Equal(t, int64(10000), page.ReportedTotal.Count)
	assert.Equal(t, domain.ProcessDefinitionReportedTotalKindLowerBound, page.ReportedTotal.Kind)
	m.AssertExpectations(t)
}

func TestService_SearchProcessDefinitionsPage_TreatsExactCursorFinalPageAsNoMore(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}
	end := camundav88.EndCursor("cursor-final")
	resp := &camundav88.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		JSON200: &camundav88.ProcessDefinitionSearchQueryResult{
			Items: new([]camundav88.ProcessDefinitionResult{makeProcessDefinitionResult("proc", "125", 2)}),
			Page: camundav88.SearchQueryPageResponse{
				EndCursor:  &end,
				TotalItems: 3,
			},
		},
	}
	m.On("SearchProcessDefinitionsWithResponse", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			body := args.Get(1).(camundav88.SearchProcessDefinitionsJSONRequestBody)
			page, err := body.Page.AsCursorForwardPagination()
			require.NoError(t, err)
			assert.Equal(t, camundav88.EndCursor("cursor-prev"), page.After)
			require.NotNil(t, page.Limit)
			assert.Equal(t, int32(2), *page.Limit)
		}).
		Return(resp, nil)

	svc, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(m))
	require.NoError(t, err)
	page, err := svc.SearchProcessDefinitionsPage(ctx, domain.ProcessDefinitionFilter{}, domain.ProcessDefinitionPageRequest{From: 2, After: "cursor-prev", Size: 2})

	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, domain.ProcessInstanceOverflowStateNoMore, page.OverflowState)
	assert.Equal(t, "cursor-final", page.EndCursor)
	require.NotNil(t, page.ReportedTotal)
	assert.Equal(t, int64(3), page.ReportedTotal.Count)
	assert.Equal(t, domain.ProcessDefinitionReportedTotalKindExact, page.ReportedTotal.Kind)
	m.AssertExpectations(t)
}

// TestService_GetProcessDefinition verifies lookup results and older-version statistics availability.
func TestService_GetProcessDefinition(t *testing.T) {
	ctx := context.Background()
	mockErr := errors.New("get failed")

	tests := []struct {
		name          string
		setupMock     func(*mockProcessDefinitionClient)
		opts          []services.CallOption
		expectedError error
		assertResult  func(*testing.T, domain.ProcessDefinition)
	}{
		{
			name: "Success without stats",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			assertResult: func(t *testing.T, pd domain.ProcessDefinition) {
				assert.Equal(t, "proc", pd.BpmnProcessId)
				assert.Empty(t, pd.State)
				raw, err := json.Marshal(pd)
				require.NoError(t, err)
				assert.NotContains(t, string(raw), `"state"`)
			},
		},
		{
			name: "HTTP error",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusInternalServerError, "500"),
					Body:         []byte("fail"),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedError: domain.ErrInternal,
		},
		{
			name: "Nil payload",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedError: domain.ErrMalformedResponse,
		},
		{
			name: "Stats requested",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
				mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnumACTIVE, 12)
				mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnumCOMPLETED, 13)
				mockProcessInstanceStateCount(m, t, "123", "", camundav88.ProcessInstanceStateEnum(domain.StateTerminated), 14)
				mockProcessInstanceIncidentCount(m, t, "123", "", 9)
			},
			opts: []services.CallOption{services.WithStat()},
			assertResult: func(t *testing.T, pd domain.ProcessDefinition) {
				require.NotNil(t, pd.Statistics)
				assert.Equal(t, int64(12), pd.Statistics.Active)
				assert.Equal(t, int64(13), pd.Statistics.Completed)
				assert.Equal(t, int64(14), pd.Statistics.Canceled)
				assert.Equal(t, int64(9), pd.Statistics.Incidents)
				assert.True(t, pd.Statistics.IncidentCountSupported)
				assert.False(t, pd.Statistics.SuspendedCountSupported)
				assert.Zero(t, pd.Statistics.Suspended)
				assert.Nil(t, pd.Statistics.Unfinished)
			},
		},
		{
			name: "Stats retrieval fails",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
				m.On("SearchProcessInstancesWithResponse", mock.Anything, mock.Anything).Return((*camundav88.SearchProcessInstancesResponse)(nil), mockErr)
			},
			opts:          []services.CallOption{services.WithStat()},
			expectedError: mockErr,
		},
		{
			name: "Stats missing payload fails",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
				m.On("SearchProcessInstancesWithResponse", mock.Anything, mock.Anything).Return(&camundav88.SearchProcessInstancesResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-instances/search", http.StatusOK, "200"),
				}, nil)
			},
			opts:          []services.CallOption{services.WithStat()},
			expectedError: domain.ErrMalformedResponse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &mockProcessDefinitionClient{}
			if tt.setupMock != nil {
				tt := tt
				tt.setupMock(m)
			}

			svc, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(m))
			require.NoError(t, err)
			pd, err := svc.GetProcessDefinition(ctx, "123", tt.opts...)

			if tt.expectedError != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				require.NoError(t, err)
				if tt.assertResult != nil {
					tt.assertResult(t, pd)
				}
			}
			m.AssertExpectations(t)
		})
	}
}

func TestService_GetProcessDefinitionXML(t *testing.T) {
	ctx := context.Background()
	mockErr := errors.New("xml failed")

	tests := []struct {
		name          string
		setupMock     func(*mockProcessDefinitionClient)
		expectedError error
		expectedXML   string
	}{
		{
			name: "Success",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.GetProcessDefinitionXMLResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123/xml", http.StatusOK, "200"),
					XML200:       new("<definitions id=\"proc\"/>"),
				}
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedXML: "<definitions id=\"proc\"/>",
		},
		{
			name: "Success falls back to raw body",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.GetProcessDefinitionXMLResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123/xml", http.StatusOK, "200"),
					Body:         []byte("<definitions id=\"proc\"/>"),
					XML200:       new("\n  \n  \n"),
				}
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedXML: "<definitions id=\"proc\"/>",
		},
		{
			name: "Success prefers formatted raw body",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.GetProcessDefinitionXMLResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123/xml", http.StatusOK, "200"),
					Body:         []byte("<definitions id=\"proc\">\n  <process id=\"order\" />\n</definitions>\n"),
					XML200:       new("\n  \n    \n"),
				}
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedXML: "<definitions id=\"proc\">\n  <process id=\"order\" />\n</definitions>\n",
		},
		{
			name: "HTTP error",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.GetProcessDefinitionXMLResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123/xml", http.StatusInternalServerError, "500"),
					Body:         []byte("fail"),
				}
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedError: domain.ErrInternal,
		},
		{
			name: "Nil payload",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav88.GetProcessDefinitionXMLResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123/xml", http.StatusOK, "200"),
				}
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedError: domain.ErrMalformedResponse,
		},
		{
			name: "Client error",
			setupMock: func(m *mockProcessDefinitionClient) {
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return((*camundav88.GetProcessDefinitionXMLResponse)(nil), mockErr)
			},
			expectedError: mockErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &mockProcessDefinitionClient{}
			if tt.setupMock != nil {
				tt := tt
				tt.setupMock(m)
			}

			svc, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(m))
			require.NoError(t, err)
			xml, err := svc.GetProcessDefinitionXML(ctx, "123")

			if tt.expectedError != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.expectedXML, xml)
			}
			m.AssertExpectations(t)
		})
	}
}

func TestService_WithClientCamunda(t *testing.T) {
	mc := &mockProcessDefinitionClient{}
	svc, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v88.WithClientCamunda(mc))
	require.NoError(t, err)
	require.Equal(t, mc, svc.ClientCamunda())

	v88.WithClientCamunda(nil)(svc)
	require.Equal(t, mc, svc.ClientCamunda())
}

func TestService_WithLogger(t *testing.T) {
	svc, err := v88.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	v88.WithLogger(logger)(svc)
	require.Equal(t, logger, svc.Logger())

	v88.WithLogger(nil)(svc)
	require.Equal(t, logger, svc.Logger())
}

func testConfig() *config.Config {
	return &config.Config{
		APIs: config.APIs{
			Camunda: config.API{
				BaseURL: "https://camunda.local/v2",
			},
		},
	}
}

func makeProcessDefinitionResult(id, key string, version int32) camundav88.ProcessDefinitionResult {
	return camundav88.ProcessDefinitionResult{
		ProcessDefinitionId:  new(id),
		ProcessDefinitionKey: new(key),
		Name:                 new("name-" + id),
		Version:              new(version),
		TenantId:             new("tenant"),
		VersionTag:           new("tag"),
	}
}

// makeTenantProcessDefinitionResult creates a v8.8 fixture with all canonical
// sort fields populated.
func makeTenantProcessDefinitionResult(tenantID, id, key string, version int32) camundav88.ProcessDefinitionResult {
	pd := makeProcessDefinitionResult(id, key, version)
	pd.TenantId = &tenantID
	return pd
}

type expectedV88Sort struct {
	field camundav88.ProcessDefinitionSearchQuerySortRequestField
	order camundav88.SortOrderEnum
}

type expectedProcessDefinitionStats struct {
	active    int64
	completed int64
	canceled  int64
	incidents int64
}

// assertV88ProcessDefinitionSort checks the exact Camunda sort tuple used to
// stabilize v8.8 process-definition paging.
func assertV88ProcessDefinitionSort(t *testing.T, got *[]camundav88.ProcessDefinitionSearchQuerySortRequest, want []expectedV88Sort) {
	t.Helper()

	require.NotNil(t, got)
	require.Len(t, *got, len(want))
	for i, expected := range want {
		require.NotNil(t, (*got)[i].Order)
		assert.Equal(t, expected.field, (*got)[i].Field)
		assert.Equal(t, expected.order, *(*got)[i].Order)
	}
}

func assertV88LatestProcessDefinitionSearchBody(t *testing.T, body camundav88.SearchProcessDefinitionsJSONRequestBody, after string, limit int32) {
	t.Helper()

	require.NotNil(t, body.Filter)
	require.NotNil(t, body.Filter.IsLatestVersion)
	assert.True(t, *body.Filter.IsLatestVersion)
	assertV88ProcessDefinitionSort(t, body.Sort, []expectedV88Sort{
		{field: camundav88.ProcessDefinitionSearchQuerySortRequestFieldTenantId, order: camundav88.ASC},
		{field: camundav88.ProcessDefinitionSearchQuerySortRequestFieldProcessDefinitionId, order: camundav88.ASC},
	})
	require.NotNil(t, body.Page)
	page, err := body.Page.AsCursorForwardPagination()
	require.NoError(t, err)
	assert.Equal(t, camundav88.EndCursor(after), page.After)
	require.NotNil(t, page.Limit)
	assert.Equal(t, limit, *page.Limit)
}

// processDefinitionKeys extracts keys in slice order for readable ordering
// assertions.
func processDefinitionKeys(defs []domain.ProcessDefinition) []string {
	keys := make([]string, 0, len(defs))
	for _, def := range defs {
		keys = append(keys, def.Key)
	}
	return keys
}

func makeSearchProcessInstancesResponse(total int64) *camundav88.SearchProcessInstancesResponse {
	return makeSearchProcessInstancesPageResponse(total, false, 0, "")
}

func makeSearchProcessInstancesPageResponse(total int64, hasMore bool, itemCount int, endCursor string) *camundav88.SearchProcessInstancesResponse {
	items := make([]camundav88.ProcessInstanceResult, itemCount)
	page := camundav88.SearchQueryPageResponse{
		TotalItems:        total,
		HasMoreTotalItems: new(hasMore),
	}
	if endCursor != "" {
		cursor := camundav88.EndCursor(endCursor)
		page.EndCursor = &cursor
	}
	return &camundav88.SearchProcessInstancesResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-instances/search", http.StatusOK, "200"),
		JSON200: &camundav88.ProcessInstanceSearchQueryResult{
			Items: items,
			Page:  page,
		},
	}
}

func mockProcessInstanceStateCount(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, state camundav88.ProcessInstanceStateEnum, total int64) {
	m.On("SearchProcessInstancesWithResponse", mock.Anything, mock.MatchedBy(func(body camundav88.SearchProcessInstancesJSONRequestBody) bool {
		return processInstanceSearchMatches(body, processDefinitionKey, tenantID, state)
	})).Return(makeSearchProcessInstancesResponse(total), nil).Once()
}

func mockCappedProcessInstanceStateCount(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, state camundav88.ProcessInstanceStateEnum) {
	m.On("SearchProcessInstancesWithResponse", mock.Anything, mock.MatchedBy(func(body camundav88.SearchProcessInstancesJSONRequestBody) bool {
		return processInstanceSearchMatches(body, processDefinitionKey, tenantID, state)
	})).Return(makeSearchProcessInstancesPageResponse(10000, true, 1, "cursor-1"), nil).Once()
	m.On("SearchProcessInstancesWithResponse", mock.Anything, mock.MatchedBy(func(body camundav88.SearchProcessInstancesJSONRequestBody) bool {
		return processInstanceCursorSearchMatches(body, processDefinitionKey, tenantID, state, "cursor-1")
	})).Return(makeSearchProcessInstancesPageResponse(10000, true, 2, ""), nil).Once()
}

func mockProcessInstanceIncidentCount(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, total int64) {
	m.On("SearchProcessInstancesWithResponse", mock.Anything, mock.MatchedBy(func(body camundav88.SearchProcessInstancesJSONRequestBody) bool {
		return processInstanceIncidentSearchMatches(body, processDefinitionKey, tenantID)
	})).Return(makeSearchProcessInstancesResponse(total), nil).Once()
}

func mockProcessDefinitionStats(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, stats expectedProcessDefinitionStats) {
	mockProcessInstanceStateCount(m, t, processDefinitionKey, tenantID, camundav88.ProcessInstanceStateEnumACTIVE, stats.active)
	mockProcessInstanceStateCount(m, t, processDefinitionKey, tenantID, camundav88.ProcessInstanceStateEnumCOMPLETED, stats.completed)
	mockProcessInstanceStateCount(m, t, processDefinitionKey, tenantID, camundav88.ProcessInstanceStateEnum(domain.StateTerminated), stats.canceled)
	mockProcessInstanceIncidentCount(m, t, processDefinitionKey, tenantID, stats.incidents)
}

func processInstanceSearchMatches(body camundav88.SearchProcessInstancesJSONRequestBody, processDefinitionKey, tenantID string, expectedState camundav88.ProcessInstanceStateEnum) bool {
	if body.Filter == nil || body.Filter.ProcessDefinitionKey == nil || body.Filter.State == nil || body.Page == nil {
		return false
	}
	pdKey, err := body.Filter.ProcessDefinitionKey.AsProcessDefinitionKeyFilterProperty0()
	if err != nil || string(pdKey) != processDefinitionKey {
		return false
	}
	state, err := body.Filter.State.AsProcessInstanceStateFilterProperty0()
	if err != nil || state != expectedState {
		return false
	}
	if tenantID == "" {
		if body.Filter.TenantId != nil {
			return false
		}
	} else {
		if body.Filter.TenantId == nil {
			return false
		}
		actualTenant, err := body.Filter.TenantId.AsStringFilterProperty0()
		if err != nil || actualTenant != tenantID {
			return false
		}
	}
	page, err := body.Page.AsOffsetPagination()
	if err != nil || page.From == nil || page.Limit == nil {
		return false
	}
	return *page.From == 0 && *page.Limit == 1
}

func processInstanceCursorSearchMatches(body camundav88.SearchProcessInstancesJSONRequestBody, processDefinitionKey, tenantID string, expectedState camundav88.ProcessInstanceStateEnum, after string) bool {
	if body.Filter == nil || body.Filter.ProcessDefinitionKey == nil || body.Filter.State == nil || body.Page == nil {
		return false
	}
	pdKey, err := body.Filter.ProcessDefinitionKey.AsProcessDefinitionKeyFilterProperty0()
	if err != nil || string(pdKey) != processDefinitionKey {
		return false
	}
	state, err := body.Filter.State.AsProcessInstanceStateFilterProperty0()
	if err != nil || state != expectedState {
		return false
	}
	if tenantID == "" {
		if body.Filter.TenantId != nil {
			return false
		}
	} else {
		if body.Filter.TenantId == nil {
			return false
		}
		actualTenant, err := body.Filter.TenantId.AsStringFilterProperty0()
		if err != nil || actualTenant != tenantID {
			return false
		}
	}
	page, err := body.Page.AsCursorForwardPagination()
	if err != nil || page.Limit == nil {
		return false
	}
	return string(page.After) == after && *page.Limit == 1000
}

func processInstanceIncidentSearchMatches(body camundav88.SearchProcessInstancesJSONRequestBody, processDefinitionKey, tenantID string) bool {
	if body.Filter == nil || body.Filter.ProcessDefinitionKey == nil || body.Page == nil || body.Filter.HasIncident == nil || !*body.Filter.HasIncident {
		return false
	}
	if body.Filter.State != nil {
		return false
	}
	pdKey, err := body.Filter.ProcessDefinitionKey.AsProcessDefinitionKeyFilterProperty0()
	if err != nil || string(pdKey) != processDefinitionKey {
		return false
	}
	if tenantID == "" {
		if body.Filter.TenantId != nil {
			return false
		}
	} else {
		if body.Filter.TenantId == nil {
			return false
		}
		actualTenant, err := body.Filter.TenantId.AsStringFilterProperty0()
		if err != nil || actualTenant != tenantID {
			return false
		}
	}
	page, err := body.Page.AsOffsetPagination()
	if err != nil || page.From == nil || page.Limit == nil {
		return false
	}
	return *page.From == 0 && *page.Limit == 1
}

// newHTTPResponse builds a minimal HTTP response for v8.8 process-definition error handling tests.
func newHTTPResponse(method, rawURL string, statusCode int, status string) *http.Response {
	u, err := url.Parse(rawURL)
	if err != nil {
		panic(err)
	}
	return &http.Response{
		StatusCode: statusCode,
		Status:     status,
		Request: &http.Request{
			Method: method,
			URL:    u,
		},
	}
}
