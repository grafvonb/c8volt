// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package job

import (
	"slices"

	"github.com/grafvonb/c8volt/c8volt/process"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/toolx"
)

// toDomainProcessScope copies only predicates and explicit owning-instance identities.
func toDomainProcessScope(in *ProcessScopeRequest) *d.ProcessScopeRequest {
	if in == nil {
		return nil
	}
	out := &d.ProcessScopeRequest{Keys: slices.Clone(in.Keys)}
	if in.Search == nil {
		return out
	}
	f := in.Search.Filter
	out.Search = &d.ProcessScopeSearch{
		Filter: d.ProcessInstanceFilter{
			BusinessId: toolx.CopyPtr(f.BusinessId), Key: f.Key, BpmnProcessId: f.BpmnProcessId,
			ProcessVersion: f.ProcessVersion, ProcessVersionTag: f.ProcessVersionTag, ProcessDefinitionKey: f.ProcessDefinitionKey,
			StartDateAfter: f.StartDateAfter, StartDateBefore: f.StartDateBefore, EndDateAfter: f.EndDateAfter, EndDateBefore: f.EndDateBefore,
			State: d.State(f.State), ParentKey: f.ParentKey, HasParent: toolx.CopyPtr(f.HasParent), HasIncident: toolx.CopyPtr(f.HasIncident),
			VariableFilters: d.ProcessInstanceVariableFilterSet{
				Clauses: toolx.MapSlice(f.VariableFilters.Clauses, func(clause process.ProcessInstanceVariableFilterClause) d.ProcessInstanceVariableFilterClause {
					return d.ProcessInstanceVariableFilterClause{Name: clause.Name, Operator: d.ProcessInstanceVariableFilterOperator(clause.Operator), Value: clause.Value, Exists: toolx.CopyPtr(clause.Exists), Source: clause.Source}
				}),
			},
		},
		LocalFilters: d.ProcessInstanceSearchLocalFilters(in.Search.LocalFilters),
	}
	return out
}

// fromDomainProcessScope returns detached input provenance without compiled job constraints.
func fromDomainProcessScope(in *d.ProcessScopeRequest) *ProcessScopeRequest {
	if in == nil {
		return nil
	}
	out := &ProcessScopeRequest{Keys: slices.Clone(in.Keys)}
	if in.Search == nil {
		return out
	}
	f := in.Search.Filter
	out.Search = &ProcessScopeSearch{
		Filter: process.ProcessInstanceFilter{
			BusinessId: toolx.CopyPtr(f.BusinessId), Key: f.Key, BpmnProcessId: f.BpmnProcessId,
			ProcessVersion: f.ProcessVersion, ProcessVersionTag: f.ProcessVersionTag, ProcessDefinitionKey: f.ProcessDefinitionKey,
			StartDateAfter: f.StartDateAfter, StartDateBefore: f.StartDateBefore, EndDateAfter: f.EndDateAfter, EndDateBefore: f.EndDateBefore,
			State: process.State(f.State), ParentKey: f.ParentKey, HasParent: toolx.CopyPtr(f.HasParent), HasIncident: toolx.CopyPtr(f.HasIncident),
			VariableFilters: process.ProcessInstanceVariableFilterSet{
				Clauses: toolx.MapSlice(f.VariableFilters.Clauses, func(clause d.ProcessInstanceVariableFilterClause) process.ProcessInstanceVariableFilterClause {
					return process.ProcessInstanceVariableFilterClause{Name: clause.Name, Operator: process.ProcessInstanceVariableFilterOperator(clause.Operator), Value: clause.Value, Exists: toolx.CopyPtr(clause.Exists), Source: clause.Source}
				}),
			},
		},
		LocalFilters: process.ProcessInstanceSearchLocalFilters(in.Search.LocalFilters),
	}
	return out
}
