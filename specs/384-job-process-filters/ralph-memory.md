# Ralph Memory

Feature: 384-job-process-filters
Started: 2026-12-11T05:41:56Z

## Codebase Patterns

- `c8volt.New` composes raw jobs with the existing definition, instance and incident services through `job.NewWithProcessScope`. The process-scope coordinator overrides the four read methods and scoped completion preparation. Other calls delegate through the embedded raw API.
- `compileJobProcessScope` is pure. A nil result delegates legacy behavior. Native routes capture copied input and effective tenant without touching upstream ports. Mixed version/tag with instance predicates selects the instance route and retains native definition constraints.
- The scoped reader wraps the versioned raw page visitor without a raw cap. Keep raw counters/cursors and the adapter's numeric `jobKey ASC` ordering. Apply tenant, job, native and membership checks before unique selected counts/caps. Preserve prior selected pages on a later failure.
- Versioned converters map definition ID/key and definition/instance sets. A one-key set uses equality. A nil set is absent, while a non-nil empty set must never reach transport. Definition facts stay out of public result JSON and 8.10 nullable facts remain absent.
- `resolveJobProcessScope` attaches definition keys only after exhausted definition paging and instance keys only after exhausted collection selection. Mixed instance requests keep native definition constraints and pass version/tag through to instance discovery. An authoritative empty scope emits zero job pages and no page visitor callback.
- `registerJobProcessScopeFlags` binds a command-local flag set. `changed()` reports explicit flags for key and action conflicts, and `parse` returns the typed scope for either consumer. A nil scope preserves legacy reads. For one unique explicit instance key, the read command uses the singular request field.
- `searchJobsWithPaging` reuses the service visitor, including prompt-free sparse pages. Scoped progress omits raw backend totals. JSON failure includes earlier job rows when available and uses the original error exit class.
- The terminal runner can capture PTY writes separately from process stdout and stderr. The job fixture uses this path to verify HTTP activity and durable diagnostics on a real configured terminal writer.
- Scoped job flags preserve literal type, worker and BPMN element ID values. Both commands validate the element-instance key and use canonical positive decimal form before entering the shared matcher. Nil scope and singular `--pi-key` retain the legacy parsing paths.
- For process-selector conflicts, an explicit `--key` is detected by flag presence. Use the production `Execute()` entry point to test update argument failures through migration reporting and the configured logger.
- For mutation result writes, `mutationResultWriteError` logs one bounded ERROR through the command logger. Pass the original operation error to `exitAfterRenderedResult` when available. Use the write error after a successful operation. Do not retry a partially written envelope.

## Decisions

- The public job API and both job commands share the native, definition and instance routes. Scoped completion passes the shared resolver and versioned job-page port into the existing preparation runner. Raw adapter preparation requires a resolver for scoped inputs. Versioned execution keeps one-shot submission and reconciliation.
- Preparation freezes copied scope provenance, counts, candidate owners and native facts in a private attachment. Only exhausted empty upstream membership permits zero job pages. Execution validates the attachment before I/O and checks selected jobs against frozen membership and owners. Process predicates and version/tag metadata are evaluated during preparation.
- Upstream lookups pin the same configured tenant as scoped job search and omit statistics enrichment. Scoped instance discovery excludes foreign-tenant observations before running local incident and orphan predicates.

## Gotchas

- Generated clients decode omitted and null page totals as zero. Check `common.SearchPageTotalKnown` after payload validation for compiled job scopes and per-instance incident searches. Typed generated-client fakes can supply totals without a raw body.
- All three adapters share per-instance incident paging guards. An empty cursor page advances only the cursor. Exact totals must agree across pages and equal the distinct raw incident count at exhaustion. A capped terminal probe needs more distinct incidents than the reported lower bound. Count replayed fixture rows once in exact totals. Keep 8.8 local filtering and 8.9/8.10 server pushdown. The 8.10 adapter retains prior observations with lookup errors, and scoped instance selection rejects any incomplete lookup.
- Job scopes default direct incident selection to ACTIVE only when `--direct-incidents-only` is active. The parser resolves both date families from a single clock reading. `--pi-state all` remains neutral and does not qualify scoped completion on its own.
- Camunda 8.8/8.9 job observations use value types. Map missing empty definition fields to nil to preserve existing observations and fail only when scoped matching needs the missing fact.
- The PATH-selected Go 1.26.10 lacks the vet binary. Use the complete cached toolchain at `$HOME/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.darwin-arm64/bin/go` if this recurs. Keep the clean environment from quickstart and fake-owned endpoints.
- Strict instance continuation is enabled only for dependent job selection. Established process-instance commands retain their existing handling of missing totals. For job scopes, an explicit zero can prove emptiness, while a missing or null total cannot. A sparse cursor page advances the cursor without increasing the raw offset.
- Exact upstream totals count distinct definition or instance identities. Fixtures may replay a row across pages, but should not inflate those totals. Job discovery still advances by the raw job page evidence.

## Reusable Commands

- Focused service tests use `go test ./internal/services/job/... -run 'Test.*(JobProcessScope|Search|Factory)' -count=1`.
- Focused facade tests use `go test ./c8volt/job -run 'Test.*(JobProcessScope|Completion|Search)' -count=1`.
- Broader checks used `go test ./internal/domain ./internal/services/job/... ./c8volt/... -race -count=1` and `go test ./cmd -run 'Test.*(GetJobCommand|UpdateJobBulkCompletion|BulkCompletionDiagnosticLogging)' -count=1`.
- For shared search changes, run the focused definition and instance search suites and the isolated full `go test ./... -race -count=1 -timeout=20m`. The existing `TestCancelProcessInstanceEmptySelectorOutput`, `TestDeleteProcessInstanceEmptySelectorOutput`, and `TestRequestRateMutationCompatibility` tests catch changes to legacy empty-page metadata.
- CLI scope checks use `go test ./cmd -run 'Test.*(JobProcessScope|GetJobCommand|GetProcessInstance|CommandContract)' -count=1`. Reuse the job terminal runner for configured/inherited writers with genuine terminal stdin and separately captured stdout.
- Run `TestOperatorHelpContract` and `TestAllCommandHelpStaysCompact` after changing command help. The full isolated `make test PKG=./...` run caught missing established wording that the feature-only tests did not select.

## Do Not Repeat

- Never substitute reported raw totals for selected unique counts, turn an empty restriction into no filter, or fall back from required upstream discovery to a weaker native route.
- Keep the legacy singular instance-key query on its original path. It neither needs a parent lookup nor opts into scoped traversal.

## Current Handoff

- Feature complete; no handoff required.
