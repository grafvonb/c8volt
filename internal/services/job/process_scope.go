// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package job

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/grafvonb/c8volt/config"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/internal/services/incident"
	"github.com/grafvonb/c8volt/internal/services/incidentfilter"
	"github.com/grafvonb/c8volt/internal/services/processdefinition"
	"github.com/grafvonb/c8volt/internal/services/processinstance"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/grafvonb/c8volt/typex"
)

// processScopedJobs delegates ordinary job operations and coordinates scoped discovery.
type processScopedJobs struct {
	API
	definitions processdefinition.API
	instances   processinstance.API
	incidents   incident.API
	version     toolx.CamundaVersion
	tenant      string
}

// NewWithProcessScope composes job discovery with the dependencies used by process selection.
func NewWithProcessScope(raw API, definitions processdefinition.API, instances processinstance.API, incidents incident.API, cfg *config.Config) API {
	return &processScopedJobs{API: raw, definitions: definitions, instances: instances, incidents: incidents,
		version: cfg.App.CamundaVersion, tenant: common.EffectiveTenant(cfg)}
}

// compileJobProcessScope validates and detaches original predicates before choosing the cheapest complete route.
func compileJobProcessScope(query d.JobSearchQuery, tenant string, version toolx.CamundaVersion) (*d.CompiledJobScope, error) {
	if query.CompiledScope != nil {
		return nil, fmt.Errorf("%w: compiled job scope belongs to adapter queries", d.ErrValidation)
	}
	if query.ProcessScope == nil {
		return nil, nil
	}
	if query.Key != "" || query.ProcessInstanceKey != "" {
		return nil, fmt.Errorf("%w: process scope conflicts with a job key or singular process-instance key", d.ErrValidation)
	}
	scope := &d.CompiledJobScope{Strategy: d.JobScopeNative, Request: query.ProcessScope.Clone(), DiscoveryTenant: tenant}
	request := scope.Request
	if request.Keys != nil {
		if request.Search != nil || len(request.Keys) == 0 {
			return nil, fmt.Errorf("%w: explicit process-instance keys must be nonempty and cannot accompany process search criteria", d.ErrValidation)
		}
		keys, err := common.NormalizeProcessInstanceKeys(typex.Keys(request.Keys))
		if err != nil {
			return nil, err
		}
		for i, key := range keys {
			canonical, ok := d.CanonicalJobScopeKey(key)
			if !ok {
				return nil, fmt.Errorf("%w: invalid process-instance scope key", d.ErrValidation)
			}
			keys[i] = canonical
		}
		// Canonical positive decimals sort numerically by length, then digits.
		slices.SortFunc(keys, func(a, b string) int {
			if order := cmp.Compare(len(a), len(b)); order != 0 {
				return order
			}
			return strings.Compare(a, b)
		})
		request.Keys = keys
		scope.InstanceKeys = slices.Clone(request.Keys)
		return scope, nil
	}
	if request.Search == nil {
		return nil, fmt.Errorf("%w: process scope requires explicit keys or search criteria", d.ErrValidation)
	}

	f := &request.Search.Filter
	local := &request.Search.LocalFilters
	neutral := strings.EqualFold(strings.TrimSpace(f.State.String()), d.StateAll.String())
	if err := normalizeJobProcessSearch(f, local, version); err != nil {
		return nil, err
	}
	scope.DefinitionID = f.BpmnProcessId
	scope.DefinitionKey = f.ProcessDefinitionKey
	switch {
	case hasInstanceCriteria(*f, *local):
		scope.Strategy = d.JobScopeInstanceSearch
	case f.ProcessVersion != 0 || f.ProcessVersionTag != "":
		scope.Strategy = d.JobScopeDefinitionLookup
	case scope.DefinitionID != "" || scope.DefinitionKey != "":
	case neutral:
		return nil, nil
	default:
		return nil, fmt.Errorf("%w: process scope has no search criteria", d.ErrValidation)
	}
	return scope, nil
}

// normalizeJobProcessSearch checks selection dependencies and capability rules without consulting any upstream service.
func normalizeJobProcessSearch(f *d.ProcessInstanceFilter, local *d.ProcessInstanceSearchLocalFilters, version toolx.CamundaVersion) error {
	if f.Key != "" {
		return fmt.Errorf("%w: use explicit scope keys for a process-instance identity", d.ErrValidation)
	}
	if f.ProcessDefinitionKey != "" && (f.BpmnProcessId != "" || f.ProcessVersion != 0 || f.ProcessVersionTag != "") {
		return fmt.Errorf("%w: process definition key conflicts with BPMN ID, version or version tag", d.ErrValidation)
	}
	if (f.ProcessVersion != 0 || f.ProcessVersionTag != "") && f.BpmnProcessId == "" {
		return fmt.Errorf("%w: process version and version tag require a BPMN process ID", d.ErrValidation)
	}
	if (f.BpmnProcessId != "" && strings.TrimSpace(f.BpmnProcessId) == "") ||
		(f.ProcessVersionTag != "" && strings.TrimSpace(f.ProcessVersionTag) == "") {
		return fmt.Errorf("%w: BPMN process ID and version tag must not be blank", d.ErrValidation)
	}
	for _, key := range []*string{&f.ProcessDefinitionKey, &f.ParentKey} {
		if *key != "" {
			canonical, ok := d.CanonicalJobScopeKey(strings.TrimSpace(*key))
			if !ok {
				return fmt.Errorf("%w: invalid process definition or parent key", d.ErrValidation)
			}
			*key = canonical
		}
	}
	if err := common.ValidateBusinessIDSearch(f.BusinessId, version); err != nil {
		return err
	}
	state := strings.TrimSpace(f.State.String())
	if f.State != "" && state == "" {
		return fmt.Errorf("%w: process-instance scope state must not be blank", d.ErrValidation)
	}
	f.State = d.State(strings.ToUpper(state))
	normalized, err := common.NormalizeProcessInstanceSearchFilter(*f, func(states d.States) error {
		if states.Contains(d.StateSuspended) && version != toolx.V810 {
			return fmt.Errorf("%w: SUSPENDED process-instance state requires Camunda 8.10", d.ErrUnsupported)
		}
		return nil
	})
	if err != nil {
		return err
	}
	*f = normalized
	switch f.State {
	case d.StateAll, "":
		f.State = ""
	case d.StateCanceled, "CANCELLED":
		f.State = d.StateTerminated
	case d.StateActive, d.StateCompleted, d.StateTerminated, d.StateSuspended:
	default:
		return fmt.Errorf("%w: invalid process-instance scope state", d.ErrValidation)
	}
	if err := f.VariableFilters.Validate(); err != nil {
		return fmt.Errorf("%w: %w", d.ErrValidation, err)
	}
	for _, bounds := range [][2]string{{f.StartDateAfter, f.StartDateBefore}, {f.EndDateAfter, f.EndDateBefore}} {
		if err := validateJobProcessDates(bounds[0], bounds[1]); err != nil {
			return err
		}
	}
	return normalizeJobProcessLocalFilters(local)
}

// validateJobProcessDates accepts the same date-only and timestamp intervals as instance search.
func validateJobProcessDates(after, before string) error {
	var bounds [2]time.Time
	for i, raw := range []string{after, before} {
		if raw == "" {
			continue
		}
		date, err := time.Parse(time.DateOnly, raw)
		if err == nil && i == 1 {
			date = date.AddDate(0, 0, 1).Add(-time.Nanosecond)
		}
		if err != nil {
			date, err = time.Parse(time.RFC3339Nano, raw)
		}
		if err != nil {
			return fmt.Errorf("%w: invalid process date bound", d.ErrValidation)
		}
		bounds[i] = date
	}
	if after != "" && before != "" && bounds[0].After(bounds[1]) {
		return fmt.Errorf("%w: process date lower bound follows upper bound", d.ErrValidation)
	}
	return nil
}

// normalizeJobProcessLocalFilters rejects conflicting relationships and incident modes without dropping details.
func normalizeJobProcessLocalFilters(local *d.ProcessInstanceSearchLocalFilters) error {
	if local.RootsOnly && local.ChildrenOnly {
		return fmt.Errorf("%w: roots-only conflicts with child selection", d.ErrValidation)
	}
	if (local.IncidentsOnly && (local.DirectIncidentsOnly || local.NoIncidentsOnly)) || (local.DirectIncidentsOnly && local.NoIncidentsOnly) {
		return fmt.Errorf("%w: process incident modes are mutually exclusive", d.ErrValidation)
	}
	if local.IncidentState == "" && local.IncidentErrorType == "" && local.IncidentErrorMessage == "" {
		return nil
	}
	if !local.DirectIncidentsOnly {
		return fmt.Errorf("%w: incident details require direct incident selection", d.ErrValidation)
	}
	if local.IncidentState != "" {
		state, ok := incidentfilter.NormalizeState(local.IncidentState)
		if !ok {
			return fmt.Errorf("%w: invalid process incident state", d.ErrValidation)
		}
		local.IncidentState = state
	}
	errorType, ok := incidentfilter.NormalizeErrorType(local.IncidentErrorType)
	if !ok {
		return fmt.Errorf("%w: invalid process incident error type", d.ErrValidation)
	}
	local.IncidentErrorType = errorType
	return nil
}

// hasInstanceCriteria identifies predicates that native job properties cannot answer.
func hasInstanceCriteria(f d.ProcessInstanceFilter, local d.ProcessInstanceSearchLocalFilters) bool {
	return f.BusinessId != nil || f.State != "" || len(f.States) != 0 || f.ParentKey != "" || f.HasParent != nil ||
		f.HasIncident != nil || f.StartDateAfter != "" || f.StartDateBefore != "" || f.EndDateAfter != "" ||
		f.EndDateBefore != "" || len(f.VariableFilters.Clauses) != 0 || local.Active() || local.IncidentState != ""
}
