# Implementation Plan: Reconcile repeated root cancellation during purge

**Branch**: `389-reconcile-root-cancellation` | **Date**: 2026-12-25 | **Spec**: [spec.md](spec.md)

## Summary

Let `ops purge all-process-definitions --force --skip-listeners` recover from an approved root's repeated cancellation request returning 404 on Camunda 8.9 or 409 on Camunda 8.10. Preserve each root request's status, error and provenance; confirm the root through a fresh exact-key identity check; then continue the existing scoped listener loop where permitted. A 409 with a matching active root remains unresolved until it stops. Keep all three existing pre-deletion checks and the original failure behavior for unrelated errors. Add bounded per-root evidence to the opt-in result and audit without changing ordinary purge behavior.

## Technical Context

| Area | Decision |
| --- | --- |
| Language/Version | Go 1.26.0, repository toolchain `go1.26.10` |
| Primary Dependencies | Existing Cobra command, public ops facade, version-neutral domain, internal ops and process-instance services, `toolx/pool`, `toolx/poller`, shared HTTP error annotations and configured command logger. No new dependency. |
| Storage | Invocation-local approved scope, ordered per-root results, current observations and existing job evidence. Existing optional Markdown/JSON audit files only. |
| Testing | Adjacent Go unit tests, generated-client mocks, test-owned HTTP servers and isolated command execution tests with separate stdout/stderr capture. No live environment validation. |
| Target Platform | Existing CLI and library platforms. Full-history purge on Camunda 8.9 and 8.10; preserve Camunda 8.8 unsupported behavior. |
| Project Type | Single Go module with CLI, public facades and version-neutral internal workflow services. |
| Performance Goals | One root cancellation operation per approved root; one fresh read per candidate reconciliation, then existing bounded listener rounds. Preserve the existing ten-minute or earlier caller deadline, bounded workers and single completion submission per job. |
| Constraints | No scope expansion, new command flag, new approval, duplicate cancellation or raw HTTP details at normal/verbose level. Preserve report version, machine result envelope, error class, explicit `--no-wait` semantics and existing deletion gates. |
| Scale/Scope | Root evidence grows O(R) for R approved roots. Reuse the #387 O(F + J + C) invocation memory bound for F family members, J distinct handled jobs and C candidates in the current search round; discard completed round snapshots. |

The [research](research.md) resolves error provenance, root-level retention, identity checks, audit evidence and validation strategy. No unresolved decision blocks the design.

## Constitution Check

*GATE: Pass before Phase 0 research and re-check after Phase 1 design.*

| Principle | Before Phase 0 | After Phase 1 |
| --- | --- | --- |
| I. Operational proof | Pass. A 404/409 is not acceptance or permission to delete. | Pass. Fresh exact-key reconciliation and the three #387 readiness checks precede any deletion. Active 409 is unresolved until observed stopped. |
| II. CLI-first, script-safe | Pass. Preserve the existing command and controls. | Pass. Root facts are additive in the existing result/report; one JSON envelope, compact configured diagnostics and original exit behavior remain. |
| III. Proportional validation | Pass. Planning uses static artifact checks only. | Pass. The [quickstart](quickstart.md) specifies isolated adapter, service and command failures first; a broader race run is conditional on the implementation diff and a verified fake-only target. |
| IV. Documentation | Pass. Retry behavior affects what an operator can expect from an existing flag combination. | Pass. Update help/source metadata, README and purge guide; regenerate CLI docs if source metadata changes. No change to a user-facing flag or syntax. |
| V. Small compatible changes | Pass. Reuse the approved scope and listener coordinator. | Pass. A focused per-root result and POST provenance marker meet the requirement without replacing the public API or the coordinator. Alternatives and reasons appear in [research](research.md). |

No constitutional exception is required. The plan does not designate a live test target or make live validation an implementation gate.

## Project Structure

### Documentation (this feature)

| Artifact | Purpose |
| --- | --- |
| [spec.md](spec.md), [checklist](checklists/requirements.md) | User outcomes and quality validation |
| [research.md](research.md) | Phase 0 decisions, rationale and alternatives |
| [data-model.md](data-model.md) | Phase 1 identities, root outcomes and state transitions |
| [contracts/purge-retry.md](contracts/purge-retry.md) | Phase 1 command, facade, JSON, audit and failure contract |
| [quickstart.md](quickstart.md) | Phase 1 isolated validation guide |

`tasks.md` is produced by `$speckit-tasks`, not this planning phase.

### Source Code (repository root)

| Location | Responsibility |
| --- | --- |
| `internal/services/processinstance/v89/service.go`, `v810/service.go` | Mark only eligible approved-root cancellation POST failures with typed 404/409 provenance; preserve the underlying status and cause. |
| `internal/services/processinstance/bulk.go` and focused companion if needed | Return ordered detailed per-root reports and errors to the purge, sharing the existing bulk runner and keeping `CancelProcessInstances` compatible. |
| `internal/services/common/purge_process_instance.go` | Reuse the approved identity/state validator; place a shared provenance type beside existing process-instance failure helpers if needed. |
| `internal/services/ops/all_process_definitions_purge_listeners.go` | Reconcile each root, retain unresolved active 404/409 evidence, and reuse scoped listener rounds and deletion readiness checks. |
| `internal/domain/ops_all_process_definitions_purge_approval.go`, `c8volt/ops/purge_listener_{model,convert}.go` | Add detached, bounded root outcomes to the existing listener report and public result. |
| `cmd/cmd_views_ops_purge_all_processdefinitions.go`, `cmd/ops_report_purge_all_processdefinitions.go` | Compact configured human diagnostics, safe verbose facts and Markdown parity. Keep the existing JSON envelope. |
| `cmd/ops_purge_all_processdefinitions.go`, `README.md`, `docs/ops/purge-all-process-definitions.md`, generated `docs/cli/*` | Update source metadata and operator explanation only where behavior changes. Generate CLI docs from source. |
| Adjacent `*_test.go` and `testx` | Isolated adapter, coordinator, output, audit and regression coverage. |

**Structure decision** — The internal ops service owns polling and deletion gating. Process-instance adapters own versioned cancellation responses. The public facade maps typed evidence and errors without orchestrating retries. No generated client edits or new command execution mode are needed.

## Phase 0 — Research decisions

The [research](research.md) chooses a typed approved-root POST failure marker, ordered internal per-root results, exact-key reconciliation, reuse of the existing deadline and checks, additive safe root outcomes, and isolated validation. It rejects aggregate-error inference because the pool joins worker errors without root ownership; it rejects a second cancellation pass because a repeated mutation could change the approved operation. These decisions resolve all technical unknowns from the context table.

## Phase 1 — Design

### Root cancellation boundary

1. In the 8.9 and 8.10 adapters, preserve the normal precheck: approved root membership, root parent, exact identity and terminal/absent no-op. At the cancellation POST only, wrap an HTTP 404/409 in a typed marker that carries the original error and status. Do not mark a GET 404, ancestry failure, job response or any later error. Do not change ordinary cancellation behavior.
2. Share the existing `CancelProcessInstances` worker/progress path with a purge-focused detailed result. For each frozen root, retain its key, operation-started and POST-attempted facts, `Reporter` and own error in input order. Do not infer POST acceptance solely from a precheck's synthetic status. Preserve existing fail-fast on definitive errors. A marked 404/409 remains a candidate for reconciliation and must not cancel unrelated approved roots before the coordinator evaluates it. Keep ordinary callers' signature and behavior.
3. In `coordinatePurgeCancellationListeners`, inspect every expected root slot. Missing or unstarted slots, unrelated errors and unmarked failures remain blockers. Never derive one root's error from `errors.Join` or use aggregate `errors.Is` to qualify all roots. Rebuild the final aggregate from definitive, unreconciled failures; a reconciled request failure remains evidence but does not itself fail the purge. Preserve known partial facts and the original cause/class for definitive failures.

### Fresh reconciliation and listener rounds

4. For each marked 404/409, read the exact root key with the same bounded context and stage controls. A genuine exact-key `ErrNotFound` establishes absence. A present root must match key, parent, process-definition key and tenant and have a recognized state. Terminal or absent proceeds as already stopped without claiming POST acceptance. A matching active root after either response enters listener rounds as unresolved. Suspended/unknown state, mismatch or failed read blocks. Keep the root's original request status and error independently of the fresh read.
5. Continue using `checkPurgeCancellationRound`: observe all approved members, complete only eligible jobs on frozen keys, repeat after empty searches while any member is unfinished, then perform a complete post-stop search and selected-definition drain. Refresh unresolved root outcomes from valid member observations. If an active 404 or 409 never stops, finish at the shared deadline with a root-cancellation hint and no deletion. A different failure keeps its own blocker. Do not reset the deadline or reinterpret explicit `--no-wait`.
6. Permit the existing history and definition deletion path only after all three readiness checks pass. Preserve child-first exact history deletion, later definition confirmation, partial evidence and existing no-work behavior. Recheck context before the deletion transition. The added root evidence is never a substitute for scope or drain proof.

### Result, audit and error path

7. Add ordered `RootOutcomes` to the opt-in `PurgeListenerReport`, clone and convert it through domain and public models, and mirror it in the existing JSON result/report and Markdown audit. Use the [contract's](contracts/purge-retry.md) bounded enums and optional status/state fields. Omit root rows before root execution and on ordinary purges. Keep per-root raw error values internal, preserving existing machine error evidence separately.
8. Trace a failed run from the adapter's typed error through bulk result, ops reconciliation, facade conversion, command rendering, configured logger and exit. Render one compact human aggregate and safe verbose root facts; maintain the original failure class and exactly one JSON envelope on partial failure. Check both stdout and stderr for raw URL, method and body under normal and verbose; DEBUG remains controlled by existing redaction. Avoid a second error renderer after an envelope.
9. Update the operator description of retry behavior in command source metadata, README and purge guide. Regenerate `docs/cli/*` with `make docs-content`; do not hand-edit generated files. No prompt, flag, alias or machine schema meaning changes.

## Validation strategy and traceability

| Requirements | Outcomes | Isolated evidence to add or extend |
| --- | --- | --- |
| FR-001–FR-003 | SC-001, SC-003 | Ordered per-root error/status and provenance on 8.9 POST 404 and 8.10 POST 409; no qualification from precheck/unrelated 404/409; mixed roots and fail-fast. |
| FR-004–FR-006 | SC-001–SC-003 | Fresh exact-key absence/terminal/active reads, identity mismatch, active 404/409 listener handling, delayed scoped listener, one submission per job and no scope expansion. |
| FR-007–FR-008 | SC-004–SC-005 | Active 409 timeout, post-stop exhaustive search, definition drain, explicit no-wait, interruption and zero deletion on every failed gate. |
| FR-009–FR-010 | SC-003, SC-004, SC-006 | Domain/public copy, JSON and Markdown parity, safe plain/structured logger routing, quiet/WARN, verbose, both DEBUG routes, partial result and original exit. Ordinary purge regressions. |

Follow the [quickstart](quickstart.md) after implementation. Start with targeted tests in the touched packages and `gofmt` touched Go files. Because a shared bulk runner and concurrent root handling may affect several packages, consider `make test` after confirming the target and inherited environment cannot enable live tests. The repository's implementation testing boundary prohibits integration, smoke or manual checks against a running Camunda environment. This planning pass requires only static artifact checks.

## Complexity Tracking

No constitutional violation requires an exception. The focused result type and provenance marker add only the evidence needed to distinguish a failed root POST from unrelated failures; the [research alternatives](research.md) explain why aggregate inference, generic reporter changes and repeated mutation are insufficient.
