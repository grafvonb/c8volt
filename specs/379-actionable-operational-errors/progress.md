# Ralph Progress Log

Feature: 379-actionable-operational-errors
Started: 2026-12-09 17:21:26

---

---
## Iteration 1 - 2026-12-09 17:51
**Work Unit**: US1 — T001: safe authentication bootstrap and XML diagnostics (completed)
**Tasks Completed**:
- [x] T001: Bound eager authentication and XML failures, preserve selected-leaf reporting context, add isolated execution regressions and update/generated documentation.
**Tasks Remaining in Work Unit**: 0; T002 and T003 remain in later stories.
**Commit**: This work-unit commit
**Files Changed**:
- README.md
- cmd/bootstrap_errors.go
- cmd/bootstrap_errors_test.go
- cmd/flag_migration.go
- cmd/get_processdefinition.go
- cmd/get_processdefinition_error_envelope_test.go
- cmd/root.go
- cmd/root_api_diagnostics_test.go
- cmd/root_config.go
- docs/cli/c8volt.md
- docs/cli/c8volt_get_process-definition.md
- docs/configuration.md
- docs/index.md
- specs/379-actionable-operational-errors/tasks.md
- specs/379-actionable-operational-errors/ralph-memory.md
- specs/379-actionable-operational-errors/progress.md
**Learnings**:
- Reproduced both defects before implementation: eager cookie transport failure exposed its encoded credential query via the fallback logger, and XML HTTP failure exposed method/URL/body evidence. Added 144 logger-mode/route/format matrix cases plus JSON, cancellation, pacing, unknown-cause, local validation, XML success/write/guard/retry and repeated-invocation controls. Seven `TestOperationalError(Bootstrap|XML)...` top-level tests were confirmed by test listing and executed.
- Attach config/logger/activity/tenant provenance before remote validation/initialization and retain the actual leaf through Execute reporting. Typed auth annotation selects the bounded human override; XML retains original facade error and exit. Failure trace reviewed from cookie authenticator or XML service/facade through rendering, configured logger and exit. No raw error boundary, direct diagnostic print, schema change, additional request, service workflow or execution mode was added. Existing DEBUG redaction passed encoded-credential assertions unchanged.
- Repeated failed bootstrap and subsequent migration parsing exposed stale provenance/reporting metadata. The necessary root_config.go/flag_migration.go adaptation is part of T001. An initial reset of all successful contexts changed existing cancel/delete no-op tenant summaries; narrowed recovery to failed bootstrap/migration contexts. Successful command lifecycles and their tests remain unchanged. Removed forbidden presentation terminology from help after the shared help-style check identified it.
- Focused validation passed: `env GOFLAGS= GOWORK=off go test ./cmd -run 'TestOperationalError(Bootstrap|XML)|TestCommandErrorEnvelopeProcessDefinition|TestGetProcessDefinitionLifecycleSearchDiagnostics|TestBootstrap|TestAPIDiagnosticsCommand|TestGetProcessDefinitionXML|TestFlagIntentMigration|TestExecute_ConfigValidationFailure|TestNormalizeBootstrap' -count=1` (47.963s). After narrowing recovery/help wording, the cancel/delete empty-selector, help-focus and bootstrap-context tests passed (1.115s).
- Broader validation was justified by shared root/context/parser changes. `env GOFLAGS= GOWORK=off make test` ran untagged isolated tests: all non-cmd packages passed, but cmd exposed the compatibility/help failures above (584.888s). After fixes, `env GOFLAGS= GOWORK=off GORACE=atexit_sleep_ms=0 go test ./cmd -race -count=1 -timeout=20m -json` passed all 14,804 command tests/subtests in 584.970s, with zero failures and no race reports. Already-valid non-cmd results were retained rather than repeated. This is complete package race coverage across the two runs, not a claim that the initial make invocation passed.
- The installed pinned Go 1.26.10 lacks vet. Built cmd/vet with that compiler into /tmp and used a temporary GOROOT overlay for final validation, without modifying the installed toolchain. Initial defect reproduction used installed Go 1.26.1. Overlay/recovery details are in memory. Inherited application/helper/build/make overrides were cleared for the broad runs; integration targets and live services were not used. Real-engine behavior remains unverified.
- `env GOFLAGS= GOWORK=off make docs-content` regenerated source-owned CLI/index docs after final help edits; generated diffs reviewed. Touched Go files were formatted, and `git diff --check` passed. No new links or dependencies; new declarations remain within existing bootstrap/migration ownership, without a new command mode. Next work is T002 only.
---

---
## Iteration 2 - 2026-12-09 18:03
**Work Unit**: US2 — T002: truthful incident and variable-update failures (completed)
**Tasks Completed**:
- [x] T002: Preserve failure-first incident/variable results and original exits, emit one safe aggregate ERROR, validate isolated logger/output/terminal contracts, and update/generated documentation.
**Tasks Remaining in Work Unit**: 0; T003 remains in the next story.
**Commit**: This work-unit commit
**Files Changed**:
- README.md
- cmd/cmd_views_mutation_failure.go
- cmd/cmd_views_mutation_failure_test.go
- cmd/cmd_views_processinstance_update.go
- cmd/cmd_views_resolve.go
- cmd/cmd_views_resolve_test.go
- cmd/cmd_views_usertask_update.go
- cmd/cmd_views_usertask_update_test.go
- cmd/mutation_operational_errors_test.go
- cmd/mutation_operational_output_test.go
- cmd/mutation_result_errors.go
- cmd/resolve_incident.go
- cmd/resolve_incident_test.go
- cmd/update_processinstance.go
- cmd/update_processinstance_outcomes_test.go
- cmd/update_processinstance_terminal_test.go
- cmd/update_usertask.go
- cmd/update_usertask_terminal_test.go
- docs/cli/c8volt_resolve_incident.md
- docs/cli/c8volt_update_process-instance.md
- docs/cli/c8volt_update_user-task.md
- docs/configuration.md
- docs/index.md
- specs/379-actionable-operational-errors/progress.md
- specs/379-actionable-operational-errors/ralph-memory.md
- specs/379-actionable-operational-errors/tasks.md
**Learnings**:
- Reproduced the accepted incident failure envelope and missing ERROR diagnostics in both variable-update paths before implementation. The new execution matrix uses repeated seeded HTTP 404 failures, including three task outcomes sharing two physical scope writes. Fixed invalid short incident fixture keys before using the incident matrix as validation evidence.
- Incident rendering now receives the original operation error and chooses a failed envelope before no-wait/success; it returns only actual output failures. Both variable commands retain empty or partial payloads and use the same post-render ERROR/exit policy. Normal output is aggregate-first; verbose details use only known lifecycle labels/acceptance facts. Grouping preserves first-seen order with three groups plus overflow; no raw result error/message text enters human logs. Machine payload equality and omission behavior are checked separately.
- Traced failure through unchanged service execution and facade `ferrors.FromDomain`, result rendering, configured logger, and original-error exit. Multi-resource command tests prove plain/structured framing, configured/inherited/distinct logger destinations, normal/verbose/quiet/WARN/ERROR, both DEBUG activation paths and quiet precedence, no raw backend evidence on either diagnostic stream, and one JSON value followed by EOF. The fixture rejects unexpected network targets and records exact dispatches. Rare empty/all-success error combinations are tested at the command post-service boundary, complementing actual adapter execution.
- Added all-failed, fail-fast, accepted confirmation-failure, dry-run lookup failure, quiet+JSON/automation, no-error-code, supported keys-only and no-submission controls. Partial output writers verify one write attempt and preserved operation class. Further failing regressions exposed preview/no-op writer defects: a second process JSON envelope, ignored process keys writes and raw task writer diagnostics. Corrected those in the same T002 policy; successful output, previews, no-ops and request counts stay unchanged. Real-terminal fixtures retain prompts/defaults/EOF/abort eligibility and now validate complete logger framing independently of plain prompts.
- Final focused command suite passed 1,184 tests/subtests (14.303s): `env GOFLAGS= GOWORK=off go test ./cmd -run 'TestOperationalError(Incident|ProcessVariables|UserTaskVariables|Mutation)|TestMutationFailure|TestResolveIncidentCommand|TestRenderIncidentResolution|TestUpdateProcessInstanceOutcome|TestUpdateUserTaskPartial|TestUpdateUserTaskFunctionalAndHTTPDiagnostics|TestUpdateUserTaskOutputModes|TestUpdateProcessInstanceTerminal|TestUpdateUserTaskTerminal|TestRenderUpdateProcessInstanceOutcomeStates|TestUserTaskVariableUpdate|Test.*Help' -count=1 -json`.
- Broader validation covers shared view/error consumers and nearby mutation dispatch compatibility: `env GOFLAGS= GOWORK=off GORACE=atexit_sleep_ms=0 go test ./cmd -race -run 'Test.*(Resolve|UpdateProcessInstance|UpdateUserTask|UserTaskVariable|ProcessInstanceVariable|OperationalError(Incident|ProcessVariables|UserTaskVariables|Mutation)|MutationFailure|BusinessID.*Variable|CommandContract|CommandCapability.*(Resolve|Update))' -count=1 -timeout=10m -json` passed 2,463 tests/subtests (77.457s), with zero failures/race reports. Reused the temporary pinned-Go GOROOT overlay from iteration 1 and cleared inherited application/helper/build overrides. No live services, integration targets or full-suite rerun were used; T003 owns integrated root/config validation. Real-engine behavior remains unverified.
- `env GOFLAGS= GOWORK=off make docs-content` regenerated the three affected CLI references and index; generated diffs reviewed. Touched Go files are gofmt-clean and `git diff --check` passed. Added declarations are pure area/shared formatting and one post-render error helper, with no lifecycle, public schema, generated-client, service, dependency or flag change. All new direct writes are selected-format keys or isolated test fixtures; production diagnostics use the supplied command-context logger.
---
