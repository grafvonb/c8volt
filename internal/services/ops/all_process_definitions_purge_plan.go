// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	pdsvc "github.com/grafvonb/c8volt/internal/services/processdefinition"
	pisvc "github.com/grafvonb/c8volt/internal/services/processinstance"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/grafvonb/c8volt/typex"
)

// purgeAllProcessDefinitionsWithListeners keeps opt-in planning isolated from ordinary force deletion.
func (s *Service) purgeAllProcessDefinitionsWithListeners(ctx context.Context, result d.AllProcessDefinitionsPurgeResult, cfg *services.CallCfg, opts ...services.CallOption) (d.AllProcessDefinitionsPurgeResult, error) {
	request := result.Request
	result.Request.ApprovedPlan = nil
	result.Deletion.Status = d.OpsWorkflowStepStatusSkipped
	result.Deletion.NoWait = request.NoWait
	if err := validatePurgeListenerControls(request, cfg); err != nil {
		return failPurgeListenerPlan(result, "invalid_controls", err)
	}
	version := s.version
	if version == "" {
		version = toolx.CurrentCamundaVersion
	}
	intent := d.AllProcessDefinitionsPurgeIntent{
		Selection: request.Selection, BatchSize: request.BatchSize, Limit: request.Limit,
		Tenant: s.piAPI.ProcessInstanceSearchTenant(opts...), Version: version, IgnoreTenant: cfg.IgnoreTenant,
		Force: request.Force, SkipListeners: request.SkipListeners, NoWait: request.NoWait,
	}
	if err := ctx.Err(); err != nil {
		return failPurgeListenerPlan(result, "planning_interrupted", err)
	}
	var scope d.AllProcessDefinitionsPurgeScope
	if request.ApprovedPlan != nil {
		var present bool
		scope, present = request.ApprovedPlan.Scope()
		if !present || validatePurgeListenerScope(scope, intent) != nil {
			return failPurgeListenerPlan(result, "invalid_approval", fmt.Errorf("%w: purge approval does not match the requested scope and controls", d.ErrValidation))
		}
		result.Discovery, result.DeletePlan = scope.Discovery, scope.DeletePlan
		result.DeletePlan.RequiresConfirmation = !request.DryRun && len(scope.DeletePlan.Items) > 0
		result.Notices = append(result.Notices, scope.Discovery.Notices...)
	} else {
		if !request.DryRun {
			return failPurgeListenerPlan(result, "execution_unavailable", purgeListenerExecutionUnavailable())
		}
		var err error
		scope, err = s.planPurgeListenerScope(ctx, &result, intent, opts...)
		if err != nil {
			return failPurgeListenerPlan(result, "incomplete_scope", err)
		}
	}

	rootCount := len(scope.Families)
	result.Listeners = &d.PurgeListenerReport{
		Status: d.OpsWorkflowStepStatusSkipped, RootCount: rootCount,
		InstanceCount: int(scope.DeletePlan.AffectedProcessInstanceCount),
	}
	if rootCount != 0 {
		result.Listeners.Status = d.OpsWorkflowStepStatusPlanned
	}
	if len(scope.DeletePlan.Items) > 0 {
		result.Notices = append(result.Notices, d.AllProcessDefinitionsPurgeWorkflowNotice{
			Code: "cancellation_listener_bypass", Severity: "warning",
			Message: "Completing CANCELING task listeners skips their handler logic. Cancellation can create more listener jobs after this preview.",
		})
	}
	emitOpsTenantScope(request.Progress, scope.DeletePlan.TenantEvidence)
	if err := ctx.Err(); err != nil {
		return failPurgeListenerPlan(result, "planning_interrupted", err)
	}
	if !request.DryRun && len(scope.DeletePlan.Items) > 0 {
		result.Listeners.Status = d.OpsWorkflowStepStatusBlocked
		result.Listeners.Blocker = "execution_unavailable"
		return finishAllProcessDefinitionsPurgeResult(result, d.AllProcessDefinitionsPurgeOutcomeFailed, purgeListenerExecutionUnavailable())
	}
	if request.DryRun {
		result.ApprovedPlan = d.NewAllProcessDefinitionsPurgeApproval(scope)
	}
	result.Deletion.HistoryStatus = d.OpsWorkflowStepStatusSkipped
	return finishAllProcessDefinitionsPurgeResult(result, d.AllProcessDefinitionsPurgeOutcomePlanned, nil)
}

// validatePurgeListenerControls rejects unsupported controls before making any requests.
func validatePurgeListenerControls(request d.AllProcessDefinitionsPurgeRequest, cfg *services.CallCfg) error {
	switch {
	case !request.SkipListeners || !request.Force:
		return fmt.Errorf("%w: cancellation listener bypass requires explicit opt-in and force", d.ErrValidation)
	case cfg.NoStateCheck:
		return fmt.Errorf("%w: cancellation listener bypass requires state checks", d.ErrValidation)
	case request.DiscoveredCandidateProcessDefinitionKeys != nil || request.DiscoveredScopeStatus != (d.DiscoveryScopeStatus{}):
		return fmt.Errorf("%w: cancellation listener bypass requires verified approval instead of a keys-only handoff", d.ErrValidation)
	case request.Limit < 0:
		return fmt.Errorf("%w: purge discovery limit cannot be negative", d.ErrValidation)
	}
	return nil
}

// purgeListenerExecutionUnavailable guards mutation until the cancellation coordinator is connected.
func purgeListenerExecutionUnavailable() error {
	return fmt.Errorf("%w: cancellation listener purge execution is unavailable", d.ErrUnsupported)
}

// failPurgeListenerPlan retains observations while withholding approval and mutation claims.
func failPurgeListenerPlan(result d.AllProcessDefinitionsPurgeResult, blocker string, err error) (d.AllProcessDefinitionsPurgeResult, error) {
	if result.Discovery.Status == "" || result.Discovery.Status == d.OpsWorkflowStepStatusFailed {
		result.Discovery.Status = d.OpsWorkflowStepStatusFailed
		result.Discovery.Filters = result.Request.Selection
		result.Discovery.LatestOnly = result.Request.Selection.IsLatestVersion
		result.Discovery.Errors = []string{err.Error()}
		result.DeletePlan.Status = d.OpsWorkflowStepStatusSkipped
	} else {
		result.DeletePlan.Status = d.OpsWorkflowStepStatusFailed
		result.DeletePlan.Errors = []string{err.Error()}
	}
	if result.Request.SkipListeners {
		if result.Listeners == nil {
			result.Listeners = &d.PurgeListenerReport{}
		}
		result.Listeners.Status = d.OpsWorkflowStepStatusBlocked
		result.Listeners.Blocker = blocker
	}
	return finishAllProcessDefinitionsPurgeResult(result, d.AllProcessDefinitionsPurgeOutcomeFailed, err)
}

// planPurgeListenerScope uses validated definition discovery and retains impact from the same family expansion.
func (s *Service) planPurgeListenerScope(ctx context.Context, result *d.AllProcessDefinitionsPurgeResult, intent d.AllProcessDefinitionsPurgeIntent, opts ...services.CallOption) (d.AllProcessDefinitionsPurgeScope, error) {
	request := result.Request
	planOptions := append(slices.Clone(opts), func(cfg *services.CallCfg) {
		cfg.WithStat = false
		cfg.DryRun = true
		cfg.NoWait = false
		cfg.Force = true
		cfg.NoWorkerLimit = request.NoWorkerLimit
		cfg.FailFast = request.FailFast
		cfg.Progress = request.Progress
	})
	discovery, err := discoverPurgeListenerDefinitions(ctx, s.pdAPI, request, intent.Tenant, planOptions...)
	result.Discovery = discovery
	if err != nil {
		return d.AllProcessDefinitionsPurgeScope{}, err
	}
	result.Notices = append(result.Notices, discovery.Notices...)
	// An explicit definition key remains a technical-key lookup. Once its identity is
	// proven, exact impact reads must not turn a different tenant into a false zero.
	if intent.Selection.Key != "" && intent.Tenant != "" && discovery.CandidateProcessDefinitions[0].TenantId != intent.Tenant {
		planOptions = append(planOptions, services.WithIgnoreTenant())
	}
	preview, families, err := pdsvc.PreviewFrozenProcessDefinitionDeletion(ctx, s.pdAPI, s.piAPI, discovery.CandidateProcessDefinitions, request.Workers, planOptions...)
	result.DeletePlan = newAllProcessDefinitionsPurgeDeletePlan(discovery, preview, !request.DryRun, true, err)
	result.DeletePlan.TenantEvidence = preview.TenantEvidence
	if err != nil {
		return d.AllProcessDefinitionsPurgeScope{}, err
	}
	if len(preview.Items) == 0 {
		result.DeletePlan.Status = d.OpsWorkflowStepStatusSkipped
	}
	scope := d.AllProcessDefinitionsPurgeScope{Intent: intent, Discovery: discovery, DeletePlan: result.DeletePlan, Families: families}
	return scope, validatePurgeListenerScope(scope, intent)
}

// discoverPurgeListenerDefinitions preserves validated raw page order and caps distinct definitions.
// Latest selection must exhaust pages before choosing the highest version per tenant and BPMN ID.
func discoverPurgeListenerDefinitions(ctx context.Context, api pdsvc.API, request d.AllProcessDefinitionsPurgeRequest, tenant string, opts ...services.CallOption) (d.ProcessDefinitionDiscoveryResult, error) {
	status := d.DiscoveryScopeStatus{BatchSize: allProcessDefinitionsPurgeDiscoverySize(request), Limit: request.Limit}
	if request.Selection.Key != "" {
		key, ok := d.CanonicalJobScopeKey(request.Selection.Key)
		if !ok {
			return d.ProcessDefinitionDiscoveryResult{}, fmt.Errorf("%w: invalid process-definition key", d.ErrValidation)
		}
		definition, err := api.GetProcessDefinition(ctx, key, opts...)
		if err != nil {
			return d.ProcessDefinitionDiscoveryResult{}, err
		}
		if definition.Key != key || definition.TenantId == "" {
			return d.ProcessDefinitionDiscoveryResult{}, fmt.Errorf("%w: mismatched process-definition lookup identity", d.ErrMalformedResponse)
		}
		status.Complete, status.CandidatesSeen = true, 1
		return newAllProcessDefinitionsPurgeDiscovery(request, []d.ProcessDefinition{definition}, status), nil
	}

	var raw []d.ProcessDefinition
	seen := make(map[string]d.ProcessDefinition)
	latest := request.Selection.IsLatestVersion
	search := d.ProcessDefinitionSearchRequest{
		Filter: request.Selection, Page: d.ProcessDefinitionPageRequest{Size: status.BatchSize}, Latest: latest,
	}
	atLimit := func() bool { return request.Limit > 0 && len(seen) >= int(request.Limit) }
	pages, err := pdsvc.SearchProcessDefinitionsPages(ctx, api, search, func(step d.ProcessDefinitionSearchPageStep) (d.ProcessDefinitionSearchPageAction, error) {
		// Commit the page to the preview only after all of its rows pass validation.
		pageKeys := make(map[string]d.ProcessDefinition, len(step.Page.Items))
		for _, row := range step.Page.Items {
			prior, known := seen[row.Key]
			if samePage, ok := pageKeys[row.Key]; ok {
				prior, known = samePage, true
			}
			if !purgeDefinitionMatches(row, request.Selection, tenant) || (known && !samePurgeDefinition(prior, row)) {
				return d.ProcessDefinitionSearchPageActionStop, fmt.Errorf("%w: inconsistent process-definition discovery row", d.ErrMalformedResponse)
			}
			pageKeys[row.Key] = row
		}
		selected := 0
		for _, row := range step.Page.Items {
			if _, known := seen[row.Key]; !known {
				if !latest && atLimit() {
					continue
				}
				seen[row.Key] = row
				selected++
			}
			raw = append(raw, row)
		}
		status.Pages++
		status.CandidatesSeen += len(step.Page.Items)
		reportAllProcessDefinitionsPurgeDiscoveryProgress(request, step.Page, status, selected, len(seen), !latest && atLimit())
		if !latest && atLimit() {
			return d.ProcessDefinitionSearchPageActionStop, nil
		}
		return d.ProcessDefinitionSearchPageActionContinue, nil
	}, opts...)

	if latest && err == nil {
		keep := make(map[string]bool)
		for _, row := range pages.Items {
			keep[row.Key] = true
		}
		raw = slices.DeleteFunc(raw, func(row d.ProcessDefinition) bool { return !keep[row.Key] })
		if request.Limit > 0 {
			var selected typex.Keys
			for _, row := range raw {
				selected = append(selected, row.Key)
			}
			keys := selected.Unique()
			if len(keys) >= int(request.Limit) {
				status.Limited = true
				clear(keep)
				for _, key := range keys[:request.Limit] {
					keep[key] = true
				}
				raw = slices.DeleteFunc(raw, func(row d.ProcessDefinition) bool { return !keep[row.Key] })
			}
		}
	} else if err == nil {
		status.Limited = atLimit()
	}
	status.Complete = err == nil && !status.Limited && pages.Completion == d.ProcessDefinitionSearchCompletionExhausted
	discovery := newAllProcessDefinitionsPurgeDiscovery(request, raw, status)
	if err != nil {
		discovery.Status = d.OpsWorkflowStepStatusFailed
		discovery.Notices = nil
	}
	return discovery, err
}

// purgeDefinitionMatches checks effective tenant and filtered identity independently of continuation.
func purgeDefinitionMatches(row d.ProcessDefinition, selection d.ProcessDefinitionFilter, tenant string) bool {
	key, ok := d.CanonicalJobScopeKey(row.Key)
	return ok && key == row.Key && row.TenantId != "" && (tenant == "" || row.TenantId == tenant) &&
		(selection.BpmnProcessId == "" || row.BpmnProcessId == selection.BpmnProcessId) &&
		(selection.ProcessVersion == 0 || row.ProcessVersion == selection.ProcessVersion) &&
		(selection.ProcessVersionTag == "" || row.ProcessVersionTag == selection.ProcessVersionTag)
}

// samePurgeDefinition compares only fields that determine the approved definition identity.
func samePurgeDefinition(a, b d.ProcessDefinition) bool {
	return a.Key == b.Key && a.TenantId == b.TenantId && a.BpmnProcessId == b.BpmnProcessId &&
		a.ProcessVersion == b.ProcessVersion && a.ProcessVersionTag == b.ProcessVersionTag
}

// validatePurgeListenerScope checks provenance and graph coverage before issuing or accepting approval.
func validatePurgeListenerScope(scope d.AllProcessDefinitionsPurgeScope, intent d.AllProcessDefinitionsPurgeIntent) error {
	incomplete := fmt.Errorf("%w: cancellation listener purge scope is incomplete or inconsistent", d.ErrPrecondition)
	discovery, plan := scope.Discovery, scope.DeletePlan
	keys := discovery.CandidateProcessDefinitionKeys
	size := allProcessDefinitionsPurgeDiscoverySize(d.AllProcessDefinitionsPurgeRequest{BatchSize: intent.BatchSize})
	if scope.Intent != intent || discovery.Filters != intent.Selection || discovery.LatestOnly != intent.Selection.IsLatestVersion ||
		discovery.Status != d.OpsWorkflowStepStatusPlanned || discovery.Complete == discovery.Limited ||
		len(discovery.Errors) != 0 || len(plan.Errors) != 0 ||
		!slices.Equal(discovery.DuplicateCandidateProcessDefinitionKeys, plan.DuplicateCandidateProcessDefinitionKeys) ||
		discovery.BatchSize != size || discovery.Limit != intent.Limit || discovery.CandidatesSeen < len(keys) ||
		len(keys) != discovery.CandidatesFrozen || len(keys) != discovery.CandidateProcessDefinitionCount ||
		len(keys) != len(discovery.CandidateProcessDefinitions) || len(keys) != len(plan.Items) ||
		!slices.Equal(keys, plan.CandidateProcessDefinitionKeys) || len(keys) != len(keys.Unique()) ||
		(intent.Limit > 0 && len(keys) > int(intent.Limit)) ||
		(discovery.Limited && (intent.Limit <= 0 || len(keys) != int(intent.Limit))) {
		return incomplete
	}
	if intent.Selection.Key == "" {
		if discovery.Pages <= 0 {
			return incomplete
		}
	} else {
		key, ok := d.CanonicalJobScopeKey(intent.Selection.Key)
		if !ok || !discovery.Complete || discovery.Pages != 0 || discovery.CandidatesSeen != 1 || len(keys) != 1 || keys[0] != key {
			return incomplete
		}
	}
	if len(keys) == 0 {
		if plan.Status != d.OpsWorkflowStepStatusSkipped || len(scope.Families) > 0 || plan.AffectedProcessInstanceCount != 0 ||
			plan.UnfinishedProcessInstanceCount != 0 || plan.TenantEvidence.TargetCount != 0 || len(plan.TenantEvidence.Targets) != 0 {
			return incomplete
		}
		return nil
	}
	if plan.Status != d.OpsWorkflowStepStatusPlanned || plan.RequiresForce ||
		!reflect.DeepEqual(plan.TenantEvidence, pdsvc.ProcessDefinitionPlanTenantEvidence(plan.Items)) {
		return incomplete
	}
	if err := pisvc.ValidateProcessInstanceDeletionFamilies(scope.Families); err != nil {
		return err
	}
	members := make(map[string]d.ProcessInstance)
	rootByKey := make(map[string]string)
	families := make(map[string]d.ProcessInstanceMutationFamily)
	for _, family := range scope.Families {
		root := family.Items[0]
		families[root.Key] = family
		for _, member := range family.Items {
			key, keyOK := d.CanonicalJobScopeKey(member.Key)
			def, defOK := d.CanonicalJobScopeKey(member.ProcessDefinitionKey)
			if !keyOK || key != member.Key || !defOK || def != member.ProcessDefinitionKey ||
				root.ParentKey != "" || member.TenantId == "" || member.TenantId != root.TenantId {
				return incomplete
			}
			members[member.Key], rootByKey[member.Key] = member, root.Key
		}
	}
	coveredRoots := make(map[string]bool)
	var unfinished int64
	for i, item := range plan.Items {
		row := discovery.CandidateProcessDefinitions[i]
		identity := d.ProcessDefinition{Key: item.Key, TenantId: item.TenantId, BpmnProcessId: item.BpmnProcessId, ProcessVersion: item.ProcessVersion, ProcessVersionTag: item.ProcessVersionTag}
		if row.Key != keys[i] || !samePurgeDefinition(row, identity) || row.TenantId == "" ||
			(intent.Selection.Key == "" && !purgeDefinitionMatches(row, intent.Selection, intent.Tenant)) {
			return incomplete
		}
		seeds := typex.Keys(item.UnfinishedProcessInstanceKeys)
		if item.UnfinishedProcessInstanceCount < 0 || int64(len(seeds)) < item.UnfinishedProcessInstanceCount || len(seeds) != len(seeds.Unique()) {
			return incomplete
		}
		unfinished += item.UnfinishedProcessInstances()
		var roots, collected typex.Keys
		for _, seed := range seeds {
			member, ok := members[seed]
			if !ok || member.ProcessDefinitionKey != item.Key || member.TenantId != item.TenantId {
				return incomplete
			}
			root := rootByKey[seed]
			roots = append(roots, root)
			coveredRoots[root] = true
		}
		roots = roots.Unique()
		for _, root := range roots {
			collected = append(collected, families[root].Keys...)
		}
		impact := item.CancellationPlan
		if !slices.Equal(roots, impact.Roots) || !slices.Equal(collected, impact.Collected) ||
			len(collected) != len(impact.TenantEvidence.Targets) || impact.Warning != "" || len(impact.MissingAncestors) != 0 ||
			(len(seeds) > 0 && impact.Outcome != d.TraversalOutcomeComplete) {
			return incomplete
		}
		for j, target := range impact.TenantEvidence.Targets {
			key := collected[j]
			if target.Key != key || target.TenantID != members[key].TenantId {
				return incomplete
			}
		}
	}
	if len(coveredRoots) != len(families) || int64(len(members)) != plan.AffectedProcessInstanceCount || unfinished != plan.UnfinishedProcessInstanceCount {
		return incomplete
	}
	return nil
}
