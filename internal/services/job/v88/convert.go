// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package v88

import (
	"fmt"

	camundav88 "github.com/grafvonb/c8volt/internal/clients/camunda/v88/camunda"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/toolx"
)

func newJobKeyEqFilterPtr(v string) (*camundav88.JobKeyFilterProperty, error) {
	if v == "" {
		return nil, nil
	}
	var f camundav88.JobKeyFilterProperty
	if err := f.FromJobKeyFilterProperty0(camundav88.JobKey(v)); err != nil {
		return nil, err
	}
	return &f, nil
}

// newJobSearchFilter builds the generated v8.8 job search filter from the
// version-neutral query and discovery tenant, preserving explicit zero retries.
func newJobSearchFilter(query d.JobSearchQuery, tenant string) (*camundav88.JobFilter, error) {
	if err := query.ValidateProcessScopeTransport(); err != nil {
		return nil, err
	}
	state, err := newJobStateEqFilterPtr(query.State)
	if err != nil {
		return nil, err
	}
	processInstanceKey, err := newJobProcessInstanceKeyFilter(query)
	if err != nil {
		return nil, err
	}
	elementInstanceKey, err := newElementInstanceKeyEqFilterPtr(query.ElementInstanceKey)
	if err != nil {
		return nil, err
	}
	retries, err := newJobRetriesEqFilterPtr(query.Retries)
	if err != nil {
		return nil, err
	}
	kind, err := newJobKindEqFilterPtr(query.Kind)
	if err != nil {
		return nil, err
	}
	listenerEventType, err := newJobListenerEventTypeEqFilterPtr(query.ListenerEventType)
	if err != nil {
		return nil, err
	}
	jobType, err := common.NewStringEqFilterPtr(query.Type)
	if err != nil {
		return nil, err
	}
	elementID, err := common.NewStringEqFilterPtr(query.ElementId)
	if err != nil {
		return nil, err
	}
	worker, err := common.NewStringEqFilterPtr(query.Worker)
	if err != nil {
		return nil, err
	}
	tenantID, err := common.NewStringEqFilterPtr(tenant)
	if err != nil {
		return nil, err
	}
	var definitionID *camundav88.StringFilterProperty
	var definitionKey *camundav88.ProcessDefinitionKeyFilterProperty
	if scope := query.CompiledScope; scope != nil {
		definitionID, err = common.NewStringEqFilterPtr(scope.DefinitionID)
		if err != nil {
			return nil, err
		}
		definitionKey, err = newJobProcessDefinitionKeyFilter(scope)
		if err != nil {
			return nil, err
		}
	}
	return &camundav88.JobFilter{
		ProcessDefinitionId:  definitionID,
		ProcessDefinitionKey: definitionKey,
		TenantId:             tenantID,
		State:                state,
		Type:                 jobType,
		ProcessInstanceKey:   processInstanceKey,
		ElementInstanceKey:   elementInstanceKey,
		ElementId:            elementID,
		Worker:               worker,
		Retries:              retries,
		Kind:                 kind,
		ListenerEventType:    listenerEventType,
	}, nil
}

// newJobProcessInstanceKeyFilter preserves singular equality and encodes a multi-instance restriction.
func newJobProcessInstanceKeyFilter(query d.JobSearchQuery) (*camundav88.ProcessInstanceKeyFilterProperty, error) {
	if query.CompiledScope == nil || query.CompiledScope.InstanceKeys == nil {
		return common.NewProcessInstanceKeyEqFilterPtr(query.ProcessInstanceKey)
	}
	keys := query.CompiledScope.InstanceKeys
	if len(keys) == 1 {
		return common.NewProcessInstanceKeyEqFilterPtr(keys[0])
	}
	values := toolx.MapSlice(keys, func(key string) camundav88.ProcessInstanceKey {
		return camundav88.ProcessInstanceKey(key)
	})
	var filter camundav88.ProcessInstanceKeyFilterProperty
	err := filter.FromAdvancedProcessInstanceKeyFilter(camundav88.AdvancedProcessInstanceKeyFilter{In: &values})
	return &filter, err
}

// newJobProcessDefinitionKeyFilter maps direct or resolved definition keys to their generated filter.
func newJobProcessDefinitionKeyFilter(scope *d.CompiledJobScope) (*camundav88.ProcessDefinitionKeyFilterProperty, error) {
	key := scope.DefinitionKey
	if len(scope.DefinitionKeys) == 1 {
		key = scope.DefinitionKeys[0]
	}
	if key != "" || scope.DefinitionKeys == nil {
		return common.NewProcessDefinitionKeyEqFilterPtr(key)
	}
	values := toolx.MapSlice(scope.DefinitionKeys, func(key string) camundav88.ProcessDefinitionKey {
		return camundav88.ProcessDefinitionKey(key)
	})
	var filter camundav88.ProcessDefinitionKeyFilterProperty
	err := filter.FromAdvancedProcessDefinitionKeyFilter(camundav88.AdvancedProcessDefinitionKeyFilter{In: &values})
	return &filter, err
}

// newJobStateEqFilterPtr wraps a validated job state as a generated equality filter.
func newJobStateEqFilterPtr(v string) (*camundav88.JobStateFilterProperty, error) {
	if v == "" {
		return nil, nil
	}
	var f camundav88.JobStateFilterProperty
	if err := f.FromJobStateFilterProperty0(camundav88.JobStateEnum(v)); err != nil {
		return nil, err
	}
	return &f, nil
}

// newElementInstanceKeyEqFilterPtr wraps an element instance key as a generated equality filter.
func newElementInstanceKeyEqFilterPtr(v string) (*camundav88.ElementInstanceKeyFilterProperty, error) {
	if v == "" {
		return nil, nil
	}
	var f camundav88.ElementInstanceKeyFilterProperty
	if err := f.FromElementInstanceKeyFilterProperty0(camundav88.ElementInstanceKey(v)); err != nil {
		return nil, err
	}
	return &f, nil
}

// newJobRetriesEqFilterPtr preserves an explicit zero retry filter.
func newJobRetriesEqFilterPtr(v *int32) (*camundav88.IntegerFilterProperty, error) {
	if v == nil {
		return nil, nil
	}
	var f camundav88.IntegerFilterProperty
	if err := f.FromIntegerFilterProperty0(*v); err != nil {
		return nil, err
	}
	return &f, nil
}

// newJobKindEqFilterPtr wraps a validated job kind as a generated equality filter.
func newJobKindEqFilterPtr(v string) (*camundav88.JobKindFilterProperty, error) {
	if v == "" {
		return nil, nil
	}
	var f camundav88.JobKindFilterProperty
	if err := f.FromJobKindFilterProperty0(camundav88.JobKindEnum(v)); err != nil {
		return nil, err
	}
	return &f, nil
}

// newJobListenerEventTypeEqFilterPtr wraps a validated listener event type as a generated equality filter.
func newJobListenerEventTypeEqFilterPtr(v string) (*camundav88.JobListenerEventTypeFilterProperty, error) {
	if v == "" {
		return nil, nil
	}
	var f camundav88.JobListenerEventTypeFilterProperty
	if err := f.FromJobListenerEventTypeFilterProperty0(camundav88.JobListenerEventTypeEnum(v)); err != nil {
		return nil, err
	}
	return &f, nil
}

func newSearchQueryPageRequest(from int32, limit int32) camundav88.SearchQueryPageRequest {
	var page camundav88.SearchQueryPageRequest
	_ = page.FromOffsetPagination(camundav88.OffsetPagination{
		From:  &from,
		Limit: &limit,
	})
	return page
}

func fromJobSearchResult(r camundav88.JobSearchResult) d.Job {
	return d.Job{
		ProcessDefinitionId:  toolx.PtrIf(string(r.ProcessDefinitionId), ""),
		ProcessDefinitionKey: toolx.PtrIf(string(r.ProcessDefinitionKey), ""),
		Key:                  string(r.JobKey),
		State:                string(r.State),
		Retries:              r.Retries,
		EndTime:              r.EndTime,
		Deadline:             r.Deadline,
		Type:                 r.Type,
		Worker:               r.Worker,
		Kind:                 string(r.Kind),
		ListenerEventType:    string(r.ListenerEventType),
		ProcessInstanceKey:   string(r.ProcessInstanceKey),
		ElementInstanceKey:   string(r.ElementInstanceKey),
		ElementId:            string(r.ElementId),
		ErrorCode:            stringPtrValue(r.ErrorCode),
		ErrorMessage:         stringPtrValue(r.ErrorMessage),
		TenantId:             string(r.TenantId),
	}
}

// fromJobSearchResults maps generated rows without leaking generated types past the service layer.
func fromJobSearchResults(items []camundav88.JobSearchResult) []d.Job {
	out := make([]d.Job, 0, len(items))
	for _, item := range items {
		out = append(out, fromJobSearchResult(item))
	}
	return out
}

func requireSingleJob(items []camundav88.JobSearchResult, key string) (d.Job, error) {
	switch len(items) {
	case 0:
		return d.Job{}, fmt.Errorf("%w: job %s was not found or is not visible to the configured tenant", d.ErrNotFound, key)
	case 1:
		return fromJobSearchResult(items[0]), nil
	default:
		return d.Job{}, fmt.Errorf("%w: get job for key %s returned %d matches", d.ErrMalformedResponse, key, len(items))
	}
}

func stringPtrValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
