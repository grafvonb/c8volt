// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package processinstance

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	pitraversal "github.com/grafvonb/c8volt/internal/services/processinstance/traversal"
	"github.com/grafvonb/c8volt/typex"
	"github.com/stretchr/testify/require"
)

// TestDryRunCancelOrDeletePlan_SuspendedOverlap keeps suspended scope unfinished and collapses shared roots.
func TestDryRunCancelOrDeletePlan_SuspendedOverlap(t *testing.T) {
	t.Parallel()
	chain := map[string]d.ProcessInstance{
		"123": {Key: "123", State: d.StateSuspended},
		"456": {Key: "456", ParentKey: "123", State: d.StateActive},
	}
	var expansions atomic.Int32
	api := stubDryRunProcessInstanceAPI{
		ancestryResult: func(_ context.Context, key string, _ ...services.CallOption) (pitraversal.Result, error) {
			keys := []string{"123"}
			if key == "456" {
				keys = []string{"456", "123"}
			}
			return pitraversal.Result{Mode: pitraversal.ModeAncestry, StartKey: key, RootKey: "123", Keys: keys, Chain: chain, Outcome: pitraversal.OutcomeComplete}, nil
		},
		descendantsResult: func(_ context.Context, root string, _ ...services.CallOption) (pitraversal.Result, error) {
			expansions.Add(1)
			require.Equal(t, "123", root)
			return pitraversal.Result{Mode: pitraversal.ModeDescendants, RootKey: root, Keys: []string{"123", "456"}, Chain: chain, Outcome: pitraversal.OutcomeComplete}, nil
		},
	}
	got, err := DryRunCancelOrDeletePlan(context.Background(), api, typex.Keys{"123", "456"}, 2)
	require.NoError(t, err)
	require.Equal(t, typex.Keys{"123"}, got.Roots)
	require.Equal(t, typex.Keys{"123"}, got.DuplicateRoots)
	require.Equal(t, typex.Keys{"123", "456"}, got.Collected)
	require.Empty(t, got.SelectedFinalState)
	require.ElementsMatch(t, []d.ProcessInstance{chain["123"], chain["456"]}, got.RequiresCancelBeforeDelete)
	require.Equal(t, d.TraversalOutcomeComplete, got.Outcome)
	require.Equal(t, int32(1), expansions.Load())
}

// TestDryRunCancelOrDeletePlan_UsesBoundedWorkersForDependencyTraversal proves
// independent ancestry and descendant expansion are not serialized during
// high-volume cancel/delete impact planning.
func TestDryRunCancelOrDeletePlan_UsesBoundedWorkersForDependencyTraversal(t *testing.T) {
	ctx := context.Background()

	var ancestryMax atomic.Int32
	var ancestryActive atomic.Int32
	var ancestryReleased atomic.Bool
	ancestryRelease := make(chan struct{})

	var descendantMax atomic.Int32
	var descendantActive atomic.Int32
	var descendantReleased atomic.Bool
	descendantRelease := make(chan struct{})

	api := stubDryRunProcessInstanceAPI{
		ancestryResult: func(_ context.Context, key string, opts ...services.CallOption) (pitraversal.Result, error) {
			cfg := services.ApplyCallOptions(opts)
			if !cfg.IgnoreTenant {
				return pitraversal.Result{}, errors.New("expected ignore tenant option")
			}
			defer waitForDryRunOverlap(t, &ancestryActive, &ancestryMax, &ancestryReleased, ancestryRelease, "ancestry")()
			return pitraversal.Result{
				Mode:     pitraversal.ModeAncestry,
				StartKey: key,
				RootKey:  "root-" + key,
				Keys:     []string{key, "root-" + key},
				Chain: map[string]d.ProcessInstance{
					key:           {Key: key, State: d.StateActive},
					"root-" + key: {Key: "root-" + key, State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
		descendantsResult: func(_ context.Context, root string, opts ...services.CallOption) (pitraversal.Result, error) {
			cfg := services.ApplyCallOptions(opts)
			if !cfg.IgnoreTenant {
				return pitraversal.Result{}, errors.New("expected ignore tenant option")
			}
			defer waitForDryRunOverlap(t, &descendantActive, &descendantMax, &descendantReleased, descendantRelease, "descendants")()
			child := root[len("root-"):]
			return pitraversal.Result{
				Mode:    pitraversal.ModeDescendants,
				RootKey: root,
				Keys:    []string{root, child},
				Chain: map[string]d.ProcessInstance{
					root:  {Key: root, State: d.StateActive},
					child: {Key: child, State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
	}

	got, err := DryRunCancelOrDeletePlan(ctx, api, typex.Keys{"child-1", "child-2"}, 2, services.WithIgnoreTenant())

	require.NoError(t, err)
	require.Equal(t, int32(2), ancestryMax.Load())
	require.Equal(t, int32(2), descendantMax.Load())
	require.Equal(t, typex.Keys{"root-child-1", "root-child-2"}, got.Roots)
	require.Equal(t, typex.Keys{"root-child-1", "child-1", "root-child-2", "child-2"}, got.Collected)
	require.Equal(t, d.TraversalOutcomeComplete, got.Outcome)
}

// TestPlanProcessInstanceMutationPages_UsesConcurrentDependencyPlanning verifies
// search-selected cancel/delete planning delegates each page to the same
// worker-bounded dependency traversal used by direct dry-run expansion.
func TestPlanProcessInstanceMutationPages_UsesConcurrentDependencyPlanning(t *testing.T) {
	ctx := context.Background()

	var ancestryMax atomic.Int32
	var ancestryActive atomic.Int32
	var ancestryReleased atomic.Bool
	ancestryRelease := make(chan struct{})

	api := stubDryRunProcessInstanceAPI{
		searchForProcessInstancesPage: func(_ context.Context, filter d.ProcessInstanceFilter, page d.ProcessInstancePageRequest, opts ...services.CallOption) (d.ProcessInstancePage, error) {
			cfg := services.ApplyCallOptions(opts)
			require.True(t, cfg.FailFast)
			require.Equal(t, "order", filter.BpmnProcessId)
			require.Equal(t, int32(10), page.Size)
			return d.ProcessInstancePage{
				Items: []d.ProcessInstance{
					{Key: "child-1", BpmnProcessId: "order"},
					{Key: "child-2", BpmnProcessId: "order"},
				},
				Request:       page,
				OverflowState: d.ProcessInstanceOverflowStateNoMore,
			}, nil
		},
		ancestryResult: func(_ context.Context, key string, opts ...services.CallOption) (pitraversal.Result, error) {
			cfg := services.ApplyCallOptions(opts)
			if !cfg.FailFast {
				return pitraversal.Result{}, errors.New("expected fail-fast option")
			}
			defer waitForDryRunOverlap(t, &ancestryActive, &ancestryMax, &ancestryReleased, ancestryRelease, "page ancestry")()
			return pitraversal.Result{
				Mode:     pitraversal.ModeAncestry,
				StartKey: key,
				RootKey:  "root-" + key,
				Keys:     []string{key, "root-" + key},
				Chain: map[string]d.ProcessInstance{
					key:           {Key: key, State: d.StateActive},
					"root-" + key: {Key: "root-" + key, State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
		descendantsResult: func(_ context.Context, root string, opts ...services.CallOption) (pitraversal.Result, error) {
			cfg := services.ApplyCallOptions(opts)
			if !cfg.FailFast {
				return pitraversal.Result{}, errors.New("expected fail-fast option")
			}
			child := root[len("root-"):]
			return pitraversal.Result{
				Mode:    pitraversal.ModeDescendants,
				RootKey: root,
				Keys:    []string{root, child},
				Chain: map[string]d.ProcessInstance{
					root:  {Key: root, State: d.StateActive},
					child: {Key: child, State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
	}

	var visited []d.ProcessInstanceMutationPlanStep
	got, err := PlanProcessInstanceMutationPages(ctx, api, stubDryRunIncidentAPI{}, d.ProcessInstanceMutationPlanRequest{
		SearchRequest: d.ProcessInstanceSearchRequest{
			Filter: d.ProcessInstanceFilter{BpmnProcessId: "order"},
			Page:   d.ProcessInstancePageRequest{Size: 10},
		},
		Workers: 2,
	}, func(step d.ProcessInstanceMutationPlanStep) (d.ProcessInstanceSearchPageAction, error) {
		visited = append(visited, step)
		return d.ProcessInstanceSearchPageActionContinue, nil
	}, services.WithFailFast())

	require.NoError(t, err)
	require.Equal(t, int32(2), ancestryMax.Load())
	require.Equal(t, int32(1), got.Pages)
	require.Equal(t, int32(2), got.RequestedCount)
	require.Equal(t, int32(4), got.CumulativeImpact)
	require.Len(t, got.Plans, 1)
	require.Equal(t, []string{"child-1", "child-2"}, got.Plans[0].RequestedKeys)
	require.Equal(t, typex.Keys{"root-child-1", "root-child-2"}, got.Plans[0].Plan.Roots)
	require.Len(t, visited, 1)
	require.Equal(t, got.Plans[0].Plan.Collected, visited[0].Plan.Collected)
}

// TestPlanProcessInstanceMutationPages_ContinuesAfterFilteredEmptyPage proves
// sparse local-filter matches do not stop search-derived mutation planning
// before later backend pages can contribute selected candidates.
func TestPlanProcessInstanceMutationPages_ContinuesAfterFilteredEmptyPage(t *testing.T) {
	ctx := context.Background()

	var searchedFrom []int32
	api := stubDryRunProcessInstanceAPI{
		searchForProcessInstancesPage: func(_ context.Context, _ d.ProcessInstanceFilter, page d.ProcessInstancePageRequest, _ ...services.CallOption) (d.ProcessInstancePage, error) {
			searchedFrom = append(searchedFrom, page.From)
			switch page.From {
			case 0:
				return d.ProcessInstancePage{
					Items: []d.ProcessInstance{
						{Key: "root-1", State: d.StateActive},
					},
					Request:       page,
					OverflowState: d.ProcessInstanceOverflowStateHasMore,
				}, nil
			case 1:
				return d.ProcessInstancePage{
					Items: []d.ProcessInstance{
						{Key: "child-1", ParentKey: "root-1", State: d.StateActive},
					},
					Request:       page,
					OverflowState: d.ProcessInstanceOverflowStateNoMore,
				}, nil
			default:
				t.Fatalf("unexpected search page offset %d", page.From)
				return d.ProcessInstancePage{}, nil
			}
		},
		ancestryResult: func(_ context.Context, key string, _ ...services.CallOption) (pitraversal.Result, error) {
			require.Equal(t, "child-1", key)
			return pitraversal.Result{
				Mode:     pitraversal.ModeAncestry,
				StartKey: key,
				RootKey:  "root-1",
				Keys:     []string{key, "root-1"},
				Chain: map[string]d.ProcessInstance{
					key:      {Key: key, ParentKey: "root-1", State: d.StateActive},
					"root-1": {Key: "root-1", State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
		descendantsResult: func(_ context.Context, root string, _ ...services.CallOption) (pitraversal.Result, error) {
			require.Equal(t, "root-1", root)
			return pitraversal.Result{
				Mode:     pitraversal.ModeDescendants,
				StartKey: root,
				RootKey:  root,
				Keys:     []string{root, "child-1"},
				Chain: map[string]d.ProcessInstance{
					root:      {Key: root, State: d.StateActive},
					"child-1": {Key: "child-1", ParentKey: root, State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
	}

	var visited [][]string
	got, err := PlanProcessInstanceMutationPages(ctx, api, stubDryRunIncidentAPI{}, d.ProcessInstanceMutationPlanRequest{
		SearchRequest: d.ProcessInstanceSearchRequest{
			Page:         d.ProcessInstancePageRequest{Size: 1},
			LocalFilters: d.ProcessInstanceSearchLocalFilters{ChildrenOnly: true},
		},
		Workers: 1,
	}, func(step d.ProcessInstanceMutationPlanStep) (d.ProcessInstanceSearchPageAction, error) {
		visited = append(visited, append([]string(nil), step.RequestedKeys...))
		return d.ProcessInstanceSearchPageActionContinue, nil
	})

	require.NoError(t, err)
	require.Equal(t, []int32{0, 1}, searchedFrom)
	require.Len(t, visited, 2)
	require.Empty(t, visited[0])
	require.Equal(t, []string{"child-1"}, visited[1])
	require.Equal(t, int32(2), got.Pages)
	require.Equal(t, int32(1), got.RequestedCount)
	require.Len(t, got.Plans, 1)
	require.Equal(t, []string{"child-1"}, got.Plans[0].RequestedKeys)
	require.Equal(t, typex.Keys{"root-1"}, got.Plans[0].Plan.Roots)
	require.Equal(t, typex.Keys{"root-1", "child-1"}, got.Plans[0].Plan.Collected)
}

// TestPlanProcessInstanceMutationPages_ProgressContractPendingT064 defines the
// destructive search planning progress contract for T064.
func TestPlanProcessInstanceMutationPages_ProgressContractPendingT064(t *testing.T) {
	ctx := context.Background()
	var events []d.OpsProgressEvent

	api := stubDryRunProcessInstanceAPI{
		searchForProcessInstancesPage: func(_ context.Context, _ d.ProcessInstanceFilter, page d.ProcessInstancePageRequest, _ ...services.CallOption) (d.ProcessInstancePage, error) {
			require.Equal(t, int32(2), page.Size)
			return d.ProcessInstancePage{
				Items: []d.ProcessInstance{
					{Key: "child-1", State: d.StateActive},
					{Key: "child-2", State: d.StateActive},
				},
				Request:       page,
				OverflowState: d.ProcessInstanceOverflowStateNoMore,
				ReportedTotal: &d.ProcessInstanceReportedTotal{Count: 2, Kind: d.ProcessInstanceReportedTotalKindExact},
			}, nil
		},
		ancestryResult: func(_ context.Context, key string, _ ...services.CallOption) (pitraversal.Result, error) {
			return pitraversal.Result{
				Mode:     pitraversal.ModeAncestry,
				StartKey: key,
				RootKey:  "root-" + key,
				Keys:     []string{key, "root-" + key},
				Chain: map[string]d.ProcessInstance{
					key:           {Key: key, State: d.StateActive},
					"root-" + key: {Key: "root-" + key, State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
		descendantsResult: func(_ context.Context, root string, _ ...services.CallOption) (pitraversal.Result, error) {
			child := root[len("root-"):]
			return pitraversal.Result{
				Mode:    pitraversal.ModeDescendants,
				RootKey: root,
				Keys:    []string{root, child},
				Chain: map[string]d.ProcessInstance{
					root:  {Key: root, State: d.StateActive},
					child: {Key: child, State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
	}

	got, err := PlanProcessInstanceMutationPages(ctx, api, stubDryRunIncidentAPI{}, d.ProcessInstanceMutationPlanRequest{
		SearchRequest: d.ProcessInstanceSearchRequest{
			Filter:               d.ProcessInstanceFilter{State: d.StateActive},
			Page:                 d.ProcessInstancePageRequest{Size: 2},
			ReportedTotalAllowed: true,
		},
		Workers: 2,
	}, nil, services.WithProgress(func(event d.OpsProgressEvent) {
		events = append(events, event)
	}))

	require.NoError(t, err)
	require.Equal(t, int32(2), got.RequestedCount)
	require.Equal(t, int32(4), got.CumulativeImpact)
	require.Len(t, events, 4)
	require.Equal(t, d.OpsProgressEventKindPreflight, events[0].Kind)
	require.Equal(t, "preflight", events[0].Preflight.Phase)
	require.Equal(t, "process_instance", events[0].Preflight.CoreResource)
	require.Equal(t, d.OpsTotalCertaintyExact, events[0].Preflight.TotalKind)
	require.EqualValues(t, 2, *events[0].Preflight.Total)
	require.True(t, events[0].Preflight.RequiresConfirmation)
	require.Contains(t, events[0].Preflight.ConsequenceSummary.WorkSummary, "plan")
	require.Contains(t, events[0].Preflight.ConsequenceSummary.RiskSummary, "destructive")
	require.Equal(t, d.OpsProgressEventKindPage, events[1].Kind)
	require.Equal(t, "discovering process instances", events[1].Page.Phase)
	require.Equal(t, 1, events[1].Page.CurrentPage)
	require.Equal(t, 2, events[1].Page.Seen)
	require.Equal(t, 2, events[1].Page.Selected)
	require.Equal(t, d.OpsProgressEventKindFrozenScope, events[2].Kind)
	require.Equal(t, "planning process-instance mutation scope", events[2].FrozenScope.Phase)
	require.Equal(t, 0, events[2].FrozenScope.Done)
	require.Equal(t, 2, events[2].FrozenScope.Total)
	require.Equal(t, d.OpsProgressEventKindFrozenScope, events[3].Kind)
	require.Equal(t, 2, events[3].FrozenScope.Done)
	require.Equal(t, 2, events[3].FrozenScope.Total)
}

// TestPlanProcessInstanceMutationPages_MergesTenantEvidenceAcrossPages proves
// search-selected planning deduplicates affected tenant evidence across page
// boundaries without making enrichment calls.
func TestPlanProcessInstanceMutationPages_MergesTenantEvidenceAcrossPages(t *testing.T) {
	ctx := context.Background()
	var searchedFrom []int32

	api := stubDryRunProcessInstanceAPI{
		searchForProcessInstancesPage: func(_ context.Context, _ d.ProcessInstanceFilter, page d.ProcessInstancePageRequest, _ ...services.CallOption) (d.ProcessInstancePage, error) {
			searchedFrom = append(searchedFrom, page.From)
			switch page.From {
			case 0:
				return d.ProcessInstancePage{
					Items: []d.ProcessInstance{
						{Key: "child-1", TenantId: "tenant-b", State: d.StateActive},
					},
					Request:       page,
					OverflowState: d.ProcessInstanceOverflowStateHasMore,
				}, nil
			case 1:
				return d.ProcessInstancePage{
					Items: []d.ProcessInstance{
						{Key: "child-2", TenantId: "tenant-a", State: d.StateActive},
					},
					Request:       page,
					OverflowState: d.ProcessInstanceOverflowStateNoMore,
				}, nil
			default:
				t.Fatalf("unexpected search page offset %d", page.From)
				return d.ProcessInstancePage{}, nil
			}
		},
		ancestryResult: func(_ context.Context, key string, _ ...services.CallOption) (pitraversal.Result, error) {
			return pitraversal.Result{
				Mode:     pitraversal.ModeAncestry,
				StartKey: key,
				RootKey:  "root-shared",
				Keys:     []string{key, "root-shared"},
				Chain: map[string]d.ProcessInstance{
					key:           {Key: key, TenantId: map[string]string{"child-1": "tenant-b", "child-2": "tenant-a"}[key], State: d.StateActive},
					"root-shared": {Key: "root-shared", TenantId: "tenant-a", State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
		descendantsResult: func(_ context.Context, root string, _ ...services.CallOption) (pitraversal.Result, error) {
			require.Equal(t, "root-shared", root)
			return pitraversal.Result{
				Mode:     pitraversal.ModeDescendants,
				StartKey: root,
				RootKey:  root,
				Keys:     []string{"root-shared", "child-1", "child-2", "unknown-child"},
				Chain: map[string]d.ProcessInstance{
					"root-shared":   {Key: "root-shared", TenantId: "tenant-a", State: d.StateActive},
					"child-1":       {Key: "child-1", TenantId: "tenant-b", State: d.StateActive},
					"child-2":       {Key: "child-2", TenantId: "tenant-a", State: d.StateActive},
					"unknown-child": {Key: "unknown-child", State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
	}

	got, err := PlanProcessInstanceMutationPages(ctx, api, stubDryRunIncidentAPI{}, d.ProcessInstanceMutationPlanRequest{
		SearchRequest: d.ProcessInstanceSearchRequest{
			Page: d.ProcessInstancePageRequest{Size: 1},
		},
		Workers: 1,
	}, nil)

	require.NoError(t, err)
	require.Equal(t, []int32{0, 1}, searchedFrom)
	require.Equal(t, d.TenantEvidence{
		ResolvedTenantIDs:  []string{"tenant-a", "tenant-b"},
		UnknownTargetCount: 1,
		TargetCount:        4,
		Targets: []d.TenantEvidenceTarget{
			{Key: "root-shared", TenantID: "tenant-a"},
			{Key: "child-1", TenantID: "tenant-b"},
			{Key: "child-2", TenantID: "tenant-a"},
			{Key: "unknown-child"},
		},
	}, got.TenantEvidence)
}

// TestDryRunCancelOrDeletePlan_RetainsTenantEvidenceFromTraversalChains proves
// dry-run plans preserve actual tenant metadata already present in traversal data.
func TestDryRunCancelOrDeletePlan_RetainsTenantEvidenceFromTraversalChains(t *testing.T) {
	ctx := context.Background()

	api := stubDryRunProcessInstanceAPI{
		ancestryResult: func(_ context.Context, key string, _ ...services.CallOption) (pitraversal.Result, error) {
			return pitraversal.Result{
				Mode:     pitraversal.ModeAncestry,
				StartKey: key,
				RootKey:  "root-1",
				Keys:     []string{key, "root-1"},
				Chain: map[string]d.ProcessInstance{
					key:      {Key: key, TenantId: "tenant-b", State: d.StateActive},
					"root-1": {Key: "root-1", TenantId: "tenant-a", State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
		descendantsResult: func(_ context.Context, root string, _ ...services.CallOption) (pitraversal.Result, error) {
			require.Equal(t, "root-1", root)
			return pitraversal.Result{
				Mode:    pitraversal.ModeDescendants,
				RootKey: root,
				Keys:    []string{root, "child-1"},
				Chain: map[string]d.ProcessInstance{
					root:      {Key: root, TenantId: "tenant-a", State: d.StateActive},
					"child-1": {Key: "child-1", TenantId: "tenant-b", State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
	}

	got, err := DryRunCancelOrDeletePlan(ctx, api, typex.Keys{"child-1"}, 1, services.WithIgnoreTenant())

	require.NoError(t, err)
	require.Equal(t, d.TenantEvidence{
		ResolvedTenantIDs:  []string{"tenant-a", "tenant-b"},
		UnknownTargetCount: 0,
		TargetCount:        2,
		Targets: []d.TenantEvidenceTarget{
			{Key: "root-1", TenantID: "tenant-a"},
			{Key: "child-1", TenantID: "tenant-b"},
		},
	}, got.TenantEvidence)
}

// TestDryRunCancelOrDeletePlan_MarksMissingTraversalTenantMetadataUnknown proves
// unavailable tenant fields remain unknown instead of being inferred as default.
func TestDryRunCancelOrDeletePlan_MarksMissingTraversalTenantMetadataUnknown(t *testing.T) {
	ctx := context.Background()

	api := stubDryRunProcessInstanceAPI{
		ancestryResult: func(_ context.Context, key string, _ ...services.CallOption) (pitraversal.Result, error) {
			return pitraversal.Result{
				Mode:     pitraversal.ModeAncestry,
				StartKey: key,
				RootKey:  "root-1",
				Keys:     []string{key, "root-1"},
				Chain: map[string]d.ProcessInstance{
					key:      {Key: key, State: d.StateActive},
					"root-1": {Key: "root-1", State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
		descendantsResult: func(_ context.Context, root string, _ ...services.CallOption) (pitraversal.Result, error) {
			return pitraversal.Result{
				Mode:    pitraversal.ModeDescendants,
				RootKey: root,
				Keys:    []string{root, "child-1"},
				Chain: map[string]d.ProcessInstance{
					root:      {Key: root, State: d.StateActive},
					"child-1": {Key: "child-1", State: d.StateActive},
				},
				Outcome: pitraversal.OutcomeComplete,
			}, nil
		},
	}

	got, err := DryRunCancelOrDeletePlan(ctx, api, typex.Keys{"child-1"}, 1, services.WithIgnoreTenant())

	require.NoError(t, err)
	require.Equal(t, d.TenantEvidence{
		ResolvedTenantIDs:  []string{},
		UnknownTargetCount: 2,
		TargetCount:        2,
		Targets: []d.TenantEvidenceTarget{
			{Key: "root-1"},
			{Key: "child-1"},
		},
	}, got.TenantEvidence)
}

func waitForDryRunOverlap(t *testing.T, active, max *atomic.Int32, released *atomic.Bool, release chan struct{}, phase string) func() {
	t.Helper()
	current := active.Add(1)
	for {
		seen := max.Load()
		if current <= seen || max.CompareAndSwap(seen, current) {
			break
		}
	}
	if current >= 2 && released.CompareAndSwap(false, true) {
		close(release)
	}
	select {
	case <-release:
	case <-time.After(2 * time.Second):
		if released.CompareAndSwap(false, true) {
			close(release)
		}
		t.Errorf("%s dependency traversal did not use concurrent workers", phase)
	}
	return func() {
		active.Add(-1)
	}
}

// stubDryRunProcessInstanceAPI supplies only the operations exercised by its isolated fixtures.
type stubDryRunProcessInstanceAPI struct {
	API
	searchForProcessInstancesPage func(context.Context, d.ProcessInstanceFilter, d.ProcessInstancePageRequest, ...services.CallOption) (d.ProcessInstancePage, error)
	ancestryResult                func(context.Context, string, ...services.CallOption) (pitraversal.Result, error)
	descendantsResult             func(context.Context, string, ...services.CallOption) (pitraversal.Result, error)
}

func (s stubDryRunProcessInstanceAPI) CreateProcessInstance(context.Context, d.ProcessInstanceData, ...services.CallOption) (d.ProcessInstanceCreation, error) {
	return d.ProcessInstanceCreation{}, errors.New("unexpected create process instance")
}

func (s stubDryRunProcessInstanceAPI) GetProcessInstance(context.Context, string, ...services.CallOption) (d.ProcessInstance, error) {
	return d.ProcessInstance{}, errors.New("unexpected get process instance")
}

func (s stubDryRunProcessInstanceAPI) SearchProcessInstanceVariables(context.Context, string, ...services.CallOption) ([]d.ProcessInstanceVariable, error) {
	return nil, errors.New("unexpected search process instance variables")
}

func (s stubDryRunProcessInstanceAPI) UpdateProcessInstanceVariables(context.Context, string, map[string]any, ...services.CallOption) (d.ProcessInstanceVariableUpdateResponse, error) {
	return d.ProcessInstanceVariableUpdateResponse{}, errors.New("unexpected update process instance variables")
}

func (s stubDryRunProcessInstanceAPI) GetDirectChildrenOfProcessInstance(context.Context, string, ...services.CallOption) ([]d.ProcessInstance, error) {
	return nil, errors.New("unexpected get direct children")
}

func (s stubDryRunProcessInstanceAPI) FilterProcessInstanceWithOrphanParent(context.Context, []d.ProcessInstance, ...services.CallOption) ([]d.ProcessInstance, error) {
	return nil, errors.New("unexpected orphan parent filter")
}

func (s stubDryRunProcessInstanceAPI) SearchForProcessInstancesPage(ctx context.Context, filter d.ProcessInstanceFilter, page d.ProcessInstancePageRequest, opts ...services.CallOption) (d.ProcessInstancePage, error) {
	if s.searchForProcessInstancesPage == nil {
		return d.ProcessInstancePage{}, errors.New("unexpected search process instances page")
	}
	return s.searchForProcessInstancesPage(ctx, filter, page, opts...)
}

func (s stubDryRunProcessInstanceAPI) SearchForProcessInstances(context.Context, d.ProcessInstanceFilter, int32, ...services.CallOption) ([]d.ProcessInstance, error) {
	return nil, errors.New("unexpected search process instances")
}

func (s stubDryRunProcessInstanceAPI) CancelProcessInstance(context.Context, string, ...services.CallOption) (d.CancelResponse, []d.ProcessInstance, error) {
	return d.CancelResponse{}, nil, errors.New("unexpected cancel process instance")
}

func (s stubDryRunProcessInstanceAPI) DeleteProcessInstance(context.Context, string, ...services.CallOption) (d.DeleteResponse, error) {
	return d.DeleteResponse{}, errors.New("unexpected delete process instance")
}

func (s stubDryRunProcessInstanceAPI) GetProcessInstanceStateByKey(context.Context, string, ...services.CallOption) (d.State, d.ProcessInstance, error) {
	return "", d.ProcessInstance{}, errors.New("unexpected get process instance state")
}

func (s stubDryRunProcessInstanceAPI) WaitForProcessInstanceState(context.Context, string, d.States, ...services.CallOption) (d.StateResponse, d.ProcessInstance, error) {
	return d.StateResponse{}, d.ProcessInstance{}, errors.New("unexpected wait for process instance state")
}

func (s stubDryRunProcessInstanceAPI) WaitForProcessInstanceExpectation(context.Context, string, d.ProcessInstanceExpectationRequest, ...services.CallOption) (d.ProcessInstanceExpectationResponse, d.ProcessInstance, error) {
	return d.ProcessInstanceExpectationResponse{}, d.ProcessInstance{}, errors.New("unexpected wait for process instance expectation")
}

func (s stubDryRunProcessInstanceAPI) Ancestry(context.Context, string, ...services.CallOption) (string, []string, map[string]d.ProcessInstance, error) {
	return "", nil, nil, errors.New("unexpected ancestry")
}

func (s stubDryRunProcessInstanceAPI) Descendants(context.Context, string, ...services.CallOption) ([]string, map[string][]string, map[string]d.ProcessInstance, error) {
	return nil, nil, nil, errors.New("unexpected descendants")
}

func (s stubDryRunProcessInstanceAPI) Family(context.Context, string, ...services.CallOption) ([]string, map[string][]string, map[string]d.ProcessInstance, error) {
	return nil, nil, nil, errors.New("unexpected family")
}

func (s stubDryRunProcessInstanceAPI) AncestryResult(ctx context.Context, key string, opts ...services.CallOption) (pitraversal.Result, error) {
	if s.ancestryResult == nil {
		return pitraversal.Result{}, errors.New("unexpected ancestry result")
	}
	return s.ancestryResult(ctx, key, opts...)
}

func (s stubDryRunProcessInstanceAPI) DescendantsResult(ctx context.Context, root string, opts ...services.CallOption) (pitraversal.Result, error) {
	if s.descendantsResult == nil {
		return pitraversal.Result{}, errors.New("unexpected descendants result")
	}
	return s.descendantsResult(ctx, root, opts...)
}

func (s stubDryRunProcessInstanceAPI) FamilyResult(context.Context, string, ...services.CallOption) (pitraversal.Result, error) {
	return pitraversal.Result{}, errors.New("unexpected family result")
}

func (s stubDryRunProcessInstanceAPI) GetProcessInstances(context.Context, typex.Keys, int, ...services.CallOption) ([]d.ProcessInstance, error) {
	return nil, errors.New("unexpected get process instances")
}

func (s stubDryRunProcessInstanceAPI) WaitForProcessInstancesState(context.Context, typex.Keys, d.States, int, ...services.CallOption) (d.StateResponses, error) {
	return d.StateResponses{}, errors.New("unexpected wait for process instances state")
}

func (s stubDryRunProcessInstanceAPI) WaitForProcessInstancesExpectation(context.Context, typex.Keys, d.ProcessInstanceExpectationRequest, int, ...services.CallOption) (d.ProcessInstanceExpectationResponses, error) {
	return d.ProcessInstanceExpectationResponses{}, errors.New("unexpected wait for process instances expectation")
}

type stubDryRunIncidentAPI struct{}

func (stubDryRunIncidentAPI) SearchIncidentsPage(context.Context, d.IncidentFilter, d.IncidentPageRequest, ...services.CallOption) (d.IncidentPage, error) {
	return d.IncidentPage{}, errors.New("unexpected incident page search")
}

func (stubDryRunIncidentAPI) SearchProcessInstanceIncidents(context.Context, string, ...services.CallOption) ([]d.ProcessInstanceIncidentDetail, error) {
	return nil, errors.New("unexpected process instance incident search")
}

// ValidateProcessInstanceStates permits existing fixtures independently of version policy.
func (s stubDryRunProcessInstanceAPI) ValidateProcessInstanceStates(d.States) error { return nil }

// ValidateProcessInstanceSuspension keeps unrelated legacy fixtures explicitly unsupported.
func (stubDryRunProcessInstanceAPI) ValidateProcessInstanceSuspension() error {
	return d.ErrUnsupported
}

// SuspendProcessInstance prevents accidental mutation through unrelated legacy fixtures.
func (stubDryRunProcessInstanceAPI) SuspendProcessInstance(context.Context, string, ...services.CallOption) (d.ProcessInstanceSuspensionResult, error) {
	return d.ProcessInstanceSuspensionResult{}, d.ErrUnsupported
}

// ValidateProcessInstanceResumption keeps unrelated legacy fixtures explicitly unsupported.
func (stubDryRunProcessInstanceAPI) ValidateProcessInstanceResumption() error {
	return d.ErrUnsupported
}

// ResumeProcessInstance prevents accidental mutation through unrelated legacy fixtures.
func (stubDryRunProcessInstanceAPI) ResumeProcessInstance(context.Context, string, ...services.CallOption) (d.ProcessInstanceResumptionResult, error) {
	return d.ProcessInstanceResumptionResult{}, d.ErrUnsupported
}

// ValidateProcessInstanceSearchFilter keeps isolated fixtures independent of adapter capability policy.
func (s stubDryRunProcessInstanceAPI) ValidateProcessInstanceSearchFilter(d.ProcessInstanceFilter) error {
	return nil
}

// ProcessInstanceSearchTenant supplies the unfiltered context used by owned planning fixtures.
func (stubDryRunProcessInstanceAPI) ProcessInstanceSearchTenant(...services.CallOption) string {
	return ""
}

// DeleteProcessInstanceExact delegates only to the test-owned deletion stub.
func (s stubDryRunProcessInstanceAPI) DeleteProcessInstanceExact(ctx context.Context, key string, opts ...services.CallOption) (d.DeleteResponse, error) {
	return s.DeleteProcessInstance(ctx, key, opts...)
}

// TestPurgeSkipListenersFrozenDryRunRejectsAncestryDisagreement prevents approval when the
// descendant list contradicts an otherwise complete seed ancestry.
func TestPurgeSkipListenersFrozenDryRunRejectsAncestryDisagreement(t *testing.T) {
	t.Parallel()
	root := d.ProcessInstance{Key: "101", ProcessDefinitionKey: "10", TenantId: "tenant", State: d.StateActive}
	child := d.ProcessInstance{Key: "102", ParentKey: "101", ProcessDefinitionKey: "20", TenantId: "tenant", State: d.StateActive}
	api := stubDryRunProcessInstanceAPI{
		ancestryResult: func(_ context.Context, key string, _ ...services.CallOption) (pitraversal.Result, error) {
			parent := root
			parent.ProcessDefinitionKey = "30"
			return pitraversal.Result{StartKey: key, RootKey: root.Key, Keys: []string{child.Key, root.Key}, Chain: map[string]d.ProcessInstance{root.Key: parent, child.Key: child}, Outcome: pitraversal.OutcomeComplete}, nil
		},
		descendantsResult: func(_ context.Context, key string, opts ...services.CallOption) (pitraversal.Result, error) {
			require.True(t, services.ApplyCallOptions(opts).RequireExplicitProcessInstanceContinuation)
			return pitraversal.Result{StartKey: key, RootKey: key, Keys: []string{root.Key, child.Key}, Chain: map[string]d.ProcessInstance{root.Key: root, child.Key: child}, Outcome: pitraversal.OutcomeComplete}, nil
		},
	}
	families, err := DryRunFrozenCancellationFamilies(context.Background(), api, []d.ProcessInstance{child}, 1)
	require.ErrorIs(t, err, d.ErrPrecondition)
	require.Empty(t, families)
}
