// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"
	"strings"
)

// knownMutationOutcome allows only established lifecycle facts into human details.
// Error, message and unknown status strings remain machine evidence.
func knownMutationOutcome(status string) string {
	switch status {
	case "planned", "submitted", "confirmed", "skipped", "unchanged", "mutation_failed", "confirmation_failed":
		return status
	default:
		return "unknown"
	}
}

// mutationFailureReason groups existing lifecycle evidence without parsing backend errors.
func mutationFailureReason(status string, accepted bool, confirmation string) string {
	switch status {
	case "planned", "submitted", "confirmed", "unchanged":
		return ""
	case "skipped":
		return "not attempted"
	case "confirmation_failed":
		if accepted && confirmation == "not_started" {
			return "confirmation not started"
		}
		return "confirmation failed"
	case "mutation_failed":
		return "mutation failed"
	default:
		return "unknown outcome"
	}
}

// boundedMutationFailureGroups preserves first-seen order and caps distinct groups,
// so repeated failures cannot grow a final diagnostic with the collection size.
func boundedMutationFailureGroups(reasons []string) string {
	counts := map[string]int{}
	order := []string{}
	for _, reason := range reasons {
		if reason == "" {
			continue
		}
		if counts[reason] == 0 {
			order = append(order, reason)
		}
		counts[reason]++
	}
	if len(order) == 0 {
		return "operation failed: 1"
	}
	parts := []string{}
	other := 0
	for i, reason := range order {
		if i < 3 {
			parts = append(parts, fmt.Sprintf("%s: %d", reason, counts[reason]))
		} else {
			other += counts[reason]
		}
	}
	if other > 0 {
		parts = append(parts, fmt.Sprintf("other failures: %d", other))
	}
	return strings.Join(parts, "; ")
}
