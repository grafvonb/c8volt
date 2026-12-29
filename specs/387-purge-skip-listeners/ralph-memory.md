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
- In the command's two-call flow, opt-in carries `ApprovedPlan`; the ordinary path still carries discovered keys and scope status. Authoritatively empty discovery skips the prompt and executes without another discovery. Definitions with no affected family use the ordinary confirmation wording and do not search for jobs.
- Listener summaries and verbose typed outcomes use `renderHumanLine`. Failure rendering preserves one shared JSON envelope or one bounded configured ERROR; Markdown and JSON audit output use the independent report projection.
- Keep purge and audit-write errors separate through rendering. A failed write after successful deletion still returns the workflow result in the failure envelope. If both fail, the purge determines the class and exit code; the write failure adds detail only. Listener work alone does not permit overwriting an audit file.

## Decisions

- Attach the existing technical-key lookup semantics to explicit definitions. When a verified definition belongs to a different tenant, exact impact reads avoid a false zero from the configured search filter. Preserve observed definition and family tenant evidence in later stages.
- Validate scope and stage controls before using approved keys. Keep the definition limit separate from family membership and future job searches.
- A pending observation on an already handled key blocks the clean-round check. The coordinator uses full-batch observations and one bounded exact read per outstanding accepted key per round. Missing exact reads can recover within the original deadline. Derived execution batches never resubmit a handled key.
- Opt-in execution verifies advertised resource history support before cancellation and requires the job service only for a nonempty family. An empty family requires a fresh definition count without job discovery. History and definition deletion use the original caller context and explicit wait choice.
- A caller cancellation during job paging is not malformed gateway evidence. Check the caller context after the page read before applying the incomplete-search classification for the internal empty-page budget.

## Gotchas

- Ordinary 8.9 child discovery reads one page. Strict purge traversal uses `searchpaging.CollectChildren` with explicit continuation, including sparse cursor pages. A positive unfinished count without sufficient verified membership fails planning.
- The default local Go 1.26.10 install lacks `vet`. The complete Go 1.26.10 toolchain is cached under `$(go env GOPATH)/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.darwin-arm64`. Set `GOROOT` and prepend its `bin` in the clean test environment when needed.

## Reusable Commands

- Use the feature quickstart's isolated environment. The T001 race check covered `go test -race -count=1 ./internal/domain ./c8volt/ops ./internal/services/ops/... ./internal/services/processdefinition/... ./internal/services/processinstance/...` and the existing all-process-definitions command regressions.
- T002 passed the quickstart's focused job tests and `go test -race -count=1 ./internal/domain ./internal/services/common ./internal/services/job/... ./c8volt/job`. Test-owned HTTP fixtures check one or many owners, sparse pages, exact rechecks and empty completion variables on both 8.9 and 8.10.
- T003 passed the focused ops, process-definition and job checks and `go test -race -count=1 ./internal/services/ops/... ./internal/services/processdefinition/... ./internal/services/processinstance/... ./internal/services/job/... ./internal/services/common ./c8volt/ops ./c8volt/job`. Use `testing/synctest` with in-process ports for deterministic expiry and polling tests.
- `TestPurgeSkipListenersClientWorkflow` drives the public facade and actual 8.9 and 8.10 adapters through a test-owned HTTP transport inside `testing/synctest`. T004 passed focused facade, ops, process-instance, process-definition and resource tests, the race-enabled service and facade suite, and the existing all-process-definitions command regressions.
- T005 passed the focused `./cmd` race suite, `go vet ./cmd`, `make docs-content`, and `make test PKG=./cmd` in the isolated environment. Use the Makefile's 20-minute timeout for the full command package; Go's 10-minute default expired near the end of the suite.
- T006 passed the quickstart's focused CLI matrix and `make test PKG=./...` without live tags. The command trace covers both supported versions and both wait choices, plus a failed final page and a subprocess context interruption.

## Do Not Repeat

- Never reconstruct approval from JSON, the legacy keys-only handoff, a count without membership, or the sorted output of an unvalidated or incomplete search.
- Keep live Camunda, integration targets and environment-backed validation outside Ralph iterations.

## Current Handoff

- Feature complete; no handoff required.
