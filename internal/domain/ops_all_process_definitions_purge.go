// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"time"

	"github.com/grafvonb/c8volt/typex"
)

// AllProcessDefinitionsPurgeOutcome is the final state of the all-process-definitions purge workflow.
type AllProcessDefinitionsPurgeOutcome string

const (
	AllProcessDefinitionsPurgeOutcomePlanned         AllProcessDefinitionsPurgeOutcome = "planned"
	AllProcessDefinitionsPurgeOutcomeDeleted         AllProcessDefinitionsPurgeOutcome = "deleted"
	AllProcessDefinitionsPurgeOutcomePartiallyFailed AllProcessDefinitionsPurgeOutcome = "partially_failed"
	AllProcessDefinitionsPurgeOutcomeFailed          AllProcessDefinitionsPurgeOutcome = "failed"
)

// AllProcessDefinitionsPurgeRequest captures one requested all-process-definitions purge run.
type AllProcessDefinitionsPurgeRequest struct {
	SkipListeners                            bool
	ApprovedPlan                             *AllProcessDefinitionsPurgeApproval `json:"-"`
	CommandName                              string
	DryRun                                   bool
	AutoConfirm                              bool
	Automation                               bool
	OutputMode                               string
	Selection                                ProcessDefinitionFilter
	BatchSize                                int32
	Limit                                    int32
	Workers                                  int
	FailFast                                 bool
	NoWorkerLimit                            bool
	NoWait                                   bool
	Force                                    bool
	ReportFile                               string
	ReportFormat                             string
	DiscoveredCandidateProcessDefinitionKeys typex.Keys
	DiscoveredScopeStatus                    DiscoveryScopeStatus
	StartedAt                                time.Time
	Progress                                 func(OpsProgressEvent)
}

// ProcessDefinitionDiscoveryResult captures immutable process-definition discovery output.
type ProcessDefinitionDiscoveryResult struct {
	DiscoveryScopeStatus
	Status                                  OpsWorkflowStepStatus
	Filters                                 ProcessDefinitionFilter
	CandidateProcessDefinitionKeys          typex.Keys
	CandidateProcessDefinitions             []ProcessDefinition
	DuplicateCandidateProcessDefinitionKeys typex.Keys
	CandidateProcessDefinitionCount         int
	LatestOnly                              bool
	Notices                                 []AllProcessDefinitionsPurgeWorkflowNotice
	Errors                                  []string
}

// AllProcessDefinitionsPurgeDeletePlan captures the validated delete plan for frozen candidates.
type AllProcessDefinitionsPurgeDeletePlan struct {
	Status                                  OpsWorkflowStepStatus
	CandidateProcessDefinitionKeys          typex.Keys
	Items                                   []DeleteProcessDefinitionPlanItem
	TenantEvidence                          TenantEvidence
	DuplicateCandidateProcessDefinitionKeys typex.Keys
	AffectedProcessInstanceCount            int64
	ActiveProcessInstanceCount              int64
	// SuspendedProcessInstanceCount is the separately observed suspended bucket.
	SuspendedProcessInstanceCount int64
	// SuspendedCountSupported requires complete supported observations across the plan.
	SuspendedCountSupported bool
	// UnfinishedProcessInstanceCount is authoritative cleanup evidence, independent of display buckets.
	UnfinishedProcessInstanceCount int64
	RequiresConfirmation           bool
	RequiresForce                  bool
	Errors                         []string
}

// AllProcessDefinitionsPurgeDeletionResult captures mutation submission and confirmation output.
type AllProcessDefinitionsPurgeDeletionResult struct {
	HistoryStarted                 bool
	HistoryStatus                  OpsWorkflowStepStatus
	Status                         OpsWorkflowStepStatus
	SubmittedProcessDefinitionKeys typex.Keys
	Items                          []ResourceDeleteResponse
	Submitted                      bool
	Confirmed                      bool
	NoWait                         bool
	Errors                         []string
}

// AllProcessDefinitionsPurgeReport is the stable audit model for output and report files.
type AllProcessDefinitionsPurgeReport struct {
	SkipListeners    bool
	Listeners        *PurgeListenerReport
	SchemaVersion    string
	CommandName      string
	StartedAt        time.Time
	FinishedAt       time.Time
	Duration         string
	DryRun           bool
	C8voltVersion    string
	CamundaVersion   string
	ProfileIdentity  string
	TenantID         string
	TenantContext    *TenantContext
	SelectionFilters ProcessDefinitionFilter
	Discovery        ProcessDefinitionDiscoveryResult
	DeletePlan       AllProcessDefinitionsPurgeDeletePlan
	Deletion         AllProcessDefinitionsPurgeDeletionResult
	AutoConfirm      bool
	Automation       bool
	NoWait           bool
	Force            bool
	FailFast         bool
	NoWorkerLimit    bool
	Errors           []string
	Notices          []AllProcessDefinitionsPurgeWorkflowNotice
	Outcome          AllProcessDefinitionsPurgeOutcome
}

// AllProcessDefinitionsPurgeResult carries the full workflow result across the service and facade boundary.
type AllProcessDefinitionsPurgeResult struct {
	ApprovedPlan *AllProcessDefinitionsPurgeApproval `json:"-"`
	Listeners    *PurgeListenerReport
	Request      AllProcessDefinitionsPurgeRequest
	Discovery    ProcessDefinitionDiscoveryResult
	DeletePlan   AllProcessDefinitionsPurgeDeletePlan
	Deletion     AllProcessDefinitionsPurgeDeletionResult
	Report       AllProcessDefinitionsPurgeReport
	Outcome      AllProcessDefinitionsPurgeOutcome
	Errors       []string
	Notices      []AllProcessDefinitionsPurgeWorkflowNotice
}

// AllProcessDefinitionsPurgeWorkflowNotice represents semantic workflow context for compact and structured output.
type AllProcessDefinitionsPurgeWorkflowNotice struct {
	Code     string
	Severity string
	Message  string
	Details  map[string]string
}
