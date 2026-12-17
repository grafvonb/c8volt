// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package processdefinition

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	pisvc "github.com/grafvonb/c8volt/internal/services/processinstance"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/grafvonb/c8volt/toolx/logging"
	"github.com/grafvonb/c8volt/toolx/poller"
	"github.com/grafvonb/c8volt/toolx/pool"
	types "github.com/grafvonb/c8volt/typex"
)

// ResourceDeleteAPI submits the final resource delete request for a process definition.
type ResourceDeleteAPI interface {
	Delete(ctx context.Context, key string, opts ...services.CallOption) (d.ResourceDeleteResponse, error)
}

// ResourceDeleteCapabilityAPI exposes support for full definition history deletion.
type ResourceDeleteCapabilityAPI interface {
	SupportsProcessDefinitionHistoryDeletion() bool
}

// DeleteProcessDefinition deletes one process definition after optional unfinished-instance cleanup.
func DeleteProcessDefinition(ctx context.Context, api ResourceDeleteAPI, pdApi API, piApi pisvc.API, log *slog.Logger, key string, opts ...services.CallOption) (d.ResourceDeleteResponse, error) {
	return deleteProcessDefinition(ctx, api, pdApi, piApi, log, key, 1, nil, opts...)
}

// deleteProcessDefinition validates one process definition and invokes the
// optional per-run stage hook immediately before the resource delete request.
func deleteProcessDefinition(ctx context.Context, api ResourceDeleteAPI, pdApi API, piApi pisvc.API, log *slog.Logger, key string, total int, reportDefinitionStageEntry func(), opts ...services.CallOption) (d.ResourceDeleteResponse, error) {
	if err := requireProcessDefinitionHistoryDeletionSupport(api); err != nil {
		return d.ResourceDeleteResponse{}, err
	}
	cfg := services.ApplyCallOptions(opts)
	plan := d.DeleteProcessDefinitionPlanItem{Key: key}
	if cfg.NoStateCheck {
		previewPlan, err := PreviewDeleteProcessDefinitions(ctx, pdApi, piApi, log, types.Keys{key}, opts...)
		if err != nil {
			return d.ResourceDeleteResponse{}, err
		}
		if len(previewPlan.Items) == 0 {
			return d.ResourceDeleteResponse{}, fmt.Errorf("process definition %s was not included in delete impact check", key)
		}
		plan = previewPlan.Items[0]
	} else {
		var err error
		plan, err = getProcessDefinitionDeletePlanBase(ctx, pdApi, key, opts...)
		if err != nil {
			return d.ResourceDeleteResponse{}, err
		}
	}
	pdLabel := processDefinitionDeleteLogSubject(plan)
	if !cfg.NoStateCheck {
		var err error
		plan, err = completeProcessDefinitionDeleteImpact(ctx, piApi, plan, cfg.Force, cfg.Verbose, 0, opts...)
		if err != nil {
			return d.ResourceDeleteResponse{}, err
		}
	}
	if !cfg.SuppressWorkflowDetailLogs {
		log.Info(fmt.Sprintf("%s; delete impact checked; unfinished pi %d", pdLabel, plan.UnfinishedProcessInstances()))
	}
	if !cfg.NoStateCheck && plan.UnfinishedProcessInstances() > 0 {
		if !cfg.Force {
			return d.ResourceDeleteResponse{}, fmt.Errorf("cannot delete process definition %s with %s; use --force to cancel them automatically", key, processDefinitionUnfinishedImpact(plan))
		}
		if err := cancelProcessDefinitionUnfinishedInstances(ctx, piApi, log, plan, 0, opts...); err != nil {
			return d.ResourceDeleteResponse{}, fmt.Errorf("delete process definition cancel unfinished instances: %w", err)
		}
		if err := waitForUnfinishedProcessDefinitionInstancesDrained(ctx, pdApi, log, plan, opts...); err != nil {
			return d.ResourceDeleteResponse{}, fmt.Errorf("delete process definition wait for unfinished instances to drain: %w", err)
		}
		if err := deleteProcessDefinitionProcessInstances(ctx, piApi, log, plan, 0, opts...); err != nil {
			return d.ResourceDeleteResponse{}, fmt.Errorf("delete process definition process-instance history: %w", err)
		}
	}
	if reportDefinitionStageEntry != nil {
		reportDefinitionStageEntry()
	} else {
		reportProcessDefinitionDeleteStage(cfg.Progress, "delete process definitions", "process definition(s)", &total, nil)
	}
	resp, err := DeleteProcessDefinitionResourceAndWait(ctx, api, pdApi, log, plan, opts...)
	reportProcessDefinitionDeleteCompletion(cfg.Progress, plan, resp, err, total, cfg.NoWait)
	return resp, err
}

// logProcessDefinitionDeleteResult emits the final resource deletion lifecycle line.
func logProcessDefinitionDeleteResult(log *slog.Logger, pdLabel string, resp d.ResourceDeleteResponse) {
	if resp.BatchOperationKey != "" {
		if resp.BatchState != "" {
			log.Info(fmt.Sprintf("%s; delete confirmed; batch %s, state %s", pdLabel, resp.BatchOperationKey, resp.BatchState))
		} else {
			log.Info(fmt.Sprintf("%s; delete accepted; batch %s", pdLabel, resp.BatchOperationKey))
		}
	} else if resp.Status != "" {
		log.Info(fmt.Sprintf("%s; delete done; status %s", pdLabel, resp.Status))
	}
}

// DeleteProcessDefinitionResource submits a process-definition resource delete from an already-validated plan item.
func DeleteProcessDefinitionResource(ctx context.Context, api ResourceDeleteAPI, log *slog.Logger, plan d.DeleteProcessDefinitionPlanItem, opts ...services.CallOption) (d.ResourceDeleteResponse, error) {
	if err := ctx.Err(); err != nil {
		return d.ResourceDeleteResponse{}, err
	}
	cfg := services.ApplyCallOptions(opts)
	pdLabel := processDefinitionDeleteLogSubject(plan)
	if !cfg.SuppressWorkflowDetailLogs {
		log.Info(fmt.Sprintf("%s; delete request sent", pdLabel))
	}
	resp, err := api.Delete(ctx, plan.Key, opts...)
	resp.Key = plan.Key
	if err != nil {
		return resp, err
	}
	if !cfg.SuppressWorkflowDetailLogs {
		logProcessDefinitionDeleteResult(log, pdLabel, resp)
	}
	return resp, err
}

// DeleteProcessDefinitionResourceAndWait submits a process-definition resource delete and, unless --no-wait is set,
// waits until process-definition lookup no longer returns the deleted key.
func DeleteProcessDefinitionResourceAndWait(ctx context.Context, api ResourceDeleteAPI, pdApi API, log *slog.Logger, plan d.DeleteProcessDefinitionPlanItem, opts ...services.CallOption) (d.ResourceDeleteResponse, error) {
	resp, err := DeleteProcessDefinitionResource(ctx, api, log, plan, opts...)
	if err != nil {
		resp.ConfirmationFailed = resp.Ok
		return resp, err
	}
	cfg := services.ApplyCallOptions(opts)
	if cfg.NoWait {
		return resp, nil
	}
	if err := waitForProcessDefinitionDeleted(ctx, pdApi, log, plan, opts...); err != nil {
		resp.ConfirmationFailed = resp.Ok
		return resp, err
	}
	return resp, nil
}

// PreviewDeleteProcessDefinitions builds a non-mutating delete impact plan for process-definition keys.
func PreviewDeleteProcessDefinitions(ctx context.Context, pdApi API, piApi pisvc.API, log *slog.Logger, keys types.Keys, opts ...services.CallOption) (d.DeleteProcessDefinitionPlan, error) {
	return PreviewDeleteProcessDefinitionsWithWorkers(ctx, pdApi, piApi, log, keys, 0, opts...)
}

// PreviewDeleteProcessDefinitionsWithWorkers builds a delete impact plan while applying caller worker limits to PI dependency expansion.
func PreviewDeleteProcessDefinitionsWithWorkers(ctx context.Context, pdApi API, piApi pisvc.API, log *slog.Logger, keys types.Keys, wantedWorkers int, opts ...services.CallOption) (d.DeleteProcessDefinitionPlan, error) {
	ukeys := keys.Unique()
	cfg := services.ApplyCallOptions(opts)
	plan := d.DeleteProcessDefinitionPlan{
		Items:                 make([]d.DeleteProcessDefinitionPlanItem, 0, len(ukeys)),
		StateCheckSkipped:     cfg.NoStateCheck,
		ProcessDefinitionKeys: append([]string(nil), ukeys...),
	}
	if cfg.NoStateCheck {
		stopActivity := logging.StartActivityWithImportance(ctx, fmt.Sprintf("checking %d pd delete impact; pi state skipped, dry run", len(ukeys)), logging.ActivityImportanceBatch)
		defer stopActivity()
		for _, key := range ukeys {
			plan.Items = append(plan.Items, d.DeleteProcessDefinitionPlanItem{Key: key})
		}
		plan.TenantEvidence = ProcessDefinitionPlanTenantEvidence(plan.Items)
		return plan, nil
	}

	activityMsg := fmt.Sprintf("checking unfinished pi for %d pd; dry run", len(ukeys))
	if cfg.Force {
		activityMsg = fmt.Sprintf("checking unfinished pi and roots for %d pd; dry run", len(ukeys))
	}
	stopActivity := logging.StartActivityWithImportance(ctx, activityMsg, logging.ActivityImportanceBatch)
	defer stopActivity()
	for _, key := range ukeys {
		item, err := previewDeleteProcessDefinitionImpact(ctx, pdApi, piApi, key, cfg.Force, cfg.Verbose, wantedWorkers, opts...)
		if err != nil {
			return plan, err
		}
		plan.Items = append(plan.Items, item)
	}
	plan.TenantEvidence = ProcessDefinitionPlanTenantEvidence(plan.Items)
	return plan, nil
}

// ProcessDefinitionPlanTenantEvidence aggregates plan-item and nested PI
// evidence by affected target key without querying for missing tenant metadata.
func ProcessDefinitionPlanTenantEvidence(items []d.DeleteProcessDefinitionPlanItem) d.TenantEvidence {
	acc := common.NewTenantEvidenceAccumulator()
	targets := make([]d.TenantEvidenceTarget, 0)
	seen := make(map[string]struct{})
	for _, item := range items {
		targets = addProcessDefinitionPlanTenantEvidenceTarget(acc, targets, seen, "pd", item.Key, item.TenantId)
		if len(item.CancellationPlan.TenantEvidence.Targets) > 0 {
			for _, target := range item.CancellationPlan.TenantEvidence.Targets {
				targets = addProcessDefinitionPlanTenantEvidenceTarget(acc, targets, seen, "pi", target.Key, target.TenantID)
			}
			continue
		}
		fallback := item.CancellationPlan.TenantEvidence
		acc.AddAggregate(fallback.ResolvedTenantIDs, fallback.TargetCount, fallback.UnknownTargetCount)
	}
	evidence := domainTenantEvidenceFromSnapshot(acc.Snapshot())
	evidence.Targets = targets
	return evidence
}

// addProcessDefinitionPlanTenantEvidenceTarget counts each target once while
// preserving first-seen target order for auditability in tests and converters.
func addProcessDefinitionPlanTenantEvidenceTarget(acc *common.TenantEvidenceAccumulator, targets []d.TenantEvidenceTarget, seen map[string]struct{}, kind string, key string, tenantID string) []d.TenantEvidenceTarget {
	if key == "" {
		return targets
	}
	seenKey := kind + ":" + key
	if _, ok := seen[seenKey]; ok {
		return targets
	}
	seen[seenKey] = struct{}{}
	acc.Add(seenKey, tenantID)
	targets = append(targets, d.TenantEvidenceTarget{Key: key, TenantID: tenantID})
	return targets
}

// domainTenantEvidenceFromSnapshot converts shared accumulator output into the
// internal process-definition plan evidence shape.
func domainTenantEvidenceFromSnapshot(snapshot common.TenantEvidenceSnapshot) d.TenantEvidence {
	return d.TenantEvidence{
		ResolvedTenantIDs:  snapshot.ResolvedTenantIDs,
		UnknownTargetCount: snapshot.UnknownTargetCount,
		TargetCount:        snapshot.TargetCount,
	}
}

// DeleteProcessDefinitions deletes process definitions, sharing force cleanup across overlapping process-instance trees.
func DeleteProcessDefinitions(ctx context.Context, api ResourceDeleteAPI, pdApi API, piApi pisvc.API, log *slog.Logger, keys types.Keys, wantedWorkers int, opts ...services.CallOption) ([]d.ResourceDeleteResponse, error) {
	if err := requireProcessDefinitionHistoryDeletionSupport(api); err != nil {
		return nil, err
	}
	cfg := services.ApplyCallOptions(opts)
	ukeys := keys.Unique()
	if cfg.Force && !cfg.NoStateCheck {
		plan, err := PreviewDeleteProcessDefinitionsWithWorkers(ctx, pdApi, piApi, log, ukeys, wantedWorkers, opts...)
		if err != nil {
			return nil, err
		}
		if err := cleanupProcessDefinitionDeletePlanForceScope(ctx, pdApi, piApi, log, plan.Items, wantedWorkers, opts...); err != nil {
			return nil, err
		}
		return DeleteProcessDefinitionResources(ctx, api, pdApi, log, plan.Items, wantedWorkers, opts...)
	}
	lk := len(ukeys)
	nw := toolx.DetermineNoOfWorkers(lk, wantedWorkers, cfg.NoWorkerLimit)
	logging.InfoIfVerbose(fmt.Sprintf("deleting pd: requested %d, workers %d", lk, nw), log, cfg.Verbose)
	stopActivity := logging.StartActivityWithImportance(ctx, fmt.Sprintf("deleting %d pd", lk), logging.ActivityImportanceBatch)
	defer stopActivity()
	var stageOnce sync.Once
	reportDefinitionStageEntry := func() {
		stageOnce.Do(func() {
			reportProcessDefinitionDeleteStage(cfg.Progress, "delete process definitions", "process definition(s)", &lk, nil)
		})
	}
	rs, err := pool.ExecuteSlice[string, d.ResourceDeleteResponse](ctx, ukeys, nw, cfg.FailFast, func(ctx context.Context, key string, _ int) (d.ResourceDeleteResponse, error) {
		return deleteProcessDefinition(ctx, api, pdApi, piApi, log, key, lk, reportDefinitionStageEntry, opts...)
	})
	if !cfg.NoWait && !cfg.SuppressWorkflowDetailLogs {
		total, oks, noks := resourceDeleteTotals(rs)
		log.Info(fmt.Sprintf("pd delete done; requested %d, ok %d, failed %d", total, oks, noks))
	}
	return rs, err
}

// DeleteProcessDefinitionResources submits resource deletes for preplanned process-definition items.
func DeleteProcessDefinitionResources(ctx context.Context, api ResourceDeleteAPI, pdApi API, log *slog.Logger, plans []d.DeleteProcessDefinitionPlanItem, wantedWorkers int, opts ...services.CallOption) ([]d.ResourceDeleteResponse, error) {
	if err := requireProcessDefinitionHistoryDeletionSupport(api); err != nil {
		return nil, err
	}
	cfg := services.ApplyCallOptions(opts)
	lk := len(plans)
	if lk == 0 {
		return nil, nil
	}
	nw := toolx.DetermineNoOfWorkers(lk, wantedWorkers, cfg.NoWorkerLimit)
	logging.InfoIfVerbose(fmt.Sprintf("deleting pd: requested %d, workers %d", lk, nw), log, cfg.Verbose)
	stopActivity := logging.StartActivityWithImportance(ctx, fmt.Sprintf("deleting %d pd", lk), logging.ActivityImportanceBatch)
	defer stopActivity()
	reportProcessDefinitionDeleteStage(cfg.Progress, "delete process definitions", "process definition(s)", &lk, nil)

	first, err := DeleteProcessDefinitionResourceAndWait(ctx, api, pdApi, log, plans[0], opts...)
	reportProcessDefinitionDeleteCompletion(cfg.Progress, plans[0], first, err, lk, cfg.NoWait)
	if err != nil {
		if isDeleteHistoryRequestShapeError(err) {
			return []d.ResourceDeleteResponse{first}, fmt.Errorf("process-definition history deletion is not accepted by this Camunda endpoint; first key %s failed before submitting %d remaining process-definition delete request(s): %w", plans[0].Key, lk-1, err)
		}
		if cfg.FailFast || lk == 1 {
			return []d.ResourceDeleteResponse{first}, err
		}
	}
	if lk == 1 {
		if !cfg.NoWait && !cfg.SuppressWorkflowDetailLogs {
			total, oks, noks := resourceDeleteTotals([]d.ResourceDeleteResponse{first})
			log.Info(fmt.Sprintf("pd delete done; requested %d, ok %d, failed %d", total, oks, noks))
		}
		return []d.ResourceDeleteResponse{first}, err
	}

	remaining, remainingErr := pool.ExecuteSlice[d.DeleteProcessDefinitionPlanItem, d.ResourceDeleteResponse](ctx, plans[1:], nw, cfg.FailFast, func(ctx context.Context, plan d.DeleteProcessDefinitionPlanItem, _ int) (d.ResourceDeleteResponse, error) {
		resp, err := DeleteProcessDefinitionResourceAndWait(ctx, api, pdApi, log, plan, opts...)
		reportProcessDefinitionDeleteCompletion(cfg.Progress, plan, resp, err, lk, cfg.NoWait)
		return resp, err
	})
	rs := append([]d.ResourceDeleteResponse{first}, remaining...)
	err = errors.Join(err, remainingErr)
	if !cfg.NoWait && !cfg.SuppressWorkflowDetailLogs {
		total, oks, noks := resourceDeleteTotals(rs)
		log.Info(fmt.Sprintf("pd delete done; requested %d, ok %d, failed %d", total, oks, noks))
	}
	return rs, err
}

// reportProcessDefinitionDeleteCompletion emits facts only after a keyed operation has started.
func reportProcessDefinitionDeleteCompletion(progress func(d.OpsProgressEvent), plan d.DeleteProcessDefinitionPlanItem, resp d.ResourceDeleteResponse, err error, total int, noWait bool) {
	if progress == nil || total <= 0 || resp.Key == "" {
		return
	}
	ok := err == nil && resp.Ok
	completion := d.OpsCompletionProgress{
		Phase:         "delete process definitions",
		CoreResource:  "process definition(s)",
		Total:         total,
		Identity:      plan.Key,
		Disposition:   processDefinitionDeleteCompletionDisposition(ok, noWait),
		FailureDetail: processDefinitionDeleteCompletionFailureDetail(ok, err, resp.Status),
	}
	progress(d.OpsProgressEvent{
		Kind:       d.OpsProgressEventKindCompletion,
		Completion: &completion,
	})
}

// reportProcessDefinitionDeleteStage emits a service-owned stage entry without
// implying any item completion.
func reportProcessDefinitionDeleteStage(progress func(d.OpsProgressEvent), phase string, coreResource string, total *int, plannedAffectedCount *int) {
	if progress == nil {
		return
	}
	stage := d.OpsStageProgress{
		Phase:                phase,
		CoreResource:         coreResource,
		Total:                total,
		PlannedAffectedCount: plannedAffectedCount,
	}
	progress(d.OpsProgressEvent{
		Kind:  d.OpsProgressEventKindStage,
		Stage: &stage,
	})
}

func processDefinitionDeleteCompletionDisposition(ok bool, noWait bool) d.OpsCompletionDisposition {
	if !ok {
		return d.OpsCompletionDispositionFailed
	}
	if noWait {
		return d.OpsCompletionDispositionSubmitted
	}
	return d.OpsCompletionDispositionConfirmed
}

func processDefinitionDeleteCompletionFailureDetail(ok bool, err error, status string) string {
	if ok {
		return ""
	}
	if err != nil {
		return err.Error()
	}
	return status
}

func requireProcessDefinitionHistoryDeletionSupport(api ResourceDeleteAPI) error {
	capability, ok := api.(ResourceDeleteCapabilityAPI)
	if !ok || capability.SupportsProcessDefinitionHistoryDeletion() {
		return nil
	}
	return fmt.Errorf("%w: process-definition deletion requires Camunda 8.9 or newer for full history deletion", d.ErrUnsupported)
}

func isDeleteHistoryRequestShapeError(err error) bool {
	if err == nil || !errors.Is(err, d.ErrBadRequest) {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "deletehistory") && strings.Contains(msg, "cannot be parsed")
}

// FindUnrelatedProcessInstancesForDefinition returns process instances matching
// a process definition that are not part of the caller-owned cleanup scope.
func FindUnrelatedProcessInstancesForDefinition(ctx context.Context, piApi pisvc.API, processDefinitionKey string, bpmnProcessID string, allowedKeys types.Keys, opts ...services.CallOption) ([]d.ProcessInstance, error) {
	filter := d.ProcessInstanceFilter{ProcessDefinitionKey: strings.TrimSpace(processDefinitionKey)}
	if filter.ProcessDefinitionKey == "" {
		filter.BpmnProcessId = strings.TrimSpace(bpmnProcessID)
	}
	if filter.ProcessDefinitionKey == "" && filter.BpmnProcessId == "" {
		return nil, fmt.Errorf("%w: process-definition cleanup eligibility requires process-definition key or BPMN process ID", d.ErrValidation)
	}
	items, err := listProcessInstancesForDefinitionCleanupEligibility(ctx, piApi, filter, opts...)
	if err != nil {
		return nil, err
	}
	allowed := make(map[string]struct{}, len(allowedKeys))
	for _, key := range allowedKeys.Unique() {
		allowed[key] = struct{}{}
	}
	unrelated := make([]d.ProcessInstance, 0, len(items))
	for _, item := range items {
		if item.Key == "" {
			continue
		}
		if _, ok := allowed[item.Key]; ok {
			continue
		}
		unrelated = append(unrelated, item)
	}
	return unrelated, nil
}

// listProcessInstancesForDefinitionCleanupEligibility pages through all instances that can block process-definition cleanup.
func listProcessInstancesForDefinitionCleanupEligibility(ctx context.Context, piApi pisvc.API, filter d.ProcessInstanceFilter, opts ...services.CallOption) ([]d.ProcessInstance, error) {
	pageReq := d.ProcessInstancePageRequest{Size: MaxResultSize}
	var items []d.ProcessInstance
	for {
		page, err := piApi.SearchForProcessInstancesPage(ctx, filter, pageReq, opts...)
		if err != nil {
			return items, err
		}
		items = append(items, page.Items...)
		if page.OverflowState != d.ProcessInstanceOverflowStateHasMore {
			return items, nil
		}
		if len(page.Items) == 0 {
			return items, fmt.Errorf("process-instance search for process-definition cleanup eligibility reported more pages but returned no items")
		}
		if page.EndCursor != "" {
			pageReq.After = page.EndCursor
			pageReq.From += int32(len(page.Items))
			continue
		}
		pageReq.From += int32(len(page.Items))
	}
}

// previewDeleteProcessDefinitionImpact loads metadata and completes unfinished-instance impact expansion for one process definition.
func previewDeleteProcessDefinitionImpact(ctx context.Context, pdApi API, piApi pisvc.API, key string, force bool, verbose bool, wantedWorkers int, opts ...services.CallOption) (d.DeleteProcessDefinitionPlanItem, error) {
	item, err := getProcessDefinitionDeletePlanBase(ctx, pdApi, key, opts...)
	if err != nil {
		return item, err
	}
	return completeProcessDefinitionDeleteImpact(ctx, piApi, item, force, verbose, wantedWorkers, opts...)
}

// completeProcessDefinitionDeleteImpact adds force-only process-instance roots and affected keys to a plan item.
func completeProcessDefinitionDeleteImpact(ctx context.Context, piApi pisvc.API, item d.DeleteProcessDefinitionPlanItem, force bool, verbose bool, wantedWorkers int, opts ...services.CallOption) (d.DeleteProcessDefinitionPlanItem, error) {
	if !force || item.UnfinishedProcessInstances() == 0 {
		return item, nil
	}
	unfinishedInstances, err := listUnfinishedProcessInstancesForDefinition(ctx, piApi, item.Key, opts...)
	if err != nil {
		return item, err
	}
	setProcessDefinitionUnfinishedKeys(&item, unfinishedInstances)
	unfinishedKeys := types.Keys(item.UnfinishedProcessInstanceKeys)
	if len(unfinishedKeys) == 0 {
		return item, fmt.Errorf("%w: unfinished discovery returned no keys after a positive observation", d.ErrMalformedResponse)
	}
	planKeys := unfinishedKeys
	if roots, ok := processInstanceRootKeys(unfinishedInstances); ok {
		planKeys = roots
	}
	cancellationPlan, err := pisvc.DryRunCancelOrDeletePlan(ctx, piApi, planKeys, wantedWorkers, opts...)
	if err != nil {
		return item, err
	}
	item.CancellationPlan = cancellationPlan
	if cancellationPlan.Warning != "" {
		item.Warnings = append(item.Warnings, formatPartialCancellationImpactWarning(item.Key, cancellationPlan, verbose))
	}
	return item, nil
}

// setProcessDefinitionUnfinishedKeys preserves the ordered unfinished set and its active subset.
func setProcessDefinitionUnfinishedKeys(item *d.DeleteProcessDefinitionPlanItem, instances []d.ProcessInstance) {
	item.UnfinishedProcessInstanceKeys = processInstanceKeys(instances)
	for _, instance := range instances {
		if instance.State == d.StateActive {
			item.ActiveProcessInstanceKeys = append(item.ActiveProcessInstanceKeys, instance.Key)
		}
	}
	item.ActiveProcessInstanceKeys = types.Keys(item.ActiveProcessInstanceKeys).Unique()
}

// listUnfinishedProcessInstancesForDefinition requires authoritative completion and
// advancing continuation before feeding a deduplicated scope into root planning.
func listUnfinishedProcessInstancesForDefinition(ctx context.Context, piApi pisvc.API, key string, opts ...services.CallOption) ([]d.ProcessInstance, error) {
	const pageSize int32 = 500
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("%w: unfinished discovery requires a definition key", d.ErrValidation)
	}
	filter, err := unfinishedProcessDefinitionInstanceFilter(piApi, key)
	if err != nil {
		return nil, err
	}
	pageReq := d.ProcessInstancePageRequest{Size: pageSize}
	var items []d.ProcessInstance
	seenKeys := make(map[string]bool)
	seenCursors := make(map[string]bool)
	for {
		page, err := piApi.SearchForProcessInstancesPage(ctx, filter, pageReq, opts...)
		if err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			if item.Key == "" {
				return nil, fmt.Errorf("%w: unfinished discovery returned an instance without a key", d.ErrMalformedResponse)
			}
			if !seenKeys[item.Key] {
				items = append(items, item)
				seenKeys[item.Key] = true
			}
		}
		switch page.OverflowState {
		case d.ProcessInstanceOverflowStateNoMore:
			return items, nil
		case d.ProcessInstanceOverflowStateHasMore:
		default:
			return nil, fmt.Errorf("%w: unfinished discovery completion is indeterminate", d.ErrMalformedResponse)
		}
		if page.EndCursor != "" {
			if seenCursors[page.EndCursor] {
				return nil, fmt.Errorf("%w: unfinished discovery cursor did not advance", d.ErrMalformedResponse)
			}
			seenCursors[page.EndCursor] = true
			pageReq.After = page.EndCursor
		} else if pageReq.After != "" || len(page.Items) == 0 {
			return nil, fmt.Errorf("%w: unfinished discovery cannot advance", d.ErrMalformedResponse)
		}
		pageReq.From += int32(len(page.Items))
	}
}

// unfinishedProcessDefinitionInstanceFilter selects supported unfinished states for impact discovery.
func unfinishedProcessDefinitionInstanceFilter(piAPI pisvc.API, key string) (d.ProcessInstanceFilter, error) {
	filter := d.ProcessInstanceFilter{ProcessDefinitionKey: key}
	err := piAPI.ValidateProcessInstanceStates(d.States{d.StateSuspended})
	switch {
	case err == nil:
		filter.States = d.States{d.StateActive, d.StateSuspended}
	case errors.Is(err, d.ErrUnsupported):
		filter.State = d.StateActive
	default:
		return filter, err
	}
	return filter, nil
}

// countUnfinishedProcessInstancesForDefinition reloads the current unfinished count from process-definition statistics.
func countUnfinishedProcessInstancesForDefinition(ctx context.Context, pdApi API, key string, opts ...services.CallOption) (int64, error) {
	item, err := getProcessDefinitionDeletePlanBase(ctx, pdApi, key, opts...)
	return item.UnfinishedProcessInstanceCount, err
}

// getProcessDefinitionDeletePlanBase loads process-definition metadata and statistics for delete planning.
func getProcessDefinitionDeletePlanBase(ctx context.Context, pdApi API, key string, opts ...services.CallOption) (d.DeleteProcessDefinitionPlanItem, error) {
	pd, err := readProcessDefinitionDeleteStatistics(ctx, pdApi, key, opts...)
	if err != nil {
		return d.DeleteProcessDefinitionPlanItem{Key: key}, err
	}
	return processDefinitionDeletePlanBase(key, pd)
}

// readProcessDefinitionDeleteStatistics requests the authoritative state observations used by deletion planning.
func readProcessDefinitionDeleteStatistics(ctx context.Context, api API, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
	statOpts := append([]services.CallOption{}, opts...)
	statOpts = append(statOpts, services.WithStat())
	return api.GetProcessDefinition(ctx, key, statOpts...)
}

// processDefinitionDeletePlanBase projects definition metadata and version-aware unfinished counts.
func processDefinitionDeletePlanBase(key string, pd d.ProcessDefinition) (d.DeleteProcessDefinitionPlanItem, error) {
	item := d.DeleteProcessDefinitionPlanItem{Key: key}
	item.BpmnProcessId = pd.BpmnProcessId
	item.ProcessVersion = pd.ProcessVersion
	item.ProcessVersionTag = pd.ProcessVersionTag
	item.TenantId = pd.TenantId
	if pd.Statistics == nil {
		return item, fmt.Errorf("%w: unfinished process-instance impact check did not return statistics", d.ErrMalformedResponse)
	}
	item.ActiveProcessInstanceCount = pd.Statistics.Active
	item.SuspendedProcessInstanceCount = pd.Statistics.Suspended
	item.SuspendedCountSupported = pd.Statistics.SuspendedCountSupported
	item.UnfinishedProcessInstanceCount = pd.Statistics.Active
	if pd.Statistics.SuspendedCountSupported {
		if pd.Statistics.Unfinished == nil || *pd.Statistics.Unfinished < 0 {
			return item, fmt.Errorf("%w: unfinished process-instance impact check did not return a valid union count", d.ErrMalformedResponse)
		}
		item.UnfinishedProcessInstanceCount = *pd.Statistics.Unfinished
	}
	return item, nil
}

// cancelProcessDefinitionUnfinishedInstances cancels the root instances required before deleting one process definition.
func cancelProcessDefinitionUnfinishedInstances(ctx context.Context, piApi pisvc.API, log *slog.Logger, plan d.DeleteProcessDefinitionPlanItem, wantedWorkers int, opts ...services.CallOption) error {
	cfg := services.ApplyCallOptions(opts)
	key := plan.Key
	roots := plan.CancellationPlan.Roots.Unique()
	if len(roots) == 0 {
		return fmt.Errorf("no root process instances found to cancel for process definition %s", key)
	}
	affected := len(plan.CancellationPlan.Collected.Unique())
	if affected == 0 {
		affected = len(plan.UnfinishedProcessInstanceKeys)
	}
	if !cfg.SuppressWorkflowDetailLogs {
		log.Info(fmt.Sprintf("%s; force cancel unfinished pi; roots %d, affected %d", processDefinitionDeleteLogSubject(plan), len(roots), affected))
	}
	cancelOpts := append([]services.CallOption{}, opts...)
	cancelOpts = append(cancelOpts,
		services.WithAffectedProcessInstanceCount(affected),
		services.WithSuppressWorkflowDetailLogs(),
		services.WithSuppressProcessInstanceDetailLogs(),
	)
	reports, err := pisvc.CancelProcessInstances(ctx, piApi, log, roots, wantedWorkers, affected, cancelOpts...)
	if err != nil {
		return err
	}
	_, _, failed := reporterTotals(reports)
	if failed > 0 {
		return fmt.Errorf("cancelling root process instances for process definition %s failed for %d root request(s)", key, failed)
	}
	return nil
}

// deleteProcessDefinitionProcessInstances deletes process-instance history required before deleting one process definition.
func deleteProcessDefinitionProcessInstances(ctx context.Context, piApi pisvc.API, log *slog.Logger, plan d.DeleteProcessDefinitionPlanItem, wantedWorkers int, opts ...services.CallOption) error {
	cfg := services.ApplyCallOptions(opts)
	key := plan.Key
	roots := plan.CancellationPlan.Roots.Unique()
	if len(roots) == 0 {
		return fmt.Errorf("no root process instances found to delete for process definition %s", key)
	}
	affected := len(plan.CancellationPlan.Collected.Unique())
	if affected == 0 {
		affected = len(plan.UnfinishedProcessInstanceKeys)
	}
	if !cfg.SuppressWorkflowDetailLogs {
		log.Info(fmt.Sprintf("%s; delete pi history; affected %d, roots %d", processDefinitionDeleteLogSubject(plan), affected, len(roots)))
	}
	deleteOpts := append([]services.CallOption{}, opts...)
	deleteOpts = append(deleteOpts,
		services.WithAffectedProcessInstanceCount(affected),
		services.WithSuppressWorkflowDetailLogs(),
		services.WithSuppressProcessInstanceDetailLogs(),
	)
	reports, err := pisvc.DeleteProcessInstances(ctx, piApi, log, roots, wantedWorkers, affected, deleteOpts...)
	if err != nil {
		return err
	}
	_, _, failed := reporterTotals(reports)
	if failed > 0 {
		return fmt.Errorf("deleting process-instance tree for process definition %s failed for %d root request(s)", key, failed)
	}
	return nil
}

type processDefinitionDeleteCleanupScope struct {
	Roots    types.Keys
	Affected types.Keys
}

// cleanupProcessDefinitionDeletePlanForceScope cancels and deletes unique process-instance roots across a bulk delete plan.
func cleanupProcessDefinitionDeletePlanForceScope(ctx context.Context, pdApi API, piApi pisvc.API, log *slog.Logger, items []d.DeleteProcessDefinitionPlanItem, wantedWorkers int, opts ...services.CallOption) error {
	cfg := services.ApplyCallOptions(opts)
	scope := processDefinitionDeleteCleanupScopeForPlan(items)
	if len(scope.Roots) == 0 && len(scope.Affected) == 0 {
		return nil
	}
	if len(scope.Roots) == 0 {
		return fmt.Errorf("no root process instances found to cancel for process-definition delete scope")
	}
	affected := len(scope.Affected)
	if affected == 0 {
		affected = len(scope.Roots)
	}
	if !cfg.SuppressWorkflowDetailLogs {
		log.Info(fmt.Sprintf("pd delete; force cancel unfinished pi; roots %d, affected %d", len(scope.Roots), affected))
	}
	rootTotal := len(scope.Roots)
	var plannedAffectedCount *int
	if len(scope.Affected) > 0 {
		plannedAffected := len(scope.Affected)
		plannedAffectedCount = &plannedAffected
	}
	reportProcessDefinitionDeleteStage(cfg.Progress, "cancel", "process-instance tree(s)", &rootTotal, plannedAffectedCount)
	cancelOpts := append([]services.CallOption{}, opts...)
	cancelOpts = append(cancelOpts,
		services.WithAffectedProcessInstanceCount(affected),
		services.WithSuppressWorkflowDetailLogs(),
		services.WithSuppressProcessInstanceDetailLogs(),
	)
	reports, err := pisvc.CancelProcessInstances(ctx, piApi, log, scope.Roots, wantedWorkers, affected, cancelOpts...)
	if err != nil {
		return err
	}
	_, _, failed := reporterTotals(reports)
	if failed > 0 {
		return fmt.Errorf("cancelling root process instances for process-definition delete scope failed for %d root request(s)", failed)
	}
	reportProcessDefinitionDeleteStage(cfg.Progress, "drain process instances", "", nil, nil)
	if err := waitForProcessDefinitionDeletePlanUnfinishedInstancesDrained(ctx, pdApi, log, items, opts...); err != nil {
		return err
	}
	if !cfg.SuppressWorkflowDetailLogs {
		log.Info(fmt.Sprintf("pd delete; delete pi history; affected %d, roots %d", affected, len(scope.Roots)))
	}
	reportProcessDefinitionDeleteStage(cfg.Progress, "delete", "process-instance tree(s)", &rootTotal, nil)
	deleteOpts := append([]services.CallOption{}, opts...)
	deleteOpts = append(deleteOpts,
		services.WithAffectedProcessInstanceCount(affected),
		services.WithSuppressWorkflowDetailLogs(),
		services.WithSuppressProcessInstanceDetailLogs(),
	)
	reports, err = pisvc.DeleteProcessInstances(ctx, piApi, log, scope.Roots, wantedWorkers, affected, deleteOpts...)
	if err != nil {
		return err
	}
	_, _, failed = reporterTotals(reports)
	if failed > 0 {
		return fmt.Errorf("deleting process-instance trees for process-definition delete scope failed for %d root request(s)", failed)
	}
	return nil
}

// processDefinitionDeleteCleanupScopeForPlan extracts unique root and affected process-instance keys from plan items.
func processDefinitionDeleteCleanupScopeForPlan(items []d.DeleteProcessDefinitionPlanItem) processDefinitionDeleteCleanupScope {
	var roots types.Keys
	var affected types.Keys
	for _, item := range items {
		roots = append(roots, item.CancellationPlan.Roots...)
		affected = append(affected, item.CancellationPlan.Collected...)
		if len(item.CancellationPlan.Collected) == 0 {
			affected = append(affected, item.UnfinishedProcessInstanceKeys...)
		}
	}
	return processDefinitionDeleteCleanupScope{
		Roots:    roots.Unique(),
		Affected: affected.Unique(),
	}
}

// waitForProcessDefinitionDeletePlanUnfinishedInstancesDrained waits until all planned process definitions report zero unfinished instances.
func waitForProcessDefinitionDeletePlanUnfinishedInstancesDrained(ctx context.Context, pdApi API, log *slog.Logger, items []d.DeleteProcessDefinitionPlanItem, opts ...services.CallOption) error {
	cfg := services.ApplyCallOptions(opts)
	if !cfg.SuppressWorkflowDetailLogs {
		log.Info("pd delete; waiting until no unfinished pi remain")
	}
	poll := func(ctx context.Context) (poller.JobPollStatus, error) {
		unfinished, err := unfinishedProcessInstanceCountForCurrentProcessDefinitions(ctx, pdApi, items, opts...)
		if err != nil {
			return poller.JobPollStatus{}, err
		}
		if unfinished == 0 {
			return poller.JobPollStatus{Success: true, Message: "process-definition delete scope has no unfinished process instances"}, nil
		}
		if !cfg.SuppressWorkflowDetailLogs {
			log.Info(fmt.Sprintf("pd delete; unfinished pi %d; waiting", unfinished))
		}
		return poller.JobPollStatus{Success: false, Message: fmt.Sprintf("pd delete; unfinished pi %d", unfinished)}, nil
	}
	if err := poller.WaitForCompletion(ctx, log, poller.DefaultCompletionTimeout, true, poll); err != nil {
		return err
	}
	if !cfg.SuppressWorkflowDetailLogs {
		log.Info("pd delete; no unfinished pi remain")
	}
	return nil
}

// CountCurrentUnfinishedProcessInstancesForDefinitions checks every approved
// definition once using the existing version-aware drain counts.
func CountCurrentUnfinishedProcessInstancesForDefinitions(ctx context.Context, pdApi API, items []d.DeleteProcessDefinitionPlanItem, opts ...services.CallOption) (int64, error) {
	return unfinishedProcessInstanceCountForCurrentProcessDefinitions(ctx, pdApi, items, opts...)
}

// unfinishedProcessInstanceCountForCurrentProcessDefinitions sums current unfinished counts for planned process definitions.
func unfinishedProcessInstanceCountForCurrentProcessDefinitions(ctx context.Context, pdApi API, items []d.DeleteProcessDefinitionPlanItem, opts ...services.CallOption) (int64, error) {
	var total int64
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		pd, err := readProcessDefinitionDeleteStatistics(ctx, pdApi, item.Key, opts...)
		if err != nil {
			return 0, err
		}
		if pd.Key != item.Key || (item.TenantId != "" && item.TenantId != pd.TenantId) {
			return 0, fmt.Errorf("%w: process-definition drain returned a different identity", d.ErrMalformedResponse)
		}
		current, err := processDefinitionDeletePlanBase(item.Key, pd)
		if err != nil {
			return 0, err
		}
		unfinished := current.UnfinishedProcessInstanceCount
		if unfinished < 0 || unfinished > math.MaxInt64-total {
			return 0, fmt.Errorf("%w: invalid unfinished process-instance count", d.ErrMalformedResponse)
		}
		total += unfinished
	}
	return total, ctx.Err()
}

// waitForUnfinishedProcessDefinitionInstancesDrained waits until one process definition reports zero unfinished instances.
func waitForUnfinishedProcessDefinitionInstancesDrained(ctx context.Context, pdApi API, log *slog.Logger, plan d.DeleteProcessDefinitionPlanItem, opts ...services.CallOption) error {
	cfg := services.ApplyCallOptions(opts)
	key := plan.Key
	pdLabel := processDefinitionDeleteLogSubject(plan)
	if !cfg.SuppressWorkflowDetailLogs {
		log.Info(fmt.Sprintf("%s; waiting until no unfinished pi remain", pdLabel))
	}
	poll := func(ctx context.Context) (poller.JobPollStatus, error) {
		unfinished, err := countUnfinishedProcessInstancesForDefinition(ctx, pdApi, key, opts...)
		if err != nil {
			return poller.JobPollStatus{}, err
		}
		if unfinished == 0 {
			return poller.JobPollStatus{Success: true, Message: fmt.Sprintf("process definition %s has no unfinished process instances", key)}, nil
		}
		if !cfg.SuppressWorkflowDetailLogs {
			log.Info(fmt.Sprintf("%s; unfinished pi %d; waiting", pdLabel, unfinished))
		}
		return poller.JobPollStatus{Success: false, Message: fmt.Sprintf("%s; unfinished pi %d", pdLabel, unfinished)}, nil
	}
	if err := poller.WaitForCompletion(ctx, log, poller.DefaultCompletionTimeout, true, poll); err != nil {
		return err
	}
	if !cfg.SuppressWorkflowDetailLogs {
		log.Info(fmt.Sprintf("%s; no unfinished pi remain", pdLabel))
	}
	return nil
}

// waitForProcessDefinitionDeleted waits until the process-definition lookup surface reflects deletion.
func waitForProcessDefinitionDeleted(ctx context.Context, pdApi API, log *slog.Logger, plan d.DeleteProcessDefinitionPlanItem, opts ...services.CallOption) error {
	cfg := services.ApplyCallOptions(opts)
	key := plan.Key
	pdLabel := processDefinitionDeleteLogSubject(plan)
	poll := func(ctx context.Context) (poller.JobPollStatus, error) {
		_, err := pdApi.GetProcessDefinition(ctx, key, opts...)
		if errors.Is(err, d.ErrNotFound) {
			return poller.JobPollStatus{Success: true, Message: fmt.Sprintf("process definition %s no longer visible", key)}, nil
		}
		if err != nil {
			return poller.JobPollStatus{}, err
		}
		return poller.JobPollStatus{Success: false, Message: fmt.Sprintf("process definition %s still visible", key)}, nil
	}
	if err := poller.WaitForCompletion(ctx, log, poller.DefaultCompletionTimeout, true, poll); err != nil {
		return fmt.Errorf("%s; wait for delete visibility: %w", pdLabel, err)
	}
	if !cfg.SuppressWorkflowDetailLogs {
		log.Info(fmt.Sprintf("%s; delete no longer visible", pdLabel))
	}
	return nil
}

// processDefinitionDeleteLogSubject formats the stable process-definition label used in delete logs.
func processDefinitionDeleteLogSubject(plan d.DeleteProcessDefinitionPlanItem) string {
	if plan.BpmnProcessId == "" {
		return fmt.Sprintf("pd %s", plan.Key)
	}
	parts := []string{"pd", plan.Key, plan.BpmnProcessId}
	if version := processDefinitionDeleteVersionText(plan); version != "" {
		parts = append(parts, version)
	}
	if plan.TenantId != "" {
		parts = append(parts, plan.TenantId)
	}
	return strings.Join(parts, " ")
}

// processDefinitionDeleteVersionText formats process version and version tag for delete logs.
func processDefinitionDeleteVersionText(plan d.DeleteProcessDefinitionPlanItem) string {
	if plan.ProcessVersion <= 0 && plan.ProcessVersionTag == "" {
		return ""
	}
	version := "v?"
	if plan.ProcessVersion > 0 {
		version = fmt.Sprintf("v%d", plan.ProcessVersion)
	}
	if plan.ProcessVersionTag != "" {
		version += "/" + plan.ProcessVersionTag
	}
	return version
}

// processInstanceKeys extracts unique non-empty process-instance keys.
func processInstanceKeys(items []d.ProcessInstance) types.Keys {
	keys := make(types.Keys, 0, len(items))
	for _, item := range items {
		if item.Key != "" {
			keys = append(keys, item.Key)
		}
	}
	return keys.Unique()
}

// processInstanceRootKeys extracts root keys when every active instance has resolvable root context.
func processInstanceRootKeys(items []d.ProcessInstance) (types.Keys, bool) {
	roots := make(types.Keys, 0, len(items))
	for _, item := range items {
		switch {
		case item.RootProcessInstanceKey != "":
			roots = append(roots, item.RootProcessInstanceKey)
		case item.ParentKey == "" && item.Key != "":
			roots = append(roots, item.Key)
		default:
			return nil, false
		}
	}
	return roots.Unique(), len(roots) > 0
}

// formatPartialCancellationImpactWarning formats partial traversal warnings for delete-plan output.
func formatPartialCancellationImpactWarning(key string, plan d.DryRunPIKeyExpansion, verbose bool) string {
	warning := plan.Warning
	if warning == "" {
		warning = "one or more parent process instances were not found"
	}
	if len(plan.MissingAncestors) == 0 {
		return fmt.Sprintf("process definition %s cancellation impact check is partial: %s", key, warning)
	}
	if verbose {
		return fmt.Sprintf("process definition %s cancellation impact check is partial: %s (missing ancestor keys: %s)", key, warning, strings.Join(processMissingAncestorKeys(plan.MissingAncestors), ", "))
	}
	return fmt.Sprintf("process definition %s cancellation impact check is partial: %s (%d missing ancestor key(s); use --verbose to list keys)", key, warning, len(plan.MissingAncestors))
}

// processMissingAncestorKeys extracts missing ancestor keys for verbose warnings.
func processMissingAncestorKeys(items []d.MissingAncestor) []string {
	keys := make([]string, 0, len(items))
	for _, item := range items {
		keys = append(keys, item.Key)
	}
	return keys
}

// reporterTotals counts successful and failed process-instance reports.
func reporterTotals(items []d.Reporter) (total, oks, noks int) {
	for _, item := range items {
		if item.Ok {
			oks++
		}
	}
	total = len(items)
	noks = total - oks
	return total, oks, noks
}

// resourceDeleteTotals counts successful and failed process-definition resource delete responses.
func resourceDeleteTotals(items []d.ResourceDeleteResponse) (total, oks, noks int) {
	for _, item := range items {
		if item.Ok {
			oks++
		}
	}
	total = len(items)
	noks = total - oks
	return total, oks, noks
}

// processDefinitionUnfinishedImpact preserves independently observed bucket detail in a blocker.
func processDefinitionUnfinishedImpact(plan d.DeleteProcessDefinitionPlanItem) string {
	impact := fmt.Sprintf("%d unfinished process instance(s)", plan.UnfinishedProcessInstances())
	if plan.SuspendedCountSupported {
		impact += fmt.Sprintf(" (active %d, suspended %d)", plan.ActiveProcessInstances(), plan.SuspendedProcessInstanceCount)
	}
	return impact
}
