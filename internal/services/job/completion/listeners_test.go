// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package completion

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/grafvonb/c8volt/config"
	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	"github.com/grafvonb/c8volt/internal/services/common"
	"github.com/grafvonb/c8volt/toolx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const listenerOwner = "9007199254740993"

// listenerJob supplies an in-scope search hit before each test varies its observations.
func listenerJob(key, state string) d.Job {
	return d.Job{Key: key, State: state, ProcessInstanceKey: listenerOwner, TenantId: "tenant",
		Kind: "TASK_LISTENER", ListenerEventType: "CANCELING", BusinessId: new("business"),
		ProcessDefinitionKey: new("9007199254740994")}
}

// prepareListenerRounds uses the real preparer with raw pages, including pages with no selected jobs.
func prepareListenerRounds(t *testing.T, owners []string, tenant string, limit int32, rows ...[]d.Job) d.PreparedCompletionBatch {
	t.Helper()
	keys := slices.Clone(owners)
	slices.SortFunc(keys, common.CompareJobScopeKeys)
	keys = slices.Compact(keys)
	request := d.CompletionRequest{Selection: d.CompletionSelection{
		Mode: d.CompletionSelectionSearch, InputForm: d.CompletionInputFilters,
		ProcessScope: &d.ProcessScopeRequest{Keys: owners}, Limit: limit,
		Filter: d.CompletionFilter{Kind: "TASK_LISTENER", ListenerEventType: "CANCELING"},
	}}
	pageNum := 0
	batch, err := Prepare(t.Context(), request, tenant, config.BackoffConfig{}, ReadPorts{
		ResolveScope: func(context.Context, d.JobSearchQuery, ...services.CallOption) (*d.CompiledJobScope, error) {
			return &d.CompiledJobScope{Strategy: d.JobScopeNative, Request: &d.ProcessScopeRequest{Keys: keys},
				InstanceKeys: keys, DiscoveryTenant: tenant}, nil
		},
		Search: func(_ context.Context, _ d.JobSearchQuery, req d.JobPageRequest, _ ...services.CallOption) (d.JobSearchPage, error) {
			row := rows[pageNum]
			pageNum++
			page := d.JobSearchPage{Request: req, Items: row, RawItemCount: int32(len(row)),
				NextFrom: req.From + int32(len(row)), OverflowState: d.ProcessInstanceOverflowStateNoMore}
			if pageNum < len(rows) {
				page.OverflowState = d.ProcessInstanceOverflowStateHasMore
				page.EndCursor = "next"
			}
			return page, nil
		},
	})
	require.NoError(t, err)
	require.Equal(t, len(rows), pageNum)
	return batch
}

// TestPurgeSkipListenersSubset preserves stale pending hits and derives ordered, detached executable proof.
func TestPurgeSkipListenersSubset(t *testing.T) {
	t.Parallel()
	old := listenerJob("09007199254741000", "CREATED")
	next := listenerJob("9007199254741001", "TIMEOUT_UPDATED")
	next.TenantId = "other"
	next.ProcessInstanceKey = "9007199254740992"
	third := listenerJob("9007199254741002", "MIGRATED")
	historical := listenerJob("9007199254741003", "COMPLETED")
	otherEvent := listenerJob("9007199254741004", "UNKNOWN")
	otherEvent.ListenerEventType = "COMPLETING"
	ordinary := listenerJob("9007199254741005", "UNKNOWN")
	ordinary.Kind = "BPMN_ELEMENT"
	owners := []string{listenerOwner, next.ProcessInstanceKey}
	batch := prepareListenerRounds(t, owners, "", 0, []d.Job{ordinary, otherEvent}, []d.Job{old, next, old, historical, third})
	keys := func(candidates []d.CompletionCandidate) []string {
		return toolx.MapSlice(candidates, func(c d.CompletionCandidate) string { return c.Key })
	}
	handled := func(key string) bool { return key == "9007199254741000" }
	pending, subset, err := NarrowCancellationListenerBatch(batch, []string{"09007199254740993", next.ProcessInstanceKey, listenerOwner}, "", handled)
	require.NoError(t, err)
	require.Equal(t, []string{"9007199254741000", next.Key, third.Key}, keys(pending))
	require.Equal(t, []string{next.Key, third.Key}, keys(subset.Candidates))
	require.Equal(t, []string{"other", "tenant"}, subset.TenantIDs)
	require.Equal(t, batch.PageCount, subset.PageCount)
	require.Equal(t, batch.ObservedCount, subset.ObservedCount)
	require.True(t, subset.ScopeEvidence.MatchesBatch(subset))
	fact, ok := subset.ScopeEvidence.Facts(next.Key)
	require.True(t, ok)
	require.Equal(t, next.ProcessInstanceKey, fact.Owner)
	require.Equal(t, next.ProcessDefinitionKey, fact.DefinitionKey)
	*fact.DefinitionKey = "changed"
	fact, _ = subset.ScopeEvidence.Facts(next.Key)
	require.Equal(t, next.ProcessDefinitionKey, fact.DefinitionKey)
	_, ok = subset.ScopeEvidence.Facts(pending[0].Key)
	require.False(t, ok)
	_, _, err = NarrowCancellationListenerBatch(subset, owners, "", nil)
	require.ErrorIs(t, err, d.ErrValidation)

	// Mutating the source or pending rows must not edit the executable proof.
	*batch.Candidates[1].BusinessId = "source"
	*pending[1].BusinessId = "pending"
	batch.Selection.ProcessScope.Keys[0] = "7"
	require.Equal(t, "business", *subset.Candidates[0].BusinessId)
	require.True(t, subset.ScopeEvidence.Clone().MatchesBatch(subset))
	require.Equal(t, owners, subset.Selection.ProcessScope.Keys)
	*subset.Candidates[0].BusinessId = "edited subset"
	require.False(t, subset.ScopeEvidence.MatchesBatch(subset))
	require.Equal(t, "pending", *pending[1].BusinessId)
	*subset.Candidates[0].BusinessId = "business"

	var calls []string
	report, err := Execute(t.Context(), subset, "", config.BackoffConfig{}, ExecutionPorts{
		Get: func(_ context.Context, key string, _ ...services.CallOption) (d.Job, error) {
			calls = append(calls, "get "+key)
			if key == next.Key {
				return next, nil
			}
			return third, nil
		},
		Submit: func(_ context.Context, job d.Job, payload d.CompletionPayload) (d.CompletionSubmission, error) {
			calls = append(calls, "submit "+job.Key)
			assert.Equal(t, d.CompletionPayload{}, payload)
			return d.CompletionSubmission{Status: d.CompletionSubmissionAccepted}, nil
		},
	}, 1)
	require.NoError(t, err)
	require.Equal(t, []string{"get " + next.Key, "submit " + next.Key, "get " + third.Key, "submit " + third.Key}, calls)
	require.Equal(t, d.CompletionCounts{Selected: 2, Accepted: 2}, report.Counts)
}

// TestPurgeSkipListenersSubsetValidation checks source proof before narrowing can produce an empty batch.
func TestPurgeSkipListenersSubsetValidation(t *testing.T) {
	t.Parallel()
	owners := []string{listenerOwner}
	row := listenerJob("7", "CREATED")
	handled := func(string) bool { return true }
	for _, tt := range []struct {
		name string
		edit func(*d.PreparedCompletionBatch)
	}{
		{"incomplete", func(b *d.PreparedCompletionBatch) { b.Status = d.CompletionPreparationIncomplete }},
		{"reason", func(b *d.PreparedCompletionBatch) { b.CompletionReason = d.CompletionReasonLimitReached }},
		{"removed proof", func(b *d.PreparedCompletionBatch) { b.ScopeEvidence = nil }},
		{"no pages", func(b *d.PreparedCompletionBatch) { b.PageCount = 0 }},
		{"lost candidate", func(b *d.PreparedCompletionBatch) { b.Candidates = nil }},
		{"edited owner", func(b *d.PreparedCompletionBatch) { b.Candidates[0].ProcessInstanceKey = "17" }},
		{"edited tenant list", func(b *d.PreparedCompletionBatch) { b.TenantIDs[0] = "other" }},
		{"changed predicate", func(b *d.PreparedCompletionBatch) { b.Selection.Filter.State = "CREATED" }},
		{"payload", func(b *d.PreparedCompletionBatch) { b.Variables = map[string]any{"variable": true} }},
		{"assignment", func(b *d.PreparedCompletionBatch) { b.SetBusinessID = new("assignment") }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			batch := prepareListenerRounds(t, owners, "tenant", 0, []d.Job{row})
			tt.edit(&batch)
			pending, subset, err := NarrowCancellationListenerBatch(batch, owners, "tenant", handled)
			require.ErrorIs(t, err, d.ErrValidation)
			require.Empty(t, pending)
			require.Zero(t, subset)
		})
	}
	empty := prepareListenerRounds(t, owners, "tenant", 0, nil)
	for _, test := range []struct {
		keys   []string
		tenant string
	}{{nil, "tenant"}, {[]string{"17"}, "tenant"}, {[]string{listenerOwner, "17"}, "tenant"}, {owners, "other"}} {
		_, _, err := NarrowCancellationListenerBatch(empty, test.keys, test.tenant, nil)
		require.ErrorIs(t, err, d.ErrValidation)
	}
	pending, subset, err := NarrowCancellationListenerBatch(empty, owners, "tenant", nil)
	require.NoError(t, err)
	require.Empty(t, pending)
	require.Empty(t, subset.Candidates)
	require.True(t, subset.ScopeEvidence.MatchesBatch(subset))
	limited := prepareListenerRounds(t, owners, "tenant", 1, []d.Job{row})
	_, _, err = NarrowCancellationListenerBatch(limited, owners, "tenant", handled)
	require.ErrorIs(t, err, d.ErrValidation)
}

// TestPurgeSkipListenersStates checks all eligible states, historical exclusions and inconclusive discovery.
func TestPurgeSkipListenersStates(t *testing.T) {
	t.Parallel()
	owners := []string{listenerOwner}
	states := []string{"CREATED", "FAILED", "TIMED_OUT", "TIMEOUT_UPDATED", "RETRIES_UPDATED", "MIGRATED", "COMPLETED", "CANCELED", "ERROR_THROWN"}
	rows := make([]d.Job, len(states))
	for i, state := range states {
		rows[i] = listenerJob(strconv.Itoa(i+1), state)
	}
	source := prepareListenerRounds(t, owners, "tenant", 0, rows)
	pending, subset, err := NarrowCancellationListenerBatch(source, owners, "tenant", func(string) bool { return true })
	require.NoError(t, err)
	require.Equal(t, states[:6], toolx.MapSlice(pending, func(c d.CompletionCandidate) string { return c.State }))
	require.Empty(t, subset.Candidates)
	drifted := rows[0]
	drifted.ProcessInstanceKey = "9007199254740992"
	owners = append(owners, drifted.ProcessInstanceKey)
	for _, update := range []d.Job{listenerJob("10", "UNKNOWN"), listenerJob(rows[6].Key, "CREATED"), drifted} {
		source = prepareListenerRounds(t, owners, "tenant", 0, append(slices.Clone(rows), update))
		pending, subset, err = NarrowCancellationListenerBatch(source, owners, "tenant", nil)
		require.ErrorIs(t, err, d.ErrMalformedResponse)
		require.Empty(t, pending)
		require.Zero(t, subset)
	}
}

// TestPurgeSkipListenersRechecks requires the same listener identity even when a read says it completed.
func TestPurgeSkipListenersRechecks(t *testing.T) {
	t.Parallel()
	otherOwner := "9007199254740992"
	owners := []string{listenerOwner, otherOwner}
	row := listenerJob("7", "CREATED")
	batch := prepareListenerRounds(t, owners, "tenant", 0, []d.Job{row})
	_, subset, err := NarrowCancellationListenerBatch(batch, owners, "tenant", nil)
	require.NoError(t, err)
	for _, tt := range []struct {
		name   string
		change func(*d.Job)
	}{
		{"completed concurrently", nil},
		{"different owner inside approved set", func(j *d.Job) { j.ProcessInstanceKey = otherOwner }},
		{"different tenant", func(j *d.Job) { j.TenantId = "other" }},
		{"different kind", func(j *d.Job) { j.Kind = "BPMN_ELEMENT" }},
		{"different event", func(j *d.Job) { j.ListenerEventType = "COMPLETING" }},
	} {
		for _, reconcile := range []bool{false, true} {
			phase := "recheck"
			if reconcile {
				phase = "reconciliation"
			}
			t.Run(tt.name+"/"+phase, func(t *testing.T) {
				gets, submissions := 0, 0
				report, err := Execute(t.Context(), subset, "tenant", config.BackoffConfig{}, ExecutionPorts{
					Get: func(_ context.Context, key string, _ ...services.CallOption) (d.Job, error) {
						assert.Equal(t, row.Key, key)
						gets++
						if reconcile && gets == 1 {
							return row, nil
						}
						observed := row
						observed.State = "COMPLETED"
						if tt.change != nil {
							tt.change(&observed)
						}
						return observed, nil
					},
					Submit: func(context.Context, d.Job, d.CompletionPayload) (d.CompletionSubmission, error) {
						submissions++
						return d.CompletionSubmission{Status: d.CompletionSubmissionUncertain}, errors.New("response lost")
					},
				}, 1)
				require.Len(t, report.Outcomes, 1)
				outcome := report.Outcomes[0]
				if reconcile {
					require.Equal(t, 2, gets)
					require.Equal(t, 1, submissions)
					require.Equal(t, d.CompletionSubmissionUncertain, outcome.Submission.Status)
				} else {
					require.Equal(t, 1, gets)
					require.Zero(t, submissions)
					require.Equal(t, d.CompletionSubmissionNotSubmitted, outcome.Submission.Status)
				}
				if tt.change == nil {
					require.NoError(t, err)
					require.Equal(t, d.CompletionObservationCompleted, outcome.Observation.Status)
				} else {
					require.ErrorIs(t, err, d.ErrPrecondition)
					require.Equal(t, d.CompletionOutcomeScopeChanged, outcome.Reason)
					require.NotEqual(t, d.CompletionObservationCompleted, outcome.Observation.Status)
				}
			})
		}
	}
	subset.SetBusinessID = new("edited")
	report, err := Execute(t.Context(), subset, "tenant", config.BackoffConfig{}, ExecutionPorts{}, 1)
	require.ErrorIs(t, err, d.ErrValidation)
	require.Equal(t, d.CompletionBatchPreparationFailed, report.Status)
}
