// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package searchpaging

import (
	"context"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
)

// CollectChildren exhausts child pages and retains partial observations on failure.
// Strict callers require authoritative continuation and consistent repeated observations.
func CollectChildren(ctx context.Context, api API, parent string, opts ...services.CallOption) ([]d.ProcessInstance, error) {
	strict := services.ApplyCallOptions(opts).RequireExplicitProcessInstanceContinuation
	request := d.ProcessInstanceSearchRequest{
		Filter:                      d.ProcessInstanceFilter{ParentKey: parent},
		Page:                        d.ProcessInstancePageRequest{Size: 1000},
		RequireExplicitContinuation: strict,
	}
	items := make([]d.ProcessInstance, 0)
	seen := make(map[string]struct{})
	facts := make(map[string]d.ProcessInstance)
	_, err := Walk(ctx, api, request, false, func(page d.ProcessInstancePage, _ int32) (d.ProcessInstanceSearchCompletion, error) {
		if strict {
			for _, item := range page.Items {
				previous, known := facts[item.Key]
				if item.ParentKey != parent || (known && (item.ParentKey != previous.ParentKey ||
					item.ProcessDefinitionKey != previous.ProcessDefinitionKey || item.TenantId != previous.TenantId)) {
					return "", MalformedMetadata("inconsistent child membership")
				}
				facts[item.Key] = item
			}
		}
		items = append(items, DistinctItems(page.Items, seen)...)
		return "", nil
	}, opts...)
	return items, err
}
