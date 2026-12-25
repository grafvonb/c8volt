// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/internal/services/httpc"
	pdsvc "github.com/grafvonb/c8volt/internal/services/processdefinition"
	pitraversal "github.com/grafvonb/c8volt/internal/services/processinstance/traversal"
	rsvc "github.com/grafvonb/c8volt/internal/services/resource"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/grafvonb/c8volt/typex"
	"github.com/stretchr/testify/require"
)

// TestPurgeAllProcessDefinitionsRecordsControls verifies the foundational request and report model before discovery is implemented.
func TestPurgeAllProcessDefinitionsRecordsControls(t *testing.T) {
	t.Parallel()

	started := time.Date(2026, 5, 16, 17, 30, 0, 0, time.UTC)
	request := d.AllProcessDefinitionsPurgeRequest{
		CommandName:  "ops purge all-process-definitions",
		DryRun:       true,
		AutoConfirm:  true,
		Automation:   true,
		OutputMode:   "json",
		Selection:    d.ProcessDefinitionFilter{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 3, ProcessVersionTag: "stable", IsLatestVersion: true},
		Workers:      2,
		ReportFile:   "all-pds.md",
		ReportFormat: "markdown",
		DiscoveredCandidateProcessDefinitionKeys: typex.Keys{
			"pd-a",
			"pd-a",
			"pd-b",
		},
		StartedAt: started,
	}

	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{},
		stubResourceAPI{},
	).PurgeAllProcessDefinitions(
		context.Background(),
		request,
		services.WithNoWait(),
		services.WithForce(),
		services.WithFailFast(),
		services.WithNoWorkerLimit(),
	)

	require.NoError(t, err)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomePlanned, got.Outcome)
	require.Equal(t, started, got.Request.StartedAt)
	require.True(t, got.Request.NoWait)
	require.True(t, got.Request.Force)
	require.True(t, got.Request.FailFast)
	require.True(t, got.Request.NoWorkerLimit)
	require.Equal(t, d.OpsWorkflowStepStatusPlanned, got.Discovery.Status)
	require.Equal(t, request.Selection, got.Discovery.Filters)
	require.Equal(t, []string{"pd-a", "pd-b"}, []string(got.Discovery.CandidateProcessDefinitionKeys))
	require.Equal(t, 2, got.Discovery.CandidateProcessDefinitionCount)
	require.True(t, got.Discovery.LatestOnly)
	require.Equal(t, d.OpsWorkflowStepStatusPlanned, got.DeletePlan.Status)
	require.Equal(t, []string{"pd-a", "pd-b"}, []string(got.DeletePlan.CandidateProcessDefinitionKeys))
	require.False(t, got.DeletePlan.RequiresForce)
	require.Equal(t, d.OpsWorkflowStepStatusSkipped, got.Deletion.Status)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomePlanned, got.Report.Outcome)
	require.True(t, got.Report.NoWait)
	require.True(t, got.Report.Force)
	require.True(t, got.Report.FailFast)
	require.True(t, got.Report.NoWorkerLimit)
	require.Equal(t, request.Selection, got.Report.SelectionFilters)
	require.Equal(t, got.Discovery, got.Report.Discovery)
	require.Empty(t, got.Errors)
}

// TestPurgeAllProcessDefinitionsValidatesServiceDependencies keeps the all-process-definitions service seam explicit.
func TestPurgeAllProcessDefinitionsValidatesServiceDependencies(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		api  API
		want string
	}{
		{
			name: "missing process-instance service",
			api:  NewWithProcessDefinitionPurge(nil, nil, stubProcessDefinitionAPI{}, stubResourceAPI{}),
			want: "process-instance service",
		},
		{
			name: "missing process-definition service",
			api:  NewWithProcessDefinitionPurge(stubProcessInstanceAPI{}, nil, nil, stubResourceAPI{}),
			want: "process-definition service",
		},
		{
			name: "missing resource service",
			api:  NewWithProcessDefinitionPurge(stubProcessInstanceAPI{}, nil, stubProcessDefinitionAPI{}, nil),
			want: "resource service",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.api.PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{})

			require.Error(t, err)
			require.True(t, errors.Is(err, d.ErrValidation), "got %v", err)
			require.Contains(t, err.Error(), tt.want)
			require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeFailed, got.Outcome)
			require.Equal(t, d.OpsWorkflowStepStatusFailed, got.Discovery.Status)
			require.Equal(t, d.OpsWorkflowStepStatusSkipped, got.DeletePlan.Status)
			require.Equal(t, d.OpsWorkflowStepStatusSkipped, got.Deletion.Status)
			require.Len(t, got.Errors, 1)
			require.Len(t, got.Discovery.Errors, 1)
			require.Len(t, got.Report.Errors, 1)
		})
	}
}

// TestPurgeAllProcessDefinitionsRejectsUnsupportedFullHistoryVersionsBeforeDiscovery
// keeps unsupported full-history delete capability failures before APD discovery.
func TestPurgeAllProcessDefinitionsRejectsUnsupportedFullHistoryVersionsBeforeDiscovery(t *testing.T) {
	t.Parallel()

	for _, version := range []toolx.CamundaVersion{toolx.V88} {
		t.Run(version.String(), func(t *testing.T) {
			t.Parallel()

			got, err := NewWithWorkflowDependencies(
				nil,
				stubProcessInstanceAPI{},
				nil,
				stubProcessDefinitionAPI{
					searchProcessDefinitions: func(context.Context, d.ProcessDefinitionFilter, int32, ...services.CallOption) ([]d.ProcessDefinition, error) {
						t.Fatal("unsupported version must fail before discovery")
						return nil, nil
					},
				},
				stubResourceAPI{},
				version,
			).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{})

			require.Error(t, err)
			require.True(t, errors.Is(err, d.ErrUnsupported), "got %v", err)
			require.Contains(t, err.Error(), "requires the full process-definition history deletion capability, currently Camunda 8.9 or newer")
			require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeFailed, got.Outcome)
			require.Equal(t, d.OpsWorkflowStepStatusFailed, got.Discovery.Status)
			require.Equal(t, d.OpsWorkflowStepStatusSkipped, got.DeletePlan.Status)
			require.Equal(t, d.OpsWorkflowStepStatusSkipped, got.Deletion.Status)
			require.Empty(t, got.Discovery.CandidateProcessDefinitionKeys)
		})
	}
}

// TestPurgeAllProcessDefinitionsAcceptsFullHistoryCapabilityVersionsBeforeDiscovery
// proves V89 and V810 pass the service capability gate and reach discovery.
func TestPurgeAllProcessDefinitionsAcceptsFullHistoryCapabilityVersionsBeforeDiscovery(t *testing.T) {
	t.Parallel()

	for _, version := range []toolx.CamundaVersion{toolx.V89, toolx.V810} {
		t.Run(version.String(), func(t *testing.T) {
			t.Parallel()

			var searched bool
			got, err := NewWithWorkflowDependencies(
				nil,
				stubProcessInstanceAPI{},
				nil,
				stubProcessDefinitionAPI{
					searchProcessDefinitions: func(_ context.Context, filter d.ProcessDefinitionFilter, size int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
						searched = true
						require.Equal(t, d.ProcessDefinitionFilter{}, filter)
						require.Equal(t, pdsvc.MaxResultSize, size)
						return nil, nil
					},
				},
				stubResourceAPI{},
				version,
			).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{DryRun: true})

			require.NoError(t, err)
			require.True(t, searched)
			require.Equal(t, d.AllProcessDefinitionsPurgeOutcomePlanned, got.Outcome)
			require.Equal(t, d.OpsWorkflowStepStatusPlanned, got.Discovery.Status)
			require.Equal(t, d.OpsWorkflowStepStatusSkipped, got.DeletePlan.Status)
			require.Equal(t, d.OpsWorkflowStepStatusSkipped, got.Deletion.Status)
		})
	}
}

// TestPurgeAllProcessDefinitionsDiscoversCandidates verifies get-pd-equivalent discovery and frozen candidate extraction.
func TestPurgeAllProcessDefinitionsDiscoversCandidates(t *testing.T) {
	tests := []struct {
		name            string
		request         d.AllProcessDefinitionsPurgeRequest
		api             stubProcessDefinitionAPI
		wantKeys        []string
		wantDuplicates  []string
		wantDefinitions int
		wantNotices     []string
	}{
		{
			name:    "default all-version discovery",
			request: d.AllProcessDefinitionsPurgeRequest{DryRun: true},
			api: stubProcessDefinitionAPI{
				searchProcessDefinitions: func(_ context.Context, filter d.ProcessDefinitionFilter, size int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
					require.Equal(t, d.ProcessDefinitionFilter{}, filter)
					require.Equal(t, pdsvc.MaxResultSize, size)
					return []d.ProcessDefinition{
						{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 2},
						{Key: "pd-b", BpmnProcessId: "invoice", ProcessVersion: 1},
					}, nil
				},
			},
			wantKeys:        []string{"pd-a", "pd-b"},
			wantDefinitions: 2,
		},
		{
			name:    "BPMN process ID filtering",
			request: d.AllProcessDefinitionsPurgeRequest{DryRun: true, Selection: d.ProcessDefinitionFilter{BpmnProcessId: "invoice"}},
			api: stubProcessDefinitionAPI{
				searchProcessDefinitions: func(_ context.Context, filter d.ProcessDefinitionFilter, size int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
					require.Equal(t, d.ProcessDefinitionFilter{BpmnProcessId: "invoice"}, filter)
					require.Equal(t, pdsvc.MaxResultSize, size)
					return []d.ProcessDefinition{{Key: "pd-invoice", BpmnProcessId: "invoice", ProcessVersion: 1}}, nil
				},
			},
			wantKeys:        []string{"pd-invoice"},
			wantDefinitions: 1,
		},
		{
			name:    "version filtering",
			request: d.AllProcessDefinitionsPurgeRequest{DryRun: true, Selection: d.ProcessDefinitionFilter{ProcessVersion: 3}},
			api: stubProcessDefinitionAPI{
				searchProcessDefinitions: func(_ context.Context, filter d.ProcessDefinitionFilter, size int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
					require.Equal(t, d.ProcessDefinitionFilter{ProcessVersion: 3}, filter)
					require.Equal(t, pdsvc.MaxResultSize, size)
					return []d.ProcessDefinition{{Key: "pd-v3", BpmnProcessId: "invoice", ProcessVersion: 3}}, nil
				},
			},
			wantKeys:        []string{"pd-v3"},
			wantDefinitions: 1,
		},
		{
			name:    "version tag filtering",
			request: d.AllProcessDefinitionsPurgeRequest{DryRun: true, Selection: d.ProcessDefinitionFilter{ProcessVersionTag: "stable"}},
			api: stubProcessDefinitionAPI{
				searchProcessDefinitions: func(_ context.Context, filter d.ProcessDefinitionFilter, size int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
					require.Equal(t, d.ProcessDefinitionFilter{ProcessVersionTag: "stable"}, filter)
					require.Equal(t, pdsvc.MaxResultSize, size)
					return []d.ProcessDefinition{{Key: "pd-stable", BpmnProcessId: "invoice", ProcessVersionTag: "stable"}}, nil
				},
			},
			wantKeys:        []string{"pd-stable"},
			wantDefinitions: 1,
		},
		{
			name:    "latest-only narrowing",
			request: d.AllProcessDefinitionsPurgeRequest{DryRun: true, Selection: d.ProcessDefinitionFilter{BpmnProcessId: "invoice", IsLatestVersion: true}},
			api: stubProcessDefinitionAPI{
				searchProcessDefinitionsLatest: func(_ context.Context, filter d.ProcessDefinitionFilter, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
					require.Equal(t, d.ProcessDefinitionFilter{BpmnProcessId: "invoice", IsLatestVersion: true}, filter)
					return []d.ProcessDefinition{{Key: "pd-latest", BpmnProcessId: "invoice", ProcessVersion: 4}}, nil
				},
			},
			wantKeys:        []string{"pd-latest"},
			wantDefinitions: 1,
			wantNotices:     []string{"latest_only_scope"},
		},
		{
			name:    "duplicate detection",
			request: d.AllProcessDefinitionsPurgeRequest{DryRun: true},
			api: stubProcessDefinitionAPI{
				searchProcessDefinitions: func(_ context.Context, _ d.ProcessDefinitionFilter, _ int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
					return []d.ProcessDefinition{
						{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 2},
						{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 2},
						{Key: "pd-b", BpmnProcessId: "payment", ProcessVersion: 1},
					}, nil
				},
			},
			wantKeys:        []string{"pd-a", "pd-b"},
			wantDuplicates:  []string{"pd-a"},
			wantDefinitions: 2,
			wantNotices:     []string{"duplicate_candidate_process_definitions"},
		},
		{
			name:    "no target behavior",
			request: d.AllProcessDefinitionsPurgeRequest{DryRun: true, Selection: d.ProcessDefinitionFilter{BpmnProcessId: "missing"}},
			api: stubProcessDefinitionAPI{
				searchProcessDefinitions: func(_ context.Context, filter d.ProcessDefinitionFilter, _ int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
					require.Equal(t, d.ProcessDefinitionFilter{BpmnProcessId: "missing"}, filter)
					return nil, nil
				},
			},
			wantNotices: []string{"no_candidate_process_definitions"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewWithProcessDefinitionPurge(
				stubProcessInstanceAPI{},
				nil,
				tt.api,
				stubResourceAPI{},
			).PurgeAllProcessDefinitions(context.Background(), tt.request)

			require.NoError(t, err)
			require.Equal(t, d.AllProcessDefinitionsPurgeOutcomePlanned, got.Outcome)
			require.Equal(t, d.OpsWorkflowStepStatusPlanned, got.Discovery.Status)
			require.Equal(t, tt.request.Selection, got.Discovery.Filters)
			require.Equal(t, tt.request.Selection.IsLatestVersion, got.Discovery.LatestOnly)
			require.Equal(t, emptyStringSliceIfNil(tt.wantKeys), emptyStringSliceIfNil([]string(got.Discovery.CandidateProcessDefinitionKeys)))
			require.Equal(t, len(tt.wantKeys), got.Discovery.CandidateProcessDefinitionCount)
			require.Equal(t, emptyStringSliceIfNil(tt.wantDuplicates), emptyStringSliceIfNil([]string(got.Discovery.DuplicateCandidateProcessDefinitionKeys)))
			require.Len(t, got.Discovery.CandidateProcessDefinitions, tt.wantDefinitions)
			if len(tt.wantKeys) == 0 {
				require.Equal(t, d.OpsWorkflowStepStatusSkipped, got.DeletePlan.Status)
			} else {
				require.Equal(t, d.OpsWorkflowStepStatusPlanned, got.DeletePlan.Status)
			}
			require.Equal(t, d.OpsWorkflowStepStatusSkipped, got.Deletion.Status)
			require.Equal(t, got.Discovery, got.Report.Discovery)
			require.Equal(t, got.DeletePlan, got.Report.DeletePlan)
			requireNoticeCodes(t, got.Discovery.Notices, tt.wantNotices)
		})
	}
}

// TestPurgeAllProcessDefinitionsDiscoversCandidatesAcrossPages protects APD from first-page truncation.
func TestPurgeAllProcessDefinitionsDiscoversCandidatesAcrossPages(t *testing.T) {
	t.Parallel()

	var requests []d.ProcessDefinitionPageRequest
	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			searchProcessDefinitionsPage: func(_ context.Context, filter d.ProcessDefinitionFilter, page d.ProcessDefinitionPageRequest, _ ...services.CallOption) (d.ProcessDefinitionPage, error) {
				require.Equal(t, d.ProcessDefinitionFilter{BpmnProcessId: "invoice"}, filter)
				require.EqualValues(t, 2, page.Size)
				requests = append(requests, page)
				switch len(requests) {
				case 1:
					return d.ProcessDefinitionPage{
						Items: []d.ProcessDefinition{
							{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 3},
							{Key: "pd-b", BpmnProcessId: "invoice", ProcessVersion: 2},
						},
						OverflowState: d.ProcessInstanceOverflowStateHasMore,
						EndCursor:     "cursor-2",
					}, nil
				case 2:
					require.Equal(t, "cursor-2", page.After)
					return d.ProcessDefinitionPage{
						Items: []d.ProcessDefinition{
							{Key: "pd-b", BpmnProcessId: "invoice", ProcessVersion: 2},
							{Key: "pd-c", BpmnProcessId: "invoice", ProcessVersion: 1},
						},
						OverflowState: d.ProcessInstanceOverflowStateNoMore,
					}, nil
				default:
					t.Fatalf("unexpected process-definition page request %d", len(requests))
					return d.ProcessDefinitionPage{}, nil
				}
			},
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				require.True(t, services.ApplyCallOptions(opts).WithStat)
				return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{}}, nil
			},
		},
		stubResourceAPI{},
	).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{
		DryRun:    true,
		BatchSize: 2,
		Selection: d.ProcessDefinitionFilter{BpmnProcessId: "invoice"},
	})

	require.NoError(t, err)
	require.Len(t, requests, 2)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomePlanned, got.Outcome)
	require.Equal(t, []string{"pd-a", "pd-b", "pd-c"}, []string(got.Discovery.CandidateProcessDefinitionKeys))
	require.Equal(t, []string{"pd-b"}, []string(got.Discovery.DuplicateCandidateProcessDefinitionKeys))
	require.True(t, got.Discovery.Complete)
	require.False(t, got.Discovery.Limited)
	require.EqualValues(t, 2, got.Discovery.BatchSize)
	require.Equal(t, 2, got.Discovery.Pages)
	require.Equal(t, 4, got.Discovery.CandidatesSeen)
	require.Equal(t, 3, got.Discovery.CandidatesFrozen)
	require.Equal(t, got.Discovery, got.Report.Discovery)
}

// TestPurgeAllProcessDefinitionsDiscoveryEmitsProgress defines service-owned APD discovery progress facts.
func TestPurgeAllProcessDefinitionsDiscoveryEmitsProgress(t *testing.T) {
	t.Parallel()

	var events []d.OpsProgressEvent
	var requests []d.ProcessDefinitionPageRequest
	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			searchProcessDefinitionsPage: func(_ context.Context, filter d.ProcessDefinitionFilter, page d.ProcessDefinitionPageRequest, _ ...services.CallOption) (d.ProcessDefinitionPage, error) {
				require.Equal(t, d.ProcessDefinitionFilter{BpmnProcessId: "invoice"}, filter)
				require.EqualValues(t, 1, page.Size)
				requests = append(requests, page)
				switch len(requests) {
				case 1:
					return d.ProcessDefinitionPage{
						Items: []d.ProcessDefinition{
							{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 3},
						},
						OverflowState: d.ProcessInstanceOverflowStateHasMore,
						ReportedTotal: &d.ProcessDefinitionReportedTotal{Count: 2, Kind: d.ProcessDefinitionReportedTotalKindLowerBound},
						EndCursor:     "cursor-2",
					}, nil
				case 2:
					require.Equal(t, "cursor-2", page.After)
					return d.ProcessDefinitionPage{
						Items: []d.ProcessDefinition{
							{Key: "pd-b", BpmnProcessId: "invoice", ProcessVersion: 2},
						},
						OverflowState: d.ProcessInstanceOverflowStateNoMore,
						ReportedTotal: &d.ProcessDefinitionReportedTotal{Count: 2, Kind: d.ProcessDefinitionReportedTotalKindExact},
					}, nil
				default:
					t.Fatalf("unexpected process-definition page request %d", len(requests))
					return d.ProcessDefinitionPage{}, nil
				}
			},
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				require.True(t, services.ApplyCallOptions(opts).WithStat)
				return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{}}, nil
			},
		},
		stubResourceAPI{},
	).PurgeAllProcessDefinitions(
		context.Background(),
		d.AllProcessDefinitionsPurgeRequest{
			CommandName: "ops purge all-process-definitions",
			DryRun:      true,
			BatchSize:   1,
			Selection:   d.ProcessDefinitionFilter{BpmnProcessId: "invoice"},
		},
		services.WithProgress(func(event d.OpsProgressEvent) {
			events = append(events, event)
		}),
	)

	require.NoError(t, err)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomePlanned, got.Outcome)
	require.Len(t, requests, 2)
	require.Len(t, events, 4)
	require.Equal(t, d.OpsProgressEventKindPreflight, events[0].Kind)
	require.NotNil(t, events[0].Preflight)
	require.Equal(t, "preflight", events[0].Preflight.Phase)
	require.Equal(t, "ops purge all-process-definitions", events[0].Preflight.Command)
	require.Equal(t, "process_definition", events[0].Preflight.CoreResource)
	require.NotNil(t, events[0].Preflight.Total)
	require.Equal(t, int64(2), *events[0].Preflight.Total)
	require.Equal(t, d.OpsTotalCertaintyLowerBound, events[0].Preflight.TotalKind)
	require.Equal(t, int32(1), events[0].Preflight.PageSize)
	require.NotNil(t, events[0].Preflight.PageCount)
	require.Equal(t, int64(2), *events[0].Preflight.PageCount)
	require.Equal(t, d.OpsPageCountKindEstimated, events[0].Preflight.PageCountKind)
	require.Contains(t, events[0].Preflight.ConsequenceSummary.WorkSummary, "discover")

	require.Equal(t, d.OpsProgressEventKindPage, events[1].Kind)
	require.NotNil(t, events[1].Page)
	require.Equal(t, "discovering process definitions", events[1].Page.Phase)
	require.Equal(t, 1, events[1].Page.CurrentPage)
	require.NotNil(t, events[1].Page.PageCount)
	require.Equal(t, int64(2), *events[1].Page.PageCount)
	require.Equal(t, d.OpsPageCountKindEstimated, events[1].Page.PageCountKind)
	require.Equal(t, 1, events[1].Page.Seen)
	require.Equal(t, 1, events[1].Page.Selected)

	require.Equal(t, d.OpsProgressEventKindPage, events[2].Kind)
	require.NotNil(t, events[2].Page)
	require.Equal(t, 2, events[2].Page.CurrentPage)
	require.NotNil(t, events[2].Page.PageCount)
	require.Equal(t, int64(2), *events[2].Page.PageCount)
	require.Equal(t, d.OpsPageCountKindExact, events[2].Page.PageCountKind)
	require.Equal(t, 2, events[2].Page.Seen)
	require.Equal(t, 2, events[2].Page.Selected)

	require.Equal(t, d.OpsProgressEventKindTenantScope, events[3].Kind)
	require.NotNil(t, events[3].TenantScope)
	require.Equal(t, 2, events[3].TenantScope.Evidence.TargetCount)
}

// TestPurgeAllProcessDefinitionsLimitStopsAfterFrozenScopeCap keeps --batch-size distinct from the total cap.
func TestPurgeAllProcessDefinitionsLimitStopsAfterFrozenScopeCap(t *testing.T) {
	t.Parallel()

	var requests []d.ProcessDefinitionPageRequest
	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			searchProcessDefinitionsPage: func(_ context.Context, _ d.ProcessDefinitionFilter, page d.ProcessDefinitionPageRequest, _ ...services.CallOption) (d.ProcessDefinitionPage, error) {
				require.EqualValues(t, 2, page.Size)
				requests = append(requests, page)
				switch len(requests) {
				case 1:
					return d.ProcessDefinitionPage{
						Items: []d.ProcessDefinition{
							{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 4},
							{Key: "pd-b", BpmnProcessId: "invoice", ProcessVersion: 3},
						},
						OverflowState: d.ProcessInstanceOverflowStateHasMore,
					}, nil
				case 2:
					require.EqualValues(t, 2, page.From)
					return d.ProcessDefinitionPage{
						Items: []d.ProcessDefinition{
							{Key: "pd-c", BpmnProcessId: "invoice", ProcessVersion: 2},
							{Key: "pd-d", BpmnProcessId: "invoice", ProcessVersion: 1},
						},
						OverflowState: d.ProcessInstanceOverflowStateHasMore,
					}, nil
				default:
					t.Fatalf("unexpected process-definition page request %d", len(requests))
					return d.ProcessDefinitionPage{}, nil
				}
			},
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				require.True(t, services.ApplyCallOptions(opts).WithStat)
				return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{}}, nil
			},
		},
		stubResourceAPI{},
	).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{
		DryRun:    true,
		BatchSize: 2,
		Limit:     3,
	})

	require.NoError(t, err)
	require.Len(t, requests, 2)
	require.Equal(t, []string{"pd-a", "pd-b", "pd-c"}, []string(got.Discovery.CandidateProcessDefinitionKeys))
	require.False(t, got.Discovery.Complete)
	require.True(t, got.Discovery.Limited)
	require.EqualValues(t, 3, got.Discovery.Limit)
	require.EqualValues(t, 2, got.Discovery.BatchSize)
	require.Equal(t, 2, got.Discovery.Pages)
	require.Equal(t, 4, got.Discovery.CandidatesSeen)
	require.Equal(t, 3, got.Discovery.CandidatesFrozen)
	require.Equal(t, got.Discovery, got.Report.Discovery)
}

// TestPurgeAllProcessDefinitionsDiscoversSingleKey verifies key selection follows get-pd lookup semantics.
func TestPurgeAllProcessDefinitionsDiscoversSingleKey(t *testing.T) {
	t.Parallel()

	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				require.Equal(t, "2251799813685255", key)
				if services.ApplyCallOptions(opts).WithStat {
					return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{}}, nil
				}
				return d.ProcessDefinition{Key: key, BpmnProcessId: "invoice", ProcessVersion: 1}, nil
			},
		},
		stubResourceAPI{},
	).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{
		DryRun:    true,
		Selection: d.ProcessDefinitionFilter{Key: "2251799813685255", BpmnProcessId: "ignored-by-get-pd"},
	})

	require.NoError(t, err)
	require.Equal(t, []string{"2251799813685255"}, []string(got.Discovery.CandidateProcessDefinitionKeys))
	require.Equal(t, "invoice", got.Discovery.CandidateProcessDefinitions[0].BpmnProcessId)
	require.Equal(t, d.OpsWorkflowStepStatusPlanned, got.DeletePlan.Status)
	require.Equal(t, []string{"2251799813685255"}, []string(got.DeletePlan.CandidateProcessDefinitionKeys))
}

// TestPurgeAllProcessDefinitionsBuildsDeletePlan verifies frozen candidates flow through the delete-pd preflight.
func TestPurgeAllProcessDefinitionsBuildsDeletePlan(t *testing.T) {
	t.Parallel()

	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			searchProcessDefinitions: func(_ context.Context, _ d.ProcessDefinitionFilter, _ int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
				return []d.ProcessDefinition{
					{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 2},
					{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 2},
					{Key: "pd-b", BpmnProcessId: "payment", ProcessVersion: 1},
				}, nil
			},
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				require.True(t, services.ApplyCallOptions(opts).WithStat)
				stats := map[string]int64{"pd-a": 2, "pd-b": 0}
				return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{Active: stats[key]}}, nil
			},
		},
		stubResourceAPI{},
	).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{DryRun: true})

	require.NoError(t, err)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomePlanned, got.Outcome)
	require.Equal(t, d.OpsWorkflowStepStatusPlanned, got.DeletePlan.Status)
	require.Equal(t, []string{"pd-a", "pd-b"}, []string(got.DeletePlan.CandidateProcessDefinitionKeys))
	require.Equal(t, []string{"pd-a"}, []string(got.DeletePlan.DuplicateCandidateProcessDefinitionKeys))
	require.Len(t, got.DeletePlan.Items, 2)
	require.Equal(t, "pd-a", got.DeletePlan.Items[0].Key)
	require.EqualValues(t, 2, got.DeletePlan.Items[0].ActiveProcessInstanceCount)
	require.EqualValues(t, 2, got.DeletePlan.AffectedProcessInstanceCount)
	require.EqualValues(t, 2, got.DeletePlan.ActiveProcessInstanceCount)
	require.False(t, got.DeletePlan.RequiresConfirmation)
	require.True(t, got.DeletePlan.RequiresForce)
	require.Equal(t, d.OpsWorkflowStepStatusSkipped, got.Deletion.Status)
	require.Equal(t, got.DeletePlan, got.Report.DeletePlan)
}

// TestPurgeAllProcessDefinitionsAggregatesTenantEvidenceFromFrozenPreview
// proves APD purge preserves delete-pd preview evidence without extra lookups.
func TestPurgeAllProcessDefinitionsAggregatesTenantEvidenceFromFrozenPreview(t *testing.T) {
	t.Parallel()

	getCalls := 0
	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				getCalls++
				require.True(t, services.ApplyCallOptions(opts).WithStat)
				tenants := map[string]string{
					"pd-a": "tenant-b",
					"pd-b": "tenant-a",
				}
				return d.ProcessDefinition{
					Key:        key,
					TenantId:   tenants[key],
					Statistics: &d.ProcessDefinitionStatistics{},
				}, nil
			},
		},
		stubResourceAPI{},
	).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{
		DryRun: true,
		DiscoveredCandidateProcessDefinitionKeys: typex.Keys{
			"pd-a",
			"pd-b",
			"pd-missing-tenant",
		},
	})

	require.NoError(t, err)
	require.Equal(t, 3, getCalls)
	require.Equal(t, d.TenantEvidence{
		ResolvedTenantIDs:  []string{"tenant-a", "tenant-b"},
		UnknownTargetCount: 1,
		TargetCount:        3,
		Targets: []d.TenantEvidenceTarget{
			{Key: "pd-a", TenantID: "tenant-b"},
			{Key: "pd-b", TenantID: "tenant-a"},
			{Key: "pd-missing-tenant"},
		},
	}, got.DeletePlan.TenantEvidence)
	require.Equal(t, got.DeletePlan.TenantEvidence, got.Report.DeletePlan.TenantEvidence)
}

// TestPurgeAllProcessDefinitionsEmitsTenantScopeBeforeDeletion verifies the
// validated scope is delivered once before mutation without exposing plan slices.
func TestPurgeAllProcessDefinitionsEmitsTenantScopeBeforeDeletion(t *testing.T) {
	t.Parallel()

	var events []d.OpsProgressEvent
	deleted := false
	planningGets := 0
	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				if services.ApplyCallOptions(opts).WithStat {
					if deleted {
						return d.ProcessDefinition{}, d.ErrNotFound
					}
					planningGets++
					return d.ProcessDefinition{Key: key, TenantId: "tenant-a", Statistics: &d.ProcessDefinitionStatistics{}}, nil
				}
				require.True(t, deleted, "operational confirmation must follow deletion")
				return d.ProcessDefinition{}, d.ErrNotFound
			},
		},
		stubResourceAPI{
			delete: func(_ context.Context, key string, _ ...services.CallOption) (d.ResourceDeleteResponse, error) {
				require.Equal(t, "pd-a", key)
				require.Len(t, events, 1, "tenant scope must precede the first deletion")
				require.Equal(t, d.OpsProgressEventKindTenantScope, events[0].Kind)
				deleted = true
				return d.ResourceDeleteResponse{Ok: true, StatusCode: http.StatusNoContent, Status: "204 No Content", DeleteHistory: true}, nil
			},
		},
	).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{
		Workers:                                  1,
		DiscoveredCandidateProcessDefinitionKeys: typex.Keys{"pd-a"},
		Progress: func(event d.OpsProgressEvent) {
			if event.Kind != d.OpsProgressEventKindTenantScope {
				return
			}
			events = append(events, event)
			event.TenantScope.Evidence.ResolvedTenantIDs[0] = "mutated"
			event.TenantScope.Evidence.Targets[0].TenantID = "mutated"
		},
	})

	require.NoError(t, err)
	require.True(t, deleted)
	require.Equal(t, 2, planningGets)
	require.Len(t, events, 1)
	require.Equal(t, []string{"pd-a"}, []string(got.Deletion.SubmittedProcessDefinitionKeys))
	require.Equal(t, []string{"tenant-a"}, got.DeletePlan.TenantEvidence.ResolvedTenantIDs)
	require.Equal(t, "tenant-a", got.DeletePlan.TenantEvidence.Targets[0].TenantID)
}

// TestPurgeAllProcessDefinitionsTenantScopeRequiresAValidatedPlan verifies
// failed planning publishes no partial evidence while an empty scope publishes once.
func TestPurgeAllProcessDefinitionsTenantScopeRequiresAValidatedPlan(t *testing.T) {
	t.Parallel()

	t.Run("failed planning", func(t *testing.T) {
		t.Parallel()

		tenantEvents := 0
		got, err := NewWithProcessDefinitionPurge(
			stubProcessInstanceAPI{},
			nil,
			stubProcessDefinitionAPI{
				getProcessDefinition: func(context.Context, string, ...services.CallOption) (d.ProcessDefinition, error) {
					return d.ProcessDefinition{}, errors.New("preview failed")
				},
			},
			stubResourceAPI{},
		).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{
			DryRun:                                   true,
			DiscoveredCandidateProcessDefinitionKeys: typex.Keys{"pd-a"},
			Progress: func(event d.OpsProgressEvent) {
				if event.Kind == d.OpsProgressEventKindTenantScope {
					tenantEvents++
				}
			},
		})

		require.Error(t, err)
		require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeFailed, got.Outcome)
		require.Zero(t, tenantEvents)
	})

	t.Run("empty frozen scope", func(t *testing.T) {
		t.Parallel()

		var scopes []d.TenantEvidence
		got, err := NewWithProcessDefinitionPurge(
			stubProcessInstanceAPI{}, nil, stubProcessDefinitionAPI{}, stubResourceAPI{},
		).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{
			DryRun:                                   true,
			DiscoveredCandidateProcessDefinitionKeys: typex.Keys{},
			Progress: func(event d.OpsProgressEvent) {
				if event.Kind == d.OpsProgressEventKindTenantScope {
					scopes = append(scopes, event.TenantScope.Evidence)
				}
			},
		})

		require.NoError(t, err)
		require.Equal(t, d.AllProcessDefinitionsPurgeOutcomePlanned, got.Outcome)
		require.Equal(t, []d.TenantEvidence{{}}, scopes)
		require.Equal(t, d.OpsWorkflowStepStatusSkipped, got.DeletePlan.Status)
	})
}

// TestOpsMergeTenantEvidencePreservesAggregateOnlyFallback verifies legacy
// nested evidence without target records remains visible without inventing
// synthetic targets or dropping its counts.
func TestOpsMergeTenantEvidencePreservesAggregateOnlyFallback(t *testing.T) {
	t.Parallel()

	got := opsMergeTenantEvidence(
		d.TenantEvidence{
			ResolvedTenantIDs: []string{"tenant-b"},
			TargetCount:       1,
			Targets: []d.TenantEvidenceTarget{
				{Key: "pd-1", TenantID: "tenant-b"},
			},
		},
		d.TenantEvidence{
			ResolvedTenantIDs:  []string{"tenant-a", "tenant-a"},
			UnknownTargetCount: 1,
			TargetCount:        3,
		},
	)

	require.Equal(t, d.TenantEvidence{
		ResolvedTenantIDs:  []string{"tenant-a", "tenant-b"},
		UnknownTargetCount: 1,
		TargetCount:        4,
		Targets: []d.TenantEvidenceTarget{
			{Key: "pd-1", TenantID: "tenant-b"},
		},
	}, got)
}

// TestPurgeAllProcessDefinitionsBlocksUnsafeActiveInstancesWithoutForce verifies destructive planning stops before mutation.
func TestPurgeAllProcessDefinitionsBlocksUnsafeActiveInstancesWithoutForce(t *testing.T) {
	t.Parallel()

	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			searchProcessDefinitions: func(_ context.Context, _ d.ProcessDefinitionFilter, _ int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
				return []d.ProcessDefinition{{Key: "pd-active", BpmnProcessId: "invoice", ProcessVersion: 1}}, nil
			},
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				require.Equal(t, "pd-active", key)
				require.True(t, services.ApplyCallOptions(opts).WithStat)
				return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{Active: 3}}, nil
			},
		},
		stubResourceAPI{},
	).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{})

	require.Error(t, err)
	require.True(t, errors.Is(err, d.ErrPrecondition), "got %v", err)
	require.Contains(t, err.Error(), "unfinished process instance")
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeFailed, got.Outcome)
	require.Equal(t, d.OpsWorkflowStepStatusPlanned, got.DeletePlan.Status)
	require.EqualValues(t, 3, got.DeletePlan.ActiveProcessInstanceCount)
	require.True(t, got.DeletePlan.RequiresConfirmation)
	require.True(t, got.DeletePlan.RequiresForce)
	require.Equal(t, d.OpsWorkflowStepStatusBlocked, got.Deletion.Status)
	require.Len(t, got.Deletion.Errors, 1)
	require.Len(t, got.Report.Errors, 1)
}

// TestPurgeAllProcessDefinitionsExecutesDeletionThroughResourceDelete verifies destructive runs reuse the delete-pd path.
func TestPurgeAllProcessDefinitionsExecutesDeletionThroughResourceDelete(t *testing.T) {
	t.Parallel()

	deleted := typex.Keys{}
	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			searchProcessDefinitions: func(_ context.Context, _ d.ProcessDefinitionFilter, _ int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
				return []d.ProcessDefinition{
					{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 2},
					{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 2},
					{Key: "pd-b", BpmnProcessId: "payment", ProcessVersion: 1},
				}, nil
			},
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				cfg := services.ApplyCallOptions(opts)
				if !cfg.WithStat && deleted.Contains(key) {
					return d.ProcessDefinition{}, d.ErrNotFound
				}
				require.True(t, cfg.WithStat)
				return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{}}, nil
			},
		},
		stubResourceAPI{
			delete: func(_ context.Context, resourceKey string, opts ...services.CallOption) (d.ResourceDeleteResponse, error) {
				cfg := services.ApplyCallOptions(opts)
				require.False(t, cfg.NoWait)
				require.True(t, cfg.SuppressProcessInstanceDetailLogs)
				deleted = append(deleted, resourceKey)
				return d.ResourceDeleteResponse{Ok: true, StatusCode: http.StatusOK, Status: "200 OK", DeleteHistory: true}, nil
			},
		},
	).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{Workers: 1})

	require.NoError(t, err)
	require.Equal(t, typex.Keys{"pd-a", "pd-b"}, deleted)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeDeleted, got.Outcome)
	require.Equal(t, d.OpsWorkflowStepStatusConfirmed, got.Deletion.Status)
	require.Equal(t, []string{"pd-a", "pd-b"}, []string(got.Deletion.SubmittedProcessDefinitionKeys))
	require.True(t, got.Deletion.Submitted)
	require.True(t, got.Deletion.Confirmed)
	require.False(t, got.Deletion.NoWait)
	require.Len(t, got.Deletion.Items, 2)
	require.Equal(t, "pd-a", got.Deletion.Items[0].Key)
	require.Equal(t, "pd-b", got.Deletion.Items[1].Key)
	require.Equal(t, got.Deletion, got.Report.Deletion)
}

// TestPurgeAllProcessDefinitionsMapsExecutionControlsToDeletePath verifies delete controls reach the reused delete-pd workflow.
func TestPurgeAllProcessDefinitionsMapsExecutionControlsToDeletePath(t *testing.T) {
	t.Parallel()

	var deleted []string
	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			searchProcessDefinitions: func(_ context.Context, _ d.ProcessDefinitionFilter, _ int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
				return []d.ProcessDefinition{{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 1}}, nil
			},
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				require.True(t, services.ApplyCallOptions(opts).WithStat)
				return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{}}, nil
			},
		},
		stubResourceAPI{
			delete: func(_ context.Context, resourceKey string, opts ...services.CallOption) (d.ResourceDeleteResponse, error) {
				cfg := services.ApplyCallOptions(opts)
				require.True(t, cfg.NoWait)
				require.True(t, cfg.Force)
				require.True(t, cfg.FailFast)
				require.True(t, cfg.NoWorkerLimit)
				require.True(t, cfg.SuppressProcessInstanceDetailLogs)
				deleted = append(deleted, resourceKey)
				return d.ResourceDeleteResponse{Ok: true, StatusCode: http.StatusOK, Status: "200 OK", DeleteHistory: true}, nil
			},
		},
	).PurgeAllProcessDefinitions(
		context.Background(),
		d.AllProcessDefinitionsPurgeRequest{NoWait: true, Force: true, FailFast: true, NoWorkerLimit: true, Workers: 4},
		services.WithNoWait(),
		services.WithForce(),
		services.WithFailFast(),
		services.WithNoWorkerLimit(),
	)

	require.NoError(t, err)
	require.Equal(t, []string{"pd-a"}, deleted)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeDeleted, got.Outcome)
	require.Equal(t, d.OpsWorkflowStepStatusSubmitted, got.Deletion.Status)
	require.True(t, got.Deletion.Submitted)
	require.False(t, got.Deletion.Confirmed)
	require.True(t, got.Deletion.NoWait)
	require.True(t, got.Report.NoWait)
	require.True(t, got.Report.Force)
	require.True(t, got.Report.FailFast)
	require.True(t, got.Report.NoWorkerLimit)
}

// TestPurgeAllProcessDefinitionsForceCleanupDeduplicatesProcessInstanceRoots verifies APD force cleanup cancels overlapping PI trees once.
func TestPurgeAllProcessDefinitionsForceCleanupDeduplicatesProcessInstanceRoots(t *testing.T) {
	for _, states := range [][2]d.State{{d.StateActive, d.StateActive}, {d.StateSuspended, d.StateSuspended}, {d.StateActive, d.StateSuspended}, {d.StateSuspended, d.StateActive}} {
		t.Run(fmt.Sprint(states), func(t *testing.T) {
			var cancelled []string
			var deletedPI []string
			var deletedPD typex.Keys
			var events []d.OpsProgressEvent
			getCalls := map[string]int{}

			got, err := NewWithProcessDefinitionPurge(
				stubProcessInstanceAPI{validateStates: func(d.States) error { return nil },
					searchPage: func(_ context.Context, filter d.ProcessInstanceFilter, _ d.ProcessInstancePageRequest, _ ...services.CallOption) (d.ProcessInstancePage, error) {
						require.Equal(t, d.States{d.StateActive, d.StateSuspended}, filter.States)
						items := map[string][]d.ProcessInstance{
							"pd-a": {{Key: "pi-a", RootProcessInstanceKey: "pi-root", State: states[0]}},
							"pd-b": {{Key: "pi-b", RootProcessInstanceKey: "pi-root", State: states[1]}},
						}
						return d.ProcessInstancePage{Items: items[filter.ProcessDefinitionKey], OverflowState: d.ProcessInstanceOverflowStateNoMore}, nil
					},
					ancestryResult: func(_ context.Context, startKey string, _ ...services.CallOption) (pitraversal.Result, error) {
						require.Equal(t, "pi-root", startKey)
						return pitraversal.Result{
							RootKey: "pi-root",
							Keys:    []string{"pi-root"},
							Outcome: pitraversal.OutcomeComplete,
						}, nil
					},
					descendantsResult: func(_ context.Context, rootKey string, _ ...services.CallOption) (pitraversal.Result, error) {
						require.Equal(t, "pi-root", rootKey)
						return pitraversal.Result{
							RootKey: rootKey,
							Keys:    []string{"pi-root", "pi-a", "pi-b"},
							Outcome: pitraversal.OutcomeComplete,
						}, nil
					},
					cancelProcessInstance: func(_ context.Context, key string, opts ...services.CallOption) (d.CancelResponse, []d.ProcessInstance, error) {
						cancelled = append(cancelled, key)
						require.True(t, services.ApplyCallOptions(opts).SuppressProcessInstanceDetailLogs)
						return d.CancelResponse{Ok: true, StatusCode: http.StatusOK, Status: "200 OK"}, nil, nil
					},
					deleteProcessInstance: func(_ context.Context, key string, opts ...services.CallOption) (d.DeleteResponse, error) {
						deletedPI = append(deletedPI, key)
						require.True(t, services.ApplyCallOptions(opts).SuppressProcessInstanceDetailLogs)
						return d.DeleteResponse{Ok: true, StatusCode: http.StatusOK, Status: "200 OK"}, nil
					},
				},
				nil,
				stubProcessDefinitionAPI{
					searchProcessDefinitions: func(_ context.Context, _ d.ProcessDefinitionFilter, _ int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
						return []d.ProcessDefinition{
							{Key: "pd-a", BpmnProcessId: "parent", ProcessVersion: 1},
							{Key: "pd-b", BpmnProcessId: "child", ProcessVersion: 1},
						}, nil
					},
					getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
						cfg := services.ApplyCallOptions(opts)
						if !cfg.WithStat && deletedPD.Contains(key) {
							return d.ProcessDefinition{}, d.ErrNotFound
						}
						require.True(t, cfg.WithStat)
						getCalls[key]++
						active := int64(1)
						if getCalls[key] > 2 {
							active = 0
						}
						unfinished := active
						suspended := int64(0)
						state := states[0]
						if key == "pd-b" {
							state = states[1]
						}
						if state == d.StateSuspended {
							suspended = active
							active = 0
						}
						return d.ProcessDefinition{
							Key:               key,
							BpmnProcessId:     key,
							ProcessVersion:    1,
							ProcessVersionTag: "v1.0.0",
							TenantId:          "<default>",
							Statistics:        &d.ProcessDefinitionStatistics{Active: active, Suspended: suspended, SuspendedCountSupported: true, Unfinished: &unfinished},
						}, nil
					},
				},
				stubResourceAPI{
					delete: func(_ context.Context, resourceKey string, opts ...services.CallOption) (d.ResourceDeleteResponse, error) {
						deletedPD = append(deletedPD, resourceKey)
						require.True(t, services.ApplyCallOptions(opts).SuppressProcessInstanceDetailLogs)
						return d.ResourceDeleteResponse{Ok: true, StatusCode: http.StatusOK, Status: "200 OK", DeleteHistory: true}, nil
					},
				},
			).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{
				Force:   true,
				Workers: 1,
				Progress: func(event d.OpsProgressEvent) {
					events = append(events, event)
				},
			})

			require.NoError(t, err)
			require.Equal(t, []string{"pi-root"}, cancelled)
			require.Equal(t, []string{"pi-root"}, deletedPI)
			require.Equal(t, typex.Keys{"pd-a", "pd-b"}, deletedPD)
			activeCount := int64(0)
			for _, state := range states {
				if state == d.StateActive {
					activeCount++
				}
			}
			require.Equal(t, activeCount, got.DeletePlan.ActiveProcessInstanceCount)
			require.Equal(t, 2-activeCount, got.DeletePlan.SuspendedProcessInstanceCount)
			require.EqualValues(t, 2, got.DeletePlan.UnfinishedProcessInstanceCount)
			require.True(t, got.DeletePlan.SuspendedCountSupported)
			require.EqualValues(t, 3, got.DeletePlan.AffectedProcessInstanceCount)
			require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeDeleted, got.Outcome)
			require.Equal(t, []string{
				"stage:cancel",
				"completion:cancel:pi-root",
				"stage:drain process instances",
				"stage:delete",
				"completion:delete:pi-root",
				"stage:delete process definitions",
				"completion:delete process definitions:pd-a",
				"completion:delete process definitions:pd-b",
			}, opsMutationProgressSequence(events))
			require.Equal(t, []d.OpsStageProgress{
				{
					Phase:                "cancel",
					CoreResource:         "process-instance tree(s)",
					Total:                opsIntPtr(1),
					PlannedAffectedCount: opsIntPtr(3),
				},
				{
					Phase: "drain process instances",
				},
				{
					Phase:        "delete",
					CoreResource: "process-instance tree(s)",
					Total:        opsIntPtr(1),
				},
				{
					Phase:        "delete process definitions",
					CoreResource: "process definition(s)",
					Total:        opsIntPtr(2),
				},
			}, opsStageProgress(events))
			require.Equal(t, []d.OpsCompletionProgress{
				{
					Phase:            "cancel",
					CoreResource:     "process-instance tree(s)",
					Total:            1,
					Identity:         "pi-root",
					Disposition:      d.OpsCompletionDispositionConfirmed,
					AffectedResource: "affected process instances",
					AffectedCount:    opsIntPtr(3),
				},
			}, opsCompletionProgressByPhase(events, "cancel"))
			require.Equal(t, []d.OpsCompletionProgress{
				{
					Phase:            "delete",
					CoreResource:     "process-instance tree(s)",
					Total:            1,
					Identity:         "pi-root",
					Disposition:      d.OpsCompletionDispositionConfirmed,
					AffectedResource: "affected process instances",
					AffectedCount:    opsIntPtr(3),
				},
			}, opsCompletionProgressByPhase(events, "delete"))
			require.Equal(t, []d.OpsCompletionProgress{
				{
					Phase:        "delete process definitions",
					CoreResource: "process definition(s)",
					Total:        2,
					Identity:     "pd-a",
					Disposition:  d.OpsCompletionDispositionConfirmed,
				},
				{
					Phase:        "delete process definitions",
					CoreResource: "process definition(s)",
					Total:        2,
					Identity:     "pd-b",
					Disposition:  d.OpsCompletionDispositionConfirmed,
				},
			}, opsCompletionProgressByPhase(events, "delete process definitions"))
			require.Equal(t, []d.OpsFrozenScopeProgress{
				{Phase: "cancelling process instances", CoreResource: "process instance(s)", Done: 0, Total: 1},
				{Phase: "cancelling process instances", CoreResource: "process instance(s)", Done: 1, Total: 1},
				{Phase: "deleting process instances", CoreResource: "process instance(s)", Done: 0, Total: 1},
				{Phase: "deleting process instances", CoreResource: "process instance(s)", Done: 1, Total: 1},
			}, opsFrozenScopeProgress(events))
		})
	}
}

// TestPurgeAllProcessDefinitionsForceCleanupWithoutActiveInstancesEntersDefinitionStageOnly
// proves forced APD deletion with no cleanup scope does not manufacture PI cleanup progress.
func TestPurgeAllProcessDefinitionsForceCleanupWithoutActiveInstancesEntersDefinitionStageOnly(t *testing.T) {
	var deletedPD typex.Keys
	var events []d.OpsProgressEvent

	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			searchProcessDefinitions: func(_ context.Context, _ d.ProcessDefinitionFilter, _ int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
				return []d.ProcessDefinition{
					{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 2},
					{Key: "pd-b", BpmnProcessId: "invoice", ProcessVersion: 1},
				}, nil
			},
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				cfg := services.ApplyCallOptions(opts)
				if !cfg.WithStat && deletedPD.Contains(key) {
					return d.ProcessDefinition{}, d.ErrNotFound
				}
				require.True(t, cfg.WithStat)
				return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{}}, nil
			},
		},
		stubResourceAPI{
			delete: func(_ context.Context, resourceKey string, opts ...services.CallOption) (d.ResourceDeleteResponse, error) {
				deletedPD = append(deletedPD, resourceKey)
				require.True(t, services.ApplyCallOptions(opts).SuppressProcessInstanceDetailLogs)
				return d.ResourceDeleteResponse{Ok: true, StatusCode: http.StatusOK, Status: "200 OK", DeleteHistory: true}, nil
			},
		},
	).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{
		Force:   true,
		Workers: 1,
		Progress: func(event d.OpsProgressEvent) {
			events = append(events, event)
		},
	})

	require.NoError(t, err)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeDeleted, got.Outcome)
	require.Equal(t, typex.Keys{"pd-a", "pd-b"}, deletedPD)
	require.Equal(t, []string{
		"stage:delete process definitions",
		"completion:delete process definitions:pd-a",
		"completion:delete process definitions:pd-b",
	}, opsMutationProgressSequence(events))
	require.Equal(t, []d.OpsStageProgress{
		{
			Phase:        "delete process definitions",
			CoreResource: "process definition(s)",
			Total:        opsIntPtr(2),
		},
	}, opsStageProgress(events))
	require.Empty(t, opsCompletionProgressByPhase(events, "cancel"))
	require.Empty(t, opsCompletionProgressByPhase(events, "delete"))
	require.Empty(t, opsFrozenScopeProgress(events))
}

// TestPurgeAllProcessDefinitionsNonForceDeletionEntersDefinitionStageOnly proves
// APD non-force deletion uses the ordinary worker path and emits one definition stage entry.
func TestPurgeAllProcessDefinitionsNonForceDeletionEntersDefinitionStageOnly(t *testing.T) {
	var deletedPD typex.Keys
	var events []d.OpsProgressEvent

	got, err := NewWithProcessDefinitionPurge(
		stubProcessInstanceAPI{},
		nil,
		stubProcessDefinitionAPI{
			searchProcessDefinitions: func(_ context.Context, _ d.ProcessDefinitionFilter, _ int32, _ ...services.CallOption) ([]d.ProcessDefinition, error) {
				return []d.ProcessDefinition{
					{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 2},
					{Key: "pd-b", BpmnProcessId: "invoice", ProcessVersion: 1},
				}, nil
			},
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				cfg := services.ApplyCallOptions(opts)
				if !cfg.WithStat && deletedPD.Contains(key) {
					return d.ProcessDefinition{}, d.ErrNotFound
				}
				require.True(t, cfg.WithStat)
				return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{}}, nil
			},
		},
		stubResourceAPI{
			delete: func(_ context.Context, resourceKey string, opts ...services.CallOption) (d.ResourceDeleteResponse, error) {
				deletedPD = append(deletedPD, resourceKey)
				require.True(t, services.ApplyCallOptions(opts).SuppressProcessInstanceDetailLogs)
				return d.ResourceDeleteResponse{Ok: true, StatusCode: http.StatusOK, Status: "200 OK", DeleteHistory: true}, nil
			},
		},
	).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{
		Workers: 1,
		Progress: func(event d.OpsProgressEvent) {
			events = append(events, event)
		},
	})

	require.NoError(t, err)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeDeleted, got.Outcome)
	require.Equal(t, typex.Keys{"pd-a", "pd-b"}, deletedPD)
	require.Equal(t, []string{
		"stage:delete process definitions",
		"completion:delete process definitions:pd-a",
		"completion:delete process definitions:pd-b",
	}, opsMutationProgressSequence(events))
	require.Equal(t, []d.OpsStageProgress{
		{
			Phase:        "delete process definitions",
			CoreResource: "process definition(s)",
			Total:        opsIntPtr(2),
		},
	}, opsStageProgress(events))
	require.Empty(t, opsCompletionProgressByPhase(events, "cancel"))
	require.Empty(t, opsCompletionProgressByPhase(events, "delete"))
	require.Empty(t, opsFrozenScopeProgress(events))
}

// emptyStringSliceIfNil lets tests compare logical empty collections independent of nil slice representation.
func emptyStringSliceIfNil(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}

// requireNoticeCodes compares semantic discovery notice codes without binding tests to message text.
func requireNoticeCodes(t *testing.T, notices []d.AllProcessDefinitionsPurgeWorkflowNotice, want []string) {
	t.Helper()

	got := make([]string, 0, len(notices))
	for _, notice := range notices {
		got = append(got, notice.Code)
	}
	require.Equal(t, emptyStringSliceIfNil(want), emptyStringSliceIfNil(got))
}

func opsCompletionProgressByPhase(events []d.OpsProgressEvent, phase string) []d.OpsCompletionProgress {
	out := make([]d.OpsCompletionProgress, 0, len(events))
	for _, event := range events {
		if event.Kind != d.OpsProgressEventKindCompletion || event.Completion == nil || event.Completion.Phase != phase {
			continue
		}
		out = append(out, *event.Completion)
	}
	return out
}

func opsStageProgress(events []d.OpsProgressEvent) []d.OpsStageProgress {
	out := make([]d.OpsStageProgress, 0, len(events))
	for _, event := range events {
		if event.Kind != d.OpsProgressEventKindStage || event.Stage == nil {
			continue
		}
		out = append(out, *event.Stage)
	}
	return out
}

func opsFrozenScopeProgress(events []d.OpsProgressEvent) []d.OpsFrozenScopeProgress {
	out := make([]d.OpsFrozenScopeProgress, 0, len(events))
	for _, event := range events {
		if event.Kind != d.OpsProgressEventKindFrozenScope || event.FrozenScope == nil {
			continue
		}
		out = append(out, *event.FrozenScope)
	}
	return out
}

func opsMutationProgressSequence(events []d.OpsProgressEvent) []string {
	out := make([]string, 0, len(events))
	for _, event := range events {
		switch {
		case event.Kind == d.OpsProgressEventKindStage && event.Stage != nil:
			out = append(out, "stage:"+event.Stage.Phase)
		case event.Kind == d.OpsProgressEventKindCompletion && event.Completion != nil:
			out = append(out, "completion:"+event.Completion.Phase+":"+event.Completion.Identity)
		}
	}
	return out
}

type stubProcessDefinitionAPI struct {
	pdsvc.API
	searchProcessDefinitionsPage   func(context.Context, d.ProcessDefinitionFilter, d.ProcessDefinitionPageRequest, ...services.CallOption) (d.ProcessDefinitionPage, error)
	searchProcessDefinitions       func(context.Context, d.ProcessDefinitionFilter, int32, ...services.CallOption) ([]d.ProcessDefinition, error)
	searchProcessDefinitionsLatest func(context.Context, d.ProcessDefinitionFilter, ...services.CallOption) ([]d.ProcessDefinition, error)
	getProcessDefinition           func(context.Context, string, ...services.CallOption) (d.ProcessDefinition, error)
}

type stubResourceAPI struct {
	rsvc.API
	delete func(context.Context, string, ...services.CallOption) (d.ResourceDeleteResponse, error)
}

// SupportsProcessDefinitionHistoryDeletion advertises the stub's supported delete path.
func (s stubResourceAPI) SupportsProcessDefinitionHistoryDeletion() bool { return true }

// SearchProcessDefinitionsPage delegates to the per-test process-definition page search callback.
func (s stubProcessDefinitionAPI) SearchProcessDefinitionsPage(ctx context.Context, filter d.ProcessDefinitionFilter, page d.ProcessDefinitionPageRequest, opts ...services.CallOption) (d.ProcessDefinitionPage, error) {
	if s.searchProcessDefinitionsPage != nil {
		return s.searchProcessDefinitionsPage(ctx, filter, page, opts...)
	}
	if filter.IsLatestVersion && s.searchProcessDefinitionsLatest != nil {
		items, err := s.searchProcessDefinitionsLatest(ctx, filter, opts...)
		return d.ProcessDefinitionPage{Items: items, OverflowState: d.ProcessInstanceOverflowStateNoMore}, err
	}
	if s.searchProcessDefinitions != nil {
		items, err := s.searchProcessDefinitions(ctx, filter, page.Size, opts...)
		return d.ProcessDefinitionPage{Items: items, OverflowState: d.ProcessInstanceOverflowStateNoMore}, err
	}
	panic("unexpected SearchProcessDefinitionsPage call")
}

// SearchProcessDefinitions delegates to the per-test process-definition search callback.
func (s stubProcessDefinitionAPI) SearchProcessDefinitions(ctx context.Context, filter d.ProcessDefinitionFilter, size int32, opts ...services.CallOption) ([]d.ProcessDefinition, error) {
	if s.searchProcessDefinitions == nil {
		panic("unexpected SearchProcessDefinitions call")
	}
	return s.searchProcessDefinitions(ctx, filter, size, opts...)
}

// SearchProcessDefinitionsLatest delegates to the per-test latest process-definition search callback.
func (s stubProcessDefinitionAPI) SearchProcessDefinitionsLatest(ctx context.Context, filter d.ProcessDefinitionFilter, opts ...services.CallOption) ([]d.ProcessDefinition, error) {
	if s.searchProcessDefinitionsLatest == nil {
		panic("unexpected SearchProcessDefinitionsLatest call")
	}
	return s.searchProcessDefinitionsLatest(ctx, filter, opts...)
}

// GetProcessDefinition delegates to the per-test single process-definition lookup callback.
func (s stubProcessDefinitionAPI) GetProcessDefinition(ctx context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
	if s.getProcessDefinition != nil {
		return s.getProcessDefinition(ctx, key, opts...)
	}
	if services.ApplyCallOptions(opts).WithStat {
		return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{}}, nil
	}
	panic("unexpected GetProcessDefinition call")
}

// Delete delegates to the per-test resource deletion callback.
func (s stubResourceAPI) Delete(ctx context.Context, resourceKey string, opts ...services.CallOption) (d.ResourceDeleteResponse, error) {
	if s.delete == nil {
		panic("unexpected Delete call")
	}
	return s.delete(ctx, resourceKey, opts...)
}

// TestPurgeAllProcessDefinitionsUnfinishedPreflight proves that suspended and
// transition observations block at purge preflight even when active is zero.
func TestPurgeAllProcessDefinitionsUnfinishedPreflight(t *testing.T) {
	for _, population := range []struct {
		name                     string
		active, suspended, union int64
	}{
		{"suspended", 0, 3, 3}, {"mixed", 2, 3, 5}, {"transition", 0, 0, 1},
	} {
		for _, dry := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/dry=%t", population.name, dry), func(t *testing.T) {
				got, err := NewWithProcessDefinitionPurge(stubProcessInstanceAPI{}, nil, stubProcessDefinitionAPI{
					getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
						require.True(t, services.ApplyCallOptions(opts).WithStat)
						return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{Active: population.active, Suspended: population.suspended, SuspendedCountSupported: true, Unfinished: &population.union}}, nil
					},
				}, stubResourceAPI{delete: func(context.Context, string, ...services.CallOption) (d.ResourceDeleteResponse, error) {
					t.Fatal("preflight must not mutate")
					return d.ResourceDeleteResponse{}, nil
				}}).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{DryRun: dry, DiscoveredCandidateProcessDefinitionKeys: typex.Keys{"pd-a"}})
				if dry {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, d.ErrPrecondition)
					require.Equal(t, d.OpsWorkflowStepStatusBlocked, got.Deletion.Status)
				}
				require.True(t, got.DeletePlan.RequiresForce)
				require.Equal(t, population.union, got.DeletePlan.AffectedProcessInstanceCount)
				require.Equal(t, population.active, got.DeletePlan.ActiveProcessInstanceCount)
				require.Equal(t, population.union, got.DeletePlan.UnfinishedProcessInstanceCount)
				require.Equal(t, population.suspended, got.DeletePlan.SuspendedProcessInstanceCount)
				require.True(t, got.DeletePlan.SuspendedCountSupported)
				require.Equal(t, got.DeletePlan, got.Report.DeletePlan)
				require.False(t, got.Deletion.Submitted)
			})
		}
	}
}

// TestPurgeAllProcessDefinitionsSuspendedSupport requires complete supported
// observations, never an empty/skipped or partly unavailable aggregate.
func TestPurgeAllProcessDefinitionsSuspendedSupport(t *testing.T) {
	for _, scenario := range []string{"supported zero", "unsupported", "mixed support", "skipped", "failed read"} {
		t.Run(scenario, func(t *testing.T) {
			opts := []services.CallOption{}
			if scenario == "skipped" {
				opts = append(opts, services.WithNoStateCheck())
			}
			got, err := NewWithProcessDefinitionPurge(stubProcessInstanceAPI{}, nil, stubProcessDefinitionAPI{
				getProcessDefinition: func(_ context.Context, key string, _ ...services.CallOption) (d.ProcessDefinition, error) {
					require.NotEqual(t, "skipped", scenario)
					if scenario == "failed read" && key == "pd-b" {
						return d.ProcessDefinition{}, d.ErrUnavailable
					}
					zero := int64(0)
					stats := &d.ProcessDefinitionStatistics{SuspendedCountSupported: true, Unfinished: &zero}
					if scenario == "unsupported" || (scenario == "mixed support" && key == "pd-b") {
						stats = &d.ProcessDefinitionStatistics{}
					}
					return d.ProcessDefinition{Key: key, Statistics: stats}, nil
				},
			}, stubResourceAPI{}).PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{DryRun: true, Workers: 1, DiscoveredCandidateProcessDefinitionKeys: typex.Keys{"pd-a", "pd-b"}}, opts...)
			if scenario == "failed read" {
				require.ErrorIs(t, err, d.ErrUnavailable)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, scenario == "supported zero", got.DeletePlan.SuspendedCountSupported)
			require.Zero(t, got.DeletePlan.UnfinishedProcessInstanceCount)
			require.False(t, got.DeletePlan.RequiresForce)
		})
	}
}

// TestPurgeSkipListenersControls ensures invalid combinations never discover or mutate scope.
func TestPurgeSkipListenersControls(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		request d.AllProcessDefinitionsPurgeRequest
		options []services.CallOption
		want    error
	}{
		{name: "preview requires force", request: d.AllProcessDefinitionsPurgeRequest{SkipListeners: true, DryRun: true}, want: d.ErrValidation},
		{name: "state check required", request: d.AllProcessDefinitionsPurgeRequest{SkipListeners: true, Force: true, DryRun: true}, options: []services.CallOption{services.WithNoStateCheck()}, want: d.ErrValidation},
		{name: "keys are not approval", request: d.AllProcessDefinitionsPurgeRequest{SkipListeners: true, Force: true, DryRun: true, DiscoveredCandidateProcessDefinitionKeys: []string{}}, want: d.ErrValidation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := NewWithProcessDefinitionPurge(stubProcessInstanceAPI{}, nil, stubProcessDefinitionAPI{}, stubResourceAPI{})
			result, err := api.PurgeAllProcessDefinitions(context.Background(), tc.request, tc.options...)
			require.ErrorIs(t, err, tc.want)
			require.Nil(t, result.ApprovedPlan)
			require.True(t, result.Report.SkipListeners)
			require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeFailed, result.Outcome)
			require.False(t, result.Deletion.Submitted)
		})
	}
}

// TestPurgeSkipListenersDefinitionDispatch verifies fail-fast reports only
// dispatched keys and stage interruption has no submission evidence.
func TestPurgeSkipListenersDefinitionDispatch(t *testing.T) {
	t.Parallel()
	for _, interrupt := range []bool{false, true} {
		t.Run(fmt.Sprintf("interrupt=%t", interrupt), func(t *testing.T) {
			keys := typex.Keys{"20", "30", "40"}
			tenant := "<default>"
			pd := stubProcessDefinitionAPI{
				searchProcessDefinitionsPage: func(_ context.Context, _ d.ProcessDefinitionFilter, req d.ProcessDefinitionPageRequest, _ ...services.CallOption) (d.ProcessDefinitionPage, error) {
					return d.ProcessDefinitionPage{Request: req, OverflowState: d.ProcessInstanceOverflowStateNoMore,
						Items: []d.ProcessDefinition{{Key: "20", TenantId: tenant}, {Key: "30", TenantId: tenant}, {Key: "40", TenantId: tenant}}}, nil
				},
				getProcessDefinition: func(_ context.Context, key string, _ ...services.CallOption) (d.ProcessDefinition, error) {
					return d.ProcessDefinition{Key: key, TenantId: tenant, Statistics: &d.ProcessDefinitionStatistics{}}, nil
				},
			}

			var dispatched typex.Keys
			resource := stubResourceAPI{delete: func(_ context.Context, key string, _ ...services.CallOption) (d.ResourceDeleteResponse, error) {
				dispatched = append(dispatched, key)
				if key == "30" {
					return d.ResourceDeleteResponse{}, d.ErrForbidden
				}
				return d.ResourceDeleteResponse{Ok: true, StatusCode: http.StatusAccepted}, nil
			}}
			api := NewWithProcessDefinitionPurge(stubProcessInstanceAPI{}, nil, pd, resource)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			result, err := api.PurgeAllProcessDefinitions(ctx, d.AllProcessDefinitionsPurgeRequest{
				SkipListeners: true, Force: true, NoWait: true, FailFast: true, Workers: 1,
				Progress: func(event d.OpsProgressEvent) {
					if interrupt && event.Stage != nil && event.Stage.Phase == "delete process definitions" {
						cancel()
					}
				},
			})
			require.Equal(t, keys, result.DeletePlan.CandidateProcessDefinitionKeys)
			require.Equal(t, d.OpsWorkflowStepStatusSkipped, result.Listeners.Status)
			require.False(t, result.Deletion.HistoryStarted)
			require.False(t, result.Deletion.Confirmed)
			require.Equal(t, result.Deletion, result.Report.Deletion)
			if interrupt {
				require.ErrorIs(t, err, context.Canceled)
				require.Empty(t, dispatched)
				require.Empty(t, result.Deletion.Items)
				require.Empty(t, result.Deletion.SubmittedProcessDefinitionKeys)
				require.False(t, result.Deletion.Submitted)
				require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeFailed, result.Outcome)
				return
			}
			require.ErrorIs(t, err, d.ErrForbidden)
			require.Equal(t, typex.Keys{"20", "30"}, dispatched)
			require.Equal(t, dispatched, result.Deletion.SubmittedProcessDefinitionKeys)
			require.True(t, result.Deletion.Submitted)
			require.Equal(t, d.AllProcessDefinitionsPurgeOutcomePartiallyFailed, result.Outcome)
			require.Len(t, result.Deletion.Items, 2)
			require.Equal(t, "30", result.Deletion.Items[1].Key)
			require.False(t, result.Deletion.Items[1].Ok)
		})
	}
}

// TestPurgeSkipListenersUnresolvedRootBlocksDeletion checks that partial work
// survives both deadline expiry and a definitive later-stage error.
func TestPurgeSkipListenersUnresolvedRootBlocksDeletion(t *testing.T) {
	for _, tc := range []struct {
		name, blocker, reason string
		pageErr, want         error
		noWait                bool
		observed              int
	}{
		{name: "deadline", blocker: "root_cancellation", reason: "deadline_exceeded", want: context.DeadlineExceeded, noWait: true, observed: 1},
		{name: "later search", blocker: "listener_search", pageErr: d.ErrNotFound, want: d.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newPurgeListenerFixture(t)
				conflict := common.MarkPurgeRootCancellationRequestFailure("101", httpc.WithHTTPStatus(d.ErrConflict, 409))
				f.cancelRoot = func(context.Context, string) (d.CancelResponse, error) {
					return d.CancelResponse{PostAttempted: true}, conflict
				}
				f.scripts = []purgeListenerRoundFixture{
					{state: d.StateActive, jobs: []d.Job{purgeListenerJob("701", "102", "CREATED")}},
					{state: d.StateActive, pageErr: tc.pageErr},
				}
				f.readJob = func(_ context.Context, key string, attempt int) (d.Job, error) {
					state := "CREATED"
					if attempt > 1 {
						state = "COMPLETED"
					}
					return purgeListenerJob(key, "102", state), nil
				}
				ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
				defer cancel()
				f.deadline, _ = ctx.Deadline()
				// Neither deletion port may be reached even when confirmation is skipped.
				pi := f.svc.piAPI.(purgeListenerInstancePort)
				pi.deleteProcessInstance = func(ctx context.Context, key string, _ ...services.CallOption) (d.DeleteResponse, error) {
					f.record(ctx, "delete history "+key)
					t.Error("unexpected history deletion")
					return d.DeleteResponse{}, d.ErrInternal
				}
				f.svc.piAPI = pi
				f.svc.resourceAPI = stubResourceAPI{delete: func(context.Context, string, ...services.CallOption) (d.ResourceDeleteResponse, error) {
					t.Error("unexpected definition deletion")
					return d.ResourceDeleteResponse{}, d.ErrInternal
				}}
				result := newAllProcessDefinitionsPurgeResult(d.AllProcessDefinitionsPurgeRequest{
					SkipListeners: true, Force: true, NoWait: tc.noWait, FailFast: true, Workers: 1,
				})
				result, err := f.svc.executePurgeListenerScope(ctx, result, f.scope)
				require.ErrorIs(t, err, tc.want)
				require.ErrorIs(t, err, conflict)
				require.Equal(t, d.AllProcessDefinitionsPurgeOutcomeFailed, result.Outcome)
				require.Equal(t, tc.blocker, result.Listeners.Blocker)
				require.Equal(t, []d.PurgeRootOutcome{{
					RootKey: "101", Request: "failed", StatusCode: 409, ObservedState: d.StateActive, Resolution: "unresolved", Reason: tc.reason,
				}}, result.Listeners.RootOutcomes)
				require.Equal(t, 1, result.Listeners.AttemptedCount)
				require.Equal(t, 1, result.Listeners.AcceptedCount)
				require.Equal(t, tc.observed, result.Listeners.ObservedCompletedCount)
				require.Equal(t, result.Listeners, result.Report.Listeners)
				require.False(t, result.Deletion.HistoryStarted)
				require.False(t, result.Deletion.Submitted)
				require.Empty(t, result.Deletion.Items)
				require.NotContains(t, f.orderedCalls(), "drain 20")
			})
		})
	}
}
