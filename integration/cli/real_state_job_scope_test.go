// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build integration

package cli_test

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grafvonb/c8volt/c8volt/job"
	"github.com/stretchr/testify/require"
)

//go:embed testdata/scoped-job.bpmn
var scopedJobBPMN string

// TestRealStateJobsFamilyProcessScope exercises process-scoped job selection on
// owned definitions with identical job types, so job predicates alone cannot pass.
func TestRealStateJobsFamilyProcessScope(t *testing.T) {
	for _, profile := range selectedRealStateProfiles(t) {
		t.Run(profile.Name, func(t *testing.T) {
			id := "ScopedJob_" + sanitizeEvidenceName(suite.marker+"-"+profile.Name)
			fixture := scopedJobFixture{profile: profile, jobType: id + "_worker"}
			original := fixture.deploy(t, id, "original")
			current := fixture.deploy(t, id, "current")
			unrelated := fixture.deploy(t, id+"_other", "original")
			require.NotEqual(t, original.DefinitionKey, current.DefinitionKey)
			require.Greater(t, current.DefinitionVersion, original.DefinitionVersion)

			matches := fixture.start(t, original, "selected", 2)
			sameDefinitionControl := fixture.start(t, original, "excluded", 1)[0]
			otherVersion := fixture.start(t, current, "selected", 1)[0]
			otherDefinition := fixture.start(t, unrelated, "selected", 1)[0]
			originalJobs := append(slices.Clone(matches), sameDefinitionControl)
			primaryJobs := append(slices.Clone(originalJobs), otherVersion)
			byVariable := []string{"--pd-key", original.DefinitionKey, "--pi-state", "active", "--roots-only", "--var", `c8voltITScope="selected"`}

			t.Run("native_definition_id_and_key", func(t *testing.T) {
				fixture.assertSelection(t, "id", true, []string{"-b", id}, primaryJobs)
				fixture.assertSelection(t, "key", true, []string{"--pd-key", original.DefinitionKey}, originalJobs)
			})

			t.Run("definition_version_and_tag", func(t *testing.T) {
				fixture.assertSelection(t, "version", true, []string{"-b", id, "--pd-version", fmt.Sprint(original.DefinitionVersion)}, originalJobs)
				fixture.assertSelection(t, "tag", true, []string{"-b", id, "--pd-version-tag", "current"}, []realStateJob{otherVersion})
			})

			t.Run("explicit_owner_union_and_cap", func(t *testing.T) {
				// Use owners from different definitions and repeat one across both input forms.
				scope := []string{"--pi-key", otherDefinition.ProcessInstanceKey + "," + matches[0].ProcessInstanceKey,
					"--pi-key", otherDefinition.ProcessInstanceKey}
				fixture.assertSelection(t, "owners", true, scope, []realStateJob{otherDefinition, matches[0]})
				fixture.assertCap(t, "owners-capped", scope, []realStateJob{otherDefinition, matches[0]})
			})

			t.Run("process_and_job_predicate_intersection", func(t *testing.T) {
				fixture.assertSelection(t, "variables", true, byVariable, matches)
				// One of the matching owners has a different element instance key.
				elementScope := append(slices.Clone(byVariable), "--element-instance-key", matches[1].ElementInstanceKey)
				fixture.assertSelection(t, "element", true, elementScope, matches[1:])
			})

			t.Run("empty_scope_is_a_no_op", func(t *testing.T) {
				scope := []string{"-b", id, "--pd-version-tag", "absent"}
				fixture.assertSelection(t, "empty", true, scope, nil)
				report := scopedJobPayload[job.CompletionBatchReport](t, fixture.run(t, "execute-empty",
					slices.Concat([]string{"--automation", "--quiet", "--json", "update", "job", "--complete", "--no-wait"}, fixture.filters(true), scope)...), "succeeded")
				require.Equal(t, job.CompletionBatchFinished, report.Status)
				require.Equal(t, job.CompletionReasonExhausted, report.CompletionReason)
				require.Equal(t, job.CompletionCounts{}, report.Counts)
				require.Equal(t, []job.CompletionOutcome{}, report.Outcomes)
				require.Nil(t, report.Candidates)
				fixture.assertCreated(t, append(slices.Clone(primaryJobs), otherDefinition))
			})

			t.Run("capped_completion_leaves_other_jobs_created", func(t *testing.T) {
				selected := fixture.assertCap(t, "complete-capped", byVariable, matches)
				report := scopedJobPayload[job.CompletionBatchReport](t, fixture.run(t, "complete-capped-execute",
					slices.Concat([]string{"--automation", "--quiet", "--json", "update", "job", "--complete", "--no-wait", "--limit", "1"}, fixture.filters(true), byVariable)...), "accepted")
				require.Equal(t, job.CompletionBatchFinished, report.Status)
				require.Equal(t, job.CompletionCounts{Selected: 1, Accepted: 1}, report.Counts)
				require.Len(t, report.Outcomes, 1)
				outcome := report.Outcomes[0]
				require.Equal(t, selected.Key, outcome.Candidate.Key)
				require.Equal(t, selected.ProcessInstanceKey, outcome.Candidate.ProcessInstanceKey)
				require.Equal(t, job.CompletionDispositionAccepted, outcome.Disposition)
				require.Equal(t, job.CompletionSubmissionAccepted, outcome.Submission.Status)
				require.NoError(t, requireProcessInstanceStateEventually(t, profile, selected.ProcessInstanceKey, []string{"COMPLETED"}, 30*time.Second))
				for _, other := range append(slices.Clone(primaryJobs), otherDefinition) {
					if other.Key != selected.Key {
						fixture.assertCreated(t, []realStateJob{other})
					}
				}
			})

			t.Run("direct_incident_message_selects_its_owner", func(t *testing.T) {
				incidentJobs := fixture.start(t, current, "incidents", 2)
				fixture.failForIncident(t, incidentJobs[0], "scope match: stock unavailable")
				fixture.failForIncident(t, incidentJobs[1], "scope control: billing unavailable")
				scope := []string{"--pd-key", current.DefinitionKey, "--direct-incidents-only", "--incident-error-type", "JOB_NO_RETRIES"}
				fixture.assertSelection(t, "all-direct-incidents", false, scope, incidentJobs)
				filtered := append(slices.Clone(scope), "--incident-error-message", "STOCK UNAVAILABLE")
				fixture.assertSelection(t, "matching-incident", false, filtered, incidentJobs[:1])
			})
		})
	}
}

type scopedJobFixture struct {
	profile integrationProfile
	jobType string
}

func (f scopedJobFixture) deploy(t *testing.T, id, tag string) seededDeployment {
	t.Helper()
	data := strings.NewReplacer("__PROCESS_ID__", id, "__VERSION_TAG__", tag, "__JOB_TYPE__", f.jobType).Replace(scopedJobBPMN)
	path := filepath.Join(t.TempDir(), "scoped-job.bpmn")
	require.NoError(t, os.WriteFile(path, []byte(data), 0600))
	result := f.run(t, "deploy-"+id+"-"+tag, "--automation", "--json", "deploy", "pd", "--file", path)
	var deployments []seededDeployment
	require.NoError(t, decodeCommandPayload(result.Stdout, &deployments))
	require.Len(t, deployments, 1)
	definition := deployments[0]
	require.Equal(t, id, definition.DefinitionID)
	require.NotEmpty(t, definition.DefinitionKey)
	t.Cleanup(func() {
		// The key comes from this run's unique BPMN ID and version.
		result := runC8VoltForProfile(t, f.profile.Name, sanitizeEvidenceName(t.Name())+"-cleanup-"+definition.DefinitionKey,
			"--automation", "--json", "delete", "pd", "--key", definition.DefinitionKey, "--force")
		if err := requireVolumeCommandSuccess(result, "delete owned scoped-job definition"); err != nil {
			t.Error(err)
		}
	})
	require.Positive(t, definition.DefinitionVersion)
	return definition
}

func (f scopedJobFixture) start(t *testing.T, definition seededDeployment, cohort string, count int) []realStateJob {
	t.Helper()
	result := f.run(t, "run-"+definition.DefinitionKey+"-"+cohort, "--automation", "--json", "run", "pi",
		"--pd-key", definition.DefinitionKey, "--count", fmt.Sprint(count),
		"--set-vars", fmt.Sprintf(`{"c8voltITRunId":%q,"c8voltITScope":%q}`, suite.marker, cohort))
	var instances seededProcessInstances
	require.NoError(t, decodeCommandPayload(result.Stdout, &instances))
	keys := processInstanceKeys(instances)
	require.Len(t, keys, count)
	jobs := make([]realStateJob, 0, count)
	for _, key := range keys {
		// The pre-existing singular path establishes fixture truth independently
		// of definition, multi-owner, and instance discovery in the new paths.
		found, read := pollRealStateJobsForProcessInstance(t, f.profile, sanitizeEvidenceName(t.Name())+"-seed-job-"+key, key)
		require.NoError(t, requireVolumeCommandSuccess(read, "discover owned fixture job"))
		require.Len(t, found, 1, "process instance %s", key)
		require.Equal(t, f.jobType, found[0].Type)
		require.Equal(t, "CREATED", found[0].State)
		require.NotEmpty(t, found[0].ElementInstanceKey)
		jobs = append(jobs, found[0])
	}
	return jobs
}

func (f scopedJobFixture) assertSelection(t *testing.T, label string, createdOnly bool, scope []string, want []realStateJob) {
	t.Helper()
	filters := f.filters(createdOnly)
	wantKeys := make([]string, 0, len(want))
	owners := make(map[string]string, len(want))
	for _, item := range want {
		wantKeys = append(wantKeys, item.Key)
		owners[item.Key] = item.ProcessInstanceKey
	}
	slices.SortFunc(wantKeys, compareScopedJobKeys)

	result := scopedJobPayload[job.SearchResult](t, f.run(t, label+"-json",
		slices.Concat([]string{"--automation", "--quiet", "--json", "get", "job"}, filters, scope)...), "succeeded")
	require.NotNil(t, result.Items, "JSON items must be an array, even when empty")
	actual := make([]string, 0, len(result.Items))
	for _, item := range result.Items {
		actual = append(actual, item.Key)
		require.Equal(t, owners[item.Key], item.ProcessInstanceKey)
	}
	require.Equal(t, wantKeys, actual)
	keys := f.run(t, label+"-keys", slices.Concat([]string{"--quiet", "--keys-only", "get", "job"}, filters, scope)...)
	var expectedOutput strings.Builder
	for _, key := range wantKeys {
		expectedOutput.WriteString(key + "\n")
	}
	require.Equal(t, expectedOutput.String(), keys.Stdout)
	total := f.run(t, label+"-total", slices.Concat([]string{"get", "job", "--total"}, filters, scope)...)
	require.Equal(t, fmt.Sprintf("%d\n", len(want)), total.Stdout)
	f.assertPreview(t, label, filters, scope, wantKeys, false)
}

func (f scopedJobFixture) assertCap(t *testing.T, label string, scope []string, jobs []realStateJob) realStateJob {
	t.Helper()
	selected := slices.MinFunc(jobs, func(a, b realStateJob) int { return compareScopedJobKeys(a.Key, b.Key) })
	filters := append(f.filters(true), "--limit", "1")
	keys := f.run(t, label+"-keys", slices.Concat([]string{"--quiet", "--keys-only", "get", "job"}, filters, scope)...)
	require.Equal(t, selected.Key+"\n", keys.Stdout)
	f.assertPreview(t, label, filters, scope, []string{selected.Key}, true)
	return selected
}

func (f scopedJobFixture) assertPreview(t *testing.T, label string, filters, scope, wantKeys []string, limited bool) {
	t.Helper()
	preview := scopedJobPayload[job.CompletionBatchReport](t, f.run(t, label+"-preview",
		slices.Concat([]string{"--automation", "--quiet", "--json", "update", "job", "--complete", "--dry-run"}, filters, scope)...), "succeeded")
	require.Equal(t, job.CompletionBatchPreview, preview.Status)
	require.Equal(t, job.CompletionCounts{Selected: len(wantKeys)}, preview.Counts)
	require.Equal(t, limited, preview.Limited)
	require.Nil(t, preview.Outcomes)
	require.NotNil(t, preview.Candidates, "JSON candidates must be an array, even when empty")
	keys := make([]string, 0, len(preview.Candidates))
	for _, candidate := range preview.Candidates {
		keys = append(keys, candidate.Key)
	}
	require.Equal(t, wantKeys, keys)
}

func (f scopedJobFixture) failForIncident(t *testing.T, item realStateJob, message string) {
	t.Helper()
	result := f.run(t, "fail-job-"+item.Key, "--automation", "--json", "update", "job", "--key", item.Key,
		"--fail", "--set-retries", "0", "--set-error-message", message, "--no-wait")
	require.NoError(t, validateRealStateJobWorkerOutcome(result))
	incidents, read := pollRealStateIncidentsForProcessInstance(t, f.profile, sanitizeEvidenceName(t.Name())+"-incident-"+item.Key, item.ProcessInstanceKey)
	require.NoError(t, validateRealStateIncidentDiscovery(read, incidents, item))
	require.Len(t, incidents, 1)
	require.Equal(t, "JOB_NO_RETRIES", incidents[0].ErrorType)
	require.Contains(t, incidents[0].ErrorMessage, message)
}

func (f scopedJobFixture) assertCreated(t *testing.T, jobs []realStateJob) {
	t.Helper()
	for _, want := range jobs {
		row := scopedJobPayload[job.Job](t, f.run(t, "unchanged-job-"+want.Key,
			"--automation", "--quiet", "--json", "get", "job", "--key", want.Key), "succeeded")
		require.Equal(t, want.Key, row.Key)
		require.Equal(t, want.ProcessInstanceKey, row.ProcessInstanceKey)
		require.Equal(t, "CREATED", row.State)
		require.Equal(t, want.Retries, row.Retries)
	}
}

func (f scopedJobFixture) filters(createdOnly bool) []string {
	filters := []string{"--type", f.jobType, "--batch-size", "1"}
	if createdOnly {
		filters = append(filters, "--state", "created")
	}
	return filters
}

func (f scopedJobFixture) run(t *testing.T, label string, args ...string) commandResult {
	t.Helper()
	result := runC8VoltForProfile(t, f.profile.Name, sanitizeEvidenceName(t.Name())+"-"+label, args...)
	require.NoError(t, requireVolumeCommandSuccess(result, label))
	return result
}

func scopedJobPayload[T any](t *testing.T, result commandResult, outcome string) T {
	t.Helper()
	var envelope struct {
		Outcome string `json:"outcome"`
		Class   string `json:"class"`
		Payload *T     `json:"payload"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &envelope), "expected one JSON envelope from %v", result.Args)
	require.Equal(t, outcome, envelope.Outcome)
	require.Empty(t, envelope.Class)
	require.NotNil(t, envelope.Payload)
	return *envelope.Payload
}

func compareScopedJobKeys(a, b string) int {
	// Canonical positive decimal strings sort numerically by length, then digits.
	if order := cmp.Compare(len(a), len(b)); order != 0 {
		return order
	}
	return cmp.Compare(a, b)
}
