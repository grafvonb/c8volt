# Ralph Memory

Feature: 384-job-process-filters
Started: 2026-12-11T05:41:56Z

## Codebase Patterns

- `c8volt.New` composes raw jobs with the existing definition, instance and incident services through `job.NewWithProcessScope`. The process-scope coordinator overrides the four read methods. Other calls delegate through the embedded raw API.
- `compileJobProcessScope` is pure. A nil result delegates legacy behavior. Native routes capture copied input and effective tenant without touching upstream ports. Mixed version/tag with instance predicates selects the instance route and retains native definition constraints.
- The scoped reader wraps the versioned raw page visitor without a raw cap. Keep raw counters/cursors and the adapter's numeric `jobKey ASC` ordering. Apply tenant, job, native and membership checks before unique selected counts/caps. Preserve prior selected pages on a later failure.
- Versioned converters map definition ID/key and definition/instance sets. A one-key set uses equality. A nil set is absent, while a non-nil empty set must never reach transport. Definition facts stay out of public result JSON and 8.10 nullable facts remain absent.

## Decisions

- T001 landed independently. The public API supports native-scoped reads and counts. Discovery routes fail explicitly until T002. No CLI flags are exposed until T003.
- Keep the shared completion normalization guard through T004. Any non-nil scope, even with an otherwise qualifying job filter, rejects preparation and execution before I/O.

## Gotchas

- `get pi` populates a default incident state even in other modes. When constructing job scope criteria in T003, include incident detail fields only when their predicates apply.
- Camunda 8.8/8.9 job observations use value types. Map missing empty definition fields to nil to preserve existing observations and fail only when scoped matching needs the missing fact.
- The PATH-selected Go 1.26.10 lacks the vet binary. Use the complete cached toolchain at `$HOME/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.darwin-arm64/bin/go` if this recurs. Keep the clean environment from quickstart and fake-owned endpoints.

## Reusable Commands

- Focused service tests use `go test ./internal/services/job/... -run 'Test.*(JobProcessScope|Search|Factory)' -count=1`.
- Focused facade tests use `go test ./c8volt/job -run 'Test.*(JobProcessScope|Completion|Search)' -count=1`.
- Broader checks used `go test ./internal/domain ./internal/services/job/... ./c8volt/... -race -count=1` and `go test ./cmd -run 'Test.*(GetJobCommand|UpdateJobBulkCompletion|BulkCompletionDiagnosticLogging)' -count=1`.

## Do Not Repeat

- Never substitute reported raw totals for selected unique counts, turn an empty restriction into no filter, or fall back from required upstream discovery to a weaker native route.
- Keep the legacy singular instance-key query on its original path. It neither needs a parent lookup nor opts into scoped traversal.

## Current Handoff

- Recheck `tasks.md` before selecting work. T002 in User Story 1 is next and depends on completed T001. Resolve definition and instance routes with existing discovery helpers and proven exhaustion. Reuse the classifier and scoped read collector, which currently reject unresolved routes.
- T003 depends on T002. T004 and T005 follow in the declared order.
