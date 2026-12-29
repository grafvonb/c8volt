// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"slices"

	"github.com/grafvonb/c8volt/c8volt/incident"
	"github.com/grafvonb/c8volt/c8volt/process"
	"github.com/grafvonb/c8volt/c8volt/resource"
	"github.com/grafvonb/c8volt/c8volt/tenant"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/grafvonb/c8volt/typex"
)

func toDomainSmokeTestRequest(x SmokeTestRequest) d.SmokeTestRequest {
	return d.SmokeTestRequest{
		CommandName:   x.CommandName,
		DryRun:        x.DryRun,
		Count:         x.Count,
		Workers:       x.Workers,
		FailFast:      x.FailFast,
		NoWorkerLimit: x.NoWorkerLimit,
		NoCleanup:     x.NoCleanup,
		AutoConfirm:   x.AutoConfirm,
		Automation:    x.Automation,
		NoWait:        x.NoWait,
		OutputMode:    x.OutputMode,
		ReportFile:    x.ReportFile,
		ReportFormat:  x.ReportFormat,
		StartedAt:     x.StartedAt,
		Progress:      toDomainProgressFunc(x.Progress),
	}
}

func fromDomainSmokeTestResult(x d.SmokeTestResult) SmokeTestResult {
	return SmokeTestResult{
		Request:    fromDomainSmokeTestRequest(x.Request),
		Plan:       fromDomainSmokeTestPlan(x.Plan),
		Fixture:    fromDomainEmbeddedSmokeTestFixture(x.Fixture),
		Deployment: fromDomainSmokeTestDeploymentResult(x.Deployment),
		Run:        fromDomainSmokeTestRunResult(x.Run),
		Walk:       fromDomainSmokeTestWalkResult(x.Walk),
		Cleanup:    fromDomainSmokeTestCleanupResult(x.Cleanup),
		Report:     fromDomainSmokeTestAuditReport(x.Report),
		Outcome:    SmokeTestOutcome(x.Outcome),
		Errors:     append([]string(nil), x.Errors...),
	}
}

func fromDomainSmokeTestRequest(x d.SmokeTestRequest) SmokeTestRequest {
	return SmokeTestRequest{
		CommandName:   x.CommandName,
		DryRun:        x.DryRun,
		Count:         x.Count,
		Workers:       x.Workers,
		FailFast:      x.FailFast,
		NoWorkerLimit: x.NoWorkerLimit,
		NoCleanup:     x.NoCleanup,
		AutoConfirm:   x.AutoConfirm,
		Automation:    x.Automation,
		NoWait:        x.NoWait,
		OutputMode:    x.OutputMode,
		ReportFile:    x.ReportFile,
		ReportFormat:  x.ReportFormat,
		StartedAt:     x.StartedAt,
		Progress:      fromDomainProgressFunc(x.Progress),
	}
}

func fromDomainWorkflowStepResult(x d.WorkflowStepResult) WorkflowStepResult {
	return WorkflowStepResult{
		Name:    x.Name,
		Status:  WorkflowStepStatus(x.Status),
		Message: x.Message,
		Errors:  append([]string(nil), x.Errors...),
	}
}

// fromDomainDiscoveryScopeStatus maps shared discovery completeness metadata to public output.
func fromDomainDiscoveryScopeStatus(x d.DiscoveryScopeStatus) DiscoveryScopeStatus {
	return DiscoveryScopeStatus{
		Complete:         x.Complete,
		Limited:          x.Limited,
		Limit:            x.Limit,
		BatchSize:        x.BatchSize,
		Pages:            x.Pages,
		CandidatesSeen:   x.CandidatesSeen,
		CandidatesFrozen: x.CandidatesFrozen,
	}
}

func toDomainSlowProcessAnalysisRequest(x SlowProcessAnalysisRequest) d.SlowProcessAnalysisRequest {
	return d.SlowProcessAnalysisRequest{
		CommandName:               x.CommandName,
		SelectionMode:             d.SlowProcessAnalysisSelectionMode(x.SelectionMode),
		InputKeys:                 append(typex.Keys(nil), x.InputKeys...),
		ProcessDefinitionSelector: toDomainSlowProcessAnalysisProcessDefinitionSelector(x.ProcessDefinitionSelector),
		ProcessInstanceFilters:    toDomainSlowProcessAnalysisProcessInstanceSearchFilters(x.ProcessInstanceFilters),
		DetailFilters:             toDomainSlowProcessAnalysisDetailFilters(x.DetailFilters),
		RootDurationLonger:        x.RootDurationLonger,
		BatchSize:                 x.BatchSize,
		Limit:                     x.Limit,
		CapturedNow:               x.CapturedNow,
		OutputMode:                x.OutputMode,
		WithListeners:             x.WithListeners,
		Progress:                  toDomainProgressFunc(x.Progress),
		ConfirmPreflight:          toDomainPreflightConfirmationFunc(x.ConfirmPreflight),
	}
}

func fromDomainSlowProcessAnalysisRequest(x d.SlowProcessAnalysisRequest) SlowProcessAnalysisRequest {
	return SlowProcessAnalysisRequest{
		CommandName:               x.CommandName,
		SelectionMode:             SlowProcessAnalysisSelectionMode(x.SelectionMode),
		InputKeys:                 append(typex.Keys(nil), x.InputKeys...),
		ProcessDefinitionSelector: fromDomainSlowProcessAnalysisProcessDefinitionSelector(x.ProcessDefinitionSelector),
		ProcessInstanceFilters:    fromDomainSlowProcessAnalysisProcessInstanceSearchFilters(x.ProcessInstanceFilters),
		DetailFilters:             fromDomainSlowProcessAnalysisDetailFilters(x.DetailFilters),
		RootDurationLonger:        x.RootDurationLonger,
		BatchSize:                 x.BatchSize,
		Limit:                     x.Limit,
		CapturedNow:               x.CapturedNow,
		OutputMode:                x.OutputMode,
		WithListeners:             x.WithListeners,
		Progress:                  fromDomainProgressFunc(x.Progress),
		ConfirmPreflight:          fromDomainPreflightConfirmationFunc(x.ConfirmPreflight),
	}
}

func toDomainSlowProcessAnalysisProcessDefinitionSelector(x SlowProcessAnalysisProcessDefinitionSelector) d.SlowProcessAnalysisProcessDefinitionSelector {
	return d.SlowProcessAnalysisProcessDefinitionSelector{
		BpmnProcessID:        x.BpmnProcessID,
		ProcessDefinitionKey: x.ProcessDefinitionKey,
	}
}

func fromDomainSlowProcessAnalysisProcessDefinitionSelector(x d.SlowProcessAnalysisProcessDefinitionSelector) SlowProcessAnalysisProcessDefinitionSelector {
	return SlowProcessAnalysisProcessDefinitionSelector{
		BpmnProcessID:        x.BpmnProcessID,
		ProcessDefinitionKey: x.ProcessDefinitionKey,
	}
}

// toDomainSlowProcessAnalysisProcessInstanceSearchFilters copies the optional opaque BID independently of resource observations.
func toDomainSlowProcessAnalysisProcessInstanceSearchFilters(x SlowProcessAnalysisProcessInstanceSearchFilters) d.SlowProcessAnalysisProcessInstanceSearchFilters {
	return d.SlowProcessAnalysisProcessInstanceSearchFilters{
		BusinessId:      toolx.CopyPtr(x.BusinessId),
		State:           d.State(x.State),
		StartDateAfter:  x.StartDateAfter,
		StartDateBefore: x.StartDateBefore,
		EndDateAfter:    x.EndDateAfter,
		EndDateBefore:   x.EndDateBefore,
		NoIncidentsOnly: x.NoIncidentsOnly,
	}
}

// fromDomainSlowProcessAnalysisProcessInstanceSearchFilters copies the optional opaque BID independently of resource observations.
func fromDomainSlowProcessAnalysisProcessInstanceSearchFilters(x d.SlowProcessAnalysisProcessInstanceSearchFilters) SlowProcessAnalysisProcessInstanceSearchFilters {
	return SlowProcessAnalysisProcessInstanceSearchFilters{
		BusinessId:      toolx.CopyPtr(x.BusinessId),
		State:           process.State(x.State),
		StartDateAfter:  x.StartDateAfter,
		StartDateBefore: x.StartDateBefore,
		EndDateAfter:    x.EndDateAfter,
		EndDateBefore:   x.EndDateBefore,
		NoIncidentsOnly: x.NoIncidentsOnly,
	}
}

func toDomainSlowProcessAnalysisDetailFilters(x SlowProcessAnalysisDetailFilters) d.SlowProcessAnalysisDetailFilters {
	return d.SlowProcessAnalysisDetailFilters{
		ElementID:     x.ElementID,
		Type:          x.Type,
		ElementState:  x.ElementState,
		DurationAfter: x.DurationAfter,
	}
}

func fromDomainSlowProcessAnalysisDetailFilters(x d.SlowProcessAnalysisDetailFilters) SlowProcessAnalysisDetailFilters {
	return SlowProcessAnalysisDetailFilters{
		ElementID:     x.ElementID,
		Type:          x.Type,
		ElementState:  x.ElementState,
		DurationAfter: x.DurationAfter,
	}
}

// fromDomainSlowProcessAnalysisResult preserves partial analysis and copied selection evidence.
func fromDomainSlowProcessAnalysisResult(x d.SlowProcessAnalysisResult) SlowProcessAnalysisResult {
	return SlowProcessAnalysisResult{
		Selection:             toolx.MapPtr(x.Selection, fromDomainRepairSelection),
		Request:               fromDomainSlowProcessAnalysisRequest(x.Request),
		DiscoveredScopeStatus: fromDomainDiscoveryScopeStatus(x.DiscoveredScopeStatus),
		PreflightScope:        fromDomainPreflightScopePtr(x.PreflightScope),
		FrozenScopeProgress:   fromDomainFrozenScopeProgressPtr(x.FrozenScopeProgress),
		CapturedAt:            x.CapturedAt,
		Items:                 toolx.MapSlice(x.Items, fromDomainSlowProcessAnalysisProcessInstance),
		Count:                 x.Count,
		Empty:                 x.Empty,
		Warnings:              append([]string(nil), x.Warnings...),
	}
}

// toDomainProgressFunc adapts the public callback without adding facade-owned workflow logic.
func toDomainProgressFunc(fn func(ProgressEvent)) func(d.OpsProgressEvent) {
	if fn == nil {
		return nil
	}
	return func(event d.OpsProgressEvent) {
		fn(fromDomainProgressEvent(event))
	}
}

// toDomainPreflightConfirmationFunc adapts command-owned confirmation without moving prompt policy into the facade.
func toDomainPreflightConfirmationFunc(fn func(PreflightScope) error) func(d.OpsPreflightScope) error {
	if fn == nil {
		return nil
	}
	return func(scope d.OpsPreflightScope) error {
		return fn(fromDomainPreflightScope(scope))
	}
}

// fromDomainProgressFunc preserves callbacks when a partial request returns through error mapping.
func fromDomainProgressFunc(fn func(d.OpsProgressEvent)) func(ProgressEvent) {
	if fn == nil {
		return nil
	}
	return func(event ProgressEvent) {
		fn(toDomainProgressEvent(event))
	}
}

// fromDomainPreflightConfirmationFunc preserves confirmation callbacks when a request returns through result mapping.
func fromDomainPreflightConfirmationFunc(fn func(d.OpsPreflightScope) error) func(PreflightScope) error {
	if fn == nil {
		return nil
	}
	return func(scope PreflightScope) error {
		return fn(toDomainPreflightScope(scope))
	}
}

// fromDomainProgressEvent maps one structured service progress event to public types.
func fromDomainProgressEvent(x d.OpsProgressEvent) ProgressEvent {
	return ProgressEvent{
		Kind:        ProgressEventKind(x.Kind),
		Preflight:   fromDomainPreflightScopePtr(x.Preflight),
		Page:        fromDomainPageProgressPtr(x.Page),
		FrozenScope: fromDomainFrozenScopeProgressPtr(x.FrozenScope),
		TenantScope: fromDomainTenantScopeProgressPtr(x.TenantScope),
		ETA:         fromDomainETASampleWindowPtr(x.ETA),
		Stage:       fromDomainStageProgressPtr(x.Stage),
		Completion:  fromDomainCompletionProgressPtr(x.Completion),
	}
}

// toDomainProgressEvent maps public callback facts into the internal event shape.
func toDomainProgressEvent(x ProgressEvent) d.OpsProgressEvent {
	return d.OpsProgressEvent{
		Kind:        d.OpsProgressEventKind(x.Kind),
		Preflight:   toDomainPreflightScopePtr(x.Preflight),
		Page:        toDomainPageProgressPtr(x.Page),
		FrozenScope: toDomainFrozenScopeProgressPtr(x.FrozenScope),
		TenantScope: toDomainTenantScopeProgressPtr(x.TenantScope),
		ETA:         toDomainETASampleWindowPtr(x.ETA),
		Stage:       toDomainStageProgressPtr(x.Stage),
		Completion:  toDomainCompletionProgressPtr(x.Completion),
	}
}

// fromDomainTenantScopeProgressPtr maps optional validated tenant evidence
// while preserving nil as an absent payload.
func fromDomainTenantScopeProgressPtr(x *d.OpsTenantScopeProgress) *TenantScopeProgress {
	if x == nil {
		return nil
	}
	return &TenantScopeProgress{Evidence: fromDomainOpsTenantEvidence(x.Evidence)}
}

// toDomainTenantScopeProgressPtr maps optional public tenant evidence while
// preserving nil as an absent payload.
func toDomainTenantScopeProgressPtr(x *TenantScopeProgress) *d.OpsTenantScopeProgress {
	if x == nil {
		return nil
	}
	return &d.OpsTenantScopeProgress{Evidence: toDomainOpsTenantEvidence(x.Evidence)}
}

// fromDomainPreflightScopePtr maps optional preflight metadata while preserving nil as absent.
func fromDomainPreflightScopePtr(x *d.OpsPreflightScope) *PreflightScope {
	if x == nil {
		return nil
	}
	out := fromDomainPreflightScope(*x)
	return &out
}

// fromDomainPreflightScope maps internal preflight metadata to the public result contract.
func fromDomainPreflightScope(x d.OpsPreflightScope) PreflightScope {
	return PreflightScope{
		Phase:                x.Phase,
		Command:              x.Command,
		CoreResource:         x.CoreResource,
		SelectorSummary:      x.SelectorSummary,
		TenantContext:        fromDomainTenantContextPtr(x.TenantContext),
		Total:                x.Total,
		TotalKind:            TotalCertainty(x.TotalKind),
		PageSize:             x.PageSize,
		PageCount:            x.PageCount,
		PageCountKind:        PageCountKind(x.PageCountKind),
		ConsequenceSummary:   fromDomainConsequenceSummary(x.ConsequenceSummary),
		RequiresConfirmation: x.RequiresConfirmation,
		ExpensivePreflight:   x.ExpensivePreflight,
	}
}

// toDomainPreflightScopePtr maps optional public preflight metadata for callback adapters.
func toDomainPreflightScopePtr(x *PreflightScope) *d.OpsPreflightScope {
	if x == nil {
		return nil
	}
	out := toDomainPreflightScope(*x)
	return &out
}

// toDomainPreflightScope maps public preflight metadata into the internal shape.
func toDomainPreflightScope(x PreflightScope) d.OpsPreflightScope {
	return d.OpsPreflightScope{
		Phase:                x.Phase,
		Command:              x.Command,
		CoreResource:         x.CoreResource,
		SelectorSummary:      x.SelectorSummary,
		TenantContext:        toDomainTenantContextPtr(x.TenantContext),
		Total:                x.Total,
		TotalKind:            d.OpsTotalCertainty(x.TotalKind),
		PageSize:             x.PageSize,
		PageCount:            x.PageCount,
		PageCountKind:        d.OpsPageCountKind(x.PageCountKind),
		ConsequenceSummary:   toDomainConsequenceSummary(x.ConsequenceSummary),
		RequiresConfirmation: x.RequiresConfirmation,
		ExpensivePreflight:   x.ExpensivePreflight,
	}
}

// fromDomainConsequenceSummary maps consequence text parts to the public model.
func fromDomainConsequenceSummary(x d.OpsConsequenceSummary) ConsequenceSummary {
	return ConsequenceSummary{
		ResourceSummary:  x.ResourceSummary,
		WorkSummary:      x.WorkSummary,
		RiskSummary:      x.RiskSummary,
		ConfirmationText: x.ConfirmationText,
	}
}

// toDomainConsequenceSummary maps public consequence text parts to the internal model.
func toDomainConsequenceSummary(x ConsequenceSummary) d.OpsConsequenceSummary {
	return d.OpsConsequenceSummary{
		ResourceSummary:  x.ResourceSummary,
		WorkSummary:      x.WorkSummary,
		RiskSummary:      x.RiskSummary,
		ConfirmationText: x.ConfirmationText,
	}
}

// fromDomainTenantContextPtr maps optional tenant semantics into public ops
// models while copying mutable evidence slices.
func fromDomainTenantContextPtr(ctx *d.TenantContext) *tenant.Context {
	if ctx == nil {
		return nil
	}
	out := tenant.Context{
		Mode:               tenant.ContextMode(ctx.Mode),
		Filter:             tenant.ContextFilter(ctx.Filter),
		ConfiguredTenantID: ctx.ConfiguredTenantID,
		TargetTenantID:     ctx.TargetTenantID,
		ResolvedTenantIDs:  slices.Clone(ctx.ResolvedTenantIDs),
		UnknownTargetCount: ctx.UnknownTargetCount,
		CrossTenant:        ctx.CrossTenant,
		Warnings: toolx.MapSlice(ctx.Warnings, func(w d.TenantContextWarning) tenant.ContextWarning {
			return tenant.ContextWarning{
				Code:    tenant.ContextWarningCode(w.Code),
				Message: w.Message,
			}
		}),
	}
	return &out
}

// toDomainTenantContextPtr maps optional public tenant semantics into service
// callback payloads while copying mutable evidence slices.
func toDomainTenantContextPtr(ctx *tenant.Context) *d.TenantContext {
	if ctx == nil {
		return nil
	}
	out := d.TenantContext{
		Mode:               d.TenantContextMode(ctx.Mode),
		Filter:             d.TenantContextFilter(ctx.Filter),
		ConfiguredTenantID: ctx.ConfiguredTenantID,
		TargetTenantID:     ctx.TargetTenantID,
		ResolvedTenantIDs:  slices.Clone(ctx.ResolvedTenantIDs),
		UnknownTargetCount: ctx.UnknownTargetCount,
		CrossTenant:        ctx.CrossTenant,
		Warnings: toolx.MapSlice(ctx.Warnings, func(w tenant.ContextWarning) d.TenantContextWarning {
			return d.TenantContextWarning{
				Code:    d.TenantContextWarningCode(w.Code),
				Message: w.Message,
			}
		}),
	}
	return &out
}

// fromDomainPageProgressPtr maps optional page progress while preserving nil as absent.
func fromDomainPageProgressPtr(x *d.OpsPageProgress) *PageProgress {
	if x == nil {
		return nil
	}
	out := fromDomainPageProgress(*x)
	return &out
}

// fromDomainPageProgress maps internal page progress to public callback facts.
func fromDomainPageProgress(x d.OpsPageProgress) PageProgress {
	return PageProgress{
		Phase:            x.Phase,
		CurrentPage:      x.CurrentPage,
		PageCount:        x.PageCount,
		PageCountKind:    PageCountKind(x.PageCountKind),
		PageSize:         x.PageSize,
		CurrentPageCount: x.CurrentPageCount,
		Seen:             x.Seen,
		Selected:         x.Selected,
		OverflowState:    OverflowState(x.OverflowState),
		LimitReached:     x.LimitReached,
	}
}

// toDomainPageProgressPtr maps optional public page progress for callback adapters.
func toDomainPageProgressPtr(x *PageProgress) *d.OpsPageProgress {
	if x == nil {
		return nil
	}
	out := toDomainPageProgress(*x)
	return &out
}

// toDomainPageProgress maps public page progress into the internal shape.
func toDomainPageProgress(x PageProgress) d.OpsPageProgress {
	return d.OpsPageProgress{
		Phase:            x.Phase,
		CurrentPage:      x.CurrentPage,
		PageCount:        x.PageCount,
		PageCountKind:    d.OpsPageCountKind(x.PageCountKind),
		PageSize:         x.PageSize,
		CurrentPageCount: x.CurrentPageCount,
		Seen:             x.Seen,
		Selected:         x.Selected,
		OverflowState:    d.OpsOverflowState(x.OverflowState),
		LimitReached:     x.LimitReached,
	}
}

// fromDomainFrozenScopeProgressPtr maps optional frozen-scope progress while preserving nil as absent.
func fromDomainFrozenScopeProgressPtr(x *d.OpsFrozenScopeProgress) *FrozenScopeProgress {
	if x == nil {
		return nil
	}
	out := fromDomainFrozenScopeProgress(*x)
	return &out
}

// fromDomainFrozenScopeProgress maps internal exact counters to public callback facts.
func fromDomainFrozenScopeProgress(x d.OpsFrozenScopeProgress) FrozenScopeProgress {
	return FrozenScopeProgress{
		Phase:        x.Phase,
		CoreResource: x.CoreResource,
		Done:         x.Done,
		Total:        x.Total,
		Elapsed:      x.Elapsed,
		Rate:         x.Rate,
		ETA:          x.ETA,
		Errors:       x.Errors,
	}
}

// toDomainFrozenScopeProgressPtr maps optional public frozen-scope progress for callback adapters.
func toDomainFrozenScopeProgressPtr(x *FrozenScopeProgress) *d.OpsFrozenScopeProgress {
	if x == nil {
		return nil
	}
	out := toDomainFrozenScopeProgress(*x)
	return &out
}

// toDomainFrozenScopeProgress maps public exact counters into the internal shape.
func toDomainFrozenScopeProgress(x FrozenScopeProgress) d.OpsFrozenScopeProgress {
	return d.OpsFrozenScopeProgress{
		Phase:        x.Phase,
		CoreResource: x.CoreResource,
		Done:         x.Done,
		Total:        x.Total,
		Elapsed:      x.Elapsed,
		Rate:         x.Rate,
		ETA:          x.ETA,
		Errors:       x.Errors,
	}
}

// fromDomainStageProgressPtr maps optional stage-entry progress while preserving nil as absent.
func fromDomainStageProgressPtr(x *d.OpsStageProgress) *StageProgress {
	if x == nil {
		return nil
	}
	out := fromDomainStageProgress(*x)
	return &out
}

// fromDomainStageProgress maps internal stage-entry progress to public callback facts.
func fromDomainStageProgress(x d.OpsStageProgress) StageProgress {
	return StageProgress{
		Phase:                x.Phase,
		CoreResource:         x.CoreResource,
		Total:                toolx.CopyPtr(x.Total),
		PlannedAffectedCount: toolx.CopyPtr(x.PlannedAffectedCount),
	}
}

// toDomainStageProgressPtr maps optional public stage-entry progress for callback adapters.
func toDomainStageProgressPtr(x *StageProgress) *d.OpsStageProgress {
	if x == nil {
		return nil
	}
	out := toDomainStageProgress(*x)
	return &out
}

// toDomainStageProgress maps public stage-entry progress into the internal shape.
func toDomainStageProgress(x StageProgress) d.OpsStageProgress {
	return d.OpsStageProgress{
		Phase:                x.Phase,
		CoreResource:         x.CoreResource,
		Total:                toolx.CopyPtr(x.Total),
		PlannedAffectedCount: toolx.CopyPtr(x.PlannedAffectedCount),
	}
}

// fromDomainCompletionProgressPtr maps optional completion facts while preserving nil as absent.
func fromDomainCompletionProgressPtr(x *d.OpsCompletionProgress) *CompletionProgress {
	if x == nil {
		return nil
	}
	out := fromDomainCompletionProgress(*x)
	return &out
}

// fromDomainCompletionProgress maps internal completion facts to public callback facts.
func fromDomainCompletionProgress(x d.OpsCompletionProgress) CompletionProgress {
	return CompletionProgress{
		Phase:            x.Phase,
		CoreResource:     x.CoreResource,
		Total:            x.Total,
		Identity:         x.Identity,
		Disposition:      CompletionDisposition(x.Disposition),
		FailureDetail:    x.FailureDetail,
		AffectedResource: x.AffectedResource,
		AffectedCount:    x.AffectedCount,
	}
}

// toDomainCompletionProgressPtr maps optional public completion facts for callback adapters.
func toDomainCompletionProgressPtr(x *CompletionProgress) *d.OpsCompletionProgress {
	if x == nil {
		return nil
	}
	out := toDomainCompletionProgress(*x)
	return &out
}

// toDomainCompletionProgress maps public completion facts into the internal shape.
func toDomainCompletionProgress(x CompletionProgress) d.OpsCompletionProgress {
	return d.OpsCompletionProgress{
		Phase:            x.Phase,
		CoreResource:     x.CoreResource,
		Total:            x.Total,
		Identity:         x.Identity,
		Disposition:      d.OpsCompletionDisposition(x.Disposition),
		FailureDetail:    x.FailureDetail,
		AffectedResource: x.AffectedResource,
		AffectedCount:    x.AffectedCount,
	}
}

// fromDomainETASampleWindowPtr maps optional ETA metadata while preserving nil as absent.
func fromDomainETASampleWindowPtr(x *d.OpsETASampleWindow) *ETASampleWindow {
	if x == nil {
		return nil
	}
	out := fromDomainETASampleWindow(*x)
	return &out
}

// fromDomainETASampleWindow maps internal timing data to public callback facts.
func fromDomainETASampleWindow(x d.OpsETASampleWindow) ETASampleWindow {
	return ETASampleWindow{
		Phase:             x.Phase,
		StartedAt:         x.StartedAt,
		CompletedSamples:  x.CompletedSamples,
		Total:             x.Total,
		Elapsed:           x.Elapsed,
		MinimumSamplesMet: x.MinimumSamplesMet,
		Rate:              x.Rate,
		Remaining:         x.Remaining,
	}
}

// toDomainETASampleWindowPtr maps optional public ETA metadata for callback adapters.
func toDomainETASampleWindowPtr(x *ETASampleWindow) *d.OpsETASampleWindow {
	if x == nil {
		return nil
	}
	out := toDomainETASampleWindow(*x)
	return &out
}

// toDomainETASampleWindow maps public timing data into the internal shape.
func toDomainETASampleWindow(x ETASampleWindow) d.OpsETASampleWindow {
	return d.OpsETASampleWindow{
		Phase:             x.Phase,
		StartedAt:         x.StartedAt,
		CompletedSamples:  x.CompletedSamples,
		Total:             x.Total,
		Elapsed:           x.Elapsed,
		MinimumSamplesMet: x.MinimumSamplesMet,
		Rate:              x.Rate,
		Remaining:         x.Remaining,
	}
}

// fromDomainProgressChannel maps internal progress-channel permissions to the public model.
func fromDomainProgressChannel(x d.OpsProgressChannel) ProgressChannel {
	return ProgressChannel{
		Mode:                    ProgressMode(x.Mode),
		TransientAllowed:        x.TransientAllowed,
		DurableAllowed:          x.DurableAllowed,
		StdoutAllowed:           x.StdoutAllowed,
		StderrAllowed:           x.StderrAllowed,
		StructuredReportAllowed: x.StructuredReportAllowed,
	}
}

// toDomainProgressChannel maps public progress-channel permissions into the internal model.
func toDomainProgressChannel(x ProgressChannel) d.OpsProgressChannel {
	return d.OpsProgressChannel{
		Mode:                    d.OpsProgressMode(x.Mode),
		TransientAllowed:        x.TransientAllowed,
		DurableAllowed:          x.DurableAllowed,
		StdoutAllowed:           x.StdoutAllowed,
		StderrAllowed:           x.StderrAllowed,
		StructuredReportAllowed: x.StructuredReportAllowed,
	}
}

// fromDomainSlowProcessAnalysisProcessInstance copies root identity and independent timeline observations.
func fromDomainSlowProcessAnalysisProcessInstance(x d.SlowProcessAnalysisProcessInstance) SlowProcessAnalysisProcessInstance {
	return SlowProcessAnalysisProcessInstance{
		BusinessId:             toolx.CopyPtr(x.BusinessId),
		Key:                    x.Key,
		TenantID:               x.TenantID,
		BpmnProcessID:          x.BpmnProcessID,
		ProcessDefinitionKey:   x.ProcessDefinitionKey,
		ProcessVersion:         x.ProcessVersion,
		State:                  process.State(x.State),
		StartDate:              x.StartDate,
		EndDate:                x.EndDate,
		ParentKey:              x.ParentKey,
		RootProcessInstanceKey: x.RootProcessInstanceKey,
		Incident:               x.Incident,
		Duration:               x.Duration,
		DurationMillis:         x.DurationMillis,
		DurationAvailable:      x.DurationAvailable,
		RelativePercentile:     x.RelativePercentile,
		ComparisonSampleCount:  x.ComparisonSampleCount,
		RelativeBar:            x.RelativeBar,
		Timeline:               toolx.MapSlice(x.Timeline, fromDomainSlowProcessAnalysisTimelineEntry),
	}
}

func fromDomainSlowProcessAnalysisTimelineEntry(x d.SlowProcessAnalysisTimelineEntry) SlowProcessAnalysisTimelineEntry {
	return SlowProcessAnalysisTimelineEntry{
		Kind:                   SlowProcessAnalysisTimelineEntryKind(x.Kind),
		ElementInstanceKey:     x.ElementInstanceKey,
		ElementID:              x.ElementID,
		Type:                   x.Type,
		State:                  x.State,
		StartDate:              x.StartDate,
		EndDate:                x.EndDate,
		HasIncident:            x.HasIncident,
		IncidentKey:            x.IncidentKey,
		FromElementInstanceKey: x.FromElementInstanceKey,
		FromElementID:          x.FromElementID,
		FromElementType:        x.FromElementType,
		FromEndDate:            x.FromEndDate,
		ToElementInstanceKey:   x.ToElementInstanceKey,
		ToElementID:            x.ToElementID,
		ToElementType:          x.ToElementType,
		ToStartDate:            x.ToStartDate,
		Duration:               x.Duration,
		DurationMillis:         x.DurationMillis,
		DurationAvailable:      x.DurationAvailable,
		RelativePercentile:     x.RelativePercentile,
		ComparisonSampleCount:  x.ComparisonSampleCount,
		RelativeBar:            x.RelativeBar,
		ProcessDurationShare:   x.ProcessDurationShare,
		Listeners:              fromDomainRuntimeListenerJobsPtr(x.Listeners),
	}
}

// fromDomainRuntimeListenerJob copies optional listener identity across the facade boundary.
func fromDomainRuntimeListenerJob(x d.RuntimeListenerJob) RuntimeListenerJob {
	return RuntimeListenerJob{
		BusinessId:         toolx.CopyPtr(x.BusinessId),
		JobKey:             x.JobKey,
		Kind:               x.Kind,
		ListenerEventType:  x.ListenerEventType,
		Type:               x.Type,
		State:              x.State,
		Retries:            x.Retries,
		Worker:             x.Worker,
		CreationTime:       x.CreationTime,
		EndTime:            x.EndTime,
		Deadline:           x.Deadline,
		ProcessInstanceKey: x.ProcessInstanceKey,
		ElementInstanceKey: x.ElementInstanceKey,
		ElementId:          x.ElementId,
		TenantId:           x.TenantId,
		ErrorCode:          x.ErrorCode,
		ErrorMessage:       x.ErrorMessage,
	}
}

func fromDomainRuntimeListenerJobsPtr(xs *[]d.RuntimeListenerJob) *[]RuntimeListenerJob {
	if xs == nil {
		return nil
	}
	out := toolx.MapSlice(*xs, fromDomainRuntimeListenerJob)
	return &out
}

func fromDomainEmbeddedSmokeTestFixture(x d.EmbeddedSmokeTestFixture) EmbeddedSmokeTestFixture {
	return EmbeddedSmokeTestFixture{
		CamundaVersion: x.CamundaVersion,
		File:           x.File,
		BpmnProcessID:  x.BpmnProcessID,
		Available:      x.Available,
	}
}

func fromDomainSmokeTestPlan(x d.SmokeTestPlan) SmokeTestPlan {
	return SmokeTestPlan{
		Status:           WorkflowStepStatus(x.Status),
		CamundaVersion:   x.CamundaVersion,
		Fixture:          fromDomainEmbeddedSmokeTestFixture(x.Fixture),
		CleanupRequested: x.CleanupRequested,
		PlannedSteps:     toolx.MapSlice(x.PlannedSteps, fromDomainWorkflowStepResult),
		Errors:           append([]string(nil), x.Errors...),
	}
}

func fromDomainSmokeTestDeploymentResult(x d.SmokeTestDeploymentResult) SmokeTestDeploymentResult {
	return SmokeTestDeploymentResult{
		Status:                   WorkflowStepStatus(x.Status),
		FixtureFile:              x.FixtureFile,
		BpmnProcessID:            x.BpmnProcessID,
		ProcessDefinitionKey:     x.ProcessDefinitionKey,
		ProcessDefinitionVersion: x.ProcessDefinitionVersion,
		TenantID:                 x.TenantID,
		TenantEvidence:           fromDomainOpsTenantEvidence(x.TenantEvidence),
		ProcessDefinitions:       toolx.MapSlice(x.ProcessDefinitions, fromDomainSmokeTestDeployedDefinition),
		DefinitionScopeComplete:  x.DefinitionScopeComplete,
		Errors:                   append([]string(nil), x.Errors...),
	}
}

// fromDomainSmokeTestDeployedDefinition mechanically maps deployment identity evidence.
func fromDomainSmokeTestDeployedDefinition(x d.SmokeTestDeployedDefinition) SmokeTestDeployedDefinition {
	return SmokeTestDeployedDefinition{
		ProcessDefinitionKey:     x.ProcessDefinitionKey,
		BpmnProcessID:            x.BpmnProcessID,
		ProcessDefinitionVersion: x.ProcessDefinitionVersion,
		TenantID:                 x.TenantID,
		ResourceName:             x.ResourceName,
	}
}

func fromDomainSmokeTestRunItem(x d.SmokeTestRunItem) SmokeTestRunItem {
	return SmokeTestRunItem{
		ProcessInstanceKey: x.ProcessInstanceKey,
		Status:             WorkflowStepStatus(x.Status),
		Error:              x.Error,
	}
}

func fromDomainSmokeTestRunResult(x d.SmokeTestRunResult) SmokeTestRunResult {
	return SmokeTestRunResult{
		Status:              WorkflowStepStatus(x.Status),
		RequestedCount:      x.RequestedCount,
		CreatedCount:        x.CreatedCount,
		ProcessInstanceKeys: append(typex.Keys(nil), x.ProcessInstanceKeys...),
		TenantEvidence:      fromDomainOpsTenantEvidence(x.TenantEvidence),
		Items:               toolx.MapSlice(x.Items, fromDomainSmokeTestRunItem),
		Errors:              append([]string(nil), x.Errors...),
	}
}

func fromDomainSmokeTestTraversalSummary(x d.SmokeTestTraversalSummary) SmokeTestTraversalSummary {
	return SmokeTestTraversalSummary{
		ProcessInstanceKey:     x.ProcessInstanceKey,
		RootProcessInstanceKey: x.RootProcessInstanceKey,
		FamilyKeys:             append(typex.Keys(nil), x.FamilyKeys...),
		MissingAncestors:       toolx.MapSlice(x.MissingAncestors, fromDomainMissingAncestor),
		Warning:                x.Warning,
		Outcome:                process.TraversalOutcome(x.Outcome),
	}
}

func fromDomainSmokeTestWalkItem(x d.SmokeTestWalkItem) SmokeTestWalkItem {
	return SmokeTestWalkItem{
		ProcessInstanceKey: x.ProcessInstanceKey,
		Status:             WorkflowStepStatus(x.Status),
		Summary:            fromDomainSmokeTestTraversalSummary(x.Summary),
		Error:              x.Error,
	}
}

func fromDomainSmokeTestWalkResult(x d.SmokeTestWalkResult) SmokeTestWalkResult {
	return SmokeTestWalkResult{
		Status: WorkflowStepStatus(x.Status),
		Items:  toolx.MapSlice(x.Items, fromDomainSmokeTestWalkItem),
		Errors: append([]string(nil), x.Errors...),
	}
}

func fromDomainSmokeTestCleanupEligibility(x d.SmokeTestCleanupEligibility) SmokeTestCleanupEligibility {
	return SmokeTestCleanupEligibility{
		Status:   WorkflowStepStatus(x.Status),
		Eligible: x.Eligible,
		Blockers: append([]string(nil), x.Blockers...),
		Errors:   append([]string(nil), x.Errors...),
	}
}

func fromDomainSmokeTestProcessInstanceCleanupResult(x d.SmokeTestProcessInstanceCleanupResult) SmokeTestProcessInstanceCleanupResult {
	return SmokeTestProcessInstanceCleanupResult{
		Status:         WorkflowStepStatus(x.Status),
		SubmittedKeys:  append(typex.Keys(nil), x.SubmittedKeys...),
		TenantEvidence: fromDomainOpsTenantEvidence(x.TenantEvidence),
		Items:          toolx.MapSlice(x.Items, fromDomainDeleteReport),
		Submitted:      x.Submitted,
		Confirmed:      x.Confirmed,
		NoWait:         x.NoWait,
		Errors:         append([]string(nil), x.Errors...),
	}
}

func fromDomainSmokeTestProcessDefinitionCleanupResult(x d.SmokeTestProcessDefinitionCleanupResult) SmokeTestProcessDefinitionCleanupResult {
	return SmokeTestProcessDefinitionCleanupResult{
		Status:                        WorkflowStepStatus(x.Status),
		SubmittedProcessDefinitionKey: x.SubmittedProcessDefinitionKey,
		Items:                         toolx.MapSlice(x.Items, fromDomainResourceDeleteReport),
		Submitted:                     x.Submitted,
		Confirmed:                     x.Confirmed,
		NoWait:                        x.NoWait,
		Errors:                        append([]string(nil), x.Errors...),
	}
}

// fromDomainSmokeTestDefinitionCleanupItem preserves per-definition cleanup facts at the public boundary.
func fromDomainSmokeTestDefinitionCleanupItem(x d.SmokeTestDefinitionCleanupItem) SmokeTestDefinitionCleanupItem {
	return SmokeTestDefinitionCleanupItem{
		Definition:  fromDomainSmokeTestDeployedDefinition(x.Definition),
		Eligibility: fromDomainSmokeTestCleanupEligibility(x.Eligibility),
		Cleanup:     fromDomainSmokeTestProcessDefinitionCleanupResult(x.Cleanup),
		Disposition: SmokeTestDefinitionCleanupDisposition(x.Disposition),
		Reason:      x.Reason,
	}
}

// fromDomainSmokeTestDefinitionCleanupSummary maps the optional authoritative collection aggregate.
func fromDomainSmokeTestDefinitionCleanupSummary(x *d.SmokeTestDefinitionCleanupSummary) *SmokeTestDefinitionCleanupSummary {
	if x == nil {
		return nil
	}
	return &SmokeTestDefinitionCleanupSummary{
		Status:      WorkflowStepStatus(x.Status),
		Total:       x.Total,
		Confirmed:   x.Confirmed,
		Submitted:   x.Submitted,
		Retained:    x.Retained,
		Failed:      x.Failed,
		Unattempted: x.Unattempted,
	}
}

func fromDomainSmokeTestCleanupResult(x d.SmokeTestCleanupResult) SmokeTestCleanupResult {
	return SmokeTestCleanupResult{
		ProcessInstanceCleanup:       fromDomainSmokeTestProcessInstanceCleanupResult(x.ProcessInstanceCleanup),
		ProcessDefinitionEligibility: fromDomainSmokeTestCleanupEligibility(x.ProcessDefinitionEligibility),
		ProcessDefinitionCleanup:     fromDomainSmokeTestProcessDefinitionCleanupResult(x.ProcessDefinitionCleanup),
		NoCleanup:                    x.NoCleanup,
		RetainedProcessInstanceKeys:  append(typex.Keys(nil), x.RetainedProcessInstanceKeys...),
		RetainedProcessDefinitionKey: x.RetainedProcessDefinitionKey,
		RetainedBpmnProcessID:        x.RetainedBpmnProcessID,
		RetainedTenantID:             x.RetainedTenantID,
		DefinitionResults:            toolx.MapSlice(x.DefinitionResults, fromDomainSmokeTestDefinitionCleanupItem),
		DefinitionSummary:            fromDomainSmokeTestDefinitionCleanupSummary(x.DefinitionSummary),
		Errors:                       append([]string(nil), x.Errors...),
	}
}

func fromDomainSmokeTestAuditReport(x d.SmokeTestAuditReport) SmokeTestAuditReport {
	return SmokeTestAuditReport{
		SchemaVersion:    x.SchemaVersion,
		CommandName:      x.CommandName,
		StartedAt:        x.StartedAt,
		FinishedAt:       x.FinishedAt,
		Duration:         x.Duration,
		DryRun:           x.DryRun,
		C8voltVersion:    x.C8voltVersion,
		CamundaVersion:   x.CamundaVersion,
		ProfileIdentity:  x.ProfileIdentity,
		TenantID:         x.TenantID,
		TenantContext:    fromDomainTenantContextPtr(x.TenantContext),
		Fixture:          fromDomainEmbeddedSmokeTestFixture(x.Fixture),
		Plan:             fromDomainSmokeTestPlan(x.Plan),
		Deployment:       fromDomainSmokeTestDeploymentResult(x.Deployment),
		Run:              fromDomainSmokeTestRunResult(x.Run),
		Walk:             fromDomainSmokeTestWalkResult(x.Walk),
		CleanupRequested: x.CleanupRequested,
		NoCleanup:        x.NoCleanup,
		Cleanup:          fromDomainSmokeTestCleanupResult(x.Cleanup),
		AutoConfirm:      x.AutoConfirm,
		Automation:       x.Automation,
		NoWait:           x.NoWait,
		Errors:           append([]string(nil), x.Errors...),
		Outcome:          SmokeTestOutcome(x.Outcome),
	}
}

// toDomainOrphanPurgeRequest maps copied cleanup criteria and optional reviewed evidence.
func toDomainOrphanPurgeRequest(x OrphanPurgeRequest) d.OrphanPurgeRequest {
	out := d.OrphanPurgeRequest{
		FrozenPlan:   toolx.MapPtr(x.FrozenPlan, toDomainOrphanPurgeFrozenPlan),
		CommandName:  x.CommandName,
		DryRun:       x.DryRun,
		AutoConfirm:  x.AutoConfirm,
		Automation:   x.Automation,
		NoWait:       x.NoWait,
		OutputMode:   x.OutputMode,
		Selection:    toDomainProcessInstanceFilter(x.Selection),
		BatchSize:    x.BatchSize,
		Limit:        x.Limit,
		Workers:      x.Workers,
		ReportFile:   x.ReportFile,
		ReportFormat: x.ReportFormat,
		StartedAt:    x.StartedAt,
		Progress:     toDomainProgressFunc(x.Progress),
	}
	if x.DiscoveredKeys != nil {
		out.DiscoveredKeys = append(typex.Keys{}, x.DiscoveredKeys...)
	}
	return out
}

// fromDomainOrphanPurgeResult maps copied cleanup criteria and optional reviewed evidence.
func fromDomainOrphanPurgeResult(x d.OrphanPurgeResult) OrphanPurgeResult {
	return OrphanPurgeResult{
		FrozenPlan:      toolx.MapPtr(x.FrozenPlan, fromDomainOrphanPurgeFrozenPlan),
		Request:         fromDomainOrphanPurgeRequest(x.Request),
		Discovery:       fromDomainOrphanDiscoveryResult(x.Discovery),
		DeletionPlan:    fromDomainDeletionPlan(x.DeletionPlan),
		Deletion:        fromDomainDeletionResult(x.Deletion),
		Report:          fromDomainOrphanPurgeReport(x.Report),
		DeleteRequested: x.DeleteRequested,
		Outcome:         OrphanPurgeOutcome(x.Outcome),
		Errors:          append([]string(nil), x.Errors...),
	}
}

// fromDomainOrphanPurgeRequest maps copied cleanup criteria and optional reviewed evidence.
func fromDomainOrphanPurgeRequest(x d.OrphanPurgeRequest) OrphanPurgeRequest {
	out := OrphanPurgeRequest{
		FrozenPlan:   toolx.MapPtr(x.FrozenPlan, fromDomainOrphanPurgeFrozenPlan),
		CommandName:  x.CommandName,
		DryRun:       x.DryRun,
		AutoConfirm:  x.AutoConfirm,
		Automation:   x.Automation,
		NoWait:       x.NoWait,
		OutputMode:   x.OutputMode,
		Selection:    fromDomainProcessInstanceFilter(x.Selection),
		BatchSize:    x.BatchSize,
		Limit:        x.Limit,
		Workers:      x.Workers,
		ReportFile:   x.ReportFile,
		ReportFormat: x.ReportFormat,
		StartedAt:    x.StartedAt,
		Progress:     fromDomainProgressFunc(x.Progress),
	}
	if x.DiscoveredKeys != nil {
		out.DiscoveredKeys = append(typex.Keys{}, x.DiscoveredKeys...)
	}
	return out
}

// fromDomainOrphanDiscoveryResult preserves optional completed selection provenance.
func fromDomainOrphanDiscoveryResult(x d.OrphanDiscoveryResult) OrphanDiscoveryResult {
	return OrphanDiscoveryResult{
		Selection: toolx.MapPtr(x.Selection, fromDomainRepairSelection),
		Status:    WorkflowStepStatus(x.Status),
		Filters:   fromDomainProcessInstanceFilter(x.Filters),
		Keys:      append([]string(nil), x.Keys...),
		Count:     x.Count,
		Errors:    append([]string(nil), x.Errors...),
	}
}

func fromDomainDeletionPlan(x d.DeletionPlan) DeletionPlan {
	return DeletionPlan{
		Status:               WorkflowStepStatus(x.Status),
		RequestedKeys:        append([]string(nil), x.RequestedKeys...),
		AffectedKeys:         append([]string(nil), x.AffectedKeys...),
		RootKeys:             append([]string(nil), x.RootKeys...),
		TenantEvidence:       fromDomainOpsTenantEvidence(x.TenantEvidence),
		RequiresConfirmation: x.RequiresConfirmation,
		DryRunPreview:        fromDomainDryRunPIKeyExpansion(x.DryRunPreview),
		Errors:               append([]string(nil), x.Errors...),
	}
}

func fromDomainDeletionResult(x d.DeletionResult) DeletionResult {
	return DeletionResult{
		Status:    WorkflowStepStatus(x.Status),
		Items:     toolx.MapSlice(x.Items, fromDomainDeleteReport),
		Errors:    append([]string(nil), x.Errors...),
		Submitted: x.Submitted,
		Confirmed: x.Confirmed,
		NoWait:    x.NoWait,
	}
}

func fromDomainOrphanPurgeReport(x d.OrphanPurgeReport) OrphanPurgeReport {
	return OrphanPurgeReport{
		SchemaVersion:    x.SchemaVersion,
		CommandName:      x.CommandName,
		StartedAt:        x.StartedAt,
		FinishedAt:       x.FinishedAt,
		Duration:         x.Duration,
		DryRun:           x.DryRun,
		C8voltVersion:    x.C8voltVersion,
		CamundaVersion:   x.CamundaVersion,
		ProfileIdentity:  x.ProfileIdentity,
		TenantContext:    fromDomainTenantContextPtr(x.TenantContext),
		SelectionFilters: fromDomainProcessInstanceFilter(x.SelectionFilters),
		Discovery:        fromDomainOrphanDiscoveryResult(x.Discovery),
		DeletionPlan:     fromDomainDeletionPlan(x.DeletionPlan),
		Deletion:         fromDomainDeletionResult(x.Deletion),
		DeleteRequested:  x.DeleteRequested,
		AutoConfirm:      x.AutoConfirm,
		Automation:       x.Automation,
		NoWait:           x.NoWait,
		Errors:           append([]string(nil), x.Errors...),
		Outcome:          OrphanPurgeOutcome(x.Outcome),
	}
}

// toDomainRetentionPolicyRequest maps copied cleanup criteria and optional reviewed evidence.
func toDomainRetentionPolicyRequest(x RetentionPolicyRequest) d.RetentionPolicyRequest {
	out := d.RetentionPolicyRequest{
		FrozenPlan:             toolx.MapPtr(x.FrozenPlan, toDomainRetentionFrozenPlan),
		CommandName:            x.CommandName,
		RetentionDays:          x.RetentionDays,
		DerivedEndDateBoundary: x.DerivedEndDateBoundary,
		DryRun:                 x.DryRun,
		AutoConfirm:            x.AutoConfirm,
		Automation:             x.Automation,
		OutputMode:             x.OutputMode,
		Selection:              toDomainProcessInstanceFilter(x.Selection),
		BatchSize:              x.BatchSize,
		Limit:                  x.Limit,
		Workers:                x.Workers,
		NoWait:                 x.NoWait,
		NoStateCheck:           x.NoStateCheck,
		Force:                  x.Force,
		FailFast:               x.FailFast,
		NoWorkerLimit:          x.NoWorkerLimit,
		ReportFile:             x.ReportFile,
		ReportFormat:           x.ReportFormat,
		StartedAt:              x.StartedAt,
		Progress:               toDomainProgressFunc(x.Progress),
	}
	if x.DiscoveredKeys != nil {
		out.DiscoveredKeys = append(typex.Keys{}, x.DiscoveredKeys...)
	}
	return out
}

// fromDomainRetentionPolicyResult maps copied cleanup criteria and optional reviewed evidence.
func fromDomainRetentionPolicyResult(x d.RetentionPolicyResult) RetentionPolicyResult {
	return RetentionPolicyResult{
		FrozenPlan: toolx.MapPtr(x.FrozenPlan, fromDomainRetentionFrozenPlan),
		Request:    fromDomainRetentionPolicyRequest(x.Request),
		Discovery:  fromDomainRetentionDiscoveryResult(x.Discovery),
		DeletePlan: fromDomainRetentionDeletePlan(x.DeletePlan),
		Deletion:   fromDomainRetentionDeletionResult(x.Deletion),
		Report:     fromDomainRetentionAuditReport(x.Report),
		Outcome:    RetentionPolicyOutcome(x.Outcome),
		Errors:     append([]string(nil), x.Errors...),
	}
}

// fromDomainRetentionPolicyRequest maps copied cleanup criteria and optional reviewed evidence.
func fromDomainRetentionPolicyRequest(x d.RetentionPolicyRequest) RetentionPolicyRequest {
	out := RetentionPolicyRequest{
		FrozenPlan:             toolx.MapPtr(x.FrozenPlan, fromDomainRetentionFrozenPlan),
		CommandName:            x.CommandName,
		RetentionDays:          x.RetentionDays,
		DerivedEndDateBoundary: x.DerivedEndDateBoundary,
		DryRun:                 x.DryRun,
		AutoConfirm:            x.AutoConfirm,
		Automation:             x.Automation,
		OutputMode:             x.OutputMode,
		Selection:              fromDomainProcessInstanceFilter(x.Selection),
		BatchSize:              x.BatchSize,
		Limit:                  x.Limit,
		Workers:                x.Workers,
		NoWait:                 x.NoWait,
		NoStateCheck:           x.NoStateCheck,
		Force:                  x.Force,
		FailFast:               x.FailFast,
		NoWorkerLimit:          x.NoWorkerLimit,
		ReportFile:             x.ReportFile,
		ReportFormat:           x.ReportFormat,
		StartedAt:              x.StartedAt,
		Progress:               fromDomainProgressFunc(x.Progress),
	}
	if x.DiscoveredKeys != nil {
		out.DiscoveredKeys = append(typex.Keys{}, x.DiscoveredKeys...)
	}
	return out
}

// fromDomainRetentionDiscoveryResult preserves optional completed selection provenance.
func fromDomainRetentionDiscoveryResult(x d.RetentionDiscoveryResult) RetentionDiscoveryResult {
	return RetentionDiscoveryResult{
		Selection:              toolx.MapPtr(x.Selection, fromDomainRepairSelection),
		Status:                 WorkflowStepStatus(x.Status),
		RetentionDays:          x.RetentionDays,
		DerivedEndDateBoundary: x.DerivedEndDateBoundary,
		Filters:                fromDomainProcessInstanceFilter(x.Filters),
		SeedKeys:               append([]string(nil), x.SeedKeys...),
		Count:                  x.Count,
		Notices:                toolx.MapSlice(x.Notices, fromDomainRetentionWorkflowNotice),
		Errors:                 append([]string(nil), x.Errors...),
	}
}

func fromDomainRetentionDeletePlan(x d.RetentionDeletePlan) RetentionDeletePlan {
	return RetentionDeletePlan{
		Status:                WorkflowStepStatus(x.Status),
		SeedKeys:              append([]string(nil), x.SeedKeys...),
		ResolvedRootKeys:      append([]string(nil), x.ResolvedRootKeys...),
		AffectedKeys:          append([]string(nil), x.AffectedKeys...),
		TenantEvidence:        fromDomainOpsTenantEvidence(x.TenantEvidence),
		DuplicateKeys:         append([]string(nil), x.DuplicateKeys...),
		FinalStateItems:       toolx.MapSlice(x.FinalStateItems, fromDomainProcessInstance),
		NonFinalAffectedItems: toolx.MapSlice(x.NonFinalAffectedItems, fromDomainProcessInstance),
		SkippedSeedKeys:       append([]string(nil), x.SkippedSeedKeys...),
		SkippedNonFinalRoots:  toolx.MapSlice(x.SkippedNonFinalRoots, fromDomainProcessInstance),
		MissingAncestors:      toolx.MapSlice(x.MissingAncestors, fromDomainMissingAncestor),
		TraversalWarnings:     append([]string(nil), x.TraversalWarnings...),
		RequiresConfirmation:  x.RequiresConfirmation,
		Errors:                append([]string(nil), x.Errors...),
	}
}

func fromDomainRetentionDeletionResult(x d.RetentionDeletionResult) RetentionDeletionResult {
	return RetentionDeletionResult{
		Status:            WorkflowStepStatus(x.Status),
		SubmittedRootKeys: append([]string(nil), x.SubmittedRootKeys...),
		Items:             toolx.MapSlice(x.Items, fromDomainDeleteReport),
		Submitted:         x.Submitted,
		Confirmed:         x.Confirmed,
		NoWait:            x.NoWait,
		Errors:            append([]string(nil), x.Errors...),
	}
}

func fromDomainRetentionAuditReport(x d.RetentionAuditReport) RetentionAuditReport {
	return RetentionAuditReport{
		SchemaVersion:          x.SchemaVersion,
		CommandName:            x.CommandName,
		StartedAt:              x.StartedAt,
		FinishedAt:             x.FinishedAt,
		Duration:               x.Duration,
		DryRun:                 x.DryRun,
		C8voltVersion:          x.C8voltVersion,
		CamundaVersion:         x.CamundaVersion,
		ProfileIdentity:        x.ProfileIdentity,
		TenantID:               x.TenantID,
		TenantContext:          fromDomainTenantContextPtr(x.TenantContext),
		RetentionDays:          x.RetentionDays,
		DerivedEndDateBoundary: x.DerivedEndDateBoundary,
		SelectionFilters:       fromDomainProcessInstanceFilter(x.SelectionFilters),
		Discovery:              fromDomainRetentionDiscoveryResult(x.Discovery),
		DeletePlan:             fromDomainRetentionDeletePlan(x.DeletePlan),
		Deletion:               fromDomainRetentionDeletionResult(x.Deletion),
		DeleteRequested:        x.DeleteRequested,
		AutoConfirm:            x.AutoConfirm,
		Automation:             x.Automation,
		NoWait:                 x.NoWait,
		NoStateCheck:           x.NoStateCheck,
		Force:                  x.Force,
		FailFast:               x.FailFast,
		NoWorkerLimit:          x.NoWorkerLimit,
		Errors:                 append([]string(nil), x.Errors...),
		Outcome:                RetentionPolicyOutcome(x.Outcome),
	}
}

func fromDomainRetentionWorkflowNotice(x d.RetentionWorkflowNotice) RetentionWorkflowNotice {
	return RetentionWorkflowNotice{
		Code:     x.Code,
		Severity: x.Severity,
		Message:  x.Message,
		Details:  toolx.CopyMap(x.Details),
	}
}

// toDomainIncidentPurgeRequest maps the public purge request to the service contract.
func toDomainIncidentPurgeRequest(x IncidentPurgeRequest) d.IncidentPurgeRequest {
	out := d.IncidentPurgeRequest{
		CommandName:   x.CommandName,
		DryRun:        x.DryRun,
		AutoConfirm:   x.AutoConfirm,
		Automation:    x.Automation,
		OutputMode:    x.OutputMode,
		Selection:     toDomainIncidentFilter(x.Selection),
		BatchSize:     x.BatchSize,
		Limit:         x.Limit,
		Workers:       x.Workers,
		FailFast:      x.FailFast,
		NoWorkerLimit: x.NoWorkerLimit,
		NoWait:        x.NoWait,
		Force:         x.Force,
		ReportFile:    x.ReportFile,
		ReportFormat:  x.ReportFormat,
		DiscoveredScopeStatus: d.DiscoveryScopeStatus{
			Complete:         x.DiscoveredScopeStatus.Complete,
			Limited:          x.DiscoveredScopeStatus.Limited,
			Limit:            x.DiscoveredScopeStatus.Limit,
			BatchSize:        x.DiscoveredScopeStatus.BatchSize,
			Pages:            x.DiscoveredScopeStatus.Pages,
			CandidatesSeen:   x.DiscoveredScopeStatus.CandidatesSeen,
			CandidatesFrozen: x.DiscoveredScopeStatus.CandidatesFrozen,
		},
		StartedAt: x.StartedAt,
		Progress:  toDomainProgressFunc(x.Progress),
	}
	if x.DiscoveredCandidateProcessInstanceKeys != nil {
		out.DiscoveredCandidateProcessInstanceKeys = append(typex.Keys{}, x.DiscoveredCandidateProcessInstanceKeys...)
	}
	if x.DiscoveredIncidentKeys != nil {
		out.DiscoveredIncidentKeys = append(typex.Keys{}, x.DiscoveredIncidentKeys...)
	}
	out.DiscoveredIncidentCount = x.DiscoveredIncidentCount
	return out
}

// fromDomainIncidentPurgeResult maps the service result to the public facade model.
func fromDomainIncidentPurgeResult(x d.IncidentPurgeResult) IncidentPurgeResult {
	return IncidentPurgeResult{
		Request:    fromDomainIncidentPurgeRequest(x.Request),
		Discovery:  fromDomainIncidentDiscoveryResult(x.Discovery),
		DeletePlan: fromDomainIncidentPurgeDeletePlan(x.DeletePlan),
		Deletion:   fromDomainIncidentPurgeDeletionResult(x.Deletion),
		Report:     fromDomainIncidentPurgeReport(x.Report),
		Outcome:    IncidentPurgeOutcome(x.Outcome),
		Errors:     append([]string(nil), x.Errors...),
		Notices:    toolx.MapSlice(x.Notices, fromDomainIncidentPurgeWorkflowNotice),
	}
}

// fromDomainIncidentPurgeRequest maps a service request back to public output.
func fromDomainIncidentPurgeRequest(x d.IncidentPurgeRequest) IncidentPurgeRequest {
	out := IncidentPurgeRequest{
		CommandName:           x.CommandName,
		DryRun:                x.DryRun,
		AutoConfirm:           x.AutoConfirm,
		Automation:            x.Automation,
		OutputMode:            x.OutputMode,
		Selection:             fromDomainIncidentFilter(x.Selection),
		BatchSize:             x.BatchSize,
		Limit:                 x.Limit,
		Workers:               x.Workers,
		FailFast:              x.FailFast,
		NoWorkerLimit:         x.NoWorkerLimit,
		NoWait:                x.NoWait,
		Force:                 x.Force,
		ReportFile:            x.ReportFile,
		ReportFormat:          x.ReportFormat,
		DiscoveredScopeStatus: fromDomainDiscoveryScopeStatus(x.DiscoveredScopeStatus),
		StartedAt:             x.StartedAt,
		Progress:              fromDomainProgressFunc(x.Progress),
	}
	if x.DiscoveredCandidateProcessInstanceKeys != nil {
		out.DiscoveredCandidateProcessInstanceKeys = append(typex.Keys{}, x.DiscoveredCandidateProcessInstanceKeys...)
	}
	if x.DiscoveredIncidentKeys != nil {
		out.DiscoveredIncidentKeys = append(typex.Keys{}, x.DiscoveredIncidentKeys...)
	}
	out.DiscoveredIncidentCount = x.DiscoveredIncidentCount
	return out
}

// fromDomainIncidentDiscoveryResult maps discovery details to the public model.
func fromDomainIncidentDiscoveryResult(x d.IncidentDiscoveryResult) IncidentDiscoveryResult {
	return IncidentDiscoveryResult{
		DiscoveryScopeStatus:                  fromDomainDiscoveryScopeStatus(x.DiscoveryScopeStatus),
		Status:                                WorkflowStepStatus(x.Status),
		Filters:                               fromDomainIncidentFilter(x.Filters),
		CandidateIncidents:                    toolx.MapSlice(x.CandidateIncidents, fromDomainIncidentDetail),
		IncidentKeys:                          append(typex.Keys{}, x.IncidentKeys...),
		CandidateProcessInstanceKeys:          append(typex.Keys{}, x.CandidateProcessInstanceKeys...),
		DuplicateCandidateProcessInstanceKeys: append(typex.Keys{}, x.DuplicateCandidateProcessInstanceKeys...),
		SkippedIncidents:                      toolx.MapSlice(x.SkippedIncidents, fromDomainIncidentPurgeSkippedIncident),
		IncidentCount:                         x.IncidentCount,
		CandidateProcessInstanceCount:         x.CandidateProcessInstanceCount,
		Notices:                               toolx.MapSlice(x.Notices, fromDomainIncidentPurgeWorkflowNotice),
		Errors:                                append([]string(nil), x.Errors...),
	}
}

// fromDomainIncidentPurgeSkippedIncident maps skipped incident metadata to public output.
func fromDomainIncidentPurgeSkippedIncident(x d.IncidentPurgeSkippedIncident) IncidentPurgeSkippedIncident {
	return IncidentPurgeSkippedIncident{
		Incident: fromDomainIncidentDetail(x.Incident),
		Reason:   x.Reason,
	}
}

// fromDomainIncidentPurgeDeletePlan maps the service delete plan to the public model.
func fromDomainIncidentPurgeDeletePlan(x d.IncidentPurgeDeletePlan) IncidentPurgeDeletePlan {
	return IncidentPurgeDeletePlan{
		Status:                                WorkflowStepStatus(x.Status),
		CandidateProcessInstanceKeys:          append(typex.Keys{}, x.CandidateProcessInstanceKeys...),
		ResolvedRootKeys:                      append(typex.Keys{}, x.ResolvedRootKeys...),
		AffectedKeys:                          append(typex.Keys{}, x.AffectedKeys...),
		TenantEvidence:                        fromDomainOpsTenantEvidence(x.TenantEvidence),
		DuplicateCandidateProcessInstanceKeys: append(typex.Keys{}, x.DuplicateCandidateProcessInstanceKeys...),
		DuplicateResolvedRootKeys:             append(typex.Keys{}, x.DuplicateResolvedRootKeys...),
		FinalStateItems:                       toolx.MapSlice(x.FinalStateItems, fromDomainProcessInstance),
		NonFinalAffectedItems:                 toolx.MapSlice(x.NonFinalAffectedItems, fromDomainProcessInstance),
		MissingAncestors:                      toolx.MapSlice(x.MissingAncestors, fromDomainMissingAncestor),
		TraversalWarnings:                     append([]string(nil), x.TraversalWarnings...),
		RequiresConfirmation:                  x.RequiresConfirmation,
		Errors:                                append([]string(nil), x.Errors...),
	}
}

// fromDomainIncidentPurgeDeletionResult maps deletion submission results to the public model.
func fromDomainIncidentPurgeDeletionResult(x d.IncidentPurgeDeletionResult) IncidentPurgeDeletionResult {
	return IncidentPurgeDeletionResult{
		Status:            WorkflowStepStatus(x.Status),
		SubmittedRootKeys: append(typex.Keys{}, x.SubmittedRootKeys...),
		Items:             toolx.MapSlice(x.Items, fromDomainDeleteReport),
		Submitted:         x.Submitted,
		Confirmed:         x.Confirmed,
		NoWait:            x.NoWait,
		Errors:            append([]string(nil), x.Errors...),
	}
}

// fromDomainIncidentPurgeReport maps the service audit model to public output.
func fromDomainIncidentPurgeReport(x d.IncidentPurgeReport) IncidentPurgeReport {
	return IncidentPurgeReport{
		SchemaVersion:    x.SchemaVersion,
		CommandName:      x.CommandName,
		StartedAt:        x.StartedAt,
		FinishedAt:       x.FinishedAt,
		Duration:         x.Duration,
		DryRun:           x.DryRun,
		C8voltVersion:    x.C8voltVersion,
		CamundaVersion:   x.CamundaVersion,
		ProfileIdentity:  x.ProfileIdentity,
		TenantID:         x.TenantID,
		TenantContext:    fromDomainTenantContextPtr(x.TenantContext),
		SelectionFilters: fromDomainIncidentFilter(x.SelectionFilters),
		Discovery:        fromDomainIncidentDiscoveryResult(x.Discovery),
		DeletePlan:       fromDomainIncidentPurgeDeletePlan(x.DeletePlan),
		Deletion:         fromDomainIncidentPurgeDeletionResult(x.Deletion),
		DeleteRequested:  x.DeleteRequested,
		AutoConfirm:      x.AutoConfirm,
		Automation:       x.Automation,
		NoWait:           x.NoWait,
		Force:            x.Force,
		FailFast:         x.FailFast,
		NoWorkerLimit:    x.NoWorkerLimit,
		Errors:           append([]string(nil), x.Errors...),
		Notices:          toolx.MapSlice(x.Notices, fromDomainIncidentPurgeWorkflowNotice),
		Outcome:          IncidentPurgeOutcome(x.Outcome),
	}
}

// fromDomainIncidentPurgeWorkflowNotice maps structured workflow notices to public output.
func fromDomainIncidentPurgeWorkflowNotice(x d.IncidentPurgeWorkflowNotice) IncidentPurgeWorkflowNotice {
	return IncidentPurgeWorkflowNotice{
		Code:     x.Code,
		Severity: x.Severity,
		Message:  x.Message,
		Details:  toolx.CopyMap(x.Details),
	}
}

// toDomainRepairRequest maps public repair controls to the service request model.
func toDomainRepairRequest(x RepairRequest) d.OpsRepairRequest {
	return d.OpsRepairRequest{
		FrozenPlan:               toolx.MapPtr(x.FrozenPlan, toDomainRepairFrozenPlan),
		CommandName:              x.CommandName,
		Target:                   d.OpsRepairTarget(x.Target),
		DiscoveryMode:            d.OpsRepairDiscoveryMode(x.DiscoveryMode),
		InputKeys:                append(typex.Keys{}, x.InputKeys...),
		IncidentSelection:        toDomainIncidentFilter(x.IncidentSelection),
		ProcessInstanceSelection: toDomainProcessInstanceFilter(x.ProcessInstanceSelection),
		DirectIncidentsOnly:      x.DirectIncidentsOnly,
		BatchSize:                x.BatchSize,
		Limit:                    x.Limit,
		Workers:                  x.Workers,
		FailFast:                 x.FailFast,
		NoWorkerLimit:            x.NoWorkerLimit,
		DryRun:                   x.DryRun,
		AutoConfirm:              x.AutoConfirm,
		Automation:               x.Automation,
		NoWait:                   x.NoWait,
		OutputMode:               x.OutputMode,
		Variables:                copyRepairVariables(x.Variables),
		VariablesFile:            x.VariablesFile,
		RequestedRetries:         toolx.CopyPtr(x.RequestedRetries),
		RequestedJobTimeout:      x.RequestedJobTimeout,
		ReportFile:               x.ReportFile,
		ReportFormat:             x.ReportFormat,
		StartedAt:                x.StartedAt,
		Progress:                 toDomainProgressFunc(x.Progress),
	}
}

// fromDomainRepairResult maps the service repair result to the public facade model.
func fromDomainRepairResult(x d.OpsRepairResult) RepairResult {
	return RepairResult{
		FrozenPlan:       toolx.MapPtr(x.FrozenPlan, fromDomainRepairFrozenPlan),
		Request:          fromDomainRepairRequest(x.Request),
		FrozenSet:        fromDomainRepairFrozenSet(x.FrozenSet),
		Plan:             toolx.MapSlice(x.Plan, fromDomainRepairPlanItem),
		VariableUpdates:  toolx.MapSlice(x.VariableUpdates, fromDomainRepairVariableScopeUpdate),
		JobApplicability: toolx.MapSlice(x.JobApplicability, fromDomainRepairJobApplicability),
		Remaining:        fromDomainRepairRemainingIncidentSummary(x.Remaining),
		Report:           fromDomainRepairAuditReport(x.Report),
		Outcome:          RepairOutcome(x.Outcome),
		Errors:           append([]string(nil), x.Errors...),
		Notices:          toolx.MapSlice(x.Notices, fromDomainRepairNotice),
	}
}

// fromDomainRepairRequest maps a service repair request back to public output.
func fromDomainRepairRequest(x d.OpsRepairRequest) RepairRequest {
	return RepairRequest{
		FrozenPlan:               toolx.MapPtr(x.FrozenPlan, fromDomainRepairFrozenPlan),
		CommandName:              x.CommandName,
		Target:                   RepairTarget(x.Target),
		DiscoveryMode:            RepairDiscoveryMode(x.DiscoveryMode),
		InputKeys:                append(typex.Keys{}, x.InputKeys...),
		IncidentSelection:        fromDomainIncidentFilter(x.IncidentSelection),
		ProcessInstanceSelection: fromDomainProcessInstanceFilter(x.ProcessInstanceSelection),
		DirectIncidentsOnly:      x.DirectIncidentsOnly,
		BatchSize:                x.BatchSize,
		Limit:                    x.Limit,
		Workers:                  x.Workers,
		FailFast:                 x.FailFast,
		NoWorkerLimit:            x.NoWorkerLimit,
		DryRun:                   x.DryRun,
		AutoConfirm:              x.AutoConfirm,
		Automation:               x.Automation,
		NoWait:                   x.NoWait,
		OutputMode:               x.OutputMode,
		Variables:                copyRepairVariables(x.Variables),
		VariablesFile:            x.VariablesFile,
		RequestedRetries:         toolx.CopyPtr(x.RequestedRetries),
		RequestedJobTimeout:      x.RequestedJobTimeout,
		ReportFile:               x.ReportFile,
		ReportFormat:             x.ReportFormat,
		StartedAt:                x.StartedAt,
		Progress:                 fromDomainProgressFunc(x.Progress),
	}
}

// fromDomainRepairFrozenSet maps frozen repair targets to public output.
func fromDomainRepairFrozenSet(x d.OpsRepairFrozenSet) RepairFrozenSet {
	return RepairFrozenSet{
		Selection:                  toolx.MapPtr(x.Selection, fromDomainRepairSelection),
		DiscoveryScopeStatus:       fromDomainDiscoveryScopeStatus(x.DiscoveryScopeStatus),
		Status:                     WorkflowStepStatus(x.Status),
		Target:                     RepairTarget(x.Target),
		DiscoveryMode:              RepairDiscoveryMode(x.DiscoveryMode),
		InputKeys:                  append(typex.Keys{}, x.InputKeys...),
		IncidentKeys:               append(typex.Keys{}, x.IncidentKeys...),
		ProcessInstanceKeys:        append(typex.Keys{}, x.ProcessInstanceKeys...),
		SkippedProcessInstanceKeys: append(typex.Keys{}, x.SkippedProcessInstanceKeys...),
		RootProcessKeys:            append(typex.Keys{}, x.RootProcessKeys...),
		JobKeys:                    append(typex.Keys{}, x.JobKeys...),
		VariableScopes:             append(typex.Keys{}, x.VariableScopes...),
		TenantEvidence:             fromDomainOpsTenantEvidence(x.TenantEvidence),
		OriginalIncidents:          toolx.MapSlice(x.OriginalIncidents, fromDomainIncidentDetail),
		IncidentFilters:            fromDomainIncidentFilter(x.IncidentFilters),
		ProcessFilters:             fromDomainProcessInstanceFilter(x.ProcessFilters),
		Errors:                     append([]string(nil), x.Errors...),
	}
}

// fromDomainRepairPlanItem maps one service repair plan row to public output.
func fromDomainRepairPlanItem(x d.OpsRepairPlanItem) RepairPlanItem {
	return RepairPlanItem{
		IncidentKey:            x.IncidentKey,
		ProcessInstanceKey:     x.ProcessInstanceKey,
		RootProcessInstanceKey: x.RootProcessInstanceKey,
		JobKey:                 x.JobKey,
		VariableScopeKey:       x.VariableScopeKey,
		RequestedVariableNames: append([]string(nil), x.RequestedVariableNames...),
		RequestedRetries:       toolx.CopyPtr(x.RequestedRetries),
		RequestedTimeout:       x.RequestedTimeout,
		VariableUpdateStatus:   WorkflowStepStatus(x.VariableUpdateStatus),
		RetryUpdateStatus:      WorkflowStepStatus(x.RetryUpdateStatus),
		TimeoutUpdateStatus:    WorkflowStepStatus(x.TimeoutUpdateStatus),
		ResolutionStatus:       WorkflowStepStatus(x.ResolutionStatus),
		ConfirmationStatus:     WorkflowStepStatus(x.ConfirmationStatus),
		Notices:                toolx.MapSlice(x.Notices, fromDomainRepairNotice),
		Errors:                 append([]string(nil), x.Errors...),
	}
}

// fromDomainRepairVariableScopeUpdate maps one variable scope update result to public output.
func fromDomainRepairVariableScopeUpdate(x d.OpsRepairVariableScopeUpdate) RepairVariableScopeUpdate {
	return RepairVariableScopeUpdate{
		ScopeKey:              x.ScopeKey,
		VariableNames:         append([]string(nil), x.VariableNames...),
		Payload:               copyRepairVariables(x.Payload),
		DependentIncidentKeys: append(typex.Keys{}, x.DependentIncidentKeys...),
		Status:                WorkflowStepStatus(x.Status),
		Errors:                append([]string(nil), x.Errors...),
	}
}

// fromDomainRepairJobApplicability maps one job repair applicability decision to public output.
func fromDomainRepairJobApplicability(x d.OpsRepairJobApplicability) RepairJobApplicability {
	return RepairJobApplicability{
		IncidentKey:        x.IncidentKey,
		JobKey:             x.JobKey,
		RetryStatus:        WorkflowStepStatus(x.RetryStatus),
		TimeoutStatus:      WorkflowStepStatus(x.TimeoutStatus),
		Reason:             x.Reason,
		RequestedRetries:   toolx.CopyPtr(x.RequestedRetries),
		RequestedTimeout:   x.RequestedTimeout,
		UnsupportedVersion: x.UnsupportedVersion,
	}
}

// fromDomainRepairRemainingIncidentSummary maps post-repair incident context to public output.
func fromDomainRepairRemainingIncidentSummary(x d.OpsRepairRemainingIncidentSummary) RepairRemainingIncidentSummary {
	return RepairRemainingIncidentSummary{
		Status:     WorkflowStepStatus(x.Status),
		ActiveKeys: append(typex.Keys{}, x.ActiveKeys...),
		Incidents:  toolx.MapSlice(x.Incidents, fromDomainIncidentDetail),
		Checked:    x.Checked,
		Errors:     append([]string(nil), x.Errors...),
	}
}

// fromDomainRepairAuditReport maps the service repair audit model to public output.
func fromDomainRepairAuditReport(x d.OpsRepairAuditReport) RepairAuditReport {
	return RepairAuditReport{
		SchemaVersion:    x.SchemaVersion,
		CommandName:      x.CommandName,
		StartedAt:        x.StartedAt,
		FinishedAt:       x.FinishedAt,
		Duration:         x.Duration,
		DryRun:           x.DryRun,
		C8voltVersion:    x.C8voltVersion,
		CamundaVersion:   x.CamundaVersion,
		ProfileIdentity:  x.ProfileIdentity,
		TenantID:         x.TenantID,
		TenantContext:    fromDomainTenantContextPtr(x.TenantContext),
		Request:          fromDomainRepairRequest(x.Request),
		FrozenSet:        fromDomainRepairFrozenSet(x.FrozenSet),
		Plan:             toolx.MapSlice(x.Plan, fromDomainRepairPlanItem),
		VariableUpdates:  toolx.MapSlice(x.VariableUpdates, fromDomainRepairVariableScopeUpdate),
		JobApplicability: toolx.MapSlice(x.JobApplicability, fromDomainRepairJobApplicability),
		Remaining:        fromDomainRepairRemainingIncidentSummary(x.Remaining),
		AutoConfirm:      x.AutoConfirm,
		Automation:       x.Automation,
		NoWait:           x.NoWait,
		FailFast:         x.FailFast,
		NoWorkerLimit:    x.NoWorkerLimit,
		Errors:           append([]string(nil), x.Errors...),
		Notices:          toolx.MapSlice(x.Notices, fromDomainRepairNotice),
		Outcome:          RepairOutcome(x.Outcome),
	}
}

// fromDomainRepairNotice maps structured repair notices to public output.
func fromDomainRepairNotice(x d.OpsRepairWorkflowNotice) RepairNotice {
	return RepairNotice{
		Code:     x.Code,
		Severity: x.Severity,
		Message:  x.Message,
		Details:  toolx.CopyMap(x.Details),
	}
}

// toDomainAllProcessDefinitionsPurgeRequest maps the public purge request to the service contract.
func toDomainAllProcessDefinitionsPurgeRequest(x AllProcessDefinitionsPurgeRequest) d.AllProcessDefinitionsPurgeRequest {
	out := d.AllProcessDefinitionsPurgeRequest{
		SkipListeners: x.SkipListeners,
		ApprovedPlan:  toDomainAllProcessDefinitionsPurgeApproval(x.ApprovedPlan),
		CommandName:   x.CommandName,
		DryRun:        x.DryRun,
		AutoConfirm:   x.AutoConfirm,
		Automation:    x.Automation,
		OutputMode:    x.OutputMode,
		Selection:     toDomainProcessDefinitionSelection(x.Selection),
		BatchSize:     x.BatchSize,
		Limit:         x.Limit,
		Workers:       x.Workers,
		FailFast:      x.FailFast,
		NoWorkerLimit: x.NoWorkerLimit,
		NoWait:        x.NoWait,
		Force:         x.Force,
		ReportFile:    x.ReportFile,
		ReportFormat:  x.ReportFormat,
		DiscoveredScopeStatus: d.DiscoveryScopeStatus{
			Complete:         x.DiscoveredScopeStatus.Complete,
			Limited:          x.DiscoveredScopeStatus.Limited,
			Limit:            x.DiscoveredScopeStatus.Limit,
			BatchSize:        x.DiscoveredScopeStatus.BatchSize,
			Pages:            x.DiscoveredScopeStatus.Pages,
			CandidatesSeen:   x.DiscoveredScopeStatus.CandidatesSeen,
			CandidatesFrozen: x.DiscoveredScopeStatus.CandidatesFrozen,
		},
		StartedAt: x.StartedAt,
		Progress:  toDomainProgressFunc(x.Progress),
	}
	if x.DiscoveredCandidateProcessDefinitionKeys != nil {
		out.DiscoveredCandidateProcessDefinitionKeys = append(typex.Keys{}, x.DiscoveredCandidateProcessDefinitionKeys...)
	}
	return out
}

// fromDomainAllProcessDefinitionsPurgeResult maps the service result to the public facade model.
func fromDomainAllProcessDefinitionsPurgeResult(x d.AllProcessDefinitionsPurgeResult) AllProcessDefinitionsPurgeResult {
	return AllProcessDefinitionsPurgeResult{
		ApprovedPlan: fromDomainAllProcessDefinitionsPurgeApproval(x.ApprovedPlan),
		Listeners:    toolx.MapPtr(x.Listeners, fromDomainPurgeListenerReport),
		Request:      fromDomainAllProcessDefinitionsPurgeRequest(x.Request),
		Discovery:    fromDomainProcessDefinitionDiscoveryResult(x.Discovery),
		DeletePlan:   fromDomainAllProcessDefinitionsPurgeDeletePlan(x.DeletePlan),
		Deletion:     fromDomainAllProcessDefinitionsPurgeDeletionResult(x.Deletion),
		Report:       fromDomainAllProcessDefinitionsPurgeReport(x.Report),
		Outcome:      AllProcessDefinitionsPurgeOutcome(x.Outcome),
		Errors:       append([]string(nil), x.Errors...),
		Notices:      toolx.MapSlice(x.Notices, fromDomainAllProcessDefinitionsPurgeNotice),
	}
}

// fromDomainAllProcessDefinitionsPurgeRequest maps a service request back to public output.
func fromDomainAllProcessDefinitionsPurgeRequest(x d.AllProcessDefinitionsPurgeRequest) AllProcessDefinitionsPurgeRequest {
	out := AllProcessDefinitionsPurgeRequest{
		SkipListeners:         x.SkipListeners,
		ApprovedPlan:          fromDomainAllProcessDefinitionsPurgeApproval(x.ApprovedPlan),
		CommandName:           x.CommandName,
		DryRun:                x.DryRun,
		AutoConfirm:           x.AutoConfirm,
		Automation:            x.Automation,
		OutputMode:            x.OutputMode,
		Selection:             fromDomainProcessDefinitionSelection(x.Selection),
		BatchSize:             x.BatchSize,
		Limit:                 x.Limit,
		Workers:               x.Workers,
		FailFast:              x.FailFast,
		NoWorkerLimit:         x.NoWorkerLimit,
		NoWait:                x.NoWait,
		Force:                 x.Force,
		ReportFile:            x.ReportFile,
		ReportFormat:          x.ReportFormat,
		DiscoveredScopeStatus: fromDomainDiscoveryScopeStatus(x.DiscoveredScopeStatus),
		StartedAt:             x.StartedAt,
		Progress:              fromDomainProgressFunc(x.Progress),
	}
	if x.DiscoveredCandidateProcessDefinitionKeys != nil {
		out.DiscoveredCandidateProcessDefinitionKeys = append(typex.Keys{}, x.DiscoveredCandidateProcessDefinitionKeys...)
	}
	return out
}

// fromDomainProcessDefinitionDiscoveryResult maps discovery details to the public model.
func fromDomainProcessDefinitionDiscoveryResult(x d.ProcessDefinitionDiscoveryResult) ProcessDefinitionDiscoveryResult {
	return ProcessDefinitionDiscoveryResult{
		DiscoveryScopeStatus:                    fromDomainDiscoveryScopeStatus(x.DiscoveryScopeStatus),
		Status:                                  WorkflowStepStatus(x.Status),
		Filters:                                 fromDomainProcessDefinitionSelection(x.Filters),
		CandidateProcessDefinitionKeys:          append(typex.Keys{}, x.CandidateProcessDefinitionKeys...),
		CandidateProcessDefinitions:             toolx.MapSlice(x.CandidateProcessDefinitions, fromDomainProcessDefinition),
		DuplicateCandidateProcessDefinitionKeys: append(typex.Keys{}, x.DuplicateCandidateProcessDefinitionKeys...),
		CandidateProcessDefinitionCount:         x.CandidateProcessDefinitionCount,
		LatestOnly:                              x.LatestOnly,
		Notices:                                 toolx.MapSlice(x.Notices, fromDomainAllProcessDefinitionsPurgeNotice),
		Errors:                                  append([]string(nil), x.Errors...),
	}
}

// fromDomainAllProcessDefinitionsPurgeDeletePlan maps the service delete plan to the public model.
func fromDomainAllProcessDefinitionsPurgeDeletePlan(x d.AllProcessDefinitionsPurgeDeletePlan) AllProcessDefinitionsPurgeDeletePlan {
	return AllProcessDefinitionsPurgeDeletePlan{
		Status:                                  WorkflowStepStatus(x.Status),
		CandidateProcessDefinitionKeys:          append(typex.Keys{}, x.CandidateProcessDefinitionKeys...),
		Items:                                   toolx.MapSlice(x.Items, fromDomainDeleteProcessDefinitionPlanItem),
		TenantEvidence:                          fromDomainOpsTenantEvidence(x.TenantEvidence),
		DuplicateCandidateProcessDefinitionKeys: append(typex.Keys{}, x.DuplicateCandidateProcessDefinitionKeys...),
		AffectedProcessInstanceCount:            x.AffectedProcessInstanceCount,
		ActiveProcessInstanceCount:              x.ActiveProcessInstanceCount,
		SuspendedProcessInstanceCount:           x.SuspendedProcessInstanceCount,
		SuspendedCountSupported:                 x.SuspendedCountSupported,
		UnfinishedProcessInstanceCount:          x.UnfinishedProcessInstanceCount,
		RequiresConfirmation:                    x.RequiresConfirmation,
		RequiresForce:                           x.RequiresForce,
		Errors:                                  append([]string(nil), x.Errors...),
	}
}

// fromDomainAllProcessDefinitionsPurgeDeletionResult maps deletion submission results to the public model.
func fromDomainAllProcessDefinitionsPurgeDeletionResult(x d.AllProcessDefinitionsPurgeDeletionResult) AllProcessDefinitionsPurgeDeletionResult {
	return AllProcessDefinitionsPurgeDeletionResult{
		HistoryStarted:                 x.HistoryStarted,
		HistoryStatus:                  WorkflowStepStatus(x.HistoryStatus),
		Status:                         WorkflowStepStatus(x.Status),
		SubmittedProcessDefinitionKeys: append(typex.Keys{}, x.SubmittedProcessDefinitionKeys...),
		Items:                          toolx.MapSlice(x.Items, fromDomainResourceDeleteReport),
		Submitted:                      x.Submitted,
		Confirmed:                      x.Confirmed,
		NoWait:                         x.NoWait,
		Errors:                         append([]string(nil), x.Errors...),
	}
}

// fromDomainAllProcessDefinitionsPurgeReport maps the service audit model to public output.
func fromDomainAllProcessDefinitionsPurgeReport(x d.AllProcessDefinitionsPurgeReport) AllProcessDefinitionsPurgeReport {
	return AllProcessDefinitionsPurgeReport{
		SkipListeners:    x.SkipListeners,
		Listeners:        toolx.MapPtr(x.Listeners, fromDomainPurgeListenerReport),
		SchemaVersion:    x.SchemaVersion,
		CommandName:      x.CommandName,
		StartedAt:        x.StartedAt,
		FinishedAt:       x.FinishedAt,
		Duration:         x.Duration,
		DryRun:           x.DryRun,
		C8voltVersion:    x.C8voltVersion,
		CamundaVersion:   x.CamundaVersion,
		ProfileIdentity:  x.ProfileIdentity,
		TenantID:         x.TenantID,
		TenantContext:    fromDomainTenantContextPtr(x.TenantContext),
		SelectionFilters: fromDomainProcessDefinitionSelection(x.SelectionFilters),
		Discovery:        fromDomainProcessDefinitionDiscoveryResult(x.Discovery),
		DeletePlan:       fromDomainAllProcessDefinitionsPurgeDeletePlan(x.DeletePlan),
		Deletion:         fromDomainAllProcessDefinitionsPurgeDeletionResult(x.Deletion),
		AutoConfirm:      x.AutoConfirm,
		Automation:       x.Automation,
		NoWait:           x.NoWait,
		Force:            x.Force,
		FailFast:         x.FailFast,
		NoWorkerLimit:    x.NoWorkerLimit,
		Errors:           append([]string(nil), x.Errors...),
		Notices:          toolx.MapSlice(x.Notices, fromDomainAllProcessDefinitionsPurgeNotice),
		Outcome:          AllProcessDefinitionsPurgeOutcome(x.Outcome),
	}
}

// fromDomainAllProcessDefinitionsPurgeNotice maps structured workflow notices to public output.
func fromDomainAllProcessDefinitionsPurgeNotice(x d.AllProcessDefinitionsPurgeWorkflowNotice) AllProcessDefinitionsPurgeNotice {
	return AllProcessDefinitionsPurgeNotice{
		Code:     x.Code,
		Severity: x.Severity,
		Message:  x.Message,
		Details:  toolx.CopyMap(x.Details),
	}
}

// toDomainIncidentFilter maps public incident selection flags to the service filter.
func toDomainIncidentFilter(x incident.Filter) d.IncidentFilter {
	return d.IncidentFilter{
		Keys:                   append([]string(nil), x.Keys...),
		State:                  x.State,
		ErrorType:              x.ErrorType,
		ErrorMessage:           x.ErrorMessage,
		ProcessInstanceKey:     x.ProcessInstanceKey,
		RootProcessInstanceKey: x.RootProcessInstanceKey,
		ProcessDefinitionKey:   x.ProcessDefinitionKey,
		ProcessDefinitionId:    x.ProcessDefinitionId,
		ElementId:              x.ElementId,
		ElementInstanceKey:     x.ElementInstanceKey,
		CreationTimeAfter:      x.CreationTimeAfter,
		CreationTimeBefore:     x.CreationTimeBefore,
	}
}

// fromDomainIncidentFilter maps service incident filters to the public model.
func fromDomainIncidentFilter(x d.IncidentFilter) incident.Filter {
	return incident.Filter{
		Keys:                   append([]string(nil), x.Keys...),
		State:                  x.State,
		ErrorType:              x.ErrorType,
		ErrorMessage:           x.ErrorMessage,
		ProcessInstanceKey:     x.ProcessInstanceKey,
		RootProcessInstanceKey: x.RootProcessInstanceKey,
		ProcessDefinitionKey:   x.ProcessDefinitionKey,
		ProcessDefinitionId:    x.ProcessDefinitionId,
		ElementId:              x.ElementId,
		ElementInstanceKey:     x.ElementInstanceKey,
		CreationTimeAfter:      x.CreationTimeAfter,
		CreationTimeBefore:     x.CreationTimeBefore,
	}
}

// fromDomainIncidentDetail maps one service incident detail to public output.
func fromDomainIncidentDetail(x d.ProcessInstanceIncidentDetail) incident.ProcessInstanceIncidentDetail {
	return incident.ProcessInstanceIncidentDetail{
		IncidentKey:            x.IncidentKey,
		CreationTime:           x.CreationTime,
		ProcessInstanceKey:     x.ProcessInstanceKey,
		TenantId:               x.TenantId,
		State:                  x.State,
		ErrorType:              x.ErrorType,
		ErrorMessage:           x.ErrorMessage,
		ElementId:              x.ElementId,
		ElementInstanceKey:     x.ElementInstanceKey,
		JobKey:                 x.JobKey,
		RootProcessInstanceKey: x.RootProcessInstanceKey,
		ProcessDefinitionKey:   x.ProcessDefinitionKey,
		ProcessDefinitionId:    x.ProcessDefinitionId,
	}
}

// toDomainProcessInstanceFilter copies optional selection criteria across the facade boundary.
func toDomainProcessInstanceFilter(x process.ProcessInstanceFilter) d.ProcessInstanceFilter {
	return d.ProcessInstanceFilter{
		BusinessId:           toolx.CopyPtr(x.BusinessId),
		Key:                  x.Key,
		BpmnProcessId:        x.BpmnProcessId,
		ProcessVersion:       x.ProcessVersion,
		ProcessVersionTag:    x.ProcessVersionTag,
		ProcessDefinitionKey: x.ProcessDefinitionKey,
		StartDateAfter:       x.StartDateAfter,
		StartDateBefore:      x.StartDateBefore,
		EndDateAfter:         x.EndDateAfter,
		EndDateBefore:        x.EndDateBefore,
		State:                d.State(x.State),
		VariableFilters: d.ProcessInstanceVariableFilterSet{Clauses: toolx.MapSlice(x.VariableFilters.Clauses, func(c process.ProcessInstanceVariableFilterClause) d.ProcessInstanceVariableFilterClause {
			return d.ProcessInstanceVariableFilterClause{Name: c.Name, Operator: d.ProcessInstanceVariableFilterOperator(c.Operator), Value: c.Value, Exists: toolx.CopyPtr(c.Exists), Source: c.Source}
		})},
		ParentKey:   x.ParentKey,
		HasParent:   toolx.CopyPtr(x.HasParent),
		HasIncident: toolx.CopyPtr(x.HasIncident),
	}
}

// fromDomainProcessInstanceFilter copies optional selection criteria across the facade boundary.
func fromDomainProcessInstanceFilter(x d.ProcessInstanceFilter) process.ProcessInstanceFilter {
	return process.ProcessInstanceFilter{
		BusinessId:           toolx.CopyPtr(x.BusinessId),
		Key:                  x.Key,
		BpmnProcessId:        x.BpmnProcessId,
		ProcessVersion:       x.ProcessVersion,
		ProcessVersionTag:    x.ProcessVersionTag,
		ProcessDefinitionKey: x.ProcessDefinitionKey,
		StartDateAfter:       x.StartDateAfter,
		StartDateBefore:      x.StartDateBefore,
		EndDateAfter:         x.EndDateAfter,
		EndDateBefore:        x.EndDateBefore,
		State:                process.State(x.State),
		VariableFilters: process.ProcessInstanceVariableFilterSet{Clauses: toolx.MapSlice(x.VariableFilters.Clauses, func(c d.ProcessInstanceVariableFilterClause) process.ProcessInstanceVariableFilterClause {
			return process.ProcessInstanceVariableFilterClause{Name: c.Name, Operator: process.ProcessInstanceVariableFilterOperator(c.Operator), Value: c.Value, Exists: toolx.CopyPtr(c.Exists), Source: c.Source}
		})},
		ParentKey:   x.ParentKey,
		HasParent:   toolx.CopyPtr(x.HasParent),
		HasIncident: toolx.CopyPtr(x.HasIncident),
	}
}

func fromDomainDryRunPIKeyExpansion(x d.DryRunPIKeyExpansion) process.DryRunPIKeyExpansion {
	return process.DryRunPIKeyExpansion{
		Roots:                      append([]string(nil), x.Roots...),
		Collected:                  append([]string(nil), x.Collected...),
		TenantEvidence:             fromDomainOpsTenantEvidence(x.TenantEvidence),
		SelectedFinalState:         toolx.MapSlice(x.SelectedFinalState, fromDomainProcessInstance),
		RequiresCancelBeforeDelete: toolx.MapSlice(x.RequiresCancelBeforeDelete, fromDomainProcessInstance),
		MissingAncestors:           toolx.MapSlice(x.MissingAncestors, fromDomainMissingAncestor),
		Warning:                    x.Warning,
		Outcome:                    process.TraversalOutcome(x.Outcome),
	}
}

// fromDomainOpsTenantEvidence copies tenant evidence into the public process
// evidence shape used by ops plans and reports.
func fromDomainOpsTenantEvidence(x d.TenantEvidence) process.TenantEvidence {
	return process.TenantEvidence{
		ResolvedTenantIDs:  append([]string(nil), x.ResolvedTenantIDs...),
		UnknownTargetCount: x.UnknownTargetCount,
		TargetCount:        x.TargetCount,
		Targets: toolx.MapSlice(x.Targets, func(target d.TenantEvidenceTarget) process.TenantEvidenceTarget {
			return process.TenantEvidenceTarget{Key: target.Key, TenantID: target.TenantID}
		}),
	}
}

// toDomainOpsTenantEvidence copies public process evidence into the internal
// shape used by service callback adapters.
func toDomainOpsTenantEvidence(x process.TenantEvidence) d.TenantEvidence {
	return d.TenantEvidence{
		ResolvedTenantIDs:  append([]string(nil), x.ResolvedTenantIDs...),
		UnknownTargetCount: x.UnknownTargetCount,
		TargetCount:        x.TargetCount,
		Targets: toolx.MapSlice(x.Targets, func(target process.TenantEvidenceTarget) d.TenantEvidenceTarget {
			return d.TenantEvidenceTarget{Key: target.Key, TenantID: target.TenantID}
		}),
	}
}

// fromDomainProcessInstance preserves observed resource identity/fields and defensively copies mutable values.
func fromDomainProcessInstance(x d.ProcessInstance) process.ProcessInstance {
	return process.ProcessInstance{
		BusinessId:               toolx.CopyPtr(x.BusinessId),
		BpmnProcessId:            x.BpmnProcessId,
		EndDate:                  x.EndDate,
		Incident:                 x.Incident,
		Key:                      x.Key,
		ParentElementInstanceKey: x.ParentElementInstanceKey,
		ParentKey:                x.ParentKey,
		ProcessDefinitionKey:     x.ProcessDefinitionKey,
		RootProcessInstanceKey:   x.RootProcessInstanceKey,
		ProcessVersion:           x.ProcessVersion,
		ProcessVersionTag:        x.ProcessVersionTag,
		StartDate:                x.StartDate,
		SuspendedDate:            x.SuspendedDate,
		State:                    process.State(x.State),
		TenantId:                 x.TenantId,
		Variables:                copyRepairVariables(x.Variables),
	}
}

func fromDomainMissingAncestor(x d.MissingAncestor) process.MissingAncestor {
	return process.MissingAncestor{Key: x.Key, StartKey: x.StartKey}
}

func toDomainProcessDefinitionSelection(x ProcessDefinitionSelection) d.ProcessDefinitionFilter {
	return d.ProcessDefinitionFilter{
		Key:               x.Key,
		BpmnProcessId:     x.BpmnProcessId,
		ProcessVersion:    x.ProcessVersion,
		ProcessVersionTag: x.ProcessVersionTag,
		IsLatestVersion:   x.LatestOnly,
	}
}

func fromDomainProcessDefinitionSelection(x d.ProcessDefinitionFilter) ProcessDefinitionSelection {
	return ProcessDefinitionSelection{
		Key:               x.Key,
		BpmnProcessId:     x.BpmnProcessId,
		ProcessVersion:    x.ProcessVersion,
		ProcessVersionTag: x.ProcessVersionTag,
		LatestOnly:        x.IsLatestVersion,
	}
}

func fromDomainProcessDefinition(x d.ProcessDefinition) process.ProcessDefinition {
	return process.ProcessDefinition{
		BpmnProcessId:     x.BpmnProcessId,
		Key:               x.Key,
		Name:              x.Name,
		TenantId:          x.TenantId,
		ProcessVersion:    x.ProcessVersion,
		ProcessVersionTag: x.ProcessVersionTag,
		Statistics:        fromDomainProcessDefinitionStatistics(x.Statistics),
	}
}

// fromDomainProcessDefinitionStatistics maps public counts without exposing internal cleanup evidence.
func fromDomainProcessDefinitionStatistics(x *d.ProcessDefinitionStatistics) *process.ProcessDefinitionStatistics {
	if x == nil {
		return nil
	}
	return &process.ProcessDefinitionStatistics{
		Active:                  x.Active,
		Suspended:               x.Suspended,
		SuspendedCountSupported: x.SuspendedCountSupported,
		Canceled:                x.Canceled,
		Completed:               x.Completed,
		Incidents:               x.Incidents,
		IncidentCountSupported:  x.IncidentCountSupported,
	}
}

// fromDomainDeleteProcessDefinitionPlanItem copies observed cleanup evidence across the public boundary.
func fromDomainDeleteProcessDefinitionPlanItem(x d.DeleteProcessDefinitionPlanItem) resource.DeleteProcessDefinitionPlanItem {
	return resource.DeleteProcessDefinitionPlanItem{
		Key:                            x.Key,
		BpmnProcessId:                  x.BpmnProcessId,
		ProcessVersion:                 x.ProcessVersion,
		ProcessVersionTag:              x.ProcessVersionTag,
		TenantId:                       x.TenantId,
		ActiveProcessInstanceCount:     x.ActiveProcessInstanceCount,
		ActiveProcessInstanceKeys:      append([]string(nil), x.ActiveProcessInstanceKeys...),
		SuspendedProcessInstanceCount:  x.SuspendedProcessInstanceCount,
		SuspendedCountSupported:        x.SuspendedCountSupported,
		UnfinishedProcessInstanceCount: x.UnfinishedProcessInstanceCount,
		UnfinishedProcessInstanceKeys:  append([]string(nil), x.UnfinishedProcessInstanceKeys...),
		CancellationPlan:               fromDomainDryRunPIKeyExpansion(x.CancellationPlan),
		Warnings:                       append([]string(nil), x.Warnings...),
	}
}

func fromDomainResourceDeleteReport(x d.ResourceDeleteResponse) resource.DeleteReport {
	return resource.DeleteReport{
		Key:               x.Key,
		Ok:                x.Ok,
		StatusCode:        x.StatusCode,
		Status:            x.Status,
		BatchOperationKey: x.BatchOperationKey,
		BatchState:        x.BatchState,
		DeleteHistory:     x.DeleteHistory,
	}
}

func fromDomainDeleteReport(x d.Reporter) process.DeleteReport {
	return process.DeleteReport{
		Key:        x.Key,
		Ok:         x.Ok,
		StatusCode: x.StatusCode,
		Status:     x.Status,
	}
}
