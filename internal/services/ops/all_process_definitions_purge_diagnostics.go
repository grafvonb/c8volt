// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/internal/services/job/completion"
)

const ordinaryPurgeListenerCheckInterval = 2 * time.Second

// ordinaryPurgeListenerScope is the exact affected instance set from the
// validated force plan. An empty set must never become an unscoped job search.
func ordinaryPurgeListenerScope(plan d.AllProcessDefinitionsPurgeDeletePlan) []string {
	var keys []string
	for _, item := range plan.Items {
		if len(item.CancellationPlan.Collected) > 0 {
			keys = append(keys, item.CancellationPlan.Collected...)
		} else {
			keys = append(keys, item.UnfinishedProcessInstanceKeys...)
		}
	}
	slices.SortFunc(keys, common.CompareJobScopeKeys)
	return slices.Compact(keys)
}

// countOrdinaryPurgeCancellationListeners performs a complete, read-only
// search. The shared validator rejects incomplete, changed, or out-of-scope
// evidence; such a search is never reported as zero pending jobs.
func (s *Service) countOrdinaryPurgeCancellationListeners(ctx context.Context, keys []string, tenant string, opts ...services.CallOption) (int, error) {
	if len(keys) == 0 || s.jobAPI == nil {
		return 0, fmt.Errorf("scoped cancellation listener check is unavailable")
	}
	checkOpts := append(slices.Clone(opts), services.WithPurgeCancellationListenerTenant(tenant))
	batch, err := s.jobAPI.PrepareJobCompletionBatch(ctx, d.CompletionRequest{Selection: d.CompletionSelection{
		Mode: d.CompletionSelectionSearch, InputForm: d.CompletionInputFilters,
		ProcessScope: &d.ProcessScopeRequest{Keys: slices.Clone(keys)},
		Filter:       d.CompletionFilter{Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"},
	}}, checkOpts...)
	if err != nil {
		return 0, err
	}
	pending, _, err := completion.NarrowCancellationListenerBatch(batch, keys, tenant, nil)
	return len(pending), err
}

func ordinaryPurgeListenerNotice(count int, phase string) d.AllProcessDefinitionsPurgeWorkflowNotice {
	job, worker := "jobs", "Their workers may need to handle them"
	if count == 1 {
		job, worker = "job", "Its worker may need to handle it"
	}
	return d.AllProcessDefinitionsPurgeWorkflowNotice{
		Code: "pending_cancellation_listeners", Severity: "warning",
		Message: fmt.Sprintf("Found %d pending cancellation task listener %s on affected process instances. %s before cancellation can finish. To complete eligible listeners without running their handlers, rerun with --force --skip-listeners.", count, job, worker),
		Details: map[string]string{"count": strconv.Itoa(count), "phase": phase},
	}
}

func ordinaryPurgeListenerCheckUnavailableNotice(phase string) d.AllProcessDefinitionsPurgeWorkflowNotice {
	return d.AllProcessDefinitionsPurgeWorkflowNotice{
		Code: "cancellation_listener_check_unavailable", Severity: "warning",
		Message: "Could not verify pending cancellation task listeners in the affected process instances; this check does not establish that none are pending.",
		Details: map[string]string{"phase": phase},
	}
}

// watchOrdinaryPurgeCancellationListeners observes jobs only while the normal
// force cancellation stage is running. It never submits a job completion.
// The caller closes done and waits for the returned channel before using the
// observed notice, so result assembly remains single-threaded.
func (s *Service) watchOrdinaryPurgeCancellationListeners(ctx context.Context, start, done <-chan struct{}, keys []string, tenant string, initialCount int, opts ...services.CallOption) <-chan *d.AllProcessDefinitionsPurgeWorkflowNotice {
	result := make(chan *d.AllProcessDefinitionsPurgeWorkflowNotice, 1)
	go func() {
		defer close(result)
		select {
		case <-start:
		case <-done:
			return
		case <-ctx.Done():
			return
		}
		ticker := time.NewTicker(ordinaryPurgeListenerCheckInterval)
		defer ticker.Stop()
		warnedPending := false
		warnedUnavailable := false
		var observed *d.AllProcessDefinitionsPurgeWorkflowNotice
		for {
			select {
			case <-done:
				result <- observed
				return
			case <-ctx.Done():
				result <- observed
				return
			case <-ticker.C:
			}
			count, err := s.countOrdinaryPurgeCancellationListeners(ctx, keys, tenant, opts...)
			if ctx.Err() != nil {
				result <- observed
				return
			}
			if err != nil {
				if !warnedUnavailable {
					notice := ordinaryPurgeListenerCheckUnavailableNotice("cancellation_wait")
					s.log.Warn(notice.Message)
					observed = &notice
					warnedUnavailable = true
				}
				continue
			}
			if count > 0 && count != initialCount && !warnedPending {
				notice := ordinaryPurgeListenerNotice(count, "cancellation_wait")
				s.log.Warn(notice.Message)
				observed = &notice
				warnedPending = true
			}
		}
	}()
	return result
}
