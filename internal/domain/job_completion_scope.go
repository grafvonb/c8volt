// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"reflect"
	"slices"

	"github.com/grafvonb/c8volt/toolx"
)

// JobCompletionScopeEvidence carries immutable discovery evidence across the in-memory
// facade boundary. Neither selection edits nor JSON can manufacture this attachment.
type JobCompletionScopeEvidence struct {
	scope                      *CompiledJobScope
	selection                  CompletionSelection
	candidates                 []CompletionCandidate
	facts                      map[string]JobCompletionScopeFacts
	pages                      int64
	observed                   int64
	limited                    bool
	reason                     CompletionReason
	cancellationListenerSubset bool
}

// JobCompletionScopeFacts are the private native observations for a selected job.
type JobCompletionScopeFacts struct {
	Owner                   string
	DefinitionID            *string
	DefinitionKey           *string
	ConflictingObservations bool
}

// NewJobCompletionScopeEvidence detaches resolved criteria and exact prepared membership.
func NewJobCompletionScopeEvidence(scope *CompiledJobScope, batch PreparedCompletionBatch, facts map[string]JobCompletionScopeFacts) *JobCompletionScopeEvidence {
	e := &JobCompletionScopeEvidence{
		scope: cloneCompiledCompletionScope(scope), selection: batch.Selection,
		candidates: toolx.MapSlice(batch.Candidates, func(c CompletionCandidate) CompletionCandidate {
			c.BusinessId = toolx.CopyPtr(c.BusinessId)
			return c
		}),
		facts: make(map[string]JobCompletionScopeFacts, len(facts)),
		pages: batch.PageCount, observed: batch.ObservedCount, limited: batch.Limited, reason: batch.CompletionReason,
	}
	e.selection.ProcessScope = batch.Selection.ProcessScope.Clone()
	e.selection.Keys = slices.Clone(batch.Selection.Keys)
	e.selection.Filter.Retries = toolx.CopyPtr(batch.Selection.Filter.Retries)
	for key, fact := range facts {
		e.facts[key] = cloneJobCompletionScopeFacts(fact)
	}
	return e
}

// NewCancellationListenerSubsetEvidence attaches detached evidence for a narrowed listener batch.
// The executor uses this marker to require listener identity on reconciliation reads.
func NewCancellationListenerSubsetEvidence(scope *CompiledJobScope, batch PreparedCompletionBatch, facts map[string]JobCompletionScopeFacts) *JobCompletionScopeEvidence {
	e := NewJobCompletionScopeEvidence(scope, batch, facts)
	e.cancellationListenerSubset = true
	return e
}

// IsCancellationListenerSubset distinguishes a derived execution batch from a full search.
func (e *JobCompletionScopeEvidence) IsCancellationListenerSubset() bool {
	return e != nil && e.cancellationListenerSubset
}

// MatchesBatch rejects changes to the approved selection, traversal evidence and listener payload.
func (e *JobCompletionScopeEvidence) MatchesBatch(batch PreparedCompletionBatch) bool {
	return e != nil && e.scope != nil && e.scope.DiscoveryTenant == batch.DiscoveryTenant &&
		(!e.cancellationListenerSubset || (batch.Variables == nil && batch.SetBusinessID == nil)) &&
		e.pages == batch.PageCount && e.observed == batch.ObservedCount && e.limited == batch.Limited &&
		e.reason == batch.CompletionReason && reflect.DeepEqual(e.selection, batch.Selection) &&
		reflect.DeepEqual(e.candidates, batch.Candidates)
}

// Scope returns a detached copy for validation and matching on the execution side.
func (e *JobCompletionScopeEvidence) Scope() *CompiledJobScope {
	return cloneCompiledCompletionScope(e.scope)
}

// Facts returns detached native observations for one originally selected job.
func (e *JobCompletionScopeEvidence) Facts(key string) (JobCompletionScopeFacts, bool) {
	fact, ok := e.facts[key]
	return cloneJobCompletionScopeFacts(fact), ok
}

// cloneJobCompletionScopeFacts prevents an observed definition pointer from changing the approval.
func cloneJobCompletionScopeFacts(f JobCompletionScopeFacts) JobCompletionScopeFacts {
	f.DefinitionID = toolx.CopyPtr(f.DefinitionID)
	f.DefinitionKey = toolx.CopyPtr(f.DefinitionKey)
	return f
}

// cloneCompiledCompletionScope keeps stage proofs and membership, without carrying
// upstream instance observations that are irrelevant after keys have been resolved.
func cloneCompiledCompletionScope(scope *CompiledJobScope) *CompiledJobScope {
	out := *scope
	out.Request = scope.Request.Clone()
	out.DefinitionKeys = slices.Clone(scope.DefinitionKeys)
	out.InstanceKeys = slices.Clone(scope.InstanceKeys)
	out.DefinitionEvidence = toolx.CopyPtr(scope.DefinitionEvidence)
	if evidence := toolx.CopyPtr(scope.InstanceEvidence); evidence != nil {
		request := &evidence.Request.SearchRequest
		search := (&ProcessScopeRequest{Search: &ProcessScopeSearch{Filter: request.Filter, LocalFilters: request.LocalFilters}}).Clone().Search
		request.Filter = search.Filter
		evidence.Items = nil
		evidence.Keys = slices.Clone(evidence.Keys)
		evidence.TenantEvidence.ResolvedTenantIDs = slices.Clone(evidence.TenantEvidence.ResolvedTenantIDs)
		evidence.TenantEvidence.Targets = slices.Clone(evidence.TenantEvidence.Targets)
		out.InstanceEvidence = evidence
	}
	return &out
}

// Clone copies the private attachment at the facade boundary.
func (e *JobCompletionScopeEvidence) Clone() *JobCompletionScopeEvidence {
	if e == nil {
		return nil
	}
	out := NewJobCompletionScopeEvidence(e.scope, PreparedCompletionBatch{
		Selection: e.selection, Candidates: e.candidates, PageCount: e.pages,
		ObservedCount: e.observed, Limited: e.limited, CompletionReason: e.reason,
	}, e.facts)
	out.cancellationListenerSubset = e.cancellationListenerSubset
	return out
}
