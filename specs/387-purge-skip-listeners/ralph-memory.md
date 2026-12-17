# Ralph Memory

Feature: 387-purge-skip-listeners
Started: 2026-12-17T09:47:55Z

## Codebase Patterns

- `SearchProcessDefinitionsPages` validates continuation and counts before the page visitor runs. The listener preview uses the visitor's raw page order for the distinct definition limit. Latest mode exhausts pages before selecting the highest version per tenant and BPMN ID.
- `PreviewFrozenProcessDefinitionDeletion` gathers unfinished seeds for the selected definitions, then uses `DryRunFrozenCancellationFamilies` to expand each distinct root once. It checks every seed's ancestry against the same parent-first graph used for impact counts. Exact-key family reads use explicit continuation, including the 8.9 child adapter.
- The public `ApprovedPlan` wraps a detached domain snapshot. `Scope()` returns a copy. Approval binds the original selector, tenant, version, discovery controls, force, bypass and wait choice. A verified empty attachment is valid across the two-call flow. Listener result and report projections are independent.

## Decisions

- T001 authorizes read-only preview and the verified empty no-op. Replace the nonempty execution guard only when T004 connects safe execution. Use the approved definition items and families without expanding the scope again.
- Attach the existing technical-key lookup semantics to explicit definitions. When a verified definition belongs to a different tenant, exact impact reads avoid a false zero from the configured search filter. Preserve observed definition and family tenant evidence in later stages.
- Validate scope and stage controls before using approved keys. Keep the definition limit separate from family membership and future job searches.

## Gotchas

- Ordinary 8.9 child discovery reads one page. Strict purge traversal uses `searchpaging.CollectChildren` with explicit continuation, including sparse cursor pages. A positive unfinished count without sufficient verified membership fails planning.
- The default local Go 1.26.10 install lacks `vet`. The complete Go 1.26.10 toolchain is cached under `$(go env GOPATH)/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.darwin-arm64`. Set `GOROOT` and prepend its `bin` in the clean test environment when needed.

## Reusable Commands

- Use the feature quickstart's isolated environment. The T001 race check covered `go test -race -count=1 ./internal/domain ./c8volt/ops ./internal/services/ops/... ./internal/services/processdefinition/... ./internal/services/processinstance/...` and the existing all-process-definitions command regressions.

## Do Not Repeat

- Never reconstruct approval from JSON, the legacy keys-only handoff, a count without membership, or the sorted output of an unvalidated or incomplete search.
- Keep live Camunda, integration targets and environment-backed validation outside Ralph iterations.

## Current Handoff

- T002 is the next dependency-ready Foundational work unit. Implement and validate the job completion subset helper using existing scope evidence and the normal completion executor. Recheck task readiness in `tasks.md`.
- T003 depends on T001 and T002. T004 owns wired execution. Reserve CLI and report work for their later units.
