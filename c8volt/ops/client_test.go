// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	ferr "github.com/grafvonb/c8volt/c8volt/ferrors"
	"github.com/grafvonb/c8volt/c8volt/foptions"
	"github.com/grafvonb/c8volt/c8volt/incident"
	"github.com/grafvonb/c8volt/c8volt/process"
	"github.com/grafvonb/c8volt/c8volt/resource"
	"github.com/grafvonb/c8volt/config"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	jsvc "github.com/grafvonb/c8volt/internal/services/job"
	opsvc "github.com/grafvonb/c8volt/internal/services/ops"
	pdsvc "github.com/grafvonb/c8volt/internal/services/processdefinition"
	pisvc "github.com/grafvonb/c8volt/internal/services/processinstance"
	rsvc "github.com/grafvonb/c8volt/internal/services/resource"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/grafvonb/c8volt/typex"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientPurgeOrphanProcessInstancesMapsServiceBoundary(t *testing.T) {
	t.Parallel()

	started := time.Date(2026, 5, 11, 12, 30, 0, 0, time.UTC)
	hasIncident := true
	api := stubOpsService{
		purge: func(_ context.Context, request d.OrphanPurgeRequest, opts ...services.CallOption) (d.OrphanPurgeResult, error) {
			require.Equal(t, d.OrphanPurgeRequest{
				CommandName: "ops purge orphan-process-instances",
				DryRun:      true,
				AutoConfirm: true,
				Automation:  true,
				OutputMode:  "json",
				Selection: d.ProcessInstanceFilter{
					BpmnProcessId:     "invoice",
					ProcessVersion:    3,
					ProcessVersionTag: "stable",
					State:             d.StateActive,
					HasIncident:       &hasIncident,
				},
				BatchSize:    250,
				Limit:        10,
				Workers:      4,
				ReportFile:   "report.json",
				ReportFormat: "json",
				DiscoveredKeys: typex.Keys{
					"2251799813685249",
				},
				StartedAt: started,
			}, request)
			require.True(t, services.ApplyCallOptions(opts).Verbose)
			return d.OrphanPurgeResult{
				Request: request,
				Discovery: d.OrphanDiscoveryResult{
					Status: d.OpsWorkflowStepStatusPlanned,
					Keys:   []string{"2251799813685249"},
					Count:  1,
				},
				DeletionPlan: d.DeletionPlan{
					Status:        d.OpsWorkflowStepStatusPlanned,
					RequestedKeys: []string{"2251799813685249"},
					AffectedKeys:  []string{"2251799813685249", "2251799813685250"},
					RootKeys:      []string{"2251799813685248"},
					TenantEvidence: d.TenantEvidence{
						ResolvedTenantIDs: []string{"tenant-a"},
						TargetCount:       1,
						Targets:           []d.TenantEvidenceTarget{{Key: "2251799813685249", TenantID: "tenant-a"}},
					},
					RequiresConfirmation: true,
					DryRunPreview: d.DryRunPIKeyExpansion{
						Roots:     []string{"2251799813685248"},
						Collected: []string{"2251799813685249", "2251799813685250"},
						TenantEvidence: d.TenantEvidence{
							ResolvedTenantIDs: []string{"tenant-a"},
							TargetCount:       1,
							Targets:           []d.TenantEvidenceTarget{{Key: "2251799813685249", TenantID: "tenant-a"}},
						},
						Outcome: d.TraversalOutcomeComplete,
					},
				},
				Deletion: d.DeletionResult{
					Status:    d.OpsWorkflowStepStatusSubmitted,
					Submitted: true,
					Items: []d.Reporter{
						{Key: "2251799813685248", Ok: true, StatusCode: 202, Status: "accepted"},
					},
				},
				DeleteRequested: true,
				Outcome:         d.OrphanPurgeOutcomePlanned,
			}, nil
		},
	}

	got, err := New(api, slog.Default()).PurgeOrphanProcessInstances(context.Background(), OrphanPurgeRequest{
		CommandName: "ops purge orphan-process-instances",
		DryRun:      true,
		AutoConfirm: true,
		Automation:  true,
		OutputMode:  "json",
		Selection: process.ProcessInstanceFilter{
			BpmnProcessId:     "invoice",
			ProcessVersion:    3,
			ProcessVersionTag: "stable",
			State:             process.StateActive,
			HasIncident:       &hasIncident,
		},
		BatchSize:    250,
		Limit:        10,
		Workers:      4,
		ReportFile:   "report.json",
		ReportFormat: "json",
		DiscoveredKeys: typex.Keys{
			"2251799813685249",
		},
		StartedAt: started,
	}, foptions.WithVerbose())

	require.NoError(t, err)
	require.Equal(t, OrphanPurgeOutcomePlanned, got.Outcome)
	require.Equal(t, []string{"2251799813685249"}, []string(got.Discovery.Keys))
	require.Equal(t, []string{"2251799813685248"}, []string(got.DeletionPlan.RootKeys))
	require.Equal(t, process.TenantEvidence{
		ResolvedTenantIDs: []string{"tenant-a"},
		TargetCount:       1,
		Targets:           []process.TenantEvidenceTarget{{Key: "2251799813685249", TenantID: "tenant-a"}},
	}, got.DeletionPlan.TenantEvidence)
	require.Equal(t, got.DeletionPlan.TenantEvidence, got.DeletionPlan.DryRunPreview.TenantEvidence)
	require.Equal(t, process.TraversalOutcomeComplete, got.DeletionPlan.DryRunPreview.Outcome)
	require.True(t, got.DeleteRequested)
	require.Equal(t, WorkflowStepStatusSubmitted, got.Deletion.Status)
	require.Equal(t, []process.DeleteReport{{Key: "2251799813685248", Ok: true, StatusCode: 202, Status: "accepted"}}, got.Deletion.Items)
}

// TestClientExecuteSmokeTestMapsServiceBoundary verifies the new smoke-test facade remains a thin mapping layer.
func TestClientExecuteSmokeTestMapsServiceBoundary(t *testing.T) {
	t.Parallel()

	started := time.Date(2026, 5, 17, 9, 45, 0, 0, time.UTC)
	finished := started.Add(30 * time.Second)
	api := stubOpsService{
		smokeTest: func(_ context.Context, request d.SmokeTestRequest, opts ...services.CallOption) (d.SmokeTestResult, error) {
			require.Equal(t, d.SmokeTestRequest{
				CommandName:   "ops execute smoke-test",
				DryRun:        true,
				Count:         2,
				Workers:       3,
				FailFast:      true,
				NoWorkerLimit: true,
				NoCleanup:     true,
				AutoConfirm:   true,
				Automation:    true,
				NoWait:        true,
				OutputMode:    "json",
				ReportFile:    "smoke-test.json",
				ReportFormat:  "json",
				StartedAt:     started,
			}, request)
			cfg := services.ApplyCallOptions(opts)
			require.True(t, cfg.NoWait)
			require.True(t, cfg.FailFast)
			require.True(t, cfg.NoWorkerLimit)
			return d.SmokeTestResult{
				Request: request,
				Plan: d.SmokeTestPlan{
					Status:           d.OpsWorkflowStepStatusPlanned,
					CamundaVersion:   "8.9",
					CleanupRequested: false,
					Fixture: d.EmbeddedSmokeTestFixture{
						CamundaVersion: "8.9",
						File:           "embedded/processdefinitions/C89_MultipleSubProcessesParent.bpmn",
						BpmnProcessID:  "C89_MultipleSubProcessesParent",
						Available:      true,
					},
					PlannedSteps: []d.WorkflowStepResult{{Name: "deploy", Status: d.OpsWorkflowStepStatusPlanned, Message: "deploy fixture"}},
				},
				Fixture: d.EmbeddedSmokeTestFixture{
					CamundaVersion: "8.9",
					File:           "embedded/processdefinitions/C89_MultipleSubProcessesParent.bpmn",
					BpmnProcessID:  "C89_MultipleSubProcessesParent",
					Available:      true,
				},
				Deployment: d.SmokeTestDeploymentResult{
					Status:                   d.OpsWorkflowStepStatusSubmitted,
					FixtureFile:              "embedded/processdefinitions/C89_MultipleSubProcessesParent.bpmn",
					BpmnProcessID:            "C89_MultipleSubProcessesParent",
					ProcessDefinitionKey:     "pd-1",
					ProcessDefinitionVersion: 7,
					TenantID:                 "tenant-a",
					ProcessDefinitions: []d.SmokeTestDeployedDefinition{
						{ProcessDefinitionKey: "pd-child", BpmnProcessID: "C88_SimpleUserTask", TenantID: "tenant-a"},
						{ProcessDefinitionKey: "pd-88", BpmnProcessID: "C88_MultipleSubProcessesParent", ProcessDefinitionVersion: 4, TenantID: "tenant-a"},
					},
					DefinitionScopeComplete: true,
				},
				Run: d.SmokeTestRunResult{
					Status:              d.OpsWorkflowStepStatusConfirmed,
					RequestedCount:      2,
					CreatedCount:        2,
					ProcessInstanceKeys: typex.Keys{"pi-1", "pi-2"},
					Items: []d.SmokeTestRunItem{
						{ProcessInstanceKey: "pi-1", Status: d.OpsWorkflowStepStatusConfirmed},
						{ProcessInstanceKey: "pi-2", Status: d.OpsWorkflowStepStatusConfirmed},
					},
				},
				Walk: d.SmokeTestWalkResult{
					Status: d.OpsWorkflowStepStatusConfirmed,
					Items: []d.SmokeTestWalkItem{{
						ProcessInstanceKey: "pi-1",
						Status:             d.OpsWorkflowStepStatusConfirmed,
						Summary: d.SmokeTestTraversalSummary{
							ProcessInstanceKey:     "pi-1",
							RootProcessInstanceKey: "root-1",
							FamilyKeys:             typex.Keys{"root-1", "pi-1"},
							MissingAncestors:       []d.MissingAncestor{{Key: "missing", StartKey: "pi-1"}},
							Outcome:                d.TraversalOutcomePartial,
						},
					}},
				},
				Cleanup: d.SmokeTestCleanupResult{
					NoCleanup:                    true,
					RetainedProcessInstanceKeys:  typex.Keys{"pi-1", "pi-2"},
					RetainedProcessDefinitionKey: "pd-1",
					RetainedBpmnProcessID:        "C89_MultipleSubProcessesParent",
					RetainedTenantID:             "tenant-a",
					ProcessInstanceCleanup: d.SmokeTestProcessInstanceCleanupResult{
						Status:        d.OpsWorkflowStepStatusSkipped,
						SubmittedKeys: typex.Keys{"pi-1", "pi-2"},
						Items:         []d.Reporter{{Key: "pi-1", Ok: true, StatusCode: 202, Status: "accepted"}},
						NoWait:        true,
					},
					ProcessDefinitionEligibility: d.SmokeTestCleanupEligibility{
						Status:   d.OpsWorkflowStepStatusSkipped,
						Eligible: true,
					},
					ProcessDefinitionCleanup: d.SmokeTestProcessDefinitionCleanupResult{
						Status:                        d.OpsWorkflowStepStatusSkipped,
						SubmittedProcessDefinitionKey: "pd-1",
						Items: []d.ResourceDeleteResponse{{
							Key:        "pd-1",
							Ok:         true,
							StatusCode: 202,
							Status:     "accepted",
						}},
						NoWait: true,
					},
					DefinitionResults: []d.SmokeTestDefinitionCleanupItem{
						{
							Definition:  d.SmokeTestDeployedDefinition{ProcessDefinitionKey: "pd-child", BpmnProcessID: "C89_SimpleUserTask"},
							Disposition: d.SmokeTestDefinitionCleanupDispositionRetained,
							Reason:      "cleanup disabled (--no-cleanup)",
						},
						{
							Definition:  d.SmokeTestDeployedDefinition{ProcessDefinitionKey: "pd-1", BpmnProcessID: "C89_MultipleSubProcessesParent"},
							Disposition: d.SmokeTestDefinitionCleanupDispositionSubmitted,
						},
					},
					DefinitionSummary: &d.SmokeTestDefinitionCleanupSummary{Status: d.OpsWorkflowStepStatusSkipped, Total: 2, Submitted: 1, Retained: 1},
				},
				Report: d.SmokeTestAuditReport{
					SchemaVersion:    "ops.smoke-test.v1",
					CommandName:      "ops execute smoke-test",
					StartedAt:        started,
					FinishedAt:       finished,
					Duration:         "30s",
					DryRun:           true,
					CamundaVersion:   "8.9",
					ProfileIdentity:  "profile-a",
					TenantID:         "tenant-a",
					CleanupRequested: false,
					NoCleanup:        true,
					NoWait:           true,
					Outcome:          d.SmokeTestOutcomePassedCleanupSkipped,
				},
				Outcome: d.SmokeTestOutcomePassedCleanupSkipped,
			}, nil
		},
	}

	got, err := New(api, slog.Default()).ExecuteSmokeTest(context.Background(), SmokeTestRequest{
		CommandName:   "ops execute smoke-test",
		DryRun:        true,
		Count:         2,
		Workers:       3,
		FailFast:      true,
		NoWorkerLimit: true,
		NoCleanup:     true,
		AutoConfirm:   true,
		Automation:    true,
		NoWait:        true,
		OutputMode:    "json",
		ReportFile:    "smoke-test.json",
		ReportFormat:  "json",
		StartedAt:     started,
	}, foptions.WithNoWait(), foptions.WithFailFast(), foptions.WithNoWorkerLimit())

	require.NoError(t, err)
	require.Equal(t, SmokeTestOutcomePassedCleanupSkipped, got.Outcome)
	require.Equal(t, "C89_MultipleSubProcessesParent", got.Fixture.BpmnProcessID)
	require.Equal(t, []string{"pi-1", "pi-2"}, []string(got.Run.ProcessInstanceKeys))
	require.Equal(t, WorkflowStepStatusConfirmed, got.Walk.Items[0].Status)
	require.Equal(t, process.TraversalOutcomePartial, got.Walk.Items[0].Summary.Outcome)
	require.Equal(t, []process.MissingAncestor{{Key: "missing", StartKey: "pi-1"}}, got.Walk.Items[0].Summary.MissingAncestors)
	require.Equal(t, []process.DeleteReport{{Key: "pi-1", Ok: true, StatusCode: 202, Status: "accepted"}}, got.Cleanup.ProcessInstanceCleanup.Items)
	require.Equal(t, []resource.DeleteReport{{Key: "pd-1", Ok: true, StatusCode: 202, Status: "accepted"}}, got.Cleanup.ProcessDefinitionCleanup.Items)
	require.Equal(t, []string{"pi-1", "pi-2"}, []string(got.Cleanup.RetainedProcessInstanceKeys))
	require.Equal(t, "pd-1", got.Cleanup.RetainedProcessDefinitionKey)
	require.Equal(t, "C89_MultipleSubProcessesParent", got.Cleanup.RetainedBpmnProcessID)
	require.Equal(t, "tenant-a", got.Cleanup.RetainedTenantID)
	require.Equal(t, SmokeTestDefinitionCleanupDispositionRetained, got.Cleanup.DefinitionResults[0].Disposition)
	require.Equal(t, "cleanup disabled (--no-cleanup)", got.Cleanup.DefinitionResults[0].Reason)
	require.Equal(t, &SmokeTestDefinitionCleanupSummary{Status: WorkflowStepStatusSkipped, Total: 2, Submitted: 1, Retained: 1}, got.Cleanup.DefinitionSummary)
	require.Equal(t, "profile-a", got.Report.ProfileIdentity)
	require.True(t, got.Report.NoCleanup)
}

// TestClientExecuteSmokeTestMapsProgressOption verifies smoke-test callers can install structured progress through facade options.
func TestClientExecuteSmokeTestMapsProgressOption(t *testing.T) {
	t.Parallel()

	var gotEvent foptions.ProgressEvent
	api := stubOpsService{
		smokeTest: func(_ context.Context, _ d.SmokeTestRequest, opts ...services.CallOption) (d.SmokeTestResult, error) {
			progress := services.ApplyCallOptions(opts).Progress
			require.NotNil(t, progress)
			progress(d.OpsProgressEvent{
				Kind: d.OpsProgressEventKindFrozenScope,
				FrozenScope: &d.OpsFrozenScopeProgress{
					Phase:        "starting process instances",
					CoreResource: "process instance(s)",
					Done:         1,
					Total:        2,
				},
			})
			return d.SmokeTestResult{Request: d.SmokeTestRequest{CommandName: "ops execute smoke-test", Count: 2}}, nil
		},
	}

	_, err := New(api, slog.Default()).ExecuteSmokeTest(context.Background(), SmokeTestRequest{CommandName: "ops execute smoke-test", Count: 2}, foptions.WithProgress(func(event foptions.ProgressEvent) {
		gotEvent = event
	}))

	require.NoError(t, err)
	require.Equal(t, foptions.ProgressEventKindFrozenScope, gotEvent.Kind)
	require.Equal(t, &foptions.FrozenScopeProgress{Phase: "starting process instances", CoreResource: "process instance(s)", Done: 1, Total: 2}, gotEvent.FrozenScope)
}

// TestClientExecuteSmokeTestMapsProgressTenantContext verifies preflight
// callbacks expose the common tenant context through the public facade.
func TestClientExecuteSmokeTestMapsProgressTenantContext(t *testing.T) {
	t.Parallel()

	domainCtx := d.TenantContext{
		Mode:              d.TenantContextModeCreation,
		Filter:            d.TenantContextFilterNotApplicable,
		TargetTenantID:    "<default>",
		ResolvedTenantIDs: []string{"<default>"},
	}
	var gotEvent foptions.ProgressEvent
	api := stubOpsService{
		smokeTest: func(_ context.Context, _ d.SmokeTestRequest, opts ...services.CallOption) (d.SmokeTestResult, error) {
			progress := services.ApplyCallOptions(opts).Progress
			require.NotNil(t, progress)
			progress(d.OpsProgressEvent{
				Kind: d.OpsProgressEventKindPreflight,
				Preflight: &d.OpsPreflightScope{
					Phase:         "preflight",
					TenantContext: &domainCtx,
				},
			})
			return d.SmokeTestResult{Request: d.SmokeTestRequest{CommandName: "ops execute smoke-test", Count: 1}}, nil
		},
	}

	_, err := New(api, slog.Default()).ExecuteSmokeTest(context.Background(), SmokeTestRequest{CommandName: "ops execute smoke-test", Count: 1}, foptions.WithProgress(func(event foptions.ProgressEvent) {
		gotEvent = event
	}))
	require.NoError(t, err)
	domainCtx.ResolvedTenantIDs[0] = "changed"

	require.Equal(t, foptions.ProgressEventKindPreflight, gotEvent.Kind)
	require.NotNil(t, gotEvent.Preflight.TenantContext)
	require.Equal(t, foptions.TenantContextModeCreation, gotEvent.Preflight.TenantContext.Mode)
	require.Equal(t, foptions.TenantContextFilterNotApplicable, gotEvent.Preflight.TenantContext.Filter)
	require.Equal(t, "<default>", gotEvent.Preflight.TenantContext.TargetTenantID)
	require.Equal(t, []string{"<default>"}, gotEvent.Preflight.TenantContext.ResolvedTenantIDs)
}

// TestClientAnalyseSlowProcessInstancesMapsListenerServiceBoundary verifies the slow-analysis facade stays thin.
func TestClientAnalyseSlowProcessInstancesMapsListenerServiceBoundary(t *testing.T) {
	t.Parallel()
	creation := time.Date(2026, 9, 16, 13, 7, 16, 359000000, time.FixedZone("UTC+2", 2*60*60))
	end := time.Date(2026, 9, 16, 13, 7, 16, 842000000, time.FixedZone("UTC+2", 2*60*60))
	deadline := time.Date(2026, 9, 16, 13, 8, 0, 0, time.FixedZone("UTC+2", 2*60*60))

	captured := time.Date(2026, 7, 18, 10, 30, 0, 0, time.UTC)
	rootDurationLonger := 10 * time.Minute
	durationAfter := 5 * time.Second
	progressTotal := int64(800)
	progressPages := int64(8)
	remaining := 3 * time.Minute
	var progressEvents []ProgressEvent
	api := stubOpsService{
		slowProcessAnalysis: func(_ context.Context, request d.SlowProcessAnalysisRequest, opts ...services.CallOption) (d.SlowProcessAnalysisResult, error) {
			require.NotNil(t, request.Progress)
			requestForCompare := request
			requestForCompare.Progress = nil
			require.Equal(t, d.SlowProcessAnalysisRequest{
				CommandName:   "ops analyse slow-process-instances",
				SelectionMode: d.SlowProcessAnalysisSelectionModeExplicitKeys,
				InputKeys:     typex.Keys{"2251799813685249"},
				ProcessDefinitionSelector: d.SlowProcessAnalysisProcessDefinitionSelector{
					BpmnProcessID:        "OrderProcess",
					ProcessDefinitionKey: "2251799813687001",
				},
				ProcessInstanceFilters: d.SlowProcessAnalysisProcessInstanceSearchFilters{
					State:           d.StateCompleted,
					StartDateAfter:  "2026-07-18",
					StartDateBefore: "2026-07-19",
					EndDateAfter:    "2026-07-18T10:00:00Z",
					EndDateBefore:   "2026-07-18T11:00:00Z",
					NoIncidentsOnly: true,
				},
				DetailFilters: d.SlowProcessAnalysisDetailFilters{
					ElementID:     "ReserveStock",
					Type:          "SERVICE_TASK",
					ElementState:  "COMPLETED",
					DurationAfter: durationAfter,
				},
				RootDurationLonger: rootDurationLonger,
				BatchSize:          250,
				Limit:              10,
				CapturedNow:        captured,
				OutputMode:         "json",
				WithListeners:      true,
			}, requestForCompare)
			require.True(t, services.ApplyCallOptions(opts).Verbose)
			request.Progress(d.OpsProgressEvent{
				Kind: d.OpsProgressEventKindPreflight,
				Preflight: &d.OpsPreflightScope{
					Phase:           "preflight",
					Command:         request.CommandName,
					CoreResource:    "process_instance",
					SelectorSummary: "OrderProcess",
					Total:           &progressTotal,
					TotalKind:       d.OpsTotalCertaintyLowerBound,
					PageSize:        250,
					PageCount:       &progressPages,
					PageCountKind:   d.OpsPageCountKindEstimated,
					ConsequenceSummary: d.OpsConsequenceSummary{
						ResourceSummary: "at least 800 process instances",
						WorkSummary:     "discover all matches and load runtime element timelines",
						RiskSummary:     "read-only, expensive",
					},
				},
			})
			return d.SlowProcessAnalysisResult{
				Request: request,
				DiscoveredScopeStatus: d.DiscoveryScopeStatus{
					Complete:         false,
					Limited:          true,
					Limit:            10,
					BatchSize:        250,
					Pages:            2,
					CandidatesSeen:   12,
					CandidatesFrozen: 10,
				},
				PreflightScope: &d.OpsPreflightScope{
					Phase:           "preflight",
					Command:         request.CommandName,
					CoreResource:    "process_instance",
					SelectorSummary: "OrderProcess",
					Total:           &progressTotal,
					TotalKind:       d.OpsTotalCertaintyLowerBound,
					PageSize:        250,
					PageCount:       &progressPages,
					PageCountKind:   d.OpsPageCountKindEstimated,
				},
				FrozenScopeProgress: &d.OpsFrozenScopeProgress{
					Phase:        "loading runtime elements",
					CoreResource: "process instance(s)",
					Done:         48,
					Total:        800,
					Elapsed:      2 * time.Minute,
					ETA:          &remaining,
				},
				CapturedAt: captured,
				Items: []d.SlowProcessAnalysisProcessInstance{{
					Key:                    "2251799813685249",
					TenantID:               "tenant-a",
					BpmnProcessID:          "OrderProcess",
					ProcessDefinitionKey:   "2251799813687001",
					ProcessVersion:         7,
					State:                  d.StateCompleted,
					StartDate:              "2026-07-18T10:00:00Z",
					EndDate:                "2026-07-18T10:10:00Z",
					RootProcessInstanceKey: "2251799813685249",
					Duration:               "10m0s",
					DurationMillis:         600000,
					DurationAvailable:      true,
					RelativePercentile:     95,
					ComparisonSampleCount:  12,
					Timeline: []d.SlowProcessAnalysisTimelineEntry{{
						Kind:                  d.SlowProcessAnalysisTimelineEntryKindElement,
						ElementInstanceKey:    "2251799813685250",
						ElementID:             "ReserveStock",
						Type:                  "SERVICE_TASK",
						State:                 "COMPLETED",
						Duration:              "5s",
						DurationMillis:        5000,
						DurationAvailable:     true,
						ProcessDurationShare:  1,
						ComparisonSampleCount: 3,
						Listeners: &[]d.RuntimeListenerJob{{
							JobKey:             "2251799813689101",
							Kind:               d.JobKindTaskListener,
							ListenerEventType:  "COMPLETING",
							Type:               "audit-user-task",
							State:              "CREATED",
							Retries:            3,
							CreationTime:       &creation,
							EndTime:            &end,
							Deadline:           &deadline,
							ProcessInstanceKey: "2251799813685249",
							ElementInstanceKey: "2251799813685250",
						}},
					}},
				}},
				Count:    1,
				Warnings: []string{"sample warning"},
			}, nil
		},
	}

	got, err := New(api, slog.Default()).AnalyseSlowProcessInstances(context.Background(), SlowProcessAnalysisRequest{
		CommandName:   "ops analyse slow-process-instances",
		SelectionMode: SlowProcessAnalysisSelectionModeExplicitKeys,
		InputKeys:     typex.Keys{"2251799813685249"},
		ProcessDefinitionSelector: SlowProcessAnalysisProcessDefinitionSelector{
			BpmnProcessID:        "OrderProcess",
			ProcessDefinitionKey: "2251799813687001",
		},
		ProcessInstanceFilters: SlowProcessAnalysisProcessInstanceSearchFilters{
			State:           process.StateCompleted,
			StartDateAfter:  "2026-07-18",
			StartDateBefore: "2026-07-19",
			EndDateAfter:    "2026-07-18T10:00:00Z",
			EndDateBefore:   "2026-07-18T11:00:00Z",
			NoIncidentsOnly: true,
		},
		DetailFilters: SlowProcessAnalysisDetailFilters{
			ElementID:     "ReserveStock",
			Type:          "SERVICE_TASK",
			ElementState:  "COMPLETED",
			DurationAfter: durationAfter,
		},
		RootDurationLonger: rootDurationLonger,
		BatchSize:          250,
		Limit:              10,
		CapturedNow:        captured,
		OutputMode:         "json",
		WithListeners:      true,
		Progress: func(event ProgressEvent) {
			progressEvents = append(progressEvents, event)
		},
	}, foptions.WithVerbose())

	require.NoError(t, err)
	require.Len(t, progressEvents, 1)
	require.Equal(t, ProgressEventKindPreflight, progressEvents[0].Kind)
	require.Equal(t, TotalCertaintyLowerBound, progressEvents[0].Preflight.TotalKind)
	require.Equal(t, captured, got.CapturedAt)
	require.Equal(t, 1, got.Count)
	require.Equal(t, []string{"sample warning"}, got.Warnings)
	require.Equal(t, DiscoveryScopeStatus{
		Complete:         false,
		Limited:          true,
		Limit:            10,
		BatchSize:        250,
		Pages:            2,
		CandidatesSeen:   12,
		CandidatesFrozen: 10,
	}, got.DiscoveredScopeStatus)
	require.Equal(t, TotalCertaintyLowerBound, got.PreflightScope.TotalKind)
	require.Equal(t, PageCountKindEstimated, got.PreflightScope.PageCountKind)
	require.Equal(t, "loading runtime elements", got.FrozenScopeProgress.Phase)
	require.Equal(t, &remaining, got.FrozenScopeProgress.ETA)
	require.Equal(t, process.StateCompleted, got.Items[0].State)
	require.Equal(t, SlowProcessAnalysisTimelineEntryKindElement, got.Items[0].Timeline[0].Kind)
	require.Equal(t, 1, got.Items[0].Timeline[0].ProcessDurationShare)
	require.True(t, got.Request.WithListeners)
	require.NotNil(t, got.Items[0].Timeline[0].Listeners)
	require.Equal(t, []RuntimeListenerJob{{
		JobKey:             "2251799813689101",
		Kind:               d.JobKindTaskListener,
		ListenerEventType:  "COMPLETING",
		Type:               "audit-user-task",
		State:              "CREATED",
		Retries:            3,
		CreationTime:       &creation,
		EndTime:            &end,
		Deadline:           &deadline,
		ProcessInstanceKey: "2251799813685249",
		ElementInstanceKey: "2251799813685250",
	}}, *got.Items[0].Timeline[0].Listeners)
}

// TestRuntimeListenerJobJSONPreservesTimestampsAndCollectionStates verifies
// exact public names, optional omission, retained deadlines, and nil-versus-empty arrays.
func TestRuntimeListenerJobJSONPreservesTimestampsAndCollectionStates(t *testing.T) {
	creation := time.Date(2026, 9, 16, 13, 7, 16, 359000000, time.FixedZone("UTC+5:30", 5*60*60+30*60))
	end := time.Date(2026, 9, 16, 13, 7, 16, 842000000, time.FixedZone("UTC+5:30", 5*60*60+30*60))
	deadline := time.Date(2026, 9, 16, 13, 8, 0, 0, time.FixedZone("UTC+5:30", 5*60*60+30*60))
	listeners := []RuntimeListenerJob{{JobKey: "job-1", State: "COMPLETED", CreationTime: &creation, EndTime: &end, Deadline: &deadline}}
	empty := []RuntimeListenerJob{}

	for _, tc := range []struct {
		name          string
		value         SlowProcessAnalysisTimelineEntry
		wantListeners bool
		wantLen       int
	}{
		{name: "unrequested", value: SlowProcessAnalysisTimelineEntry{}},
		{name: "requested empty", value: SlowProcessAnalysisTimelineEntry{Listeners: &empty}, wantListeners: true},
		{name: "populated", value: SlowProcessAnalysisTimelineEntry{Listeners: &listeners}, wantListeners: true, wantLen: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.value)
			require.NoError(t, err)
			var got map[string]any
			require.NoError(t, json.Unmarshal(raw, &got))
			rawListeners, present := got["listeners"]
			require.Equal(t, tc.wantListeners, present)
			if !present {
				return
			}
			gotListeners := rawListeners.([]any)
			require.Len(t, gotListeners, tc.wantLen)
			if tc.wantLen == 0 {
				return
			}
			listener := gotListeners[0].(map[string]any)
			require.Equal(t, creation.Format(time.RFC3339Nano), listener["creationTime"])
			require.Equal(t, end.Format(time.RFC3339Nano), listener["endTime"])
			require.Equal(t, deadline.Format(time.RFC3339Nano), listener["deadline"])
		})
	}
	for _, tc := range []struct {
		name          string
		creation, end *time.Time
	}{
		{name: "both", creation: &creation, end: &end},
		{name: "creation only", creation: &creation},
		{name: "end only", end: &end},
		{name: "neither"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listener := fromDomainRuntimeListenerJob(d.RuntimeListenerJob{
				JobKey: "job-optional", State: "CANCELED",
				CreationTime: tc.creation, EndTime: tc.end, Deadline: &deadline,
			})
			raw, err := json.Marshal(listener)
			require.NoError(t, err)
			var got map[string]any
			require.NoError(t, json.Unmarshal(raw, &got))
			for field, want := range map[string]*time.Time{"creationTime": tc.creation, "endTime": tc.end} {
				if want == nil {
					require.NotContains(t, got, field)
				} else {
					require.Equal(t, want.Format(time.RFC3339Nano), got[field])
				}
			}
			require.Equal(t, deadline.Format(time.RFC3339Nano), got["deadline"])
		})
	}
}

// TestClientAnalyseSlowProcessInstancesCopiesKeysAndMapsErrors verifies public slices and domain errors stay boundary-safe.
func TestClientAnalyseSlowProcessInstancesCopiesKeysAndMapsErrors(t *testing.T) {
	t.Parallel()

	inputKeys := typex.Keys{"2251799813685249"}
	api := stubOpsService{
		slowProcessAnalysis: func(_ context.Context, request d.SlowProcessAnalysisRequest, _ ...services.CallOption) (d.SlowProcessAnalysisResult, error) {
			inputKeys[0] = "2251799813685250"
			require.Equal(t, typex.Keys{"2251799813685249"}, request.InputKeys)
			request.InputKeys[0] = "2251799813685251"
			return d.SlowProcessAnalysisResult{
				Request: request,
				Items: []d.SlowProcessAnalysisProcessInstance{{
					Key:               "2251799813685249",
					DurationAvailable: true,
					Timeline: []d.SlowProcessAnalysisTimelineEntry{{
						Kind: d.SlowProcessAnalysisTimelineEntryKindElement,
					}},
				}},
				Count: 1,
			}, fmt.Errorf("%w: blocked", d.ErrForbidden)
		},
	}

	got, err := New(api, slog.Default()).AnalyseSlowProcessInstances(context.Background(), SlowProcessAnalysisRequest{
		SelectionMode: SlowProcessAnalysisSelectionModeExplicitKeys,
		InputKeys:     inputKeys,
	})

	require.Error(t, err)
	require.Contains(t, err.Error(), "blocked")
	require.Equal(t, typex.Keys{"2251799813685251"}, got.Request.InputKeys)
	require.Equal(t, "2251799813685249", got.Items[0].Key)
	require.Equal(t, SlowProcessAnalysisTimelineEntryKindElement, got.Items[0].Timeline[0].Kind)
}

// TestClientExecuteSmokeTestMapsDeploymentResult verifies deployment collections cross the facade unchanged.
func TestClientExecuteSmokeTestMapsDeploymentResult(t *testing.T) {
	t.Parallel()

	api := stubOpsService{
		smokeTest: func(_ context.Context, request d.SmokeTestRequest, _ ...services.CallOption) (d.SmokeTestResult, error) {
			return d.SmokeTestResult{
				Request: request,
				Deployment: d.SmokeTestDeploymentResult{
					Status:                   d.OpsWorkflowStepStatusConfirmed,
					FixtureFile:              "embedded/processdefinitions/C88_MultipleSubProcessesParent.bpmn",
					BpmnProcessID:            "C88_MultipleSubProcessesParent",
					ProcessDefinitionKey:     "pd-88",
					ProcessDefinitionVersion: 4,
					TenantID:                 "tenant-a",
					ProcessDefinitions: []d.SmokeTestDeployedDefinition{
						{ProcessDefinitionKey: "pd-child", BpmnProcessID: "C88_SimpleUserTask", TenantID: "tenant-a"},
						{ProcessDefinitionKey: "pd-88", BpmnProcessID: "C88_MultipleSubProcessesParent", ProcessDefinitionVersion: 4, TenantID: "tenant-a"},
					},
					DefinitionScopeComplete: true,
				},
				Outcome: d.SmokeTestOutcomePassedCleanupSkipped,
			}, nil
		},
	}

	got, err := New(api, slog.Default()).ExecuteSmokeTest(context.Background(), SmokeTestRequest{
		CommandName: "ops execute smoke-test",
		Count:       1,
	})

	require.NoError(t, err)
	require.Equal(t, WorkflowStepStatusConfirmed, got.Deployment.Status)
	require.Equal(t, "embedded/processdefinitions/C88_MultipleSubProcessesParent.bpmn", got.Deployment.FixtureFile)
	require.Equal(t, "C88_MultipleSubProcessesParent", got.Deployment.BpmnProcessID)
	require.Equal(t, "pd-88", got.Deployment.ProcessDefinitionKey)
	require.Equal(t, int32(4), got.Deployment.ProcessDefinitionVersion)
	require.Equal(t, "tenant-a", got.Deployment.TenantID)
	require.True(t, got.Deployment.DefinitionScopeComplete)
	require.Equal(t, []SmokeTestDeployedDefinition{
		{ProcessDefinitionKey: "pd-child", BpmnProcessID: "C88_SimpleUserTask", TenantID: "tenant-a"},
		{ProcessDefinitionKey: "pd-88", BpmnProcessID: "C88_MultipleSubProcessesParent", ProcessDefinitionVersion: 4, TenantID: "tenant-a"},
	}, got.Deployment.ProcessDefinitions)
}

// TestClientExecuteSmokeTestMapsPartialCleanupEvidenceWithError verifies fault details survive facade conversion alongside the normalized error.
func TestClientExecuteSmokeTestMapsPartialCleanupEvidenceWithError(t *testing.T) {
	t.Parallel()

	api := stubOpsService{smokeTest: func(_ context.Context, request d.SmokeTestRequest, _ ...services.CallOption) (d.SmokeTestResult, error) {
		return d.SmokeTestResult{
			Request: request,
			Cleanup: d.SmokeTestCleanupResult{
				DefinitionResults: []d.SmokeTestDefinitionCleanupItem{
					{
						Definition:  d.SmokeTestDeployedDefinition{ProcessDefinitionKey: "pd-child", BpmnProcessID: "C89_SimpleUserTask"},
						Disposition: d.SmokeTestDefinitionCleanupDispositionFailed,
						Reason:      "confirmation unavailable",
						Cleanup: d.SmokeTestProcessDefinitionCleanupResult{
							Status: d.OpsWorkflowStepStatusFailed, Submitted: true, Errors: []string{"confirmation unavailable"},
						},
					},
					{
						Definition:  d.SmokeTestDeployedDefinition{ProcessDefinitionKey: "pd-main", BpmnProcessID: "C89_MultipleSubProcessesParent"},
						Disposition: d.SmokeTestDefinitionCleanupDispositionConfirmed,
					},
				},
				DefinitionSummary: &d.SmokeTestDefinitionCleanupSummary{Status: d.OpsWorkflowStepStatusFailed, Total: 2, Confirmed: 1, Failed: 1},
			},
			Outcome: d.SmokeTestOutcomePartiallyFailed,
		}, fmt.Errorf("%w: cleanup incomplete", d.ErrConflict)
	}}

	got, err := New(api, slog.Default()).ExecuteSmokeTest(context.Background(), SmokeTestRequest{CommandName: "ops execute smoke-test", Count: 1})

	require.Error(t, err)
	require.Contains(t, err.Error(), "cleanup incomplete")
	require.Equal(t, SmokeTestOutcomePartiallyFailed, got.Outcome)
	require.Equal(t, SmokeTestDefinitionCleanupDispositionFailed, got.Cleanup.DefinitionResults[0].Disposition)
	require.Equal(t, "confirmation unavailable", got.Cleanup.DefinitionResults[0].Reason)
	require.True(t, got.Cleanup.DefinitionResults[0].Cleanup.Submitted)
	require.Equal(t, &SmokeTestDefinitionCleanupSummary{Status: WorkflowStepStatusFailed, Total: 2, Confirmed: 1, Failed: 1}, got.Cleanup.DefinitionSummary)
}

func TestClientExecuteRetentionPolicyMapsServiceBoundary(t *testing.T) {
	t.Parallel()

	started := time.Date(2026, 5, 14, 9, 30, 0, 0, time.UTC)
	hasIncident := false
	api := stubOpsService{
		retention: func(_ context.Context, request d.RetentionPolicyRequest, opts ...services.CallOption) (d.RetentionPolicyResult, error) {
			require.Equal(t, d.RetentionPolicyRequest{
				CommandName:            "ops execute retention-policy",
				RetentionDays:          90,
				DerivedEndDateBoundary: "2026-02-13T00:00:00Z",
				DryRun:                 true,
				AutoConfirm:            true,
				Automation:             true,
				OutputMode:             "json",
				Selection: d.ProcessInstanceFilter{
					BpmnProcessId:        "invoice",
					ProcessDefinitionKey: "2251799813685250",
					ProcessVersion:       3,
					ProcessVersionTag:    "stable",
					State:                d.StateCompleted,
					HasIncident:          &hasIncident,
				},
				BatchSize:     250,
				Limit:         10,
				Workers:       4,
				NoWait:        true,
				NoStateCheck:  true,
				Force:         true,
				FailFast:      true,
				NoWorkerLimit: true,
				ReportFile:    "retention-report.json",
				ReportFormat:  "json",
				StartedAt:     started,
			}, request)
			cfg := services.ApplyCallOptions(opts)
			require.True(t, cfg.Verbose)
			require.True(t, cfg.NoWait)
			require.True(t, cfg.Force)
			require.True(t, cfg.FailFast)
			return d.RetentionPolicyResult{
				Request: request,
				Discovery: d.RetentionDiscoveryResult{
					Status:                 d.OpsWorkflowStepStatusPlanned,
					RetentionDays:          90,
					DerivedEndDateBoundary: "2026-02-13T00:00:00Z",
					Filters: d.ProcessInstanceFilter{
						EndDateBefore: "2026-02-13T00:00:00Z",
					},
					SeedKeys: []string{"2251799813685249"},
					Count:    1,
				},
				DeletePlan: d.RetentionDeletePlan{
					Status:               d.OpsWorkflowStepStatusPlanned,
					SeedKeys:             []string{"2251799813685249"},
					ResolvedRootKeys:     []string{"2251799813685248"},
					AffectedKeys:         []string{"2251799813685248", "2251799813685249"},
					RequiresConfirmation: true,
				},
				Deletion: d.RetentionDeletionResult{
					Status:            d.OpsWorkflowStepStatusSubmitted,
					SubmittedRootKeys: []string{"2251799813685248"},
					Submitted:         true,
					NoWait:            true,
					Items: []d.Reporter{
						{Key: "2251799813685248", Ok: true, StatusCode: 202, Status: "accepted"},
					},
				},
				Outcome: d.RetentionPolicyOutcomePlanned,
			}, nil
		},
	}

	got, err := New(api, slog.Default()).ExecuteRetentionPolicy(context.Background(), RetentionPolicyRequest{
		CommandName:            "ops execute retention-policy",
		RetentionDays:          90,
		DerivedEndDateBoundary: "2026-02-13T00:00:00Z",
		DryRun:                 true,
		AutoConfirm:            true,
		Automation:             true,
		OutputMode:             "json",
		Selection: process.ProcessInstanceFilter{
			BpmnProcessId:        "invoice",
			ProcessDefinitionKey: "2251799813685250",
			ProcessVersion:       3,
			ProcessVersionTag:    "stable",
			State:                process.StateCompleted,
			HasIncident:          &hasIncident,
		},
		BatchSize:     250,
		Limit:         10,
		Workers:       4,
		NoWait:        true,
		NoStateCheck:  true,
		Force:         true,
		FailFast:      true,
		NoWorkerLimit: true,
		ReportFile:    "retention-report.json",
		ReportFormat:  "json",
		StartedAt:     started,
	}, foptions.WithVerbose(), foptions.WithNoWait(), foptions.WithForce(), foptions.WithFailFast())

	require.NoError(t, err)
	require.Equal(t, RetentionPolicyOutcomePlanned, got.Outcome)
	require.Equal(t, []string{"2251799813685249"}, []string(got.Discovery.SeedKeys))
	require.Equal(t, "2026-02-13T00:00:00Z", got.Discovery.DerivedEndDateBoundary)
	require.Equal(t, process.ProcessInstanceFilter{EndDateBefore: "2026-02-13T00:00:00Z"}, got.Discovery.Filters)
	require.Equal(t, []string{"2251799813685248"}, []string(got.DeletePlan.ResolvedRootKeys))
	require.Equal(t, WorkflowStepStatusSubmitted, got.Deletion.Status)
	require.True(t, got.Deletion.NoWait)
	require.Equal(t, []process.DeleteReport{{Key: "2251799813685248", Ok: true, StatusCode: 202, Status: "accepted"}}, got.Deletion.Items)
}

func TestClientExecuteRetentionPolicyNormalizesValidationErrors(t *testing.T) {
	t.Parallel()

	api := stubOpsService{
		retention: func(_ context.Context, request d.RetentionPolicyRequest, _ ...services.CallOption) (d.RetentionPolicyResult, error) {
			err := errors.New("unexpected")
			err = errors.Join(d.ErrValidation, err)
			return d.RetentionPolicyResult{Request: request, Outcome: d.RetentionPolicyOutcomeFailed}, err
		},
	}

	_, err := New(api, slog.Default()).ExecuteRetentionPolicy(context.Background(), RetentionPolicyRequest{RetentionDays: -1})

	require.ErrorIs(t, err, ferr.ErrInvalidInput)
}

func TestClientPurgeProcessInstancesWithIncidentsMapsServiceBoundary(t *testing.T) {
	t.Parallel()

	started := time.Date(2026, 5, 16, 8, 45, 0, 0, time.UTC)
	api := stubOpsService{
		incidentPurge: func(_ context.Context, request d.IncidentPurgeRequest, opts ...services.CallOption) (d.IncidentPurgeResult, error) {
			require.Equal(t, d.IncidentPurgeRequest{
				CommandName:   "ops purge process-instances-with-incidents",
				DryRun:        true,
				AutoConfirm:   true,
				Automation:    true,
				OutputMode:    "json",
				Selection:     d.IncidentFilter{State: "ACTIVE", ErrorType: "JOB_NO_RETRIES", ProcessInstanceKey: "pi-a"},
				BatchSize:     50,
				Limit:         5,
				Workers:       3,
				FailFast:      true,
				NoWorkerLimit: true,
				NoWait:        true,
				Force:         true,
				ReportFile:    "incident-purge.json",
				ReportFormat:  "json",
				DiscoveredCandidateProcessInstanceKeys: typex.Keys{
					"pi-a",
				},
				StartedAt: started,
			}, request)
			cfg := services.ApplyCallOptions(opts)
			require.True(t, cfg.Verbose)
			require.True(t, cfg.NoWait)
			require.True(t, cfg.Force)
			require.True(t, cfg.FailFast)
			return d.IncidentPurgeResult{
				Request: request,
				Discovery: d.IncidentDiscoveryResult{
					Status:                                d.OpsWorkflowStepStatusPlanned,
					Filters:                               request.Selection,
					CandidateIncidents:                    []d.ProcessInstanceIncidentDetail{{IncidentKey: "inc-a", ProcessInstanceKey: "pi-a"}, {IncidentKey: "inc-b", ProcessInstanceKey: "pi-a"}, {IncidentKey: "inc-c"}},
					IncidentKeys:                          typex.Keys{"inc-a", "inc-b", "inc-c"},
					CandidateProcessInstanceKeys:          typex.Keys{"pi-a"},
					DuplicateCandidateProcessInstanceKeys: typex.Keys{"pi-a"},
					SkippedIncidents:                      []d.IncidentPurgeSkippedIncident{{Incident: d.ProcessInstanceIncidentDetail{IncidentKey: "inc-c"}, Reason: "missing process-instance key"}},
					IncidentCount:                         3,
					CandidateProcessInstanceCount:         1,
					Notices:                               []d.IncidentPurgeWorkflowNotice{{Code: "candidate_duplicates", Severity: "info", Message: "duplicates found", Details: map[string]string{"processInstanceKey": "pi-a"}}},
				},
				DeletePlan: d.IncidentPurgeDeletePlan{
					Status:                       d.OpsWorkflowStepStatusPlanned,
					CandidateProcessInstanceKeys: typex.Keys{"pi-a"},
					ResolvedRootKeys:             typex.Keys{"root-a"},
					AffectedKeys:                 typex.Keys{"root-a", "pi-a"},
					DuplicateResolvedRootKeys:    typex.Keys{"root-a"},
					RequiresConfirmation:         true,
				},
				Deletion: d.IncidentPurgeDeletionResult{
					Status:            d.OpsWorkflowStepStatusSubmitted,
					SubmittedRootKeys: typex.Keys{"root-a"},
					Submitted:         true,
					NoWait:            true,
					Items: []d.Reporter{
						{Key: "root-a", Ok: true, StatusCode: 202, Status: "accepted"},
					},
				},
				Outcome: d.IncidentPurgeOutcomePlanned,
			}, nil
		},
	}

	got, err := New(api, slog.Default()).PurgeProcessInstancesWithIncidents(context.Background(), IncidentPurgeRequest{
		CommandName:   "ops purge process-instances-with-incidents",
		DryRun:        true,
		AutoConfirm:   true,
		Automation:    true,
		OutputMode:    "json",
		Selection:     incident.Filter{State: "ACTIVE", ErrorType: "JOB_NO_RETRIES", ProcessInstanceKey: "pi-a"},
		BatchSize:     50,
		Limit:         5,
		Workers:       3,
		FailFast:      true,
		NoWorkerLimit: true,
		NoWait:        true,
		Force:         true,
		ReportFile:    "incident-purge.json",
		ReportFormat:  "json",
		DiscoveredCandidateProcessInstanceKeys: typex.Keys{
			"pi-a",
		},
		StartedAt: started,
	}, foptions.WithVerbose(), foptions.WithNoWait(), foptions.WithForce(), foptions.WithFailFast())

	require.NoError(t, err)
	require.Equal(t, IncidentPurgeOutcomePlanned, got.Outcome)
	require.Equal(t, []string{"inc-a", "inc-b", "inc-c"}, []string(got.Discovery.IncidentKeys))
	require.Equal(t, []string{"pi-a"}, []string(got.Discovery.CandidateProcessInstanceKeys))
	require.Equal(t, []string{"pi-a"}, []string(got.Discovery.DuplicateCandidateProcessInstanceKeys))
	require.Len(t, got.Discovery.SkippedIncidents, 1)
	require.Equal(t, "inc-c", got.Discovery.SkippedIncidents[0].Incident.IncidentKey)
	require.Equal(t, "missing process-instance key", got.Discovery.SkippedIncidents[0].Reason)
	require.Equal(t, "candidate_duplicates", got.Discovery.Notices[0].Code)
	require.Equal(t, "pi-a", got.Discovery.Notices[0].Details["processInstanceKey"])
	require.Equal(t, []string{"root-a"}, []string(got.DeletePlan.ResolvedRootKeys))
	require.Equal(t, []string{"root-a"}, []string(got.DeletePlan.DuplicateResolvedRootKeys))
	require.Equal(t, WorkflowStepStatusSubmitted, got.Deletion.Status)
	require.True(t, got.Deletion.NoWait)
	require.Equal(t, []process.DeleteReport{{Key: "root-a", Ok: true, StatusCode: 202, Status: "accepted"}}, got.Deletion.Items)
}

// TestClientPurgeAllProcessDefinitionsMapsServiceBoundary verifies APD purge
// remains a thin facade conversion while forwarding stage progress callbacks.
func TestClientPurgeAllProcessDefinitionsMapsServiceBoundary(t *testing.T) {
	t.Parallel()

	started := time.Date(2026, 5, 16, 18, 0, 0, 0, time.UTC)
	finished := started.Add(time.Second)
	var progressEvents []ProgressEvent
	api := stubOpsService{
		allProcessDefinitionsPurge: func(_ context.Context, request d.AllProcessDefinitionsPurgeRequest, opts ...services.CallOption) (d.AllProcessDefinitionsPurgeResult, error) {
			require.NotNil(t, request.Progress)
			requestForCompare := request
			requestForCompare.Progress = nil
			require.Equal(t, d.AllProcessDefinitionsPurgeRequest{
				CommandName:   "ops purge all-process-definitions",
				DryRun:        true,
				AutoConfirm:   true,
				Automation:    true,
				OutputMode:    "json",
				Selection:     d.ProcessDefinitionFilter{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 3, ProcessVersionTag: "stable", IsLatestVersion: true},
				BatchSize:     25,
				Limit:         5,
				Workers:       3,
				FailFast:      true,
				NoWorkerLimit: true,
				NoWait:        true,
				Force:         true,
				ReportFile:    "all-pds.json",
				ReportFormat:  "json",
				DiscoveredCandidateProcessDefinitionKeys: typex.Keys{
					"pd-a",
				},
				DiscoveredScopeStatus: d.DiscoveryScopeStatus{Limited: true, Limit: 5, BatchSize: 25, Pages: 1, CandidatesSeen: 6, CandidatesFrozen: 5},
				StartedAt:             started,
			}, requestForCompare)
			cfg := services.ApplyCallOptions(opts)
			require.True(t, cfg.Verbose)
			require.True(t, cfg.NoWait)
			require.True(t, cfg.Force)
			require.True(t, cfg.FailFast)
			require.Nil(t, cfg.Progress)

			stageTotal := 2
			plannedAffected := 7
			request.Progress(d.OpsProgressEvent{
				Kind: d.OpsProgressEventKindStage,
				Stage: &d.OpsStageProgress{
					Phase:                "cancel",
					CoreResource:         "process-instance tree(s)",
					Total:                &stageTotal,
					PlannedAffectedCount: &plannedAffected,
				},
			})
			stageTotal = 99
			plannedAffected = 100

			discovery := d.ProcessDefinitionDiscoveryResult{
				Status:                         d.OpsWorkflowStepStatusPlanned,
				DiscoveryScopeStatus:           d.DiscoveryScopeStatus{Limited: true, Limit: 5, BatchSize: 25, Pages: 1, CandidatesSeen: 6, CandidatesFrozen: 5},
				Filters:                        request.Selection,
				CandidateProcessDefinitionKeys: typex.Keys{"pd-a"},
				CandidateProcessDefinitions: []d.ProcessDefinition{{
					Key:               "pd-a",
					BpmnProcessId:     "invoice",
					Name:              "Invoice",
					TenantId:          "tenant-a",
					ProcessVersion:    3,
					ProcessVersionTag: "stable",
					Statistics:        &d.ProcessDefinitionStatistics{Active: 2, Suspended: 3, SuspendedCountSupported: true, Unfinished: new(int64(5)), Completed: 5, IncidentCountSupported: true},
				}},
				DuplicateCandidateProcessDefinitionKeys: typex.Keys{"pd-a"},
				CandidateProcessDefinitionCount:         1,
				LatestOnly:                              true,
				Notices:                                 []d.AllProcessDefinitionsPurgeWorkflowNotice{{Code: "candidate_duplicates", Severity: "info", Message: "duplicates found", Details: map[string]string{"processDefinitionKey": "pd-a"}}},
			}
			deletePlan := d.AllProcessDefinitionsPurgeDeletePlan{
				Status:                         d.OpsWorkflowStepStatusPlanned,
				CandidateProcessDefinitionKeys: typex.Keys{"pd-a"},
				Items: []d.DeleteProcessDefinitionPlanItem{{
					Key:                        "pd-a",
					ActiveProcessInstanceCount: 2,
					ActiveProcessInstanceKeys:  []string{"pi-a", "pi-b"},
					CancellationPlan: d.DryRunPIKeyExpansion{
						Roots:     typex.Keys{"pi-a"},
						Collected: typex.Keys{"pi-a", "pi-b"},
						Outcome:   d.TraversalOutcomeComplete,
					},
				}},
				TenantEvidence: d.TenantEvidence{
					ResolvedTenantIDs: []string{"tenant-a"},
					TargetCount:       2,
					Targets: []d.TenantEvidenceTarget{
						{Key: "pi-a", TenantID: "tenant-a"},
						{Key: "pi-b", TenantID: "tenant-a"},
					},
				},
				DuplicateCandidateProcessDefinitionKeys: typex.Keys{"pd-a"},
				AffectedProcessInstanceCount:            2,
				ActiveProcessInstanceCount:              2,
				SuspendedProcessInstanceCount:           3,
				SuspendedCountSupported:                 true,
				UnfinishedProcessInstanceCount:          5,
				RequiresConfirmation:                    true,
				RequiresForce:                           true,
			}
			deletion := d.AllProcessDefinitionsPurgeDeletionResult{
				Status:                         d.OpsWorkflowStepStatusSubmitted,
				SubmittedProcessDefinitionKeys: typex.Keys{"pd-a"},
				Submitted:                      true,
				NoWait:                         true,
				Items: []d.ResourceDeleteResponse{{
					Ok:                true,
					StatusCode:        202,
					Status:            "accepted",
					BatchOperationKey: "batch-a",
					BatchState:        "ACTIVE",
					DeleteHistory:     true,
				}},
			}
			notices := []d.AllProcessDefinitionsPurgeWorkflowNotice{{Code: "candidate_duplicates", Severity: "info", Message: "duplicates found", Details: map[string]string{"processDefinitionKey": "pd-a"}}}
			return d.AllProcessDefinitionsPurgeResult{
				Request:    request,
				Discovery:  discovery,
				DeletePlan: deletePlan,
				Deletion:   deletion,
				Report: d.AllProcessDefinitionsPurgeReport{
					SchemaVersion:    "ops.all-process-definitions-purge.v1",
					CommandName:      "ops purge all-process-definitions",
					StartedAt:        started,
					FinishedAt:       finished,
					Duration:         "1s",
					DryRun:           true,
					C8voltVersion:    "dev",
					CamundaVersion:   "8.9",
					ProfileIdentity:  "profile-a",
					TenantID:         "tenant-a",
					SelectionFilters: request.Selection,
					Discovery:        discovery,
					DeletePlan:       deletePlan,
					Deletion:         deletion,
					AutoConfirm:      true,
					Automation:       true,
					NoWait:           true,
					Force:            true,
					FailFast:         true,
					NoWorkerLimit:    true,
					Notices:          notices,
					Outcome:          d.AllProcessDefinitionsPurgeOutcomePlanned,
				},
				Outcome: d.AllProcessDefinitionsPurgeOutcomePlanned,
				Notices: notices,
			}, nil
		},
	}

	got, err := New(api, slog.Default()).PurgeAllProcessDefinitions(context.Background(), AllProcessDefinitionsPurgeRequest{
		CommandName:   "ops purge all-process-definitions",
		DryRun:        true,
		AutoConfirm:   true,
		Automation:    true,
		OutputMode:    "json",
		Selection:     ProcessDefinitionSelection{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 3, ProcessVersionTag: "stable", LatestOnly: true},
		BatchSize:     25,
		Limit:         5,
		Workers:       3,
		FailFast:      true,
		NoWorkerLimit: true,
		NoWait:        true,
		Force:         true,
		ReportFile:    "all-pds.json",
		ReportFormat:  "json",
		DiscoveredCandidateProcessDefinitionKeys: typex.Keys{
			"pd-a",
		},
		DiscoveredScopeStatus: DiscoveryScopeStatus{Limited: true, Limit: 5, BatchSize: 25, Pages: 1, CandidatesSeen: 6, CandidatesFrozen: 5},
		StartedAt:             started,
		Progress: func(event ProgressEvent) {
			progressEvents = append(progressEvents, event)
		},
	}, foptions.WithVerbose(), foptions.WithNoWait(), foptions.WithForce(), foptions.WithFailFast())

	require.NoError(t, err)
	require.Len(t, progressEvents, 1)
	require.Equal(t, ProgressEventKindStage, progressEvents[0].Kind)
	require.NotNil(t, progressEvents[0].Stage)
	require.Equal(t, "cancel", progressEvents[0].Stage.Phase)
	require.Equal(t, "process-instance tree(s)", progressEvents[0].Stage.CoreResource)
	require.NotNil(t, progressEvents[0].Stage.Total)
	require.Equal(t, 2, *progressEvents[0].Stage.Total)
	require.NotNil(t, progressEvents[0].Stage.PlannedAffectedCount)
	require.Equal(t, 7, *progressEvents[0].Stage.PlannedAffectedCount)
	require.Equal(t, AllProcessDefinitionsPurgeOutcomePlanned, got.Outcome)
	require.NotNil(t, got.Request.Progress)
	require.Equal(t, []string{"pd-a"}, []string(got.Request.DiscoveredCandidateProcessDefinitionKeys))
	require.True(t, got.Request.Force)
	require.True(t, got.Request.NoWait)
	require.True(t, got.Request.FailFast)
	require.True(t, got.Request.NoWorkerLimit)
	require.Equal(t, []string{"pd-a"}, []string(got.Discovery.CandidateProcessDefinitionKeys))
	require.True(t, got.Discovery.Limited)
	require.EqualValues(t, 25, got.Discovery.BatchSize)
	require.Equal(t, []string{"pd-a"}, []string(got.Discovery.DuplicateCandidateProcessDefinitionKeys))
	require.True(t, got.Discovery.LatestOnly)
	require.Equal(t, "invoice", got.Discovery.CandidateProcessDefinitions[0].BpmnProcessId)
	require.EqualValues(t, 2, got.Discovery.CandidateProcessDefinitions[0].Statistics.Active)
	require.EqualValues(t, 3, got.Discovery.CandidateProcessDefinitions[0].Statistics.Suspended)
	require.True(t, got.Discovery.CandidateProcessDefinitions[0].Statistics.SuspendedCountSupported)
	require.Equal(t, got.Discovery.CandidateProcessDefinitions[0].Statistics, got.Report.Discovery.CandidateProcessDefinitions[0].Statistics)
	require.Equal(t, "candidate_duplicates", got.Discovery.Notices[0].Code)
	require.Equal(t, "pd-a", got.Discovery.Notices[0].Details["processDefinitionKey"])
	require.Equal(t, []string{"pd-a"}, []string(got.DeletePlan.CandidateProcessDefinitionKeys))
	require.EqualValues(t, 2, got.DeletePlan.ActiveProcessInstanceCount)
	require.EqualValues(t, 3, got.DeletePlan.SuspendedProcessInstanceCount)
	require.True(t, got.DeletePlan.SuspendedCountSupported)
	require.EqualValues(t, 5, got.DeletePlan.UnfinishedProcessInstanceCount)
	require.Equal(t, got.DeletePlan, got.Report.DeletePlan)
	require.Equal(t, process.TenantEvidence{
		ResolvedTenantIDs: []string{"tenant-a"},
		TargetCount:       2,
		Targets: []process.TenantEvidenceTarget{
			{Key: "pi-a", TenantID: "tenant-a"},
			{Key: "pi-b", TenantID: "tenant-a"},
		},
	}, got.DeletePlan.TenantEvidence)
	require.True(t, got.DeletePlan.RequiresForce)
	require.Equal(t, []string{"pi-a"}, []string(got.DeletePlan.Items[0].CancellationPlan.Roots))
	require.Equal(t, WorkflowStepStatusSubmitted, got.Deletion.Status)
	require.True(t, got.Deletion.NoWait)
	require.Equal(t, "batch-a", got.Deletion.Items[0].BatchOperationKey)
	require.Equal(t, "ops.all-process-definitions-purge.v1", got.Report.SchemaVersion)
	require.Equal(t, "tenant-a", got.Report.TenantID)
	require.Equal(t, got.DeletePlan.TenantEvidence, got.Report.DeletePlan.TenantEvidence)
	require.True(t, got.Report.DryRun)
	require.True(t, got.Report.Force)
	require.True(t, got.Report.NoWait)
	require.True(t, got.Report.FailFast)
	require.True(t, got.Report.NoWorkerLimit)
	require.Equal(t, AllProcessDefinitionsPurgeOutcomePlanned, got.Report.Outcome)
	require.Equal(t, "candidate_duplicates", got.Notices[0].Code)
}

// TestClientPurgeAllProcessDefinitionsLeavesNilCallbacksUnset verifies nil
// APD progress callbacks remain nil across request fields and facade options.
func TestClientPurgeAllProcessDefinitionsLeavesNilCallbacksUnset(t *testing.T) {
	t.Parallel()

	api := stubOpsService{
		allProcessDefinitionsPurge: func(_ context.Context, request d.AllProcessDefinitionsPurgeRequest, opts ...services.CallOption) (d.AllProcessDefinitionsPurgeResult, error) {
			require.Nil(t, request.Progress)
			require.Nil(t, services.ApplyCallOptions(opts).Progress)
			return d.AllProcessDefinitionsPurgeResult{
				Request: request,
				Outcome: d.AllProcessDefinitionsPurgeOutcomePlanned,
			}, nil
		},
	}

	got, err := New(api, slog.Default()).PurgeAllProcessDefinitions(
		context.Background(),
		AllProcessDefinitionsPurgeRequest{},
		foptions.WithProgress(nil),
	)

	require.NoError(t, err)
	require.Nil(t, got.Request.Progress)
	require.Equal(t, AllProcessDefinitionsPurgeOutcomePlanned, got.Outcome)
}

// TestClientPurgeAllProcessDefinitionsMapsTenantScopeProgress verifies a
// callback consumer cannot mutate the service-owned delete-plan evidence.
func TestClientPurgeAllProcessDefinitionsMapsTenantScopeProgress(t *testing.T) {
	t.Parallel()

	serviceEvidence := d.TenantEvidence{
		ResolvedTenantIDs:  []string{"tenant-a", "tenant-b"},
		UnknownTargetCount: 1,
		TargetCount:        3,
		Targets: []d.TenantEvidenceTarget{
			{Key: "pi-a", TenantID: "tenant-a"},
			{Key: "pi-b", TenantID: "tenant-b"},
			{Key: "pi-c"},
		},
	}
	api := stubOpsService{
		allProcessDefinitionsPurge: func(_ context.Context, request d.AllProcessDefinitionsPurgeRequest, _ ...services.CallOption) (d.AllProcessDefinitionsPurgeResult, error) {
			require.NotNil(t, request.Progress)
			request.Progress(d.OpsProgressEvent{
				Kind: d.OpsProgressEventKindTenantScope,
				TenantScope: &d.OpsTenantScopeProgress{
					Evidence: serviceEvidence,
				},
			})
			require.Equal(t, []string{"tenant-a", "tenant-b"}, serviceEvidence.ResolvedTenantIDs)
			require.Equal(t, "pi-a", serviceEvidence.Targets[0].Key)
			return d.AllProcessDefinitionsPurgeResult{Outcome: d.AllProcessDefinitionsPurgeOutcomePlanned}, nil
		},
	}

	var got ProgressEvent
	_, err := New(api, slog.Default()).PurgeAllProcessDefinitions(context.Background(), AllProcessDefinitionsPurgeRequest{
		Progress: func(event ProgressEvent) {
			got = event
			event.TenantScope.Evidence.ResolvedTenantIDs[0] = "changed"
			event.TenantScope.Evidence.Targets[0].Key = "changed"
		},
	})

	require.NoError(t, err)
	require.Equal(t, ProgressEventKindTenantScope, got.Kind)
	require.NotNil(t, got.TenantScope)
	require.Nil(t, got.Preflight)
	require.Nil(t, got.Page)
	require.Nil(t, got.FrozenScope)
	require.Nil(t, got.ETA)
	require.Nil(t, got.Stage)
	require.Nil(t, got.Completion)
}

// TestTenantScopeProgressConversionsPreservePresence verifies absent payloads
// remain nil while a present payload with empty evidence remains nonnil.
func TestTenantScopeProgressConversionsPreservePresence(t *testing.T) {
	t.Parallel()

	publicAbsent := fromDomainProgressEvent(d.OpsProgressEvent{Kind: d.OpsProgressEventKindTenantScope})
	require.Equal(t, ProgressEventKindTenantScope, publicAbsent.Kind)
	require.Nil(t, publicAbsent.TenantScope)

	publicEmpty := fromDomainProgressEvent(d.OpsProgressEvent{
		Kind:        d.OpsProgressEventKindTenantScope,
		TenantScope: &d.OpsTenantScopeProgress{},
	})
	require.NotNil(t, publicEmpty.TenantScope)
	require.Empty(t, publicEmpty.TenantScope.Evidence.ResolvedTenantIDs)
	require.Empty(t, publicEmpty.TenantScope.Evidence.Targets)

	domainAbsent := toDomainProgressEvent(ProgressEvent{Kind: ProgressEventKindTenantScope})
	require.Equal(t, d.OpsProgressEventKindTenantScope, domainAbsent.Kind)
	require.Nil(t, domainAbsent.TenantScope)

	domainEmpty := toDomainProgressEvent(ProgressEvent{
		Kind:        ProgressEventKindTenantScope,
		TenantScope: &TenantScopeProgress{},
	})
	require.NotNil(t, domainEmpty.TenantScope)
	require.Empty(t, domainEmpty.TenantScope.Evidence.ResolvedTenantIDs)
	require.Empty(t, domainEmpty.TenantScope.Evidence.Targets)
}

// TestTenantScopeProgressConversionCopiesPublicEvidence verifies public slices
// and target entries do not alias the mapped internal callback payload.
func TestTenantScopeProgressConversionCopiesPublicEvidence(t *testing.T) {
	t.Parallel()

	publicEvent := ProgressEvent{
		Kind: ProgressEventKindTenantScope,
		TenantScope: &TenantScopeProgress{Evidence: process.TenantEvidence{
			ResolvedTenantIDs:  []string{"tenant-a"},
			UnknownTargetCount: 1,
			TargetCount:        2,
			Targets: []process.TenantEvidenceTarget{
				{Key: "pi-a", TenantID: "tenant-a"},
				{Key: "pi-b"},
			},
		}},
	}

	domainEvent := toDomainProgressEvent(publicEvent)
	publicEvent.TenantScope.Evidence.ResolvedTenantIDs[0] = "changed"
	publicEvent.TenantScope.Evidence.Targets[0].Key = "changed"

	require.Equal(t, d.OpsProgressEventKindTenantScope, domainEvent.Kind)
	require.NotNil(t, domainEvent.TenantScope)
	require.Equal(t, []string{"tenant-a"}, domainEvent.TenantScope.Evidence.ResolvedTenantIDs)
	require.Equal(t, []d.TenantEvidenceTarget{
		{Key: "pi-a", TenantID: "tenant-a"},
		{Key: "pi-b"},
	}, domainEvent.TenantScope.Evidence.Targets)
}

// TestClientPurgeAllProcessDefinitionsNormalizesValidationErrors verifies APD
// partial results return with facade-normalized domain errors.
func TestClientPurgeAllProcessDefinitionsNormalizesValidationErrors(t *testing.T) {
	t.Parallel()

	api := stubOpsService{
		allProcessDefinitionsPurge: func(_ context.Context, request d.AllProcessDefinitionsPurgeRequest, _ ...services.CallOption) (d.AllProcessDefinitionsPurgeResult, error) {
			return d.AllProcessDefinitionsPurgeResult{
				Request: request,
				Outcome: d.AllProcessDefinitionsPurgeOutcomeFailed,
				Errors:  []string{"invalid selection"},
			}, fmt.Errorf("%w: invalid selection", d.ErrValidation)
		},
	}

	got, err := New(api, slog.Default()).PurgeAllProcessDefinitions(context.Background(), AllProcessDefinitionsPurgeRequest{Selection: ProcessDefinitionSelection{Key: "bad"}})

	require.ErrorIs(t, err, ferr.ErrInvalidInput)
	require.Equal(t, AllProcessDefinitionsPurgeOutcomeFailed, got.Outcome)
	require.Equal(t, []string{"invalid selection"}, got.Errors)
}

// TestClientPurgeAllProcessDefinitionsMapsDiscoveryFields protects public discovery output conversion.
func TestClientPurgeAllProcessDefinitionsMapsDiscoveryFields(t *testing.T) {
	t.Parallel()

	api := stubOpsService{
		allProcessDefinitionsPurge: func(_ context.Context, request d.AllProcessDefinitionsPurgeRequest, _ ...services.CallOption) (d.AllProcessDefinitionsPurgeResult, error) {
			discovery := d.ProcessDefinitionDiscoveryResult{
				Status:                         d.OpsWorkflowStepStatusPlanned,
				Filters:                        request.Selection,
				CandidateProcessDefinitionKeys: typex.Keys{"pd-a", "pd-b"},
				CandidateProcessDefinitions: []d.ProcessDefinition{
					{Key: "pd-a", BpmnProcessId: "invoice", ProcessVersion: 2},
					{Key: "pd-b", BpmnProcessId: "payment", ProcessVersion: 1, ProcessVersionTag: "stable"},
				},
				DuplicateCandidateProcessDefinitionKeys: typex.Keys{"pd-a"},
				CandidateProcessDefinitionCount:         2,
				LatestOnly:                              true,
				Notices:                                 []d.AllProcessDefinitionsPurgeWorkflowNotice{{Code: "latest_only_scope", Severity: "info", Message: "latest scope", Details: map[string]string{"scope": "latest"}}},
			}
			return d.AllProcessDefinitionsPurgeResult{
				Request:   request,
				Discovery: discovery,
				Report:    d.AllProcessDefinitionsPurgeReport{Discovery: discovery},
				Outcome:   d.AllProcessDefinitionsPurgeOutcomePlanned,
				Notices:   discovery.Notices,
			}, nil
		},
	}

	got, err := New(api, slog.Default()).PurgeAllProcessDefinitions(context.Background(), AllProcessDefinitionsPurgeRequest{
		Selection: ProcessDefinitionSelection{BpmnProcessId: "invoice", LatestOnly: true},
	})

	require.NoError(t, err)
	require.Equal(t, []string{"pd-a", "pd-b"}, []string(got.Discovery.CandidateProcessDefinitionKeys))
	require.Equal(t, []string{"pd-a"}, []string(got.Discovery.DuplicateCandidateProcessDefinitionKeys))
	require.Len(t, got.Discovery.CandidateProcessDefinitions, 2)
	require.Equal(t, "payment", got.Discovery.CandidateProcessDefinitions[1].BpmnProcessId)
	require.Equal(t, "stable", got.Discovery.CandidateProcessDefinitions[1].ProcessVersionTag)
	require.True(t, got.Discovery.LatestOnly)
	require.Equal(t, "latest_only_scope", got.Discovery.Notices[0].Code)
	require.Equal(t, "latest", got.Discovery.Notices[0].Details["scope"])
	require.Equal(t, got.Discovery, got.Report.Discovery)
	require.Equal(t, "latest_only_scope", got.Notices[0].Code)
}

// TestClientRepairIncidentsMapsServiceBoundary verifies repair requests remain thin facade conversions.
func TestClientRepairIncidentsMapsServiceBoundary(t *testing.T) {
	t.Parallel()

	started := time.Date(2026, 5, 17, 14, 0, 0, 0, time.UTC)
	retries := int32(1)
	api := stubOpsService{
		repairIncidents: func(_ context.Context, request d.OpsRepairRequest, opts ...services.CallOption) (d.OpsRepairResult, error) {
			require.Equal(t, d.OpsRepairRequest{
				CommandName:         "ops repair incident",
				Target:              d.OpsRepairTargetIncident,
				DiscoveryMode:       d.OpsRepairDiscoveryModeKeyed,
				InputKeys:           typex.Keys{"inc-1", "inc-2"},
				IncidentSelection:   d.IncidentFilter{State: "ACTIVE", ErrorType: "JOB_NO_RETRIES"},
				BatchSize:           50,
				Limit:               2,
				Workers:             3,
				FailFast:            true,
				NoWorkerLimit:       true,
				DryRun:              true,
				AutoConfirm:         true,
				Automation:          true,
				NoWait:              true,
				OutputMode:          "json",
				Variables:           map[string]any{"approved": true},
				VariablesFile:       "vars.json",
				RequestedRetries:    &retries,
				RequestedJobTimeout: 5 * time.Minute,
				ReportFile:          "repair.json",
				ReportFormat:        "json",
				StartedAt:           started,
			}, request)
			cfg := services.ApplyCallOptions(opts)
			require.True(t, cfg.Verbose)
			require.True(t, cfg.NoWait)
			require.True(t, cfg.FailFast)
			return d.OpsRepairResult{
				Request: request,
				FrozenSet: d.OpsRepairFrozenSet{
					Status:            d.OpsWorkflowStepStatusPlanned,
					Target:            d.OpsRepairTargetIncident,
					DiscoveryMode:     d.OpsRepairDiscoveryModeKeyed,
					InputKeys:         typex.Keys{"inc-1", "inc-2"},
					IncidentKeys:      typex.Keys{"inc-1", "inc-2"},
					JobKeys:           typex.Keys{"job-1"},
					VariableScopes:    typex.Keys{"pi-1"},
					IncidentFilters:   request.IncidentSelection,
					OriginalIncidents: []d.ProcessInstanceIncidentDetail{{IncidentKey: "inc-1", ProcessInstanceKey: "pi-1", JobKey: "job-1"}},
				},
				Plan: []d.OpsRepairPlanItem{{
					IncidentKey:            "inc-1",
					ProcessInstanceKey:     "pi-1",
					JobKey:                 "job-1",
					RequestedRetries:       &retries,
					RetryUpdateStatus:      d.OpsWorkflowStepStatusPlanned,
					TimeoutUpdateStatus:    d.OpsWorkflowStepStatusNotApplicable,
					ResolutionStatus:       d.OpsWorkflowStepStatusPlanned,
					ConfirmationStatus:     d.OpsWorkflowStepStatusSkipped,
					RequestedVariableNames: []string{"approved"},
				}},
				VariableUpdates: []d.OpsRepairVariableScopeUpdate{{
					ScopeKey:              "pi-1",
					VariableNames:         []string{"approved"},
					Payload:               map[string]any{"approved": true},
					DependentIncidentKeys: typex.Keys{"inc-1"},
					Status:                d.OpsWorkflowStepStatusPlanned,
				}},
				JobApplicability: []d.OpsRepairJobApplicability{{
					IncidentKey:      "inc-1",
					JobKey:           "job-1",
					RetryStatus:      d.OpsWorkflowStepStatusPlanned,
					TimeoutStatus:    d.OpsWorkflowStepStatusNotApplicable,
					RequestedRetries: &retries,
					Reason:           "no timeout requested",
				}},
				Remaining: d.OpsRepairRemainingIncidentSummary{Status: d.OpsWorkflowStepStatusSkipped},
				Report: d.OpsRepairAuditReport{
					SchemaVersion:    "ops.repair.v1",
					CommandName:      "ops repair incident",
					StartedAt:        started,
					DryRun:           true,
					Request:          request,
					FrozenSet:        d.OpsRepairFrozenSet{Status: d.OpsWorkflowStepStatusPlanned, Target: d.OpsRepairTargetIncident, IncidentKeys: typex.Keys{"inc-1"}},
					JobApplicability: []d.OpsRepairJobApplicability{{IncidentKey: "inc-1", TimeoutStatus: d.OpsWorkflowStepStatusNotApplicable}},
					Outcome:          d.OpsRepairOutcomePlanned,
				},
				Outcome: d.OpsRepairOutcomePlanned,
				Notices: []d.OpsRepairWorkflowNotice{{Code: "job_timeout_not_requested", Severity: "info", Details: map[string]string{"incidentKey": "inc-1"}}},
			}, nil
		},
	}

	got, err := New(api, slog.Default()).RepairIncidents(context.Background(), RepairRequest{
		CommandName:         "ops repair incident",
		Target:              RepairTargetIncident,
		DiscoveryMode:       RepairDiscoveryModeKeyed,
		InputKeys:           typex.Keys{"inc-1", "inc-2"},
		IncidentSelection:   incident.Filter{State: "ACTIVE", ErrorType: "JOB_NO_RETRIES"},
		BatchSize:           50,
		Limit:               2,
		Workers:             3,
		FailFast:            true,
		NoWorkerLimit:       true,
		DryRun:              true,
		AutoConfirm:         true,
		Automation:          true,
		NoWait:              true,
		OutputMode:          "json",
		Variables:           map[string]any{"approved": true},
		VariablesFile:       "vars.json",
		RequestedRetries:    &retries,
		RequestedJobTimeout: 5 * time.Minute,
		ReportFile:          "repair.json",
		ReportFormat:        "json",
		StartedAt:           started,
	}, foptions.WithVerbose(), foptions.WithNoWait(), foptions.WithFailFast())

	require.NoError(t, err)
	require.Equal(t, RepairOutcomePlanned, got.Outcome)
	require.Equal(t, RepairTargetIncident, got.FrozenSet.Target)
	require.Equal(t, []string{"inc-1", "inc-2"}, []string(got.FrozenSet.IncidentKeys))
	require.Equal(t, "job-1", got.FrozenSet.OriginalIncidents[0].JobKey)
	require.Equal(t, WorkflowStepStatusNotApplicable, got.Plan[0].TimeoutUpdateStatus)
	require.Equal(t, []string{"approved"}, got.VariableUpdates[0].VariableNames)
	require.Equal(t, WorkflowStepStatusNotApplicable, got.JobApplicability[0].TimeoutStatus)
	require.Equal(t, "job_timeout_not_requested", got.Notices[0].Code)
	require.Equal(t, RepairOutcomePlanned, got.Report.Outcome)
	require.Equal(t, []string{"inc-1"}, []string(got.Report.FrozenSet.IncidentKeys))
}

// TestClientRepairIncidentsMapsServiceErrors verifies explicit repair returns the partial result with facade-normalized errors.
func TestClientRepairIncidentsMapsServiceErrors(t *testing.T) {
	t.Parallel()

	api := stubOpsService{
		repairIncidents: func(_ context.Context, request d.OpsRepairRequest, _ ...services.CallOption) (d.OpsRepairResult, error) {
			return d.OpsRepairResult{
				Request: request,
				FrozenSet: d.OpsRepairFrozenSet{
					Status:       d.OpsWorkflowStepStatusFailed,
					Target:       d.OpsRepairTargetIncident,
					IncidentKeys: typex.Keys{"2251799813685249"},
					Errors:       []string{"boom"},
				},
				Outcome: d.OpsRepairOutcomeFailed,
				Errors:  []string{"boom"},
			}, fmt.Errorf("%w: boom", d.ErrValidation)
		},
	}

	got, err := New(api, slog.Default()).RepairIncidents(context.Background(), RepairRequest{
		CommandName: "ops repair incident",
		Target:      RepairTargetIncident,
		InputKeys:   typex.Keys{"2251799813685249"},
		RequestedRetries: func() *int32 {
			v := int32(1)
			return &v
		}(),
	})

	require.Error(t, err)
	require.Contains(t, err.Error(), "boom")
	require.Equal(t, RepairOutcomeFailed, got.Outcome)
	require.Equal(t, WorkflowStepStatusFailed, got.FrozenSet.Status)
	require.Equal(t, []string{"2251799813685249"}, []string(got.FrozenSet.IncidentKeys))
}

type stubOpsService struct {
	smokeTest                  func(context.Context, d.SmokeTestRequest, ...services.CallOption) (d.SmokeTestResult, error)
	purge                      func(context.Context, d.OrphanPurgeRequest, ...services.CallOption) (d.OrphanPurgeResult, error)
	retention                  func(context.Context, d.RetentionPolicyRequest, ...services.CallOption) (d.RetentionPolicyResult, error)
	incidentPurge              func(context.Context, d.IncidentPurgeRequest, ...services.CallOption) (d.IncidentPurgeResult, error)
	allProcessDefinitionsPurge func(context.Context, d.AllProcessDefinitionsPurgeRequest, ...services.CallOption) (d.AllProcessDefinitionsPurgeResult, error)
	repairIncidents            func(context.Context, d.OpsRepairRequest, ...services.CallOption) (d.OpsRepairResult, error)
	repairProcessInstances     func(context.Context, d.OpsRepairRequest, ...services.CallOption) (d.OpsRepairResult, error)
	slowProcessAnalysis        func(context.Context, d.SlowProcessAnalysisRequest, ...services.CallOption) (d.SlowProcessAnalysisResult, error)
}

func (s stubOpsService) ExecuteSmokeTest(ctx context.Context, request d.SmokeTestRequest, opts ...services.CallOption) (d.SmokeTestResult, error) {
	if s.smokeTest == nil {
		panic("unexpected call")
	}
	return s.smokeTest(ctx, request, opts...)
}

func (s stubOpsService) PurgeOrphanProcessInstances(ctx context.Context, request d.OrphanPurgeRequest, opts ...services.CallOption) (d.OrphanPurgeResult, error) {
	if s.purge == nil {
		panic("unexpected call")
	}
	return s.purge(ctx, request, opts...)
}

func (s stubOpsService) ExecuteRetentionPolicy(ctx context.Context, request d.RetentionPolicyRequest, opts ...services.CallOption) (d.RetentionPolicyResult, error) {
	if s.retention == nil {
		panic("unexpected call")
	}
	return s.retention(ctx, request, opts...)
}

func (s stubOpsService) PurgeProcessInstancesWithIncidents(ctx context.Context, request d.IncidentPurgeRequest, opts ...services.CallOption) (d.IncidentPurgeResult, error) {
	if s.incidentPurge == nil {
		panic("unexpected call")
	}
	return s.incidentPurge(ctx, request, opts...)
}

func (s stubOpsService) PurgeAllProcessDefinitions(ctx context.Context, request d.AllProcessDefinitionsPurgeRequest, opts ...services.CallOption) (d.AllProcessDefinitionsPurgeResult, error) {
	if s.allProcessDefinitionsPurge == nil {
		panic("unexpected call")
	}
	return s.allProcessDefinitionsPurge(ctx, request, opts...)
}

func (s stubOpsService) RepairIncidents(ctx context.Context, request d.OpsRepairRequest, opts ...services.CallOption) (d.OpsRepairResult, error) {
	if s.repairIncidents == nil {
		panic("unexpected call")
	}
	return s.repairIncidents(ctx, request, opts...)
}

func (s stubOpsService) RepairProcessInstances(ctx context.Context, request d.OpsRepairRequest, opts ...services.CallOption) (d.OpsRepairResult, error) {
	if s.repairProcessInstances == nil {
		panic("unexpected call")
	}
	return s.repairProcessInstances(ctx, request, opts...)
}

func (s stubOpsService) AnalyseSlowProcessInstances(ctx context.Context, request d.SlowProcessAnalysisRequest, opts ...services.CallOption) (d.SlowProcessAnalysisResult, error) {
	if s.slowProcessAnalysis == nil {
		panic("unexpected call")
	}
	return s.slowProcessAnalysis(ctx, request, opts...)
}

var _ opsvc.API = stubOpsService{}

// TestPurgeSkipListenersClientFailure retains the preview evidence alongside the original facade class.
func TestPurgeSkipListenersClientFailure(t *testing.T) {
	t.Parallel()
	api := stubOpsService{
		allProcessDefinitionsPurge: func(_ context.Context, request d.AllProcessDefinitionsPurgeRequest, opts ...services.CallOption) (d.AllProcessDefinitionsPurgeResult, error) {
			require.True(t, request.SkipListeners)
			require.True(t, services.ApplyCallOptions(opts).DryRun)
			require.True(t, services.ApplyCallOptions(opts).Force)
			require.True(t, services.ApplyCallOptions(opts).NoWait)
			listeners := &d.PurgeListenerReport{Status: d.OpsWorkflowStepStatusBlocked, Blocker: "incomplete_scope", RootCount: 1, InstanceCount: 2}
			return d.AllProcessDefinitionsPurgeResult{
				Request: request, Outcome: d.AllProcessDefinitionsPurgeOutcomeFailed, Listeners: listeners,
				Report:    d.AllProcessDefinitionsPurgeReport{SkipListeners: true, Listeners: listeners},
				Discovery: d.ProcessDefinitionDiscoveryResult{CandidateProcessDefinitionKeys: []string{"20"}},
			}, d.ErrMalformedResponse
		},
	}
	result, err := New(api, slog.Default()).PurgeAllProcessDefinitions(context.Background(), AllProcessDefinitionsPurgeRequest{SkipListeners: true}, foptions.WithDryRun(), foptions.WithForce(), foptions.WithNoWait())
	require.ErrorIs(t, err, ferr.ErrMalformedResponse)
	require.Equal(t, AllProcessDefinitionsPurgeOutcomeFailed, result.Outcome)
	require.Equal(t, typex.Keys{"20"}, result.Discovery.CandidateProcessDefinitionKeys)
	require.Equal(t, 2, result.Listeners.InstanceCount)
	require.Equal(t, result.Report.Listeners, result.Listeners)
	require.NotSame(t, result.Report.Listeners, result.Listeners)
}

const (
	purgeClientRoot  = "2251799813685101"
	purgeClientChild = "2251799813685102"
)

// TestPurgeSkipListenersClientWorkflow exercises the full public entry point and
// versioned clients with a transport that owns every response and records writes.
func TestPurgeSkipListenersClientWorkflow(t *testing.T) {
	for _, tc := range []struct {
		name      string
		version   toolx.CamundaVersion
		approved  bool
		noWait    bool
		allAbsent bool
		retryCode int
		blocker   string
		failAt    string
		wantError error
	}{
		{name: "approved and confirmed", version: toolx.V89, approved: true},
		{name: "direct with explicit no wait", version: toolx.V89, noWait: true},
		{name: "deferred history without a batch", version: toolx.V810},
		{name: "retry after conflict and late listener", version: toolx.V810, retryCode: http.StatusConflict},
		{name: "approved members become absent", version: toolx.V89, approved: true, noWait: true, allAbsent: true},
		{name: "missing job dependency", version: toolx.V89, blocker: "root_cancellation", wantError: ferr.ErrLocalPrecondition},
		{name: "missing history capability", version: toolx.V89, blocker: "history_capability", wantError: ferr.ErrUnsupported},
		{name: "history conflict", version: toolx.V89, failAt: "history", wantError: ferr.ErrConflict},
		{name: "definition visibility denied after acceptance", version: toolx.V89, failAt: "visibility", wantError: ferr.ErrLocalPrecondition},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fixture := &purgeClientTransport{
					t: t, deferred: tc.version == toolx.V810, failAt: tc.failAt,
					retryCode: tc.retryCode,
					completed: make(map[string]bool), deleted: make(map[string]bool),
				}
				cfg := config.New()
				cfg.App.CamundaVersion = tc.version
				cfg.App.Tenant = "tenant"
				cfg.APIs.Camunda.BaseURL = "http://purge-fixture.invalid"
				log := slog.New(slog.NewTextHandler(io.Discard, nil))
				httpClient := &http.Client{Transport: fixture}
				pd, err := pdsvc.New(cfg, httpClient, log)
				require.NoError(t, err)
				pi, err := pisvc.New(cfg, httpClient, log)
				require.NoError(t, err)
				jobs, err := jsvc.New(cfg, httpClient, log)
				require.NoError(t, err)
				resources, err := rsvc.New(cfg, httpClient, log)
				require.NoError(t, err)
				scopedJobs := jsvc.NewWithProcessScope(jobs, pd, pi, nil, cfg)
				switch tc.blocker {
				case "root_cancellation":
					scopedJobs = nil
				case "history_capability":
					resources = purgeClientUnsupportedResource{resources}
				}
				api := New(opsvc.NewWithRepairDependencies(nil, pi, nil, pd, resources, scopedJobs, tc.version, log), log)

				var phases []string
				var cancellationDispositions []CompletionDisposition
				req := AllProcessDefinitionsPurgeRequest{
					Selection: ProcessDefinitionSelection{Key: "20"}, Workers: 2,
					Force: true, SkipListeners: true, NoWait: tc.noWait, AutoConfirm: !tc.approved,
					Progress: func(event ProgressEvent) {
						if event.Stage != nil {
							phases = append(phases, event.Stage.Phase)
						}
						if event.Completion != nil && event.Completion.Phase == "cancel" {
							cancellationDispositions = append(cancellationDispositions, event.Completion.Disposition)
						}
					},
				}
				if tc.approved {
					req.DryRun = true
					preview, err := api.PurgeAllProcessDefinitions(t.Context(), req)
					require.NoError(t, err)
					require.NotNil(t, preview.ApprovedPlan)
					require.Equal(t, 2, preview.Listeners.InstanceCount)
					require.Empty(t, preview.Listeners.RootOutcomes)
					require.Empty(t, fixture.actions)
					req.ApprovedPlan, req.DryRun = preview.ApprovedPlan, false
					preview.DeletePlan.CandidateProcessDefinitionKeys[0] = "999"
					fixture.absent = tc.allAbsent
				}
				out, err := api.PurgeAllProcessDefinitions(t.Context(), req)
				if tc.wantError == nil {
					require.NoError(t, err)
					require.Equal(t, AllProcessDefinitionsPurgeOutcomeDeleted, out.Outcome)
				} else {
					require.ErrorIs(t, err, tc.wantError)
					require.Equal(t, AllProcessDefinitionsPurgeOutcomeFailed, out.Outcome)
				}
				if tc.blocker != "" {
					require.Equal(t, tc.blocker, out.Listeners.Blocker)
					require.Equal(t, WorkflowStepStatusBlocked, out.Listeners.Status)
					require.Equal(t, 1, out.Listeners.RootCount)
					require.False(t, out.Deletion.HistoryStarted)
					require.False(t, out.Deletion.Submitted)
					require.Empty(t, fixture.actions)
					return
				}
				require.Equal(t, WorkflowStepStatusConfirmed, out.Listeners.Status)
				if tc.allAbsent {
					require.Equal(t, []string{"round 1", "drain 20", "definition 20"}, fixture.actions)
					require.Equal(t, []CompletionDisposition{CompletionDispositionSkipped}, cancellationDispositions)
					require.Equal(t, []string{"cancel", "drain process instances", "delete process definitions"}, phases)
					require.False(t, out.Deletion.HistoryStarted)
					require.Equal(t, WorkflowStepStatusSkipped, out.Deletion.HistoryStatus)
					require.Equal(t, WorkflowStepStatusSubmitted, out.Deletion.Status)
					require.Equal(t, []PurgeRootOutcome{{RootKey: purgeClientRoot, Request: "skipped", ObservedState: "ABSENT", Resolution: "already_stopped"}}, out.Listeners.RootOutcomes)
					return
				}
				disposition := CompletionDispositionSubmitted
				root := PurgeRootOutcome{RootKey: purgeClientRoot, Request: "accepted", StatusCode: http.StatusAccepted, ObservedState: "TERMINATED", Resolution: "accepted"}
				if tc.retryCode != 0 {
					disposition = CompletionDispositionFailed
					root.Request, root.StatusCode, root.Resolution = "failed", tc.retryCode, "already_stopped"
				}
				require.Equal(t, []PurgeRootOutcome{root}, out.Listeners.RootOutcomes)
				require.Equal(t, []CompletionDisposition{disposition}, cancellationDispositions)
				require.Equal(t, 6, out.Listeners.Rounds)
				require.Equal(t, 2, out.Listeners.AttemptedCount)
				require.Equal(t, 2, out.Listeners.ObservedCompletedCount)
				require.Equal(t, "701", out.Listeners.Items[0].JobKey)
				require.Equal(t, purgeClientChild, out.Listeners.Items[0].ProcessInstanceKey)
				require.Equal(t, "702", out.Listeners.Items[1].JobKey)
				require.Equal(t, purgeClientRoot, out.Listeners.Items[1].ProcessInstanceKey)
				require.Equal(t, out.Listeners, out.Report.Listeners)
				require.Equal(t, out.Deletion, out.Report.Deletion)
				out.Listeners.Items[0].JobKey = "edited"
				require.Equal(t, "701", out.Report.Listeners.Items[0].JobKey)
				require.Equal(t, 1, fixture.seedSearches)
				require.Equal(t, 1, fixture.cancelRequests)
				require.True(t, out.Deletion.HistoryStarted)
				require.Nil(t, out.ApprovedPlan)

				want := []string{"cancel " + purgeClientRoot, "round 1", "round 2", "round 3", "complete 701", "round 4", "complete 702", "round 5", "round 6", "drain 20", "history " + purgeClientChild}
				if tc.failAt == "history" {
					require.Equal(t, want, fixture.actions)
					require.Equal(t, []string{"cancel", "drain process instances", "delete"}, phases)
					require.Equal(t, WorkflowStepStatusFailed, out.Deletion.HistoryStatus)
					require.False(t, out.Deletion.Submitted)
					require.Empty(t, out.Deletion.Items)
					return
				}
				if !tc.noWait {
					want = append(want, "confirm history "+purgeClientChild)
				}
				want = append(want, "history "+purgeClientRoot)
				if !tc.noWait {
					want = append(want, "confirm history "+purgeClientRoot)
				}
				want = append(want, "definition 20")
				if !tc.noWait {
					if tc.version == toolx.V89 {
						want = append(want, "confirm definition batch")
					}
					want = append(want, "confirm definition 20")
				}
				require.Equal(t, want, fixture.actions)
				require.Equal(t, []string{"cancel", "drain process instances", "delete", "delete process definitions"}, phases)
				require.True(t, out.Deletion.Submitted)
				require.Equal(t, typex.Keys{"20"}, out.Deletion.SubmittedProcessDefinitionKeys)
				require.Equal(t, tc.noWait, out.Deletion.NoWait)
				require.Equal(t, !tc.noWait && tc.wantError == nil, out.Deletion.Confirmed)
				require.Len(t, out.Deletion.Items, 1)
				require.Equal(t, tc.wantError == nil, out.Deletion.Items[0].Ok)
				require.Equal(t, http.StatusOK, out.Deletion.Items[0].StatusCode)
				if tc.version == toolx.V810 {
					require.Empty(t, out.Deletion.Items[0].BatchOperationKey)
					require.Empty(t, out.Deletion.Items[0].BatchState)
				}
				out.Deletion.SubmittedProcessDefinitionKeys[0] = "edited"
				require.Equal(t, typex.Keys{"20"}, out.Report.Deletion.SubmittedProcessDefinitionKeys)
				switch {
				case tc.noWait:
					require.Equal(t, WorkflowStepStatusSubmitted, out.Deletion.HistoryStatus)
					require.Equal(t, WorkflowStepStatusSubmitted, out.Deletion.Status)
				case tc.wantError != nil:
					require.Equal(t, WorkflowStepStatusConfirmed, out.Deletion.HistoryStatus)
					require.Equal(t, WorkflowStepStatusFailed, out.Deletion.Status)
				default:
					require.Equal(t, WorkflowStepStatusConfirmed, out.Deletion.HistoryStatus)
					require.Equal(t, WorkflowStepStatusConfirmed, out.Deletion.Status)
				}
			})
		})
	}
}

// purgeClientUnsupportedResource hides the resource capability while preserving the other ports.
type purgeClientUnsupportedResource struct{ rsvc.API }

// purgeClientTransport models serial effects and concurrent reads without network or real time.
type purgeClientTransport struct {
	t              *testing.T
	mu             sync.Mutex
	deferred       bool
	absent         bool
	failAt         string
	retryCode      int
	round          int
	cancelRequests int
	seedSearches   int
	actions        []string
	completed      map[string]bool
	deleted        map[string]bool
}

// RoundTrip rejects every request outside the reviewed family, listener and definition fixture.
func (f *purgeClientTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	assert.Equal(f.t, "purge-fixture.invalid", req.URL.Host)
	if req.Body != nil {
		defer req.Body.Close()
	}
	w := httptest.NewRecorder()
	w.Header().Set("Content-Type", "application/json")
	const definition = `{"processDefinitionKey":"20","processDefinitionId":"selected","processDefinitionVersion":1,"tenantId":"tenant"}`
	page := func(total int, rows ...string) {
		fmt.Fprintf(w, `{"items":[%s],"page":{"totalItems":%d}}`, strings.Join(rows, ","), total)
	}
	instance := func(key string) string {
		def, parent, state := "10", "", "ACTIVE"
		if key == purgeClientChild {
			def, parent = "20", purgeClientRoot
		}
		if f.completed["702"] {
			state = "TERMINATED"
		}
		return fmt.Sprintf(`{"processInstanceKey":%q,"processDefinitionKey":%q,"parentProcessInstanceKey":%q,"tenantId":"tenant","state":%q}`, key, def, parent, state)
	}
	job := func(key, owner, state string) string {
		return fmt.Sprintf(`{"jobKey":%q,"processInstanceKey":%q,"tenantId":"tenant","kind":"TASK_LISTENER","listenerEventType":"CANCELING","state":%q}`, key, owner, state)
	}
	switch req.Method + " " + req.URL.Path {
	case "GET /process-definitions/20":
		switch {
		case f.deleted["20"]:
			f.actions = append(f.actions, "confirm definition 20")
			if f.failAt == "visibility" {
				w.WriteHeader(http.StatusForbidden)
			} else {
				w.WriteHeader(http.StatusNotFound)
			}
			fmt.Fprint(w, "{}")
		default:
			fmt.Fprint(w, definition)
		}
	case "POST /process-instances/search":
		var body struct{ Filter, Page map[string]any }
		assert.NoError(f.t, json.NewDecoder(req.Body).Decode(&body))
		if parent := body.Filter["parentProcessInstanceKey"]; parent != nil {
			assert.Zero(f.t, f.cancelRequests, "history deletion must not traverse live children")
			if parent == purgeClientRoot {
				page(1, instance(purgeClientChild))
			} else {
				assert.Equal(f.t, purgeClientChild, parent)
				page(0)
			}
		} else {
			assert.Equal(f.t, "20", body.Filter["processDefinitionKey"])
			state := body.Filter["state"]
			union, _ := state.(map[string]any)
			unfinished := state == "ACTIVE" && !f.deferred || union["$in"] != nil
			switch {
			case body.Page["limit"] == float64(500):
				f.seedSearches++
				assert.Zero(f.t, f.cancelRequests, "execution must not discover new seeds")
				page(1, instance(purgeClientChild))
			case unfinished && f.cancelRequests == 0 && !f.absent:
				page(1, instance(purgeClientChild))
			default:
				// The definition counts zero immediately after cancellation.
				// Neither this count nor an empty early job search proves a stopped family.
				if unfinished && (f.cancelRequests != 0 || f.absent) {
					f.actions = append(f.actions, "drain 20")
					assert.True(f.t, f.completed["702"] || f.absent)
				}
				page(0)
			}
		}
	case "GET /process-instances/" + purgeClientRoot, "GET /process-instances/" + purgeClientChild:
		key := strings.TrimPrefix(req.URL.Path, "/process-instances/")
		if f.deleted[key] {
			f.actions = append(f.actions, "confirm history "+key)
		}
		if f.deleted[key] || f.absent {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, "{}")
		} else {
			fmt.Fprint(w, instance(key))
		}
	case "POST /process-instances/" + purgeClientRoot + "/cancellation":
		f.cancelRequests++
		f.actions = append(f.actions, "cancel "+purgeClientRoot)
		_, bounded := req.Context().Deadline()
		assert.True(f.t, bounded)
		if f.retryCode != 0 {
			w.WriteHeader(f.retryCode)
			_, err := fmt.Fprint(w, `{"detail":"cancellation already in progress"}`)
			assert.NoError(f.t, err)
		} else {
			w.WriteHeader(http.StatusAccepted)
		}
	case "POST /jobs/search":
		var body struct{ Filter map[string]any }
		assert.NoError(f.t, json.NewDecoder(req.Body).Decode(&body))
		if key, exact := body.Filter["jobKey"].(string); exact {
			owner := purgeClientChild
			if key == "702" {
				owner = purgeClientRoot
			} else {
				assert.Equal(f.t, "701", key)
			}
			state := "CREATED"
			if f.completed[key] {
				state = "COMPLETED"
			}
			page(1, job(key, owner, state))
			break
		}
		assert.Equal(f.t, map[string]any{
			"kind": "TASK_LISTENER", "listenerEventType": "CANCELING", "tenantId": "tenant",
			"processInstanceKey": map[string]any{"$in": []any{purgeClientRoot, purgeClientChild}},
		}, body.Filter)
		f.round++
		f.actions = append(f.actions, fmt.Sprintf("round %d", f.round))
		switch f.round {
		case 3:
			page(2, job("701", purgeClientChild, "CREATED"), job("799", "100", "CREATED"))
		case 4:
			page(2, job("701", purgeClientChild, "CREATED"), job("702", purgeClientRoot, "CREATED"))
		case 5:
			page(1, job("702", purgeClientRoot, "CREATED"))
		default:
			page(0)
		}
	case "POST /jobs/701/completion", "POST /jobs/702/completion":
		key := strings.Split(req.URL.Path, "/")[2]
		assert.False(f.t, f.completed[key])
		var payload map[string]any
		assert.NoError(f.t, json.NewDecoder(req.Body).Decode(&payload))
		assert.Equal(f.t, map[string]any{"variables": map[string]any{}}, payload)
		f.completed[key] = true
		f.actions = append(f.actions, "complete "+key)
		w.WriteHeader(http.StatusNoContent)
	case "POST /process-instances/" + purgeClientRoot + "/deletion", "POST /process-instances/" + purgeClientChild + "/deletion":
		key := strings.Split(req.URL.Path, "/")[2]
		f.actions = append(f.actions, "history "+key)
		_, bounded := req.Context().Deadline()
		assert.False(f.t, bounded, "history must use the original caller context")
		if f.failAt == "history" {
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, "{}")
			break
		}
		f.deleted[key] = true
		w.WriteHeader(http.StatusNoContent)
	case "POST /resources/20/deletion":
		f.actions = append(f.actions, "definition 20")
		var body map[string]any
		assert.NoError(f.t, json.NewDecoder(req.Body).Decode(&body))
		assert.Equal(f.t, map[string]any{"deleteHistory": true}, body)
		f.deleted["20"] = true
		if f.deferred {
			fmt.Fprint(w, `{"resourceKey":"20"}`)
		} else {
			fmt.Fprint(w, `{"resourceKey":"20","batchOperation":{"batchOperationKey":"900"}}`)
		}
	case "GET /batch-operations/900":
		f.actions = append(f.actions, "confirm definition batch")
		fmt.Fprint(w, `{"batchOperationKey":"900","state":"COMPLETED"}`)
	default:
		f.t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}
	response := w.Result()
	response.Request = req
	return response, nil
}
