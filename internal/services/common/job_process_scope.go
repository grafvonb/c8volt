// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package common

import (
	"cmp"
	"fmt"
	"strings"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/toolx"
)

// JobProcessSearchStrategy selects the discovery needed by normalized process predicates.
// An empty result represents a neutral search.
func JobProcessSearchStrategy(search d.ProcessScopeSearch) d.JobScopeStrategy {
	filter, local := search.Filter, search.LocalFilters
	switch {
	case filter.BusinessId != nil || filter.State != "" || len(filter.States) != 0 || filter.ParentKey != "" ||
		filter.HasParent != nil || filter.HasIncident != nil || filter.StartDateAfter != "" || filter.StartDateBefore != "" ||
		filter.EndDateAfter != "" || filter.EndDateBefore != "" || len(filter.VariableFilters.Clauses) != 0 ||
		local.Active() || local.IncidentState != "":
		return d.JobScopeInstanceSearch
	case filter.ProcessVersion != 0 || filter.ProcessVersionTag != "":
		return d.JobScopeDefinitionLookup
	case filter.BpmnProcessId != "" || filter.ProcessDefinitionKey != "":
		return d.JobScopeNative
	default:
		return ""
	}
}

// JobProcessScopeMatcher checks native observations against compiled, fixed restrictions.
// A zero value represents the ordinary unscoped path.
type JobProcessScopeMatcher struct {
	scope          *d.CompiledJobScope
	definitionKeys map[string]struct{}
	instanceKeys   map[string]struct{}
}

// NewJobProcessScopeMatcher builds membership indexes only for actual key sets.
func NewJobProcessScopeMatcher(scope *d.CompiledJobScope) JobProcessScopeMatcher {
	if scope == nil {
		return JobProcessScopeMatcher{}
	}
	return JobProcessScopeMatcher{scope: scope, definitionKeys: jobKeySet(scope.DefinitionKeys), instanceKeys: jobKeySet(scope.InstanceKeys)}
}

// jobKeySet keeps absent restrictions distinguishable from explicitly empty membership.
func jobKeySet(keys []string) map[string]struct{} {
	if keys == nil {
		return nil
	}
	set := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		set[key] = struct{}{}
	}
	return set
}

// Matches requires verifiable native facts for every applicable restriction.
func (m JobProcessScopeMatcher) Matches(item d.Job) (bool, error) {
	if m.scope == nil {
		return true, nil
	}
	idMatches := true
	if m.scope.DefinitionID != "" {
		if item.ProcessDefinitionId == nil || strings.TrimSpace(*item.ProcessDefinitionId) == "" {
			return false, fmt.Errorf("%w: scoped job is missing its process definition ID", d.ErrMalformedResponse)
		}
		idMatches = *item.ProcessDefinitionId == m.scope.DefinitionID
	}
	definitionMatches := true
	if m.scope.DefinitionKey != "" || m.definitionKeys != nil {
		key, ok := d.CanonicalJobScopeKey(toolx.Deref(item.ProcessDefinitionKey, ""))
		if !ok {
			return false, fmt.Errorf("%w: scoped job is missing a valid process definition key", d.ErrMalformedResponse)
		}
		if m.scope.DefinitionKey != "" {
			definitionMatches = key == m.scope.DefinitionKey
		}
		if m.definitionKeys != nil {
			_, inSet := m.definitionKeys[key]
			definitionMatches = definitionMatches && inSet
		}
	}
	instanceMatches := true
	if m.instanceKeys != nil {
		key, ok := d.CanonicalJobScopeKey(item.ProcessInstanceKey)
		if !ok {
			return false, fmt.Errorf("%w: scoped job is missing a valid process-instance key", d.ErrMalformedResponse)
		}
		_, instanceMatches = m.instanceKeys[key]
	}
	return idMatches && definitionMatches && instanceMatches, nil
}

// CompareJobScopeKeys orders canonical positive decimals numerically.
func CompareJobScopeKeys(a, b string) int {
	if order := cmp.Compare(len(a), len(b)); order != 0 {
		return order
	}
	return strings.Compare(a, b)
}
