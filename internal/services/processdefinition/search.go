// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package processdefinition

import (
	"context"
	"fmt"
	"math"
	"strings"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
)

// SearchProcessDefinitionsPages owns process-definition traversal and returns
// only validated pages as evidence, including when a later page fails.
func SearchProcessDefinitionsPages(ctx context.Context, api API, request d.ProcessDefinitionSearchRequest, visitor d.ProcessDefinitionSearchPageVisitor, opts ...services.CallOption) (result d.ProcessDefinitionSearchPagesResult, err error) {
	normalizeProcessDefinitionSearchRequest(&request)
	pageReq := request.Page
	traversalLimit := request.Limit
	if request.Latest {
		traversalLimit = 0
		request.Filter.IsLatestVersion = true
	}
	result = d.ProcessDefinitionSearchPagesResult{
		Items:      make([]d.ProcessDefinition, 0, minPositiveProcessDefinitionSearchSize(pageReq.Size, traversalLimit)),
		Limit:      request.Limit,
		Completion: d.ProcessDefinitionSearchCompletionIncomplete,
	}
	defer func() { result.Items = finalizeProcessDefinitionSearchItems(result.Items, request) }()
	if pageReq.From < 0 {
		return result, fmt.Errorf("%w: process-definition search offset cannot be negative", d.ErrValidation)
	}
	seenCursors := map[string]struct{}{pageReq.After: {}}
	seenOffsets := make(map[string]struct{})
	rawKeys := make(map[string]struct{})
	for {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		page, err := api.SearchProcessDefinitionsPage(ctx, request.Filter, pageReq, opts...)
		if err != nil {
			return result, err
		}
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if page.Request != pageReq {
			return result, malformedDefinitionContinuation("response request does not match")
		}
		for _, item := range page.Items {
			rawKeys[item.Key] = struct{}{}
		}
		observed := int64(request.Page.From) + int64(len(rawKeys))
		if err := validateDefinitionContinuation(page, observed); err != nil {
			return result, err
		}
		if page.EndCursor != "" {
			if _, seen := seenCursors[page.EndCursor]; seen {
				return result, malformedDefinitionContinuation("cursor did not advance or forms a cycle")
			}
			seenCursors[page.EndCursor] = struct{}{}
		}
		next := pageReq
		if page.OverflowState == d.ProcessInstanceOverflowStateHasMore {
			next, err = nextProcessDefinitionSearchPageRequest(page, seenOffsets)
			if err != nil {
				return result, err
			}
		}
		if result.Pages == math.MaxInt32 {
			return result, malformedDefinitionContinuation("page count overflow")
		}

		page.Items = limitProcessDefinitionSearchItems(page.Items, traversalLimit, int32(len(result.Items)))
		result.Items = append(result.Items, page.Items...)
		result.Pages++

		limitReached := processDefinitionSearchLimitReached(len(result.Items), traversalLimit)
		action := d.ProcessDefinitionSearchPageActionContinue
		if visitor != nil {
			action, err = visitor(d.ProcessDefinitionSearchPageStep{
				Page:            page,
				CumulativeCount: int32(len(result.Items)),
				LimitReached:    limitReached,
			})
			if err != nil {
				return result, err
			}
			if action != d.ProcessDefinitionSearchPageActionContinue && action != d.ProcessDefinitionSearchPageActionStop {
				return result, malformedDefinitionContinuation("unknown visitor action")
			}
		}
		if err := ctx.Err(); err != nil {
			return result, err
		}
		switch {
		case limitReached:
			result.Completion = d.ProcessDefinitionSearchCompletionLimitReached
		case page.OverflowState == d.ProcessInstanceOverflowStateNoMore:
			result.Completion = d.ProcessDefinitionSearchCompletionExhausted
		case action == d.ProcessDefinitionSearchPageActionStop:
			result.Completion = d.ProcessDefinitionSearchCompletionVisitorStopped
		default:
			pageReq = next
			continue
		}
		return result, nil
	}
}

// CollectProcessDefinitionWatchSnapshot collects one complete process-definition
// snapshot while keeping selector dispatch and page traversal in the service layer.
func CollectProcessDefinitionWatchSnapshot(ctx context.Context, api API, request d.ProcessDefinitionWatchSnapshotRequest, opts ...services.CallOption) (d.ProcessDefinitionWatchSnapshot, error) {
	switch {
	case request.Key != "":
		item, err := api.GetProcessDefinition(ctx, request.Key, opts...)
		if err != nil {
			return d.ProcessDefinitionWatchSnapshot{}, err
		}
		return newProcessDefinitionWatchSnapshot([]d.ProcessDefinition{item}, 1, nil), nil
	case request.Latest:
		return collectProcessDefinitionPagedWatchSnapshot(ctx, api, d.ProcessDefinitionSearchRequest{
			Filter: request.Filter,
			Page:   request.Page,
			Latest: true,
		}, opts...)
	default:
		return collectProcessDefinitionPagedWatchSnapshot(ctx, api, d.ProcessDefinitionSearchRequest{
			Filter: request.Filter,
			Page:   request.Page,
		}, opts...)
	}
}

// collectProcessDefinitionPagedWatchSnapshot publishes only an exhausted discovery as a snapshot.
func collectProcessDefinitionPagedWatchSnapshot(ctx context.Context, api API, request d.ProcessDefinitionSearchRequest, opts ...services.CallOption) (d.ProcessDefinitionWatchSnapshot, error) {
	var reportedTotal *d.ProcessDefinitionReportedTotal
	result, err := SearchProcessDefinitionsPages(ctx, api, request, func(step d.ProcessDefinitionSearchPageStep) (d.ProcessDefinitionSearchPageAction, error) {
		if reportedTotal == nil && step.Page.ReportedTotal != nil {
			copied := *step.Page.ReportedTotal
			reportedTotal = &copied
		}
		return d.ProcessDefinitionSearchPageActionContinue, nil
	}, opts...)
	if err != nil {
		return d.ProcessDefinitionWatchSnapshot{}, err
	}
	if result.Completion != d.ProcessDefinitionSearchCompletionExhausted {
		return d.ProcessDefinitionWatchSnapshot{}, malformedDefinitionContinuation("watch discovery was not exhausted")
	}
	return newProcessDefinitionWatchSnapshot(result.Items, result.Pages, reportedTotal), nil
}

// newProcessDefinitionWatchSnapshot derives count and empty metadata from the
// service-selected process-definition items.
func newProcessDefinitionWatchSnapshot(items []d.ProcessDefinition, pages int32, reportedTotal *d.ProcessDefinitionReportedTotal) d.ProcessDefinitionWatchSnapshot {
	return d.ProcessDefinitionWatchSnapshot{
		Items:         items,
		Total:         int32(len(items)),
		Pages:         pages,
		ReportedTotal: reportedTotal,
		Empty:         len(items) == 0,
	}
}

func normalizeProcessDefinitionSearchRequest(request *d.ProcessDefinitionSearchRequest) {
	if request.Page.Size <= 0 {
		request.Page.Size = MaxResultSize
	}
}

func minPositiveProcessDefinitionSearchSize(batchSize int32, limit int32) int {
	size := int(batchSize)
	if size <= 0 {
		size = int(MaxResultSize)
	}
	if limit > 0 && int(limit) < size {
		return int(limit)
	}
	return size
}

func processDefinitionSearchLimitReached(count int, limit int32) bool {
	return limit > 0 && count >= int(limit)
}

func limitProcessDefinitionSearchItems(items []d.ProcessDefinition, limit int32, cumulative int32) []d.ProcessDefinition {
	if limit <= 0 {
		return items
	}
	remaining := int(limit - cumulative)
	if remaining <= 0 {
		return nil
	}
	if len(items) > remaining {
		return items[:remaining]
	}
	return items
}

// validateDefinitionContinuation rejects ambiguous states and totals inconsistent with distinct raw observations.
func validateDefinitionContinuation(page d.ProcessDefinitionPage, observed int64) error {
	switch page.OverflowState {
	case d.ProcessInstanceOverflowStateNoMore, d.ProcessInstanceOverflowStateHasMore:
	default:
		return malformedDefinitionContinuation("unknown or indeterminate continuation state")
	}
	total := page.ReportedTotal
	if total == nil {
		return nil
	}
	if total.Count < 0 {
		return malformedDefinitionContinuation("negative reported total")
	}
	switch total.Kind {
	case d.ProcessDefinitionReportedTotalKindExact:
		if (page.OverflowState == d.ProcessInstanceOverflowStateHasMore && observed >= total.Count) ||
			(page.OverflowState == d.ProcessInstanceOverflowStateNoMore && observed != total.Count) {
			return malformedDefinitionContinuation("continuation contradicts exact total")
		}
	case d.ProcessDefinitionReportedTotalKindLowerBound:
		if page.OverflowState == d.ProcessInstanceOverflowStateNoMore && observed <= total.Count {
			return malformedDefinitionContinuation("terminal page before reported lower bound")
		}
	default:
		return malformedDefinitionContinuation("unknown reported total kind")
	}
	return nil
}

// nextProcessDefinitionSearchPageRequest uses cursor or raw offset progress, never a guessed sparse offset.
func nextProcessDefinitionSearchPageRequest(page d.ProcessDefinitionPage, seenOffsets map[string]struct{}) (d.ProcessDefinitionPageRequest, error) {
	current := page.Request
	position := int64(current.From) + int64(len(page.Items))
	if position > math.MaxInt32 {
		return current, malformedDefinitionContinuation("offset overflow")
	}
	if page.EndCursor == "" {
		if current.After != "" || position == int64(current.From) {
			return current, malformedDefinitionContinuation("missing continuation progress")
		}
		var signature strings.Builder
		for _, item := range page.Items {
			fmt.Fprintf(&signature, "%d:%s;", len(item.Key), item.Key)
		}
		key := signature.String()
		if _, seen := seenOffsets[key]; seen {
			return current, malformedDefinitionContinuation("offset page did not advance")
		}
		seenOffsets[key] = struct{}{}
	}
	return d.ProcessDefinitionPageRequest{From: int32(position), Size: current.Size, After: page.EndCursor}, nil
}

// malformedDefinitionContinuation retains a stable error class without leaking page cursors.
func malformedDefinitionContinuation(reason string) error {
	return fmt.Errorf("%w: invalid process-definition search metadata: %s", d.ErrMalformedResponse, reason)
}

// sortedProcessDefinitionSearchItems applies final version-neutral ordering
// after traversal without changing page visitor progress or limit selection.
func sortedProcessDefinitionSearchItems(items []d.ProcessDefinition) []d.ProcessDefinition {
	d.SortProcessDefinitionsCanonical(items)
	return items
}

func finalizeProcessDefinitionSearchItems(items []d.ProcessDefinition, request d.ProcessDefinitionSearchRequest) []d.ProcessDefinition {
	if request.Latest {
		items = latestProcessDefinitionSearchItems(items)
		items = sortedProcessDefinitionSearchItems(items)
		return limitProcessDefinitionSearchItems(items, request.Limit, 0)
	}
	return sortedProcessDefinitionSearchItems(items)
}

type processDefinitionLatestGroupKey struct {
	tenantID      string
	bpmnProcessID string
}

func latestProcessDefinitionSearchItems(items []d.ProcessDefinition) []d.ProcessDefinition {
	latestByGroup := make(map[processDefinitionLatestGroupKey]d.ProcessDefinition, len(items))
	for _, item := range items {
		group := processDefinitionLatestGroupKey{
			tenantID:      item.TenantId,
			bpmnProcessID: item.BpmnProcessId,
		}
		current, ok := latestByGroup[group]
		if !ok || processDefinitionSearchLatestCandidateLess(item, current) {
			latestByGroup[group] = item
		}
	}
	out := make([]d.ProcessDefinition, 0, len(latestByGroup))
	for _, item := range latestByGroup {
		out = append(out, item)
	}
	return out
}

func processDefinitionSearchLatestCandidateLess(candidate, current d.ProcessDefinition) bool {
	if candidate.ProcessVersion > current.ProcessVersion {
		return true
	}
	if candidate.ProcessVersion < current.ProcessVersion {
		return false
	}
	return candidate.Key < current.Key
}
