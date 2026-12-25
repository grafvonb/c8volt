// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package completion

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/toolx"
)

// PurgeCancellationListenerSearchTenant uses the reviewed tenant only for the
// opt-in cancellation listener workflow with explicit process-instance keys.
func PurgeCancellationListenerSearchTenant(configured string, scope *d.ProcessScopeRequest, kind, event string, cfg *services.CallCfg) string {
	if cfg.PurgeCancellationListenerTenant != nil && scope != nil && len(scope.Keys) > 0 && scope.Search == nil &&
		kind == "TASK_LISTENER" && event == "CANCELING" {
		return *cfg.PurgeCancellationListenerTenant
	}
	return configured
}

// ReobserveCancellationListener reads one accepted listener again. A missing
// key can be checked in a later round, but never substitutes for completion.
func ReobserveCancellationListener(ctx context.Context, candidate d.CompletionCandidate, get func(context.Context, string, ...services.CallOption) (d.Job, error), opts ...services.CallOption) (d.CompletionObservationStatus, d.CompletionOutcomeReason, error) {
	job, observation, err := observeJob(ctx, candidate.Key, "", d.CompletionPhaseReconciliation, get, opts...)
	if errors.Is(err, d.ErrNotFound) {
		return observation.Status, d.CompletionOutcomeMissing, nil
	}
	if err != nil {
		return observation.Status, d.CompletionOutcomeUnreadable, err
	}
	if !matchesFrozenOwner(job, candidate) || job.Kind != "TASK_LISTENER" || job.ListenerEventType != "CANCELING" {
		return d.CompletionObservationUnreadable, d.CompletionOutcomeScopeChanged, fmt.Errorf("%w: cancellation listener identity changed", d.ErrPrecondition)
	}
	if observation.Status == d.CompletionObservationCompleted {
		return observation.Status, "", nil
	}
	if isCompletionEligibleState(job.State) {
		return observation.Status, "", nil
	}
	if job.State == "CANCELED" || job.State == "ERROR_THROWN" {
		return observation.Status, d.CompletionOutcomeOtherTerminal, fmt.Errorf("%w: cancellation listener reached a noncompletion terminal state", d.ErrPrecondition)
	}
	return observation.Status, d.CompletionOutcomeUnsupportedState, fmt.Errorf("%w: unknown cancellation listener state", d.ErrMalformedResponse)
}

// NarrowCancellationListenerBatch validates a full search against the approved owners
// and returns every pending observation, including jobs already handled. Its second
// result carries fresh proof for the unhandled subset in the original discovery order.
// The optional handled predicate receives canonical job keys. Historical observations remain in source.
func NarrowCancellationListenerBatch(source d.PreparedCompletionBatch, approvedOwners []string, tenant string, handled func(string) bool) ([]d.CompletionCandidate, d.PreparedCompletionBatch, error) {
	scope, err := validateCancellationListenerSource(source, approvedOwners, tenant)
	if err != nil {
		return nil, d.PreparedCompletionBatch{}, err
	}
	subset, err := snapshotExecutionBatch(source)
	if err != nil {
		return nil, d.PreparedCompletionBatch{}, err
	}
	pending := make([]d.CompletionCandidate, 0, len(subset.Candidates))
	for _, candidate := range subset.Candidates {
		fact, _ := source.ScopeEvidence.Facts(candidate.Key)
		if fact.ConflictingObservations {
			return nil, d.PreparedCompletionBatch{}, fmt.Errorf("%w: conflicting cancellation listener observations", d.ErrMalformedResponse)
		}
		switch candidate.State {
		case "COMPLETED", "CANCELED", "ERROR_THROWN":
			continue
		}
		if !isCompletionEligibleState(candidate.State) {
			return nil, d.PreparedCompletionBatch{}, fmt.Errorf("%w: unknown cancellation listener state", d.ErrMalformedResponse)
		}
		pending = append(pending, candidate)
	}

	subset.Candidates = []d.CompletionCandidate{}
	subset.TenantIDs = []string{}
	subsetFacts := make(map[string]d.JobCompletionScopeFacts)
	for _, candidate := range pending {
		if handled != nil && handled(candidate.Key) {
			continue
		}
		fact, _ := source.ScopeEvidence.Facts(candidate.Key)
		subsetFacts[candidate.Key] = fact
		candidate.BusinessId = toolx.CopyPtr(candidate.BusinessId)
		subset.Candidates = append(subset.Candidates, candidate)
		if !slices.Contains(subset.TenantIDs, candidate.TenantId) {
			subset.TenantIDs = append(subset.TenantIDs, candidate.TenantId)
		}
	}
	subset.ScopeEvidence = d.NewCancellationListenerSubsetEvidence(scope, subset, subsetFacts)
	return pending, subset, nil
}

// validateCancellationListenerSource requires an exhaustive, payload-free search of exactly
// the approved instance keys. A narrowed batch cannot serve as full-search evidence.
func validateCancellationListenerSource(batch d.PreparedCompletionBatch, approvedOwners []string, tenant string) (*d.CompiledJobScope, error) {
	selection := batch.Selection
	request := selection.ProcessScope
	if batch.Status != d.CompletionPreparationComplete || batch.CompletionReason != d.CompletionReasonExhausted ||
		batch.Limited || selection.Limit != 0 || batch.Variables != nil || batch.SetBusinessID != nil ||
		selection.Mode != d.CompletionSelectionSearch || selection.InputForm != d.CompletionInputFilters ||
		selection.Filter != (d.CompletionFilter{Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"}) ||
		request == nil || request.Search != nil || batch.ScopeEvidence.IsCancellationListenerSubset() ||
		!batch.ScopeEvidence.MatchesBatch(batch) {
		return nil, fmt.Errorf("%w: cancellation listeners require a full prepared scoped search", d.ErrValidation)
	}
	scope := batch.ScopeEvidence.Scope()
	if err := validateCompletionScope(scope, tenant); err != nil {
		return nil, err
	}
	approved := canonicalListenerOwners(approvedOwners)
	if scope.Strategy != d.JobScopeNative || len(approved) == 0 || !slices.Equal(approved, scope.InstanceKeys) ||
		!slices.Equal(approved, canonicalListenerOwners(request.Keys)) {
		return nil, fmt.Errorf("%w: prepared cancellation listener search differs from approved owners", d.ErrValidation)
	}
	if err := validateExecutionBatch(batch, tenant, scope, common.NewJobProcessScopeMatcher(scope)); err != nil {
		return nil, err
	}
	return scope, nil
}

// canonicalListenerOwners compares owner sets in the same order as native scope compilation.
// An invalid key invalidates the entire set.
func canonicalListenerOwners(raw []string) []string {
	keys := make([]string, 0, len(raw))
	for _, value := range raw {
		key, ok := d.CanonicalJobScopeKey(strings.TrimSpace(value))
		if !ok {
			return nil
		}
		keys = append(keys, key)
	}
	slices.SortFunc(keys, common.CompareJobScopeKeys)
	return slices.Compact(keys)
}

// rejectChangedListener discards lifecycle evidence from a job with the wrong identity.
func rejectChangedListener(out d.CompletionOutcome) (d.CompletionOutcome, error) {
	out.Reason = d.CompletionOutcomeScopeChanged
	out.Observation = d.CompletionObservation{Status: d.CompletionObservationUnreadable,
		State: out.Candidate.State, Phase: out.Observation.Phase}
	return out, outcomeError(out)
}
