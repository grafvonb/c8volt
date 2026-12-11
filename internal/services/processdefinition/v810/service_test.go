// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package v810_test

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
	camundav810 "github.com/grafvonb/c8volt/internal/clients/camunda/v810/camunda"
	"github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	v810 "github.com/grafvonb/c8volt/internal/services/processdefinition/v810"
	"github.com/grafvonb/c8volt/testx/activitysink"
	activitylogging "github.com/grafvonb/c8volt/toolx/logging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockProcessDefinitionClient struct {
	mock.Mock
}

func (m *mockProcessDefinitionClient) SearchProcessDefinitionsWithBodyWithResponse(ctx context.Context, contentType string, body io.Reader, reqEditors ...camundav810.RequestEditorFn) (*camundav810.SearchProcessDefinitionsResponse, error) {
	rawBody, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	args := m.Called(ctx, contentType, string(rawBody))
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav810.SearchProcessDefinitionsResponse), args.Error(1)
}

func (m *mockProcessDefinitionClient) GetProcessDefinitionWithResponse(ctx context.Context, key string, reqEditors ...camundav810.RequestEditorFn) (*camundav810.GetProcessDefinitionResponse, error) {
	args := m.Called(ctx, key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav810.GetProcessDefinitionResponse), args.Error(1)
}

func (m *mockProcessDefinitionClient) GetProcessDefinitionXMLWithResponse(ctx context.Context, key string, reqEditors ...camundav810.RequestEditorFn) (*camundav810.GetProcessDefinitionXMLResponse, error) {
	args := m.Called(ctx, key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav810.GetProcessDefinitionXMLResponse), args.Error(1)
}

func (m *mockProcessDefinitionClient) SearchProcessInstancesWithBodyWithResponse(ctx context.Context, contentType string, body io.Reader, reqEditors ...camundav810.RequestEditorFn) (*camundav810.SearchProcessInstancesResponse, error) {
	rawBody, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	args := m.Called(ctx, contentType, string(rawBody))
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav810.SearchProcessInstancesResponse), args.Error(1)
}

// TestService_SearchProcessDefinitions verifies v8.10 search success, errors, payload validation, and stats enrichment.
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
				resp := &camundav810.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
					Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
					JSON200:      &camundav810.ProcessDefinitionSearchQueryResult{},
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
			},
			assertResult: func(t *testing.T, defs []domain.ProcessDefinition) {
				require.Len(t, defs, 1)
				assert.Equal(t, "proc", defs[0].BpmnProcessId)
			},
		},
		{
			name: "HTTP error",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusInternalServerError, "500"),
					Body:         []byte("boom"),
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
			},
			expectedError: domain.ErrInternal,
		},
		{
			name: "Nil payload",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
			},
			expectedError: domain.ErrMalformedResponse,
		},
		{
			name: "Client error",
			setupMock: func(m *mockProcessDefinitionClient) {
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return((*camundav810.SearchProcessDefinitionsResponse)(nil), mockErr)
			},
			expectedError: mockErr,
		},
		{
			name: "Stats requested",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
					JSON200:      &camundav810.ProcessDefinitionSearchQueryResult{},
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumACTIVE, 10)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumCOMPLETED, 20)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnum(domain.StateTerminated), 30)
				mockProcessInstanceIncidentCount(m, t, "123", "", 4)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumSUSPENDED, 3)
				mockUnfinishedProcessInstanceCount(m, t, "123", "", 13)
			},
			opts: []services.CallOption{services.WithStat()},
			assertResult: func(t *testing.T, defs []domain.ProcessDefinition) {
				require.NotNil(t, defs[0].Statistics)
				assert.Equal(t, int64(10), defs[0].Statistics.Active)
				assert.Equal(t, int64(20), defs[0].Statistics.Completed)
				assert.Equal(t, int64(30), defs[0].Statistics.Canceled)
				assert.Equal(t, int64(4), defs[0].Statistics.Incidents)
				assert.True(t, defs[0].Statistics.IncidentCountSupported)
			},
		},
		{
			name: "Stats capped total falls back to cursor paging",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
					JSON200:      &camundav810.ProcessDefinitionSearchQueryResult{},
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
				mockCappedProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumACTIVE)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumCOMPLETED, 20)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnum(domain.StateTerminated), 30)
				mockProcessInstanceIncidentCount(m, t, "123", "", 4)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumSUSPENDED, 3)
				mockUnfinishedProcessInstanceCount(m, t, "123", "", 6)
			},
			opts: []services.CallOption{services.WithStat()},
			assertResult: func(t *testing.T, defs []domain.ProcessDefinition) {
				require.NotNil(t, defs[0].Statistics)
				assert.Equal(t, int64(3), defs[0].Statistics.Active)
				assert.Equal(t, int64(20), defs[0].Statistics.Completed)
				assert.Equal(t, int64(30), defs[0].Statistics.Canceled)
				assert.Equal(t, int64(4), defs[0].Statistics.Incidents)
			},
		},
		{
			name: "Stats retrieval fails",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
					JSON200:      &camundav810.ProcessDefinitionSearchQueryResult{},
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
				m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return((*camundav810.SearchProcessInstancesResponse)(nil), mockErr)
			},
			opts:          []services.CallOption{services.WithStat()},
			expectedError: mockErr,
		},
		{
			name: "Stats missing payload fails",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
					JSON200:      &camundav810.ProcessDefinitionSearchQueryResult{},
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
				m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(&camundav810.SearchProcessInstancesResponse{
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

			svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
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
			if !services.ApplyCallOptions(tt.opts).WithStat {
				m.AssertNumberOfCalls(t, "SearchProcessInstancesWithBodyWithResponse", 0)
			}
			m.AssertExpectations(t)
		})
	}
}

// TestService_SearchProcessDefinitions_RequestsCanonicalSortAndNormalizesResults
// verifies v8.10 asks Camunda for the strongest stable order and still protects
// callers from shuffled backend results.
func TestService_SearchProcessDefinitions_RequestsCanonicalSortAndNormalizesResults(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav810.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body: []byte(`{"items":[` +
			`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"202","resourceName":"order.bpmn","tenantId":"tenant-b","version":9,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-invoice","processDefinitionId":"invoice","processDefinitionKey":"10","resourceName":"invoice.bpmn","tenantId":"tenant-a","version":4,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-invoice","processDefinitionId":"invoice","processDefinitionKey":"2","resourceName":"invoice.bpmn","tenantId":"tenant-a","version":4,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"111","resourceName":"order.bpmn","tenantId":"tenant-a","version":9,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"112","resourceName":"order.bpmn","tenantId":"tenant-a","version":10,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-alpha","processDefinitionId":"alpha","processDefinitionKey":"301","resourceName":"alpha.bpmn","tenantId":"tenant-b","version":1,"versionTag":"tag"}` +
			`],"page":{"hasMoreTotalItems":false,"totalItems":6}}`),
		JSON200: &camundav810.ProcessDefinitionSearchQueryResult{},
	}

	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).
		Run(func(args mock.Arguments) {
			body := decodeProcessDefinitionSearchRequest(t, args.String(2))
			assertV810ProcessDefinitionSort(t, body.Sort, []expectedV810Sort{
				{field: "tenantId", order: "ASC"},
				{field: "processDefinitionId", order: "ASC"},
				{field: "version", order: "DESC"},
				{field: "processDefinitionKey", order: "ASC"},
			})
		}).
		Return(resp, nil)

	svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
	require.NoError(t, err)

	defs, err := svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25, services.WithIgnoreTenant())

	require.NoError(t, err)
	require.Len(t, defs, 6)
	assert.Equal(t, []string{"10", "2", "112", "111", "301", "202"}, processDefinitionKeys(defs))
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsWithStat_PreservesCanonicalOrderAndStatisticsByKey
// verifies v8.10 attaches statistics to the matching definitions before final
// canonical sorting, so statistics and lifecycle cannot reorder or drift across keys.
func TestService_SearchProcessDefinitionsWithStat_PreservesCanonicalOrderAndStatisticsByKey(t *testing.T) {
	ctx := context.Background()
	expectedKeys := []string{"10", "2", "112", "111", "301", "202"}
	makeResp := func() *camundav810.SearchProcessDefinitionsResponse {
		response := &camundav810.SearchProcessDefinitionsResponse{
			HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
			Body: []byte(`{"items":[` +
				`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"202","resourceName":"order.bpmn","tenantId":"tenant-b","version":9,"versionTag":"tag"},` +
				`{"hasStartForm":false,"name":"name-invoice","processDefinitionId":"invoice","processDefinitionKey":"10","state":"DRAINING","resourceName":"invoice.bpmn","tenantId":"tenant-a","version":4,"versionTag":"tag"},` +
				`{"hasStartForm":false,"name":"name-invoice","processDefinitionId":"invoice","processDefinitionKey":"2","state":"future-State","resourceName":"invoice.bpmn","tenantId":"tenant-a","version":4,"versionTag":"tag"},` +
				`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"111","state":"DELETED","resourceName":"order.bpmn","tenantId":"tenant-a","version":9,"versionTag":"tag"},` +
				`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"112","state":"ACTIVE","resourceName":"order.bpmn","tenantId":"tenant-a","version":10,"versionTag":"tag"},` +
				`{"hasStartForm":false,"name":"name-alpha","processDefinitionId":"alpha","processDefinitionKey":"301","resourceName":"alpha.bpmn","tenantId":"tenant-b","version":1,"versionTag":"tag"}` +
				`],"page":{"hasMoreTotalItems":false,"totalItems":6}}`),
			JSON200: &camundav810.ProcessDefinitionSearchQueryResult{},
		}
		require.NoError(t, json.Unmarshal(response.Body, response.JSON200))
		return response
	}

	mNoStat := &mockProcessDefinitionClient{}
	mNoStat.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(makeResp(), nil)
	svcNoStat, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(mNoStat))
	require.NoError(t, err)

	defsNoStat, err := svcNoStat.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25, services.WithIgnoreTenant())
	require.NoError(t, err)
	assert.Equal(t, expectedKeys, processDefinitionKeys(defsNoStat))
	mNoStat.AssertExpectations(t)

	mWithStat := &mockProcessDefinitionClient{}
	mWithStat.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(makeResp(), nil)
	expectedStats := map[string]expectedProcessDefinitionStats{
		"10":  {active: 0, suspended: 2, unfinished: 2, completed: 11, canceled: 12, incidents: 13},
		"2":   {active: 20, suspended: 3, unfinished: 23, completed: 21, canceled: 22, incidents: 23},
		"112": {active: 112, suspended: 3, unfinished: 115, completed: 113, canceled: 114, incidents: 115},
		"111": {active: 111, suspended: 3, unfinished: 114, completed: 112, canceled: 113, incidents: 114},
		"301": {active: 301, suspended: 3, unfinished: 304, completed: 302, canceled: 303, incidents: 304},
		"202": {active: 202, suspended: 3, unfinished: 205, completed: 203, canceled: 204, incidents: 205},
	}
	for key, stats := range expectedStats {
		mockProcessDefinitionStats(mWithStat, t, key, "", stats)
	}
	svcWithStat, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(mWithStat))
	require.NoError(t, err)

	defsWithStat, err := svcWithStat.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25, services.WithIgnoreTenant(), services.WithStat())
	require.NoError(t, err)
	assert.Equal(t, processDefinitionKeys(defsNoStat), processDefinitionKeys(defsWithStat))
	for i, def := range defsWithStat {
		require.Equal(t, defsNoStat[i].State, def.State, "enrichment must preserve lifecycle by key")
		stats := expectedStats[def.Key]
		require.NotNil(t, def.Statistics, "missing statistics for key %s", def.Key)
		assert.Equal(t, stats.active, def.Statistics.Active, "active count for key %s", def.Key)
		assert.Equal(t, stats.suspended, def.Statistics.Suspended)
		assert.True(t, def.Statistics.SuspendedCountSupported)
		require.NotNil(t, def.Statistics.Unfinished)
		assert.Equal(t, stats.unfinished, *def.Statistics.Unfinished)
		assert.Equal(t, stats.completed, def.Statistics.Completed, "completed count for key %s", def.Key)
		assert.Equal(t, stats.canceled, def.Statistics.Canceled, "canceled count for key %s", def.Key)
		assert.Equal(t, stats.incidents, def.Statistics.Incidents, "incident count for key %s", def.Key)
		assert.True(t, def.Statistics.IncidentCountSupported, "incident support for key %s", def.Key)
	}
	mWithStat.AssertNumberOfCalls(t, "SearchProcessDefinitionsWithBodyWithResponse", 1)
	mWithStat.AssertNumberOfCalls(t, "SearchProcessInstancesWithBodyWithResponse", 36)
	mWithStat.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsWithStat_UsesActivityIndicator verifies stats retrieval exposes progress activity.
func TestService_SearchProcessDefinitionsWithStat_UsesActivityIndicator(t *testing.T) {
	sink := &activitysink.Sink{}
	ctx := activitylogging.ToActivityContext(context.Background(), sink)
	m := &mockProcessDefinitionClient{}
	resp := &camundav810.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
		JSON200:      &camundav810.ProcessDefinitionSearchQueryResult{},
	}
	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
	mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumACTIVE, 10)
	mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumCOMPLETED, 20)
	mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnum(domain.StateTerminated), 30)
	mockProcessInstanceIncidentCount(m, t, "123", "", 4)
	mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumSUSPENDED, 3)
	mockUnfinishedProcessInstanceCount(m, t, "123", "", 13)

	svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
	require.NoError(t, err)

	_, err = svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{BpmnProcessId: "proc"}, 25, services.WithStat())

	require.NoError(t, err)
	started, stopped, msgs := sink.Snapshot()
	assert.Equal(t, 1, started)
	assert.Equal(t, 1, stopped)
	assert.Equal(t, []string{"getting pd stats proc (123)"}, msgs)
	assert.Equal(t, []string{
		"pd stats proc (123): active 10",
		"pd stats proc (123): completed 20",
		"pd stats proc (123): canceled 30",
		"pd stats proc (123): incidents 4",
	}, sink.Updates())
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsLatestForcesLatest verifies v8.10 latest search uses cursor pagination and restricted sort fields.
func TestService_SearchProcessDefinitionsLatestForcesLatest(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav810.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":1,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
		JSON200:      &camundav810.ProcessDefinitionSearchQueryResult{},
	}

	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).
		Run(func(args mock.Arguments) {
			body := decodeProcessDefinitionSearchRequest(t, args.String(2))
			require.NotNil(t, body.Filter.IsLatestVersion)
			assert.True(t, *body.Filter.IsLatestVersion)
			assert.Nil(t, body.Filter.TenantID)
			assert.NotNil(t, body.Page.After)
			assert.Equal(t, "", *body.Page.After)
			require.NotNil(t, body.Page.Limit)
			assert.Equal(t, int32(1000), *body.Page.Limit)
			assert.Nil(t, body.Page.From)
			assertV810ProcessDefinitionSort(t, body.Sort, []expectedV810Sort{
				{field: "tenantId", order: "ASC"},
				{field: "processDefinitionId", order: "ASC"},
			})
		}).
		Return(resp, nil)
	mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumACTIVE, 3)
	mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumCOMPLETED, 4)
	mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnum(domain.StateTerminated), 5)
	mockProcessInstanceIncidentCount(m, t, "123", "", 0)
	mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumSUSPENDED, 3)
	mockUnfinishedProcessInstanceCount(m, t, "123", "", 6)

	svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
	require.NoError(t, err)
	defs, err := svc.SearchProcessDefinitionsLatest(ctx, domain.ProcessDefinitionFilter{}, services.WithStat())

	require.NoError(t, err)
	require.Len(t, defs, 1)
	require.NotNil(t, defs[0].Statistics)
	assert.Equal(t, int64(3), defs[0].Statistics.Active)
	assert.Equal(t, int64(4), defs[0].Statistics.Completed)
	assert.Equal(t, int64(5), defs[0].Statistics.Canceled)
	assert.Zero(t, defs[0].Statistics.Incidents)
	assert.True(t, defs[0].Statistics.IncidentCountSupported)
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsPage_LatestUsesNativeFilterSortAndCursorMetadata
// verifies v8.10 latest pages use native latest filtering, tenant/process
// backend ordering, cursor paging, and continuation metadata across pages.
func TestService_SearchProcessDefinitionsPage_LatestUsesNativeFilterSortAndCursorMetadata(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}
	firstResp := &camundav810.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body: []byte(`{"items":[` +
			`{"hasStartForm":false,"name":"name-invoice","processDefinitionId":"invoice","processDefinitionKey":"201","resourceName":"invoice.bpmn","tenantId":"tenant-b","version":4,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"101","resourceName":"order.bpmn","tenantId":"tenant-a","version":3,"versionTag":"tag"}` +
			`],"page":{"endCursor":"cursor-1","hasMoreTotalItems":true,"totalItems":10000}}`),
		JSON200: &camundav810.ProcessDefinitionSearchQueryResult{},
	}
	secondResp := &camundav810.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body: []byte(`{"items":[` +
			`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"202","resourceName":"order.bpmn","tenantId":"tenant-b","version":2,"versionTag":"tag"}` +
			`],"page":{"endCursor":"cursor-2","hasMoreTotalItems":false,"totalItems":3}}`),
		JSON200: &camundav810.ProcessDefinitionSearchQueryResult{},
	}

	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).
		Run(func(args mock.Arguments) {
			body := decodeProcessDefinitionSearchRequest(t, args.String(2))
			assertV810LatestProcessDefinitionSearchBody(t, body, "", 2)
		}).
		Return(firstResp, nil).
		Once()
	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).
		Run(func(args mock.Arguments) {
			body := decodeProcessDefinitionSearchRequest(t, args.String(2))
			assertV810LatestProcessDefinitionSearchBody(t, body, "cursor-1", 2)
		}).
		Return(secondResp, nil).
		Once()

	svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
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

// TestService_SearchProcessDefinitions_IncidentSearchIncludesTenantFilterWhenConfigured verifies incident stats honor configured tenants.
func TestService_SearchProcessDefinitions_IncidentSearchIncludesTenantFilterWhenConfigured(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav810.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant-a","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
		JSON200:      &camundav810.ProcessDefinitionSearchQueryResult{},
	}
	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
	mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav810.ProcessInstanceStateEnumACTIVE, 5)
	mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav810.ProcessInstanceStateEnumCOMPLETED, 6)
	mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav810.ProcessInstanceStateEnum(domain.StateTerminated), 7)
	mockProcessInstanceIncidentCount(m, t, "123", "tenant-a", 3)
	mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav810.ProcessInstanceStateEnumSUSPENDED, 3)
	mockUnfinishedProcessInstanceCount(m, t, "123", "tenant-a", 8)

	cfg := testConfig()
	cfg.App.Tenant = "tenant-a"
	svc, err := v810.New(cfg, &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
	require.NoError(t, err)

	defs, err := svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25, services.WithStat())
	require.NoError(t, err)
	require.Len(t, defs, 1)
	require.NotNil(t, defs[0].Statistics)
	assert.Equal(t, int64(3), defs[0].Statistics.Incidents)
	assert.True(t, defs[0].Statistics.IncidentCountSupported)
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitions_IncludesTenantFilterWhenConfigured verifies v8.10 search applies configured tenant filters.
func TestService_SearchProcessDefinitions_IncludesTenantFilterWhenConfigured(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav810.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant-a","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
		JSON200:      &camundav810.ProcessDefinitionSearchQueryResult{},
	}

	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).
		Run(func(args mock.Arguments) {
			body := decodeProcessDefinitionSearchRequest(t, args.String(2))
			require.NotNil(t, body.Filter.TenantID)
			assert.Equal(t, "tenant-a", *body.Filter.TenantID)
		}).
		Return(resp, nil)

	cfg := testConfig()
	cfg.App.Tenant = "tenant-a"
	svc, err := v810.New(cfg, &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
	require.NoError(t, err)

	_, err = svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25)
	require.NoError(t, err)
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsPage_UsesNativePageMetadata protects cursor continuation for process-definition discovery.
func TestService_SearchProcessDefinitionsPage_UsesNativePageMetadata(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}
	resp := &camundav810.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"endCursor":"cursor-next","hasMoreTotalItems":true,"totalItems":10000}}`),
		JSON200:      &camundav810.ProcessDefinitionSearchQueryResult{},
	}
	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).
		Run(func(args mock.Arguments) {
			body := decodeProcessDefinitionSearchRequest(t, args.String(2))
			require.NotNil(t, body.Page.After)
			assert.Equal(t, "cursor-prev", *body.Page.After)
			require.NotNil(t, body.Page.Limit)
			assert.Equal(t, int32(2), *body.Page.Limit)
			assert.Nil(t, body.Page.From)
		}).
		Return(resp, nil)

	svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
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

// TestService_SearchProcessDefinitionsPage_TreatsExactCursorFinalPageAsNoMore verifies exact cursor metadata stops traversal.
func TestService_SearchProcessDefinitionsPage_TreatsExactCursorFinalPageAsNoMore(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}
	resp := &camundav810.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"125","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"endCursor":"cursor-final","hasMoreTotalItems":false,"totalItems":3}}`),
		JSON200:      &camundav810.ProcessDefinitionSearchQueryResult{},
	}
	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).
		Run(func(args mock.Arguments) {
			body := decodeProcessDefinitionSearchRequest(t, args.String(2))
			require.NotNil(t, body.Page.After)
			assert.Equal(t, "cursor-prev", *body.Page.After)
			require.NotNil(t, body.Page.Limit)
			assert.Equal(t, int32(2), *body.Page.Limit)
			assert.Nil(t, body.Page.From)
		}).
		Return(resp, nil)

	svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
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

// TestService_GetProcessDefinition verifies v8.10 direct lookup, error handling, payload validation, and stats enrichment.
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
				resp := &camundav810.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			assertResult: func(t *testing.T, pd domain.ProcessDefinition) {
				assert.Equal(t, "proc", pd.BpmnProcessId)
			},
		},
		{
			name: "HTTP error",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.GetProcessDefinitionResponse{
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
				resp := &camundav810.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedError: domain.ErrMalformedResponse,
		},
		{
			name: "Stats requested",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumACTIVE, 5)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumCOMPLETED, 15)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnum(domain.StateTerminated), 25)
				mockProcessInstanceIncidentCount(m, t, "123", "", 9)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumSUSPENDED, 3)
				mockUnfinishedProcessInstanceCount(m, t, "123", "", 8)
			},
			opts: []services.CallOption{services.WithStat()},
			assertResult: func(t *testing.T, pd domain.ProcessDefinition) {
				require.NotNil(t, pd.Statistics)
				assert.Equal(t, int64(5), pd.Statistics.Active)
				assert.Equal(t, int64(15), pd.Statistics.Completed)
				assert.Equal(t, int64(25), pd.Statistics.Canceled)
				assert.Equal(t, int64(9), pd.Statistics.Incidents)
				assert.True(t, pd.Statistics.IncidentCountSupported)
			},
		},
		{
			name: "Stats retrieval fails",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
				m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return((*camundav810.SearchProcessInstancesResponse)(nil), mockErr)
			},
			opts:          []services.CallOption{services.WithStat()},
			expectedError: mockErr,
		},
		{
			name: "Stats missing payload fails",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
				m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(&camundav810.SearchProcessInstancesResponse{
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

			svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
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
			if !services.ApplyCallOptions(tt.opts).WithStat {
				m.AssertNumberOfCalls(t, "SearchProcessInstancesWithBodyWithResponse", 0)
			}
			m.AssertExpectations(t)
		})
	}
}

// TestService_GetProcessDefinitionXML verifies v8.10 XML retrieval including raw-body fallback behavior.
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
				resp := &camundav810.GetProcessDefinitionXMLResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123/xml", http.StatusOK, "200"),
					XML200:       new(string),
				}
				*resp.XML200 = "<definitions id=\"proc\"/>"
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedXML: "<definitions id=\"proc\"/>",
		},
		{
			name: "Success falls back to raw body",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.GetProcessDefinitionXMLResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123/xml", http.StatusOK, "200"),
					Body:         []byte("<definitions id=\"proc\"/>"),
					XML200:       new(string),
				}
				*resp.XML200 = "\n  \n  \n"
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedXML: "<definitions id=\"proc\"/>",
		},
		{
			name: "Success prefers formatted raw body",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.GetProcessDefinitionXMLResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123/xml", http.StatusOK, "200"),
					Body:         []byte("<definitions id=\"proc\">\n  <process id=\"order\" />\n</definitions>\n"),
					XML200:       new(string),
				}
				*resp.XML200 = "\n  \n    \n"
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedXML: "<definitions id=\"proc\">\n  <process id=\"order\" />\n</definitions>\n",
		},
		{
			name: "HTTP error",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav810.GetProcessDefinitionXMLResponse{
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
				resp := &camundav810.GetProcessDefinitionXMLResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123/xml", http.StatusOK, "200"),
				}
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedError: domain.ErrMalformedResponse,
		},
		{
			name: "Client error",
			setupMock: func(m *mockProcessDefinitionClient) {
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return((*camundav810.GetProcessDefinitionXMLResponse)(nil), mockErr)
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

			svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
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

// TestService_WithClientCamunda verifies nil overrides do not discard an injected v8.10 client.
func TestService_WithClientCamunda(t *testing.T) {
	mc := &mockProcessDefinitionClient{}
	svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(mc))
	require.NoError(t, err)
	require.Equal(t, mc, svc.ClientCamunda())

	v810.WithClientCamunda(nil)(svc)
	require.Equal(t, mc, svc.ClientCamunda())
}

// TestService_WithLogger verifies nil overrides do not discard an injected logger.
func TestService_WithLogger(t *testing.T) {
	svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	v810.WithLogger(logger)(svc)
	require.Equal(t, logger, svc.Logger())

	v810.WithLogger(nil)(svc)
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

func makeProcessDefinitionResult(id, key string, version int32) camundav810.ProcessDefinitionResult {
	return camundav810.ProcessDefinitionResult{
		ProcessDefinitionId:  id,
		ProcessDefinitionKey: key,
		Name:                 new("name-" + id),
		Version:              version,
		TenantId:             "tenant",
		VersionTag:           new("tag"),
	}
}

type expectedV810Sort struct {
	field string
	order string
}

// expectedProcessDefinitionStats groups the display and authoritative count buckets attached during
// process-definition statistics enrichment.
type expectedProcessDefinitionStats struct {
	active     int64
	suspended  int64
	unfinished int64
	completed  int64
	canceled   int64
	incidents  int64
}

// assertV810ProcessDefinitionSort checks the exact Camunda sort tuple used to
// stabilize v8.10 process-definition paging.
func assertV810ProcessDefinitionSort(t *testing.T, got []struct {
	Field string `json:"field"`
	Order string `json:"order"`
}, want []expectedV810Sort) {
	t.Helper()

	require.Len(t, got, len(want))
	for i, expected := range want {
		assert.Equal(t, expected.field, got[i].Field)
		assert.Equal(t, expected.order, got[i].Order)
	}
}

// assertV810LatestProcessDefinitionSearchBody checks the native latest request
// shape required for stable v8.10 cursor paging.
func assertV810LatestProcessDefinitionSearchBody(t *testing.T, body processDefinitionSearchRequest, after string, limit int32) {
	t.Helper()

	require.NotNil(t, body.Filter.IsLatestVersion)
	assert.True(t, *body.Filter.IsLatestVersion)
	assertV810ProcessDefinitionSort(t, body.Sort, []expectedV810Sort{
		{field: "tenantId", order: "ASC"},
		{field: "processDefinitionId", order: "ASC"},
	})
	require.NotNil(t, body.Page.After)
	assert.Equal(t, after, *body.Page.After)
	require.NotNil(t, body.Page.Limit)
	assert.Equal(t, limit, *body.Page.Limit)
	assert.Nil(t, body.Page.From)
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

func makeSearchProcessInstancesResponse(total int64) *camundav810.SearchProcessInstancesResponse {
	return makeSearchProcessInstancesPageResponse(total, false, 0, "")
}

func makeSearchProcessInstancesPageResponse(total int64, hasMore bool, itemCount int, endCursor string) *camundav810.SearchProcessInstancesResponse {
	items := make([]camundav810.ProcessInstanceResult, itemCount)
	page := camundav810.SearchQueryPageResponse{
		TotalItems:        total,
		HasMoreTotalItems: hasMore,
	}
	if endCursor != "" {
		cursor := camundav810.EndCursor(endCursor)
		page.EndCursor = &cursor
	}
	return &camundav810.SearchProcessInstancesResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-instances/search", http.StatusOK, "200"),
		JSON200: &camundav810.ProcessInstanceSearchQueryResult{
			Items: items,
			Page:  page,
		},
	}
}

func mockProcessInstanceStateCount(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, state camundav810.ProcessInstanceStateEnum, total int64) {
	m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(func(raw string) bool {
		return processInstanceSearchMatches(raw, processDefinitionKey, tenantID, state)
	})).Return(makeSearchProcessInstancesResponse(total), nil).Once()
}

// mockCappedProcessInstanceStateCount enumerates until a later exact total confirms completion.
func mockCappedProcessInstanceStateCount(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, state camundav810.ProcessInstanceStateEnum) {
	m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(func(raw string) bool {
		return processInstanceSearchMatches(raw, processDefinitionKey, tenantID, state)
	})).Return(makeSearchProcessInstancesPageResponse(1, true, 1, "cursor-1"), nil).Once()
	m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(func(raw string) bool {
		return processInstanceCursorSearchMatches(raw, processDefinitionKey, tenantID, state, "cursor-1")
	})).Return(makeSearchProcessInstancesPageResponse(3, false, 2, ""), nil).Once()
}

func mockProcessInstanceIncidentCount(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, total int64) {
	m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(func(raw string) bool {
		return processInstanceIncidentSearchMatches(raw, processDefinitionKey, tenantID)
	})).Return(makeSearchProcessInstancesResponse(total), nil).Once()
}

// mockProcessDefinitionStats installs all v8.10 stats-count expectations for a
// single process-definition key.
func mockProcessDefinitionStats(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, stats expectedProcessDefinitionStats) {
	mockProcessInstanceStateCount(m, t, processDefinitionKey, tenantID, camundav810.ProcessInstanceStateEnumACTIVE, stats.active)
	mockProcessInstanceStateCount(m, t, processDefinitionKey, tenantID, camundav810.ProcessInstanceStateEnumCOMPLETED, stats.completed)
	mockProcessInstanceStateCount(m, t, processDefinitionKey, tenantID, camundav810.ProcessInstanceStateEnum(domain.StateTerminated), stats.canceled)
	mockProcessInstanceIncidentCount(m, t, processDefinitionKey, tenantID, stats.incidents)
	mockProcessInstanceStateCount(m, t, processDefinitionKey, tenantID, camundav810.ProcessInstanceStateEnumSUSPENDED, stats.suspended)
	mockUnfinishedProcessInstanceCount(m, t, processDefinitionKey, tenantID, stats.unfinished)
}

func processInstanceSearchMatches(raw string, processDefinitionKey, tenantID string, expectedState camundav810.ProcessInstanceStateEnum) bool {
	var body camundav810.SearchProcessInstancesJSONRequestBody
	err := json.Unmarshal([]byte(raw), &body)
	if err != nil || body.Filter == nil || body.Filter.ProcessDefinitionKey == nil || body.Filter.State == nil || body.Page == nil {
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

func processInstanceCursorSearchMatches(raw string, processDefinitionKey, tenantID string, expectedState camundav810.ProcessInstanceStateEnum, after string) bool {
	var body camundav810.SearchProcessInstancesJSONRequestBody
	err := json.Unmarshal([]byte(raw), &body)
	if err != nil || body.Filter == nil || body.Filter.ProcessDefinitionKey == nil || body.Filter.State == nil || body.Page == nil {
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
	if err != nil || page.After == nil || page.Limit == nil {
		return false
	}
	return string(*page.After) == after && *page.Limit == 1000
}

func processInstanceIncidentSearchMatches(raw string, processDefinitionKey, tenantID string) bool {
	var body camundav810.SearchProcessInstancesJSONRequestBody
	err := json.Unmarshal([]byte(raw), &body)
	if err != nil || body.Filter == nil || body.Filter.ProcessDefinitionKey == nil || body.Page == nil || body.Filter.HasIncident == nil || !*body.Filter.HasIncident {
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

type processDefinitionSearchRequest struct {
	Filter struct {
		TenantID        *string `json:"tenantId"`
		IsLatestVersion *bool   `json:"isLatestVersion"`
	} `json:"filter"`
	Page struct {
		After *string `json:"after"`
		From  *int32  `json:"from"`
		Limit *int32  `json:"limit"`
	} `json:"page"`
	Sort []struct {
		Field string `json:"field"`
		Order string `json:"order"`
	} `json:"sort"`
}

func decodeProcessDefinitionSearchRequest(t *testing.T, raw string) processDefinitionSearchRequest {
	t.Helper()

	var body processDefinitionSearchRequest
	require.NoError(t, json.Unmarshal([]byte(raw), &body))
	return body
}

// newHTTPResponse builds a minimal HTTP response for v8.10 process-definition error handling tests.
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

// TestService_GetProcessDefinition_UnfinishedStatistics requires separate display
// buckets and combined evidence without inferring lifecycle, even when observations
// disagree during transitions or counts change after resumption.
func TestService_GetProcessDefinition_UnfinishedStatistics(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		state                         string
		active, suspended, unfinished int64
	}{
		{"stable", "ACTIVE", 2, 3, 5},
		{"supported zero", "DRAINING", 0, 0, 0},
		{"transition missed by separate reads", "DRAINING", 0, 0, 1},
		{"transition counted by both reads", "DRAINING", 1, 1, 1},
		{"suspended draining", "DRAINING", 0, 2, 2},
		{"resumed draining", "DRAINING", 2, 0, 2},
		{"unfamiliar", " future-State ", 0, 2, 2},
		{"omitted", "", 0, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &mockProcessDefinitionClient{}
			result := makeProcessDefinitionResult("proc", "123", 2)
			result.State = camundav810.ProcessDefinitionResultState(tc.state)
			m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(&camundav810.GetProcessDefinitionResponse{
				HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
				JSON200:      &result,
			}, nil).Once()
			mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav810.ProcessInstanceStateEnumACTIVE, tc.active)
			mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav810.ProcessInstanceStateEnumCOMPLETED, 7)
			mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav810.ProcessInstanceStateEnum(domain.StateTerminated), 9)
			mockProcessInstanceIncidentCount(m, t, "123", "tenant-a", 1)
			mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav810.ProcessInstanceStateEnumSUSPENDED, tc.suspended)
			mockUnfinishedProcessInstanceCount(m, t, "123", "tenant-a", tc.unfinished)
			cfg := testConfig()
			cfg.App.Tenant = "tenant-a"
			svc, err := v810.New(cfg, &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
			require.NoError(t, err)
			pd, err := svc.GetProcessDefinition(context.Background(), "123", services.WithStat())
			require.NoError(t, err)
			require.Equal(t, tc.state, pd.State)
			require.NotNil(t, pd.Statistics)
			require.True(t, pd.Statistics.SuspendedCountSupported)
			require.Equal(t, tc.active, pd.Statistics.Active)
			require.Equal(t, tc.suspended, pd.Statistics.Suspended)
			require.NotNil(t, pd.Statistics.Unfinished)
			require.Equal(t, tc.unfinished, *pd.Statistics.Unfinished)
			require.Equal(t, int64(7), pd.Statistics.Completed)
			require.Equal(t, int64(9), pd.Statistics.Canceled)
			require.Equal(t, int64(1), pd.Statistics.Incidents)
			m.AssertNumberOfCalls(t, "SearchProcessInstancesWithBodyWithResponse", 6)
			m.AssertExpectations(t)
		})
	}
}

// mockUnfinishedProcessInstanceCount requires one combined predicate with the
// same definition, tenant and initial page shape as the scalar count requests.
func mockUnfinishedProcessInstanceCount(m *mockProcessDefinitionClient, t *testing.T, key, tenant string, total int64) {
	t.Helper()
	m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(func(raw string) bool {
		return unfinishedProcessInstanceSearchMatches(raw, key, tenant)
	})).Return(makeSearchProcessInstancesResponse(total), nil).Once()
}

// unfinishedProcessInstanceSearchMatches checks the union without accepting a
// broadened filter or silently dropping either unfinished state.
func unfinishedProcessInstanceSearchMatches(raw, key, tenant string) bool {
	var body map[string]any
	if json.Unmarshal([]byte(raw), &body) != nil {
		return false
	}
	filter, ok := body["filter"].(map[string]any)
	if !ok {
		return false
	}
	state, ok := filter["state"].(map[string]any)
	if !ok {
		return false
	}
	states, ok := state["$in"].([]any)
	if !ok || len(states) != 2 || states[0] != "ACTIVE" || states[1] != "SUSPENDED" || len(state) != 1 {
		return false
	}
	if filter["processDefinitionKey"] != key {
		return false
	}
	if (tenant == "" && len(filter) != 2) || (tenant != "" && len(filter) != 3) {
		return false
	}
	if tenant == "" {
		return filter["tenantId"] == nil
	}
	return filter["tenantId"] == tenant
}

// TestService_GetProcessDefinition_UnfinishedPaging verifies exact totals and
// complete capped enumeration, rejecting incomplete observations rather than
// publishing a partial count usable by cleanup; successful enrichment retains lifecycle.
func TestService_GetProcessDefinition_UnfinishedPaging(t *testing.T) {
	type countPage struct {
		total  int64
		capped bool
		items  int
		cursor string
		after  string
		from   int32
	}
	for _, tc := range []struct {
		name  string
		pages []countPage
		want  int64
		fail  bool
	}{
		{name: "exact total avoids traversal", pages: []countPage{{total: 5, items: 1, cursor: "c1"}}, want: 5},
		{name: "exact zero ignores cursor", pages: []countPage{{cursor: "c1"}}},
		{name: "capped cursor then final empty", pages: []countPage{
			{total: 1, capped: true, items: 1, cursor: "c1"},
			{total: 1, capped: true, items: 2, cursor: "c2", after: "c1"},
			{total: 1, capped: true, after: "c2"},
		}, want: 3},
		{name: "final empty cursor does not imply continuation", pages: []countPage{
			{capped: true, items: 1, cursor: "c1"},
			{capped: true, cursor: "c2", after: "c1"},
		}, want: 1},
		{name: "capped offset fallback", pages: []countPage{
			{total: 1, capped: true, items: 1},
			{total: 1, capped: true, items: 2, from: 1},
			{total: 1, capped: true, from: 3},
		}, want: 3},
		{name: "sparse advancing page below known total", pages: []countPage{
			{total: 2, capped: true, items: 1, cursor: "c1"},
			{total: 2, capped: true, cursor: "c2", after: "c1"},
			{total: 2, capped: true, items: 2, cursor: "c3", after: "c2"},
			{total: 2, capped: true, after: "c3"},
		}, want: 3},
		{name: "repeated cursor", pages: []countPage{
			{capped: true, items: 1, cursor: "c1"},
			{capped: true, items: 1, cursor: "c1", after: "c1"},
		}, fail: true},
		{name: "cursor cycle", pages: []countPage{
			{capped: true, items: 1, cursor: "c1"},
			{capped: true, items: 1, cursor: "c2", after: "c1"},
			{capped: true, items: 1, cursor: "c1", after: "c2"},
		}, fail: true},
		{name: "cursor disappears on nonempty page", pages: []countPage{
			{capped: true, items: 1, cursor: "c1"},
			{capped: true, items: 1, after: "c1"},
		}, fail: true},
		{name: "empty before lower bound without continuation", pages: []countPage{
			{total: 3, capped: true, items: 1, cursor: "c1"},
			{total: 3, capped: true, after: "c1"},
		}, fail: true},
		{name: "empty before lower bound stalled cursor", pages: []countPage{
			{total: 3, capped: true, items: 1, cursor: "c1"},
			{total: 3, capped: true, cursor: "c1", after: "c1"},
		}, fail: true},
		{name: "initial empty capped observation", pages: []countPage{{capped: true}}, fail: true},
		{name: "capped flag and cursor alone are indeterminate", pages: []countPage{{capped: true, cursor: "c1"}}, fail: true},
		{name: "sparse exact observation", pages: []countPage{
			{total: 2, capped: true, items: 1, cursor: "c1"},
			{total: 3, cursor: "c2", after: "c1"},
			{total: 3, items: 2, after: "c2"},
		}, want: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &mockProcessDefinitionClient{}
			result := makeProcessDefinitionResult("proc", "123", 2)
			result.State = "DRAINING"
			m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(&camundav810.GetProcessDefinitionResponse{
				HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
				JSON200:      &result,
			}, nil).Once()
			mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumACTIVE, 2)
			mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumCOMPLETED, 7)
			mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnum(domain.StateTerminated), 9)
			mockProcessInstanceIncidentCount(m, t, "123", "", 1)
			mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumSUSPENDED, 3)
			for i, page := range tc.pages {
				m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(func(raw string) bool {
					return unfinishedProcessInstanceSearchMatches(raw, "123", "")
				})).Run(func(args mock.Arguments) {
					var body struct {
						Page map[string]any `json:"page"`
					}
					require.NoError(t, json.Unmarshal([]byte(args.String(2)), &body))
					limit := 1000
					if i == 0 {
						limit = 1
					}
					expected := map[string]any{"limit": float64(limit)}
					if page.after != "" {
						expected["after"] = page.after
					} else {
						expected["from"] = float64(page.from)
					}
					require.Equal(t, expected, body.Page)
				}).Return(makeSearchProcessInstancesPageResponse(page.total, page.capped, page.items, page.cursor), nil).Once()
			}
			svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
			require.NoError(t, err)
			pd, err := svc.GetProcessDefinition(context.Background(), "123", services.WithStat())
			if tc.fail {
				require.ErrorIs(t, err, domain.ErrMalformedResponse)
				require.Equal(t, domain.ProcessDefinition{}, pd)
			} else {
				require.NoError(t, err)
				require.Equal(t, "DRAINING", pd.State)
				require.NotNil(t, pd.Statistics)
				require.NotNil(t, pd.Statistics.Unfinished)
				require.Equal(t, tc.want, *pd.Statistics.Unfinished)
			}
			m.AssertNumberOfCalls(t, "SearchProcessInstancesWithBodyWithResponse", 5+len(tc.pages))
			m.AssertExpectations(t)
		})
	}
}

// TestService_GetProcessDefinition_UnfinishedReadFailures ensures every required
// observation fails atomically and retains the original error classification.
func TestService_GetProcessDefinition_UnfinishedReadFailures(t *testing.T) {
	for _, bucket := range []string{"suspended", "unfinished", "unfinished continuation"} {
		for _, failure := range []string{"transport", "HTTP", "payload"} {
			t.Run(bucket+"/"+failure, func(t *testing.T) {
				m := &mockProcessDefinitionClient{}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(&camundav810.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}, nil).Once()
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumACTIVE, 2)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumCOMPLETED, 7)
				mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnum(domain.StateTerminated), 9)
				mockProcessInstanceIncidentCount(m, t, "123", "", 1)
				matches := func(raw string) bool {
					return processInstanceSearchMatches(raw, "123", "", camundav810.ProcessInstanceStateEnumSUSPENDED)
				}
				if bucket != "suspended" {
					mockProcessInstanceStateCount(m, t, "123", "", camundav810.ProcessInstanceStateEnumSUSPENDED, 3)
					matches = func(raw string) bool { return unfinishedProcessInstanceSearchMatches(raw, "123", "") }
				}
				if bucket == "unfinished continuation" {
					m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(matches)).Return(makeSearchProcessInstancesPageResponse(1, true, 1, "c1"), nil).Once()
				}
				response := makeSearchProcessInstancesResponse(0)
				var returnedErr error
				expectedErr := domain.ErrMalformedResponse
				switch failure {
				case "transport":
					returnedErr = errors.New("count unavailable")
					expectedErr = returnedErr
					response = nil
				case "HTTP":
					response.HTTPResponse = newHTTPResponse(http.MethodPost, "https://example.com/v2/process-instances/search", http.StatusInternalServerError, "500")
					expectedErr = domain.ErrInternal
				case "payload":
					response.JSON200 = nil
				}
				m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(matches)).Return(response, returnedErr).Once()
				svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
				require.NoError(t, err)
				pd, err := svc.GetProcessDefinition(context.Background(), "123", services.WithStat())
				require.ErrorIs(t, err, expectedErr)
				require.Nil(t, pd.Statistics)
				m.AssertExpectations(t)
			})
		}
	}
}

// TestService_GetProcessDefinition_UnfinishedMissingKey refuses an unscoped
// count request when a malformed definition response lacks its identity.
func TestService_GetProcessDefinition_UnfinishedMissingKey(t *testing.T) {
	m := &mockProcessDefinitionClient{}
	m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(&camundav810.GetProcessDefinitionResponse{
		HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
		JSON200:      new(makeProcessDefinitionResult("proc", "", 2)),
	}, nil).Once()
	svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
	require.NoError(t, err)
	pd, err := svc.GetProcessDefinition(context.Background(), "123", services.WithStat())
	require.ErrorIs(t, err, domain.ErrMalformedResponse)
	require.Nil(t, pd.Statistics)
	m.AssertNumberOfCalls(t, "SearchProcessInstancesWithBodyWithResponse", 0)
	m.AssertExpectations(t)
}

// TestService_ProcessDefinitionLifecycle preserves each supplied observation through
// lookup and the serialized search decoder, without lifecycle-specific requests.
func TestService_ProcessDefinitionLifecycle(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, field, want string }{
		{"active", `,"state":"ACTIVE"`, "ACTIVE"},
		{"draining", `,"state":"DRAINING"`, "DRAINING"},
		{"deleted", `,"state":"DELETED"`, "DELETED"},
		{"unfamiliar verbatim", `,"state":" future-State "`, " future-State "},
		{"omitted", "", ""},
		{"null", `,"state":null`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"processDefinitionKey":"123","processDefinitionId":"proc","version":2,"tenantId":"tenant"` + tc.field + `}`)
			var item camundav810.ProcessDefinitionResult
			require.NoError(t, json.Unmarshal(body, &item))
			searchBody := []byte(`{"items":[` + string(body) + `],"page":{"totalItems":1,"hasMoreTotalItems":false}}`)
			var search camundav810.ProcessDefinitionSearchQueryResult
			require.NoError(t, json.Unmarshal(searchBody, &search))
			m := &mockProcessDefinitionClient{}
			m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(&camundav810.GetProcessDefinitionResponse{
				HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
				Body:         body, JSON200: &item,
			}, nil).Once()
			m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(&camundav810.SearchProcessDefinitionsResponse{
				HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions/search", http.StatusOK, "200"),
				Body:         searchBody, JSON200: &search,
			}, nil).Once()
			svc, err := v810.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v810.WithClientCamunda(m))
			require.NoError(t, err)
			lookup, err := svc.GetProcessDefinition(context.Background(), "123")
			require.NoError(t, err)
			items, err := svc.SearchProcessDefinitions(context.Background(), domain.ProcessDefinitionFilter{}, 10)
			require.NoError(t, err)
			require.Len(t, items, 1)
			for _, got := range []domain.ProcessDefinition{lookup, items[0]} {
				require.Equal(t, "123", got.Key)
				require.Equal(t, tc.want, got.State)
				raw, err := json.Marshal(got)
				require.NoError(t, err)
				var object map[string]any
				require.NoError(t, json.Unmarshal(raw, &object))
				if tc.want == "" {
					require.NotContains(t, object, "state")
				} else {
					require.Equal(t, tc.want, object["state"])
				}
			}
			m.AssertNumberOfCalls(t, "SearchProcessInstancesWithBodyWithResponse", 0)
			m.AssertExpectations(t)
		})
	}
}
