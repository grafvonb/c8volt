// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package v89_test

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
	camundav89 "github.com/grafvonb/c8volt/internal/clients/camunda/v89/camunda"
	"github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	v89 "github.com/grafvonb/c8volt/internal/services/processdefinition/v89"
	"github.com/grafvonb/c8volt/testx/activitysink"
	activitylogging "github.com/grafvonb/c8volt/toolx/logging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockProcessDefinitionClient struct {
	mock.Mock
}

func (m *mockProcessDefinitionClient) SearchProcessDefinitionsWithBodyWithResponse(ctx context.Context, contentType string, body io.Reader, reqEditors ...camundav89.RequestEditorFn) (*camundav89.SearchProcessDefinitionsResponse, error) {
	rawBody, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	args := m.Called(ctx, contentType, string(rawBody))
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav89.SearchProcessDefinitionsResponse), args.Error(1)
}

func (m *mockProcessDefinitionClient) GetProcessDefinitionWithResponse(ctx context.Context, key string, reqEditors ...camundav89.RequestEditorFn) (*camundav89.GetProcessDefinitionResponse, error) {
	args := m.Called(ctx, key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav89.GetProcessDefinitionResponse), args.Error(1)
}

func (m *mockProcessDefinitionClient) GetProcessDefinitionXMLWithResponse(ctx context.Context, key string, reqEditors ...camundav89.RequestEditorFn) (*camundav89.GetProcessDefinitionXMLResponse, error) {
	args := m.Called(ctx, key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav89.GetProcessDefinitionXMLResponse), args.Error(1)
}

func (m *mockProcessDefinitionClient) SearchProcessInstancesWithBodyWithResponse(ctx context.Context, contentType string, body io.Reader, reqEditors ...camundav89.RequestEditorFn) (*camundav89.SearchProcessInstancesResponse, error) {
	rawBody, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	args := m.Called(ctx, contentType, string(rawBody))
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*camundav89.SearchProcessInstancesResponse), args.Error(1)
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
				resp := &camundav89.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
					Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
					JSON200:      &camundav89.ProcessDefinitionSearchQueryResult{},
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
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
				resp := &camundav89.SearchProcessDefinitionsResponse{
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
				resp := &camundav89.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
			},
			expectedError: domain.ErrMalformedResponse,
		},
		{
			name: "Client error",
			setupMock: func(m *mockProcessDefinitionClient) {
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return((*camundav89.SearchProcessDefinitionsResponse)(nil), mockErr)
			},
			expectedError: mockErr,
		},
		{
			name: "Stats requested",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav89.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
					JSON200:      &camundav89.ProcessDefinitionSearchQueryResult{},
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
				mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnumACTIVE, 10)
				mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnumCOMPLETED, 20)
				mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnum(domain.StateTerminated), 30)
				mockProcessInstanceIncidentCount(m, t, "123", "", 4)
			},
			opts: []services.CallOption{services.WithStat()},
			assertResult: func(t *testing.T, defs []domain.ProcessDefinition) {
				require.NotNil(t, defs[0].Statistics)
				assert.Equal(t, int64(10), defs[0].Statistics.Active)
				assert.Equal(t, int64(20), defs[0].Statistics.Completed)
				assert.Equal(t, int64(30), defs[0].Statistics.Canceled)
				assert.Equal(t, int64(4), defs[0].Statistics.Incidents)
				assert.True(t, defs[0].Statistics.IncidentCountSupported)
				assert.False(t, defs[0].Statistics.SuspendedCountSupported)
				assert.Zero(t, defs[0].Statistics.Suspended)
				assert.Nil(t, defs[0].Statistics.Unfinished)
			},
		},
		{
			name: "Stats capped total falls back to cursor paging",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav89.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
					JSON200:      &camundav89.ProcessDefinitionSearchQueryResult{},
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
				mockCappedProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnumACTIVE)
				mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnumCOMPLETED, 20)
				mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnum(domain.StateTerminated), 30)
				mockProcessInstanceIncidentCount(m, t, "123", "", 4)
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
				resp := &camundav89.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
					JSON200:      &camundav89.ProcessDefinitionSearchQueryResult{},
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
				m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return((*camundav89.SearchProcessInstancesResponse)(nil), mockErr)
			},
			opts:          []services.CallOption{services.WithStat()},
			expectedError: mockErr,
		},
		{
			name: "Stats missing payload fails",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav89.SearchProcessDefinitionsResponse{
					HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
					Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
					JSON200:      &camundav89.ProcessDefinitionSearchQueryResult{},
				}
				m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
				m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(&camundav89.SearchProcessInstancesResponse{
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

			svc, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(m))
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
// verifies v8.9 asks Camunda for the strongest stable order and still protects
// callers from shuffled backend results.
func TestService_SearchProcessDefinitions_RequestsCanonicalSortAndNormalizesResults(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav89.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body: []byte(`{"items":[` +
			`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"202","resourceName":"order.bpmn","tenantId":"tenant-b","version":9,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-invoice","processDefinitionId":"invoice","processDefinitionKey":"10","resourceName":"invoice.bpmn","tenantId":"tenant-a","version":4,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-invoice","processDefinitionId":"invoice","processDefinitionKey":"2","resourceName":"invoice.bpmn","tenantId":"tenant-a","version":4,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"111","resourceName":"order.bpmn","tenantId":"tenant-a","version":9,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"112","resourceName":"order.bpmn","tenantId":"tenant-a","version":10,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-alpha","processDefinitionId":"alpha","processDefinitionKey":"301","resourceName":"alpha.bpmn","tenantId":"tenant-b","version":1,"versionTag":"tag"}` +
			`],"page":{"hasMoreTotalItems":false,"totalItems":6}}`),
		JSON200: &camundav89.ProcessDefinitionSearchQueryResult{},
	}

	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).
		Run(func(args mock.Arguments) {
			body := decodeProcessDefinitionSearchRequest(t, args.String(2))
			assertV89ProcessDefinitionSort(t, body.Sort, []expectedV89Sort{
				{field: "tenantId", order: "ASC"},
				{field: "processDefinitionId", order: "ASC"},
				{field: "version", order: "DESC"},
				{field: "processDefinitionKey", order: "ASC"},
			})
		}).
		Return(resp, nil)

	svc, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(m))
	require.NoError(t, err)

	defs, err := svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25, services.WithIgnoreTenant())

	require.NoError(t, err)
	require.Len(t, defs, 6)
	assert.Equal(t, []string{"10", "2", "112", "111", "301", "202"}, processDefinitionKeys(defs))
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsWithStat_PreservesCanonicalOrderAndStatisticsByKey
// verifies v8.9 attaches statistics to the matching definitions before final
// canonical sorting, so stats cannot reorder rows or drift across keys.
func TestService_SearchProcessDefinitionsWithStat_PreservesCanonicalOrderAndStatisticsByKey(t *testing.T) {
	ctx := context.Background()
	expectedKeys := []string{"10", "2", "112", "111", "301", "202"}
	makeResp := func() *camundav89.SearchProcessDefinitionsResponse {
		return &camundav89.SearchProcessDefinitionsResponse{
			HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
			Body: []byte(`{"items":[` +
				`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"202","resourceName":"order.bpmn","tenantId":"tenant-b","version":9,"versionTag":"tag"},` +
				`{"hasStartForm":false,"name":"name-invoice","processDefinitionId":"invoice","processDefinitionKey":"10","resourceName":"invoice.bpmn","tenantId":"tenant-a","version":4,"versionTag":"tag"},` +
				`{"hasStartForm":false,"name":"name-invoice","processDefinitionId":"invoice","processDefinitionKey":"2","resourceName":"invoice.bpmn","tenantId":"tenant-a","version":4,"versionTag":"tag"},` +
				`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"111","resourceName":"order.bpmn","tenantId":"tenant-a","version":9,"versionTag":"tag"},` +
				`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"112","resourceName":"order.bpmn","tenantId":"tenant-a","version":10,"versionTag":"tag"},` +
				`{"hasStartForm":false,"name":"name-alpha","processDefinitionId":"alpha","processDefinitionKey":"301","resourceName":"alpha.bpmn","tenantId":"tenant-b","version":1,"versionTag":"tag"}` +
				`],"page":{"hasMoreTotalItems":false,"totalItems":6}}`),
			JSON200: &camundav89.ProcessDefinitionSearchQueryResult{},
		}
	}

	mNoStat := &mockProcessDefinitionClient{}
	mNoStat.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(makeResp(), nil)
	svcNoStat, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(mNoStat))
	require.NoError(t, err)

	defsNoStat, err := svcNoStat.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25, services.WithIgnoreTenant())
	require.NoError(t, err)
	assert.Equal(t, expectedKeys, processDefinitionKeys(defsNoStat))
	mNoStat.AssertExpectations(t)

	mWithStat := &mockProcessDefinitionClient{}
	mWithStat.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(makeResp(), nil)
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
	svcWithStat, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(mWithStat))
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
	resp := &camundav89.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
		JSON200:      &camundav89.ProcessDefinitionSearchQueryResult{},
	}
	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
	mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnumACTIVE, 10)
	mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnumCOMPLETED, 20)
	mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnum(domain.StateTerminated), 30)
	mockProcessInstanceIncidentCount(m, t, "123", "", 4)

	svc, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(m))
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

// TestService_SearchProcessDefinitionsLatestForcesLatest preserves latest selection and unsupported suspended statistics.
func TestService_SearchProcessDefinitionsLatestForcesLatest(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav89.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":1,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
		JSON200:      &camundav89.ProcessDefinitionSearchQueryResult{},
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
			require.Len(t, body.Sort, 2)
			assert.Equal(t, "tenantId", body.Sort[0].Field)
			assert.Equal(t, "processDefinitionId", body.Sort[1].Field)
		}).
		Return(resp, nil)
	mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnumACTIVE, 3)
	mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnumCOMPLETED, 4)
	mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnum(domain.StateTerminated), 5)
	mockProcessInstanceIncidentCount(m, t, "123", "", 0)

	svc, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(m))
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
	assert.False(t, defs[0].Statistics.SuspendedCountSupported)
	assert.Zero(t, defs[0].Statistics.Suspended)
	assert.Nil(t, defs[0].Statistics.Unfinished)
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsPage_LatestUsesNativeFilterSortAndCursorMetadata
// verifies v8.9 latest pages use native latest filtering, tenant/process
// backend ordering, cursor paging, and continuation metadata across pages.
func TestService_SearchProcessDefinitionsPage_LatestUsesNativeFilterSortAndCursorMetadata(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}
	firstResp := &camundav89.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body: []byte(`{"items":[` +
			`{"hasStartForm":false,"name":"name-invoice","processDefinitionId":"invoice","processDefinitionKey":"201","resourceName":"invoice.bpmn","tenantId":"tenant-b","version":4,"versionTag":"tag"},` +
			`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"101","resourceName":"order.bpmn","tenantId":"tenant-a","version":3,"versionTag":"tag"}` +
			`],"page":{"endCursor":"cursor-1","hasMoreTotalItems":true,"totalItems":10000}}`),
		JSON200: &camundav89.ProcessDefinitionSearchQueryResult{},
	}
	secondResp := &camundav89.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body: []byte(`{"items":[` +
			`{"hasStartForm":false,"name":"name-order","processDefinitionId":"order","processDefinitionKey":"202","resourceName":"order.bpmn","tenantId":"tenant-b","version":2,"versionTag":"tag"}` +
			`],"page":{"endCursor":"cursor-2","hasMoreTotalItems":false,"totalItems":3}}`),
		JSON200: &camundav89.ProcessDefinitionSearchQueryResult{},
	}

	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).
		Run(func(args mock.Arguments) {
			body := decodeProcessDefinitionSearchRequest(t, args.String(2))
			assertV89LatestProcessDefinitionSearchBody(t, body, "", 2)
		}).
		Return(firstResp, nil).
		Once()
	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).
		Run(func(args mock.Arguments) {
			body := decodeProcessDefinitionSearchRequest(t, args.String(2))
			assertV89LatestProcessDefinitionSearchBody(t, body, "cursor-1", 2)
		}).
		Return(secondResp, nil).
		Once()

	svc, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(m))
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

// TestService_SearchProcessDefinitions_IncidentSearchIncludesTenantFilterWhenConfigured preserves tenant-scoped counts without adding suspension queries.
func TestService_SearchProcessDefinitions_IncidentSearchIncludesTenantFilterWhenConfigured(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav89.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant-a","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
		JSON200:      &camundav89.ProcessDefinitionSearchQueryResult{},
	}
	m.On("SearchProcessDefinitionsWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(resp, nil)
	mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav89.ProcessInstanceStateEnumACTIVE, 5)
	mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav89.ProcessInstanceStateEnumCOMPLETED, 6)
	mockProcessInstanceStateCount(m, t, "123", "tenant-a", camundav89.ProcessInstanceStateEnum(domain.StateTerminated), 7)
	mockProcessInstanceIncidentCount(m, t, "123", "tenant-a", 3)

	cfg := testConfig()
	cfg.App.Tenant = "tenant-a"
	svc, err := v89.New(cfg, &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(m))
	require.NoError(t, err)

	defs, err := svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25, services.WithStat())
	require.NoError(t, err)
	require.Len(t, defs, 1)
	require.NotNil(t, defs[0].Statistics)
	assert.Equal(t, int64(3), defs[0].Statistics.Incidents)
	assert.True(t, defs[0].Statistics.IncidentCountSupported)
	assert.False(t, defs[0].Statistics.SuspendedCountSupported)
	assert.Zero(t, defs[0].Statistics.Suspended)
	assert.Nil(t, defs[0].Statistics.Unfinished)
	m.AssertExpectations(t)
}

func TestService_SearchProcessDefinitions_IncludesTenantFilterWhenConfigured(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}

	resp := &camundav89.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant-a","version":2,"versionTag":"tag"}],"page":{"hasMoreTotalItems":false,"totalItems":1}}`),
		JSON200:      &camundav89.ProcessDefinitionSearchQueryResult{},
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
	svc, err := v89.New(cfg, &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(m))
	require.NoError(t, err)

	_, err = svc.SearchProcessDefinitions(ctx, domain.ProcessDefinitionFilter{}, 25)
	require.NoError(t, err)
	m.AssertExpectations(t)
}

// TestService_SearchProcessDefinitionsPage_UsesNativePageMetadata protects cursor continuation for process-definition discovery.
func TestService_SearchProcessDefinitionsPage_UsesNativePageMetadata(t *testing.T) {
	ctx := context.Background()
	m := &mockProcessDefinitionClient{}
	resp := &camundav89.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"123","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"endCursor":"cursor-next","hasMoreTotalItems":true,"totalItems":10000}}`),
		JSON200:      &camundav89.ProcessDefinitionSearchQueryResult{},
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

	svc, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(m))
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
	resp := &camundav89.SearchProcessDefinitionsResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-definitions", http.StatusOK, "200 OK"),
		Body:         []byte(`{"items":[{"hasStartForm":false,"name":"name-proc","processDefinitionId":"proc","processDefinitionKey":"125","resourceName":"proc.bpmn","tenantId":"tenant","version":2,"versionTag":"tag"}],"page":{"endCursor":"cursor-final","hasMoreTotalItems":false,"totalItems":3}}`),
		JSON200:      &camundav89.ProcessDefinitionSearchQueryResult{},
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

	svc, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(m))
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
				resp := &camundav89.GetProcessDefinitionResponse{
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
				resp := &camundav89.GetProcessDefinitionResponse{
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
				resp := &camundav89.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedError: domain.ErrMalformedResponse,
		},
		{
			name: "Stats requested",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav89.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
				mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnumACTIVE, 5)
				mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnumCOMPLETED, 15)
				mockProcessInstanceStateCount(m, t, "123", "", camundav89.ProcessInstanceStateEnum(domain.StateTerminated), 25)
				mockProcessInstanceIncidentCount(m, t, "123", "", 9)
			},
			opts: []services.CallOption{services.WithStat()},
			assertResult: func(t *testing.T, pd domain.ProcessDefinition) {
				require.NotNil(t, pd.Statistics)
				assert.Equal(t, int64(5), pd.Statistics.Active)
				assert.Equal(t, int64(15), pd.Statistics.Completed)
				assert.Equal(t, int64(25), pd.Statistics.Canceled)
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
				resp := &camundav89.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
				m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return((*camundav89.SearchProcessInstancesResponse)(nil), mockErr)
			},
			opts:          []services.CallOption{services.WithStat()},
			expectedError: mockErr,
		},
		{
			name: "Stats missing payload fails",
			setupMock: func(m *mockProcessDefinitionClient) {
				resp := &camundav89.GetProcessDefinitionResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123", http.StatusOK, "200"),
					JSON200:      new(makeProcessDefinitionResult("proc", "123", 2)),
				}
				m.On("GetProcessDefinitionWithResponse", mock.Anything, "123").Return(resp, nil)
				m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.Anything).Return(&camundav89.SearchProcessInstancesResponse{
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

			svc, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(m))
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
				resp := &camundav89.GetProcessDefinitionXMLResponse{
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
				resp := &camundav89.GetProcessDefinitionXMLResponse{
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
				resp := &camundav89.GetProcessDefinitionXMLResponse{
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
				resp := &camundav89.GetProcessDefinitionXMLResponse{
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
				resp := &camundav89.GetProcessDefinitionXMLResponse{
					HTTPResponse: newHTTPResponse(http.MethodGet, "https://example.com/v2/process-definitions/123/xml", http.StatusOK, "200"),
				}
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return(resp, nil)
			},
			expectedError: domain.ErrMalformedResponse,
		},
		{
			name: "Client error",
			setupMock: func(m *mockProcessDefinitionClient) {
				m.On("GetProcessDefinitionXMLWithResponse", mock.Anything, "123").Return((*camundav89.GetProcessDefinitionXMLResponse)(nil), mockErr)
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

			svc, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(m))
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
	svc, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)), v89.WithClientCamunda(mc))
	require.NoError(t, err)
	require.Equal(t, mc, svc.ClientCamunda())

	v89.WithClientCamunda(nil)(svc)
	require.Equal(t, mc, svc.ClientCamunda())
}

func TestService_WithLogger(t *testing.T) {
	svc, err := v89.New(testConfig(), &http.Client{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	v89.WithLogger(logger)(svc)
	require.Equal(t, logger, svc.Logger())

	v89.WithLogger(nil)(svc)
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

func makeProcessDefinitionResult(id, key string, version int32) camundav89.ProcessDefinitionResult {
	return camundav89.ProcessDefinitionResult{
		ProcessDefinitionId:  id,
		ProcessDefinitionKey: key,
		Name:                 new("name-" + id),
		Version:              version,
		TenantId:             "tenant",
		VersionTag:           new("tag"),
	}
}

type expectedV89Sort struct {
	field string
	order string
}

// expectedProcessDefinitionStats groups the four count buckets attached during
// process-definition statistics enrichment.
type expectedProcessDefinitionStats struct {
	active    int64
	completed int64
	canceled  int64
	incidents int64
}

// assertV89ProcessDefinitionSort checks the exact Camunda sort tuple used to
// stabilize v8.9 process-definition paging.
func assertV89ProcessDefinitionSort(t *testing.T, got []struct {
	Field string `json:"field"`
	Order string `json:"order"`
}, want []expectedV89Sort) {
	t.Helper()

	require.Len(t, got, len(want))
	for i, expected := range want {
		assert.Equal(t, expected.field, got[i].Field)
		assert.Equal(t, expected.order, got[i].Order)
	}
}

// assertV89LatestProcessDefinitionSearchBody checks the native latest request
// shape required for stable v8.9 cursor paging.
func assertV89LatestProcessDefinitionSearchBody(t *testing.T, body processDefinitionSearchRequest, after string, limit int32) {
	t.Helper()

	require.NotNil(t, body.Filter.IsLatestVersion)
	assert.True(t, *body.Filter.IsLatestVersion)
	assertV89ProcessDefinitionSort(t, body.Sort, []expectedV89Sort{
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

func makeSearchProcessInstancesResponse(total int64) *camundav89.SearchProcessInstancesResponse {
	return makeSearchProcessInstancesPageResponse(total, false, 0, "")
}

func makeSearchProcessInstancesPageResponse(total int64, hasMore bool, itemCount int, endCursor string) *camundav89.SearchProcessInstancesResponse {
	items := make([]camundav89.ProcessInstanceResult, itemCount)
	page := camundav89.SearchQueryPageResponse{
		TotalItems:        total,
		HasMoreTotalItems: hasMore,
	}
	if endCursor != "" {
		cursor := camundav89.EndCursor(endCursor)
		page.EndCursor = &cursor
	}
	return &camundav89.SearchProcessInstancesResponse{
		HTTPResponse: newHTTPResponse(http.MethodPost, "https://example.com/v2/process-instances/search", http.StatusOK, "200"),
		JSON200: &camundav89.ProcessInstanceSearchQueryResult{
			Items: items,
			Page:  page,
		},
	}
}

func mockProcessInstanceStateCount(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, state camundav89.ProcessInstanceStateEnum, total int64) {
	m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(func(raw string) bool {
		return processInstanceSearchMatches(raw, processDefinitionKey, tenantID, state)
	})).Return(makeSearchProcessInstancesResponse(total), nil).Once()
}

func mockCappedProcessInstanceStateCount(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, state camundav89.ProcessInstanceStateEnum) {
	m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(func(raw string) bool {
		return processInstanceSearchMatches(raw, processDefinitionKey, tenantID, state)
	})).Return(makeSearchProcessInstancesPageResponse(10000, true, 1, "cursor-1"), nil).Once()
	m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(func(raw string) bool {
		return processInstanceCursorSearchMatches(raw, processDefinitionKey, tenantID, state, "cursor-1")
	})).Return(makeSearchProcessInstancesPageResponse(10000, true, 2, ""), nil).Once()
}

func mockProcessInstanceIncidentCount(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, total int64) {
	m.On("SearchProcessInstancesWithBodyWithResponse", mock.Anything, "application/json", mock.MatchedBy(func(raw string) bool {
		return processInstanceIncidentSearchMatches(raw, processDefinitionKey, tenantID)
	})).Return(makeSearchProcessInstancesResponse(total), nil).Once()
}

// mockProcessDefinitionStats installs all v8.9 stats-count expectations for a
// single process-definition key.
func mockProcessDefinitionStats(m *mockProcessDefinitionClient, t *testing.T, processDefinitionKey, tenantID string, stats expectedProcessDefinitionStats) {
	mockProcessInstanceStateCount(m, t, processDefinitionKey, tenantID, camundav89.ProcessInstanceStateEnumACTIVE, stats.active)
	mockProcessInstanceStateCount(m, t, processDefinitionKey, tenantID, camundav89.ProcessInstanceStateEnumCOMPLETED, stats.completed)
	mockProcessInstanceStateCount(m, t, processDefinitionKey, tenantID, camundav89.ProcessInstanceStateEnum(domain.StateTerminated), stats.canceled)
	mockProcessInstanceIncidentCount(m, t, processDefinitionKey, tenantID, stats.incidents)
}

func processInstanceSearchMatches(raw string, processDefinitionKey, tenantID string, expectedState camundav89.ProcessInstanceStateEnum) bool {
	var body camundav89.SearchProcessInstancesJSONRequestBody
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

func processInstanceCursorSearchMatches(raw string, processDefinitionKey, tenantID string, expectedState camundav89.ProcessInstanceStateEnum, after string) bool {
	var body camundav89.SearchProcessInstancesJSONRequestBody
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
	if err != nil || page.Limit == nil {
		return false
	}
	return string(page.After) == after && *page.Limit == 1000
}

func processInstanceIncidentSearchMatches(raw string, processDefinitionKey, tenantID string) bool {
	var body camundav89.SearchProcessInstancesJSONRequestBody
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

// newHTTPResponse builds a minimal HTTP response for v8.9 process-definition error handling tests.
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
