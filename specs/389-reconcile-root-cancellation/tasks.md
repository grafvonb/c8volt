# Tasks: Reconcile repeated root cancellation during purge

**Input**: [spec.md](spec.md), [plan.md](plan.md), [research.md](research.md), [data-model.md](data-model.md), [contract](contracts/purge-retry.md), [quickstart.md](quickstart.md)

**Branch**: `389-reconcile-root-cancellation` · **Issue**: #389

**Tests**: The [issue acceptance criteria](spec.md) require isolated coverage for Camunda 8.9 404, Camunda 8.10 409, delayed listeners, identity mismatch, unrelated failure and an active root that never stops. Each implementation task includes fixtures, tests, formatting and its closest check. No running Camunda environment is an implementation test target.

**Organization**: Tasks follow the two P1 user stories. Existing #387 purge behavior is reused; no project setup or separate test-only tasks are needed.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: An independently executable task touching different files without an incomplete dependency. None are marked because the shared cancellation path and story slices are sequential.
- **[Story]**: `[US1]` completes a safe retry; `[US2]` prevents unsafe deletion and gives a useful failure.

## Phase 1: Setup (Existing project)

**Purpose**: Use the existing Go module, #387 purge workflow and approved branch. No setup task is needed; context reading and branch checks are work-unit responsibilities under [AGENTS.md](../../AGENTS.md).

---

## Phase 2: Foundational (Required by both stories)

**Purpose**: Preserve cancellation-request provenance and per-root evidence before changing the purge coordinator.

- [x] T001 Preserve approved-root cancellation POST provenance and ordered per-root results across `internal/services/processinstance/v89/service.go`, `internal/services/processinstance/v810/service.go`, `internal/services/common/process_instance_cancel_request_failure.go` (new) and `internal/services/processinstance/bulk.go` (or a focused companion). Mark only an approved-root POST 404/409, retain its original typed status/cause and POST-attempt fact, and keep `CancelProcessInstances` compatible. A marked request failure remains eligible for reconciliation without prematurely triggering fail-fast; definitive errors and unstarted slots remain distinct. Implement the constrained `RootCancellationResult.rootKey`, `RootCancellationResult.operationStarted`, `RootCancellationResult.postAttempted`, `RootCancellationResult.reporter`, `RootCancellationResult.requestError` and `RootCancellationResult.requestProvenance` fields from [data-model.md](data-model.md#per-root-operation-evidence). Add test-owned HTTP cases in `internal/services/processinstance/v89/service_test.go` and `internal/services/processinstance/v810/service_test.go` for 8.9 POST 404, 8.10 POST 409, GET 404, identity mismatch and unrelated errors; extend `internal/services/processinstance/bulk_test.go` for mixed roots, ordering, one logical operation per root, fail-fast, partial results and unchanged ordinary callers. Format touched Go files and run targeted `go test ./internal/services/processinstance/... -run 'TestCancelProcessInstances|TestPurgeRootCancellation|TestService_CancelProcessInstance' -count=1` after verifying fake-only targets.

**Checkpoint**: The detailed cancellation result compiles and preserves per-root provenance, with no change to ordinary cancellation callers.

---

## Phase 3: User Story 1 — Finish a safe purge retry (Priority: P1) 🎯 MVP

**Goal**: A retry can continue after an approved root's cancellation POST 404/409 when a fresh exact-key observation allows it, and can handle a late listener after an active 409 without broadening the approved scope.

**Independent Test**: Simulate the 8.9 404 and 8.10 409 responses, an exact-key absent/terminal root, a matching active root, at least one complete empty listener search followed by a late eligible job, and mixed roots. Verify one cancellation operation per root, only approved-key job completions, all three readiness checks before deletion, and accurate success result/audit facts in one invocation.

- [x] T002 [US1] Reconcile each approved root in `internal/services/ops/all_process_definitions_purge_listeners.go` using T001's individual result: fresh exact-key absence or identity-matched terminal may continue, and a matching active 409 remains unresolved while the existing scoped listener rounds continue. Preserve the shared deadline, post-stop exhaustive search, definition drain and explicit `--no-wait` deletion behavior. Implement `PurgeListenerReport.RootOutcomes` plus `PurgeRootOutcome.rootKey`, `PurgeRootOutcome.request`, `PurgeRootOutcome.statusCode`, `PurgeRootOutcome.observedState`, `PurgeRootOutcome.resolution` and `PurgeRootOutcome.reason` as constrained in [data-model.md](data-model.md#reported-root-outcome), with detached mapping in `internal/domain/ops_all_process_definitions_purge_approval.go`, `c8volt/ops/purge_listener_model.go` and `c8volt/ops/purge_listener_convert.go`. Add safe success display and Markdown parity in `cmd/cmd_views_ops_purge_all_processdefinitions.go` and `cmd/ops_report_purge_all_processdefinitions.go`; update source metadata in `cmd/ops_purge_all_processdefinitions.go`, `README.md` and `docs/ops/purge-all-process-definitions.md`, then regenerate `docs/cli/*` with `make docs-content`. Extend isolated coordinator, facade and command success tests in `internal/services/ops/all_process_definitions_purge_listeners_test.go`, `c8volt/ops/convert_test.go`, `c8volt/ops/client_test.go`, `cmd/ops_purge_all_processdefinitions_listeners_test.go` and `cmd/ops_report_purge_all_processdefinitions_test.go` for both versions, mixed roots, delayed listeners, JSON/audit parity, no duplicate job submission and unchanged ordinary purge; format touched Go files and run targeted `go test ./internal/services/ops -run 'TestPurgeSkipListeners' -count=1`, `go test ./c8volt/ops -run 'TestPurge' -count=1` and `go test ./cmd -run 'TestPurgeSkipListeners' -count=1` after verifying fake-only targets.

**Checkpoint**: User Story 1 works through the command and facade with an isolated retry and a matching successful audit; the ordinary purge path remains compatible.

---

## Phase 4: User Story 2 — Prevent deletion on unresolved cancellation (Priority: P1)

**Goal**: A failed or uncertain root cannot authorize deletion, and the operator receives one actionable, correctly routed diagnostic with accurate partial results.

**Independent Test**: Exercise an active root after 404, an active 409 that never stops, identity change, unreadable/unknown/suspended state, a 404/409 outside the root POST, another root's ordinary failure, missing root result and partial listener work. Assert zero history/definition requests, preserved error class/exit and partial root/job outcomes, one compact human ERROR or one JSON envelope, and no raw transport facts at normal or verbose level.

- [x] T003 [US2] Complete the blocking and timeout paths in `internal/services/ops/all_process_definitions_purge_listeners.go` and focused helpers: retain each unreconciled root's cause, distinguish definitive failures from active-409 deadline expiry, preserve earlier listener outcomes, and keep the original failure/exit behavior. Extend `internal/services/ops/all_process_definitions_purge_listeners_test.go` and `internal/services/ops/all_process_definitions_purge_test.go` with the full negative matrix and zero deletion assertions, including `--no-wait`, fail-fast and partial work. Finish the configured-logger error path and safe per-root verbose/Markdown/JSON evidence in `cmd/cmd_views_ops_purge_all_processdefinitions.go`, `cmd/ops_report_purge_all_processdefinitions.go` and `cmd/ops_purge_all_processdefinitions_listeners_test.go` plus `cmd/ops_report_purge_all_processdefinitions_test.go`: verify configured/inherited destinations, INFO/WARN/quiet, plain and structured formats, both DEBUG routes, URL/method/body redaction on both streams, exactly one JSON envelope with EOF and the original exit class; a direct stderr print or raw aggregate must fail the tests. Align the failure explanation in `cmd/ops_purge_all_processdefinitions.go`, `README.md` and `docs/ops/purge-all-process-definitions.md` and rerun `make docs-content` if metadata changes. Format touched Go files; run targeted `go test ./internal/services/ops -run 'TestPurgeSkipListeners' -count=1` and `go test ./cmd -run 'TestPurgeSkipListeners' -count=1`. Because the shared bulk runner and concurrent execution change across packages, run `make test` after verifying its target and inherited environment stay within the isolated testing boundary; otherwise report that limitation without using a live target.

**Checkpoint**: User Story 2 independently proves blocked deletion and trustworthy diagnostics for every listed failure, including after partial work.

---

## Phase 5: Polish & Cross-Cutting Concerns

**Purpose**: All required documentation, formatting, generated-reference updates and validation are included with the behavior they check in T001–T003. Do not create a separate check or live-environment task.

---

## Dependencies & Execution Order

### Phase dependencies

`T001 → T002 → T003`. T001 supplies the per-root evidence needed by both stories. T002 delivers the safe retry; T003 adds the complete failed-retry contract. Each task leaves the repository compiling and passes its closest isolated checks.

### User story dependencies

- **User Story 1 (T002)**: Depends on the Phase 2 result; its positive flow is independently demonstrable through fake-backed command execution.
- **User Story 2 (T003)**: Depends on the same reconciliation path from T002; its negative and partial-result flows are independently demonstrable. This ordering avoids implementing the same root workflow twice.

### Parallel opportunities and examples

- **User Story 1**: No task marked `[P]`; T002 needs T001's typed root outcomes and changes the coordinator and public mapping together. Its HTTP, service and command fixtures are part of the same compiling work unit.
- **User Story 2**: No task marked `[P]`; T003 extends the same coordinator and output path after T002. Failure fixtures and documentation ship with the behavior they validate.

---

## Implementation Strategy

1. Complete T001 as the shared foundation, preserving existing callers and their tests.
2. Deliver T002 as the MVP: an approved retry reaches late scoped listeners and the usual deletion checks, with accurate result/audit evidence.
3. Complete T003 before declaring the feature finished: all unresolved and unrelated failures block deletion and produce correctly routed, bounded diagnostics.
4. Use only the isolated checks in [quickstart.md](quickstart.md), keep each task's implementation and validation together, and report any real-engine behavior not verified by those checks as a coverage limitation.

## Notes

- The [implementation testing boundary](../../AGENTS.md#implementation-testing-boundary) overrides any older live-test suggestion. Neither an implementation nor a Ralph iteration may probe or mutate a running Camunda environment for validation.
- For Ralph execution, read [specs/ralph-implementation-rules.md](../ralph-implementation-rules.md) and preserve the issue-numbered branch. Issue-associated commits must use a Conventional Commit subject ending in ` #389`.
- Review adjacent tasks for consolidation before implementation; do not split fixtures, tests or documentation from the behavior they prove.
