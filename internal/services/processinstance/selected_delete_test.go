// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package processinstance

import (
	"context"
	"errors"
	"net/http"
	"testing"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/typex"
	"github.com/stretchr/testify/require"
)

// selectedDeleteAPI rejects recursive deletion by leaving that embedded method unset.
type selectedDeleteAPI struct {
	*selectedCancelAPI
	deleted []string
	failKey string
}

// purgeHistoryPort records exact requests and leaves rediscovery and cancellation unsupported.
type purgeHistoryPort struct {
	API
	exact func(context.Context, string, ...services.CallOption) (d.DeleteResponse, error)
}

// DeleteProcessInstanceExact forwards each reviewed key to the test script.
func (p purgeHistoryPort) DeleteProcessInstanceExact(ctx context.Context, key string, opts ...services.CallOption) (d.DeleteResponse, error) {
	return p.exact(ctx, key, opts...)
}

// TestPurgeSkipListenersHistoryDeletion covers postorder across absent nodes,
// whole-graph validation, and partial dispatch with cancellation or conflict.
func TestPurgeSkipListenersHistoryDeletion(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		rootState   d.State
		middleState d.State
		leafState   d.State
		otherState  d.State
		badGraph    bool
		conflict    bool
		interrupt   bool
		wantKeys    []string
		accepted    typex.Keys
		wantErr     error
	}{
		{name: "absent leaf", leafState: d.StateAbsent, wantKeys: []string{"2", "4", "1", "5"}, accepted: typex.Keys{"1", "5"}},
		{name: "absent parent and root", rootState: d.StateAbsent, middleState: d.StateAbsent, wantKeys: []string{"3", "4", "5"}, accepted: typex.Keys{"1", "5"}},
		{name: "all absent", rootState: d.StateAbsent, middleState: d.StateAbsent, leafState: d.StateAbsent, otherState: d.StateAbsent},
		{name: "late malformed family", badGraph: true, wantErr: d.ErrPrecondition},
		{name: "late nonterminal member", otherState: d.StateActive, wantErr: d.ErrPrecondition},
		{name: "conflicted child independent of next family", conflict: true, wantKeys: []string{"3", "5"}, accepted: typex.Keys{"5"}, wantErr: d.ErrConflict},
		{name: "interrupt after child", interrupt: true, wantKeys: []string{"3"}, accepted: typex.Keys{"1"}, wantErr: context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			terminal := func(state d.State) d.State {
				if state == "" {
					return d.StateCanceled
				}
				return state
			}
			families := []d.ProcessInstanceMutationFamily{
				{RootKey: "1", Keys: typex.Keys{"1", "2", "3", "4"}, Items: []d.ProcessInstance{
					{Key: "1", State: terminal(tc.rootState)},
					{Key: "2", ParentKey: "1", State: terminal(tc.middleState)},
					{Key: "3", ParentKey: "2", State: terminal(tc.leafState)},
					{Key: "4", ParentKey: "1", State: terminal(tc.otherState)},
				}},
				{RootKey: "5", Keys: typex.Keys{"5"}, Items: []d.ProcessInstance{{Key: "5", State: terminal(tc.otherState)}}},
			}
			if tc.badGraph {
				families[1].Items[0].ParentKey = "2"
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var called []string
			port := purgeHistoryPort{exact: func(_ context.Context, key string, opts ...services.CallOption) (d.DeleteResponse, error) {
				cfg := services.ApplyCallOptions(opts)
				require.True(t, cfg.IgnoreTenant)
				require.True(t, cfg.NoWait)
				require.False(t, cfg.Force)
				called = append(called, key)
				if tc.conflict && key == "3" {
					return d.DeleteResponse{StatusCode: http.StatusConflict}, nil
				}
				if tc.interrupt {
					cancel()
				}
				return d.DeleteResponse{Ok: true, StatusCode: http.StatusNoContent}, nil
			}}
			result, err := ExecuteProcessInstanceStoppedHistoryDeletion(ctx, port, families, 1, services.WithForce(), services.WithNoWait())
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tc.wantKeys, called)
			require.Equal(t, tc.accepted, result.SubmittedRootKeys)
			require.Len(t, result.Members, len(called))
			for i, member := range result.Members {
				require.Equal(t, called[i], member.Key)
			}
			if tc.conflict {
				require.False(t, result.Members[0].Ok)
				require.Equal(t, http.StatusConflict, result.Members[0].StatusCode)
			}
		})
	}
}

// DeleteProcessInstanceExact records only reviewed members, with an optional action-time conflict.
func (a *selectedDeleteAPI) DeleteProcessInstanceExact(_ context.Context, key string, opts ...services.CallOption) (d.DeleteResponse, error) {
	require.True(a.t, services.ApplyCallOptions(opts).IgnoreTenant)
	a.deleted = append(a.deleted, key)
	if key == a.failKey {
		return d.DeleteResponse{}, a.failure
	}
	return d.DeleteResponse{Ok: true, StatusCode: 204}, nil
}

// TestBusinessIDDeleteFrozenMembers proves child-first order, immutable scope and preserved partial evidence.
func TestBusinessIDDeleteFrozenMembers(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "partial"}[failure], func(t *testing.T) {
			a := &selectedDeleteAPI{selectedCancelAPI: newSelectedCancelAPI(t)}
			request := selectedCancelRequest(0)
			request.Operation = "delete"
			plan, err := PlanProcessInstanceSelectedMutation(context.Background(), a, nil, request)
			require.NoError(t, err)
			a.nodes["new-child"] = d.ProcessInstance{Key: "new-child", ParentKey: "RA"}
			if failure {
				a.failKey = "A1"
				a.failure = errors.New("action failed")
			}
			result, err := ExecuteProcessInstanceDeletionPlan(context.Background(), a, plan, services.WithForce(), services.WithNoWait())
			if failure {
				require.ErrorIs(t, err, a.failure)
				require.False(t, result.Roots[0].Ok)
			} else {
				require.NoError(t, err)
				require.True(t, result.Roots[0].Ok)
			}
			require.True(t, result.Roots[1].Ok)
			require.True(t, result.MutationSubmitted)
			expected := []string{"A1a", "A1", "A2", "RA", "B1", "B2", "RB"}
			if failure {
				expected = []string{"A1a", "A1", "B1", "B2", "RB"}
			}
			require.Equal(t, expected, a.deleted)
			require.Len(t, result.Members, len(expected))
			require.Equal(t, 3, a.pages)
			require.Equal(t, []string{"RA", "RB"}, a.expanded.Snapshot())
		})
	}
}

// TestBusinessIDDeleteGuards rejects altered context, wrong operation and unforced nonterminal plans before writes.
func TestBusinessIDDeleteGuards(t *testing.T) {
	for _, change := range []string{"force", "operation", "criteria", "tenant", "version", "empty-version", "dry-run"} {
		t.Run(change, func(t *testing.T) {
			a := &selectedDeleteAPI{selectedCancelAPI: newSelectedCancelAPI(t)}
			request := selectedCancelRequest(0)
			request.Operation = "delete"
			plan, err := PlanProcessInstanceSelectedMutation(context.Background(), a, nil, request)
			require.NoError(t, err)
			opts := []services.CallOption{services.WithForce()}
			switch change {
			case "force":
				opts = nil
			case "operation":
				plan.Request.Operation = "cancel"
			case "criteria":
				plan.Selection.Request.SearchRequest.Limit = 2
			case "tenant":
				a.tenant = "other"
			case "version", "empty-version":
				a.failPhase = "version"
				if change == "empty-version" {
					plan.Selection.Keys = nil
					plan.Selection.Items = nil
					plan.Families = nil
					plan.Expansion.Collected = nil
					plan.Expansion.Roots = nil
				}
			case "dry-run":
				opts = append(opts, services.WithDryRun())
			}
			_, err = ExecuteProcessInstanceDeletionPlan(context.Background(), a, plan, opts...)
			if change == "dry-run" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
			if change == "version" || change == "empty-version" {
				require.ErrorIs(t, err, d.ErrUnsupported)
			}
			require.Empty(t, a.deleted)
		})
	}
}
