// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/grafvonb/c8volt/c8volt/ferrors"
	"github.com/grafvonb/c8volt/c8volt/incident"
	"github.com/grafvonb/c8volt/c8volt/process"
	"github.com/grafvonb/c8volt/c8volt/task"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

// TestMutationFailureGroups preserves first-seen grouping and overflow with bounded repeated failures.
func TestMutationFailureGroups(t *testing.T) {
	reasons := []string{"mutation failed", "confirmation failed", "not attempted", "unknown outcome", "confirmation not started", "unknown outcome"}
	require.Equal(t, "mutation failed: 1; confirmation failed: 1; not attempted: 1; other failures: 3", boundedMutationFailureGroups(reasons))
	require.Equal(t, "operation failed: 1", boundedMutationFailureGroups([]string{"", ""}))
	require.Equal(t, "confirmation not started", mutationFailureReason("confirmation_failed", true, "not_started"))
	require.Equal(t, "unknown outcome", mutationFailureReason(mutationPrivateBody, false, mutationPrivateBody))
	results := process.ProcessInstanceVariableUpdateResults{}
	for range 10000 {
		results.Items = append(results.Items, process.ProcessInstanceVariableUpdateResult{Key: "101", Status: process.ProcessInstanceVariableUpdateStatusMutationFailed, Error: mutationPrivateBody})
	}
	message := formatProcessInstanceVariableFailure(results, ferrors.ErrNotFound)
	require.Contains(t, message, "mutation failed: 10000")
	require.Less(t, len(message), 250)
	require.NotContains(t, message, "body-private")
}

// TestMutationFailureEvidence keeps unsafe strings byte-equivalent in machine payloads
// while allowing only known lifecycle labels in verbose human rendering.
func TestMutationFailureEvidence(t *testing.T) {
	resetProcessInstanceCommandGlobals()
	t.Cleanup(resetProcessInstanceCommandGlobals)
	operationErr := ferrors.WrapClass(ferrors.ErrConflict, errors.New(mutationPrivateBody))
	incidentResults := incident.ResolutionResults{Total: 2, Failed: 1, Submitted: 1, MutationSubmitted: true, Items: []incident.ResolutionResult{
		{IncidentKey: "101", Status: incident.ResolutionStatusSubmitted, MutationAccepted: true, MutationSubmitted: true},
		{IncidentKey: "102", Status: incident.ResolutionStatus(mutationPrivateBody), ConfirmationStatus: mutationPrivateBody, Error: mutationPrivateBody, Message: mutationPrivateBody},
	}}
	processResults := process.ProcessInstanceVariableUpdateResults{Items: []process.ProcessInstanceVariableUpdateResult{
		{Key: "101", Status: process.ProcessInstanceVariableUpdateStatusConfirmationFailed, MutationAccepted: true, Error: mutationPrivateBody},
		{Key: "102", Status: process.ProcessInstanceVariableUpdateStatus(mutationPrivateBody), ConfirmationStatus: mutationPrivateBody, Message: mutationPrivateBody, Error: mutationPrivateBody},
	}}
	taskResults := task.UserTaskVariableUpdateResults{Items: []task.UserTaskVariableUpdateResult{
		{Key: "101", Status: task.UserTaskVariableUpdateStatusConfirmationFailed, MutationAccepted: true, Error: mutationPrivateBody, Scopes: []task.ScopeVariableUpdateOutcome{{ScopeKey: "201", Status: task.ScopeVariableUpdateStatusSubmitted, Accepted: true}}},
		{Key: "102", Status: task.UserTaskVariableUpdateStatus(mutationPrivateBody), Message: mutationPrivateBody, Error: mutationPrivateBody, Scopes: []task.ScopeVariableUpdateOutcome{{ScopeKey: "202", Status: task.ScopeVariableUpdateStatus(mutationPrivateBody), Message: mutationPrivateBody, Error: mutationPrivateBody}}},
	}}
	tests := []struct {
		name    string
		payload any
		render  func(*cobra.Command) error
	}{
		{"incident", incidentResults, func(cmd *cobra.Command) error {
			return renderIncidentResolutionResults(cmd, incidentResults, operationErr)
		}},
		{"process", processResults, func(cmd *cobra.Command) error {
			return renderUpdateProcessInstanceVariableFailure(cmd, processResults, operationErr)
		}},
		{"task", taskResults, func(cmd *cobra.Command) error {
			return renderUpdateUserTaskVariableFailure(cmd, taskResults, operationErr)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmd := &cobra.Command{Use: tc.name}
			setContractSupport(cmd, ContractSupportFull)
			output := &bytes.Buffer{}
			cmd.SetOut(output)
			flagVerbose = true
			flagViewAsJson = false
			flagNoWait = true
			require.NoError(t, tc.render(cmd))
			require.NotContains(t, output.String(), "body-private")
			require.NotContains(t, output.String(), "POST")
			require.Contains(t, output.String(), "unknown")
			output.Reset()
			flagViewAsJson = true
			require.NoError(t, tc.render(cmd))
			envelope := decodeSingleProcessInstanceOutcomeEnvelope(t, output.String())
			require.Equal(t, "failed", envelope["outcome"])
			require.Equal(t, "conflict", envelope["class"])
			raw, err := json.Marshal(tc.payload)
			require.NoError(t, err)
			var expected map[string]any
			require.NoError(t, json.Unmarshal(raw, &expected))
			require.Equal(t, expected, envelope["payload"])
			require.Contains(t, output.String(), "body-private")
		})
	}
	require.NotContains(t, formatUserTaskVariableFailure(taskResults, operationErr), "scope")
	require.Contains(t, formatUserTaskVariableFailure(taskResults, operationErr), "mutation accepted: 1")
	require.True(t, strings.Contains(formatProcessInstanceVariableFailure(processResults, operationErr), "mutation accepted: 1"))
}
