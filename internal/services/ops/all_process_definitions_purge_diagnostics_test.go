// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/grafvonb/c8volt/config"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	jsvc "github.com/grafvonb/c8volt/internal/services/job"
	"github.com/grafvonb/c8volt/internal/services/job/completion"
	pitraversal "github.com/grafvonb/c8volt/internal/services/processinstance/traversal"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/require"
)

type ordinaryPurgeDiagnosticJobPort struct {
	jsvc.API
	search func(context.Context, d.CompletionRequest) ([]d.Job, error)
}

func (p ordinaryPurgeDiagnosticJobPort) PrepareJobCompletionBatch(ctx context.Context, req d.CompletionRequest, opts ...services.CallOption) (d.PreparedCompletionBatch, error) {
	jobs, searchErr := p.search(ctx, req)
	return completion.Prepare(ctx, req, "", config.BackoffConfig{}, completion.ReadPorts{
		ResolveScope: func(_ context.Context, query d.JobSearchQuery, _ ...services.CallOption) (*d.CompiledJobScope, error) {
			return &d.CompiledJobScope{Strategy: d.JobScopeNative, Request: query.ProcessScope.Clone(), InstanceKeys: slices.Clone(query.ProcessScope.Keys)}, nil
		},
		Search: func(_ context.Context, _ d.JobSearchQuery, page d.JobPageRequest, _ ...services.CallOption) (d.JobSearchPage, error) {
			if searchErr != nil {
				return d.JobSearchPage{}, searchErr
			}
			return d.JobSearchPage{Request: page, Items: jobs, RawItemCount: int32(len(jobs)), NextFrom: int32(len(jobs)), OverflowState: d.ProcessInstanceOverflowStateNoMore}, nil
		},
	}, opts...)
}

func TestOrdinaryPurgeListenerScopeAndReadOnlyCheck(t *testing.T) {
	plan := d.AllProcessDefinitionsPurgeDeletePlan{Items: []d.DeleteProcessDefinitionPlanItem{
		{CancellationPlan: d.DryRunPIKeyExpansion{Collected: []string{"102", "101"}}},
		{CancellationPlan: d.DryRunPIKeyExpansion{Collected: []string{"102", "103"}}},
	}}
	keys := ordinaryPurgeListenerScope(plan)
	require.Equal(t, []string{"101", "102", "103"}, keys)
	reads := 0
	service := &Service{jobAPI: ordinaryPurgeDiagnosticJobPort{search: func(_ context.Context, req d.CompletionRequest) ([]d.Job, error) {
		reads++
		require.Equal(t, keys, req.Selection.ProcessScope.Keys)
		require.Equal(t, d.CompletionFilter{Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"}, req.Selection.Filter)
		require.Zero(t, req.Selection.Limit)
		return []d.Job{
			{Key: "201", ProcessInstanceKey: "101", State: "CREATED", Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"},
			{Key: "202", ProcessInstanceKey: "102", State: "COMPLETED", Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"},
		}, nil
	}}}
	count, err := service.countOrdinaryPurgeCancellationListeners(context.Background(), keys, "")
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Equal(t, 1, reads)

	_, err = service.countOrdinaryPurgeCancellationListeners(context.Background(), nil, "")
	require.Error(t, err)
	require.Equal(t, 1, reads, "empty scope must not cause an unfiltered job search")
}

func TestOrdinaryPurgeListenerCheckNeverTurnsIncompleteEvidenceIntoZero(t *testing.T) {
	service := &Service{jobAPI: ordinaryPurgeDiagnosticJobPort{search: func(context.Context, d.CompletionRequest) ([]d.Job, error) {
		return nil, errors.New("page two unavailable")
	}}}
	count, err := service.countOrdinaryPurgeCancellationListeners(context.Background(), []string{"101"}, "")
	require.Error(t, err)
	require.Zero(t, count)
	require.Equal(t, "cancellation_listener_check_unavailable", ordinaryPurgeListenerCheckUnavailableNotice("preview").Code)
	service.jobAPI = ordinaryPurgeDiagnosticJobPort{search: func(context.Context, d.CompletionRequest) ([]d.Job, error) {
		return []d.Job{{Key: "201", ProcessInstanceKey: "999", State: "CREATED", Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"}}, nil
	}}
	count, err = service.countOrdinaryPurgeCancellationListeners(context.Background(), []string{"101"}, "")
	require.NoError(t, err)
	require.Zero(t, count, "an out-of-scope job cannot become a pending warning")
}

func TestOrdinaryForcePurgePreviewReportsScopedPendingListeners(t *testing.T) {
	searches := 0
	var searchErr error
	service := NewWithRepairDependencies(nil,
		stubProcessInstanceAPI{
			validateStates: func(d.States) error { return nil },
			searchPage: func(_ context.Context, filter d.ProcessInstanceFilter, _ d.ProcessInstancePageRequest, _ ...services.CallOption) (d.ProcessInstancePage, error) {
				require.Equal(t, "301", filter.ProcessDefinitionKey)
				return d.ProcessInstancePage{Items: []d.ProcessInstance{{Key: "101", RootProcessInstanceKey: "101", State: d.StateActive}}, OverflowState: d.ProcessInstanceOverflowStateNoMore}, nil
			},
			ancestryResult: func(_ context.Context, key string, _ ...services.CallOption) (pitraversal.Result, error) {
				return pitraversal.Result{RootKey: key, Keys: []string{key}, Outcome: pitraversal.OutcomeComplete}, nil
			},
			descendantsResult: func(_ context.Context, key string, _ ...services.CallOption) (pitraversal.Result, error) {
				return pitraversal.Result{RootKey: key, Keys: []string{key}, Outcome: pitraversal.OutcomeComplete}, nil
			},
		}, nil,
		stubProcessDefinitionAPI{
			searchProcessDefinitions: func(context.Context, d.ProcessDefinitionFilter, int32, ...services.CallOption) ([]d.ProcessDefinition, error) {
				return []d.ProcessDefinition{{Key: "301", BpmnProcessId: "example", ProcessVersion: 1}}, nil
			},
			getProcessDefinition: func(_ context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				require.True(t, services.ApplyCallOptions(opts).WithStat)
				one := int64(1)
				return d.ProcessDefinition{Key: key, Statistics: &d.ProcessDefinitionStatistics{Active: one, Unfinished: &one, SuspendedCountSupported: true}}, nil
			},
		},
		stubResourceAPI{delete: func(context.Context, string, ...services.CallOption) (d.ResourceDeleteResponse, error) {
			t.Fatal("preview must not delete")
			return d.ResourceDeleteResponse{}, nil
		}},
		ordinaryPurgeDiagnosticJobPort{search: func(_ context.Context, req d.CompletionRequest) ([]d.Job, error) {
			searches++
			require.Equal(t, []string{"101"}, req.Selection.ProcessScope.Keys)
			if searchErr != nil {
				return nil, searchErr
			}
			return []d.Job{{Key: "201", ProcessInstanceKey: "101", State: "CREATED", Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"}}, nil
		}}, toolx.V810)
	result, err := service.PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{Force: true, DryRun: true})
	require.NoError(t, err)
	require.Equal(t, d.AllProcessDefinitionsPurgeOutcomePlanned, result.Outcome)
	require.Equal(t, 1, searches)
	require.Len(t, result.Notices, 1)
	require.Equal(t, "pending_cancellation_listeners", result.Notices[0].Code)
	require.Contains(t, result.Notices[0].Message, "--force --skip-listeners")
	require.Equal(t, "1", result.Report.Notices[0].Details["count"])
	searchErr = errors.New("incomplete search")
	result, err = service.PurgeAllProcessDefinitions(context.Background(), d.AllProcessDefinitionsPurgeRequest{Force: true, DryRun: true})
	require.NoError(t, err, "an optional diagnostic read must not block planning")
	require.Equal(t, 2, searches)
	require.Len(t, result.Notices, 1)
	require.Equal(t, "cancellation_listener_check_unavailable", result.Notices[0].Code)
	require.NotContains(t, result.Notices[0].Message, "0 pending")
}

func TestOrdinaryPurgeListenerWatcherFindsLateJobWithoutCompletingIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		searches := 0
		service := &Service{
			log: slog.New(slog.NewTextHandler(io.Discard, nil)),
			jobAPI: ordinaryPurgeDiagnosticJobPort{search: func(_ context.Context, req d.CompletionRequest) ([]d.Job, error) {
				searches++
				require.Equal(t, []string{"101"}, req.Selection.ProcessScope.Keys)
				if searches == 1 {
					return nil, nil
				}
				return []d.Job{{Key: "201", ProcessInstanceKey: "101", State: "CREATED", Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"}}, nil
			}},
		}
		start, done := make(chan struct{}), make(chan struct{})
		observed := service.watchOrdinaryPurgeCancellationListeners(context.Background(), start, done, []string{"101"}, "", 0)
		close(start)
		time.Sleep(5 * time.Second)
		synctest.Wait()
		close(done)
		notice := <-observed
		require.NotNil(t, notice)
		require.Equal(t, "pending_cancellation_listeners", notice.Code)
		require.Equal(t, "cancellation_wait", notice.Details["phase"])
		require.GreaterOrEqual(t, searches, 2)
	})
}
