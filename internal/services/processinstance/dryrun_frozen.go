// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package processinstance

import (
	"context"
	"fmt"
	"slices"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services"
	pitraversal "github.com/grafvonb/c8volt/internal/services/processinstance/traversal"
	"github.com/grafvonb/c8volt/typex"
)

// DryRunFrozenCancellationFamilies expands unfinished seeds once and checks each observed path
// against the same parent-first graph used to compute the preview.
func DryRunFrozenCancellationFamilies(ctx context.Context, api API, seeds []d.ProcessInstance, workers int, opts ...services.CallOption) ([]d.ProcessInstanceMutationFamily, error) {
	if len(seeds) == 0 {
		return nil, ctx.Err()
	}
	keys := make(typex.Keys, 0, len(seeds))
	for _, seed := range seeds {
		keys = append(keys, seed.Key)
	}
	// Exact-key family expansion must observe any conflicting tenant instead of
	// dropping a child through a search filter. Identity checks below enforce the scope.
	opts = append(slices.Clone(opts), services.WithIgnoreTenant(), func(cfg *services.CallCfg) {
		cfg.RequireExplicitProcessInstanceContinuation = true
	})
	expansion, ancestry, descendants, err := dryRunCancelOrDeletePlan(ctx, api, keys, workers, opts...)
	if err != nil {
		return nil, err
	}
	if expansion.Outcome != d.TraversalOutcomeComplete || expansion.Warning != "" || len(expansion.MissingAncestors) != 0 ||
		len(ancestry) != len(seeds) || len(descendants) != len(expansion.Roots) {
		return nil, incompleteFrozenCancellation()
	}
	families := freezeProcessInstanceMutationFamilies(descendants, d.PurgeProcessInstanceFacts)
	if err := ValidateProcessInstanceDeletionFamilies(families); err != nil {
		return nil, err
	}

	members := make(map[string]d.ProcessInstance, len(expansion.Collected))
	for i, family := range families {
		walk := descendants[i]
		if walk.Outcome != pitraversal.OutcomeComplete || walk.Warning != "" || len(walk.MissingAncestors) != 0 ||
			walk.StartKey != expansion.Roots[i] || family.RootKey != expansion.Roots[i] || len(walk.Chain) != len(family.Keys) {
			return nil, incompleteFrozenCancellation()
		}
		root := family.Items[0]
		for _, member := range family.Items {
			if member.TenantId == "" || member.TenantId != root.TenantId ||
				!canonicalFrozenInstanceKey(member.Key) || !canonicalFrozenInstanceKey(member.ProcessDefinitionKey) || root.ParentKey != "" {
				return nil, incompleteFrozenCancellation()
			}
			members[member.Key] = member
		}
		for parent, children := range walk.Edges {
			if walk.Chain[parent].Key != parent {
				return nil, incompleteFrozenCancellation()
			}
			for _, child := range children {
				if member := walk.Chain[child]; member.Key != child || member.ParentKey != parent {
					return nil, incompleteFrozenCancellation()
				}
			}
		}
	}
	for i, seed := range seeds {
		if !sameFrozenInstanceIdentity(seed, members[seed.Key]) || !frozenAncestryMatches(seed.Key, ancestry[i], members) {
			return nil, incompleteFrozenCancellation()
		}
	}
	return families, nil
}

// frozenAncestryMatches requires an unbroken path from the observed seed to its approved root.
func frozenAncestryMatches(seed string, walk pitraversal.Result, members map[string]d.ProcessInstance) bool {
	if walk.Outcome != pitraversal.OutcomeComplete || walk.Warning != "" || len(walk.MissingAncestors) != 0 ||
		walk.StartKey != seed || len(walk.Keys) == 0 || walk.Keys[0] != seed ||
		walk.RootKey != walk.Keys[len(walk.Keys)-1] || len(walk.Keys) != len(walk.Chain) {
		return false
	}
	for i, key := range walk.Keys {
		observed, ok := walk.Chain[key]
		frozen := members[key]
		if !ok || observed.Key != key || !sameFrozenInstanceIdentity(observed, frozen) {
			return false
		}
		var expectedParent string
		if i+1 < len(walk.Keys) {
			expectedParent = walk.Keys[i+1]
		}
		if frozen.ParentKey != expectedParent {
			return false
		}
	}
	return true
}

// sameFrozenInstanceIdentity allows state transitions between reads while requiring stable membership.
func sameFrozenInstanceIdentity(a, b d.ProcessInstance) bool {
	return a.Key == b.Key && a.ParentKey == b.ParentKey && a.ProcessDefinitionKey == b.ProcessDefinitionKey && a.TenantId == b.TenantId
}

// canonicalFrozenInstanceKey accepts the positive decimal keys used by scoped listener discovery.
func canonicalFrozenInstanceKey(key string) bool {
	normalized, ok := d.CanonicalJobScopeKey(key)
	return ok && normalized == key
}

// incompleteFrozenCancellation classifies unproven membership without reporting transport details.
func incompleteFrozenCancellation() error {
	return fmt.Errorf("%w: cancellation preview requires complete and consistent families", d.ErrPrecondition)
}
