// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build integration

package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grafvonb/c8volt/c8volt/job"
	"github.com/grafvonb/c8volt/c8volt/ops"
	"github.com/grafvonb/c8volt/c8volt/task"
)

const purgeListenerInstancesPerDefinition = 2

// runRealStatePurgeSkipListenersScenario exercises one purge across two versions
// of a suite-owned process ID. Only the second version has a CANCELING listener.
func runRealStatePurgeSkipListenersScenario(t *testing.T, profile integrationProfile) (realStateFixture, []evidenceRecord, error) {
	t.Helper()
	fixture := realStateFixture{
		FixtureKind:          "two embedded user-task models deployed as one process ID",
		Marker:               suite.marker,
		Profile:              profile.Name,
		CamundaVersion:       profile.ExpectedVersion,
		RequiredState:        "two active normal instances and two active canceling-listener instances",
		TargetRealStateProof: "one confirmed purge deletes both versions and all four instances",
	}
	var records []evidenceRecord
	fail := func(err error) (realStateFixture, []evidenceRecord, error) {
		fixture.ObservedState = "scenario failed; recorded keys identify suite-owned resources"
		return fixture, records, fmt.Errorf("real-state skip-listeners purge for %s: %w", profile.Name, err)
	}

	files, discoverRecord, err := discoverEmbeddedFixtureFiles(t, profile)
	records = append(records, discoverRecord)
	if err != nil {
		return fail(err)
	}
	sharedID := "c8volt_purge_listeners_" + sanitizeEvidenceName(suite.marker+"_"+profile.Name)
	fixture.BpmnProcessID = sharedID
	listenerType := "c8volt-canceling-task-listener-" + sanitizeEvidenceName(suite.marker)
	var listenerInstanceKeys []string
	instanceDefinitions := make(map[string]string, 2*purgeListenerInstancesPerDefinition)
	var previousVersion int32

	for _, variant := range []struct {
		name       string
		suffix     string
		versionTag string
		listener   bool
	}{
		{name: "normal", suffix: "SimpleUserTask.bpmn", versionTag: "v1.0.0"},
		{name: "listener", suffix: "SimpleUserTaskWithCancelingLsnr.bpmn", versionTag: "v2.0.0", listener: true},
	} {
		selection, err := selectEmbeddedFixtureBySuffix(profile.ExpectedVersion, files, variant.suffix)
		if err != nil {
			return fail(err)
		}
		sourceID := embeddedFixtureBpmnProcessID(t, selection.Path)
		data, err := os.ReadFile(filepath.Join(suite.repoRoot, "embedded", selection.Path))
		if err != nil {
			return fail(fmt.Errorf("read %s: %w", selection.Path, err))
		}
		model := string(data)
		if strings.Count(model, sourceID) != 2 || strings.Count(model, `zeebe:versionTag value="v2.0.0"`) != 1 {
			return fail(fmt.Errorf("unexpected process ID or version tag in %s", selection.Path))
		}
		model = strings.ReplaceAll(model, sourceID, sharedID)
		model = strings.Replace(model, `zeebe:versionTag value="v2.0.0"`, `zeebe:versionTag value="`+variant.versionTag+`"`, 1)
		if variant.listener {
			const originalType = `type="c8volt-canceling-task-listener"`
			if strings.Count(model, originalType) != 1 {
				return fail(fmt.Errorf("unexpected canceling listener type in %s", selection.Path))
			}
			model = strings.Replace(model, originalType, `type="`+listenerType+`"`, 1)
		}
		modelPath := filepath.Join(suite.workDir, sharedID+"-"+variant.name+".bpmn")
		if err := os.WriteFile(modelPath, []byte(model), 0o600); err != nil {
			return fail(fmt.Errorf("write isolated %s model: %w", variant.name, err))
		}

		deployLabel := "real-state-purge-listeners-" + variant.name + "-deploy"
		deployResult := runC8VoltForProfile(t, profile.Name, deployLabel, "--automation", "--json", "deploy", "pd", "--file", modelPath)
		deployRecord := realStateListenerRecord(profile, deployResult, "deploy pd", deployLabel, "json", []string{"file"}, nil)
		deployRecord.DataOwnership = []string{volumeDataSeeded}
		records = append(records, deployRecord)
		if err := requireVolumeCommandSuccess(deployResult, deployLabel); err != nil {
			return fail(err)
		}
		var deployments []seededDeployment
		if err := decodeCommandPayload(deployResult.Stdout, &deployments); err != nil {
			return fail(fmt.Errorf("decode %s deployment: %w", variant.name, err))
		}
		definitionKeys := processDefinitionKeys(deployments)
		if len(definitionKeys) != 1 || definitionKeys[0] == "" {
			return fail(fmt.Errorf("%s deployment returned definition keys %v, want one", variant.name, definitionKeys))
		}
		if deployments[0].DefinitionVersion <= previousVersion {
			return fail(fmt.Errorf("%s definition version %d did not follow version %d", variant.name, deployments[0].DefinitionVersion, previousVersion))
		}
		previousVersion = deployments[0].DefinitionVersion
		if len(fixture.ProcessDefinitionKeys) != 0 && fixture.ProcessDefinitionKeys[0] == definitionKeys[0] {
			return fail(fmt.Errorf("both models deployed as process definition %s", definitionKeys[0]))
		}
		fixture.ProcessDefinitionKeys = append(fixture.ProcessDefinitionKeys, definitionKeys[0])
		records[len(records)-1].ResourceKeys = definitionKeys

		// Exact definition keys keep the two variants' start counts independent.
		selection.BpmnProcessID = sharedID
		instances, runRecord, err := runVolumeProcessInstances(t, profile, selection, deployments, purgeListenerInstancesPerDefinition, "purge-listeners-"+variant.name)
		records = append(records, runRecord)
		if err != nil {
			return fail(err)
		}
		for _, item := range instances.Items {
			if item.ProcessDefinitionKey != definitionKeys[0] || item.BpmnProcessID != sharedID {
				return fail(fmt.Errorf("%s instance %s belongs to definition %s and ID %s, want %s and %s", variant.name, item.Key, item.ProcessDefinitionKey, item.BpmnProcessID, definitionKeys[0], sharedID))
			}
		}
		keys := processInstanceKeys(instances)
		fixture.ProcessInstanceKeys = append(fixture.ProcessInstanceKeys, keys...)
		for _, key := range keys {
			instanceDefinitions[key] = definitionKeys[0]
		}
		if variant.listener {
			listenerInstanceKeys = append(listenerInstanceKeys, keys...)
		}
	}

	if len(fixture.ProcessDefinitionKeys) != 2 || len(fixture.ProcessInstanceKeys) != 2*purgeListenerInstancesPerDefinition || len(instanceDefinitions) != len(fixture.ProcessInstanceKeys) {
		return fail(fmt.Errorf("incomplete mixed fixture: %d definitions, %d instances", len(fixture.ProcessDefinitionKeys), len(fixture.ProcessInstanceKeys)))
	}
	readyRecords, err := waitForPurgeListenerUserTasks(t, profile, instanceDefinitions)
	records = append(records, readyRecords...)
	if err != nil {
		return fail(err)
	}
	visibleRecord, err := assertSeededProcessInstancesObservable(t, profile, fixture.ProcessInstanceKeys)
	records = append(records, visibleRecord)
	if err != nil {
		return fail(err)
	}

	previewLabel := "real-state-purge-listeners-preview"
	previewPath := volumeOpsPurgeReportPath(t, previewLabel, profile, "json")
	previewResult := runC8VoltForProfile(t, profile.Name, previewLabel, "--automation", "--json", "ops", "purge", "all-process-definitions", "--bpmn-process-id", sharedID, "--force", "--skip-listeners", "--dry-run", "--report-file", previewPath, "--report-format", "json")
	previewRecord := realStateListenerRecord(profile, previewResult, "ops purge all-process-definitions", previewLabel, "json", []string{"bpmn-process-id", "force", "skip-listeners", "dry-run", "report-file", "report-format"}, fixture.ProcessDefinitionKeys)
	previewRecord.Preview = true
	previewRecord.DataOwnership = []string{volumeDataSeeded}
	records = append(records, previewRecord)
	if err := validateRealStatePurgeListenerPreview(previewResult, previewPath, fixture); err != nil {
		records[len(records)-1].Outcome = realStateOutcomeFailed
		records[len(records)-1].FailureClass = volumeFailureProduct
		return fail(err)
	}

	purgeLabel := "real-state-purge-listeners-confirmed"
	purgePath := volumeOpsPurgeReportPath(t, purgeLabel, profile, "json")
	purgeResult := runC8VoltForProfile(t, profile.Name, purgeLabel, "--automation", "--auto-confirm", "--json", "ops", "purge", "all-process-definitions", "--bpmn-process-id", sharedID, "--force", "--skip-listeners", "--report-file", purgePath, "--report-format", "json")
	purgeRecord := realStateListenerRecord(profile, purgeResult, "ops purge all-process-definitions", purgeLabel, "json", []string{"bpmn-process-id", "force", "skip-listeners", "report-file", "report-format"}, append(append([]string(nil), fixture.ProcessDefinitionKeys...), fixture.ProcessInstanceKeys...))
	purgeRecord.ConfirmedMutation = true
	purgeRecord.DataOwnership = []string{volumeDataSeeded, "mutated"}
	records = append(records, purgeRecord)
	jobKeys, err := validateRealStatePurgeListenerConfirmed(purgeResult, purgePath, fixture, listenerInstanceKeys)
	fixture.ListenerJobKeys = jobKeys
	if err != nil {
		records[len(records)-1].Outcome = realStateOutcomeFailed
		records[len(records)-1].FailureClass = volumeFailureProduct
		return fail(err)
	}
	if err := requireProcessInstancesAbsentEventually(t, profile, fixture.ProcessInstanceKeys, 2*time.Minute); err != nil {
		return fail(err)
	}
	for _, key := range fixture.ProcessDefinitionKeys {
		if err := requireProcessDefinitionAbsentEventually(t, profile, key, 2*time.Minute); err != nil {
			return fail(err)
		}
	}
	fixture.CurrentEvidenceLevel = realStateOutcomeLiveCovered
	fixture.ObservedState = "both definitions and all four instances absent after confirmed purge"
	return fixture, records, nil
}

func waitForPurgeListenerUserTasks(t *testing.T, profile integrationProfile, instanceDefinitions map[string]string) ([]evidenceRecord, error) {
	t.Helper()
	var records []evidenceRecord
	instanceKeys := make([]string, 0, len(instanceDefinitions))
	for key := range instanceDefinitions {
		instanceKeys = append(instanceKeys, key)
	}
	slices.Sort(instanceKeys)
	for _, instanceKey := range instanceKeys {
		definitionKey := instanceDefinitions[instanceKey]
		deadline := time.Now().Add(30 * time.Second)
		for attempt := 1; ; attempt++ {
			label := fmt.Sprintf("real-state-purge-listeners-task-%s-%02d", instanceKey, attempt)
			result := runC8VoltForProfile(t, profile.Name, label, "--automation", "--json", "get", "ut", "--pi-key", instanceKey, "--state", "created")
			var tasks task.UserTasks
			err := decodeSuccessfulResult(result, &tasks)
			if err == nil && len(tasks.Items) == 1 && tasks.Items[0].ProcessInstanceKey == instanceKey && tasks.Items[0].ProcessDefinitionKey == definitionKey && tasks.Items[0].State == "CREATED" {
				record := realStateListenerRecord(profile, result, "get user-task", label, "json", []string{"pi-key", "state"}, []string{instanceKey, tasks.Items[0].Key})
				records = append(records, record)
				break
			}
			if time.Now().After(deadline) {
				return records, fmt.Errorf("user task for process instance %s did not become ready: error=%v taskCount=%d", instanceKey, err, len(tasks.Items))
			}
			time.Sleep(time.Second)
		}
	}
	return records, nil
}

func validateRealStatePurgeListenerPreview(result commandResult, reportPath string, fixture realStateFixture) error {
	if err := requireVolumeCommandSuccess(result, "skip-listeners purge preview"); err != nil {
		return err
	}
	if err := requireRealStateJSONStdoutClean(result, "skip-listeners purge preview"); err != nil {
		return err
	}
	if err := requireVolumeEnvelopeOutcome(result.Stdout, "succeeded"); err != nil {
		return err
	}
	var payload ops.AllProcessDefinitionsPurgeResult
	if err := decodeCommandPayload(result.Stdout, &payload); err != nil {
		return fmt.Errorf("decode skip-listeners purge preview: %w", err)
	}
	var report ops.AllProcessDefinitionsPurgeReport
	if err := readVolumeOpsPurgeJSONReport(reportPath, &report); err != nil {
		return err
	}
	if payload.Outcome != ops.AllProcessDefinitionsPurgeOutcomePlanned || report.Outcome != payload.Outcome || !report.DryRun || payload.Deletion.Submitted || report.Deletion.Submitted {
		return fmt.Errorf("preview outcome/report mismatch or deletion submitted: payload=%s report=%s", payload.Outcome, report.Outcome)
	}
	if !payload.Request.SkipListeners || !report.SkipListeners || !payload.Request.Force {
		return fmt.Errorf("preview omitted force or skip-listeners flags")
	}
	if payload.Request.Selection.BpmnProcessId != fixture.BpmnProcessID || report.SelectionFilters.BpmnProcessId != fixture.BpmnProcessID || payload.Request.Selection.LatestOnly || payload.Request.Limit != 0 {
		return fmt.Errorf("preview did not select all versions of process ID %s", fixture.BpmnProcessID)
	}
	if err := requirePurgeListenerDefinitionScope(payload.Discovery.CandidateProcessDefinitionKeys, fixture.ProcessDefinitionKeys); err != nil {
		return err
	}
	if payload.DeletePlan.AffectedProcessInstanceCount != int64(len(fixture.ProcessInstanceKeys)) || report.DeletePlan.AffectedProcessInstanceCount != payload.DeletePlan.AffectedProcessInstanceCount {
		return fmt.Errorf("preview affected instance counts = %d/%d, want %d", payload.DeletePlan.AffectedProcessInstanceCount, report.DeletePlan.AffectedProcessInstanceCount, len(fixture.ProcessInstanceKeys))
	}
	if payload.Listeners == nil || payload.Listeners.InstanceCount != len(fixture.ProcessInstanceKeys) {
		return fmt.Errorf("preview listener scope does not include all %d instances", len(fixture.ProcessInstanceKeys))
	}
	return nil
}

func validateRealStatePurgeListenerConfirmed(result commandResult, reportPath string, fixture realStateFixture, listenerInstanceKeys []string) ([]string, error) {
	if err := requireVolumeCommandSuccess(result, "skip-listeners purge confirmed"); err != nil {
		return nil, err
	}
	if err := requireRealStateJSONStdoutClean(result, "skip-listeners purge confirmed"); err != nil {
		return nil, err
	}
	if err := requireVolumeEnvelopeOutcome(result.Stdout, "succeeded"); err != nil {
		return nil, err
	}
	var payload ops.AllProcessDefinitionsPurgeResult
	if err := decodeCommandPayload(result.Stdout, &payload); err != nil {
		return nil, fmt.Errorf("decode skip-listeners purge result: %w", err)
	}
	var report ops.AllProcessDefinitionsPurgeReport
	if err := readVolumeOpsPurgeJSONReport(reportPath, &report); err != nil {
		return nil, err
	}
	if payload.Outcome != ops.AllProcessDefinitionsPurgeOutcomeDeleted || report.Outcome != payload.Outcome || !report.SkipListeners || report.NoWait || payload.Request.NoWait || payload.Deletion.NoWait || report.Deletion.NoWait || !payload.Deletion.Submitted || !payload.Deletion.Confirmed || !report.Deletion.Confirmed {
		return nil, fmt.Errorf("purge did not confirm deletion without explicit no-wait: payload=%s submitted=%t confirmed=%t report=%s", payload.Outcome, payload.Deletion.Submitted, payload.Deletion.Confirmed, report.Outcome)
	}
	if payload.Request.Selection.BpmnProcessId != fixture.BpmnProcessID || report.SelectionFilters.BpmnProcessId != fixture.BpmnProcessID || payload.Request.Selection.LatestOnly || payload.Request.Limit != 0 {
		return nil, fmt.Errorf("purge did not select all versions of process ID %s", fixture.BpmnProcessID)
	}
	if err := requirePurgeListenerDefinitionScope(payload.Discovery.CandidateProcessDefinitionKeys, fixture.ProcessDefinitionKeys); err != nil {
		return nil, err
	}
	if err := requirePurgeListenerDefinitionScope(payload.Deletion.SubmittedProcessDefinitionKeys, fixture.ProcessDefinitionKeys); err != nil {
		return nil, err
	}
	if len(payload.Deletion.Items) != len(fixture.ProcessDefinitionKeys) || len(report.Deletion.Items) != len(payload.Deletion.Items) {
		return nil, fmt.Errorf("purge deletion reports cover %d/%d definitions, want %d", len(payload.Deletion.Items), len(report.Deletion.Items), len(fixture.ProcessDefinitionKeys))
	}
	if !slices.Equal(payload.Deletion.Items, report.Deletion.Items) {
		return nil, fmt.Errorf("purge deletion reports differ between stdout and report file")
	}
	for _, key := range fixture.ProcessDefinitionKeys {
		found := false
		for _, item := range payload.Deletion.Items {
			if item.Key == key && item.Ok {
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("purge did not report confirmed deletion of definition %s", key)
		}
	}
	if payload.Listeners == nil || report.Listeners == nil || payload.Listeners.InstanceCount != len(fixture.ProcessInstanceKeys) || payload.Listeners.AttemptedCount < len(listenerInstanceKeys) || payload.Listeners.AcceptedCount < len(listenerInstanceKeys) {
		return nil, fmt.Errorf("missing accepted listener completions for %d listener instances", len(listenerInstanceKeys))
	}
	listenerSet := make(map[string]bool, len(listenerInstanceKeys))
	for _, key := range listenerInstanceKeys {
		listenerSet[key] = true
	}
	seen := make(map[string]bool, len(listenerInstanceKeys))
	var jobKeys []string
	for _, item := range payload.Listeners.Items {
		if !listenerSet[item.ProcessInstanceKey] || item.Submission != job.CompletionSubmissionAccepted || item.Observation != job.CompletionObservationCompleted || item.JobKey == "" {
			return jobKeys, fmt.Errorf("unexpected listener completion: %+v", item)
		}
		seen[item.ProcessInstanceKey] = true
		jobKeys = append(jobKeys, item.JobKey)
	}
	if len(seen) != len(listenerInstanceKeys) || report.Listeners.AcceptedCount != payload.Listeners.AcceptedCount || !slices.Equal(report.Listeners.Items, payload.Listeners.Items) {
		return jobKeys, fmt.Errorf("listener evidence covers %d/%d instances; report accepted %d, stdout accepted %d", len(seen), len(listenerInstanceKeys), report.Listeners.AcceptedCount, payload.Listeners.AcceptedCount)
	}
	return jobKeys, nil
}

func requirePurgeListenerDefinitionScope(actual []string, want []string) error {
	if len(actual) != len(want) {
		return fmt.Errorf("purge selected %d definitions, want %d: %v", len(actual), len(want), actual)
	}
	seen := make(map[string]bool, len(actual))
	for _, key := range actual {
		if seen[key] {
			return fmt.Errorf("purge selected definition %s twice", key)
		}
		seen[key] = true
	}
	for _, key := range want {
		if !seen[key] {
			return fmt.Errorf("purge omitted definition %s: %v", key, actual)
		}
	}
	return nil
}
