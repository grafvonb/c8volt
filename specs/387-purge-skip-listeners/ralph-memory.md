# Ralph Memory

Feature: 387-purge-skip-listeners
Started: 2026-12-17T09:47:55Z

## Codebase Patterns

- `SearchProcessDefinitionsPages` validates continuation and counts before the page visitor runs. The listener preview uses the visitor's raw page order for the distinct definition limit. Latest mode exhausts pages before selecting the highest version per tenant and BPMN ID.
- `PreviewFrozenProcessDefinitionDeletion` gathers unfinished seeds for the selected definitions, then uses `DryRunFrozenCancellationFamilies` to expand each distinct root once. It checks every seed's ancestry against the same parent-first graph used for impact counts. Exact-key family reads use explicit continuation, including the 8.9 child adapter.
- The public `ApprovedPlan` wraps a detached domain snapshot. `Scope()` returns a copy. Approval binds the original selector, tenant, version, discovery controls, force, bypass and wait choice. A verified empty attachment is valid across the two-call flow. Listener result and report projections are independent.
- `completion.NarrowCancellationListenerBatch` validates the full uncapped search against the canonical approved owner set and effective tenant. It returns every pending observation, including handled keys, and a detached execution subset in discovery order. Use the original batch for historical observations and the subset only for execution. The handled predicate receives canonical job keys.
- Derived listener proof requires a payload-free execution and matching owner, tenant, kind and event on recheck and reconciliation. The shared preparer records conflicting duplicate owner or state observations in scoped proof so purge rejects an ambiguous round.

## Decisions

- T001 authorizes read-only preview and the verified empty no-op. Replace the nonempty execution guard only when T004 connects safe execution. Use the approved definition items and families without expanding the scope again.
- Attach the existing technical-key lookup semantics to explicit definitions. When a verified definition belongs to a different tenant, exact impact reads avoid a false zero from the configured search filter. Preserve observed definition and family tenant evidence in later stages.
- Validate scope and stage controls before using approved keys. Keep the definition limit separate from family membership and future job searches.
- T003 should pass its existing job-key index to the narrowing helper through the handled predicate. A pending observation on an already handled key blocks the clean-round check. An accepted submission needs a matching completed observation from the full batch or a bounded exact-key read.

## Gotchas

- Ordinary 8.9 child discovery reads one page. Strict purge traversal uses `searchpaging.CollectChildren` with explicit continuation, including sparse cursor pages. A positive unfinished count without sufficient verified membership fails planning.
- The default local Go 1.26.10 install lacks `vet`. The complete Go 1.26.10 toolchain is cached under `$(go env GOPATH)/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.darwin-arm64`. Set `GOROOT` and prepend its `bin` in the clean test environment when needed.

## Reusable Commands

- Use the feature quickstart's isolated environment. The T001 race check covered `go test -race -count=1 ./internal/domain ./c8volt/ops ./internal/services/ops/... ./internal/services/processdefinition/... ./internal/services/processinstance/...` and the existing all-process-definitions command regressions.
- T002 passed the quickstart's focused job tests and `go test -race -count=1 ./internal/domain ./internal/services/common ./internal/services/job/... ./c8volt/job`. Test-owned HTTP fixtures check one or many owners, sparse pages, exact rechecks and empty completion variables on both 8.9 and 8.10.

## Do Not Repeat

- Never reconstruct approval from JSON, the legacy keys-only handoff, a count without membership, or the sorted output of an unvalidated or incomplete search.
- Keep live Camunda, integration targets and environment-backed validation outside Ralph iterations.

## Current Handoff

- T003 in User Story 1 is dependency-ready after T001 and T002. Recheck `tasks.md`, then build the cancellation coordinator and one-pass definition drain check.
- T004 depends on T003 and owns the execution and deletion wiring. CLI and report work follow User Story 1.
