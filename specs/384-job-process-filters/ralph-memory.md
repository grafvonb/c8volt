# Ralph Memory

Feature: 384-job-process-filters
Started: 2026-12-11T05:41:56Z

## Codebase Patterns

- `c8volt.New` composes raw jobs with the existing definition, instance and incident services through `job.NewWithProcessScope`. The process-scope coordinator overrides the four read methods. Other calls delegate through the embedded raw API.
- `compileJobProcessScope` is pure. A nil result delegates legacy behavior. Native routes capture copied input and effective tenant without touching upstream ports. Mixed version/tag with instance predicates selects the instance route and retains native definition constraints.
- The scoped reader wraps the versioned raw page visitor without a raw cap. Keep raw counters/cursors and the adapter's numeric `jobKey ASC` ordering. Apply tenant, job, native and membership checks before unique selected counts/caps. Preserve prior selected pages on a later failure.
- Versioned converters map definition ID/key and definition/instance sets. A one-key set uses equality. A nil set is absent, while a non-nil empty set must never reach transport. Definition facts stay out of public result JSON and 8.10 nullable facts remain absent.
- `resolveJobProcessScope` attaches definition keys only after exhausted definition paging and instance keys only after exhausted collection selection. Mixed instance requests keep native definition constraints and pass version/tag through to instance discovery. An authoritative empty scope emits zero job pages and no page visitor callback.
- `registerJobProcessScopeFlags` binds a command-local flag set. `changed()` reports explicit flags for key and action conflicts, and `parse` returns the typed scope for either consumer. A nil scope preserves legacy reads. For one unique explicit instance key, the read command uses the singular request field.
- `searchJobsWithPaging` reuses the service visitor, including prompt-free sparse pages. Scoped progress omits raw backend totals. JSON failure includes earlier job rows when available and uses the original error exit class.

## Decisions

- The public job API and `get job` support native, definition and instance scope reads and counts. Scoped completion still has the temporary guard.
- The existing completion normalization guard rejects any non-nil scope before I/O. T004 replaces it as part of wiring scoped preparation and execution.
- Upstream lookups pin the same configured tenant as scoped job search and omit statistics enrichment. Scoped instance discovery excludes foreign-tenant observations before running local incident and orphan predicates.

## Gotchas

- Job scopes default direct incident selection to ACTIVE only when `--direct-incidents-only` is active. The parser resolves both date families from a single clock reading. `--pi-state all` remains neutral and does not qualify scoped completion on its own.
- Camunda 8.8/8.9 job observations use value types. Map missing empty definition fields to nil to preserve existing observations and fail only when scoped matching needs the missing fact.
- The PATH-selected Go 1.26.10 lacks the vet binary. Use the complete cached toolchain at `$HOME/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.darwin-arm64/bin/go` if this recurs. Keep the clean environment from quickstart and fake-owned endpoints.
- Strict instance continuation is enabled only for dependent job selection. Established process-instance commands retain their existing handling of missing totals. For job scopes, an explicit zero can prove emptiness, while a missing or null total cannot. A sparse cursor page advances the cursor without increasing the raw offset.

## Reusable Commands

- Focused service tests use `go test ./internal/services/job/... -run 'Test.*(JobProcessScope|Search|Factory)' -count=1`.
- Focused facade tests use `go test ./c8volt/job -run 'Test.*(JobProcessScope|Completion|Search)' -count=1`.
- Broader checks used `go test ./internal/domain ./internal/services/job/... ./c8volt/... -race -count=1` and `go test ./cmd -run 'Test.*(GetJobCommand|UpdateJobBulkCompletion|BulkCompletionDiagnosticLogging)' -count=1`.
- For shared search changes, run the focused definition and instance search suites and the isolated full `go test ./... -race -count=1 -timeout=20m`. The existing `TestCancelProcessInstanceEmptySelectorOutput`, `TestDeleteProcessInstanceEmptySelectorOutput`, and `TestRequestRateMutationCompatibility` tests catch changes to legacy empty-page metadata.
- CLI scope checks use `go test ./cmd -run 'Test.*(JobProcessScope|GetJobCommand|GetProcessInstance|CommandContract)' -count=1`. Reuse the job terminal runner for configured/inherited writers with genuine terminal stdin and separately captured stdout.

## Do Not Repeat

- Never substitute reported raw totals for selected unique counts, turn an empty restriction into no filter, or fall back from required upstream discovery to a weaker native route.
- Keep the legacy singular instance-key query on its original path. It neither needs a parent lookup nor opts into scoped traversal.

## Current Handoff

- Recheck dependencies in `tasks.md`. T004 in User Story 2 is ready after T003. Reuse the command-local scope parser for `update job --complete` and preserve legacy single-instance equality. Replace the temporary scoped completion guard only with validated preparation and execution of frozen membership.
- T005 depends on T004 and owns the expanded cross-command acceptance matrix.
