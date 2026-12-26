// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package v810

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/grafvonb/c8volt/config"
	camundav810 "github.com/grafvonb/c8volt/internal/clients/camunda/v810/camunda"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/internal/services/httpc"
	"github.com/grafvonb/c8volt/internal/services/processinstance/searchpaging"
	pitraversal "github.com/grafvonb/c8volt/internal/services/processinstance/traversal"
	"github.com/grafvonb/c8volt/internal/services/processinstance/waiter"
	"github.com/grafvonb/c8volt/internal/services/processinstance/walker"
	varsvc "github.com/grafvonb/c8volt/internal/services/variable"
	varv810 "github.com/grafvonb/c8volt/internal/services/variable/v810"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/grafvonb/c8volt/toolx/logging"
	"github.com/grafvonb/c8volt/typex"
)

// Service adapts Camunda 8.10 process-instance endpoints to the version-neutral API.
type Service struct {
	cc          GenProcessInstanceClientCamunda
	variableAPI varsvc.API
	cfg         *config.Config
	log         *slog.Logger
}

// ClientCamunda returns the generated Camunda process-instance client used by this service.
func (s *Service) ClientCamunda() GenProcessInstanceClientCamunda { return s.cc }

// Config returns the normalized configuration used by this service.
func (s *Service) Config() *config.Config { return s.cfg }

// Logger returns the logger used by this service.
func (s *Service) Logger() *slog.Logger { return s.log }

// Option customizes v8.10 process-instance service construction.
type Option func(*Service)

// WithClientCamunda overrides the generated Camunda client, primarily for service tests.
func WithClientCamunda(c GenProcessInstanceClientCamunda) Option {
	return func(s *Service) {
		if c != nil {
			s.cc = c
		}
	}
}

// WithLogger overrides the default logger for tests and callers that need custom logging.
func WithLogger(logger *slog.Logger) Option {
	return func(s *Service) {
		if logger != nil {
			s.log = logger
		}
	}
}

// WithVariableAPI overrides nested variable behavior, primarily for process-instance tests.
func WithVariableAPI(api varsvc.API) Option {
	return func(s *Service) {
		if api != nil {
			s.variableAPI = api
		}
	}
}

// New prepares a v8.10 process-instance service with generated Camunda v2 dependencies.
func New(cfg *config.Config, httpClient *http.Client, log *slog.Logger, opts ...Option) (*Service, error) {
	deps, err := common.PrepareServiceDeps(cfg, httpClient, log)
	if err != nil {
		return nil, err
	}
	cc, err := camundav810.NewClientWithResponses(
		deps.Config.APIs.Camunda.BaseURL,
		camundav810.WithHTTPClient(deps.APIClient),
	)
	if err != nil {
		return nil, err
	}
	s := &Service{cc: cc, cfg: deps.Config, log: deps.Logger}
	for _, opt := range opts {
		opt(s)
	}
	logger, err := common.EnsureLoggerAndClients(s.log, s.cc)
	if err != nil {
		return nil, err
	}
	s.log = logger
	if s.variableAPI == nil {
		variableOpts := []varv810.Option{}
		if variableClient, ok := s.cc.(varv810.GenVariableClientCamunda); ok {
			variableOpts = append(variableOpts, varv810.WithClientCamunda(variableClient))
		}
		variableAPI, err := varv810.New(s.cfg, deps.HTTPClient, s.log, variableOpts...)
		if err != nil {
			return nil, err
		}
		s.variableAPI = variableAPI
	}
	return s, nil
}

// CreateProcessInstance starts a process instance and optionally waits for an observable created state.
func (s *Service) CreateProcessInstance(ctx context.Context, data d.ProcessInstanceData, opts ...services.CallOption) (d.ProcessInstanceCreation, error) {
	data.BusinessId = toolx.CopyPtr(data.BusinessId)
	if err := d.ValidateBusinessID(data.BusinessId); err != nil {
		return d.ProcessInstanceCreation{}, err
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
	resp, err := services.RetryCamundaMutation(ctx, s.log, "create pi", func(ctx context.Context) (*camundav810.CreateProcessInstanceResponse, *http.Response, []byte, error) {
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
	pi := fromCreateProcessInstanceResult(*payload)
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
		pi.BusinessId = toolx.CopyPtr(created.BusinessId)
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

// GetProcessInstance retrieves one visible process instance by key.
func (s *Service) GetProcessInstance(ctx context.Context, key string, opts ...services.CallOption) (d.ProcessInstance, error) {
	cCfg := services.ApplyCallOptions(opts)
	if !cCfg.SuppressNestedProcessInstanceLookupLogs {
		s.log.Debug(fmt.Sprintf("fetching pi %s", key))
	}
	resp, err := s.cc.GetProcessInstanceWithResponse(ctx, key)
	if err != nil {
		return d.ProcessInstance{}, fmt.Errorf("get process instance: %w", err)
	}
	if resp == nil {
		return d.ProcessInstance{}, fmt.Errorf("%w: missing process-instance read response", d.ErrMalformedResponse)
	}
	payload, err := common.RequirePayload(resp.HTTPResponse, resp.Body, resp.JSON200)
	if err != nil {
		return d.ProcessInstance{}, fmt.Errorf("get process instance: %w", err)
	}
	return fromProcessInstanceResult(*payload), nil
}

// GetDirectChildrenOfProcessInstance exhausts every child page, preserving partial observations on failure.
func (s *Service) GetDirectChildrenOfProcessInstance(ctx context.Context, key string, opts ...services.CallOption) ([]d.ProcessInstance, error) {
	items, err := searchpaging.CollectChildren(ctx, s, key, opts...)
	if err != nil {
		return items, fmt.Errorf("search child process instances: %w", err)
	}
	return items, nil
}

// FilterProcessInstanceWithOrphanParent returns items whose recorded parent cannot be found.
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

// SearchForProcessInstances returns one mapped search page using the requested size.
func (s *Service) SearchForProcessInstances(ctx context.Context, filter d.ProcessInstanceFilter, size int32, opts ...services.CallOption) ([]d.ProcessInstance, error) {
	page, err := s.SearchForProcessInstancesPage(ctx, filter, d.ProcessInstancePageRequest{Size: size}, opts...)
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

// SearchForProcessInstancesPage fetches and maps one v8.10 process-instance search page.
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
	tenant := s.cfg.App.Tenant
	if cCfg.IgnoreTenant {
		tenant = ""
	}
	tenantFilter, err := newStringEqFilterPtr(tenant)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building tenant filter: %w", err)
	}
	processInstanceKeyFilter, err := newProcessInstanceKeyEqFilterPtr(filter.Key)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building process-instance-key filter: %w", err)
	}
	processDefinitionIDFilter, err := newStringEqFilterPtr(filter.BpmnProcessId)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building process-definition-id filter: %w", err)
	}
	processDefinitionKeyFilter, err := newProcessDefinitionKeyEqFilterPtr(filter.ProcessDefinitionKey)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building process-definition-key filter: %w", err)
	}
	processDefinitionVersionFilter, err := newIntegerEqFilterPtr(filter.ProcessVersion)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building process-definition-version filter: %w", err)
	}
	processDefinitionVersionTagFilter, err := newStringEqFilterPtr(filter.ProcessVersionTag)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building process-definition-version-tag filter: %w", err)
	}
	startDateFilter, err := newDateTimeRangeFilterPtr(startDateAfter, startDateBefore, nil)
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building start-date filter: %w", err)
	}
	endDateFilter, err := newDateTimeRangeFilterPtr(endDateAfter, endDateBefore, endDateExistsFilter(filter))
	if err != nil {
		return d.ProcessInstancePage{}, fmt.Errorf("building end-date filter: %w", err)
	}
	stateFilter, err := newProcessInstanceStateFilterPtr(filter)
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

	var businessIDFilter *camundav810.StringFilterProperty
	if filter.BusinessId != nil {
		businessIDFilter, err = newStringEqFilterPtr(*filter.BusinessId)
		if err != nil {
			return d.ProcessInstancePage{}, err
		}
	}
	bodyFilter := &processInstanceFilter{
		BusinessId:                  businessIDFilter,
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
	if bodyFilter.isEmpty() {
		bodyFilter = nil
	}

	page := newSearchQueryPageRequest(pageReq)
	sort := []camundav810.ProcessInstanceSearchQuerySortRequest{
		{
			Field: camundav810.ProcessInstanceSearchQuerySortRequestFieldProcessDefinitionName,
			Order: new(camundav810.DESC),
		},
		{
			Field: camundav810.ProcessInstanceSearchQuerySortRequestFieldProcessDefinitionVersion,
			Order: new(camundav810.ASC),
		},
	}
	body := processInstanceSearchQuery{
		Filter: bodyFilter,
		Page:   &page,
		Sort:   &sort,
	}

	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return d.ProcessInstancePage{}, err
	}
	resp, err := s.cc.SearchProcessInstancesWithBodyWithResponse(ctx, "application/json", bytes.NewReader(bodyJSON))
	if err != nil {
		return d.ProcessInstancePage{}, err
	}
	payload, err := common.RequirePayload(resp.HTTPResponse, resp.Body, resp.JSON200)
	if err != nil {
		return d.ProcessInstancePage{}, err
	}
	result, err := decodeSearchProcessInstancesResponse(resp.Body, payload)
	if err != nil {
		return d.ProcessInstancePage{}, err
	}

	overflow := d.ProcessInstanceOverflowStateIndeterminate
	var reportedTotal *d.ProcessInstanceReportedTotal
	if result.TotalItemsKnown {
		overflow = pickProcessInstanceOverflowState(result.Page, pageReq, len(result.Items))
		reportedTotal = pickProcessInstanceReportedTotal(result.Page, len(result.Items))
	}
	return d.ProcessInstancePage{
		Items:         toolx.MapSlice(result.Items, fromProcessInstanceResult),
		Request:       pageReq,
		OverflowState: overflow,
		ReportedTotal: reportedTotal,
		EndCursor:     processInstanceEndCursor(result.Page),
	}, nil
}

// newSearchQueryPageRequest builds the v8.10 page request, preferring cursor pagination when available.
func newSearchQueryPageRequest(pageReq d.ProcessInstancePageRequest) camundav810.SearchQueryPageRequest {
	page := camundav810.SearchQueryPageRequest{}
	if pageReq.After != "" {
		after := camundav810.EndCursor(pageReq.After)
		_ = page.FromCursorForwardPagination(camundav810.CursorForwardPagination{
			After: &after,
			Limit: &pageReq.Size,
		})
		return page
	}
	_ = page.FromOffsetPagination(camundav810.OffsetPagination{
		From:  &pageReq.From,
		Limit: &pageReq.Size,
	})
	return page
}

func processInstanceEndCursor(page camundav810.SearchQueryPageResponse) string {
	if page.EndCursor == nil {
		return ""
	}
	return string(*page.EndCursor)
}

// newParentProcessInstanceKeyFilter builds either an equality or existence filter for parent process-instance keys.
func newParentProcessInstanceKeyFilter(filter d.ProcessInstanceFilter) (*camundav810.ProcessInstanceKeyFilterProperty, error) {
	if filter.ParentKey != "" {
		return newProcessInstanceKeyEqFilterPtr(filter.ParentKey)
	}
	return newProcessInstanceKeyExistsFilterPtr(filter.HasParent)
}

func normalizeSearchState(state d.State) d.State {
	if state == d.StateCanceled {
		return d.StateTerminated
	}
	return state
}

// pickProcessInstanceOverflowState preserves sparse continuation without treating
// a capped total or a cursor alone as proof of another page.
func pickProcessInstanceOverflowState(page camundav810.SearchQueryPageResponse, req d.ProcessInstancePageRequest, itemCount int) d.ProcessInstanceOverflowState {
	if itemCount == 0 {
		if page.TotalItems > int64(req.From) || (page.HasMoreTotalItems && page.TotalItems == int64(req.From)) {
			cursor := processInstanceEndCursor(page)
			if cursor != "" && cursor != req.After {
				return d.ProcessInstanceOverflowStateHasMore
			}
			return d.ProcessInstanceOverflowStateIndeterminate
		}
		// An empty page after the observed total can terminate even when the
		// response retains a final cursor or a capped-total flag.
		return d.ProcessInstanceOverflowStateNoMore
	}
	visibleCount := int64(req.From) + int64(itemCount)
	if page.TotalItems > visibleCount || (page.HasMoreTotalItems && page.TotalItems == visibleCount) {
		return d.ProcessInstanceOverflowStateHasMore
	}
	if page.HasMoreTotalItems {
		if req.Size > 0 && itemCount >= int(req.Size) {
			return d.ProcessInstanceOverflowStateHasMore
		}
		return d.ProcessInstanceOverflowStateIndeterminate
	}
	if page.TotalItems == 0 {
		return d.ProcessInstanceOverflowStateIndeterminate
	}
	return d.ProcessInstanceOverflowStateNoMore
}

func pickProcessInstanceReportedTotal(page camundav810.SearchQueryPageResponse, itemCount int) *d.ProcessInstanceReportedTotal {
	if page.TotalItems == 0 && itemCount > 0 {
		return nil
	}
	kind := d.ProcessInstanceReportedTotalKindExact
	if page.HasMoreTotalItems {
		kind = d.ProcessInstanceReportedTotalKindLowerBound
	}
	return &d.ProcessInstanceReportedTotal{
		Count: page.TotalItems,
		Kind:  kind,
	}
}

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

// CancelProcessInstance confirms a tree's cancellation unless waiting is disabled.
// For approved purge roots it also retains POST evidence on failure.
func (s *Service) CancelProcessInstance(ctx context.Context, key string, opts ...services.CallOption) (d.CancelResponse, []d.ProcessInstance, error) {
	cCfg := services.ApplyCallOptions(opts)
	var pis []d.ProcessInstance
	approvedRoot, rootApproved := cCfg.PurgeCancellationRoots[key]
	if cCfg.PurgeCancellationRoots != nil && (!rootApproved || approvedRoot.ParentKey != "") {
		return d.CancelResponse{}, nil, fmt.Errorf("%w: process instance is outside approved purge roots", d.ErrPrecondition)
	}
	if !cCfg.NoStateCheck || rootApproved {
		s.log.Debug(fmt.Sprintf("pi %s cancel precheck; loading state and parent", key))
		st, pi, err := s.GetProcessInstanceStateByKey(ctx, key, opts...)
		if err != nil {
			if errors.Is(err, d.ErrNotFound) {
				st = d.StateAbsent
			} else {
				return d.CancelResponse{}, nil, err
			}
		} else if rootApproved {
			if err := common.ValidatePurgeProcessInstanceObservation(approvedRoot, pi); err != nil {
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
			}
			s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("pi %s is child of root %s; use --force to cancel tree", key, rootPIKey))
			return d.CancelResponse{StatusCode: http.StatusConflict}, pis, nil
		}
		pis = append(pis, pi)
	} else {
		s.log.Debug(fmt.Sprintf("pi %s cancel precheck skipped", key))
	}

	s.log.Debug(fmt.Sprintf("cancelling pi %s", key))
	var result d.CancelResponse
	var attempts int
	resp, err := services.RetryCamundaMutation(ctx, s.log, "cancel pi", func(ctx context.Context) (*camundav810.CancelProcessInstanceResponse, *http.Response, []byte, error) {
		attempts++
		resp, err := s.cc.CancelProcessInstanceWithResponse(ctx, key, camundav810.CancelProcessInstanceJSONRequestBody{})
		if resp == nil {
			return resp, nil, nil, err
		}
		return resp, resp.HTTPResponse, resp.Body, err
	})
	// A local rate wait stops retries without sending the last attempt.
	result.PostAttempted = rootApproved && (attempts > 1 || attempts == 1 && !httpc.IsRequestRateWaitError(err))
	if err != nil {
		return result, nil, err
	}
	if rootApproved {
		result.StatusCode = resp.StatusCode()
		result.Status = resp.Status()
	}
	if err = httpc.HttpStatusErr(resp.HTTPResponse, resp.Body); err != nil {
		if rootApproved {
			err = common.MarkPurgeRootCancellationRequestFailure(key, err)
		}
		return result, nil, err
	}
	common.VerboseLog(ctx, cCfg, s.log, fmt.Sprintf("pi cancellation submitted: root=%s accepted=true", key))
	if !cCfg.NoWait {
		keys, _, _, err := s.Family(ctx, key, opts...)
		if err != nil {
			return result, nil, common.NewProcessInstanceCancellationDiscoveryFailure(key, fmt.Errorf("cancel family: %w", err))
		}
		s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("waiting for pi %s cancel", key))
		states := []d.State{d.StateCompleted, d.StateCanceled, d.StateTerminated, d.StateAbsent}
		common.VerboseProcessInstanceWaitLog(ctx, cCfg, s.cfg, s.log, "cancellation confirmation", key, keys, states)
		waitTimeout := common.EffectiveProcessInstanceWaitTimeout(ctx, s.cfg.App.Backoff.Timeout)
		if _, err = waiter.WaitForProcessInstancesState(ctx, s, s.cfg, s.log, keys, states, len(keys), opts...); err != nil {
			cause := fmt.Errorf("cancel wait: %w", err)
			return result, nil, common.NewProcessInstanceCancellationConfirmationFailure("cancel", key, keys, waitTimeout, cause)
		}
		s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("pi %s canceled", key))
	} else {
		s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("pi %s cancel requested; no-wait", key))
	}
	result.Ok = true
	result.StatusCode = resp.StatusCode()
	result.Status = resp.Status()
	return result, pis, nil
}

// GetProcessInstanceStateByKey returns the current state and process-instance row for a key.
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

// DeleteProcessInstance deletes a process instance and reports the raw deletion response.
func (s *Service) DeleteProcessInstance(ctx context.Context, key string, opts ...services.CallOption) (d.DeleteResponse, error) {
	cCfg := services.ApplyCallOptions(opts)
	s.log.Debug(fmt.Sprintf("deleting pi %s", key))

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
			if _, err = s.DeleteProcessInstance(ctx, ch, opts...); err != nil {
				return d.DeleteResponse{}, fmt.Errorf("deleting child process instance with key %s of process instance with key %s: %w", ch, key, err)
			}
		}
	}

	return s.DeleteProcessInstanceExact(ctx, key, opts...)
}

// DeleteProcessInstanceExact reuses state/force, retry and wait mechanics without discovering delete targets.
func (s *Service) DeleteProcessInstanceExact(ctx context.Context, key string, opts ...services.CallOption) (d.DeleteResponse, error) {
	cCfg := services.ApplyCallOptions(opts)
	submitted := false

	resp, err := services.RetryCamundaMutation(ctx, s.log, "delete pi", func(ctx context.Context) (*camundav810.DeleteProcessInstanceResponse, *http.Response, []byte, error) {
		resp, err := s.cc.DeleteProcessInstanceWithResponse(ctx, key, camundav810.DeleteProcessInstanceJSONRequestBody{})
		if resp == nil {
			return resp, nil, nil, err
		}
		return resp, resp.HTTPResponse, resp.Body, err
	})
	if err != nil {
		return d.DeleteResponse{MutationSubmitted: submitted}, err
	}
	if resp.StatusCode() == http.StatusConflict {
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
			s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("retrying pi %s delete", key))
			resp, err = services.RetryCamundaMutation(ctx, s.log, "delete pi", func(ctx context.Context) (*camundav810.DeleteProcessInstanceResponse, *http.Response, []byte, error) {
				resp, err := s.cc.DeleteProcessInstanceWithResponse(ctx, key, camundav810.DeleteProcessInstanceJSONRequestBody{})
				if resp == nil {
					return resp, nil, nil, err
				}
				return resp, resp.HTTPResponse, resp.Body, err
			})
			if err != nil {
				return d.DeleteResponse{MutationSubmitted: submitted}, err
			}
		} else {
			if cCfg.Verbose {
				s.infoProcessInstanceDetail(cCfg, fmt.Sprintf("pi %s delete blocked; state not terminal, use --force", key))
			}
			return d.DeleteResponse{StatusCode: http.StatusConflict}, nil
		}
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

// WaitForProcessInstanceState polls until a process instance reaches one of the desired states.
func (s *Service) WaitForProcessInstanceState(ctx context.Context, key string, desired d.States, opts ...services.CallOption) (d.StateResponse, d.ProcessInstance, error) {
	if err := s.ValidateProcessInstanceStates(desired); err != nil {
		return d.StateResponse{}, d.ProcessInstance{}, err
	}
	return waiter.WaitForProcessInstanceState(ctx, s, s.cfg, s.log, key, desired, opts...)
}

// WaitForProcessInstanceExpectation polls one process instance until an expectation is met or exhausted.
func (s *Service) WaitForProcessInstanceExpectation(ctx context.Context, key string, request d.ProcessInstanceExpectationRequest, opts ...services.CallOption) (d.ProcessInstanceExpectationResponse, d.ProcessInstance, error) {
	if err := s.ValidateProcessInstanceStates(request.States); err != nil {
		return d.ProcessInstanceExpectationResponse{}, d.ProcessInstance{}, err
	}
	return waiter.WaitForProcessInstanceExpectation(ctx, s, s.cfg, s.log, key, request, opts...)
}

// WaitForProcessInstancesExpectation polls multiple process instances with bounded worker execution.
func (s *Service) WaitForProcessInstancesExpectation(ctx context.Context, keys typex.Keys, request d.ProcessInstanceExpectationRequest, wantedWorkers int, opts ...services.CallOption) (d.ProcessInstanceExpectationResponses, error) {
	if err := s.ValidateProcessInstanceStates(request.States); err != nil {
		return d.ProcessInstanceExpectationResponses{}, err
	}
	return waiter.WaitForProcessInstancesExpectation(ctx, s, s.cfg, s.log, keys, request, wantedWorkers, opts...)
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

// Ancestry returns the parent chain for a process instance key.
func (s *Service) Ancestry(ctx context.Context, startKey string, opts ...services.CallOption) (rootKey string, path []string, chain map[string]d.ProcessInstance, err error) {
	return walker.Ancestry(ctx, s, startKey, opts...)
}

// Descendants returns all descendant keys and edges for a process-instance root.
func (s *Service) Descendants(ctx context.Context, rootKey string, opts ...services.CallOption) (desc []string, edges map[string][]string, chain map[string]d.ProcessInstance, err error) {
	return walker.Descendants(ctx, s, rootKey, opts...)
}

// Family returns the ancestry and descendant family for a process instance key.
func (s *Service) Family(ctx context.Context, startKey string, opts ...services.CallOption) (fam []string, edges map[string][]string, chain map[string]d.ProcessInstance, err error) {
	return walker.Family(ctx, s, startKey, opts...)
}

// AncestryResult returns a structured traversal result for a process instance's ancestry.
func (s *Service) AncestryResult(ctx context.Context, startKey string, opts ...services.CallOption) (pitraversal.Result, error) {
	return pitraversal.BuildAncestryResult(ctx, s, startKey, opts...)
}

// DescendantsResult returns a structured traversal result for a process instance's descendants.
func (s *Service) DescendantsResult(ctx context.Context, rootKey string, opts ...services.CallOption) (pitraversal.Result, error) {
	return pitraversal.BuildDescendantsResult(ctx, s, rootKey, opts...)
}

// FamilyResult returns a structured traversal result for a process instance's full family.
func (s *Service) FamilyResult(ctx context.Context, startKey string, opts ...services.CallOption) (pitraversal.Result, error) {
	return pitraversal.BuildFamilyResult(ctx, s, startKey, opts...)
}

// ValidateProcessInstanceSearchFilter rejects unsupported or invalid criteria before any discovery or plan shortcut.
func (s *Service) ValidateProcessInstanceSearchFilter(filter d.ProcessInstanceFilter) error {
	if err := common.ValidateBusinessIDSearch(filter.BusinessId, toolx.V810); err != nil {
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
