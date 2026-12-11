// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package job

import (
	"context"
	"fmt"
	"github.com/grafvonb/c8volt/internal/services/common"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/toolx"
)

// compileSearch resolves required upstream membership before the raw job adapter can run.
func (s *processScopedJobs) compileSearch(ctx context.Context, query d.JobSearchQuery, opts ...services.CallOption) (d.JobSearchQuery, error) {
	scope, err := s.resolveJobProcessScope(ctx, query, opts...)
	if err != nil {
		return query, err
	}
	query.ProcessScope = nil
	query.CompiledScope = scope
	if scope != nil {
		query.SortByKey = true
	}
	return query, nil
}

// SearchJobs uses the same native scoped traversal as visitor-driven reads.
func (s *processScopedJobs) SearchJobs(ctx context.Context, query d.JobSearchQuery, opts ...services.CallOption) (d.JobSearchResult, error) {
	compiled, err := s.compileSearch(ctx, query, opts...)
	if err != nil {
		return d.JobSearchResult{}, err
	}
	if compiled.CompiledScope == nil {
		return s.API.SearchJobs(ctx, compiled, opts...)
	}
	result, err := s.searchScopedPages(ctx, compiled, nil, opts...)
	return d.JobSearchResult{Items: result.Items, Limit: result.Limit}, err
}

// SearchJobsPages preserves backend advancement and exposes selected pages to the caller.
func (s *processScopedJobs) SearchJobsPages(ctx context.Context, query d.JobSearchQuery, visitor d.JobSearchPageVisitor, opts ...services.CallOption) (d.JobSearchPagesResult, error) {
	compiled, err := s.compileSearch(ctx, query, opts...)
	if err != nil {
		return d.JobSearchPagesResult{}, err
	}
	if compiled.CompiledScope == nil {
		return s.API.SearchJobsPages(ctx, compiled, visitor, opts...)
	}
	return s.searchScopedPages(ctx, compiled, visitor, opts...)
}

// SearchJobsPage classifies a standalone page request while retaining the adapter's raw metadata.
func (s *processScopedJobs) SearchJobsPage(ctx context.Context, query d.JobSearchQuery, page d.JobPageRequest, opts ...services.CallOption) (d.JobSearchPage, error) {
	compiled, err := s.compileSearch(ctx, query, opts...)
	if err != nil {
		return d.JobSearchPage{}, err
	}
	if emptyResolvedJobScope(compiled.CompiledScope) {
		return d.JobSearchPage{Items: []d.Job{}, Request: page, OverflowState: d.ProcessInstanceOverflowStateNoMore, NextFrom: page.From}, nil
	}
	raw, err := s.API.SearchJobsPage(ctx, compiled, page, opts...)
	if err != nil || compiled.CompiledScope == nil {
		return raw, err
	}
	matcher := newScopedJobMatcher(compiled)
	raw.Items, err = matcher.selectJobs(raw.Items, compiled.Limit)
	return raw, err
}

// SearchJobsTotal counts exhausted unique matches because raw totals precede defensive filters.
func (s *processScopedJobs) SearchJobsTotal(ctx context.Context, query d.JobSearchQuery, opts ...services.CallOption) (int64, error) {
	compiled, err := s.compileSearch(ctx, query, opts...)
	if err != nil {
		return 0, err
	}
	if compiled.CompiledScope == nil {
		return s.API.SearchJobsTotal(ctx, compiled, opts...)
	}
	compiled.Limit = 0
	selected, err := s.searchScopedPages(ctx, compiled, nil, opts...)
	if err != nil {
		return 0, err
	}
	return int64(len(selected.Items)), nil
}

// searchScopedPages applies the cap to retained unique matches while the adapter owns all raw traversal.
func (s *processScopedJobs) searchScopedPages(ctx context.Context, query d.JobSearchQuery, visitor d.JobSearchPageVisitor, opts ...services.CallOption) (d.JobSearchPagesResult, error) {
	result := d.JobSearchPagesResult{Items: []d.Job{}, Limit: query.Limit}
	if emptyResolvedJobScope(query.CompiledScope) {
		return result, ctx.Err()
	}
	matcher := newScopedJobMatcher(query)
	query.Limit = 0
	_, err := s.API.SearchJobsPages(ctx, query, func(step d.JobSearchPageStep) (d.JobSearchPageAction, error) {
		remaining := int32(0)
		if result.Limit > 0 {
			remaining = result.Limit - int32(len(result.Items))
		}
		items, err := matcher.selectJobs(step.Page.Items, remaining)
		if err != nil {
			return d.JobSearchPageActionStop, err
		}
		result.Items = append(result.Items, items...)
		result.Pages++

		step.CumulativeCount = int32(len(result.Items))
		step.LimitReached = result.Limit > 0 && step.CumulativeCount >= result.Limit
		if visitor != nil {
			step.Page.Items = toolx.MapSlice(items, cloneScopedJob)
			action, err := visitor(step)
			if err != nil || action == d.JobSearchPageActionStop {
				return action, err
			}
		}
		if step.LimitReached {
			return d.JobSearchPageActionStop, nil
		}
		return d.JobSearchPageActionContinue, nil
	}, opts...)
	if err != nil {
		return result, err
	}
	return result, ctx.Err()
}

// scopedJobMatcher holds the independent query and traversal-wide selected identities.
type scopedJobMatcher struct {
	jobFilter    d.CompletionFilter
	tenant       string
	processScope common.JobProcessScopeMatcher
	selectedKeys map[string]struct{}
}

// newScopedJobMatcher builds indexes only for actual key restrictions.
func newScopedJobMatcher(query d.JobSearchQuery) scopedJobMatcher {
	return scopedJobMatcher{
		jobFilter: d.CompletionFilter{
			State: query.State, Type: query.Type, ElementInstanceKey: query.ElementInstanceKey, ElementId: query.ElementId,
			Worker: query.Worker, Retries: toolx.CopyPtr(query.Retries), Kind: query.Kind, ListenerEventType: query.ListenerEventType,
		},
		tenant: query.CompiledScope.DiscoveryTenant, processScope: common.NewJobProcessScopeMatcher(query.CompiledScope),
		selectedKeys: make(map[string]struct{}),
	}
}

// selectJobs applies tenant, job and native predicates before unique accounting or caps.
func (m scopedJobMatcher) selectJobs(raw []d.Job, limit int32) ([]d.Job, error) {
	selected := make([]d.Job, 0, len(raw))
	for _, item := range raw {
		if !m.jobFilter.MatchesJob(item, m.tenant) {
			continue
		}
		matches, err := m.processScope.Matches(item)
		if err != nil {
			return nil, err
		}
		if !matches {
			continue
		}
		key, ok := d.CanonicalJobScopeKey(item.Key)
		if !ok {
			return nil, fmt.Errorf("%w: selected job has an invalid key", d.ErrMalformedResponse)
		}
		if _, exists := m.selectedKeys[key]; exists {
			continue
		}
		m.selectedKeys[key] = struct{}{}
		item.Key = key
		selected = append(selected, cloneScopedJob(item))
		if limit > 0 && len(selected) == int(limit) {
			break
		}
	}
	return selected, nil
}

// cloneScopedJob prevents result fields and visitor observations from sharing mutable facts.
func cloneScopedJob(item d.Job) d.Job {
	item.ProcessDefinitionId = toolx.CopyPtr(item.ProcessDefinitionId)
	item.ProcessDefinitionKey = toolx.CopyPtr(item.ProcessDefinitionKey)
	item.BusinessId = toolx.CopyPtr(item.BusinessId)
	item.CreationTime = toolx.CopyPtr(item.CreationTime)
	item.EndTime = toolx.CopyPtr(item.EndTime)
	item.Deadline = toolx.CopyPtr(item.Deadline)
	return item
}
