// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestOperationalErrorMutationSuccess requires successful, preview and no-op summaries
// to remain INFO records on the configured logger, including inherited destinations.
func TestOperationalErrorMutationSuccess(t *testing.T) {
	isolateRequestRateEnvironment(t)
	for _, area := range []string{"incident", "process", "task"} {
		for _, scenario := range []string{"success", "confirmed", "dryrun", "noop"} {
			for _, format := range []string{"plain-time", "json"} {
				for _, route := range []string{"configured", "inherited", "logger"} {
					for _, mode := range []string{"normal", "verbose", "quiet", "warn", "error"} {
						t.Run(area+"/"+scenario+"/"+format+"/"+route+"/"+mode, func(t *testing.T) {
							flags, level := []string{}, "info"
							switch mode {
							case "verbose":
								flags = []string{"--verbose"}
							case "quiet":
								flags = []string{"--quiet"}
							case "warn", "error":
								level = mode
							}
							out, stderr, logs, counts := runMutationOperationalInvocation(t, area, scenario, format, level, route, flags, 0)
							require.Empty(t, out)
							require.Empty(t, stderr)
							records := bulkCompletionDiagnosticRecords(t, logs, format)
							if mode == "quiet" || mode == "warn" || mode == "error" {
								require.Empty(t, records)
							} else {
								infos := []string{}
								for _, r := range records {
									require.Equal(t, "INFO", r[0])
									infos = append(infos, r[1])
								}
								var summary string
								switch area {
								case "incident":
									summary = "resolved: 3 (confirmed/submitted/skipped: 3, failed: 0)"
									if scenario == "dryrun" {
										summary = "dry run: resolve incidents: 3 target(s) checked, 3 ready or already skipped, 0 failed; no changes applied"
									}
								case "process":
									summary = "updated: 3 (mutation accepted: 3, unchanged: 0, failed: 0, skipped: 0)"
									if scenario == "dryrun" {
										summary = "dry run: update process-instance variables: 3 process instance(s), 3 change(s), 0 addition(s), 0 unchanged, 0 untouched; no changes applied"
									}
									if scenario == "noop" {
										summary = "plan: update process-instance variables: nothing to update (3 requested value(s) already match visible variables); no confirmation required"
									}
								case "task":
									summary = "updated: 3 (confirmed/submitted: 3, unchanged: 0, failed: 0, skipped: 0)"
									if scenario == "dryrun" {
										summary = "dry run: update user-task variables: 3 user task(s), 3 change(s), 0 addition(s), 0 unchanged, 0 untouched; no changes applied"
									}
									if scenario == "noop" {
										summary = "plan: update user-task variables: nothing to update (3 requested value(s) already match visible variables); no confirmation required"
									}
								}
								require.Contains(t, infos, summary)
							}
							writes := 0
							for _, request := range counts {
								if strings.HasPrefix(request, "PUT ") || strings.HasSuffix(request, "/resolution") {
									writes++
								}
							}
							want := 3
							if area == "task" {
								want = 2
							}
							if scenario == "dryrun" || scenario == "noop" {
								want = 0
							}
							require.Equal(t, want, writes)
							requests := map[string]int{"incident": 6, "process": 9, "task": 8}[area]
							if scenario == "confirmed" {
								requests += 3
							}
							if scenario == "dryrun" || scenario == "noop" {
								requests = map[string]int{"incident": 3, "process": 6, "task": 6}[area]
							}
							require.Len(t, counts, requests, "reporting must add no discovery or confirmation requests")
						})
					}
				}
			}
		}
	}
}

// TestOperationalErrorIncidentNoSubmission keeps no-wait previews and skipped incidents successful, never accepted.
func TestOperationalErrorIncidentNoSubmission(t *testing.T) {
	isolateRequestRateEnvironment(t)
	for _, scenario := range []string{"dryrun", "noop"} {
		t.Run(scenario, func(t *testing.T) {
			out, stderr, logs, counts := runMutationOperationalInvocation(t, "incident", scenario, "json", "info", "logger", []string{"--quiet", "--json", "--automation"}, 0)
			require.Empty(t, stderr)
			require.Empty(t, logs)
			require.Len(t, counts, 3)
			e := decodeSingleProcessInstanceOutcomeEnvelope(t, out)
			require.Equal(t, "succeeded", e["outcome"])
			payload := requireJSONObject(t, e["payload"])
			require.Equal(t, false, payload["mutationSubmitted"])
			for _, raw := range requireJSONItems(t, payload["items"], 3) {
				item := requireJSONObject(t, raw)
				require.Equal(t, false, item["mutationSubmitted"])
				require.Equal(t, false, item["mutationAccepted"])
			}
		})
	}
}
