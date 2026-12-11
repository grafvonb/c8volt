// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package completion

import (
	"fmt"
	"reflect"
	"slices"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services/common"
)

// emptyCompletionScope is used only after validation has established authoritative membership.
func emptyCompletionScope(scope *d.CompiledJobScope) bool {
	return scope != nil && ((scope.Strategy == d.JobScopeDefinitionLookup && len(scope.DefinitionKeys) == 0) ||
		(scope.Strategy == d.JobScopeInstanceSearch && len(scope.InstanceKeys) == 0))
}

// validateCompletionScope checks route consistency and upstream proof without querying any service.
func validateCompletionScope(scope *d.CompiledJobScope, tenant string) error {
	invalid := fmt.Errorf("%w: inconsistent prepared job process scope", d.ErrValidation)
	if scope.Request == nil || scope.DiscoveryTenant != tenant {
		return invalid
	}
	for _, keys := range [][]string{scope.DefinitionKeys, scope.InstanceKeys} {
		for i, key := range keys {
			canonical, ok := d.CanonicalJobScopeKey(key)
			if !ok || canonical != key || (i > 0 && common.CompareJobScopeKeys(keys[i-1], key) >= 0) {
				return invalid
			}
		}
	}
	request := scope.Request
	if request.Search == nil {
		if scope.Strategy != d.JobScopeNative || len(request.Keys) == 0 || !slices.Equal(request.Keys, scope.InstanceKeys) ||
			scope.DefinitionID != "" || scope.DefinitionKey != "" || scope.DefinitionKeys != nil ||
			scope.DefinitionEvidence != nil || scope.InstanceEvidence != nil {
			return invalid
		}
		return nil
	}
	filter := request.Search.Filter
	if request.Keys != nil || scope.Strategy != common.JobProcessSearchStrategy(*request.Search) ||
		scope.DefinitionID != filter.BpmnProcessId || scope.DefinitionKey != filter.ProcessDefinitionKey {
		return invalid
	}
	switch scope.Strategy {
	case d.JobScopeNative:
		if (scope.DefinitionID == "" && scope.DefinitionKey == "") || scope.DefinitionKeys != nil || scope.InstanceKeys != nil ||
			scope.DefinitionEvidence != nil || scope.InstanceEvidence != nil {
			return invalid
		}
	case d.JobScopeDefinitionLookup:
		e := scope.DefinitionEvidence
		expected := d.ProcessDefinitionFilter{BpmnProcessId: filter.BpmnProcessId, ProcessVersion: filter.ProcessVersion, ProcessVersionTag: filter.ProcessVersionTag}
		if e == nil || !e.Exhausted || e.PageCount <= 0 || e.Tenant != tenant || e.Request.Filter != expected ||
			e.Request.Limit != 0 || e.Request.Latest || e.Request.Page.From != 0 || e.Request.Page.After != "" ||
			scope.DefinitionKeys == nil || len(scope.DefinitionKeys) != e.SelectedCount || scope.InstanceKeys != nil || scope.InstanceEvidence != nil {
			return invalid
		}
	case d.JobScopeInstanceSearch:
		e := scope.InstanceEvidence
		if e == nil || e.Origin != "search" || e.IgnoreTenant || e.Pages <= 0 || e.Completion != d.ProcessInstanceSearchCompletionExhausted ||
			e.Request.Cardinality != d.ProcessInstanceSelectionCollection || scope.InstanceKeys == nil ||
			scope.DefinitionKeys != nil || scope.DefinitionEvidence != nil {
			return invalid
		}
		req := e.Request.SearchRequest
		if req.DiscoveryTenant != tenant || !req.RequireExplicitContinuation ||
			req.Limit != 0 || req.Page.From != 0 || req.Page.After != "" ||
			!reflect.DeepEqual(req.Filter, filter) || req.LocalFilters != request.Search.LocalFilters {
			return invalid
		}
		seen := make(map[string]struct{}, len(e.Keys))
		for _, raw := range e.Keys {
			key, ok := d.CanonicalJobScopeKey(raw)
			if !ok {
				return invalid
			}
			seen[key] = struct{}{}
		}
		if len(seen) != len(scope.InstanceKeys) {
			return invalid
		}
		for _, key := range scope.InstanceKeys {
			if _, ok := seen[key]; !ok {
				return invalid
			}
		}
	default:
		return invalid
	}
	return nil
}

// matchesFrozenOwner requires the selected job to retain its discovery tenant and owner.
func matchesFrozenOwner(job d.Job, candidate d.CompletionCandidate) bool {
	owner, ok := d.CanonicalJobScopeKey(job.ProcessInstanceKey)
	return ok && owner == candidate.ProcessInstanceKey && job.TenantId == candidate.TenantId
}

// scopedJobStillMatches rechecks only job facts while using unchanged process membership.
func scopedJobStillMatches(job d.Job, candidate d.CompletionCandidate, matcher common.JobProcessScopeMatcher) bool {
	matches, err := matcher.Matches(job)
	return err == nil && matches && matchesFrozenOwner(job, candidate)
}
