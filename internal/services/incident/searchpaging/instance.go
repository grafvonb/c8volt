// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package searchpaging

import (
	"context"
	"fmt"

	d "github.com/grafvonb/c8volt/internal/domain"
	"github.com/grafvonb/c8volt/internal/services/processinstance/searchpaging"
)

// InstancePage holds raw per-instance incident observations before local filtering.
type InstancePage struct {
	Items     []d.ProcessInstanceIncidentDetail
	Total     int64
	Capped    bool
	EndCursor string
}

// SearchInstance follows raw incident pages and returns matches only after
// proving exhaustion. Lookup failures retain their original error class.
func SearchInstance(ctx context.Context, fetch func(d.IncidentPageRequest) (InstancePage, error), matches func(d.ProcessInstanceIncidentDetail) bool) ([]d.ProcessInstanceIncidentDetail, error) {
	result, err := SearchInstanceWithPartialResults(ctx, fetch, matches)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// SearchInstanceWithPartialResults proves exhaustion with the same paging
// guards and returns earlier observations alongside an incomplete lookup error.
func SearchInstanceWithPartialResults(ctx context.Context, fetch func(d.IncidentPageRequest) (InstancePage, error), matches func(d.ProcessInstanceIncidentDetail) bool) ([]d.ProcessInstanceIncidentDetail, error) {
	req := d.ProcessInstancePageRequest{Size: 1000}
	seenCursors := make(map[string]struct{})
	seenKeys := make(map[string]struct{})
	exactTotal, lowerBound := int64(-1), int64(-1)
	var result []d.ProcessInstanceIncidentDetail

	for {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		page, err := fetch(d.IncidentPageRequest{From: req.From, Size: req.Size, After: req.After})
		if err != nil {
			return result, err
		}
		if err := ctx.Err(); err != nil {
			return result, err
		}

		prior := result
		previous := len(seenKeys)
		for _, item := range page.Items {
			if item.IncidentKey == "" {
				return prior, invalidMetadata("incident without key")
			}
			if _, seen := seenKeys[item.IncidentKey]; !seen {
				seenKeys[item.IncidentKey] = struct{}{}
				if matches(item) {
					result = append(result, item)
				}
			}
		}
		observed := int64(len(seenKeys))
		if req.From > 0 && req.After == "" && len(page.Items) > 0 && observed == int64(previous) {
			return result, invalidMetadata("offset page did not advance")
		}
		if page.Total < 0 {
			return prior, invalidMetadata("negative reported total")
		}
		if !page.Capped && (page.Total < observed || page.Total <= lowerBound || (exactTotal >= 0 && page.Total != exactTotal)) {
			return prior, invalidMetadata("contradictory reported total")
		}
		if page.Capped {
			lowerBound = max(lowerBound, page.Total)
			if exactTotal >= 0 && lowerBound >= exactTotal {
				return prior, invalidMetadata("capped total contradicts earlier exact total")
			}
			// A terminal probe can prove exhaustion only after it has seen
			// more distinct incidents than the reported cap.
			if len(page.Items) == 0 && page.EndCursor == "" && observed > lowerBound && (exactTotal < 0 || observed == exactTotal) {
				return result, nil
			}
		} else {
			exactTotal = page.Total
			if observed == exactTotal {
				return result, nil
			}
		}
		if page.EndCursor == "" && (req.After != "" || len(page.Items) == 0) {
			return result, invalidMetadata("missing continuation progress")
		}
		if page.EndCursor == "" && !page.Capped && int64(req.From)+int64(len(page.Items)) >= page.Total {
			return result, invalidMetadata("offset reached reported total before all incidents were observed")
		}
		req, err = searchpaging.AdvanceExplicit(req, page.EndCursor, len(page.Items), seenCursors)
		if err != nil {
			return result, fmt.Errorf("advancing incident page: %w", err)
		}
	}
}

// invalidMetadata keeps malformed lookup errors bounded and cursor-free.
func invalidMetadata(reason string) error {
	return fmt.Errorf("%w: invalid process-instance incident search metadata: %s", d.ErrMalformedResponse, reason)
}
