// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/grafvonb/c8volt/toolx"
)

// ProcessScopeRequest selects explicit owning instances or process search predicates.
type ProcessScopeRequest struct {
	Keys   []string            `json:"keys,omitempty"`
	Search *ProcessScopeSearch `json:"search,omitempty"`
}

// ProcessScopeSearch carries process predicates without discovery controls.
type ProcessScopeSearch struct {
	Filter       ProcessInstanceFilter             `json:"filter"`
	LocalFilters ProcessInstanceSearchLocalFilters `json:"localFilters"`
}

// Clone detaches scope provenance from its caller before compilation or preparation.
func (r *ProcessScopeRequest) Clone() *ProcessScopeRequest {
	if r == nil {
		return nil
	}
	out := &ProcessScopeRequest{Keys: slices.Clone(r.Keys), Search: toolx.CopyPtr(r.Search)}
	if out.Search != nil {
		f := &out.Search.Filter
		f.BusinessId = toolx.CopyPtr(f.BusinessId)
		f.States = slices.Clone(f.States)
		f.HasParent = toolx.CopyPtr(f.HasParent)
		f.HasIncident = toolx.CopyPtr(f.HasIncident)
		f.VariableFilters.Clauses = toolx.MapSlice(f.VariableFilters.Clauses, func(clause ProcessInstanceVariableFilterClause) ProcessInstanceVariableFilterClause {
			clause.Exists = toolx.CopyPtr(clause.Exists)
			return clause
		})
	}
	return out
}

// JobScopeStrategy identifies the discovery necessary to compile process predicates.
type JobScopeStrategy string

const (
	// JobScopeNative needs only the job endpoint.
	JobScopeNative JobScopeStrategy = "native_job"
	// JobScopeDefinitionLookup resolves version/tag constraints through definitions.
	JobScopeDefinitionLookup JobScopeStrategy = "definition_lookup"
	// JobScopeInstanceSearch evaluates predicates on process instances.
	JobScopeInstanceSearch JobScopeStrategy = "instance_search"
)

// JobScopeDefinitionEvidence attests to the definition traversal used to resolve version/tag criteria.
type JobScopeDefinitionEvidence struct {
	Request       ProcessDefinitionSearchRequest
	PageCount     int32
	SelectedCount int
	Exhausted     bool
	Tenant        string
}

// CompiledJobScope retains normalized input and independent native restrictions.
// Nil key sets are absent. An empty resolved set requires exhausted upstream evidence.
type CompiledJobScope struct {
	Strategy           JobScopeStrategy
	Request            *ProcessScopeRequest
	DefinitionID       string
	DefinitionKey      string
	DefinitionKeys     []string
	InstanceKeys       []string
	DefinitionEvidence *JobScopeDefinitionEvidence
	InstanceEvidence   *ProcessInstanceSelection
	DiscoveryTenant    string
}

// CanonicalJobScopeKey normalizes a positive decimal key without losing integer precision.
func CanonicalJobScopeKey(key string) (string, bool) {
	for _, digit := range key {
		if digit < '0' || digit > '9' {
			return "", false
		}
	}
	n, err := strconv.ParseInt(key, 10, 64)
	if err != nil || n <= 0 {
		return "", false
	}
	return strconv.FormatInt(n, 10), true
}

// ValidateProcessScopeTransport guards the adapter boundary against omitted or conflicting scope restrictions.
func (q JobSearchQuery) ValidateProcessScopeTransport() error {
	if q.ProcessScope != nil {
		return fmt.Errorf("%w: process-scoped job search must be compiled before transport", ErrValidation)
	}
	scope := q.CompiledScope
	if scope == nil {
		return nil
	}
	if q.Key != "" || q.ProcessInstanceKey != "" || (scope.DefinitionKey != "" && scope.DefinitionKeys != nil) {
		return fmt.Errorf("%w: conflicting scoped job transport predicates", ErrValidation)
	}
	if scope.DefinitionID == "" && scope.DefinitionKey == "" && scope.DefinitionKeys == nil && scope.InstanceKeys == nil {
		return fmt.Errorf("%w: scoped job transport requires a native predicate", ErrValidation)
	}
	for _, keys := range [][]string{scope.DefinitionKeys, scope.InstanceKeys} {
		if keys != nil && len(keys) == 0 {
			return fmt.Errorf("%w: empty job scope must be resolved before transport", ErrValidation)
		}
		for _, key := range keys {
			if canonical, ok := CanonicalJobScopeKey(key); !ok || key != canonical {
				return fmt.Errorf("%w: invalid compiled job scope key", ErrValidation)
			}
		}
	}
	if key := scope.DefinitionKey; key != "" {
		if canonical, ok := CanonicalJobScopeKey(key); !ok || key != canonical {
			return fmt.Errorf("%w: invalid compiled process definition key", ErrValidation)
		}
	}
	return nil
}
