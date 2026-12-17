// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"context"
	"errors"
	"fmt"
	"slices"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/internal/services/httpc"
	"github.com/grafvonb/c8volt/internal/services/job/completion"
	pdsvc "github.com/grafvonb/c8volt/internal/services/processdefinition"
	pisvc "github.com/grafvonb/c8volt/internal/services/processinstance"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/grafvonb/c8volt/toolx/poller"
	"github.com/grafvonb/c8volt/toolx/pool"
	"github.com/grafvonb/c8volt/typex"
)

// purgeCancellationEvidence carries partial reports on failure. Families are
// returned only after the ordered checks authorize deletion.
type purgeCancellationEvidence struct {
	report   d.PurgeListenerReport
	roots    []d.Reporter
	families []d.ProcessInstanceMutationFamily
}

// purgeCancellationRun keeps the approved identities and the first-selection
// order of handled jobs. Each round discards its search and execution batches.
type purgeCancellationRun struct {
	evidence purgeCancellationEvidence
	jobIndex map[string]int
	owners   map[string]string
	members  []d.ProcessInstance
	keys     []string
	tenant   string
	workers  int
	request  d.AllProcessDefinitionsPurgeRequest
	options  []services.CallOption
}

// coordinatePurgeCancellationListeners runs the safety checks on a validated,
// nonempty scope. Root submissions and all checks share one cancellation window.
func (s *Service) coordinatePurgeCancellationListeners(ctx context.Context, scope d.AllProcessDefinitionsPurgeScope, request d.AllProcessDefinitionsPurgeRequest, opts ...services.CallOption) (purgeCancellationEvidence, error) {
	run := purgeCancellationRun{
		jobIndex: make(map[string]int),
		owners:   make(map[string]string),
		tenant:   scope.Intent.Tenant,
		request:  request,
	}
	roots := make(typex.Keys, 0, len(scope.Families))
	rootFacts := make(map[string]d.ProcessInstance, len(scope.Families))
	for _, family := range scope.Families {
		roots = append(roots, family.RootKey)
		rootFacts[family.RootKey] = family.Items[0]
		for _, member := range family.Items {
			run.keys = append(run.keys, member.Key)
			run.members = append(run.members, member)
			run.owners[member.Key] = member.TenantId
		}
	}
	slices.SortFunc(run.keys, common.CompareJobScopeKeys)
	run.evidence.report.RootCount = len(roots)
	run.evidence.report.InstanceCount = len(run.members)
	run.workers = toolx.DetermineNoOfWorkers(len(run.members), request.Workers, request.NoWorkerLimit)
	run.evidence.report.Status = d.OpsWorkflowStepStatusBlocked
	run.evidence.report.Blocker = "root_cancellation"
	if len(roots) == 0 || s.jobAPI == nil {
		return run.evidence, fmt.Errorf("%w: cancellation listener handling requires a nonempty approved family and scoped job service", d.ErrPrecondition)
	}

	// Explicit definition keys can authorize a different tenant, and the
	// approved members still constrain every candidate when tenant is omitted.
	if scope.Intent.Selection.Key != "" && run.tenant != "" {
		run.tenant = scope.DeletePlan.Items[0].TenantId
	}
	run.options = append(purgeListenerStageOptions(scope, request, false, opts), services.WithPurgeCancellationListenerTenant(run.tenant))
	cancelOpts := append(slices.Clone(run.options), services.WithNoWait(), func(cfg *services.CallCfg) {
		cfg.PurgeCancellationRoots = rootFacts
	})

	ctx, cancel := context.WithTimeout(ctx, poller.DefaultCompletionTimeout)
	defer cancel()
	rootCount, affected := len(roots), len(run.members)
	reportPurgeListenerStage(request.Progress, d.OpsStageProgress{
		Phase: "cancel", CoreResource: "process-instance tree(s)", Total: &rootCount, PlannedAffectedCount: &affected,
	})
	if err := ctx.Err(); err != nil {
		return run.evidence, err
	}
	reports, err := pisvc.CancelProcessInstances(ctx, s.piAPI, s.log, roots, request.Workers, len(run.members), cancelOpts...)
	run.evidence.roots = reports
	if err = errors.Join(err, ctx.Err()); err != nil {
		return run.evidence, err
	}
	if err = verifyPurgeCancellationRoots(roots, reports); err != nil {
		return run.evidence, err
	}

	reportPurgeListenerStage(request.Progress, d.OpsStageProgress{Phase: "drain process instances"})
	err = poller.WaitForCompletion(ctx, s.log, poller.DefaultCompletionTimeout, true, func(ctx context.Context) (poller.JobPollStatus, error) {
		done, err := s.checkPurgeCancellationRound(ctx, scope.DeletePlan.Items, &run)
		return poller.JobPollStatus{Success: done, Message: run.evidence.report.Blocker}, err
	})
	run.finishListenerCounts()
	if err = errors.Join(err, ctx.Err()); err != nil {
		return run.evidence, err
	}
	// Copy only the final states back to the approved, parent-first graph.
	families := slices.Clone(scope.Families)
	offset := 0
	for i := range families {
		family := &families[i]
		n := len(family.Items)
		family.Items = slices.Clone(run.members[offset : offset+n])
		family.Keys = slices.Clone(family.Keys)
		offset += n
	}
	if err := ctx.Err(); err != nil {
		return run.evidence, err
	}
	run.evidence.families = families
	run.evidence.report.Status = d.OpsWorkflowStepStatusConfirmed
	run.evidence.report.Blocker = ""
	return run.evidence, nil
}

// purgeListenerStageOptions applies the effective controls last. A verified
// explicit foreign-tenant definition needs exact reads through confirmation.
func purgeListenerStageOptions(scope d.AllProcessDefinitionsPurgeScope, request d.AllProcessDefinitionsPurgeRequest, noWait bool, opts []services.CallOption) []services.CallOption {
	exactForeignTenant := scope.Intent.Selection.Key != "" && scope.Intent.Tenant != "" && scope.DeletePlan.Items[0].TenantId != scope.Intent.Tenant
	return append(slices.Clone(opts), func(cfg *services.CallCfg) {
		cfg.NoWait = noWait
		cfg.NoStateCheck = false
		cfg.DryRun = false
		cfg.Force = false
		cfg.IgnoreTenant = scope.Intent.IgnoreTenant || exactForeignTenant
		cfg.FailFast = request.FailFast
		cfg.NoWorkerLimit = request.NoWorkerLimit
		cfg.Progress = request.Progress
		cfg.SuppressWorkflowDetailLogs = true
		cfg.SuppressProcessInstanceDetailLogs = true
	})
}

// reportPurgeListenerStage emits stage facts without per-round output.
func reportPurgeListenerStage(progress func(d.OpsProgressEvent), stage d.OpsStageProgress) {
	if progress != nil {
		progress(d.OpsProgressEvent{Kind: d.OpsProgressEventKindStage, Stage: &stage})
	}
}

// verifyPurgeCancellationRoots requires positive evidence for every approved
// root, including terminal prechecks that skipped submission.
func verifyPurgeCancellationRoots(roots typex.Keys, reports []d.Reporter) error {
	if len(roots) != len(reports) {
		return fmt.Errorf("%w: incomplete root cancellation results", d.ErrMalformedResponse)
	}
	for i, report := range reports {
		if report.Key != roots[i] {
			return fmt.Errorf("%w: missing or mismatched root cancellation result", d.ErrMalformedResponse)
		}
		if !report.Ok {
			cause := d.ErrPrecondition
			if report.StatusCode >= 400 {
				cause = httpc.MapHTTPToDomain(report.StatusCode)
			}
			return fmt.Errorf("%w: approved root cancellation was rejected", cause)
		}
	}
	return nil
}

// checkPurgeCancellationRound orders family reads, exhaustive job proof and
// definition counts. Only a fresh round with no pending work can check drain.
func (s *Service) checkPurgeCancellationRound(ctx context.Context, definitions []d.DeleteProcessDefinitionPlanItem, run *purgeCancellationRun) (bool, error) {
	report := &run.evidence.report
	report.Blocker = "instance_state"
	stopped, err := s.observePurgeCancellationMembers(ctx, run)
	if err != nil {
		return false, err
	}

	report.Blocker = "listener_search"
	source, err := s.jobAPI.PrepareJobCompletionBatch(ctx, d.CompletionRequest{Selection: d.CompletionSelection{
		Mode: d.CompletionSelectionSearch, InputForm: d.CompletionInputFilters,
		ProcessScope: &d.ProcessScopeRequest{Keys: slices.Clone(run.keys)},
		Filter:       d.CompletionFilter{Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"},
	}}, run.options...)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return false, err
	}
	pending, subset, err := completion.NarrowCancellationListenerBatch(source, run.keys, run.tenant, func(key string) bool {
		_, handled := run.jobIndex[key]
		return handled
	})
	if err != nil {
		return false, err
	}
	report.Rounds++

	report.Blocker = "listener_completion"
	if err := run.observeListenerSearch(source.Candidates); err != nil {
		return false, err
	}
	unresolved, err := s.reobservePurgeListeners(ctx, run)
	if err != nil {
		return false, err
	}
	if len(subset.Candidates) > 0 {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		executed, runErr := s.jobAPI.ExecuteJobCompletionBatch(ctx, subset, run.request.Workers, run.options...)
		mergeErr := run.mergeListenerBatch(subset.Candidates, executed.Outcomes, runErr != nil)
		if err := errors.Join(runErr, mergeErr, ctx.Err()); err != nil {
			return false, err
		}
	}
	if len(pending) > 0 || unresolved {
		return false, nil
	}
	report.Blocker = "instance_state"
	if !stopped {
		return false, nil
	}

	report.Blocker = "definition_drain"
	unfinished, err := pdsvc.CountCurrentUnfinishedProcessInstancesForDefinitions(ctx, s.pdAPI, definitions, run.options...)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return false, err
	}
	return unfinished == 0, nil
}

// observePurgeCancellationMembers retains only refreshed state. A not-found
// lookup uses the established instance waiter rule for confirmed absence.
func (s *Service) observePurgeCancellationMembers(ctx context.Context, run *purgeCancellationRun) (bool, error) {
	states, err := pool.ExecuteSlice(ctx, run.members, run.workers, run.request.FailFast, func(ctx context.Context, member d.ProcessInstance, _ int) (d.State, error) {
		state, observed, err := s.piAPI.GetProcessInstanceStateByKey(ctx, member.Key, run.options...)
		if errors.Is(err, d.ErrNotFound) {
			return d.StateAbsent, nil
		}
		if err != nil {
			return d.StateUnknown, err
		}
		if !state.EqualsIgnoreCase(observed.State) {
			return d.StateUnknown, fmt.Errorf("%w: inconsistent approved instance state", d.ErrMalformedResponse)
		}
		if err := common.ValidatePurgeProcessInstanceObservation(member, observed); err != nil {
			return d.StateUnknown, err
		}
		return state, nil
	})
	if err = errors.Join(err, ctx.Err()); err != nil {
		return false, err
	}
	stopped := true
	for i, state := range states {
		run.members[i].State = state
		stopped = stopped && state.IsTerminal()
	}
	return stopped, nil
}

// observeListenerSearch uses full-round terminal evidence for known jobs
// without forgetting pending hits or accepting a changed owner or tenant.
func (run *purgeCancellationRun) observeListenerSearch(candidates []d.CompletionCandidate) error {
	for _, candidate := range candidates {
		key, keyOK := d.CanonicalJobScopeKey(candidate.Key)
		owner, ownerOK := d.CanonicalJobScopeKey(candidate.ProcessInstanceKey)
		index, tracked := run.jobIndex[key]
		tenant, approved := run.owners[owner]
		if !keyOK || !ownerOK || !approved || tenant != candidate.TenantId || (tracked && run.evidence.report.Items[index].ProcessInstanceKey != owner) {
			if tracked {
				out := &run.evidence.report.Items[index]
				out.Reason = string(d.CompletionOutcomeScopeChanged)
			}
			return fmt.Errorf("%w: cancellation listener owner or tenant changed", d.ErrPrecondition)
		}
		if !tracked {
			continue
		}
		out := &run.evidence.report.Items[index]
		switch candidate.State {
		case "COMPLETED":
			out.Observation = d.CompletionObservationCompleted
			out.Reason = ""
		case "CANCELED", "ERROR_THROWN":
			if out.Observation != d.CompletionObservationCompleted {
				out.Observation = d.CompletionObservationNotCompleted
			}
			out.Reason = string(d.CompletionOutcomeOtherTerminal)
			return fmt.Errorf("%w: tracked cancellation listener reached a noncompletion terminal state", d.ErrPrecondition)
		}
	}
	return nil
}

// reobservePurgeListeners reads unresolved accepted jobs once per round using
// bounded workers. Missing observations can recover within the shared deadline.
func (s *Service) reobservePurgeListeners(ctx context.Context, run *purgeCancellationRun) (bool, error) {
	items := run.evidence.report.Items
	var outstanding []int
	for i, item := range items {
		if item.Submission == d.CompletionSubmissionAccepted && item.Observation != d.CompletionObservationCompleted {
			outstanding = append(outstanding, i)
		}
	}
	observed, err := pool.ExecuteSlice(ctx, outstanding, run.workers, run.request.FailFast, func(ctx context.Context, index int, _ int) (d.PurgeListenerOutcome, error) {
		item := items[index]
		candidate := d.CompletionCandidate{Key: item.JobKey, ProcessInstanceKey: item.ProcessInstanceKey, TenantId: run.owners[item.ProcessInstanceKey]}
		status, reason, err := completion.ReobserveCancellationListener(ctx, candidate, s.jobAPI.GetJob, run.options...)
		item.Observation, item.Reason = status, string(reason)
		return item, err
	})
	unresolved := false
	for i, item := range observed {
		if item.JobKey != "" {
			items[outstanding[i]] = item
		}
		unresolved = unresolved || item.Observation != d.CompletionObservationCompleted
	}
	return unresolved, errors.Join(err, ctx.Err())
}

// mergeListenerBatch retains known outcomes in frozen selection order, even
// when execution returns an error or the worker pool leaves entries unstarted.
func (run *purgeCancellationRun) mergeListenerBatch(candidates []d.CompletionCandidate, outcomes []d.CompletionOutcome, failed bool) error {
	items := &run.evidence.report.Items
	for _, candidate := range candidates {
		run.jobIndex[candidate.Key] = len(*items)
		*items = append(*items, d.PurgeListenerOutcome{
			JobKey: candidate.Key, ProcessInstanceKey: candidate.ProcessInstanceKey,
			Submission: d.CompletionSubmissionNotSubmitted, Observation: d.CompletionObservationSkipped,
			Reason: string(d.CompletionOutcomeFailFast),
		})
	}
	var err error
	seen := make(map[string]bool, len(outcomes))
	start := len(*items) - len(candidates)
	for _, outcome := range outcomes {
		key := outcome.Candidate.Key
		index, ok := run.jobIndex[key]
		if !ok || index < start || (*items)[index].ProcessInstanceKey != outcome.Candidate.ProcessInstanceKey || seen[key] {
			err = fmt.Errorf("%w: inconsistent cancellation listener completion result", d.ErrMalformedResponse)
			continue
		}
		seen[key] = true
		item := &(*items)[index]
		item.Submission = outcome.Submission.Status
		item.Observation = outcome.Observation.Status
		item.Reason = string(outcome.Reason)
		if !failed && (outcome.Disposition == d.CompletionDispositionUnsatisfied || outcome.Disposition == d.CompletionDispositionNotStarted ||
			(item.Observation != d.CompletionObservationCompleted && item.Submission != d.CompletionSubmissionAccepted)) {
			err = fmt.Errorf("%w: cancellation listener completion is unsatisfied", d.ErrPrecondition)
		}
	}
	if !failed && len(seen) != len(candidates) {
		err = fmt.Errorf("%w: incomplete cancellation listener completion results", d.ErrMalformedResponse)
	}
	return err
}

// finishListenerCounts derives the audit totals from the same ordered evidence
// returned to the caller, including a partial report on failure.
func (run *purgeCancellationRun) finishListenerCounts() {
	report := &run.evidence.report
	for _, item := range report.Items {
		switch item.Submission {
		case d.CompletionSubmissionAccepted:
			report.AcceptedCount++
			report.AttemptedCount++
		case d.CompletionSubmissionRejected, d.CompletionSubmissionUncertain:
			report.AttemptedCount++
		}
		if item.Observation == d.CompletionObservationCompleted {
			report.ObservedCompletedCount++
		}
	}
}
