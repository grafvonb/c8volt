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
