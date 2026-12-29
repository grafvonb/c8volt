// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"slices"

	"github.com/grafvonb/c8volt/toolx"
)

// PurgeRootCancellationFailure separates the blocking cause from related
// request and observation errors that still belong in diagnostic evidence.
type PurgeRootCancellationFailure struct {
	Primary error
	Related error
}

// Error retains both the primary cause and its related evidence for machine output.
func (e *PurgeRootCancellationFailure) Error() string {
	return e.Primary.Error() + "\n" + e.Related.Error()
}

// Unwrap preserves the individual causes for diagnostic consumers.
func (e *PurgeRootCancellationFailure) Unwrap() []error {
	return []error{e.Primary, e.Related}
}

// PurgeListenerReport records the approved impact and subsequent listener phase evidence.
type PurgeListenerReport struct {
	Status                 OpsWorkflowStepStatus
	Blocker                string
	RootCount              int
	InstanceCount          int
	Rounds                 int
	AttemptedCount         int
	AcceptedCount          int
	ObservedCompletedCount int
	RootOutcomes           []PurgeRootOutcome
	Items                  []PurgeListenerOutcome
}

// PurgeRootOutcome separates the cancellation request from the observed root state.
type PurgeRootOutcome struct {
	RootKey       string
	Request       string
	StatusCode    int
	ObservedState State
	Resolution    string
	Reason        string
}

// Root request dispositions and resolutions are bounded for result and audit output.
const (
	PurgeRootAccepted       = "accepted"
	PurgeRootSkipped        = "skipped"
	PurgeRootFailed         = "failed"
	PurgeRootNotStarted     = "not_started"
	PurgeRootAlreadyStopped = "already_stopped"
	PurgeRootUnresolved     = "unresolved"
	PurgeRootBlocked        = "blocked"
)

// PurgeListenerOutcome distinguishes a submission from independent observation of the same job.
type PurgeListenerOutcome struct {
	JobKey             string
	ProcessInstanceKey string
	Submission         CompletionSubmissionStatus
	Observation        CompletionObservationStatus
	Reason             string
}

// Clone detaches the listener evidence used by a second display or report.
func (r *PurgeListenerReport) Clone() *PurgeListenerReport {
	if r == nil {
		return nil
	}
	out := *r
	out.RootOutcomes = slices.Clone(r.RootOutcomes)
	out.Items = slices.Clone(r.Items)
	return &out
}

// AllProcessDefinitionsPurgeIntent binds the reviewed selection and effective controls.
// Dry-run, rendering and worker controls do not change the authorized scope.
type AllProcessDefinitionsPurgeIntent struct {
	Selection     ProcessDefinitionFilter
	BatchSize     int32
	Limit         int32
	Tenant        string
	Version       toolx.CamundaVersion
	IgnoreTenant  bool
	Force         bool
	SkipListeners bool
	NoWait        bool
}

// AllProcessDefinitionsPurgeScope is a detached copy of reviewed discovery and expanded membership.
type AllProcessDefinitionsPurgeScope struct {
	Intent     AllProcessDefinitionsPurgeIntent
	Discovery  ProcessDefinitionDiscoveryResult
	DeletePlan AllProcessDefinitionsPurgeDeletePlan
	Families   []ProcessInstanceMutationFamily
}

// AllProcessDefinitionsPurgeApproval holds immutable in-memory evidence from a successful preview.
type AllProcessDefinitionsPurgeApproval struct {
	scope *AllProcessDefinitionsPurgeScope
}

// NewAllProcessDefinitionsPurgeApproval detaches evidence from editable preview data.
func NewAllProcessDefinitionsPurgeApproval(scope AllProcessDefinitionsPurgeScope) *AllProcessDefinitionsPurgeApproval {
	out := copyAllProcessDefinitionsPurgeScope(scope)
	return &AllProcessDefinitionsPurgeApproval{scope: &out}
}

// Scope returns a detached copy and distinguishes a reviewed empty scope from missing evidence.
func (a *AllProcessDefinitionsPurgeApproval) Scope() (AllProcessDefinitionsPurgeScope, bool) {
	if a == nil || a.scope == nil {
		return AllProcessDefinitionsPurgeScope{}, false
	}
	return copyAllProcessDefinitionsPurgeScope(*a.scope), true
}

// Clone transfers detached evidence across a boundary without exposing it.
func (a *AllProcessDefinitionsPurgeApproval) Clone() *AllProcessDefinitionsPurgeApproval {
	scope, ok := a.Scope()
	if !ok {
		return nil
	}
	return &AllProcessDefinitionsPurgeApproval{scope: &scope}
}

// copyAllProcessDefinitionsPurgeScope retains planning facts without instance payloads or mutable aliases.
func copyAllProcessDefinitionsPurgeScope(scope AllProcessDefinitionsPurgeScope) AllProcessDefinitionsPurgeScope {
	discovery := &scope.Discovery
	discovery.CandidateProcessDefinitionKeys = slices.Clone(discovery.CandidateProcessDefinitionKeys)
	discovery.DuplicateCandidateProcessDefinitionKeys = slices.Clone(discovery.DuplicateCandidateProcessDefinitionKeys)
	discovery.CandidateProcessDefinitions = slices.Clone(discovery.CandidateProcessDefinitions)
	for i := range discovery.CandidateProcessDefinitions {
		item := &discovery.CandidateProcessDefinitions[i]
		item.Statistics = toolx.CopyPtr(item.Statistics)
		if item.Statistics != nil {
			item.Statistics.Unfinished = toolx.CopyPtr(item.Statistics.Unfinished)
		}
	}
	discovery.Errors = slices.Clone(discovery.Errors)
	discovery.Notices = slices.Clone(discovery.Notices)
	for i := range discovery.Notices {
		discovery.Notices[i].Details = toolx.CopyMap(discovery.Notices[i].Details)
	}

	plan := &scope.DeletePlan
	plan.CandidateProcessDefinitionKeys = slices.Clone(plan.CandidateProcessDefinitionKeys)
	plan.DuplicateCandidateProcessDefinitionKeys = slices.Clone(plan.DuplicateCandidateProcessDefinitionKeys)
	plan.TenantEvidence = copyPurgeTenantEvidence(plan.TenantEvidence)
	plan.Errors = slices.Clone(plan.Errors)
	plan.Items = slices.Clone(plan.Items)
	for i := range plan.Items {
		item := &plan.Items[i]
		item.ActiveProcessInstanceKeys = slices.Clone(item.ActiveProcessInstanceKeys)
		item.UnfinishedProcessInstanceKeys = slices.Clone(item.UnfinishedProcessInstanceKeys)
		item.Warnings = slices.Clone(item.Warnings)
		expansion := &item.CancellationPlan
		expansion.Roots = slices.Clone(expansion.Roots)
		expansion.Collected = slices.Clone(expansion.Collected)
		expansion.DuplicateRoots = slices.Clone(expansion.DuplicateRoots)
		expansion.TenantEvidence = copyPurgeTenantEvidence(expansion.TenantEvidence)
		expansion.MissingAncestors = slices.Clone(expansion.MissingAncestors)
		expansion.SelectedFinalState = toolx.MapSlice(expansion.SelectedFinalState, PurgeProcessInstanceFacts)
		expansion.RequiresCancelBeforeDelete = toolx.MapSlice(expansion.RequiresCancelBeforeDelete, PurgeProcessInstanceFacts)
	}
	scope.Families = slices.Clone(scope.Families)
	for i := range scope.Families {
		scope.Families[i].Keys = slices.Clone(scope.Families[i].Keys)
		scope.Families[i].Items = toolx.MapSlice(scope.Families[i].Items, PurgeProcessInstanceFacts)
	}
	return scope
}

// PurgeProcessInstanceFacts keeps only the identity and state needed to review and execute a frozen purge.
func PurgeProcessInstanceFacts(item ProcessInstance) ProcessInstance {
	return ProcessInstance{Key: item.Key, ParentKey: item.ParentKey, ProcessDefinitionKey: item.ProcessDefinitionKey, TenantId: item.TenantId, State: item.State}
}

// copyPurgeTenantEvidence preserves both per-target and aggregate evidence independently of display data.
func copyPurgeTenantEvidence(e TenantEvidence) TenantEvidence {
	e.ResolvedTenantIDs = slices.Clone(e.ResolvedTenantIDs)
	e.Targets = slices.Clone(e.Targets)
	return e
}
