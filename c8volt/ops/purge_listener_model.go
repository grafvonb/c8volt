// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"github.com/grafvonb/c8volt/c8volt/job"
	d "github.com/grafvonb/c8volt/internal/domain"
)

// AllProcessDefinitionsPurgeApproval carries the reviewed scope between calls in memory.
// It can be obtained only from a successfully prepared preview.
type AllProcessDefinitionsPurgeApproval struct {
	evidence *d.AllProcessDefinitionsPurgeApproval
}

// PurgeListenerReport provides the approved impact and recorded outcomes of the opt-in phase.
type PurgeListenerReport struct {
	Status                 WorkflowStepStatus     `json:"status"`
	Blocker                string                 `json:"blocker,omitempty"`
	RootCount              int                    `json:"rootCount"`
	InstanceCount          int                    `json:"instanceCount"`
	Rounds                 int                    `json:"rounds"`
	AttemptedCount         int                    `json:"attemptedCount"`
	AcceptedCount          int                    `json:"acceptedCount"`
	ObservedCompletedCount int                    `json:"observedCompletedCount"`
	RootOutcomes           []PurgeRootOutcome     `json:"rootOutcomes,omitempty"`
	Items                  []PurgeListenerOutcome `json:"items,omitempty"`
}

// PurgeRootOutcome records request and observation evidence for one approved root.
type PurgeRootOutcome struct {
	RootKey       string `json:"rootKey"`
	Request       string `json:"request"`
	StatusCode    int    `json:"statusCode,omitempty"`
	ObservedState string `json:"observedState,omitempty"`
	Resolution    string `json:"resolution"`
	Reason        string `json:"reason,omitempty"`
}

// PurgeListenerOutcome records separate submission and observation evidence for one job.
type PurgeListenerOutcome struct {
	JobKey             string                          `json:"jobKey"`
	ProcessInstanceKey string                          `json:"processInstanceKey"`
	Submission         job.CompletionSubmissionStatus  `json:"submission"`
	Observation        job.CompletionObservationStatus `json:"observation"`
	Reason             string                          `json:"reason,omitempty"`
}
