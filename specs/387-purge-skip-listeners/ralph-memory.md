# Ralph Memory

Feature: 387-purge-skip-listeners
Started: 2026-12-17T09:47:55Z

## Codebase Patterns

- `SearchProcessDefinitionsPages` validates continuation and counts before the page visitor runs. The listener preview uses the visitor's raw page order for the distinct definition limit. Latest mode exhausts pages before selecting the highest version per tenant and BPMN ID.
- `PreviewFrozenProcessDefinitionDeletion` gathers unfinished seeds for the selected definitions, then uses `DryRunFrozenCancellationFamilies` to expand each distinct root once. It checks every seed's ancestry against the same parent-first graph used for impact counts. Exact-key family reads use explicit continuation, including the 8.9 child adapter.
- The public `ApprovedPlan` wraps a detached domain snapshot. `Scope()` returns a copy. Approval binds the original selector, tenant, version, discovery controls, force, bypass and wait choice. A verified empty attachment is valid across the two-call flow. Listener result and report projections are independent.
- `completion.NarrowCancellationListenerBatch` validates the full uncapped search against the canonical approved owner set and effective tenant. It returns every pending observation, including handled keys, and a detached execution subset in discovery order. Use the original batch for historical observations and the subset only for execution. The handled predicate receives canonical job keys.
- Derived listener proof requires a payload-free execution and matching owner, tenant, kind and event on recheck and reconciliation. The shared preparer records conflicting duplicate owner or state observations in scoped proof so purge rejects an ambiguous round.
- `coordinatePurgeCancellationListeners` retains root reports and listener evidence on error. When all ordered checks pass, it returns detached, parent-first families with refreshed states. Only proven not-found instance reads produce `StateAbsent`.
- Both supported root adapters verify the frozen root identity before cancellation. The scoped job search uses the approved tenant for an explicit foreign-tenant definition, and each candidate must match its approved owner tenant even when the search has no tenant filter.
- `ExecuteProcessInstanceStoppedHistoryDeletion` validates the refreshed graph as a whole and walks it child first. Proven-absent nodes stay in the graph for ordering but produce no exact delete call. Member reports retain started operations, including failures, while `MutationSubmitted` tracks accepted mutations. A terminal root precheck emits a skipped cancellation fact.
- `DeleteProcessDefinitionResources` leaves unstarted slots unkeyed. Opt-in purge includes only keyed rows and retains request keys and status codes after failed confirmation. Confirmation failures contribute failed rows even after an accepted resource response.

## Decisions

- Attach the existing technical-key lookup semantics to explicit definitions. When a verified definition belongs to a different tenant, exact impact reads avoid a false zero from the configured search filter. Preserve observed definition and family tenant evidence in later stages.
- Validate scope and stage controls before using approved keys. Keep the definition limit separate from family membership and future job searches.
- A pending observation on an already handled key blocks the clean-round check. The coordinator uses full-batch observations and one bounded exact read per outstanding accepted key per round. Missing exact reads can recover within the original deadline. Derived execution batches never resubmit a handled key.
- Opt-in execution verifies advertised resource history support before cancellation and requires the job service only for a nonempty family. An empty family requires a fresh definition count without job discovery. History and definition deletion use the original caller context and explicit wait choice.

## Gotchas

- Ordinary 8.9 child discovery reads one page. Strict purge traversal uses `searchpaging.CollectChildren` with explicit continuation, including sparse cursor pages. A positive unfinished count without sufficient verified membership fails planning.
- The default local Go 1.26.10 install lacks `vet`. The complete Go 1.26.10 toolchain is cached under `$(go env GOPATH)/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.darwin-arm64`. Set `GOROOT` and prepend its `bin` in the clean test environment when needed.

## Reusable Commands

- Use the feature quickstart's isolated environment. The T001 race check covered `go test -race -count=1 ./internal/domain ./c8volt/ops ./internal/services/ops/... ./internal/services/processdefinition/... ./internal/services/processinstance/...` and the existing all-process-definitions command regressions.
- T002 passed the quickstart's focused job tests and `go test -race -count=1 ./internal/domain ./internal/services/common ./internal/services/job/... ./c8volt/job`. Test-owned HTTP fixtures check one or many owners, sparse pages, exact rechecks and empty completion variables on both 8.9 and 8.10.
- T003 passed the focused ops, process-definition and job checks and `go test -race -count=1 ./internal/services/ops/... ./internal/services/processdefinition/... ./internal/services/processinstance/... ./internal/services/job/... ./internal/services/common ./c8volt/ops ./c8volt/job`. Use `testing/synctest` with in-process ports for deterministic expiry and polling tests.
- `TestPurgeSkipListenersClientWorkflow` drives the public facade and actual 8.9 and 8.10 adapters through a test-owned HTTP transport inside `testing/synctest`. T004 passed focused facade, ops, process-instance, process-definition and resource tests, the race-enabled service and facade suite, and the existing all-process-definitions command regressions.

## Do Not Repeat

- Never reconstruct approval from JSON, the legacy keys-only handoff, a count without membership, or the sorted output of an unvalidated or incomplete search.
- Keep live Camunda, integration targets and environment-backed validation outside Ralph iterations.

## Current Handoff

- T005 in User Story 2 is dependency-ready after T004. Recheck `tasks.md`, then register the local flag, carry the opaque approval through the existing consent path, and deliver the command views, reports and documentation with isolated terminal and logger tests.
- Pass the same explicit no-wait choice to preview and execution. Render listener status separately from history and definition deletion. The service emits the existing cancel, drain, history and definition stage names and preserves classified errors with partial results.
- T006 depends on T005.
