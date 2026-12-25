// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package processdefinition

import (
	"context"
	"fmt"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	pisvc "github.com/grafvonb/c8volt/internal/services/processinstance"
	"github.com/grafvonb/c8volt/internal/services/processinstance/searchpaging"
	"github.com/grafvonb/c8volt/toolx/logging"
	"github.com/grafvonb/c8volt/typex"
)

// PreviewFrozenProcessDefinitionDeletion retains exact cancellation families from a force-impact preview.
// Definitions sharing instances are expanded in one traversal and share the same family evidence.
func PreviewFrozenProcessDefinitionDeletion(ctx context.Context, pdAPI API, piAPI pisvc.API, definitions []d.ProcessDefinition, workers int, opts ...services.CallOption) (d.DeleteProcessDefinitionPlan, []d.ProcessInstanceMutationFamily, error) {
	var plan d.DeleteProcessDefinitionPlan
	var seeds []d.ProcessInstance
	if len(definitions) == 0 {
		return plan, nil, ctx.Err()
	}
	stopActivity := logging.StartActivityWithImportance(ctx, fmt.Sprintf("checking unfinished pi and roots for %d pd; dry run", len(definitions)), logging.ActivityImportanceBatch)
	defer stopActivity()
	for _, selected := range definitions {
		pd, err := readProcessDefinitionDeleteStatistics(ctx, pdAPI, selected.Key, opts...)
		if err != nil {
			return plan, nil, err
		}
		if pd.Key != selected.Key || pd.TenantId != selected.TenantId || pd.BpmnProcessId != selected.BpmnProcessId ||
			pd.ProcessVersion != selected.ProcessVersion || pd.ProcessVersionTag != selected.ProcessVersionTag {
			return plan, nil, fmt.Errorf("%w: process-definition identity changed during impact discovery", d.ErrMalformedResponse)
		}
		item, err := processDefinitionDeletePlanBase(selected.Key, pd)
		if err != nil {
			return plan, nil, err
		}
		if item.UnfinishedProcessInstanceCount < 0 || item.ActiveProcessInstanceCount < 0 || item.SuspendedProcessInstanceCount < 0 {
			return plan, nil, fmt.Errorf("%w: negative process-definition impact count", d.ErrMalformedResponse)
		}
		if item.UnfinishedProcessInstanceCount > 0 {
			found, err := discoverFrozenDefinitionSeeds(ctx, piAPI, item, opts...)
			if err != nil {
				return plan, nil, err
			}
			if int64(len(found)) < item.UnfinishedProcessInstanceCount {
				return plan, nil, fmt.Errorf("%w: unfinished discovery does not cover the observed impact count", d.ErrMalformedResponse)
			}
			setProcessDefinitionUnfinishedKeys(&item, found)
			seeds = append(seeds, found...)
		}
		plan.Items = append(plan.Items, item)
		plan.ProcessDefinitionKeys = append(plan.ProcessDefinitionKeys, item.Key)
	}
	families, err := pisvc.DryRunFrozenCancellationFamilies(ctx, piAPI, seeds, workers, opts...)
	if err != nil {
		return plan, nil, err
	}
	projectFrozenCancellationImpact(plan.Items, families)
	plan.TenantEvidence = ProcessDefinitionPlanTenantEvidence(plan.Items)
	return plan, families, nil
}

// discoverFrozenDefinitionSeeds validates raw page ownership and continuation before deduplicating.
func discoverFrozenDefinitionSeeds(ctx context.Context, api pisvc.API, item d.DeleteProcessDefinitionPlanItem, opts ...services.CallOption) ([]d.ProcessInstance, error) {
	filter, err := unfinishedProcessDefinitionInstanceFilter(api, item.Key)
	if err != nil {
		return nil, err
	}
	request := d.ProcessInstanceSearchRequest{
		Filter: filter, Page: d.ProcessInstancePageRequest{Size: 500}, RequireExplicitContinuation: true,
	}
	var seeds []d.ProcessInstance
	seen := make(map[string]d.ProcessInstance)
	_, err = searchpaging.Walk(ctx, api, request, false, func(page d.ProcessInstancePage, _ int32) (d.ProcessInstanceSearchCompletion, error) {
		for _, raw := range page.Items {
			seed := d.PurgeProcessInstanceFacts(raw)
			key, positive := d.CanonicalJobScopeKey(seed.Key)
			previous, known := seen[seed.Key]
			if !positive || key != seed.Key || seed.ProcessDefinitionKey != item.Key || seed.TenantId != item.TenantId ||
				!seed.State.In(d.StateActive, d.StateSuspended) || (filter.State == d.StateActive && !seed.State.In(d.StateActive)) ||
				(known && previous.ParentKey != seed.ParentKey) {
				return "", fmt.Errorf("%w: inconsistent unfinished process-instance observation", d.ErrMalformedResponse)
			}
			if !known {
				seen[seed.Key] = seed
				seeds = append(seeds, seed)
			}
		}
		return "", nil
	}, opts...)
	return seeds, err
}

// projectFrozenCancellationImpact derives each definition's existing display fields from the frozen graph.
func projectFrozenCancellationImpact(items []d.DeleteProcessDefinitionPlanItem, families []d.ProcessInstanceMutationFamily) {
	familyByKey := make(map[string]d.ProcessInstanceMutationFamily)
	for _, family := range families {
		for _, key := range family.Keys {
			familyByKey[key] = family
		}
	}
	for i := range items {
		item := &items[i]
		var roots typex.Keys
		for _, seed := range item.UnfinishedProcessInstanceKeys {
			roots = append(roots, familyByKey[seed].RootKey)
		}
		if len(roots) == 0 {
			continue
		}
		impact := d.DryRunPIKeyExpansion{Roots: roots.Unique(), Outcome: d.TraversalOutcomeComplete}
		tenants := common.NewTenantEvidenceAccumulator()
		var targets []d.TenantEvidenceTarget
		for _, root := range impact.Roots {
			family := familyByKey[root]
			impact.Collected = append(impact.Collected, family.Keys...)
			for _, member := range family.Items {
				tenants.Add(member.Key, member.TenantId)
				targets = append(targets, d.TenantEvidenceTarget{Key: member.Key, TenantID: member.TenantId})
				if !member.State.IsTerminal() {
					impact.RequiresCancelBeforeDelete = append(impact.RequiresCancelBeforeDelete, member)
				}
			}
		}
		impact.TenantEvidence = domainTenantEvidenceFromSnapshot(tenants.Snapshot())
		impact.TenantEvidence.Targets = targets
		item.CancellationPlan = impact
	}
}
