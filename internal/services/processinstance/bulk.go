// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package processinstance

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/internal/services/httpc"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/grafvonb/c8volt/toolx/logging"
	"github.com/grafvonb/c8volt/toolx/pool"
	"github.com/grafvonb/c8volt/typex"
)

var processInstanceBulkProgressInterval = 30 * time.Second
var processInstanceBulkStallProgressThreshold = 2

type processInstanceCreator interface {
	CreateProcessInstance(ctx context.Context, data d.ProcessInstanceData, opts ...services.CallOption) (d.ProcessInstanceCreation, error)
}

// CreateNProcessInstances snapshots identity and retains only successful returns in pool index order.
func CreateNProcessInstances(ctx context.Context, api API, log *slog.Logger, data d.ProcessInstanceData, n int, wantedWorkers int, opts ...services.CallOption) ([]d.ProcessInstanceCreation, error) {
	data.BusinessId = toolx.CopyPtr(data.BusinessId)
	cfg := services.ApplyCallOptions(opts)
	nw := toolx.DetermineNoOfWorkers(n, wantedWorkers, cfg.NoWorkerLimit)
	logging.InfoIfVerbose(fmt.Sprintf("creating pi: requested %d, workers %d", n, nw), log, cfg.Verbose)
	stopActivity := logging.StartActivityWithImportance(ctx, fmt.Sprintf("creating %d pi", n), logging.ActivityImportanceBatch)
	defer stopActivity()
	var completed atomic.Int64
	progress := newProcessInstanceBulkProgressTracker(actionProgressPhase("create"))
	var created atomic.Int64
	stopProgress := func() {}
	if !cfg.SuppressWorkflowDetailLogs && cfg.Progress == nil {
		stopProgress = startProcessInstanceBulkProgress(ctx, log, "create", n, 0, &completed, progress)
	}
	defer stopProgress()
	reportProcessInstanceBulkFrozenProgress(cfg.Progress, "starting process instances", 0, n)
	slots, err := pool.ExecuteNTimes[*d.ProcessInstanceCreation](ctx, n, nw, cfg.FailFast, func(ctx context.Context, _ int) (*d.ProcessInstanceCreation, error) {
		work := progress.Start(data.BpmnProcessId)
		defer func() {
			done := int(completed.Add(1))
			reportProcessInstanceBulkFrozenProgress(cfg.Progress, "starting process instances", done, n)
		}()
		defer progress.Done(work)
		input := data
		input.BusinessId = toolx.CopyPtr(data.BusinessId)
		pi, err := api.CreateProcessInstance(ctx, input, opts...)
		if err == nil {
			created.Add(1)
		}
		reportProcessInstanceBulkCompletion(cfg.Progress, d.OpsCompletionProgress{
			Phase:            "create",
			CoreResource:     "process instance(s)",
			Total:            n,
			Identity:         processInstanceCreationCompletionIdentity(data, pi),
			Disposition:      processInstanceCompletionDisposition(err == nil, cfg.NoWait),
			FailureDetail:    processInstanceCompletionFailureDetail(err == nil, err, ""),
			AffectedResource: "process instances",
			AffectedCount:    processInstanceCreationAffectedCount(err),
		})
		if err != nil {
			return nil, err
		}
		return &pi, nil
	})
	// Nil slots represent failed or unattempted work, never successful resources.
	var pics []d.ProcessInstanceCreation
	if slots != nil {
		pics = make([]d.ProcessInstanceCreation, 0, len(slots))
	}
	for _, pi := range slots {
		if pi != nil {
			pics = append(pics, *pi)
		}
	}
	// The pool may skip canceled work without calling a worker or returning an error.
	if err == nil && len(pics) < n {
		err = ctx.Err()
	}
	if !cfg.NoWait && !cfg.SuppressWorkflowDetailLogs {
		ok := int(created.Load())
		log.Info(fmt.Sprintf("creating pi done; requested %d, created %d, failed %d", n, ok, n-ok))
	}
	return pics, err
}

// CreateProcessInstances returns successful predecessors in input order and stops on the first error.
func CreateProcessInstances(ctx context.Context, api processInstanceCreator, datas []d.ProcessInstanceData, opts ...services.CallOption) ([]d.ProcessInstanceCreation, error) {
	pics := make([]d.ProcessInstanceCreation, 0, len(datas))
	for _, data := range datas {
		pic, err := api.CreateProcessInstance(ctx, data, opts...)
		if err != nil {
			return pics, err
		}
		pics = append(pics, pic)
	}
	return pics, nil
}

// CancelProcessInstances schedules root cancellations and reports each observed disposition.
func CancelProcessInstances(ctx context.Context, api API, log *slog.Logger, keys typex.Keys, wantedWorkers int, affectedCount int, opts ...services.CallOption) ([]d.Reporter, error) {
	results, err := cancelProcessInstances(ctx, api, log, keys, wantedWorkers, affectedCount, false, opts...)
	return toolx.MapSlice(results, func(result RootCancellationResult) d.Reporter { return result.Reporter }), err
}

// RootCancellationResult retains one approved root's evidence in input order,
// including slots never started due to interruption or fail-fast.
type RootCancellationResult struct {
	RootKey           string
	OperationStarted  bool
	PostAttempted     bool
	Reporter          d.Reporter
	RequestError      error
	RequestProvenance *common.PurgeRootCancellationRequestFailure
}

// CancelPurgeRoots keeps reconcilable POST failures in their root slots, while
// returning definitive failures through the pool's ordinary fail-fast path.
func CancelPurgeRoots(ctx context.Context, api API, log *slog.Logger, keys typex.Keys, wantedWorkers int, affectedCount int, opts ...services.CallOption) ([]RootCancellationResult, error) {
	return cancelProcessInstances(ctx, api, log, keys, wantedWorkers, affectedCount, true, opts...)
}

// cancelProcessInstances shares scheduling and progress between ordinary and
// approved-root cancellation without treating an eligible failure as success.
func cancelProcessInstances(ctx context.Context, api API, log *slog.Logger, keys typex.Keys, wantedWorkers int, affectedCount int, detailed bool, opts ...services.CallOption) ([]RootCancellationResult, error) {
	cfg := services.ApplyCallOptions(opts)
	ukeys := keys.Unique()
	lk := len(ukeys)
	nw := toolx.DetermineNoOfWorkers(lk, wantedWorkers, cfg.NoWorkerLimit)
	if affectedCount > lk {
		logging.InfoIfVerbose(fmt.Sprintf("cancelling pi: affected %d, roots %d, workers %d", affectedCount, lk, nw), log, cfg.Verbose)
	} else {
		logging.InfoIfVerbose(fmt.Sprintf("cancelling pi: requested %d, workers %d", lk, nw), log, cfg.Verbose)
	}
	stopActivity := logging.StartActivityWithImportance(ctx, processInstanceBulkActivity("cancelling", lk, affectedCount), logging.ActivityImportanceBatch)
	defer stopActivity()
	var completed atomic.Int64
	progress := newProcessInstanceBulkProgressTracker(actionProgressPhase("cancel"))
	stopProgress := func() {}
	if !cfg.SuppressWorkflowDetailLogs && cfg.Progress == nil {
		stopProgress = startProcessInstanceBulkProgress(ctx, log, "cancel", lk, affectedCount, &completed, progress)
	}
	defer stopProgress()
	reportProcessInstanceBulkFrozenProgress(cfg.Progress, "cancelling process instances", 0, lk)
	rs, err := pool.ExecuteSlice[string, RootCancellationResult](ctx, ukeys, nw, cfg.FailFast, func(ctx context.Context, key string, _ int) (RootCancellationResult, error) {
		work := progress.Start(key)
		defer func() {
			done := int(completed.Add(1))
			reportProcessInstanceBulkFrozenProgress(cfg.Progress, "cancelling process instances", done, lk)
		}()
		defer progress.Done(work)
		resp, affected, err := api.CancelProcessInstance(ctx, key, opts...)
		result := RootCancellationResult{
			OperationStarted: true,
			PostAttempted:    resp.PostAttempted,
			Reporter:         d.Reporter{Key: key, Ok: resp.Ok, StatusCode: resp.StatusCode, Status: resp.Status},
		}
		if detailed {
			result.RequestError = err
			if err == nil && !resp.Ok {
				cause := d.ErrPrecondition
				if resp.StatusCode >= 400 {
					cause = httpc.MapHTTPToDomain(resp.StatusCode)
				}
				err = fmt.Errorf("root %s cancellation failed: %w", key, cause)
				result.RequestError = err
			}
			var provenance *common.PurgeRootCancellationRequestFailure
			if approved, ok := cfg.PurgeCancellationRoots[key]; ok && approved.ParentKey == "" &&
				!resp.Ok && resp.PostAttempted && errors.As(err, &provenance) && provenance.RootKey == key {
				result.RequestProvenance = provenance
			}
		}
		ok := err == nil && resp.Ok
		disposition := processInstanceCompletionDisposition(ok, cfg.NoWait)
		// In the approved purge path, a successful 200 is a terminal
		// precheck. No cancellation was submitted for this root.
		if ok && cfg.PurgeCancellationRoots != nil && resp.StatusCode == http.StatusOK {
			disposition = d.OpsCompletionDispositionSkipped
		}
		var failureDetail string
		if !ok && detailed {
			failureDetail = "root cancellation failed"
			if result.RequestProvenance != nil {
				failureDetail = fmt.Sprintf("root cancellation returned %d; reconciliation required", result.RequestProvenance.StatusCode)
			}
		} else {
			failureDetail = processInstanceCompletionFailureDetail(ok, err, resp.Status)
		}
		reportProcessInstanceBulkCompletion(cfg.Progress, d.OpsCompletionProgress{
			Phase:            "cancel",
			CoreResource:     "process-instance tree(s)",
			Total:            lk,
			Identity:         key,
			Disposition:      disposition,
			FailureDetail:    failureDetail,
			AffectedResource: "affected process instances",
			AffectedCount:    processInstanceMutationAffectedCount(ok, err, lk, affectedCount, len(affected)),
		})
		if result.RequestProvenance != nil {
			return result, nil
		}
		return result, err
	})
	for i := range rs {
		rs[i].RootKey = ukeys[i]
	}
	if detailed && err == nil && len(rs) > 0 {
		err = ctx.Err()
	}
	if !cfg.NoWait && !cfg.SuppressWorkflowDetailLogs {
		t, oks := len(rs), 0
		for _, result := range rs {
			if result.Reporter.Ok {
				oks++
			}
		}
		noks := t - oks
		if affectedCount > t {
			log.Info(fmt.Sprintf("pi cancel done; roots %d, affected %d, ok %d (cancelled/terminal), failed %d", t, affectedCount, oks, noks))
		} else {
			log.Info(fmt.Sprintf("pi cancel done; requested %d, ok %d (cancelled/terminal), failed %d", t, oks, noks))
		}
	}
	return rs, err
}

func DeleteProcessInstances(ctx context.Context, api API, log *slog.Logger, keys typex.Keys, wantedWorkers int, affectedCount int, opts ...services.CallOption) ([]d.Reporter, error) {
	cfg := services.ApplyCallOptions(opts)
	ukeys := keys.Unique()
	lk := len(ukeys)
	nw := toolx.DetermineNoOfWorkers(lk, wantedWorkers, cfg.NoWorkerLimit)
	if affectedCount > lk {
		logging.InfoIfVerbose(fmt.Sprintf("deleting pi: affected %d, roots %d, workers %d", affectedCount, lk, nw), log, cfg.Verbose)
	} else {
		logging.InfoIfVerbose(fmt.Sprintf("deleting pi: requested %d, workers %d", lk, nw), log, cfg.Verbose)
	}
	stopActivity := logging.StartActivityWithImportance(ctx, processInstanceBulkActivity("deleting", lk, affectedCount), logging.ActivityImportanceBatch)
	defer stopActivity()
	var completed atomic.Int64
	progress := newProcessInstanceBulkProgressTracker(actionProgressPhase("delete"))
	stopProgress := func() {}
	if !cfg.SuppressWorkflowDetailLogs && cfg.Progress == nil {
		stopProgress = startProcessInstanceBulkProgress(ctx, log, "delete", lk, affectedCount, &completed, progress)
	}
	defer stopProgress()
	reportProcessInstanceBulkFrozenProgress(cfg.Progress, "deleting process instances", 0, lk)
	rs, err := pool.ExecuteSlice[string, d.Reporter](ctx, ukeys, nw, cfg.FailFast, func(ctx context.Context, key string, _ int) (d.Reporter, error) {
		work := progress.Start(key)
		defer func() {
			done := int(completed.Add(1))
			reportProcessInstanceBulkFrozenProgress(cfg.Progress, "deleting process instances", done, lk)
		}()
		defer progress.Done(work)
		resp, err := api.DeleteProcessInstance(ctx, key, opts...)
		ok := err == nil && resp.Ok
		reportProcessInstanceBulkCompletion(cfg.Progress, d.OpsCompletionProgress{
			Phase:            "delete",
			CoreResource:     "process-instance tree(s)",
			Total:            lk,
			Identity:         key,
			Disposition:      processInstanceCompletionDisposition(ok, cfg.NoWait),
			FailureDetail:    processInstanceCompletionFailureDetail(ok, err, resp.Status),
			AffectedResource: "affected process instances",
			AffectedCount:    processInstanceMutationAffectedCount(ok, err, lk, affectedCount, 0),
		})
		return d.Reporter{Key: key, Ok: resp.Ok, StatusCode: resp.StatusCode, Status: resp.Status}, err
	})
	if !cfg.NoWait && !cfg.SuppressWorkflowDetailLogs {
		t, oks, noks := reporterTotals(rs)
		if hasStatusCode(rs, http.StatusConflict) {
			affected := affectedCount
			if affected < t {
				affected = t
			}
			log.Info(fmt.Sprintf("cannot delete pi scope; affected %d, non-terminal present, use --force", affected))
		}
		if affectedCount > t {
			log.Info(fmt.Sprintf("pi delete done; roots %d, affected %d, ok %d, failed %d", t, affectedCount, oks, noks))
		} else {
			log.Info(fmt.Sprintf("pi delete done; requested %d, ok %d, failed %d", t, oks, noks))
		}
	}
	return rs, err
}

func reportProcessInstanceBulkFrozenProgress(progress func(d.OpsProgressEvent), phase string, done int, total int) {
	if progress == nil || total <= 0 {
		return
	}
	if done > total {
		done = total
	}
	progress(d.OpsProgressEvent{
		Kind: d.OpsProgressEventKindFrozenScope,
		FrozenScope: &d.OpsFrozenScopeProgress{
			Phase:        phase,
			CoreResource: "process instance(s)",
			Done:         done,
			Total:        total,
		},
	})
}

func reportProcessInstanceBulkCompletion(progress func(d.OpsProgressEvent), completion d.OpsCompletionProgress) {
	if progress == nil || completion.Total <= 0 {
		return
	}
	progress(d.OpsProgressEvent{
		Kind:       d.OpsProgressEventKindCompletion,
		Completion: &completion,
	})
}

func processInstanceCreationCompletionIdentity(data d.ProcessInstanceData, creation d.ProcessInstanceCreation) string {
	if creation.Key != "" {
		return creation.Key
	}
	if data.BpmnProcessId != "" {
		return data.BpmnProcessId
	}
	return data.ProcessDefinitionSpecificId
}

func processInstanceCompletionDisposition(ok bool, noWait bool) d.OpsCompletionDisposition {
	if !ok {
		return d.OpsCompletionDispositionFailed
	}
	if noWait {
		return d.OpsCompletionDispositionSubmitted
	}
	return d.OpsCompletionDispositionConfirmed
}

// processInstanceCompletionFailureDetail selects warning text for a completion:
// no detail on success, concise facts for annotated cancellation failures, and
// the original error or status for other failures.
func processInstanceCompletionFailureDetail(ok bool, err error, status string) string {
	if ok {
		return ""
	}
	if err != nil {
		var failure *d.ProcessInstanceMutationFailure
		if errors.As(err, &failure) {
			return conciseProcessInstanceMutationFailure(failure)
		}
		return err.Error()
	}
	return status
}

// conciseProcessInstanceMutationFailure formats known failure facts in stable key
// order without repeating the causal chain. The annotation implies accepted
// cancellation; unreached deletion is mentioned only for delete workflows.
func conciseProcessInstanceMutationFailure(failure *d.ProcessInstanceMutationFailure) string {
	reason := failure.FailureReason
	if reason == "" {
		reason = "failed"
	}
	summary := failure.Phase + " " + reason
	if reason == "timed out" && failure.Timeout > 0 {
		summary += fmt.Sprintf(" after %s", failure.Timeout)
	}
	parts := []string{summary}
	if failure.RootKey != "" {
		parts = append(parts, "root "+failure.RootKey)
	}
	if len(failure.Scope) > 0 {
		scope := append([]string(nil), failure.Scope...)
		sort.Strings(scope)
		parts = append(parts, "scope "+strings.Join(scope, ","))
	}
	if len(failure.LastStates) > 0 {
		keys := make([]string, 0, len(failure.LastStates))
		for key, state := range failure.LastStates {
			if state != "" && state != d.StateUnknown {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		states := make([]string, 0, len(keys))
		for _, key := range keys {
			states = append(states, fmt.Sprintf("%s=%s", key, failure.LastStates[key]))
		}
		if len(states) > 0 {
			parts = append(parts, "last observed "+strings.Join(states, ", "))
		}
	}
	if failure.DeleteConflictKey != "" {
		parts = append(parts, "child "+failure.DeleteConflictKey+" deletion conflicted")
	}
	parts = append(parts, "root cancellation submitted, outcome unconfirmed")
	if failure.Operation == "delete" {
		parts = append(parts, "resumed deletion not reached")
	}
	return strings.Join(parts, "; ")
}

func processInstanceCreationAffectedCount(err error) *int {
	if err != nil {
		return nil
	}
	affected := 1
	return &affected
}

func processInstanceMutationAffectedCount(ok bool, err error, roots int, aggregateAffected int, returnedAffected int) *int {
	if !ok {
		if err != nil {
			return nil
		}
		affected := 0
		return &affected
	}
	if returnedAffected > 0 {
		affected := returnedAffected
		return &affected
	}
	if aggregateAffected <= 0 {
		return nil
	}
	if roots == 1 {
		affected := aggregateAffected
		return &affected
	}
	if aggregateAffected == roots {
		affected := 1
		return &affected
	}
	return nil
}

func GetProcessInstances(ctx context.Context, api API, keys typex.Keys, wantedWorkers int, opts ...services.CallOption) ([]d.ProcessInstance, error) {
	ukeys := keys.Unique()
	stopActivity := logging.StartActivityWithImportance(ctx, fmt.Sprintf("getting %d pi", len(ukeys)), logging.ActivityImportanceBatch)
	defer stopActivity()
	return api.GetProcessInstances(ctx, ukeys, wantedWorkers, opts...)
}

// startProcessInstanceBulkProgress emits durable progress while long-running
// root-tree operations are still in flight.
func startProcessInstanceBulkProgress(ctx context.Context, log *slog.Logger, action string, roots int, affectedCount int, completed *atomic.Int64, tracker *processInstanceBulkProgressTracker) func() {
	if log == nil || roots <= 0 || completed == nil || processInstanceBulkProgressInterval <= 0 {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(processInstanceBulkProgressInterval)
		defer ticker.Stop()
		lastDoneRoots := -1
		unchangedTicks := 0
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				doneRoots := int(completed.Load())
				if doneRoots >= roots {
					continue
				}
				if doneRoots == lastDoneRoots {
					unchangedTicks++
				} else {
					lastDoneRoots = doneRoots
					unchangedTicks = 0
				}
				var msg string
				if affectedCount > roots {
					msg = fmt.Sprintf("pi %s progress; roots %d/%d done, affected %d", action, doneRoots, roots, affectedCount)
				} else {
					msg = fmt.Sprintf("pi %s progress; requested %d/%d done", action, doneRoots, roots)
				}
				logging.UpdateActivityWithImportance(ctx, msg, logging.ActivityImportanceBatch)
				log.Info(msg)
				if unchangedTicks >= processInstanceBulkStallProgressThreshold {
					logOldestProcessInstanceBulkWork(log, action, tracker, unchangedTicks)
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

type processInstanceBulkWork struct {
	id        int64
	key       string
	phase     string
	startedAt time.Time
}

type processInstanceBulkProgressTracker struct {
	mu       sync.Mutex
	nextID   int64
	phase    string
	inFlight map[int64]processInstanceBulkWork
}

func newProcessInstanceBulkProgressTracker(phase string) *processInstanceBulkProgressTracker {
	return &processInstanceBulkProgressTracker{
		phase:    phase,
		inFlight: make(map[int64]processInstanceBulkWork),
	}
}

func (t *processInstanceBulkProgressTracker) Start(key string) processInstanceBulkWork {
	if t == nil {
		return processInstanceBulkWork{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.nextID++
	work := processInstanceBulkWork{
		id:        t.nextID,
		key:       key,
		phase:     t.phase,
		startedAt: time.Now(),
	}
	t.inFlight[work.id] = work
	return work
}

func (t *processInstanceBulkProgressTracker) Done(work processInstanceBulkWork) {
	if t == nil || work.id == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.inFlight, work.id)
}

func (t *processInstanceBulkProgressTracker) Oldest(now time.Time, limit int) []processInstanceBulkWork {
	if t == nil || limit <= 0 {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	items := make([]processInstanceBulkWork, 0, len(t.inFlight))
	for _, item := range t.inFlight {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].startedAt.Before(items[j].startedAt)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	for i := range items {
		if items[i].startedAt.After(now) {
			items[i].startedAt = now
		}
	}
	return items
}

func logOldestProcessInstanceBulkWork(log *slog.Logger, action string, tracker *processInstanceBulkProgressTracker, unchangedTicks int) {
	if log == nil || tracker == nil || processInstanceBulkStallProgressThreshold <= 0 || unchangedTicks < processInstanceBulkStallProgressThreshold {
		return
	}
	now := time.Now()
	items := tracker.Oldest(now, 3)
	if len(items) == 0 {
		log.Info(fmt.Sprintf("pi %s progress unchanged; no root completed for %d progress interval(s)", action, unchangedTicks+1))
		return
	}
	for i, item := range items {
		elapsed := now.Sub(item.startedAt).Round(time.Second)
		prefix := "slow root"
		if i > 0 {
			prefix = "also in flight"
		}
		log.Info(fmt.Sprintf("pi %s %s; root %s, phase %s, elapsed %s, no root completed for %d progress interval(s)", action, prefix, item.key, item.phase, elapsed, unchangedTicks+1))
	}
}

func actionProgressPhase(action string) string {
	switch action {
	case "create":
		return "create request"
	case "cancel":
		return "cancel request or wait"
	case "delete":
		return "delete request or wait"
	default:
		return action + " request"
	}
}

func reporterTotals(items []d.Reporter) (total, oks, noks int) {
	for _, item := range items {
		if item.Ok {
			oks++
		}
	}
	total = len(items)
	noks = total - oks
	return total, oks, noks
}

func hasStatusCode(items []d.Reporter, statusCode int) bool {
	for _, item := range items {
		if item.StatusCode == statusCode {
			return true
		}
	}
	return false
}
