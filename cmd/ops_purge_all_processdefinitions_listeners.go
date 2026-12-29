// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"

	"github.com/grafvonb/c8volt/c8volt/ops"
	"github.com/grafvonb/c8volt/typex"
)

// opsPurgeAllProcessDefinitionsConfirmationPrompt puts the reviewed listener scope
// and handler warning before the existing default-no question.
func opsPurgeAllProcessDefinitionsConfirmationPrompt(planned ops.AllProcessDefinitionsPurgeResult) string {
	impact := fmt.Sprintf("process-definition purge: %d candidate process definition(s), %d affected process instance(s)",
		planned.Discovery.CandidateProcessDefinitionCount, planned.DeletePlan.AffectedProcessInstanceCount)
	if listeners := planned.Listeners; listeners != nil && listeners.InstanceCount > 0 {
		return fmt.Sprintf("%s across %d root(s) will be deleted. Completing CANCELING task listeners skips their handler logic. Cancellation can create more listener jobs after confirmation. Do you want to proceed?",
			impact, listeners.RootCount)
	}
	for _, notice := range planned.Notices {
		if notice.Code == "pending_cancellation_listeners" || notice.Code == "cancellation_listener_check_unavailable" {
			return impact + " will be deleted. " + notice.Message + " Cancellation can create more listener jobs after confirmation. Do you want to proceed?"
		}
	}
	return impact + " will be deleted. Do you want to proceed?"
}

// applyOpsPurgeAllProcessDefinitionsApproval carries the service's opaque scope,
// including a verified empty selection, into the approved invocation.
func applyOpsPurgeAllProcessDefinitionsApproval(request *ops.AllProcessDefinitionsPurgeRequest, planned ops.AllProcessDefinitionsPurgeResult) {
	if request.SkipListeners {
		request.ApprovedPlan = planned.ApprovedPlan
		return
	}
	request.DiscoveredCandidateProcessDefinitionKeys = append(typex.Keys{}, planned.Discovery.CandidateProcessDefinitionKeys...)
	request.DiscoveredScopeStatus = planned.Discovery.DiscoveryScopeStatus
}

// markOpsPurgeAllProcessDefinitionsListenersDeclined retains the reviewed counts
// while recording that consent was unavailable. The two projections stay independent.
func markOpsPurgeAllProcessDefinitionsListenersDeclined(result *ops.AllProcessDefinitionsPurgeResult) {
	if result.Listeners == nil {
		return
	}
	result.Listeners.Status = ops.WorkflowStepStatusSkipped
	if result.Report.Listeners != nil {
		result.Report.Listeners.Status = ops.WorkflowStepStatusSkipped
	}
}
