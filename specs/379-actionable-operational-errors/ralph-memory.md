# Ralph Memory

Feature: 379-actionable-operational-errors
Started: 2026-12-09T16:21:26Z

## Codebase Patterns

- `handleCommandError` accepts a human-only override; the original wrapped error still drives shared JSON and `ferrors.ResolveExitCode`. Use `boundedCommandFailureReason` at named remote boundaries, leaving local validation detail alone.
- Eager cookie startup fails in `installRemoteCommandServices`, already annotated with `httpc.AuthenticationFailure`; `httpc.FailureDetails` identifies this without text matching. XML follows service → facade `ferrors.FromDomain` → command renderer/logger/exit.
- Attach local config/logger/activity/tenant provenance to the leaf before validation/auth initialization and report bootstrap errors with that leaf. Failed bootstrap/migration contexts retain a caller base via `localCommandContextBaseKey`; reset those before a new invocation, including before parser recovery. Successful runners clear the recovery marker and retain their prior context lifecycle. Retained leaf contexts need fresh migration argv/pre-run metadata too.
- Command regression helpers in `root_api_diagnostics_test.go` use a rejecting child-owned transport, separate streams, and process/leaf/inherited/distinct-logger routes. `requireProcessDefinitionErrorDiagnostic` checks complete ERROR records for plain/JSON formats; `isolateRequestRateEnvironment` prevents inherited settings redirecting fixtures.

## Decisions

- Keep recovery scoped to failed preparation: resetting all successful contexts changed existing cancel/delete no-op tenant-summary behavior in the full suite. Narrowing the marker lifetime restored the compatibility checks without changing those commands or tests.
- T001 owns the necessary `root_config.go` and `flag_migration.go` context-isolation adaptation as well as the originally named files. Repeated failure followed by another tenant selection and an early `--stat` rejection reproduced stale provenance/migration state before the reset fix.
- Retain existing HTTP DEBUG redaction unchanged: eager failing-login tests with encoded username/password pass. Detailed XML error bodies remain machine evidence; successful XML and independent stdout writer failures keep their prior behavior.
- No new execution mode, public schema, service mechanics, generated clients, dependency or flag was introduced.

## Gotchas

- Plain logger output omits structured attributes that JSON logging retains. Verbose XML service records may include the selected resource key as a safe fact; use a different backend-body marker when testing raw evidence suppression.
- The installed Go 1.26.10 lacks `pkg/tool/darwin_arm64/vet`; even `go test -vet=off` reported the missing tool. Built `cmd/vet` with that exact toolchain into `/tmp/c8volt-go12610-vet` and used a temporary GOROOT overlay (symlinks plus that vet binary), leaving the installed toolchain untouched. Current overlay: `/var/folders/jc/60f5tdds44d2v3b4fc0xs5700000gp/T/c8volt-go12610-vxnaxd6g`. Recreate if unavailable. Go 1.26.1 was used only for the initial failing regression reproduction.

## Reusable Commands

- With a complete Go toolchain: `env GOFLAGS= GOWORK=off go test ./cmd -run 'TestOperationalError(Bootstrap|XML)|TestCommandErrorEnvelopeProcessDefinition|TestGetProcessDefinitionLifecycleSearchDiagnostics|TestBootstrap|TestAPIDiagnosticsCommand|TestGetProcessDefinitionXML|TestFlagIntentMigration|TestExecute_ConfigValidationFailure|TestNormalizeBootstrap' -count=1`.
- `env GOFLAGS= GOWORK=off make docs-content`; inspect generated CLI/index differences. `git diff --check`.
- When isolating a failed command-package run, `env GOFLAGS= GOWORK=off GORACE=atexit_sleep_ms=0 go test ./cmd -race -count=1 -timeout=20m -json` provides progress without rerunning already-passing packages.
- `make test` is untagged `go test ./... -race -count=1`; clear inherited C8VOLT/helper/build/make overrides before running. Integration packages are build-tagged and untagged `testx.RequireEnv*` helpers skip.

## Do Not Repeat

- Do not log raw auth/XML errors or replace the original typed error to change human text; use an explicit bounded override.
- Do not treat OAuth request-time failure as eager cookie-bootstrap coverage, or combined output/substring-only assertions as logger-routing proof.
- Do not run live services or integration targets. All validation uses isolated fixtures; real-engine behavior remains unverified.

## Current Handoff

- T001 / US1 is complete and validated. Next dependency-ready work is T002 / US2: incident resolution plus both partial variable-update failure policies, including tests/docs in the same unit. Recheck selection against `tasks.md`; T003 follows T002. No blocking dependency.
- Validation: required/expanded focused suite passed; final command race rerun passed 14,804 tests/subtests in 584.970s, with no failures or race reports. All other packages passed the preceding full `make test` run. Its command failures (help wording and overly broad context reset) were corrected and revalidated; do not report the first full invocation itself as passed.
