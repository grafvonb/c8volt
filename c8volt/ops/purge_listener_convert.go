// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"github.com/grafvonb/c8volt/c8volt/job"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/toolx"
)

// toDomainAllProcessDefinitionsPurgeApproval preserves opaque approval for service validation.
func toDomainAllProcessDefinitionsPurgeApproval(in *AllProcessDefinitionsPurgeApproval) *d.AllProcessDefinitionsPurgeApproval {
	if in == nil {
		return nil
	}
	if in.evidence == nil {
		return &d.AllProcessDefinitionsPurgeApproval{}
	}
	return in.evidence.Clone()
}

// fromDomainAllProcessDefinitionsPurgeApproval wraps a detached copy without exposing the graph.
func fromDomainAllProcessDefinitionsPurgeApproval(in *d.AllProcessDefinitionsPurgeApproval) *AllProcessDefinitionsPurgeApproval {
	if in == nil {
		return nil
	}
	return &AllProcessDefinitionsPurgeApproval{evidence: in.Clone()}
}

// fromDomainPurgeListenerReport maps the typed phase evidence independently for each report.
func fromDomainPurgeListenerReport(in d.PurgeListenerReport) PurgeListenerReport {
	return PurgeListenerReport{
		Status: WorkflowStepStatus(in.Status), Blocker: in.Blocker, RootCount: in.RootCount,
		InstanceCount: in.InstanceCount, Rounds: in.Rounds, AttemptedCount: in.AttemptedCount,
		AcceptedCount: in.AcceptedCount, ObservedCompletedCount: in.ObservedCompletedCount,
		RootOutcomes: toolx.MapSlice(in.RootOutcomes, func(root d.PurgeRootOutcome) PurgeRootOutcome {
			return PurgeRootOutcome{
				RootKey: root.RootKey, Request: root.Request, StatusCode: root.StatusCode,
				ObservedState: string(root.ObservedState), Resolution: root.Resolution, Reason: root.Reason,
			}
		}),
		Items: toolx.MapSlice(in.Items, fromDomainPurgeListenerOutcome),
	}
}

// fromDomainPurgeListenerOutcome preserves each submission and observation independently.
func fromDomainPurgeListenerOutcome(in d.PurgeListenerOutcome) PurgeListenerOutcome {
	return PurgeListenerOutcome{
		JobKey: in.JobKey, ProcessInstanceKey: in.ProcessInstanceKey,
		Submission:  job.CompletionSubmissionStatus(in.Submission),
		Observation: job.CompletionObservationStatus(in.Observation), Reason: in.Reason,
	}
}
