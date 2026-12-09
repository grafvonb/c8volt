# Ralph Memory

Feature: 379-actionable-operational-errors
Started: 2026-12-09T16:21:26Z

## Codebase Patterns

- `handleCommandError` accepts a human-only override; the original wrapped error still drives shared JSON and `ferrors.ResolveExitCode`. Use `boundedCommandFailureReason` at named remote boundaries, leaving local validation detail alone.
- Eager cookie startup fails in `installRemoteCommandServices`, already annotated with `httpc.AuthenticationFailure`; `httpc.FailureDetails` identifies this without text matching. XML follows service → facade `ferrors.FromDomain` → command renderer/logger/exit.
- Attach local config/logger/activity/tenant provenance to the leaf before validation/auth initialization and report bootstrap errors with that leaf. Failed bootstrap/migration contexts retain a caller base via `localCommandContextBaseKey`; reset those before a new invocation, including before parser recovery. Successful runners clear the recovery marker and retain their prior context lifecycle. Retained leaf contexts need fresh migration argv/pre-run metadata too.
- Command regression helpers in `root_api_diagnostics_test.go` use a rejecting child-owned transport, separate streams, and process/leaf/inherited/distinct-logger routes. `requireProcessDefinitionErrorDiagnostic` checks complete ERROR records for plain/JSON formats; `isolateRequestRateEnvironment` prevents inherited settings redirecting fixtures.

- Mutation callers use `finishMutationResult` after their single render: a writer failure logs a bounded ERROR without another envelope, preserves an existing operation class, and otherwise exits by the writer error. Incident views receive the original operation error; both variable failure views use `resultEnvelopeForError` with unchanged payloads, including absent items.
- `cmd_views_mutation_failure.go` groups known lifecycle reasons in first-seen order (three named groups plus overflow). Area views own wording/counts. Raw item/scope errors, messages and unknown statuses stay machine-only; safe per-item facts on failed operations require verbose. Incident `Submitted` counts submitted-status items, so the aggregate also counts `MutationAccepted` explicitly to preserve accepted confirmation failures. User-task counts describe tasks, not shared physical scope writes.
- Preview/no-op writer failures need the same post-render boundary as mutation results. In process-variable keys output, use checked `fmt.Fprintln` on the selected result writer; `renderOutputLine` discards write errors.
- `mutation_operational_errors_test.go` supplies a child-owned rejecting transport and separate configured/inherited/distinct-logger captures. Real commands exercise repeated HTTP failures, shared scopes, exact request counts, both DEBUG paths, suppression, fail-fast, confirmation and writer failures. Empty/all-success error combinations supplement these through the command post-service boundary. `mutation_operational_output_test.go` checks complete INFO records for success/preview/no-op; existing real-terminal tests now validate record framing after removing only the plain prompt.

## Decisions

- Keep recovery scoped to failed preparation: resetting all successful contexts changed existing cancel/delete no-op tenant-summary behavior in the full suite. Narrowing the marker lifetime restored the compatibility checks without changing those commands or tests.
- T001 owns the necessary `root_config.go` and `flag_migration.go` context-isolation adaptation as well as the originally named files. Repeated failure followed by another tenant selection and an early `--stat` rejection reproduced stale provenance/migration state before the reset fix.
- Retain existing HTTP DEBUG redaction unchanged: eager failing-login tests with encoded username/password pass. Detailed XML error bodies remain machine evidence; successful XML and independent stdout writer failures keep their prior behavior.
- No new execution mode, public schema, service mechanics, generated clients, dependency or flag was introduced.

- T002 stays in `cmd`: no facade/service workflow, schema, generated client, flag or dependency changes. Shared formatting and the small post-render error helper are mode-independent support, not a new lifecycle. Process-instance incident resolution remains a compatibility control.
- T002 also corrects the demonstrated preview/no-op writer failure paths: process-variable JSON attempted another envelope, keys discarded writer errors, and task-variable previews logged raw writer errors. These use the same validated post-render policy; no additional work unit was started.

## Gotchas

- Plain logger output omits structured attributes that JSON logging retains. Verbose XML service records may include the selected resource key as a safe fact; use a different backend-body marker when testing raw evidence suppression.
- The installed Go 1.26.10 lacks `pkg/tool/darwin_arm64/vet`; even `go test -vet=off` reported the missing tool. Built `cmd/vet` with that exact toolchain into `/tmp/c8volt-go12610-vet` and used a temporary GOROOT overlay (symlinks plus that vet binary), leaving the installed toolchain untouched. Current overlay: `/var/folders/jc/60f5tdds44d2v3b4fc0xs5700000gp/T/c8volt-go12610-vxnaxd6g`. Recreate if unavailable. Go 1.26.1 was used only for the initial failing regression reproduction.

- Incident command fixtures require valid long numeric incident keys; short synthetic keys are rejected before reaching services, unlike these variable-update paths.

## Reusable Commands

- With a complete Go toolchain: `env GOFLAGS= GOWORK=off go test ./cmd -run 'TestOperationalError(Bootstrap|XML)|TestCommandErrorEnvelopeProcessDefinition|TestGetProcessDefinitionLifecycleSearchDiagnostics|TestBootstrap|TestAPIDiagnosticsCommand|TestGetProcessDefinitionXML|TestFlagIntentMigration|TestExecute_ConfigValidationFailure|TestNormalizeBootstrap' -count=1`.
- `env GOFLAGS= GOWORK=off make docs-content`; inspect generated CLI/index differences. `git diff --check`.
- When isolating a failed command-package run, `env GOFLAGS= GOWORK=off GORACE=atexit_sleep_ms=0 go test ./cmd -race -count=1 -timeout=20m -json` provides progress without rerunning already-passing packages.
- `make test` is untagged `go test ./... -race -count=1`; clear inherited C8VOLT/helper/build/make overrides before running. Integration packages are build-tagged and untagged `testx.RequireEnv*` helpers skip.

- T002 focused suite: `env GOFLAGS= GOWORK=off go test ./cmd -run 'TestOperationalError(Incident|ProcessVariables|UserTaskVariables|Mutation)|TestMutationFailure|TestResolveIncidentCommand|TestRenderIncidentResolution|TestUpdateProcessInstanceOutcome|TestUpdateUserTaskPartial|TestUpdateUserTaskFunctionalAndHTTPDiagnostics|TestUpdateUserTaskOutputModes|TestUpdateProcessInstanceTerminal|TestUpdateUserTaskTerminal|TestRenderUpdateProcessInstanceOutcomeStates|TestUserTaskVariableUpdate|Test.*Help' -count=1 -json`.
- T002 broader race check: `env GOFLAGS= GOWORK=off GORACE=atexit_sleep_ms=0 go test ./cmd -race -run 'Test.*(Resolve|UpdateProcessInstance|UpdateUserTask|UserTaskVariable|ProcessInstanceVariable|OperationalError(Incident|ProcessVariables|UserTaskVariables|Mutation)|MutationFailure|BusinessID.*Variable|CommandContract|CommandCapability.*(Resolve|Update))' -count=1 -timeout=10m -json`. Use the existing toolchain overlay if needed and clear inherited app/helper/build overrides. No full-suite rerun is needed solely for T002 bookkeeping.

## Do Not Repeat

- Do not log raw auth/XML errors or replace the original typed error to change human text; use an explicit bounded override.
- Do not treat OAuth request-time failure as eager cookie-bootstrap coverage, or combined output/substring-only assertions as logger-routing proof.
- Do not run live services or integration targets. All validation uses isolated fixtures; real-engine behavior remains unverified.

## Current Handoff

- T001 / US1 and T002 / US2 are complete and committed with coordinated records. Next dependency-ready work is T003 / US3: scoped local configuration and both local embed commands, including documentation and integrated isolated regression. Recheck `tasks.md` before selection. No blocking dependency.
- T002 validation: focused suite passed 1,184 tests/subtests in 14.303s; broader affected-command race suite passed 2,463 tests/subtests in 77.457s with no failures or race reports. Docs generation, Go formatting and diff checks passed. Broader coverage includes process-instance incident resolution, task assignment/completion, business-ID updates and command contracts. T003 still owns the integrated full `make test` after root/config changes; retain the earlier T001 evidence in progress without claiming an additional full run here.
