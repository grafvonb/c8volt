// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package common

import (
	"encoding/json"

	d "github.com/grafvonb/c8volt/internal/domain"
)

// SearchPageTotalKnown distinguishes a wire zero from missing or null metadata.
// A generated-client test double may supply a typed response without raw bytes.
func SearchPageTotalKnown(body []byte) bool {
	if len(body) == 0 {
		return true
	}
	var metadata struct {
		Page struct {
			TotalItems *int64 `json:"totalItems"`
		} `json:"page"`
	}
	return json.Unmarshal(body, &metadata) == nil && metadata.Page.TotalItems != nil
}

// ProcessDefinitionPageOverflow classifies exact exhaustion and preserves cursor
// continuation across sparse or capped pages. The walker validates raw progress.
func ProcessDefinitionPageOverflow(req d.ProcessDefinitionPageRequest, itemCount int, total int64, capped, known bool) d.ProcessInstanceOverflowState {
	if !known || total < 0 {
		return d.ProcessInstanceOverflowStateIndeterminate
	}
	position := int64(req.From) + int64(itemCount)
	if total > position || (capped && (total == position || itemCount > 0)) {
		return d.ProcessInstanceOverflowStateHasMore
	}
	if total == 0 && itemCount > 0 {
		return d.ProcessInstanceOverflowStateIndeterminate
	}
	return d.ProcessInstanceOverflowStateNoMore
}

// ProcessInstanceScopePageOverflow classifies older adapters' metadata for
// dependent job selection, which needs proof even when no instances are observed.
func ProcessInstanceScopePageOverflow(req d.ProcessInstancePageRequest, itemCount int, total int64, capped bool, cursor string) d.ProcessInstanceOverflowState {
	position := int64(req.From) + int64(itemCount)
	if itemCount == 0 {
		if total > position || (capped && total == position) {
			if cursor != "" && cursor != req.After {
				return d.ProcessInstanceOverflowStateHasMore
			}
			return d.ProcessInstanceOverflowStateIndeterminate
		}
		return d.ProcessInstanceOverflowStateNoMore
	}
	if total > position || (capped && (total == position || (req.Size > 0 && itemCount >= int(req.Size)))) {
		return d.ProcessInstanceOverflowStateHasMore
	}
	if capped || total == 0 {
		return d.ProcessInstanceOverflowStateIndeterminate
	}
	return d.ProcessInstanceOverflowStateNoMore
}
