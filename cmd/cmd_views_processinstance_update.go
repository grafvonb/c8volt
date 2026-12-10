// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/grafvonb/c8volt/c8volt/process"
	"github.com/grafvonb/c8volt/toolx"
	types "github.com/grafvonb/c8volt/typex"
	"github.com/spf13/cobra"
)

type processInstanceVariablePlannedValue struct {
	Name         string `json:"name"`
	Value        any    `json:"value"`
	APITruncated bool   `json:"apiTruncated,omitempty"`
}

type processInstanceVariablePlannedChange struct {
	Name         string `json:"name"`
	Before       any    `json:"before"`
	After        any    `json:"after"`
	APITruncated bool   `json:"apiTruncated,omitempty"`
}

// processInstanceVariableUpdatePlan preserves observed identity alongside the variable changes.
type processInstanceVariableUpdatePlan struct {
	// BusinessId is the optional identity observed during planning.
	BusinessId         *string                                `json:"businessId,omitempty"`
	ProcessInstanceKey string                                 `json:"processInstanceKey"`
	Additions          []processInstanceVariablePlannedValue  `json:"additions"`
	Changes            []processInstanceVariablePlannedChange `json:"changes"`
	UnchangedRequested []processInstanceVariablePlannedValue  `json:"unchangedRequested"`
	Untouched          []processInstanceVariablePlannedValue  `json:"untouched"`
	tenantID           string
}

// processInstanceVariableUpdatePreview retains reviewed payloads and optional search provenance.
type processInstanceVariableUpdatePreview struct {
	Selection              *process.ProcessInstanceSelection   `json:"selection,omitempty"`
	Operation              string                              `json:"operation"`
	RequestedKeys          []string                            `json:"requestedKeys"`
	RequestedCount         int                                 `json:"requestedCount"`
	UpdateCount            int                                 `json:"updateCount"`
	VariableAddCount       int                                 `json:"variableAddCount"`
	VariableChangeCount    int                                 `json:"variableChangeCount"`
	VariableUnchangedCount int                                 `json:"variableUnchangedCount"`
	VariableUntouchedCount int                                 `json:"variableUntouchedCount"`
	ProcessInstances       []processInstanceVariableUpdatePlan `json:"processInstances,omitempty"`
	MutationSubmitted      bool                                `json:"mutationSubmitted"`
	tenantIDs              []string
	unknownTenantCount     int
}

// newProcessInstanceVariableUpdatePreview aggregates per-instance variable plans into the command payload contract.
func newProcessInstanceVariableUpdatePreview(requestedKeys types.Keys, plans []processInstanceVariableUpdatePlan) processInstanceVariableUpdatePreview {
	preview := processInstanceVariableUpdatePreview{
		Operation:         "update",
		RequestedKeys:     append([]string(nil), requestedKeys...),
		RequestedCount:    len(requestedKeys),
		ProcessInstances:  append([]processInstanceVariableUpdatePlan(nil), plans...),
		MutationSubmitted: false,
	}
	for i := range preview.ProcessInstances {
		preview.ProcessInstances[i].BusinessId = toolx.CopyPtr(plans[i].BusinessId)
	}
	for _, plan := range preview.ProcessInstances {
		if plan.tenantID == "" {
			preview.unknownTenantCount++
		} else {
			preview.tenantIDs = append(preview.tenantIDs, plan.tenantID)
		}
		if plan.HasPlannedChanges() {
			preview.UpdateCount++
		}
		preview.VariableAddCount += len(plan.Additions)
		preview.VariableChangeCount += len(plan.Changes)
		preview.VariableUnchangedCount += len(plan.UnchangedRequested)
		preview.VariableUntouchedCount += len(plan.Untouched)
	}
	return preview
}

// HasPlannedChanges reports whether the plan would submit any variable mutation.
func (p processInstanceVariableUpdatePlan) HasPlannedChanges() bool {
	return len(p.Additions)+len(p.Changes) > 0
}

// HasPlannedChanges reports whether any selected process instance needs a variable mutation.
func (p processInstanceVariableUpdatePreview) HasPlannedChanges() bool {
	return p.VariableAddCount+p.VariableChangeCount > 0
}

// renderUpdateProcessInstanceVariablePreview renders a variable update plan without submitting mutation results.
func renderUpdateProcessInstanceVariablePreview(cmd *cobra.Command, preview processInstanceVariableUpdatePreview) error {
	if pickMode() == RenderModeJSON {
		return renderProcessInstanceDryRunResult(cmd, preview)
	}
	if pickMode() == RenderModeKeysOnly {
		for _, plan := range preview.ProcessInstances {
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), plan.ProcessInstanceKey); err != nil {
				return err
			}
		}
		return nil
	}

	renderProcessInstanceVariableUpdatePlanHuman(cmd, preview, "dry run")
	return nil
}

// renderUpdateProcessInstanceVariablePlan renders the confirmation or successful no-op plan.
func renderUpdateProcessInstanceVariablePlan(cmd *cobra.Command, preview processInstanceVariableUpdatePreview) error {
	if commandUsesSharedEnvelope(cmd, pickMode()) {
		return renderSucceededResult(cmd, preview)
	}
	if pickMode() == RenderModeKeysOnly {
		return nil
	}
	renderProcessInstanceVariableUpdatePlanHuman(cmd, preview, "plan")
	return nil
}

func renderProcessInstanceVariableUpdatePlanHuman(cmd *cobra.Command, preview processInstanceVariableUpdatePreview, label string) {
	renderAttachedTenantContext(cmd)
	status := processInstanceVariableUpdatePlanHumanStatus(preview, label)
	if !preview.HasPlannedChanges() {
		renderHumanLine(cmd, "%s: update process-instance variables: nothing to update (%d requested value(s) already match visible variables); %s", label, preview.VariableUnchangedCount, status)
		return
	}
	summary := fmt.Sprintf("%s: update process-instance variables: %d process instance(s), %d change(s), %d addition(s), %d unchanged, %d untouched",
		label, preview.UpdateCount, preview.VariableChangeCount, preview.VariableAddCount, preview.VariableUnchangedCount, preview.VariableUntouchedCount)
	if status != "" {
		summary += "; " + status
	}
	renderHumanLine(cmd, "%s", summary)
	if flagVerbose || (preview.UpdateCount == 1 && len(preview.ProcessInstances) == 1) {
		for _, plan := range preview.ProcessInstances {
			if !plan.HasPlannedChanges() && !flagVerbose {
				continue
			}
			renderHumanLine(cmd, "%s: %s", plan.ProcessInstanceKey, formatProcessInstanceVariableUpdatePlan(plan))
		}
	}
}

func processInstanceVariableUpdatePlanHumanStatus(preview processInstanceVariableUpdatePreview, label string) string {
	if label == "dry run" {
		return "no changes applied"
	}
	if !preview.HasPlannedChanges() {
		return "no confirmation required"
	}
	return ""
}

// renderUpdateProcessInstanceVariableResults renders update outcomes through the command view contract.
func renderUpdateProcessInstanceVariableResults(cmd *cobra.Command, results process.ProcessInstanceVariableUpdateResults) error {
	if commandUsesSharedEnvelope(cmd, pickMode()) {
		return renderCommandResult(cmd, results)
	}
	return renderUpdateProcessInstanceVariableResultsHumanOrKeys(cmd, results, false)
}

// renderUpdateProcessInstanceVariableFailure preserves partial outcomes in the
// selected result surface while the command retains its nonzero exit behavior.
func renderUpdateProcessInstanceVariableFailure(cmd *cobra.Command, results process.ProcessInstanceVariableUpdateResults, operationErr error) error {
	if commandUsesSharedEnvelope(cmd, pickMode()) {
		envelope := resultEnvelopeForError(cmd, operationErr)
		envelope.Payload = results
		return renderResultEnvelope(cmd, envelope)
	}
	return renderUpdateProcessInstanceVariableResultsHumanOrKeys(cmd, results, true)
}

// renderUpdateProcessInstanceVariableResultsHumanOrKeys keeps keys-only output
// acceptance-based; failed operations expose only safe verbose lifecycle facts.
func renderUpdateProcessInstanceVariableResultsHumanOrKeys(cmd *cobra.Command, results process.ProcessInstanceVariableUpdateResults, failedOperation bool) error {
	if pickMode() == RenderModeKeysOnly {
		for _, item := range results.Items {
			if item.MutationAccepted {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), item.Key); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, item := range results.Items {
		if failedOperation {
			if flagVerbose {
				renderHumanLine(cmd, "updated process-instance %s: %s; mutation accepted: %t", item.Key, knownMutationOutcome(string(item.Status)), item.MutationAccepted)
			}
			continue
		}
		switch item.Status {
		case process.ProcessInstanceVariableUpdateStatusConfirmed:
			renderHumanLine(cmd, "updated process-instance %s: confirmed", item.Key)
		case process.ProcessInstanceVariableUpdateStatusSubmitted:
			renderHumanLine(cmd, "updated process-instance %s: submitted", item.Key)
		case process.ProcessInstanceVariableUpdateStatusUnchanged:
			renderHumanLine(cmd, "updated process-instance %s: unchanged", item.Key)
		case process.ProcessInstanceVariableUpdateStatusConfirmationFailed:
			renderHumanLine(cmd, "updated process-instance %s: confirmation failed", item.Key)
		case process.ProcessInstanceVariableUpdateStatusMutationFailed:
			renderHumanLine(cmd, "updated process-instance %s: mutation failed", item.Key)
		case process.ProcessInstanceVariableUpdateStatusSkipped:
			renderHumanLine(cmd, "updated process-instance %s: skipped", item.Key)
		default:
			renderHumanLine(cmd, "updated process-instance %s: %s", item.Key, knownMutationOutcome(string(item.Status)))
		}
	}
	accepted, unchanged, failed, skipped := processInstanceVariableUpdateResultCounts(results)
	renderHumanLine(cmd, "updated: %d (mutation accepted: %d, unchanged: %d, failed: %d, skipped: %d)", len(results.Items), accepted, unchanged, failed, skipped)
	return nil
}

// processInstanceVariableUpdateResultCounts separates mutation acceptance from
// workflow success so accepted confirmation failures remain visible.
func processInstanceVariableUpdateResultCounts(results process.ProcessInstanceVariableUpdateResults) (accepted, unchanged, failed, skipped int) {
	for _, item := range results.Items {
		if item.MutationAccepted {
			accepted++
		}
		switch item.Status {
		case process.ProcessInstanceVariableUpdateStatusUnchanged:
			unchanged++
		case process.ProcessInstanceVariableUpdateStatusSkipped:
			skipped++
		case process.ProcessInstanceVariableUpdateStatusMutationFailed, process.ProcessInstanceVariableUpdateStatusConfirmationFailed:
			failed++
		}
	}
	return accepted, unchanged, failed, skipped
}

// formatProcessInstanceVariableUpdatePlan labels only planned writes with their
// selected root while preserving unchanged and untouched value syntax.
func formatProcessInstanceVariableUpdatePlan(plan processInstanceVariableUpdatePlan) string {
	parts := make([]string, 0, len(plan.Additions)+len(plan.Changes)+len(plan.UnchangedRequested)+2)
	if column := processInstanceBusinessIDColumn(plan.BusinessId); column != "" {
		parts = append(parts, column)
	}
	for _, item := range plan.Changes {
		parts = append(parts, fmt.Sprintf("~ %s (pi:%s): %s -> %s", item.Name, plan.ProcessInstanceKey, formatProcessInstanceVariablePlanValue(item.Before), formatProcessInstanceVariablePlanValue(item.After)))
	}
	for _, item := range plan.Additions {
		parts = append(parts, fmt.Sprintf("+ %s (pi:%s): %s", item.Name, plan.ProcessInstanceKey, formatProcessInstanceVariablePlanValue(item.Value)))
	}
	for _, item := range plan.UnchangedRequested {
		parts = append(parts, fmt.Sprintf("~ %s: %s (unchanged)", item.Name, formatProcessInstanceVariablePlanValue(item.Value)))
	}
	if len(plan.Untouched) > 0 {
		parts = append(parts, "= "+formatProcessInstanceVariableUntouchedPlan(plan.Untouched))
	}
	if len(parts) == 0 {
		return "no variable changes"
	}
	return strings.Join(parts, "; ")
}

func formatProcessInstanceVariableUntouchedPlan(items []processInstanceVariablePlannedValue) string {
	const compactUntouchedLimit = 5
	if !flagVerbose && len(items) > compactUntouchedLimit {
		return fmt.Sprintf("%d variable(s) left untouched; use --verbose to list", len(items))
	}
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, fmt.Sprintf("%s: %s", item.Name, formatProcessInstanceVariablePlanValue(item.Value)))
	}
	return strings.Join(parts, ", ")
}

func formatProcessInstanceVariablePlanValue(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(data)
}

// renderBusinessIDVariableUpdate preserves one envelope and bounds human outcome facts.
func renderBusinessIDVariableUpdate(cmd *cobra.Command, preview processInstanceVariableUpdatePreview, results process.ProcessInstanceVariableUpdateResults, planned bool, operationErr error) error {
	if pickMode() == RenderModeJSON {
		var payload any = results
		if planned {
			payload = preview
		}
		if operationErr != nil {
			envelope := resultEnvelopeForError(cmd, operationErr)
			envelope.Payload = payload
			return renderResultEnvelope(cmd, envelope)
		}
		accepted, _, _, _ := processInstanceVariableUpdateResultCounts(results)
		if !planned && flagNoWait && accepted > 0 {
			return renderAcceptedResult(cmd, payload)
		}
		return renderSucceededResult(cmd, payload)
	}
	if planned {
		if operationErr != nil {
			return nil
		}
		if flagDryRun {
			return renderUpdateProcessInstanceVariablePreview(cmd, preview)
		}
		return renderUpdateProcessInstanceVariablePlan(cmd, preview)
	}
	if pickMode() == RenderModeKeysOnly {
		for _, item := range results.Items {
			if item.MutationAccepted {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), item.Key); err != nil {
					return err
				}
			}
		}
		return nil
	}
	accepted, unchanged, failed, skipped := processInstanceVariableUpdateResultCounts(results)
	renderHumanLine(cmd, "updated: %d (mutation accepted: %d, unchanged: %d, failed: %d, skipped: %d)", len(results.Items), accepted, unchanged, failed, skipped)
	if flagVerbose {
		for _, item := range results.Items {
			renderHumanLine(cmd, "%s: %s", item.Key, item.Status)
		}
	}
	return nil
}

// formatBusinessIDVariableUpdateFailure retains known selection counts while grouping failures by bounded class.
func formatBusinessIDVariableUpdateFailure(plan process.ProcessInstanceVariableUpdatePlan, results process.ProcessInstanceVariableUpdateResults, err error) string {
	selected := len(plan.RequestedKeys)
	if plan.Selection != nil {
		selected = len(plan.Selection.Keys)
	}
	_, _, failed, skipped := processInstanceVariableUpdateResultCounts(results)
	return fmt.Sprintf("update process-instance variables: %d selected; %d failed; %d skipped; %s", selected, failed, skipped, boundedCommandFailureReason(err))
}

// formatProcessInstanceVariableFailure keeps accepted writes visible even when confirmation failed.
func formatProcessInstanceVariableFailure(results process.ProcessInstanceVariableUpdateResults, operationErr error) string {
	accepted, unchanged, failed, skipped := processInstanceVariableUpdateResultCounts(results)
	reasons := make([]string, 0, len(results.Items))
	for _, item := range results.Items {
		reasons = append(reasons, mutationFailureReason(string(item.Status), item.MutationAccepted, item.ConfirmationStatus))
	}
	return fmt.Sprintf("update process-instance variables: %d result(s); mutation accepted: %d, unchanged: %d, failed: %d, skipped: %d; %s; %s", len(results.Items), accepted, unchanged, failed, skipped, boundedMutationFailureGroups(reasons), boundedCommandFailureReason(operationErr))
}
