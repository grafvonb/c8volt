// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package services

import d "github.com/grafvonb/c8volt/internal/domain"

func WithNoStateCheck() CallOption  { return func(c *CallCfg) { c.NoStateCheck = true } }
func WithForce() CallOption         { return func(c *CallCfg) { c.Force = true } }
func WithNoWait() CallOption        { return func(c *CallCfg) { c.NoWait = true } }
func WithRun() CallOption           { return func(c *CallCfg) { c.Run = true } }
func WithFailFast() CallOption      { return func(c *CallCfg) { c.FailFast = true } }
func WithStat() CallOption          { return func(c *CallCfg) { c.WithStat = true } }
func WithDryRun() CallOption        { return func(c *CallCfg) { c.DryRun = true } }
func WithVerbose() CallOption       { return func(c *CallCfg) { c.Verbose = true } }
func WithNoWorkerLimit() CallOption { return func(c *CallCfg) { c.NoWorkerLimit = true } }
func WithIgnoreTenant() CallOption  { return func(c *CallCfg) { c.IgnoreTenant = true } }
func WithSuppressWorkflowDetailLogs() CallOption {
	return func(c *CallCfg) { c.SuppressWorkflowDetailLogs = true }
}

// WithSuppressProcessInstanceDetailLogs suppresses per-instance lifecycle detail
// when the caller owns progress and failure reporting; polling DEBUG observations
// and explicitly owned workflow explanations remain separately controlled.
func WithSuppressProcessInstanceDetailLogs() CallOption {
	return func(c *CallCfg) { c.SuppressProcessInstanceDetailLogs = true }
}

// WithSuppressNestedProcessInstanceLookupLogs suppresses lookup-owned DEBUG messages when a waiter owns the observation.
func WithSuppressNestedProcessInstanceLookupLogs() CallOption {
	return func(c *CallCfg) { c.SuppressNestedProcessInstanceLookupLogs = true }
}
func WithIncidentState(state string) CallOption {
	return func(c *CallCfg) { c.IncidentState = state }
}
func WithIncidentErrorType(errorType string) CallOption {
	return func(c *CallCfg) { c.IncidentErrorType = errorType }
}
func WithIncidentErrorMessage(message string) CallOption {
	return func(c *CallCfg) { c.IncidentErrorMessage = message }
}
func WithAffectedProcessInstanceCount(count int) CallOption {
	return func(c *CallCfg) { c.AffectedProcessInstanceCount = count }
}

// WithProgress installs a structured progress callback for service workflows.
func WithProgress(progress func(d.OpsProgressEvent)) CallOption {
	return func(c *CallCfg) { c.Progress = progress }
}

type CallOption func(*CallCfg)

// CallCfg holds the evaluated options for a service call.
type CallCfg struct {
	// UserTaskAssignmentOverride permits replacing an existing assignee only when explicitly enabled.
	UserTaskAssignmentOverride        bool
	NoStateCheck                      bool
	Force                             bool
	NoWait                            bool
	Run                               bool
	FailFast                          bool
	WithStat                          bool
	DryRun                            bool
	Verbose                           bool
	NoWorkerLimit                     bool
	IgnoreTenant                      bool
	SuppressWorkflowDetailLogs        bool
	SuppressProcessInstanceDetailLogs bool
	// SuppressNestedProcessInstanceLookupLogs leaves direct lookup diagnostics intact while avoiding duplicate waiter records.
	SuppressNestedProcessInstanceLookupLogs bool
	IncidentState                           string
	IncidentErrorType                       string
	IncidentErrorMessage                    string
	AffectedProcessInstanceCount            int
	Progress                                func(d.OpsProgressEvent)

	// RequireExplicitProcessInstanceContinuation makes adapters preserve unproven discovery metadata.
	RequireExplicitProcessInstanceContinuation bool

	// PurgeCancellationRoots constrains cancellation prechecks to approved root identities.
	PurgeCancellationRoots map[string]d.ProcessInstance
	// PurgeCancellationListenerTenant binds a scoped job batch to the reviewed tenant.
	PurgeCancellationListenerTenant *string
}

func ApplyCallOptions(opts []CallOption) *CallCfg {
	c := &CallCfg{}
	for _, o := range opts {
		o(c)
	}
	return c
}

// WithUserTaskAssignmentOverride explicitly permits replacing an existing task assignee.
func WithUserTaskAssignmentOverride() CallOption {
	return func(c *CallCfg) { c.UserTaskAssignmentOverride = true }
}

// WithPurgeCancellationListenerTenant carries the tenant of the exact approved
// process scope into listener discovery and execution, including a tenantless scope.
func WithPurgeCancellationListenerTenant(tenant string) CallOption {
	return func(c *CallCfg) { c.PurgeCancellationListenerTenant = new(tenant) }
}
