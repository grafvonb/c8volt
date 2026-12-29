// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package ops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/grafvonb/c8volt/config"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/internal/services/httpc"
	jsvc "github.com/grafvonb/c8volt/internal/services/job"
	"github.com/grafvonb/c8volt/internal/services/job/completion"
	pisvc "github.com/grafvonb/c8volt/internal/services/processinstance"
	"github.com/grafvonb/c8volt/testx"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/grafvonb/c8volt/typex"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPurgeSkipListenersCoordinator proves one approved cascade, delayed jobs,
// a stale hit, a post-terminal job and a fresh drain after a positive count.
func TestPurgeSkipListenersCoordinator(t *testing.T) {
	for _, noWait := range []bool{false, true} {
		t.Run(strconv.FormatBool(noWait), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newPurgeListenerFixture(t)
				f.scripts = []purgeListenerRoundFixture{
					{state: d.StateActive},
					{state: d.StateSuspended},
					{state: d.StateActive, jobs: []d.Job{purgeListenerJob("0701", "102", "CREATED"), purgeListenerJob("800", "100", "CREATED")}},
					{state: d.StateActive, jobs: []d.Job{purgeListenerJob("701", "102", "CREATED"), purgeListenerJob("702", "101", "CREATED")}},
					{state: d.StateCompleted, jobs: []d.Job{purgeListenerJob("701", "102", "CREATED"), purgeListenerJob("702", "101", "COMPLETED"), purgeListenerJob("703", "101", "CREATED")}},
					{state: d.StateCanceled, jobs: []d.Job{purgeListenerJob("703", "101", "CREATED")}},
					{state: d.StateCanceled},
					{state: d.StateTerminated},
				}
				f.readJob = func(_ context.Context, key string, attempt int) (d.Job, error) {
					if key == "703" {
						return purgeListenerJob(key, "101", "COMPLETED"), nil
					}
					owner := "101"
					if key == "701" {
						owner = "102"
					}
					state := "CREATED"
					if attempt > 1 {
						state = "COMPLETED"
					}
					return purgeListenerJob(key, owner, state), nil
				}
				f.count = func(_ context.Context, n int) (int64, error) {
					if n == 1 {
						return 1, nil
					}
					return 0, nil
				}
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
				defer cancel()
				f.deadline, _ = ctx.Deadline()
				f.scope.Intent.NoWait = noWait
				req := d.AllProcessDefinitionsPurgeRequest{NoWait: noWait, Workers: 2}
				backing := make([]services.CallOption, 2)
				backing[0] = services.WithForce()
				backing[1] = services.WithDryRun()
				opts := backing[:1]
				if noWait {
					opts = append(opts, services.WithNoWait())
					backing[1] = services.WithDryRun()
				}

				out, err := f.svc.coordinatePurgeCancellationListeners(ctx, f.scope, req, opts...)
				require.NoError(t, err)
				require.True(t, services.ApplyCallOptions(backing).DryRun)
				require.Equal(t, d.OpsWorkflowStepStatusConfirmed, out.report.Status)
				require.Equal(t, 1, out.report.RootCount)
				require.Equal(t, 2, out.report.InstanceCount)
				require.Equal(t, 8, out.report.Rounds)
				require.Equal(t, 2, out.report.AttemptedCount)
				require.Equal(t, 2, out.report.AcceptedCount)
				require.Equal(t, 3, out.report.ObservedCompletedCount)
				require.Equal(t, []d.PurgeListenerOutcome{
					{JobKey: "701", ProcessInstanceKey: "102", Submission: d.CompletionSubmissionAccepted, Observation: d.CompletionObservationCompleted},
					{JobKey: "702", ProcessInstanceKey: "101", Submission: d.CompletionSubmissionAccepted, Observation: d.CompletionObservationCompleted},
					{JobKey: "703", ProcessInstanceKey: "101", Submission: d.CompletionSubmissionNotSubmitted, Observation: d.CompletionObservationCompleted},
				}, out.report.Items)
				require.Equal(t, []d.PurgeRootOutcome{{
					RootKey: "101", Request: "accepted", StatusCode: http.StatusAccepted, ObservedState: d.StateTerminated, Resolution: "accepted",
				}}, out.report.RootOutcomes)
				require.Equal(t, d.StateTerminated, out.families[0].Items[0].State)
				require.Equal(t, d.StateActive, f.scope.Families[0].Items[0].State)
				require.Equal(t, d.StateActive, f.scope.Families[0].Items[1].State)

				require.Equal(t, []string{
					"cancel 101", "state 101", "state 102", "search",
					"state 101", "state 102", "search",
					"state 101", "state 102", "search", "get 701", "submit 701",
					"state 101", "state 102", "search", "get 701", "get 702", "submit 702",
					"state 101", "state 102", "search", "get 703",
					"state 101", "state 102", "search",
					"state 101", "state 102", "search", "drain 20",
					"state 101", "state 102", "search", "drain 20",
				}, f.orderedCalls())
				require.GreaterOrEqual(t, f.searchTime[1].Sub(f.searchTime[0]), time.Second)
				require.Less(t, time.Now(), f.deadline)
			})
		})
	}
}

// TestPurgeSkipListenersCoordinatorFailures exercises blockers at each gate and
// verifies that a partial listener report never grants permission to delete.
func TestPurgeSkipListenersCoordinatorFailures(t *testing.T) {
	for _, tc := range []struct {
		name      string
		want      error
		blocker   string
		lastCalls []string
		rounds    int
		prepare   func(*purgeListenerFixture)
	}{
		{name: "root reject", want: d.ErrConflict, blocker: "root_cancellation", lastCalls: []string{"cancel 101"},
			prepare: func(f *purgeListenerFixture) {
				f.cancelRoot = func(context.Context, string) (d.CancelResponse, error) { return d.CancelResponse{StatusCode: 409}, nil }
			}},
		{name: "root denied", want: d.ErrForbidden, blocker: "root_cancellation", lastCalls: []string{"cancel 101"},
			prepare: func(f *purgeListenerFixture) {
				f.cancelRoot = func(context.Context, string) (d.CancelResponse, error) { return d.CancelResponse{}, d.ErrForbidden }
			}},
		{name: "root interrupted", want: context.Canceled, blocker: "root_cancellation", lastCalls: []string{"cancel 101"},
			prepare: func(f *purgeListenerFixture) {
				f.cancelRoot = func(context.Context, string) (d.CancelResponse, error) { f.interrupt(); return d.CancelResponse{}, nil }
			}},
		{name: "root expiry", want: context.DeadlineExceeded, blocker: "root_cancellation", lastCalls: []string{"cancel 101"},
			prepare: func(f *purgeListenerFixture) {
				f.cancelRoot = func(ctx context.Context, _ string) (d.CancelResponse, error) {
					<-ctx.Done()
					return d.CancelResponse{Ok: true}, nil
				}
			}},
		{name: "state denied", want: d.ErrForbidden, blocker: "instance_state", lastCalls: []string{"state 102"},
			prepare: func(f *purgeListenerFixture) {
				f.readState = func(context.Context, *d.ProcessInstance) error { return d.ErrForbidden }
			}},
		{name: "state scope changed", want: d.ErrMalformedResponse, blocker: "instance_state", lastCalls: []string{"state 102"},
			prepare: func(f *purgeListenerFixture) {
				f.readState = func(_ context.Context, row *d.ProcessInstance) error { row.ParentKey = "400"; return nil }
			}},
		{name: "unknown state", want: d.ErrMalformedResponse, blocker: "instance_state", lastCalls: []string{"state 102"},
			prepare: func(f *purgeListenerFixture) { f.scripts[0].state = d.StateUnknown }},
		{name: "unproven absence", want: d.ErrMalformedResponse, blocker: "instance_state", lastCalls: []string{"state 102"},
			prepare: func(f *purgeListenerFixture) { f.scripts[0].state = d.StateAbsent }},
		{name: "state expiry", want: context.DeadlineExceeded, blocker: "instance_state", lastCalls: []string{"state 102"},
			prepare: func(f *purgeListenerFixture) {
				f.readState = func(ctx context.Context, _ *d.ProcessInstance) error { <-ctx.Done(); return nil }
			}},
		{name: "failed later page", want: d.ErrForbidden, blocker: "listener_search", lastCalls: []string{"search page 2"},
			prepare: func(f *purgeListenerFixture) {
				f.scripts[0].jobs = []d.Job{purgeListenerJob("701", "102", "CREATED")}
				f.scripts[0].pageErr = d.ErrForbidden
			}},
		{name: "search expiry", want: context.DeadlineExceeded, blocker: "listener_search", lastCalls: []string{"search"},
			prepare: func(f *purgeListenerFixture) { f.scripts[0].beforeSearch = func(ctx context.Context) { <-ctx.Done() } }},
		{name: "wrong tenant in tenantless search", want: d.ErrPrecondition, blocker: "listener_completion", lastCalls: []string{"search"}, rounds: 1,
			prepare: func(f *purgeListenerFixture) {
				f.scope.Intent.Tenant = ""
				foreign := purgeListenerJob("701", "102", "CREATED")
				foreign.TenantId = "foreign"
				f.scripts[0].jobs = []d.Job{foreign}
			}},
		{name: "count error", want: d.ErrForbidden, blocker: "definition_drain", lastCalls: []string{"drain 20"}, rounds: 1,
			prepare: func(f *purgeListenerFixture) {
				f.count = func(context.Context, int) (int64, error) { return 0, d.ErrForbidden }
			}},
		{name: "count expiry", want: context.DeadlineExceeded, blocker: "definition_drain", lastCalls: []string{"drain 20"}, rounds: 1,
			prepare: func(f *purgeListenerFixture) {
				f.count = func(ctx context.Context, _ int) (int64, error) { <-ctx.Done(); return 0, nil }
			}},
		{name: "positive count at timeout", want: context.DeadlineExceeded, blocker: "definition_drain", lastCalls: []string{"drain 20"}, rounds: 2,
			prepare: func(f *purgeListenerFixture) { f.count = func(context.Context, int) (int64, error) { return 1, nil } }},
		{name: "active family at timeout", want: context.DeadlineExceeded, blocker: "instance_state", lastCalls: []string{"search"}, rounds: 2,
			prepare: func(f *purgeListenerFixture) { f.scripts[0].state = d.StateActive }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newPurgeListenerFixture(t)
				tc.prepare(f)
				ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
				defer cancel()
				ctx, f.interrupt = context.WithCancel(ctx)
				defer f.interrupt()
				f.deadline, _ = ctx.Deadline()
				out, err := f.svc.coordinatePurgeCancellationListeners(ctx, f.scope, d.AllProcessDefinitionsPurgeRequest{Workers: 2})
				require.ErrorIs(t, err, tc.want)
				require.Equal(t, d.OpsWorkflowStepStatusBlocked, out.report.Status)
				require.Equal(t, tc.blocker, out.report.Blocker)
				require.Equal(t, tc.rounds, out.report.Rounds)
				require.Zero(t, out.report.AttemptedCount)
				require.Nil(t, out.families)
				require.True(t, slices.Equal(tc.lastCalls, f.orderedCalls()[len(f.calls)-len(tc.lastCalls):]), f.calls)
			})
		})
	}
}

// TestPurgeSkipListenersRootPrecheck proves both supported adapters accept an
// approved root or its terminal precheck and refuse changed root identity.
func TestPurgeSkipListenersRootPrecheck(t *testing.T) {
	for _, version := range []toolx.CamundaVersion{toolx.V89, toolx.V810} {
		for _, tc := range []struct {
			name, key, parent, tenant, state string
			wantErr                          error
			submits                          bool
		}{
			{name: "active", key: "101", tenant: "tenant", state: "ACTIVE", submits: true},
			{name: "terminal", key: "101", tenant: "tenant", state: "COMPLETED"},
			{name: "absent"},
			{name: "changed parent", key: "101", parent: "501", tenant: "tenant", state: "ACTIVE", wantErr: d.ErrMalformedResponse},
			{name: "changed key", key: "102", tenant: "tenant", state: "ACTIVE", wantErr: d.ErrMalformedResponse},
			{name: "changed tenant", key: "101", tenant: "other", state: "COMPLETED", wantErr: d.ErrMalformedResponse},
		} {
			t.Run(string(version)+"/"+tc.name, func(t *testing.T) {
				var calls testx.SafeSlice[string]
				server := testx.NewIPv4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					call := r.Method + " " + r.URL.Path
					calls.Append(call)
					switch call {
					case "GET /process-instances/101":
						if tc.key == "" {
							http.Error(w, "missing", http.StatusNotFound)
							return
						}
						w.Header().Set("Content-Type", "application/json")
						fmt.Fprintf(w, `{"processInstanceKey":%q,"processDefinitionKey":"10","tenantId":%q,"state":%q,"parentProcessInstanceKey":%q}`, tc.key, tc.tenant, tc.state, tc.parent)
					case "POST /process-instances/101/cancellation":
						w.WriteHeader(http.StatusAccepted)
					default:
						t.Errorf("unexpected request %s", call)
						http.Error(w, "unexpected request", http.StatusInternalServerError)
					}
				}))
				cfg := config.New()
				cfg.App.CamundaVersion = version
				cfg.APIs.Camunda.BaseURL = server.URL
				log := slog.New(slog.NewTextHandler(io.Discard, nil))
				api, err := pisvc.New(cfg, server.Client(), log)
				require.NoError(t, err)
				roots := map[string]d.ProcessInstance{"101": {Key: "101", ProcessDefinitionKey: "10", TenantId: "tenant"}}
				response, _, err := api.CancelProcessInstance(t.Context(), "101", services.WithNoWait(), func(cfg *services.CallCfg) {
					cfg.PurgeCancellationRoots = roots
				})
				if tc.wantErr != nil {
					require.ErrorIs(t, err, tc.wantErr)
				} else {
					require.NoError(t, err)
					require.True(t, response.Ok)
				}
				want := []string{"GET /process-instances/101"}
				if tc.submits {
					want = append(want, "POST /process-instances/101/cancellation")
				}
				require.Equal(t, want, calls.Snapshot())
			})
		}
	}
}

// TestPurgeSkipListenersRootReportsRejectMissingEvidence protects the gate from
// missing callbacks, zero worker slots and duplicate results.
func TestPurgeSkipListenersRootReportsRejectMissingEvidence(t *testing.T) {
	t.Parallel()
	roots := typex.Keys{"101", "103"}
	first := pisvc.RootCancellationResult{RootKey: roots[0], OperationStarted: true, PostAttempted: true, Reporter: d.Reporter{Key: roots[0], Ok: true, StatusCode: 202}}
	for _, results := range [][]pisvc.RootCancellationResult{{first}, {first, {RootKey: roots[1]}}, {first, first}} {
		run := new(purgeCancellationRun)
		err := new(Service).reconcilePurgeCancellationRoots(t.Context(), roots, map[string]d.ProcessInstance{roots[0]: {Key: roots[0]}}, results, nil, run)
		require.ErrorIs(t, err, d.ErrMalformedResponse)
		require.Equal(t, []d.PurgeRootOutcome{
			{RootKey: roots[0], Request: "accepted", StatusCode: 202, Resolution: "accepted"},
			{RootKey: roots[1], Request: "not_started", Resolution: "blocked", Reason: "missing_result"},
		}, run.evidence.report.RootOutcomes)
	}
}

// TestPurgeSkipListenersReconciliationRejectsUnprovenRoots checks that only a
// marked POST and an admissible exact-key observation can reach listener work.
func TestPurgeSkipListenersReconciliationRejectsUnprovenRoots(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		status       int
		cause, extra error
		unmarked     bool
		state        d.State
		read         func(*d.ProcessInstance) error
	}{
		{name: "409 suspended", status: 409, cause: d.ErrConflict, reason: "root_not_stopped", state: d.StateSuspended},
		{name: "409 unknown", status: 409, cause: d.ErrConflict, extra: d.ErrMalformedResponse, reason: "observation_failed", state: d.StateUnknown},
		{name: "409 identity change", status: 409, cause: d.ErrConflict, extra: d.ErrMalformedResponse, reason: "observation_failed",
			read: func(row *d.ProcessInstance) error { row.TenantId = "different"; return nil }},
		{name: "409 unreadable", status: 409, cause: d.ErrConflict, extra: d.ErrForbidden, reason: "observation_failed",
			read: func(*d.ProcessInstance) error { return d.ErrForbidden }},
		{name: "GET 404", status: 404, cause: d.ErrNotFound, unmarked: true, reason: "cancellation_failed"},
		{name: "non-POST 409", status: 409, cause: d.ErrConflict, unmarked: true, reason: "cancellation_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPurgeListenerFixture(t)
			f.scripts[0].state = tc.state
			if tc.read != nil {
				f.readState = func(_ context.Context, row *d.ProcessInstance) error { return tc.read(row) }
			}
			cause := httpc.WithHTTPStatus(tc.cause, tc.status)
			resp := d.CancelResponse{}
			if !tc.unmarked {
				resp.PostAttempted = true
				cause = common.MarkPurgeRootCancellationRequestFailure("101", cause)
			}
			f.cancelRoot = func(context.Context, string) (d.CancelResponse, error) { return resp, cause }
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			f.deadline, _ = ctx.Deadline()
			out, err := f.svc.coordinatePurgeCancellationListeners(ctx, f.scope, d.AllProcessDefinitionsPurgeRequest{Workers: 1, NoWait: true})
			require.ErrorIs(t, err, cause)
			if tc.extra != nil {
				require.ErrorIs(t, err, tc.extra)
			}
			require.Nil(t, out.families)
			require.Equal(t, "root_cancellation", out.report.Blocker)
			want := d.PurgeRootOutcome{RootKey: "101", Request: "failed", Resolution: "blocked", Reason: tc.reason}
			calls := []string{"cancel 101"}
			if !tc.unmarked {
				want.StatusCode = tc.status
				calls = append(calls, "state 101")
			}
			if tc.extra == nil && !tc.unmarked {
				want.ObservedState = tc.state
			}
			require.Equal(t, []d.PurgeRootOutcome{want}, out.report.RootOutcomes)
			require.Equal(t, calls, f.orderedCalls())
		})
	}
}

// TestPurgeSkipListenersReconciliationRetainsExactAbsence verifies that a
// cancellation POST 404 followed by an exact-key absence remains already stopped.
func TestPurgeSkipListenersReconciliationRetainsExactAbsence(t *testing.T) {
	f := newPurgeListenerFixture(t)
	f.readState = func(_ context.Context, row *d.ProcessInstance) error {
		if row.Key == "101" {
			return d.ErrNotFound
		}
		return nil
	}
	cause := common.MarkPurgeRootCancellationRequestFailure("101", httpc.WithHTTPStatus(d.ErrNotFound, http.StatusNotFound))
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	f.deadline, _ = ctx.Deadline()
	out, err := f.svc.reconcilePurgeCancellationRoot(ctx, f.scope.Families[0].Items[0], pisvc.RootCancellationResult{
		RootKey: "101", PostAttempted: true, Reporter: d.Reporter{Key: "101", StatusCode: http.StatusNotFound},
		RequestError: cause, RequestProvenance: &common.PurgeRootCancellationRequestFailure{RootKey: "101", StatusCode: http.StatusNotFound},
	}, nil)
	require.NoError(t, err)
	require.Equal(t, d.PurgeRootOutcome{RootKey: "101", Request: d.PurgeRootFailed, StatusCode: http.StatusNotFound,
		ObservedState: d.StateAbsent, Resolution: d.PurgeRootAlreadyStopped}, out)
	require.Equal(t, []string{"state 101"}, f.orderedCalls())
}

// TestPurgeSkipListenersDefinitiveRootFailureKeepsFailFast verifies that a
// reconcilable first failure does not hide an ordinary second root failure.
func TestPurgeSkipListenersDefinitiveRootFailureKeepsFailFast(t *testing.T) {
	f := newPurgeListenerFixture(t)
	for _, key := range []string{"103", "104"} {
		f.scope.Families = append(f.scope.Families, d.ProcessInstanceMutationFamily{
			RootKey: key, Keys: typex.Keys{key}, Items: []d.ProcessInstance{{Key: key, ProcessDefinitionKey: "20", TenantId: "tenant"}},
		})
	}
	f.scripts[0].state = d.StateActive
	conflict := common.MarkPurgeRootCancellationRequestFailure("101", httpc.WithHTTPStatus(d.ErrConflict, 409))
	f.cancelRoot = func(_ context.Context, key string) (d.CancelResponse, error) {
		if key == "101" {
			return d.CancelResponse{PostAttempted: true}, conflict
		}
		return d.CancelResponse{PostAttempted: true, StatusCode: 403}, d.ErrForbidden
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	f.deadline, _ = ctx.Deadline()
	out, err := f.svc.coordinatePurgeCancellationListeners(ctx, f.scope, d.AllProcessDefinitionsPurgeRequest{Workers: 1, FailFast: true})
	require.ErrorIs(t, err, d.ErrForbidden)
	require.ErrorIs(t, err, conflict)
	require.Equal(t, "root_cancellation", out.report.Blocker)
	require.Equal(t, []d.PurgeRootOutcome{
		{RootKey: "101", Request: "failed", StatusCode: 409, ObservedState: d.StateActive, Resolution: "unresolved"},
		{RootKey: "103", Request: "failed", StatusCode: 403, Resolution: "blocked", Reason: "cancellation_failed"},
		{RootKey: "104", Request: "not_started", Resolution: "blocked", Reason: "missing_result"},
	}, out.report.RootOutcomes)
	require.Equal(t, []string{"cancel 101", "cancel 103", "state 101"}, f.orderedCalls())
}

// TestPurgeSkipListenersCoordinatorReconcilesMixedRoots proves that a late job
// after active 404 and 409 responses keeps the separate accepted outcome.
func TestPurgeSkipListenersCoordinatorReconcilesMixedRoots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newPurgeListenerFixture(t)
		for _, key := range []string{"103", "104"} {
			f.scope.Families = append(f.scope.Families, d.ProcessInstanceMutationFamily{
				RootKey: key, Keys: typex.Keys{key}, Items: []d.ProcessInstance{{Key: key, ProcessDefinitionKey: "20", TenantId: "tenant", State: d.StateActive}},
			})
		}
		f.cancelRoot = func(_ context.Context, key string) (d.CancelResponse, error) {
			switch key {
			case "101":
				return d.CancelResponse{PostAttempted: true}, common.MarkPurgeRootCancellationRequestFailure(key, httpc.WithHTTPStatus(d.ErrNotFound, 404))
			case "103":
				return d.CancelResponse{PostAttempted: true}, common.MarkPurgeRootCancellationRequestFailure(key, httpc.WithHTTPStatus(d.ErrConflict, 409))
			default:
				return d.CancelResponse{PostAttempted: true, Ok: true, StatusCode: 202}, nil
			}
		}
		f.scripts = []purgeListenerRoundFixture{
			{state: d.StateActive},
			{state: d.StateActive, jobs: []d.Job{purgeListenerJob("701", "103", "CREATED")}},
			{state: d.StateCanceled, jobs: []d.Job{purgeListenerJob("701", "103", "CREATED")}},
			{state: d.StateCanceled},
		}
		f.readJob = func(_ context.Context, key string, attempt int) (d.Job, error) {
			state := "CREATED"
			if attempt > 1 {
				state = "COMPLETED"
			}
			return purgeListenerJob(key, "103", state), nil
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		f.deadline, _ = ctx.Deadline()
		out, err := f.svc.coordinatePurgeCancellationListeners(ctx, f.scope, d.AllProcessDefinitionsPurgeRequest{Workers: 1, FailFast: true, NoWait: true})
		require.NoError(t, err)
		require.Equal(t, []d.PurgeRootOutcome{
			{RootKey: "101", Request: "failed", StatusCode: 404, ObservedState: d.StateCanceled, Resolution: "already_stopped"},
			{RootKey: "103", Request: "failed", StatusCode: 409, ObservedState: d.StateCanceled, Resolution: "already_stopped"},
			{RootKey: "104", Request: "accepted", StatusCode: 202, ObservedState: d.StateCanceled, Resolution: "accepted"},
		}, out.report.RootOutcomes)
		require.Equal(t, 4, out.report.Rounds)
		require.Equal(t, 1, out.report.AttemptedCount)
		require.Equal(t, 1, out.report.ObservedCompletedCount)
		require.Len(t, out.families, 3)
		require.Equal(t, []string{
			"cancel 101", "cancel 103", "cancel 104", "state 101", "state 103",
			"state 101", "state 102", "state 103", "state 104", "search",
			"state 101", "state 102", "state 103", "state 104", "search", "get 701", "submit 701",
			"state 101", "state 102", "state 103", "state 104", "search", "get 701",
			"state 101", "state 102", "state 103", "state 104", "search", "drain 20",
		}, f.orderedCalls())
	})
}

// TestPurgeSkipListenersCoordinatorBoundsStateWorkers checks the round uses the
// requested concurrency even when many members share one root.
func TestPurgeSkipListenersCoordinatorBoundsStateWorkers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newPurgeListenerFixture(t)
		var active, maxActive atomic.Int32
		f.readState = func(_ context.Context, _ *d.ProcessInstance) error {
			count := active.Add(1)
			for previous := maxActive.Load(); count > previous && !maxActive.CompareAndSwap(previous, count); previous = maxActive.Load() {
			}
			time.Sleep(time.Millisecond)
			active.Add(-1)
			return nil
		}
		f.deadline = time.Now().Add(time.Minute)
		ctx, cancel := context.WithDeadline(t.Context(), f.deadline)
		defer cancel()
		family := &f.scope.Families[0]
		for i := 103; i <= 107; i++ {
			family.Items = append(family.Items, d.ProcessInstance{Key: strconv.Itoa(i), ParentKey: "101", ProcessDefinitionKey: "20", TenantId: "tenant"})
		}
		run := purgeCancellationRun{members: slices.Clone(family.Items), workers: 2}
		stopped, err := f.svc.observePurgeCancellationMembers(ctx, &run)
		require.NoError(t, err)
		require.True(t, stopped)
		require.EqualValues(t, 2, maxActive.Load())
		require.Len(t, f.calls, 7)
	})
}

// TestPurgeSkipListenersCoordinatorOutcomes exercises ordinary reconciliation,
// fail-fast, terminal prechecks and an accepted job disappearing without proof.
func TestPurgeSkipListenersCoordinatorOutcomes(t *testing.T) {
	lostResponse := errors.New("lost response")
	for _, tc := range []struct {
		name        string
		submission  d.CompletionSubmissionStatus
		submitErr   error
		observation string
		readErr     error
		changeOwner bool
		want        error
		proof       d.CompletionObservationStatus
	}{
		{name: "conflict with proof", submission: d.CompletionSubmissionRejected, submitErr: d.ErrConflict, observation: "COMPLETED", proof: d.CompletionObservationCompleted},
		{name: "conflict without proof", submission: d.CompletionSubmissionRejected, submitErr: d.ErrConflict, observation: "CREATED", want: d.ErrConflict, proof: d.CompletionObservationNotCompleted},
		{name: "lost response with proof", submission: d.CompletionSubmissionUncertain, submitErr: lostResponse, observation: "COMPLETED", proof: d.CompletionObservationCompleted},
		{name: "lost response without proof", submission: d.CompletionSubmissionUncertain, submitErr: lostResponse, readErr: d.ErrNotFound, want: lostResponse, proof: d.CompletionObservationMissing},
		{name: "accepted then missing", submission: d.CompletionSubmissionAccepted, readErr: d.ErrNotFound, want: context.DeadlineExceeded, proof: d.CompletionObservationMissing},
		{name: "accepted then denied", submission: d.CompletionSubmissionAccepted, readErr: d.ErrForbidden, want: d.ErrForbidden, proof: d.CompletionObservationUnreadable},
		{name: "accepted then changed owner", submission: d.CompletionSubmissionAccepted, observation: "COMPLETED", changeOwner: true, want: d.ErrPrecondition, proof: d.CompletionObservationUnreadable},
		{name: "accepted then other terminal", submission: d.CompletionSubmissionAccepted, observation: "CANCELED", want: d.ErrPrecondition, proof: d.CompletionObservationNotCompleted},
		{name: "expiry during submission", submission: d.CompletionSubmissionAccepted, want: context.DeadlineExceeded, proof: d.CompletionObservationSkipped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newPurgeListenerFixture(t)
				f.scripts = []purgeListenerRoundFixture{
					{state: d.StateCompleted, jobs: []d.Job{purgeListenerJob("701", "102", "CREATED")}},
					{state: d.StateCompleted},
				}
				f.cancelRoot = func(context.Context, string) (d.CancelResponse, error) {
					return d.CancelResponse{Ok: true, StatusCode: http.StatusOK}, nil
				}
				f.readState = func(_ context.Context, row *d.ProcessInstance) error {
					if row.Key == "101" {
						return d.ErrNotFound
					}
					return nil
				}
				f.readJob = func(_ context.Context, key string, attempt int) (d.Job, error) {
					if attempt == 1 {
						return purgeListenerJob(key, "102", "CREATED"), nil
					}
					owner := "102"
					if tc.changeOwner {
						owner = "101"
					}
					return purgeListenerJob(key, owner, tc.observation), tc.readErr
				}
				f.submit = func(ctx context.Context, _ d.Job) (d.CompletionSubmission, error) {
					if tc.proof == d.CompletionObservationSkipped {
						<-ctx.Done()
					}
					return d.CompletionSubmission{Status: tc.submission, HTTPStatus: new(http.StatusConflict)}, tc.submitErr
				}
				ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
				defer cancel()
				f.deadline, _ = ctx.Deadline()
				out, err := f.svc.coordinatePurgeCancellationListeners(ctx, f.scope, d.AllProcessDefinitionsPurgeRequest{NoWait: true, Workers: 1}, services.WithNoWait())
				if tc.want == nil {
					require.NoError(t, err)
					require.Equal(t, d.StateAbsent, out.families[0].Items[0].State)
					require.Equal(t, 1, out.report.ObservedCompletedCount)
				} else {
					require.ErrorIs(t, err, tc.want)
					require.Equal(t, d.OpsWorkflowStepStatusBlocked, out.report.Status)
					require.NotContains(t, f.calls, "drain 20")
				}
				require.Equal(t, 1, out.report.AttemptedCount)
				require.Equal(t, 1, countPurgeListenerCall(f.calls, "submit 701"))
				require.Len(t, out.report.Items, 1)
				require.Equal(t, tc.submission, out.report.Items[0].Submission)
				require.Equal(t, tc.proof, out.report.Items[0].Observation)
			})
		})
	}
}

// TestPurgeSkipListenersCoordinatorPartial retains successful predecessors,
// rejected attempts, and unstarted selections from the same fail-fast round.
func TestPurgeSkipListenersCoordinatorPartial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newPurgeListenerFixture(t)
		f.scripts[0].jobs = []d.Job{
			purgeListenerJob("701", "102", "CREATED"),
			purgeListenerJob("702", "102", "CREATED"),
			purgeListenerJob("703", "102", "CREATED"),
		}
		f.submit = func(_ context.Context, job d.Job) (d.CompletionSubmission, error) {
			if job.Key == "702" {
				return d.CompletionSubmission{Status: d.CompletionSubmissionRejected}, d.ErrForbidden
			}
			return d.CompletionSubmission{Status: d.CompletionSubmissionAccepted}, nil
		}
		f.deadline = time.Now().Add(10 * time.Minute)
		out, err := f.svc.coordinatePurgeCancellationListeners(t.Context(), f.scope, d.AllProcessDefinitionsPurgeRequest{Workers: 1, FailFast: true})
		require.ErrorIs(t, err, d.ErrForbidden)
		require.Equal(t, "listener_completion", out.report.Blocker)
		require.Equal(t, 2, out.report.AttemptedCount)
		require.Equal(t, 1, out.report.AcceptedCount)
		require.Len(t, out.report.Items, 3)
		require.Equal(t, d.CompletionSubmissionAccepted, out.report.Items[0].Submission)
		require.Equal(t, d.CompletionSubmissionRejected, out.report.Items[1].Submission)
		require.Equal(t, d.CompletionSubmissionNotSubmitted, out.report.Items[2].Submission)
		require.Equal(t, string(d.CompletionOutcomeFailFast), out.report.Items[2].Reason)
		require.NotContains(t, f.calls, "get 703")
		require.NotContains(t, f.calls, "drain 20")
	})
}

// purgeListenerRoundFixture scripts only expected observations at each protection gate.
type purgeListenerRoundFixture struct {
	state        d.State
	jobs         []d.Job
	pageErr      error
	beforeSearch func(context.Context)
}

// purgeListenerFixture exercises the real prepare, narrow and execute workflow
// with test-owned ports. The mutex only protects traces written by workers.
type purgeListenerFixture struct {
	t          *testing.T
	svc        *Service
	scope      d.AllProcessDefinitionsPurgeScope
	deadline   time.Time
	mu         sync.Mutex
	calls      []string
	searchTime []time.Time
	scripts    []purgeListenerRoundFixture
	round      int
	drains     int
	reads      map[string]int
	cancelRoot func(context.Context, string) (d.CancelResponse, error)
	interrupt  context.CancelFunc
	readState  func(context.Context, *d.ProcessInstance) error
	readJob    func(context.Context, string, int) (d.Job, error)
	submit     func(context.Context, d.Job) (d.CompletionSubmission, error)
	count      func(context.Context, int) (int64, error)
}

// newPurgeListenerFixture models a root and a child under different definitions.
func newPurgeListenerFixture(t *testing.T) *purgeListenerFixture {
	f := &purgeListenerFixture{t: t, reads: make(map[string]int), scripts: []purgeListenerRoundFixture{{state: d.StateCompleted}}}
	f.scope = d.AllProcessDefinitionsPurgeScope{
		Intent:     d.AllProcessDefinitionsPurgeIntent{Tenant: "tenant", Force: true, SkipListeners: true},
		DeletePlan: d.AllProcessDefinitionsPurgeDeletePlan{Items: []d.DeleteProcessDefinitionPlanItem{{Key: "20", TenantId: "tenant"}}},
		Families: []d.ProcessInstanceMutationFamily{{RootKey: "101", Keys: typex.Keys{"101", "102"}, Items: []d.ProcessInstance{
			{Key: "101", ProcessDefinitionKey: "10", TenantId: "tenant", State: d.StateActive},
			{Key: "102", ParentKey: "101", ProcessDefinitionKey: "20", TenantId: "tenant", State: d.StateActive},
		}}},
	}
	f.svc = &Service{
		log: slog.Default(),
		piAPI: purgeListenerInstancePort{fixture: f, stubProcessInstanceAPI: stubProcessInstanceAPI{
			cancelProcessInstance: func(ctx context.Context, key string, opts ...services.CallOption) (d.CancelResponse, []d.ProcessInstance, error) {
				f.record(ctx, "cancel "+key)
				cfg := services.ApplyCallOptions(opts)
				assert.True(t, cfg.NoWait)
				assert.False(t, cfg.Force)
				assert.False(t, cfg.NoStateCheck)
				assert.False(t, cfg.DryRun)
				if f.cancelRoot != nil {
					result, err := f.cancelRoot(ctx, key)
					return result, nil, err
				}
				return d.CancelResponse{Ok: true, PostAttempted: true, StatusCode: http.StatusAccepted}, nil, nil
			},
		}},
		pdAPI: stubProcessDefinitionAPI{
			getProcessDefinition: func(ctx context.Context, key string, opts ...services.CallOption) (d.ProcessDefinition, error) {
				f.record(ctx, "drain "+key)
				cfg := services.ApplyCallOptions(opts)
				assert.False(t, cfg.NoWait)
				assert.True(t, cfg.WithStat)
				f.drains++
				var count int64
				var err error
				if f.count != nil {
					count, err = f.count(ctx, f.drains)
				}
				return d.ProcessDefinition{Key: key, TenantId: "tenant", Statistics: &d.ProcessDefinitionStatistics{
					SuspendedCountSupported: true, Unfinished: &count,
				}}, err
			},
		},
		jobAPI: purgeListenerJobPort{fixture: f},
	}
	return f
}

// record retains causal order and verifies that all stages inherit the cancellation deadline.
func (f *purgeListenerFixture) record(ctx context.Context, label string) {
	deadline, ok := ctx.Deadline()
	assert.True(f.t, ok, label)
	assert.Equal(f.t, f.deadline, deadline, label)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, label)
}

// orderedCalls normalizes only the relative order of concurrent family reads.
func (f *purgeListenerFixture) orderedCalls() []string {
	calls := slices.Clone(f.calls)
	for i := 1; i < len(calls); i++ {
		if calls[i-1] == "state 102" && calls[i] == "state 101" {
			calls[i-1], calls[i] = calls[i], calls[i-1]
		}
	}
	return calls
}

// countPurgeListenerCall counts intentional requests for an individual key.
func countPurgeListenerCall(calls []string, name string) int {
	var count int
	for _, call := range calls {
		if call == name {
			count++
		}
	}
	return count
}

// purgeListenerInstancePort supplies state-only observations of approved members.
type purgeListenerInstancePort struct {
	stubProcessInstanceAPI
	fixture *purgeListenerFixture
}

// GetProcessInstanceStateByKey records each exact key and makes state advance by round.
func (p purgeListenerInstancePort) GetProcessInstanceStateByKey(ctx context.Context, key string, opts ...services.CallOption) (d.State, d.ProcessInstance, error) {
	f := p.fixture
	f.record(ctx, "state "+key)
	assert.False(f.t, services.ApplyCallOptions(opts).NoWait)
	for _, family := range f.scope.Families {
		for _, row := range family.Items {
			if row.Key != key {
				continue
			}
			row.State = f.scripts[min(f.round, len(f.scripts)-1)].state
			var err error
			if f.readState != nil {
				err = f.readState(ctx, &row)
			}
			return row.State, row, err
		}
	}
	return d.StateUnknown, d.ProcessInstance{}, d.ErrNotFound
}

// purgeListenerJobPort exercises real job proof and one-shot submission logic.
type purgeListenerJobPort struct {
	jsvc.API
	fixture *purgeListenerFixture
}

// PrepareJobCompletionBatch replays complete searches or a failure after the first page.
func (p purgeListenerJobPort) PrepareJobCompletionBatch(ctx context.Context, req d.CompletionRequest, opts ...services.CallOption) (d.PreparedCompletionBatch, error) {
	f := p.fixture
	f.record(ctx, "search")
	assert.False(f.t, services.ApplyCallOptions(opts).NoWait)
	var approved []string
	for _, family := range f.scope.Families {
		approved = append(approved, family.Keys...)
	}
	assert.ElementsMatch(f.t, approved, req.Selection.ProcessScope.Keys)
	assert.Nil(f.t, req.Selection.ProcessScope.Search)
	assert.Zero(f.t, req.Selection.Limit)
	assert.Zero(f.t, req.Selection.BatchSize)
	assert.Nil(f.t, req.Variables)
	assert.Nil(f.t, req.SetBusinessID)
	script := f.scripts[min(f.round, len(f.scripts)-1)]
	f.searchTime = append(f.searchTime, time.Now())
	f.round++
	return completion.Prepare(ctx, req, f.scope.Intent.Tenant, config.BackoffConfig{}, completion.ReadPorts{
		ResolveScope: func(_ context.Context, query d.JobSearchQuery, _ ...services.CallOption) (*d.CompiledJobScope, error) {
			return &d.CompiledJobScope{Strategy: d.JobScopeNative, Request: query.ProcessScope.Clone(),
				InstanceKeys: slices.Clone(query.ProcessScope.Keys), DiscoveryTenant: f.scope.Intent.Tenant}, nil
		},
		Search: func(ctx context.Context, _ d.JobSearchQuery, page d.JobPageRequest, _ ...services.CallOption) (d.JobSearchPage, error) {
			if script.beforeSearch != nil {
				script.beforeSearch(ctx)
			}
			if page.After != "" {
				f.record(ctx, "search page 2")
				return d.JobSearchPage{}, script.pageErr
			}
			state := d.ProcessInstanceOverflowStateNoMore
			cursor := ""
			if script.pageErr != nil {
				state = d.ProcessInstanceOverflowStateHasMore
				cursor = "next"
			}
			n := int32(len(script.jobs))
			return d.JobSearchPage{Request: page, Items: script.jobs, RawItemCount: n, NextFrom: n, OverflowState: state, EndCursor: cursor}, nil
		},
	}, opts...)
}

// ExecuteJobCompletionBatch uses normal reconciliation with a short local backoff.
func (p purgeListenerJobPort) ExecuteJobCompletionBatch(ctx context.Context, batch d.PreparedCompletionBatch, workers int, opts ...services.CallOption) (d.CompletionBatchReport, error) {
	f := p.fixture
	assert.False(f.t, services.ApplyCallOptions(opts).NoWait)
	// Use a longer timeout so reconciliation inherits the shared cancellation deadline.
	backoff := config.BackoffConfig{Timeout: 11 * time.Minute, InitialDelay: time.Millisecond, MaxRetries: 2}
	return completion.Execute(ctx, batch, f.scope.Intent.Tenant, backoff, completion.ExecutionPorts{
		Get: p.GetJob,
		Submit: func(ctx context.Context, job d.Job, payload d.CompletionPayload) (d.CompletionSubmission, error) {
			f.record(ctx, "submit "+job.Key)
			assert.Equal(f.t, d.CompletionPayload{}, payload)
			if f.submit != nil {
				return f.submit(ctx, job)
			}
			return d.CompletionSubmission{Status: d.CompletionSubmissionAccepted}, nil
		},
	}, workers, opts...)
}

// GetJob supplies the exact read for prechecks, reconciliation and unresolved acceptance.
func (p purgeListenerJobPort) GetJob(ctx context.Context, key string, opts ...services.CallOption) (d.Job, error) {
	f := p.fixture
	f.record(ctx, "get "+key)
	assert.False(f.t, services.ApplyCallOptions(opts).NoWait)
	f.mu.Lock()
	f.reads[key]++
	attempt := f.reads[key]
	f.mu.Unlock()
	if f.readJob != nil {
		return f.readJob(ctx, key, attempt)
	}
	return purgeListenerJob(key, "102", "CREATED"), nil
}

// purgeListenerJob returns a cancellation listener with the chosen observed state.
func purgeListenerJob(key, owner, state string) d.Job {
	return d.Job{Key: key, ProcessInstanceKey: owner, State: state, TenantId: "tenant", Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"}
}
