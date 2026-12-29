// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package job

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/grafvonb/c8volt/config"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/internal/services/incident"
	"github.com/grafvonb/c8volt/internal/services/incidentfilter"
	"github.com/grafvonb/c8volt/internal/services/job/completion"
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
	backoff     config.BackoffConfig
}

// NewWithProcessScope composes job discovery with the dependencies used by process selection.
func NewWithProcessScope(raw API, definitions processdefinition.API, instances processinstance.API, incidents incident.API, cfg *config.Config) API {
	return &processScopedJobs{API: raw, definitions: definitions, instances: instances, incidents: incidents,
		version: cfg.App.CamundaVersion, tenant: common.EffectiveTenant(cfg), backoff: cfg.App.Backoff}
}

// PrepareJobCompletionBatch resolves scope through the same classifier as inspection.
// Versioned execution still owns job rechecks, submissions and reconciliation.
func (s *processScopedJobs) PrepareJobCompletionBatch(ctx context.Context, request d.CompletionRequest, opts ...services.CallOption) (d.PreparedCompletionBatch, error) {
	if request.Selection.ProcessScope == nil {
		return s.API.PrepareJobCompletionBatch(ctx, request, opts...)
	}
	if request.SetBusinessID != nil && s.version != toolx.V810 {
		return d.PreparedCompletionBatch{}, fmt.Errorf("%w: business-ID assignment requires Camunda 8.10", d.ErrUnsupported)
	}
	selection := request.Selection
	tenant := completion.PurgeCancellationListenerSearchTenant(s.tenant, selection.ProcessScope, selection.Filter.Kind, selection.Filter.ListenerEventType, services.ApplyCallOptions(opts))
	return completion.Prepare(ctx, request, tenant, s.backoff, completion.ReadPorts{
		Search: s.API.SearchJobsPage, ResolveScope: s.resolveJobProcessScope,
	}, opts...)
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
		slices.SortFunc(keys, common.CompareJobScopeKeys)
		request.Keys = slices.Compact(keys)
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
	scope.Strategy = common.JobProcessSearchStrategy(*request.Search)
	if scope.Strategy == "" {
		if neutral {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: process scope has no search criteria", d.ErrValidation)
	}
	return scope, nil
}

// resolveJobProcessScope keeps native scopes local and resolves a required upstream route once.
func (s *processScopedJobs) resolveJobProcessScope(ctx context.Context, query d.JobSearchQuery, opts ...services.CallOption) (*d.CompiledJobScope, error) {
	tenant := completion.PurgeCancellationListenerSearchTenant(s.tenant, query.ProcessScope, query.Kind, query.ListenerEventType, services.ApplyCallOptions(opts))
	scope, err := compileJobProcessScope(query, tenant, s.version)
	if err != nil || scope == nil || scope.Strategy == d.JobScopeNative {
		return scope, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Scope discovery follows the configured tenant just like raw job search.
	// Enrichment options do not participate in membership selection.
	discoveryOpts := append(slices.Clone(opts), func(cfg *services.CallCfg) {
		cfg.IgnoreTenant = false
		cfg.WithStat = false
	})
	switch scope.Strategy {
	case d.JobScopeDefinitionLookup:
		err = s.resolveDefinitionScope(ctx, scope, discoveryOpts...)
	case d.JobScopeInstanceSearch:
		err = s.resolveInstanceScope(ctx, scope, discoveryOpts...)
	}
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return scope, nil
}

// resolveDefinitionScope compiles all matching version/tag keys without enumerating instances.
func (s *processScopedJobs) resolveDefinitionScope(ctx context.Context, scope *d.CompiledJobScope, opts ...services.CallOption) error {
	if s.definitions == nil {
		return fmt.Errorf("%w: job process scope requires process-definition search", d.ErrUnsupported)
	}
	filter := scope.Request.Search.Filter
	request := d.ProcessDefinitionSearchRequest{
		Filter: d.ProcessDefinitionFilter{
			BpmnProcessId: filter.BpmnProcessId, ProcessVersion: filter.ProcessVersion, ProcessVersionTag: filter.ProcessVersionTag,
		},
		Page: d.ProcessDefinitionPageRequest{Size: processdefinition.MaxResultSize},
	}
	result, err := processdefinition.SearchProcessDefinitionsPages(ctx, s.definitions, request, nil, opts...)
	if err != nil {
		return err
	}
	if result.Completion != d.ProcessDefinitionSearchCompletionExhausted || result.Pages < 1 {
		return fmt.Errorf("%w: job scope requires exhausted process-definition discovery", d.ErrPrecondition)
	}
	keys := make([]string, 0, len(result.Items))
	for _, item := range result.Items {
		if (scope.DiscoveryTenant != "" && item.TenantId != scope.DiscoveryTenant) || item.BpmnProcessId != filter.BpmnProcessId ||
			(filter.ProcessVersion != 0 && item.ProcessVersion != filter.ProcessVersion) ||
			(filter.ProcessVersionTag != "" && item.ProcessVersionTag != filter.ProcessVersionTag) {
			continue
		}
		key, ok := d.CanonicalJobScopeKey(item.Key)
		if !ok {
			return fmt.Errorf("%w: selected process definition has an invalid key", d.ErrMalformedResponse)
		}
		keys = append(keys, key)
	}
	slices.SortFunc(keys, common.CompareJobScopeKeys)
	scope.DefinitionKeys = slices.Compact(keys)
	scope.DefinitionEvidence = &d.JobScopeDefinitionEvidence{
		Request: request, PageCount: result.Pages, SelectedCount: len(scope.DefinitionKeys), Exhausted: true, Tenant: scope.DiscoveryTenant,
	}
	return nil
}

// resolveInstanceScope reuses uncapped instance selection with the original predicates and tenant.
func (s *processScopedJobs) resolveInstanceScope(ctx context.Context, scope *d.CompiledJobScope, opts ...services.CallOption) error {
	if s.instances == nil {
		return fmt.Errorf("%w: job process scope requires process-instance search", d.ErrUnsupported)
	}
	search := scope.Request.Search
	if search.LocalFilters.DirectIncidentsOnly && s.incidents == nil {
		return fmt.Errorf("%w: job process scope requires direct incident lookup", d.ErrUnsupported)
	}
	if s.instances.ProcessInstanceSearchTenant(opts...) != scope.DiscoveryTenant {
		return fmt.Errorf("%w: job scope and process-instance discovery tenants differ", d.ErrPrecondition)
	}
	selection, err := processinstance.ResolveProcessInstanceSelection(ctx, s.instances, s.incidents, d.ProcessInstanceSelectionRequest{
		Cardinality: d.ProcessInstanceSelectionCollection,
		SearchRequest: d.ProcessInstanceSearchRequest{
			Filter: search.Filter, LocalFilters: search.LocalFilters, DiscoveryTenant: scope.DiscoveryTenant,
			RequireExplicitContinuation: true,
		},
	}, opts...)
	if err != nil {
		return err
	}
	if selection.Completion != d.ProcessInstanceSearchCompletionExhausted || selection.Pages < 1 {
		return fmt.Errorf("%w: job scope requires exhausted process-instance discovery", d.ErrPrecondition)
	}
	keys := make([]string, 0, len(selection.Keys))
	for _, raw := range selection.Keys {
		key, ok := d.CanonicalJobScopeKey(raw)
		if !ok {
			return fmt.Errorf("%w: selected process instance has an invalid key", d.ErrMalformedResponse)
		}
		keys = append(keys, key)
	}
	slices.SortFunc(keys, common.CompareJobScopeKeys)
	scope.InstanceKeys = slices.Compact(keys)
	scope.InstanceEvidence = &selection
	return nil
}

// emptyResolvedJobScope recognizes authoritative empty membership after resolution.
func emptyResolvedJobScope(scope *d.CompiledJobScope) bool {
	return scope != nil && ((scope.DefinitionKeys != nil && len(scope.DefinitionKeys) == 0) ||
		(scope.InstanceKeys != nil && len(scope.InstanceKeys) == 0))
}

// normalizeJobProcessSearch checks selection dependencies and capability rules without consulting any upstream service.
func normalizeJobProcessSearch(f *d.ProcessInstanceFilter, local *d.ProcessInstanceSearchLocalFilters, version toolx.CamundaVersion) error {
	if f.Key != "" {
		return fmt.Errorf("%w: use explicit scope keys for a process-instance identity", d.ErrValidation)
	}
	if f.ProcessDefinitionKey != "" && (f.BpmnProcessId != "" || f.ProcessVersion != 0 || f.ProcessVersionTag != "") {
		return fmt.Errorf("%w: process definition key conflicts with BPMN ID, version or version tag", d.ErrValidation)
	}
	if f.ProcessVersion < 0 {
		return fmt.Errorf("%w: process version must be positive", d.ErrValidation)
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
