// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package v88

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/grafvonb/c8volt/config"
	camundav88 "github.com/grafvonb/c8volt/internal/clients/camunda/v88/camunda"
	operatev88 "github.com/grafvonb/c8volt/internal/clients/camunda/v88/operate"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/internal/services/httpc"
	pitraversal "github.com/grafvonb/c8volt/internal/services/processinstance/traversal"
	"github.com/grafvonb/c8volt/internal/services/processinstance/waiter"
	"github.com/grafvonb/c8volt/internal/services/processinstance/walker"
	varsvc "github.com/grafvonb/c8volt/internal/services/variable"
	varv88 "github.com/grafvonb/c8volt/internal/services/variable/v88"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/grafvonb/c8volt/toolx/logging"
	"github.com/grafvonb/c8volt/typex"
)

const wrongStateMessage400 = "Process instances needs to be in one of the states [COMPLETED, CANCELED]"

type Service struct {
	cc          GenProcessInstanceClientCamunda
	co          GenProcessInstanceClientOperate
	variableAPI varsvc.API
	cfg         *config.Config
	log         *slog.Logger
}

func (s *Service) ClientCamunda() GenProcessInstanceClientCamunda { return s.cc }
func (s *Service) ClientOperate() GenProcessInstanceClientOperate { return s.co }
func (s *Service) Config() *config.Config                         { return s.cfg }
func (s *Service) Logger() *slog.Logger                           { return s.log }

type Option func(*Service)

func WithClientCamunda(c GenProcessInstanceClientCamunda) Option {
	return func(s *Service) {
		if c != nil {
			s.cc = c
		}
	}
}

func WithClientOperate(c GenProcessInstanceClientOperate) Option {
	return func(s *Service) {
		if c != nil {
			s.co = c
		}
	}
}

func WithLogger(logger *slog.Logger) Option {
	return func(s *Service) {
		if logger != nil {
			s.log = logger
		}
	}
}

func WithVariableAPI(api varsvc.API) Option {
	return func(s *Service) {
		if api != nil {
			s.variableAPI = api
		}
	}
}

// New prepares the versioned adapter with lazy invocation preflight on generated requests.
func New(cfg *config.Config, httpClient *http.Client, log *slog.Logger, opts ...Option) (*Service, error) {
	deps, err := common.PrepareServiceDeps(cfg, httpClient, log)
	if err != nil {
		return nil, err
	}
	cc, err := camundav88.NewClientWithResponses(
		deps.Config.APIs.Camunda.BaseURL,
		camundav88.WithHTTPClient(deps.APIClient),
	)
	if err != nil {
		return nil, err
	}
	co, err := operatev88.NewClientWithResponses(
		deps.Config.APIs.Operate.BaseURL,
		operatev88.WithHTTPClient(deps.APIClient),
	)
	if err != nil {
		return nil, err
	}
	s := &Service{co: co, cc: cc, cfg: deps.Config, log: deps.Logger}
	for _, opt := range opts {
		opt(s)
	}
	logger, err := common.EnsureLoggerAndClients(s.log, s.cc, s.co)
	if err != nil {
		return nil, err
	}
	s.log = logger
	if s.variableAPI == nil {
		variableOpts := []varv88.Option{}
		if variableClient, ok := s.cc.(varv88.GenVariableClientCamunda); ok {
			variableOpts = append(variableOpts, varv88.WithClientCamunda(variableClient))
		}
		variableAPI, err := varv88.New(s.cfg, deps.HTTPClient, s.log, variableOpts...)
		if err != nil {
			return nil, err
		}
		s.variableAPI = variableAPI
	}
	return s, nil
}

// CreateProcessInstance rejects unsupported identity input before any mutation.
func (s *Service) CreateProcessInstance(ctx context.Context, data d.ProcessInstanceData, opts ...services.CallOption) (d.ProcessInstanceCreation, error) {
	if data.BusinessId != nil {
		return d.ProcessInstanceCreation{}, fmt.Errorf("%w: business-ID creation requires Camunda 8.10", d.ErrUnsupported)
	}
	cCfg := services.ApplyCallOptions(opts)
	if data.TenantId == "" {
		data.TenantId = s.cfg.App.TargetTenant()
	}
	s.log.Debug(fmt.Sprintf("creating pi on pd %s", data.ProcessDefinitionSpecificId))
	body, err := toProcessInstanceCreationInstruction(data)
	if err != nil {
		return d.ProcessInstanceCreation{}, fmt.Errorf("building process instance creation instruction: %w", err)
	}
	resp, err := services.RetryCamundaMutation(ctx, s.log, "create pi", func(ctx context.Context) (*camundav88.CreateProcessInstanceResponse, *http.Response, []byte, error) {
		resp, err := s.cc.CreateProcessInstanceWithResponse(ctx, body)
		if resp == nil {
			return resp, nil, nil, err
		}
		return resp, resp.HTTPResponse, resp.Body, err
	})
	if err != nil {
		return d.ProcessInstanceCreation{}, err
	}
	payload, err := common.RequirePayload(resp.HTTPResponse, resp.Body, resp.JSON200)
	if err != nil {
		return d.ProcessInstanceCreation{}, err
	}
	pi := fromPostProcessInstancesResponse(*payload)
	s.log.Debug(fmt.Sprintf("pi %s created by API; pd %s %s v%d %s", pi.Key, pi.ProcessDefinitionKey, pi.BpmnProcessId, pi.ProcessDefinitionVersion, pi.TenantId))
	if !cCfg.NoWait {
		if !cCfg.SuppressWorkflowDetailLogs {
			s.log.Info(fmt.Sprintf("waiting for pi %s; pd %s", pi.Key, pi.ProcessDefinitionKey))
		}
		states := d.ObservableProcessInstanceCreationStates()
		_, created, err := waiter.WaitForProcessInstanceState(ctx, s, s.cfg, s.log, pi.Key, states, opts...)
		if err != nil {
			return d.ProcessInstanceCreation{}, fmt.Errorf("wait for observable state: %w", err)
		}
		pi.StartDate = created.StartDate
		pi.State = created.State
		pi.StartConfirmedAt = time.Now().UTC().Format(time.RFC3339)
		if !cCfg.SuppressWorkflowDetailLogs {
			s.log.Info(fmt.Sprintf("pi %s created; pd %s %s v%d %s; state %s", pi.Key, pi.ProcessDefinitionKey, pi.BpmnProcessId, pi.ProcessDefinitionVersion, pi.TenantId, pi.State))
		}
	} else {
		pi.StartDate = time.Now().UTC().Format(time.RFC3339)
		if !cCfg.SuppressWorkflowDetailLogs {
			s.log.Info(fmt.Sprintf("pi %s create requested; pd %s %s v%d %s; no-wait", pi.Key, pi.ProcessDefinitionKey, pi.BpmnProcessId, pi.ProcessDefinitionVersion, pi.TenantId))
		}
	}
	return pi, nil
}

func (s *Service) GetDirectChildrenOfProcessInstance(ctx context.Context, key string, opts ...services.CallOption) ([]d.ProcessInstance, error) {
	_ = services.ApplyCallOptions(opts)
	filter := d.ProcessInstanceFilter{
		ParentKey: key,
	}
	resp, err := s.SearchForProcessInstances(ctx, filter, 1000, opts...)
	if err != nil {
		return nil, fmt.Errorf("search child process instances: %w", err)
	}
	return resp, nil
}

func (s *Service) FilterProcessInstanceWithOrphanParent(ctx context.Context, items []d.ProcessInstance, opts ...services.CallOption) ([]d.ProcessInstance, error) {
	_ = services.ApplyCallOptions(opts)
	if items == nil {
		return nil, nil
	}
	var result []d.ProcessInstance
	for _, it := range items {
		if it.ParentKey == "" {
			continue
		}
		_, err := s.GetProcessInstance(ctx, it.ParentKey, opts...)
		if errors.Is(err, d.ErrNotFound) {
			result = append(result, it)
		} else if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (s *Service) SearchForProcessInstances(ctx context.Context, filter d.ProcessInstanceFilter, size int32, opts ...services.CallOption) ([]d.ProcessInstance, error) {
	page, err := s.SearchForProcessInstancesPage(ctx, filter, d.ProcessInstancePageRequest{Size: size}, opts...)
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

// SearchForProcessInstancesPage fetches one page after validating explicit state capabilities.
func (s *Service) SearchForProcessInstancesPage(ctx context.Context, filter d.ProcessInstanceFilter, pageReq d.ProcessInstancePageRequest, opts ...services.CallOption) (d.ProcessInstancePage, error) {
	if err := s.ValidateProcessInstanceSearchFilter(filter); err != nil {
		return d.ProcessInstancePage{}, err
	}
	filter, err := common.NormalizeProcessInstanceSearchFilter(filter, s.ValidateProcessInstanceStates)
	if err != nil {
		return d.ProcessInstancePage{}, err
	}
	cCfg := services.ApplyCallOptions(opts)
	s.log.Debug(fmt.Sprintf("searching pi; filter %s", filter.String()))

	startDateAfter, err := parseInclusiveDateLowerBound(filter.StartDateAfter)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building start-date filter: %w", err)
	}
	startDateBefore, err := parseInclusiveDateUpperBound(filter.StartDateBefore)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building start-date filter: %w", err)
	}
	endDateAfter, err := parseInclusiveDateLowerBound(filter.EndDateAfter)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building end-date filter: %w", err)
	}
	endDateBefore, err := parseInclusiveDateUpperBound(filter.EndDateBefore)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building end-date filter: %w", err)
	}
	endDateExists := endDateExistsFilter(filter)
	tenant := s.cfg.App.Tenant
	if cCfg.IgnoreTenant {
		tenant = ""
	}
	tenantFilter, err := common.NewStringEqFilterPtr(tenant)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building tenant filter: %w", err)
	}
	processInstanceKeyFilter, err := common.NewProcessInstanceKeyEqFilterPtr(filter.Key)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building process-instance-key filter: %w", err)
	}
	processDefinitionIDFilter, err := common.NewStringEqFilterPtr(filter.BpmnProcessId)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building process-definition-id filter: %w", err)
	}
	processDefinitionKeyFilter, err := common.NewProcessDefinitionKeyEqFilterPtr(filter.ProcessDefinitionKey)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building process-definition-key filter: %w", err)
	}
	processDefinitionVersionFilter, err := common.NewIntegerEqFilterPtr(filter.ProcessVersion)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building process-definition-version filter: %w", err)
	}
	processDefinitionVersionTagFilter, err := common.NewStringEqFilterPtr(filter.ProcessVersionTag)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building process-definition-version-tag filter: %w", err)
	}
	startDateFilter, err := common.NewDateTimeRangeFilterPtr(startDateAfter, startDateBefore, nil)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building start-date filter: %w", err)
	}
	endDateFilter, err := common.NewDateTimeRangeFilterPtr(endDateAfter, endDateBefore, endDateExists)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building end-date filter: %w", err)
	}
	stateFilter, err := common.NewProcessInstanceStateEqFilterPtr(string(normalizeSearchState(filter.State)))
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building state filter: %w", err)
	}
	parentProcessInstanceKeyFilter, err := newParentProcessInstanceKeyFilter(filter)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building parent-process-instance-key filter: %w", err)
	}
	variableFilters, err := newVariableValueFiltersPtr(filter.VariableFilters)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building variable filters: %w", err)
	}

	bodyFilter := camundav88.ProcessInstanceFilter{
		TenantId:                    tenantFilter,
		ProcessInstanceKey:          processInstanceKeyFilter,
		ProcessDefinitionId:         processDefinitionIDFilter,
		ProcessDefinitionKey:        processDefinitionKeyFilter,
		ProcessDefinitionVersion:    processDefinitionVersionFilter,
		ProcessDefinitionVersionTag: processDefinitionVersionTagFilter,
		StartDate:                   startDateFilter,
		EndDate:                     endDateFilter,
		State:                       stateFilter,
		HasIncident:                 filter.HasIncident,
		ParentProcessInstanceKey:    parentProcessInstanceKeyFilter,
		Variables:                   variableFilters,
	}
	page := newSearchQueryPageRequest(pageReq)
	sort := []camundav88.ProcessInstanceSearchQuerySortRequest{
		{
			Field: camundav88.ProcessInstanceSearchQuerySortRequestFieldProcessDefinitionName,
			Order: new(camundav88.DESC),
		},
		{
			Field: camundav88.ProcessInstanceSearchQuerySortRequestFieldProcessDefinitionVersion,
			Order: new(camundav88.ASC),
		},
	}
	body := camundav88.SearchProcessInstancesJSONRequestBody{
		Page: &page,
		Sort: &sort,
	}
	if bodyFilter.TenantId != nil ||
		bodyFilter.ProcessInstanceKey != nil ||
		bodyFilter.ProcessDefinitionId != nil ||
		bodyFilter.ProcessDefinitionKey != nil ||
		bodyFilter.ProcessDefinitionVersion != nil ||
		bodyFilter.ProcessDefinitionVersionTag != nil ||
		bodyFilter.StartDate != nil ||
		bodyFilter.EndDate != nil ||
		bodyFilter.State != nil ||
		bodyFilter.HasIncident != nil ||
		bodyFilter.ParentProcessInstanceKey != nil ||
		bodyFilter.Variables != nil {
		body.Filter = &bodyFilter
	}
	resp, err := s.cc.SearchProcessInstancesWithResponse(ctx, body)
	if err != nil {
		return d.ProcessInstancePage{}, err
	}
	payload, err := common.RequirePayload(resp.HTTPResponse, resp.Body, resp.JSON200)
	if err != nil {
		return d.ProcessInstancePage{}, err
	}
	cursor := processInstanceEndCursor(payload.Page)
	overflow := pickProcessInstanceOverflowState(payload.Page, pageReq, len(payload.Items))
	reportedTotal := pickProcessInstanceReportedTotal(payload.Page, len(payload.Items))
	if cCfg.RequireExplicitProcessInstanceContinuation {
		if !common.SearchPageTotalKnown(resp.Body) || payload.Page.TotalItems < 0 {
			overflow, reportedTotal = d.ProcessInstanceOverflowStateIndeterminate, nil
		} else {
			overflow = common.ProcessInstanceScopePageOverflow(pageReq, len(payload.Items), payload.Page.TotalItems, toolx.Deref(payload.Page.HasMoreTotalItems, false), cursor)
		}
	}

	return d.ProcessInstancePage{
		Items:         toolx.MapSlice(payload.Items, fromProcessInstanceResult),
		Request:       pageReq,
		OverflowState: overflow,
		ReportedTotal: reportedTotal,
		EndCursor:     cursor,
	}, nil
}

// newSearchQueryPageRequest builds the v8.8 page request, preferring cursor pagination when available.
func newSearchQueryPageRequest(pageReq d.ProcessInstancePageRequest) camundav88.SearchQueryPageRequest {
	page := camundav88.SearchQueryPageRequest{}
	if pageReq.After != "" {
		_ = page.FromCursorForwardPagination(camundav88.CursorForwardPagination{
			After: camundav88.EndCursor(pageReq.After),
			Limit: &pageReq.Size,
		})
		return page
	}
	_ = page.FromOffsetPagination(camundav88.OffsetPagination{
		From:  &pageReq.From,
		Limit: &pageReq.Size,
	})
	return page
}

func processInstanceEndCursor(page camundav88.SearchQueryPageResponse) string {
	if page.EndCursor == nil {
		return ""
	}
	return string(*page.EndCursor)
}

// newParentProcessInstanceKeyFilter builds either an equality or existence filter for parent process-instance keys.
func newParentProcessInstanceKeyFilter(filter d.ProcessInstanceFilter) (*camundav88.ProcessInstanceKeyFilterProperty, error) {
	if filter.ParentKey != "" {
		return common.NewProcessInstanceKeyEqFilterPtr(filter.ParentKey)
	}
	return common.NewProcessInstanceKeyExistsFilterPtr(filter.HasParent)
}

func normalizeSearchState(state d.State) d.State {
	if state == d.StateCanceled {
		return d.StateTerminated
	}
	return state
}

func pickProcessInstanceOverflowState(page camundav88.SearchQueryPageResponse, req d.ProcessInstancePageRequest, itemCount int) d.ProcessInstanceOverflowState {
	if itemCount == 0 {
		return d.ProcessInstanceOverflowStateNoMore
	}
	visibleCount := int64(req.From) + int64(itemCount)
	if page.TotalItems > visibleCount {
		return d.ProcessInstanceOverflowStateHasMore
	}
	if toolx.Deref(page.HasMoreTotalItems, false) && req.Size > 0 && itemCount >= int(req.Size) {
		return d.ProcessInstanceOverflowStateHasMore
	}
	if page.TotalItems == 0 {
		return d.ProcessInstanceOverflowStateIndeterminate
	}
	return d.ProcessInstanceOverflowStateNoMore
}

func pickProcessInstanceReportedTotal(page camundav88.SearchQueryPageResponse, itemCount int) *d.ProcessInstanceReportedTotal {
	if page.TotalItems == 0 && itemCount > 0 {
		return nil
	}
	kind := d.ProcessInstanceReportedTotalKindExact
	if toolx.Deref(page.HasMoreTotalItems, false) {
		kind = d.ProcessInstanceReportedTotalKindLowerBound
	}
	return &d.ProcessInstanceReportedTotal{
		Count: page.TotalItems,
		Kind:  kind,
	}
}

// parseInclusiveDateLowerBound parses a YYYY-MM-DD date into the start of that day in UTC.
// Example: "2026-01-31" -> 2026-01-31T00:00:00Z.
func parseInclusiveDateLowerBound(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	if t, ok := parseProcessInstanceTimestamp(raw); ok {
		return &t, nil
	}
	t, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return nil, fmt.Errorf("parse %q as process-instance date/time: %w", raw, err)
	}
	return new(t), nil
}

// parseInclusiveDateUpperBound parses a YYYY-MM-DD date into the end of that day in UTC.
// Example: "2026-01-31" -> 2026-01-31T23:59:59.999999999Z.
func parseInclusiveDateUpperBound(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	if t, ok := parseProcessInstanceTimestamp(raw); ok {
		return &t, nil
	}
	t, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return nil, fmt.Errorf("parse %q as process-instance date/time: %w", raw, err)
	}
	t = t.AddDate(0, 0, 1).Add(-time.Nanosecond)
	return new(t), nil
}

// parseProcessInstanceTimestamp accepts precise UTC or offset timestamps for process-instance search bounds.
func parseProcessInstanceTimestamp(raw string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func endDateExistsFilter(filter d.ProcessInstanceFilter) *bool {
	if filter.EndDateAfter == "" && filter.EndDateBefore == "" {
		return nil
	}
	return new(true)
}

// CancelProcessInstance applies the configured precheck, escalates active child
// cancellation to its root, and submits cancellation. Unless NoWait is set, it
// discovers and confirms the family, annotating failures after accepted submission.
func (s *Service) CancelProcessInstance(ctx context.Context, key string, opts ...services.CallOption) (d.CancelResponse, []d.ProcessInstance, error) {
	cCfg := services.ApplyCallOptions(opts)
	var pis []d.ProcessInstance
	if !cCfg.NoStateCheck {
		s.log.Debug(fmt.Sprintf("pi %s cancel precheck; loading state and parent", key))
		st, pi, err := s.GetProcessInstanceStateByKey(ctx, key, opts...)
		if err != nil {
			if errors.Is(err, d.ErrNotFound) {
				st = d.StateAbsent
			} else {
				return d.CancelResponse{}, nil, err
			}
		}
		s.log.Debug(fmt.Sprintf("pi %s cancel precheck; state %s", key, st))
		if st.IsTerminal() {
			s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("pi %s already %s; cancel skipped", key, st))
			return d.CancelResponse{
				Ok:         true,
				StatusCode: http.StatusOK,
				Status:     fmt.Sprintf("process instance with key %s is already in state %s, no need to cancel", key, st),
			}, pis, nil
		}
		s.log.Debug(fmt.Sprintf("pi %s cancel precheck; checking parent", key))
		if pi.ParentKey != "" {
			s.log.Debug("child pi; loading root ancestry")
			rootPIKey, _, _, erra := walker.Ancestry(ctx, s, key, opts...)
			if erra != nil {
				return d.CancelResponse{}, pis, fmt.Errorf("cancel ancestry: %w", erra)
			}
			if cCfg.Force {
				keys, _, family, err := walker.Descendants(ctx, s, rootPIKey, opts...)
				if err != nil {
					return d.CancelResponse{}, pis, fmt.Errorf("cancel descendants: %w", err)
				}
				for i := range family {
					pis = append(pis, family[i])
				}
				if cCfg.DryRun {
					s.log.Debug(fmt.Sprintf("dry-run: cancel %d pi; keys %v", len(keys), keys))
					return d.CancelResponse{
						StatusCode: http.StatusOK,
						Status:     fmt.Sprintf("dry-run: would cancel %d process instances with keys %v", len(keys), keys),
					}, pis, nil
				}
				common.VerboseLog(ctx, cCfg, s.log, fmt.Sprintf("pi cancellation escalated: requested=%s root=%s reason=cancel affected tree", key, rootPIKey))
				if !cCfg.SuppressProcessInstanceDetailLogs {
					logging.InfoOrVerbose(
						fmt.Sprintf("force: cancelling %d pi", len(keys)),
						fmt.Sprintf("force: cancelling %d pi; keys %v", len(keys), keys),
						s.log,
						cCfg.Verbose,
					)
				}
				return s.CancelProcessInstance(ctx, rootPIKey, opts...)
			} else {
				s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("pi %s is child of root %s; use --force to cancel tree", key, rootPIKey))
				return d.CancelResponse{StatusCode: http.StatusConflict}, pis, nil
			}
		}
		pis = append(pis, pi)
	} else {
		s.log.Debug(fmt.Sprintf("pi %s cancel precheck skipped", key))
	}
	s.log.Debug(fmt.Sprintf("cancelling pi %s", key))
	resp, err := services.RetryCamundaMutation(ctx, s.log, "cancel pi", func(ctx context.Context) (*camundav88.CancelProcessInstanceResponse, *http.Response, []byte, error) {
		resp, err := s.cc.CancelProcessInstanceWithResponse(ctx, key, camundav88.CancelProcessInstanceJSONRequestBody{})
		if resp == nil {
			return resp, nil, nil, err
		}
		return resp, resp.HTTPResponse, resp.Body, err
	})
	if err != nil {
		return d.CancelResponse{}, nil, err
	}
	if err = httpc.HttpStatusErr(resp.HTTPResponse, resp.Body); err != nil {
		return d.CancelResponse{}, nil, err
	}
	common.VerboseLog(ctx, cCfg, s.log, fmt.Sprintf("pi cancellation submitted: root=%s accepted=true", key))
	if !cCfg.NoWait {
		keys, _, _, err := s.Family(ctx, key, opts...)
		if err != nil {
			return d.CancelResponse{}, nil, common.NewProcessInstanceCancellationDiscoveryFailure(key, fmt.Errorf("cancel family: %w", err))
		}
		s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("waiting for pi %s cancel", key))
		states := []d.State{d.StateCompleted, d.StateCanceled, d.StateTerminated, d.StateAbsent}
		common.VerboseProcessInstanceWaitLog(ctx, cCfg, s.cfg, s.log, "cancellation confirmation", key, keys, states)
		waitTimeout := common.EffectiveProcessInstanceWaitTimeout(ctx, s.cfg.App.Backoff.Timeout)
		if _, err = waiter.WaitForProcessInstancesState(ctx, s, s.cfg, s.log, keys, states, len(keys), opts...); err != nil {
			cause := fmt.Errorf("cancel wait: %w", err)
			return d.CancelResponse{}, nil, common.NewProcessInstanceCancellationConfirmationFailure("cancel", key, keys, waitTimeout, cause)
		}
		s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("pi %s canceled", key))
	} else {
		s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("pi %s cancel requested; no-wait", key))
	}
	return d.CancelResponse{
		Ok:         true,
		StatusCode: resp.StatusCode(),
		Status:     resp.Status(),
	}, pis, nil
}

// GetProcessInstanceStateByKey returns the instance state and supporting instance
// data. Nested polling can suppress lookup diagnostics while direct lookups retain them.
func (s *Service) GetProcessInstanceStateByKey(ctx context.Context, key string, opts ...services.CallOption) (d.State, d.ProcessInstance, error) {
	cCfg := services.ApplyCallOptions(opts)
	if !cCfg.SuppressNestedProcessInstanceLookupLogs {
		s.log.Debug(fmt.Sprintf("checking pi %s state", key))
	}
	pi, err := s.GetProcessInstance(ctx, key, opts...)
	if err != nil {
		return "", d.ProcessInstance{}, fmt.Errorf("process instance state: %w", err)
	}
	st := pi.State
	if !cCfg.SuppressNestedProcessInstanceLookupLogs {
		s.log.Debug(fmt.Sprintf("pi %s state %s", key, st))
	}
	return st, pi, nil
}

// DeleteProcessInstance enforces the child-tree force guard and deletes descendants
// before their parent. A conflicting active instance is canceled and confirmed
// before deletion is retried, retaining cancellation failure facts on error.
func (s *Service) DeleteProcessInstance(ctx context.Context, key string, opts ...services.CallOption) (d.DeleteResponse, error) {
	cCfg := services.ApplyCallOptions(opts)
	s.log.Debug(fmt.Sprintf("deleting pi %s", key))
	_, err := toolx.StringToInt64(key)
	if err != nil {
		return d.DeleteResponse{}, fmt.Errorf("parsing process instance key %q to int64: %w", key, err)
	}

	s.log.Debug(fmt.Sprintf("pi %s delete precheck; loading children", key))
	scope, edges, chain, err := s.Descendants(ctx, key, opts...)
	if err != nil {
		return d.DeleteResponse{}, err
	}
	if !cCfg.Force && len(scope) > 1 && !deleteScopeIsFinal(scope, chain) {
		logging.InfoIfVerbose(fmt.Sprintf("pi %s delete blocked; child tree has non-terminal pi, use --force", key), s.log, cCfg.Verbose)
		return d.DeleteResponse{StatusCode: http.StatusConflict}, nil
	}
	children := edges[key]
	if len(children) > 0 {
		for _, ch := range children {
			s.log.Debug(fmt.Sprintf("deleting child pi %s of %s", ch, key))
			_, err = s.DeleteProcessInstance(ctx, ch, opts...)
			if err != nil {
				return d.DeleteResponse{}, fmt.Errorf("deleting child process instance with key %s of process instance with key %s: %w", ch, key, err)
			}
		}
		/*
			if cCfg.NoStateCheck {
				s.log.Warn(fmt.Sprintf("deleting process instance with key %s, will cause creation of %d orphaned child process instance(s): %v", key, len(orphans), orphans))
			} else {
				s.log.Info(fmt.Sprintf("cannot delete, process instance with key %s has %d child process instance(s): %v; use --no-state-check to ignore and delete anyway", key, len(orphans), orphans))
				return d.DeleteResponse{StatusCode: http.StatusConflict}, nil
			}
		*/
	}

	return s.DeleteProcessInstanceExact(ctx, key, opts...)
}

// DeleteProcessInstanceExact reuses state/force, retry and wait mechanics without discovering delete targets.
func (s *Service) DeleteProcessInstanceExact(ctx context.Context, key string, opts ...services.CallOption) (d.DeleteResponse, error) {
	cCfg := services.ApplyCallOptions(opts)
	submitted := false
	oldKey, err := toolx.StringToInt64(key)
	if err != nil {
		return d.DeleteResponse{MutationSubmitted: submitted}, fmt.Errorf("parsing process instance key %q to int64: %w", key, err)
	}

	resp, err := services.RetryCamundaMutation(ctx, s.log, "delete pi", func(ctx context.Context) (*operatev88.DeleteProcessInstanceAndAllDependantDataByKeyResponse, *http.Response, []byte, error) {
		resp, err := s.co.DeleteProcessInstanceAndAllDependantDataByKeyWithResponse(ctx, oldKey)
		if resp == nil {
			return resp, nil, nil, err
		}
		return resp, resp.HTTPResponse, resp.Body, err
	})
	if isDeleteWrongStateResponse(resp) {
		if cCfg.Force {
			common.VerboseLog(ctx, cCfg, s.log, fmt.Sprintf("pi deletion conflicted: key=%s cancellation required before deletion can proceed", key))
			s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("pi %s not terminal; cancelling before delete", key))
			cancelResponse, cancelScope, cancelErr := s.CancelProcessInstance(ctx, key, opts...)
			submitted = cancelResponse.Ok && cancelResponse.StatusCode != http.StatusOK || len(d.ProcessInstanceMutationFailures(cancelErr)) > 0
			if cancelErr != nil {
				return d.DeleteResponse{MutationSubmitted: submitted}, common.EnrichProcessInstanceDeleteCancellationFailure(cancelErr, key)
			}
			s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("waiting for pi %s cancel", key))
			states := []d.State{d.StateCompleted, d.StateCanceled, d.StateTerminated, d.StateAbsent}
			common.VerboseProcessInstanceWaitLog(ctx, cCfg, s.cfg, s.log, "deletion prerequisite confirmation", key, []string{key}, states)
			if _, _, err = waiter.WaitForProcessInstanceState(ctx, s, s.cfg, s.log, key, states, opts...); err != nil {
				cause := fmt.Errorf("delete wait canceled: %w", err)
				// No-wait still requires this prerequisite; retain accepted cancellation if it fails.
				if cancelResponse.Ok && cancelResponse.StatusCode != http.StatusOK {
					root := key
					for _, item := range cancelScope {
						if item.ParentKey == "" {
							root = item.Key
							break
						}
					}
					failure := common.NewProcessInstanceCancellationConfirmationFailure("delete", root, []string{key}, common.EffectiveProcessInstanceWaitTimeout(ctx, s.cfg.App.Backoff.Timeout), cause)
					failure.DeleteConflictKey = key
					return d.DeleteResponse{MutationSubmitted: submitted}, failure
				}
				return d.DeleteResponse{MutationSubmitted: submitted}, cause
			}
			common.VerboseLog(ctx, cCfg, s.log, fmt.Sprintf("pi cancellation confirmed: key=%s resuming deletion", key))
			s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("retrying pi %d delete", oldKey))
			resp, err = services.RetryCamundaMutation(ctx, s.log, "delete pi", func(ctx context.Context) (*operatev88.DeleteProcessInstanceAndAllDependantDataByKeyResponse, *http.Response, []byte, error) {
				resp, err := s.co.DeleteProcessInstanceAndAllDependantDataByKeyWithResponse(ctx, oldKey)
				if resp == nil {
					return resp, nil, nil, err
				}
				return resp, resp.HTTPResponse, resp.Body, err
			})
		} else {
			logging.InfoIfVerbose(fmt.Sprintf("pi %s delete blocked; state not terminal, use --force", key), s.log, cCfg.Verbose)
			return d.DeleteResponse{StatusCode: http.StatusConflict}, nil
		}
	}
	if err != nil {
		return d.DeleteResponse{MutationSubmitted: submitted}, err
	}
	if err = httpc.HttpStatusErr(resp.HTTPResponse, resp.Body); err != nil {
		return d.DeleteResponse{MutationSubmitted: submitted}, err
	}
	if !cCfg.NoWait {
		s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("waiting for pi %s delete", key))
		states := []d.State{d.StateAbsent}
		if _, _, err = waiter.WaitForProcessInstanceState(ctx, s, s.cfg, s.log, key, states, opts...); err != nil {
			return d.DeleteResponse{MutationSubmitted: true, StatusCode: resp.StatusCode()}, fmt.Errorf("delete wait absent: %w", err)
		}
	}
	s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("pi %s deleted", key))
	return d.DeleteResponse{
		MutationSubmitted: true,
		Ok:                true,
		StatusCode:        resp.StatusCode(),
	}, nil
}

func (s *Service) infoProcessInstanceDetail(cCfg *services.CallCfg, msg string) {
	if cCfg != nil && cCfg.SuppressProcessInstanceDetailLogs {
		return
	}
	s.log.Info(msg)
}

// deleteScopeIsFinal reports whether every resolved process instance is already terminal.
func deleteScopeIsFinal(keys []string, chain map[string]d.ProcessInstance) bool {
	for _, key := range keys {
		pi, ok := chain[key]
		if !ok || !pi.State.IsTerminal() {
			return false
		}
	}
	return true
}

func isDeleteWrongStateResponse(resp *operatev88.DeleteProcessInstanceAndAllDependantDataByKeyResponse) bool {
	if resp == nil || resp.StatusCode() != http.StatusBadRequest || resp.ApplicationproblemJSON400 == nil || resp.ApplicationproblemJSON400.Message == nil {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(*resp.ApplicationproblemJSON400.Message))
	if msg == strings.ToLower(wrongStateMessage400) {
		return true
	}
	return strings.Contains(msg, "process") &&
		strings.Contains(msg, "state") &&
		(strings.Contains(msg, "completed") || strings.Contains(msg, "canceled") || strings.Contains(msg, "cancelled") || strings.Contains(msg, "terminated"))
}

// GetProcessInstance fetches and converts one instance, preserving transport and
// payload errors. Nested polling can suppress its lookup diagnostic.
func (s *Service) GetProcessInstance(ctx context.Context, key string, opts ...services.CallOption) (d.ProcessInstance, error) {
	cCfg := services.ApplyCallOptions(opts)
	if !cCfg.SuppressNestedProcessInstanceLookupLogs {
		s.log.Debug(fmt.Sprintf("fetching pi %s", key))
	}
	resp, err := s.cc.GetProcessInstanceWithResponse(ctx, key)
	if err != nil {
		return d.ProcessInstance{}, fmt.Errorf("get process instance: %w", err)
	}
	payload, err := common.RequirePayload(resp.HTTPResponse, resp.Body, resp.JSON200)
	if err != nil {
		return d.ProcessInstance{}, fmt.Errorf("get process instance: %w", err)
	}
	return fromProcessInstanceResult(*payload), nil
}

// WaitForProcessInstanceState validates explicit states before polling.
func (s *Service) WaitForProcessInstanceState(ctx context.Context, key string, desired d.States, opts ...services.CallOption) (d.StateResponse, d.ProcessInstance, error) {
	if err := s.ValidateProcessInstanceStates(desired); err != nil {
		return d.StateResponse{}, d.ProcessInstance{}, err
	}
	return waiter.WaitForProcessInstanceState(ctx, s, s.cfg, s.log, key, desired, opts...)
}

// WaitForProcessInstanceExpectation validates explicit states before polling combined conditions.
func (s *Service) WaitForProcessInstanceExpectation(ctx context.Context, key string, request d.ProcessInstanceExpectationRequest, opts ...services.CallOption) (d.ProcessInstanceExpectationResponse, d.ProcessInstance, error) {
	if err := s.ValidateProcessInstanceStates(request.States); err != nil {
		return d.ProcessInstanceExpectationResponse{}, d.ProcessInstance{}, err
	}
	return waiter.WaitForProcessInstanceExpectation(ctx, s, s.cfg, s.log, key, request, opts...)
}

// WaitForProcessInstancesExpectation validates explicit states before dispatching workers.
func (s *Service) WaitForProcessInstancesExpectation(ctx context.Context, keys typex.Keys, request d.ProcessInstanceExpectationRequest, wantedWorkers int, opts ...services.CallOption) (d.ProcessInstanceExpectationResponses, error) {
	if err := s.ValidateProcessInstanceStates(request.States); err != nil {
		return d.ProcessInstanceExpectationResponses{}, err
	}
	return waiter.WaitForProcessInstancesExpectation(ctx, s, s.cfg, s.log, keys, request, wantedWorkers, opts...)
}

func (s *Service) Ancestry(ctx context.Context, startKey string, opts ...services.CallOption) (rootKey string, path []string, chain map[string]d.ProcessInstance, err error) {
	return walker.Ancestry(ctx, s, startKey, opts...)
}

func (s *Service) Descendants(ctx context.Context, rootKey string, opts ...services.CallOption) (desc []string, edges map[string][]string, chain map[string]d.ProcessInstance, err error) {
	return walker.Descendants(ctx, s, rootKey, opts...)
}

func (s *Service) Family(ctx context.Context, startKey string, opts ...services.CallOption) (fam []string, edges map[string][]string, chain map[string]d.ProcessInstance, err error) {
	return walker.Family(ctx, s, startKey, opts...)
}

func (s *Service) AncestryResult(ctx context.Context, startKey string, opts ...services.CallOption) (pitraversal.Result, error) {
	return pitraversal.BuildAncestryResult(ctx, s, startKey, opts...)
}

func (s *Service) DescendantsResult(ctx context.Context, rootKey string, opts ...services.CallOption) (pitraversal.Result, error) {
	return pitraversal.BuildDescendantsResult(ctx, s, rootKey, opts...)
}

func (s *Service) FamilyResult(ctx context.Context, startKey string, opts ...services.CallOption) (pitraversal.Result, error) {
	return pitraversal.BuildFamilyResult(ctx, s, startKey, opts...)
}

// ValidateProcessInstanceSearchFilter rejects unsupported or invalid criteria before any discovery or plan shortcut.
func (s *Service) ValidateProcessInstanceSearchFilter(filter d.ProcessInstanceFilter) error {
	if err := common.ValidateBusinessIDSearch(filter.BusinessId, toolx.V88); err != nil {
		return err
	}
	_, err := common.NormalizeProcessInstanceSearchFilter(filter, s.ValidateProcessInstanceStates)
	return err
}

// ProcessInstanceSearchTenant freezes the adapter's discovery authorization context without I/O.
func (s *Service) ProcessInstanceSearchTenant(opts ...services.CallOption) string {
	if services.ApplyCallOptions(opts).IgnoreTenant {
		return ""
	}
	return s.cfg.App.Tenant
}
