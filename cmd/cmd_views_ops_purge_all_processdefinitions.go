// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"github.com/grafvonb/c8volt/c8volt/ferrors"
	"github.com/grafvonb/c8volt/c8volt/ops"
	"github.com/grafvonb/c8volt/c8volt/process"
	"github.com/spf13/cobra"
)

// renderOpsPurgeAllProcessDefinitionsResult renders all-process-definitions purge output through the shared contract.
func renderOpsPurgeAllProcessDefinitionsResult(cmd *cobra.Command, result ops.AllProcessDefinitionsPurgeResult) error {
	if commandUsesSharedEnvelope(cmd, pickMode()) {
		return renderSucceededResult(cmd, result)
	}
	if result.Request.SkipListeners && result.Listeners != nil && result.Listeners.Status == ops.WorkflowStepStatusConfirmed &&
		result.Outcome == ops.AllProcessDefinitionsPurgeOutcomeDeleted && result.Deletion.Submitted && len(result.Errors) == 0 {
		renderOpsPurgeAllProcessDefinitionsCompletedListenerPurge(cmd, result)
		return nil
	}
	if result.Request.DryRun {
		renderHumanLine(cmd, "dry run: purge all process definitions")
	} else {
		renderHumanLine(cmd, "purge all process definitions")
	}
	renderAttachedTenantContext(cmd)
	renderOpsPurgeAllProcessDefinitionsDiscovery(cmd, result)
	renderOpsPurgeAllProcessDefinitionsPlan(cmd, result)
	renderOpsPurgeAllProcessDefinitionsListeners(cmd, result)
	if result.Request.DryRun {
		for _, notice := range result.Notices {
			if notice.Code == "pending_cancellation_listeners" || notice.Code == "cancellation_listener_check_unavailable" {
				renderHumanWarningLine(cmd, "%s", notice.Message)
			}
		}
	}
	renderOpsPurgeAllProcessDefinitionsDeletion(cmd, result)
	renderOpsPurgeAllProcessDefinitionsReportFile(cmd, result)
	renderOpsPurgeAllProcessDefinitionsOutcome(cmd, result)
	if len(result.Errors) > 0 {
		return fmt.Errorf("%s", result.Errors[0])
	}
	return nil
}

// renderOpsPurgeAllProcessDefinitionsCompletedListenerPurge summarizes verified
// outcomes once, after cancellation requests have been reconciled.
func renderOpsPurgeAllProcessDefinitionsCompletedListenerPurge(cmd *cobra.Command, result ops.AllProcessDefinitionsPurgeResult) {
	renderHumanLine(cmd, "purge all process definitions")
	renderAttachedTenantContext(cmd)
	if filters := result.Discovery.Filters.String(); filters != "" {
		renderHumanLine(cmd, "selection filters: %s", filters)
	}
	renderOpsPurgeAllProcessDefinitionsDiscoveryStatus(cmd, result.Discovery.DiscoveryScopeStatus)
	renderOpsPurgeAllProcessDefinitionsImpactSummary(cmd, result)

	listeners := result.Listeners
	parts := []string{fmt.Sprintf("%s stopped", opsWorkflowCountLabel(listeners.RootCount, "root", "roots"))}
	reconciled := 0
	for _, root := range listeners.RootOutcomes {
		if root.Request == "failed" && root.Resolution == "already_stopped" {
			reconciled++
		}
	}
	if reconciled > 0 {
		parts[0] += fmt.Sprintf(" (%s reconciled after request errors)", opsWorkflowCountLabel(reconciled, "root", "roots"))
	}
	if listeners.AttemptedCount > 0 {
		parts = append(parts, fmt.Sprintf("%s completed", opsWorkflowCountLabel(listeners.ObservedCompletedCount, "cancellation listener", "cancellation listeners")))
	}
	if result.Deletion.HistoryStatus != "" {
		if result.Deletion.HistoryStatus == ops.WorkflowStepStatusConfirmed {
			parts = append(parts, fmt.Sprintf("%s deleted", opsWorkflowCountLabel(listeners.RootCount, "process-instance history", "process-instance histories")))
		} else {
			parts = append(parts, "process-instance history deletion: "+string(result.Deletion.HistoryStatus))
		}
	}
	parts = append(parts, opsWorkflowDeletionSummary(string(result.Deletion.Status), len(result.Deletion.Items), "process definition", "process definitions", result.Deletion.NoWait))
	renderHumanLine(cmd, "completion: %s%s", strings.Join(parts, "; "), opsWorkflowElapsedSuffix(result.Report.Duration))
	renderOpsPurgeAllProcessDefinitionsListenerItems(cmd, *listeners)
	renderOpsPurgeAllProcessDefinitionsReportFile(cmd, result)
}

// renderOpsPurgeAllProcessDefinitionsListeners displays reviewed scope on previews
// and keeps listener outcomes separate from history and definition deletion.
func renderOpsPurgeAllProcessDefinitionsListeners(cmd *cobra.Command, result ops.AllProcessDefinitionsPurgeResult) {
	listeners := result.Listeners
	if listeners == nil || result.Discovery.CandidateProcessDefinitionCount == 0 {
		return
	}
	if result.Request.DryRun {
		renderHumanLine(cmd, "cancellation listener scope: %d affected process instance(s) across %d root(s)", listeners.InstanceCount, listeners.RootCount)
		for _, notice := range result.Notices {
			if notice.Code == "cancellation_listener_bypass" {
				renderHumanLine(cmd, "%s", notice.Message)
			}
		}
		return
	}
	renderHumanLine(cmd, "cancellation listeners: %s (%s)", listeners.Status, formatOpsPurgeAllProcessDefinitionsListenerCounts(*listeners))
	reconciled := 0
	for _, root := range listeners.RootOutcomes {
		if root.Request == "failed" && root.Resolution == "already_stopped" {
			reconciled++
		}
	}
	if reconciled > 0 {
		renderHumanLine(cmd, "root cancellation: confirmed %d root(s) stopped after a failed request", reconciled)
	}
	renderOpsPurgeAllProcessDefinitionsListenerItems(cmd, *listeners)
	if result.Deletion.HistoryStatus != "" {
		renderHumanLine(cmd, "process-instance history deletion: %s", result.Deletion.HistoryStatus)
	}
}

// formatOpsPurgeAllProcessDefinitionsListenerCounts keeps acceptance and observation distinct.
func formatOpsPurgeAllProcessDefinitionsListenerCounts(listeners ops.PurgeListenerReport) string {
	return fmt.Sprintf("%d completed search round(s), %d attempted, %d accepted, %d observed completed",
		listeners.Rounds, listeners.AttemptedCount, listeners.AcceptedCount, listeners.ObservedCompletedCount)
}

// renderOpsPurgeAllProcessDefinitionsListenerItems exposes functional outcomes only under verbose.
func renderOpsPurgeAllProcessDefinitionsListenerItems(cmd *cobra.Command, listeners ops.PurgeListenerReport) {
	if !flagVerbose {
		return
	}
	for _, root := range listeners.RootOutcomes {
		renderHumanLine(cmd, "root cancellation: %s", formatOpsPurgeAllProcessDefinitionsRootOutcome(root))
	}
	for _, item := range listeners.Items {
		renderHumanLine(cmd, "cancellation listener: %s", formatOpsPurgeAllProcessDefinitionsListenerItem(item))
	}
}

// formatOpsPurgeAllProcessDefinitionsRootOutcome keeps verbose and Markdown evidence aligned.
func formatOpsPurgeAllProcessDefinitionsRootOutcome(root ops.PurgeRootOutcome) string {
	out := fmt.Sprintf("rootKey=%s request=%s", root.RootKey, root.Request)
	if root.StatusCode != 0 {
		out += fmt.Sprintf(" statusCode=%d", root.StatusCode)
	}
	if root.ObservedState != "" {
		out += " observedState=" + root.ObservedState
	}
	out += " resolution=" + root.Resolution
	if root.Reason != "" {
		out += " reason=" + root.Reason
	}
	return out
}

// formatOpsPurgeAllProcessDefinitionsListenerItem projects typed evidence for verbose and audit views.
func formatOpsPurgeAllProcessDefinitionsListenerItem(item ops.PurgeListenerOutcome) string {
	out := fmt.Sprintf("jobKey=%s processInstanceKey=%s submission=%s observation=%s",
		item.JobKey, item.ProcessInstanceKey, item.Submission, item.Observation)
	if item.Reason != "" {
		out += " reason=" + item.Reason
	}
	return out
}

// renderOpsPurgeAllProcessDefinitionsDiscovery prints candidate discovery counts and verbose key details.
func renderOpsPurgeAllProcessDefinitionsDiscovery(cmd *cobra.Command, result ops.AllProcessDefinitionsPurgeResult) {
	if filters := result.Discovery.Filters.String(); filters != "" {
		renderHumanLine(cmd, "selection filters: %s", filters)
	}
	if result.Discovery.Status == "" {
		return
	}
	renderHumanLine(cmd, "candidate process definitions: %d", result.Discovery.CandidateProcessDefinitionCount)
	renderOpsPurgeAllProcessDefinitionsDiscoveryStatus(cmd, result.Discovery.DiscoveryScopeStatus)
	renderOpsPurgeAllProcessDefinitionsImpactSummary(cmd, result)
	if result.Discovery.LatestOnly {
		renderHumanLine(cmd, "candidate scope: latest matching process definitions")
	}
	if len(result.Discovery.DuplicateCandidateProcessDefinitionKeys) > 0 {
		renderHumanLine(cmd, "duplicate candidate process definitions: %d", len(result.Discovery.DuplicateCandidateProcessDefinitionKeys))
	}
	if flagVerbose {
		renderOpsPurgeAllProcessDefinitionsDefinitions(cmd, result.Discovery.CandidateProcessDefinitions)
		renderOpsPurgeAllProcessDefinitionsKeys(cmd, "candidate process-definition keys", result.Discovery.CandidateProcessDefinitionKeys)
		renderOpsPurgeAllProcessDefinitionsKeys(cmd, "duplicate candidate process-definition keys", result.Discovery.DuplicateCandidateProcessDefinitionKeys)
	}
}

// renderOpsPurgeAllProcessDefinitionsDiscoveryStatus exposes whether the frozen APD scope was complete or limited.
func renderOpsPurgeAllProcessDefinitionsDiscoveryStatus(cmd *cobra.Command, status ops.DiscoveryScopeStatus) {
	renderOpsDiscoveryStatus(cmd, status)
}

// renderOpsPurgeAllProcessDefinitionsPlan prints the current delete-plan step status.
func renderOpsPurgeAllProcessDefinitionsPlan(cmd *cobra.Command, result ops.AllProcessDefinitionsPurgeResult) {
	if result.DeletePlan.Status == "" {
		return
	}
	if result.Request.DryRun {
		renderOpsPurgeAllProcessDefinitionsDryRunDeletePreview(cmd, result)
		return
	}
	if result.DeletePlan.Status == ops.WorkflowStepStatusSkipped {
		renderHumanLine(cmd, "delete plan: skipped")
		return
	}
	renderHumanLine(cmd, "delete plan: %s; %d candidate process definition(s), %d affected process instance(s) will be deleted",
		result.DeletePlan.Status,
		len(result.DeletePlan.CandidateProcessDefinitionKeys),
		result.DeletePlan.AffectedProcessInstanceCount,
	)
	if result.DeletePlan.SuspendedCountSupported || result.DeletePlan.UnfinishedProcessInstanceCount > 0 {
		renderHumanLine(cmd, "unfinished workload: %s", opsPurgeAllProcessDefinitionsUnfinishedSummary(result.DeletePlan))
	}
	if result.DeletePlan.RequiresForce {
		renderHumanLine(cmd, "unfinished-instance blocker: %s require --force before deletion", opsPurgeAllProcessDefinitionsUnfinishedSummary(result.DeletePlan))
	}
	if flagVerbose {
		renderOpsPurgeAllProcessDefinitionsKeys(cmd, "planned candidate process-definition keys", result.DeletePlan.CandidateProcessDefinitionKeys)
		for _, item := range result.DeletePlan.Items {
			renderOpsObservedProcessInstances(cmd, "final state items", item.CancellationPlan.SelectedFinalState)
			renderOpsObservedProcessInstances(cmd, "non-final affected items", item.CancellationPlan.RequiresCancelBeforeDelete)
		}
	}
}

// renderOpsPurgeAllProcessDefinitionsDryRunDeletePreview describes scope without claiming submission.
func renderOpsPurgeAllProcessDefinitionsDryRunDeletePreview(cmd *cobra.Command, result ops.AllProcessDefinitionsPurgeResult) {
	if result.DeletePlan.Status == ops.WorkflowStepStatusSkipped {
		renderHumanLine(cmd, "delete preview: skipped (no matching process definitions)")
		return
	}
	renderHumanLine(cmd, "delete preview: %d candidate process definition(s), %d affected process instance(s) would be deleted",
		len(result.DeletePlan.CandidateProcessDefinitionKeys),
		result.DeletePlan.AffectedProcessInstanceCount,
	)
	if result.DeletePlan.SuspendedCountSupported || result.DeletePlan.UnfinishedProcessInstanceCount > 0 {
		renderHumanLine(cmd, "unfinished workload: %s", opsPurgeAllProcessDefinitionsUnfinishedSummary(result.DeletePlan))
	}
	if result.DeletePlan.RequiresForce {
		renderHumanLine(cmd, "unfinished-instance blocker: %s require --force before deletion", opsPurgeAllProcessDefinitionsUnfinishedSummary(result.DeletePlan))
	}
	if flagVerbose {
		renderOpsPurgeAllProcessDefinitionsKeys(cmd, "planned candidate process-definition keys", result.DeletePlan.CandidateProcessDefinitionKeys)
		for _, item := range result.DeletePlan.Items {
			renderOpsObservedProcessInstances(cmd, "final state items", item.CancellationPlan.SelectedFinalState)
			renderOpsObservedProcessInstances(cmd, "non-final affected items", item.CancellationPlan.RequiresCancelBeforeDelete)
		}
	}
}

// renderOpsPurgeAllProcessDefinitionsDeletion prints deletion status when the workflow reaches mutation.
func renderOpsPurgeAllProcessDefinitionsDeletion(cmd *cobra.Command, result ops.AllProcessDefinitionsPurgeResult) {
	if result.Deletion.Status == "" || (!result.Deletion.Submitted && !flagVerbose) {
		return
	}
	if !result.Deletion.Submitted {
		renderHumanLine(cmd, "deletion: %s; no deletion request submitted", result.Deletion.Status)
		return
	}
	renderHumanLine(cmd, "deletion: %s", opsWorkflowDeletionSummary(string(result.Deletion.Status), len(result.Deletion.Items), "process definition", "process definitions", result.Deletion.NoWait))
}

// renderOpsPurgeAllProcessDefinitionsOutcome prints the final workflow outcome.
func renderOpsPurgeAllProcessDefinitionsOutcome(cmd *cobra.Command, result ops.AllProcessDefinitionsPurgeResult) {
	if result.Outcome == "" {
		return
	}
	elapsed := opsWorkflowElapsedSuffix(result.Report.Duration)
	if !result.Deletion.Submitted && result.Outcome == ops.AllProcessDefinitionsPurgeOutcomePlanned {
		renderHumanLine(cmd, "outcome: %s; no changes applied%s", result.Outcome, elapsed)
		return
	}
	renderHumanLine(cmd, "outcome: %s%s", result.Outcome, elapsed)
}

// renderOpsPurgeAllProcessDefinitionsReportFile prints the compact audit report location.
func renderOpsPurgeAllProcessDefinitionsReportFile(cmd *cobra.Command, result ops.AllProcessDefinitionsPurgeResult) {
	if result.Request.ReportFile == "" {
		return
	}
	renderHumanLine(cmd, "report: written %s", result.Request.ReportFile)
}

// renderOpsPurgeAllProcessDefinitionsKeys prints a comma-separated key list for verbose output.
func renderOpsPurgeAllProcessDefinitionsKeys(cmd *cobra.Command, label string, keys []string) {
	if len(keys) == 0 {
		renderHumanLine(cmd, "%s: none", label)
		return
	}
	renderHumanLine(cmd, "%s: %s", label, strings.Join(keys, ", "))
}

// renderOpsPurgeAllProcessDefinitionsDefinitions prints verbose candidate metadata when discovery has it.
func renderOpsPurgeAllProcessDefinitionsDefinitions(cmd *cobra.Command, definitions []process.ProcessDefinition) {
	if len(definitions) == 0 {
		renderHumanLine(cmd, "candidate process-definition details: none")
		return
	}
	items := make([]string, 0, len(definitions))
	for _, definition := range definitions {
		item := definition.Key
		if item == "" {
			item = "<unknown>"
		}
		parts := make([]string, 0, 3)
		if definition.BpmnProcessId != "" {
			parts = append(parts, "bpmnProcessId="+definition.BpmnProcessId)
		}
		if definition.ProcessVersion > 0 {
			parts = append(parts, fmt.Sprintf("version=%d", definition.ProcessVersion))
		}
		if definition.ProcessVersionTag != "" {
			parts = append(parts, "versionTag="+definition.ProcessVersionTag)
		}
		if len(parts) > 0 {
			item += " (" + strings.Join(parts, ", ") + ")"
		}
		items = append(items, item)
	}
	renderHumanLine(cmd, "candidate process-definition details: %s", strings.Join(items, ", "))
}

type allProcessDefinitionsPurgeImpactEntry struct {
	version     int32
	versionText string
	affectedPIs int64
}

// renderOpsPurgeAllProcessDefinitionsImpactSummary prints the operator-facing process-definition/version impact.
func renderOpsPurgeAllProcessDefinitionsImpactSummary(cmd *cobra.Command, result ops.AllProcessDefinitionsPurgeResult) {
	if len(result.Discovery.CandidateProcessDefinitions) == 0 || len(result.DeletePlan.Items) == 0 {
		return
	}

	impactByKey := allProcessDefinitionsPurgeAffectedCountByProcessDefinitionKey(result.DeletePlan)
	grouped := make(map[string]map[string]allProcessDefinitionsPurgeImpactEntry)
	for _, definition := range result.Discovery.CandidateProcessDefinitions {
		bpmnProcessID := definition.BpmnProcessId
		if bpmnProcessID == "" {
			bpmnProcessID = "<unknown>"
		}
		versionText := allProcessDefinitionsPurgeVersionText(definition)
		if grouped[bpmnProcessID] == nil {
			grouped[bpmnProcessID] = make(map[string]allProcessDefinitionsPurgeImpactEntry)
		}
		entry := grouped[bpmnProcessID][versionText]
		entry.version = definition.ProcessVersion
		entry.versionText = versionText
		entry.affectedPIs += impactByKey[definition.Key]
		grouped[bpmnProcessID][versionText] = entry
	}

	if len(grouped) == 0 {
		return
	}

	names := make([]string, 0, len(grouped))
	for name := range grouped {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		entries := make([]allProcessDefinitionsPurgeImpactEntry, 0, len(grouped[name]))
		for _, entry := range grouped[name] {
			entries = append(entries, entry)
		}
		sort.SliceStable(entries, func(i, j int) bool {
			if entries[i].version != entries[j].version {
				return entries[i].version < entries[j].version
			}
			return entries[i].versionText < entries[j].versionText
		})
		parts := make([]string, 0, len(entries))
		for _, entry := range entries {
			parts = append(parts, fmt.Sprintf("%s: %d", entry.versionText, entry.affectedPIs))
		}
		renderHumanLine(cmd, "%s [%s]", name, strings.Join(parts, ", "))
	}
}

func allProcessDefinitionsPurgeVersionText(definition process.ProcessDefinition) string {
	version := "v?"
	if definition.ProcessVersion > 0 {
		version = fmt.Sprintf("v%d", definition.ProcessVersion)
	}
	if definition.ProcessVersionTag != "" {
		version += "/" + definition.ProcessVersionTag
	}
	return version
}

// allProcessDefinitionsPurgeAffectedCountByProcessDefinitionKey uses unfinished fallback when family evidence is absent.
func allProcessDefinitionsPurgeAffectedCountByProcessDefinitionKey(plan ops.AllProcessDefinitionsPurgeDeletePlan) map[string]int64 {
	impact := make(map[string]int64, len(plan.Items))
	for _, item := range plan.Items {
		affected := int64(len(item.CancellationPlan.Collected.Unique()))
		if unfinished := item.UnfinishedProcessInstances(); unfinished > affected {
			affected = unfinished
		}
		impact[item.Key] = affected
	}
	return impact
}

// opsPurgeAllProcessDefinitionsUnfinishedSummary preserves separate observed buckets.
func opsPurgeAllProcessDefinitionsUnfinishedSummary(plan ops.AllProcessDefinitionsPurgeDeletePlan) string {
	summary := fmt.Sprintf("%d unfinished process instance(s)", plan.UnfinishedProcessInstanceCount)
	if plan.SuspendedCountSupported {
		summary += fmt.Sprintf(" (active %d, suspended %d)", plan.ActiveProcessInstanceCount, plan.SuspendedProcessInstanceCount)
	}
	return summary
}

// renderOpsPurgeAllProcessDefinitionsFailure preserves partial machine evidence
// while emitting a single bounded diagnostic through the configured logger.
func renderOpsPurgeAllProcessDefinitionsFailure(cmd *cobra.Command, log *slog.Logger, result ops.AllProcessDefinitionsPurgeResult, purgeErr, reportErr error) error {
	if commandUsesSharedEnvelope(cmd, pickMode()) {
		err := purgeErr
		if err == nil {
			err = fmt.Errorf("write ops purge all process definitions audit report: %w", reportErr)
		}
		envelope := resultEnvelopeForError(cmd, err)
		if purgeErr != nil && reportErr != nil {
			envelope.Detail.Message += fmt.Sprintf("; write audit report: %v", reportErr)
		}
		envelope.Payload = result
		return renderResultEnvelope(cmd, envelope)
	}
	if purgeErr == nil {
		message := fmt.Sprintf("process-definition purge: audit report could not be written (purge outcome %s, deletion %s)", result.Outcome, result.Deletion.Status)
		if listeners := result.Listeners; listeners != nil {
			renderOpsPurgeAllProcessDefinitionsListenerItems(cmd, *listeners)
			message += fmt.Sprintf("; cancellation listeners: %s (%s); process-instance history deletion: %s",
				listeners.Status, formatOpsPurgeAllProcessDefinitionsListenerCounts(*listeners), result.Deletion.HistoryStatus)
		}
		log.Error(message)
		return nil
	}
	suffix := ""
	if reportErr != nil {
		suffix = "; audit report could not be written"
	}
	if result.Deletion.Status == ops.WorkflowStepStatusConfirmationFailed {
		log.Error("process-definition purge confirmation declined or unavailable; no delete request was submitted" + suffix)
		return nil
	}
	if result.Listeners != nil {
		renderOpsPurgeAllProcessDefinitionsListenerItems(cmd, *result.Listeners)
		log.Error(formatOpsPurgeAllProcessDefinitionsListenerFailure(result, purgeErr) + suffix)
		return nil
	}
	if result.DeletePlan.RequiresForce && result.Deletion.Status == ops.WorkflowStepStatusBlocked {
		log.Error(fmt.Sprintf("refusing process-definition purge: %s require --force; no delete request was submitted", opsPurgeAllProcessDefinitionsUnfinishedSummary(result.DeletePlan)) + suffix)
		return nil
	}
	accepted := 0
	for _, item := range result.Deletion.Items {
		if item.Ok {
			accepted++
		}
	}
	log.Error(fmt.Sprintf("process-definition purge: selected %d, accepted %d; outcome unconfirmed; %s", len(result.Discovery.CandidateProcessDefinitionKeys), accepted, boundedCommandFailureReason(purgeErr)) + suffix)
	return nil
}

// formatOpsPurgeAllProcessDefinitionsListenerFailure reports the stage and earlier
// work once using safe stage labels and the shared bounded diagnostic reason.
func formatOpsPurgeAllProcessDefinitionsListenerFailure(result ops.AllProcessDefinitionsPurgeResult, err error) string {
	listeners := *result.Listeners
	stage := "pre-deletion checks"
	reason := boundedCommandFailureReason(ferrors.PurgeDiagnosticCause(err))
	switch listeners.Blocker {
	case "invalid_controls", "invalid_approval", "incomplete_scope", "planning_interrupted":
		stage = "scope planning"
	case "history_capability":
		stage = "history capability check"
	case "root_cancellation":
		stage = "root cancellation"
		var expired, activeAfterNotFound int
		for _, root := range listeners.RootOutcomes {
			switch {
			case root.Reason == "deadline_exceeded":
				expired++
			case root.Reason == "root_not_stopped" && root.StatusCode == http.StatusNotFound:
				activeAfterNotFound++
			}
		}
		if expired > 0 {
			reason = fmt.Sprintf("%d approved root(s) still active at the purge deadline; check cancellation before retrying", expired)
		} else if activeAfterNotFound > 0 {
			reason = fmt.Sprintf("%d approved root(s) not stopped after HTTP 404; check cancellation before retrying", activeAfterNotFound)
		}
	case "instance_state":
		stage = "instance state check"
	case "listener_search":
		stage = "listener search"
	case "listener_completion":
		stage = "listener completion"
	case "definition_drain":
		stage = "definition drain check"
	default:
		if result.Deletion.HistoryStatus == ops.WorkflowStepStatusFailed {
			stage = "instance history deletion"
		} else if result.Deletion.HistoryStarted || len(result.Deletion.Items) > 0 {
			stage = "definition deletion"
		}
	}
	deletion := fmt.Sprintf("deletion requests started (history %t, definitions %d)", result.Deletion.HistoryStarted, len(result.Deletion.Items))
	return fmt.Sprintf("process-definition purge failed during %s (%s). %s. %s", stage,
		formatOpsPurgeAllProcessDefinitionsListenerCounts(listeners), deletion, reason)
}
