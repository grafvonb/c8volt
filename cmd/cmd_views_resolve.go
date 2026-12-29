// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"
	"strings"

	"github.com/grafvonb/c8volt/c8volt/incident"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/spf13/cobra"
)

// renderIncidentResolutionResults selects operation failure before acceptance and
// returns only output errors, leaving classification and exit to the command.
func renderIncidentResolutionResults(cmd *cobra.Command, results incident.ResolutionResults, operationErr error) error {
	if commandUsesSharedEnvelope(cmd, pickMode()) {
		if operationErr != nil {
			envelope := resultEnvelopeForError(cmd, operationErr)
			envelope.Payload = results
			return renderResultEnvelope(cmd, envelope)
		}
		if results.DryRun || !results.MutationSubmitted {
			return renderSucceededResult(cmd, results)
		}
		return renderCommandResult(cmd, results)
	}
	for _, item := range results.Items {
		if operationErr != nil && !flagVerbose {
			continue
		}
		switch item.Status {
		case incident.ResolutionStatusPlanned:
			renderHumanLine(cmd, "dry run: incident %s would be resolved", item.IncidentKey)
		case incident.ResolutionStatusConfirmed:
			renderHumanLine(cmd, "resolved incident %s: confirmed", item.IncidentKey)
		case incident.ResolutionStatusSubmitted:
			renderHumanLine(cmd, "resolved incident %s: submitted", item.IncidentKey)
		case incident.ResolutionStatusSkipped:
			if operationErr != nil {
				renderHumanLine(cmd, "resolved incident %s: skipped", item.IncidentKey)
				continue
			}
			renderHumanLine(cmd, "%s", incidentResolutionSkippedLineWithTimezone(item, commandShowTimezoneOffset(cmd)))
		case incident.ResolutionStatusMutationFailed:
			renderHumanLine(cmd, "resolved incident %s: mutation failed", item.IncidentKey)
		case incident.ResolutionStatusConfirmationFailed:
			renderHumanLine(cmd, "resolved incident %s: confirmation failed (mutation accepted: %t)", item.IncidentKey, item.MutationAccepted)
		default:
			renderHumanLine(cmd, "resolved incident %s: unknown", item.IncidentKey)
		}
	}
	total, ok, failed := results.Totals()
	if results.DryRun {
		renderHumanLine(cmd, "dry run: resolve incidents: %d target(s) checked, %d ready or already skipped, %d failed; no changes applied", total, ok, failed)
		return nil
	}
	renderHumanLine(cmd, "resolved: %d (confirmed/submitted/skipped: %d, failed: %d)", total, ok, failed)
	return nil
}

// formatIncidentResolutionFailure uses authoritative counters without inferring acceptance from no-wait.
func formatIncidentResolutionFailure(results incident.ResolutionResults, operationErr error) string {
	accepted := 0
	reasons := make([]string, 0, len(results.Items))
	for _, item := range results.Items {
		if item.MutationAccepted {
			accepted++
		}
		if item.Status == incident.ResolutionStatusSkipped {
			continue
		}
		reasons = append(reasons, mutationFailureReason(string(item.Status), item.MutationAccepted, item.ConfirmationStatus))
	}
	message := fmt.Sprintf("resolve incidents: %d target(s); submitted: %d, confirmed: %d, skipped: %d, failed: %d; mutation accepted: %d; %s; %s", results.Total, results.Submitted, results.Confirmed, results.Skipped, results.Failed, accepted, boundedMutationFailureGroups(reasons), boundedCommandFailureReason(operationErr))
	if results.DryRun {
		message += "; dry run; no changes applied"
	}
	return message
}

func incidentResolutionSkippedLine(item incident.ResolutionResult) string {
	return incidentResolutionSkippedLineWithTimezone(item, false)
}

func incidentResolutionSkippedLineWithTimezone(item incident.ResolutionResult, showTimezoneOffset bool) string {
	if strings.EqualFold(item.IncidentState, "RESOLVED") {
		if item.Incident != nil && item.Incident.CreationTime != "" {
			return fmt.Sprintf("incident %s already resolved (created %s): skipped", item.IncidentKey, toolx.FormatTimestamp(item.Incident.CreationTime, showTimezoneOffset))
		}
		return fmt.Sprintf("incident %s already resolved: skipped", item.IncidentKey)
	}
	return fmt.Sprintf("resolved incident %s: skipped (%s)", item.IncidentKey, incidentResolutionSkipReason(item))
}

func incidentResolutionSkipReason(item incident.ResolutionResult) string {
	if item.IncidentState != "" {
		return item.IncidentState
	}
	if item.ConfirmationStatus != "" {
		return item.ConfirmationStatus
	}
	return "not_active"
}

func renderProcessInstanceResolutionResults(cmd *cobra.Command, results incident.ProcessInstanceResolutionResults) error {
	if commandUsesSharedEnvelope(cmd, pickMode()) {
		return renderCommandResult(cmd, results)
	}
	for _, item := range results.Items {
		switch item.Status {
		case incident.ProcessInstanceResolutionStatusPlanned:
			renderHumanLine(cmd, "dry run: process-instance %s would resolve %d incident(s)", item.ProcessInstanceKey, len(item.AttemptedIncidentKeys))
		case incident.ProcessInstanceResolutionStatusConfirmed:
			renderHumanLine(cmd, "resolved process-instance %s: confirmed (%d incident(s))", item.ProcessInstanceKey, len(item.ResolvedIncidentKeys))
		case incident.ProcessInstanceResolutionStatusSubmitted:
			renderHumanLine(cmd, "resolved process-instance %s: submitted (%d incident(s))", item.ProcessInstanceKey, len(item.ResolvedIncidentKeys))
		case incident.ProcessInstanceResolutionStatusSkipped:
			renderHumanLine(cmd, "resolved process-instance %s: skipped (%s)", item.ProcessInstanceKey, processInstanceResolutionSkipReason(item))
		case incident.ProcessInstanceResolutionStatusPartialFailed:
			renderHumanLine(cmd, "resolved process-instance %s: partial failure (resolved: %d, failed: %d): %s", item.ProcessInstanceKey, len(item.ResolvedIncidentKeys), len(item.FailedIncidentKeys), item.Error)
		case incident.ProcessInstanceResolutionStatusFailed:
			renderHumanLine(cmd, "resolved process-instance %s: failed: %s", item.ProcessInstanceKey, item.Error)
		default:
			renderHumanLine(cmd, "resolved process-instance %s: %s", item.ProcessInstanceKey, item.Status)
		}
	}
	total, ok, failed := results.Totals()
	if results.DryRun {
		renderHumanLine(cmd, "dry run: resolve process-instances: %d target(s) checked, %d ready or already skipped, %d failed; no changes applied", total, ok, failed)
		if failed > 0 {
			return fmt.Errorf("one or more process-instance incident resolution dry-run lookups failed")
		}
		return nil
	}
	renderHumanLine(cmd, "resolved process-instances: %d (confirmed/submitted/skipped: %d, failed: %d)", total, ok, failed)
	if failed > 0 {
		return fmt.Errorf("one or more process-instance incident resolutions failed")
	}
	return nil
}

func processInstanceResolutionSkipReason(item incident.ProcessInstanceResolutionResult) string {
	if item.ConfirmationStatus != "" {
		return item.ConfirmationStatus
	}
	return "no_active_incidents"
}
