// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package c8volt

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/grafvonb/c8volt/c8volt/element"
	"github.com/grafvonb/c8volt/c8volt/ferrors"
	"github.com/grafvonb/c8volt/c8volt/incident"
	"github.com/grafvonb/c8volt/c8volt/job"
	"github.com/grafvonb/c8volt/c8volt/ops"
	"github.com/grafvonb/c8volt/c8volt/process"
	"github.com/grafvonb/c8volt/c8volt/tenant"
	"github.com/grafvonb/c8volt/config"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/require"
)

type clientTestRoundTripFunc func(*http.Request) (*http.Response, error)

func (f clientTestRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// TestNew_V89WiresSupportedRuntime ensures the top-level client factory wires
// every facade for the newest supported runtime. The calls intentionally fail
// through a local transport, but reaching those methods proves the v8.9
// services were constructed instead of rejected as unsupported.
func TestNew_V89WiresSupportedRuntime(t *testing.T) {
	t.Parallel()

	cfg := config.New()
	cfg.App.CamundaVersion = toolx.V89
	cfg.APIs.Camunda.BaseURL = "http://localhost:8080/v2"
	transportErr := errors.New("test transport blocked")

	cli, err := New(
		WithConfig(cfg),
		WithHTTPClient(&http.Client{Transport: clientTestRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, transportErr
		})}),
		WithLogger(slog.Default()),
	)

	require.NoError(t, err)
	require.NotNil(t, cli)

	got, err := cli.SearchProcessInstances(context.Background(), process.ProcessInstanceFilter{}, 1)
	require.Error(t, err)
	require.Empty(t, got.Items)

	// Command code receives the top-level facade, so process capabilities must
	// survive the c8volt.API embedding boundary.
	gotOrphans, err := cli.DiscoverOrphanProcessInstances(context.Background(), process.OrphanDiscoveryRequest{})
	require.Error(t, err)
	require.Empty(t, gotOrphans.Items)

	_, err = cli.GetResource(context.Background(), "resource-id-123")
	require.Error(t, err)

	gotTenants, err := cli.SearchTenants(context.Background(), tenant.TenantFilter{})
	require.Error(t, err)
	require.Empty(t, gotTenants.Items)
	require.IsType(t, tenant.Tenants{}, gotTenants)

	gotPurge, err := cli.PurgeOrphanProcessInstances(context.Background(), ops.OrphanPurgeRequest{
		CommandName: "ops purge orphan-process-instances",
		DryRun:      true,
	})
	require.Error(t, err)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)
	require.Equal(t, "ops purge orphan-process-instances", gotPurge.Request.CommandName)
}

// TestNew_V810WiresCompleteNativeRuntime proves the top-level facade can
// construct every V810-aware service family without falling back to unsupported
// bootstrap behavior.
func TestNew_V810WiresCompleteNativeRuntime(t *testing.T) {
	t.Parallel()

	cfg := config.New()
	cfg.App.CamundaVersion = toolx.V810
	cfg.APIs.Camunda.BaseURL = "http://localhost:8080/v2"
	transportErr := errors.New("test transport blocked")

	cli, err := New(
		WithConfig(cfg),
		WithHTTPClient(&http.Client{Transport: clientTestRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, transportErr
		})}),
		WithLogger(slog.Default()),
	)

	require.NoError(t, err)
	require.NotNil(t, cli)

	caps, err := cli.Capabilities(context.Background())
	require.NoError(t, err)
	require.Equal(t, "8.10", caps.CamundaVersion)

	_, err = cli.GetClusterTopology(context.Background())
	require.Error(t, err)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	gotDefinitions, err := cli.SearchProcessDefinitions(context.Background(), process.ProcessDefinitionFilter{})
	require.Error(t, err)
	require.Empty(t, gotDefinitions.Items)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	gotInstances, err := cli.SearchProcessInstances(context.Background(), process.ProcessInstanceFilter{}, 1)
	require.Error(t, err)
	require.Empty(t, gotInstances.Items)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	gotVariables, err := cli.SearchProcessInstanceVariables(context.Background(), "2251799813685249")
	require.Error(t, err)
	require.Empty(t, gotVariables)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	_, err = cli.PlanProcessInstanceVariableUpdates(context.Background(), []string{"2251799813685249"}, map[string]any{"approved": true})
	require.Error(t, err)
	require.NotErrorIs(t, err, ferrors.ErrLocalPrecondition)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	_, err = cli.PlanUserTaskVariableUpdates(context.Background(), []string{"2251799813685250"}, map[string]any{"approved": true})
	require.Error(t, err)
	require.NotErrorIs(t, err, ferrors.ErrLocalPrecondition)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	gotIncidents, err := cli.SearchIncidents(context.Background(), incident.Filter{}, 1)
	require.Error(t, err)
	require.Empty(t, gotIncidents.Items)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	_, err = cli.GetResource(context.Background(), "resource-id-123")
	require.Error(t, err)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	err = cli.CheckBatchOperationReadAccess(context.Background())
	require.Error(t, err)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	gotTenants, err := cli.SearchTenants(context.Background(), tenant.TenantFilter{})
	require.Error(t, err)
	require.Empty(t, gotTenants.Items)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	gotJobs, err := cli.SearchJobs(context.Background(), job.SearchRequest{Limit: 1})
	require.Error(t, err)
	require.Empty(t, gotJobs.Items)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	gotElements, err := cli.SearchElements(context.Background(), element.SearchRequest{Limit: 1})
	require.Error(t, err)
	require.Empty(t, gotElements.Items)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	_, err = cli.ResolveProcessInstanceKeyFromUserTask(context.Background(), "2251799813685250")
	require.Error(t, err)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)

	gotPurge, err := cli.PurgeOrphanProcessInstances(context.Background(), ops.OrphanPurgeRequest{
		CommandName: "ops purge orphan-process-instances",
		DryRun:      true,
	})
	require.Error(t, err)
	require.NotErrorIs(t, err, ferrors.ErrUnsupported)
	require.Equal(t, "ops purge orphan-process-instances", gotPurge.Request.CommandName)
}

// TestJobProcessScopeTopLevelWiring exercises native scope through the normal public factory and supplied transport.
func TestJobProcessScopeTopLevelWiring(t *testing.T) {
	cfg := config.New()
	cfg.App.CamundaVersion = toolx.V810
	cfg.App.Tenant = "tenant"
	cfg.APIs.Camunda.BaseURL = "http://fixture.invalid/v2"
	calls := 0
	cli, err := New(WithConfig(cfg), WithHTTPClient(&http.Client{Transport: clientTestRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/v2/jobs/search", r.URL.Path)
		var body struct{ Filter map[string]any }
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, map[string]any{"processDefinitionId": "order", "tenantId": "tenant"}, body.Filter)
		return &http.Response{
			Request:    r,
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body: io.NopCloser(strings.NewReader(
				`{"items":[{"jobKey":"1","processDefinitionId":"order","tenantId":"tenant"},{"jobKey":"2","processDefinitionId":"other","tenantId":"tenant"}],"page":{"totalItems":2}}`,
			)),
		}, nil
	})}))
	require.NoError(t, err)

	got, err := cli.SearchJobs(t.Context(), job.SearchRequest{ProcessScope: &job.ProcessScopeRequest{
		Search: &job.ProcessScopeSearch{Filter: process.ProcessInstanceFilter{BpmnProcessId: "order"}},
	}})
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	require.Equal(t, "1", got.Items[0].Key)
	require.Equal(t, 1, calls)
}
