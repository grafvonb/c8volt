# Implementation Plan: Skip cancellation listeners during process definition purge

**Branch**: `387-purge-skip-listeners` | **Date**: 2026-12-17 | **Spec**: [spec.md](spec.md)

## Summary

Extend `c8volt ops purge all-process-definitions --force` with explicit `--skip-listeners` consent. Freeze the reviewed process families, request cascading cancellation at their roots without waiting for terminal state, then repeatedly find and complete eligible cancellation listeners. The purge can delete history only after every approved instance has stopped, a subsequent exhaustive job search proves no pending listeners remain, and the selected definitions have drained. A caller's explicit `--no-wait` controls deletion confirmation. The implicit setting used to start cancellation never changes that choice.

Keep the new workflow in the existing ops service. Reuse scoped job completion, family traversal, exact history deletion and preplanned definition deletion. Retain the current path when the bypass is disabled.

## Technical Context

| Area | Decision |
| --- | --- |
| Language/Version | Go 1.26.0, repository toolchain `go1.26.10` |
| Primary Dependencies | Existing Cobra and pflag command tree, public ops facade, domain models, internal ops, job, process instance, process definition and resource services. Reuse `toolx/pool`, `toolx/poller`, shared logging and HTTP diagnostics. No new dependency. |
| Storage | Invocation-local copies of the approved scope, latest observations and one outcome per distinct handled job. Existing optional Markdown and JSON audit files only. |
| Testing | Go tests with testify, deterministic time, mocked services and generated clients, test-owned HTTP servers and isolated CLI subprocesses with terminal stdin. |
| Target Platform | Existing c8volt CLI and library platforms. Full-history purge on Camunda 8.9 and 8.10. Preserve the 8.8 unsupported path and version-specific suspended counts. |
| Project Type | Single Go module with CLI, public facades and version-neutral workflow services. |
| Performance Goals | One bounded cancellation window of at most ten minutes or the earlier caller deadline. One logical root cancellation per distinct root. At most one intentional completion submission per canonical job key. One scoped paged search per round, with bounded parallel state reads and completion workers under existing controls. |
| Constraints | Require force and independent consent. No expansion after approval, new global flags or generated-client changes. Preserve tenant and authorization rules, confirmation behavior, machine contracts and error classes. |
| Scale/Scope | The definition limit never caps family members or listener jobs. For F affected instances, J distinct handled jobs and R candidates in the current round, retain O(F + J + R) workflow evidence in addition to the existing definition plan. Discard old pages and completed round snapshots. |

## Constitution Check

The initial check applies the [project constitution](../../.specify/memory/constitution.md) to the clarified scope. The second check reviews the decisions and contracts below.

| Principle | Before Phase 0 | After Phase 1 |
| --- | --- | --- |
| I. Operational proof | Pass. Separate cancellation acceptance from permission to delete. | Pass. The family check, fresh listener search and definition drain are mandatory. Only explicit no-wait waives later confirmation. |
| II. CLI-first, script-safe | Pass. Extend a single existing command and preserve disabled behavior. | Pass. Local dependency validation, scoped prompt, additive typed evidence, one envelope and unchanged failure exits are specified. |
| III. Proportional validation | Pass. Restrict planning to document checks and design isolated verification. | Pass. The quickstart pairs targeted tests with each behavior and justifies a final race run for shared concurrent execution. |
| IV. Documentation | Pass. The operator must understand the bypass before consent. | Pass. Update help, examples, README, the purge guide and regenerated CLI reference with the command change. |
| V. Small compatible changes | Pass. Existing service dependencies and scoped completion cover all operations. | Pass. New logic is limited to retaining approval, coordinating rounds, deriving a safe batch subset and preserving evidence. Existing adapters own version differences. |

No gate exceptions or unresolved product decisions remain. The ten-minute limit uses the existing drain default as assumed in the specification.

## Project Structure

### Documentation (this feature)

| File | Purpose |
| --- | --- |
| [spec.md](spec.md) and [checklist](checklists/requirements.md) | Requirements and three accepted clarifications |
| [research.md](research.md) | Phase 0 findings, reasons and alternatives |
| [data-model.md](data-model.md) | Phase 1 identities, invariants, lifecycle and evidence |
| [contracts/purge.md](contracts/purge.md) | CLI, public facade, output, report and failure contract |
| [quickstart.md](quickstart.md) | Isolated validation procedures and expected outcomes |

`tasks.md` belongs to the subsequent `$speckit-tasks` phase.

### Source Code (repository root)

| Location | Responsibility |
| --- | --- |
| `cmd/ops_purge_all_processdefinitions.go` | Register the local flag, validate its dependency, populate the public request and pass approval across the existing prompt. |
| `cmd/ops_purge_all_processdefinitions_listeners.go` (proposed) | Isolate opt-in prompt wording, mode-specific handoff and any additional command-only controls. |
| `cmd/cmd_views_ops_purge_all_processdefinitions.go`, `cmd/ops_report_purge_all_processdefinitions.go`, `cmd/ops_purge_all_processdefinitions_progress.go` | Human and JSON results, Markdown report, bounded errors and existing activity policy. |
| `c8volt/ops/model.go`, `convert.go` and focused listener model/conversion files | Public values, detached approval and partial-result mapping. Retain `client.go` delegation and `c8volt/ferrors` conversion. |
| `internal/domain/ops_all_process_definitions_purge.go` and a focused companion | Request, approved scope, stage and audit facts. Keep CLI wording out of the domain. |
| `internal/services/ops/all_process_definitions_purge.go` and proposed `all_process_definitions_purge_{plan,listeners}.go` | Dispatch, approval validation, cancellation coordination, evidence merge and gated deletion. |
| `internal/services/processdefinition/{delete,search}.go` | Share validated traversal, force-impact preview, single-pass unfinished counts and preplanned resource deletion. |
| `internal/services/processinstance/{dryrun,selected_cancel,selected_delete,bulk}.go` | Preserve observed family graphs, cancel approved roots and reuse child-first exact history execution. |
| `internal/services/job/completion` | Derive and verify a never-attempted subset from complete scoped evidence. Leave general completion behavior and version-specific submitters intact. |
| Adjacent `*_test.go`, `testx`, `README.md`, `docs/ops/purge-all-process-definitions.md`, `docsgen` | Fixtures, contract tests, guidance and generated docs. |

**Structure decision** — `internal/services/ops.Service` already receives the scoped job API, process instance, definition and resource dependencies. No CLI polling, public service orchestration, new generated endpoint or blanket option in `c8volt/foptions` is needed. Keep production helpers in their owning packages and avoid cross-importing job and definition services.

## Phase 0 — Research decisions

[Research](research.md) resolves the blocking root wait, approval drift, immutable job batch membership, concurrent worker outcomes, shared deadline, exact history deletion and compatibility of the report. The main cost is retaining the approved graph and per-job evidence. Rebuilding the graph can expand destructive scope. Reusing an earlier execution batch can submit a key twice.

## Phase 1 — Design

### Approval and early returns

1. Bind a command-local Boolean, reset it in command tests and validate it with `missingDependentFlagsf`. Expose it through normal command capability discovery without marking `--force` globally required. Preserve aliases and the command's current output modes.
2. Normalize request and call options in `PurgeAllProcessDefinitions`. Validate effective force, preserve dry-run from either source and reject state-check bypass for this opt-in. Confirm version and resource capability before destructive work. Require the scoped job dependency before a nonempty cancellation can start. Do not make ordinary purges, previews or empty scopes depend on a job request.
3. Use `SearchProcessDefinitionsPages` for validated filtered discovery as described in research. Preserve direct keys, tenant semantics, limits and progress. Reuse the force-impact planner. Share its expansion through a helper returning both the existing preview and `ProcessInstanceMutationFamily` values from the same traversal observations. Require complete ancestry, child coverage and advancing pages. Normalize and verify the graph before confirmation, including shared roots across definitions.
4. Return a detached plan to the interactive caller. The command displays scope and bypass together and returns the private attachment on approval. The service validates selection, tenant, capability, intent and graph consistency before consuming it. Preserve an authoritative empty approval without rediscovery. For automatic confirmation, perform the same planning and validation once. Keep a separate dry-run invocation read-only and non-replayable through serialized output.
5. No matching definitions means the established successful no-op. No affected families means no cancellation or job discovery. Verify no unfinished work appeared before proceeding with the original selected definitions. A new blocker cannot enlarge the plan.

### Stage controls

`cmd/cmd_options.go` may already supply force, dry-run and no-wait. Derive new stage-local options from the effective configuration, with deliberate overrides applied last. Simply omitting an extra `WithNoWait()` cannot clear a previously supplied option. Do not mutate shared option slices or the report's request.

| Stage | Wait policy | Other safeguards |
| --- | --- | --- |
| Plan | Read only | Force-aware impact. Check state and tenant visibility. |
| Root cancellation | `NoWait=true` even without a user flag | Keep state prechecks. Send only deduplicated roots. Disable secondary parent escalation on changed inputs. Retain worker, progress and fail-fast controls. |
| Instance observations, job handling, definition drain | `NoWait=false` even when explicitly supplied | Preserve normal reconciliation, effective tenant and backoff. Never bypass job scope or pass mutation payloads. |
| History and definition deletion | Use the original explicit choice | Exact approved members only. Disable forced recancellation on a history conflict. Preserve version-specific confirmation. |

### Bounded cancellation and listener handling

Create a child context before submitting cancellation. Use `poller.DefaultCompletionTimeout` and the caller's earlier limit. Preserve caller errors and timeout classification. Use one paced `poller.WaitForCompletion` with its progress disabled. Let command activity own display. Bound nested work with the same context and check its error before accepting success. Test the round decision independently from pacing and simulate deadline expiry with a controlled caller context.

- Call `CancelProcessInstances` and verify every expected root result including skipped terminal roots. A rejection, missing result or interruption stops further stages. Keep partial evidence.
- Each round reads approved member states through `GetProcessInstanceStateByKey` with bounded workers. Apply existing confirmed-absence rules only to a genuine not-found observation. Treat lack of access, contradictory identity and indeterminate responses as blockers. Do not invoke a blocking family waiter before handling jobs.
- Call `jobAPI.PrepareJobCompletionBatch` with the full approved key set, including when a family has just stopped. Validate its proof before any execution or empty return. Use an internal `job/completion` helper to derive new eligible candidates from the validated batch, preserving order, owner facts and tenant evidence. Keep the full observations for previously submitted jobs. The helper can only narrow a validated batch.
- Call `jobAPI.ExecuteJobCompletionBatch` once for a nonempty derived batch. Merge every available outcome before handling errors. Keep acceptance distinct from observed completion. Reconcile worker races and ambiguous responses under the same deadline. Use bounded same-key observations for outstanding accepted jobs, with no second submission. Follow the [state rules](data-model.md) for missing, historical, stale and unknown states.
- If any member is unfinished, pending jobs were observed or new work was just submitted, repeat the checks. Only a fresh complete search after terminal observations with no pending or unresolved listener permits the one-pass definition count. A positive count returns to the same loop. A failed page, unsatisfied target or deadline ends execution without deletion.
- A clean round authorizes the deletion transition once. Check cancellation before the transition, release the child context, then use the original caller context for deletion. Preserve the established timeout for each later confirmation.

### Deletion, audit and command output

Refresh only state on a detached copy of the validated families. Reuse `ExecuteProcessInstanceFrozenDeletion` through a narrowly factored path that skips proven-absent keys in postorder and retains progress and per-family failure behavior. Exclude forced conflict recancellation. After history success call `DeleteProcessDefinitionResources` with the frozen plan items. Preserve the existing version-specific resource behavior including deferred history without a returned batch on 8.10.

Maintain separate cancellation, listener, history and definition evidence. Track actual history dispatch even on failed responses. Derive submitted definition keys from started keyed operations, excluding zero-value worker slots. Early failures must bypass the current unconditional copy of candidate keys. Never classify a confirmation failure as success solely from an accepted response. Preserve report-file overwrite policy. Project evidence through `finishAllProcessDefinitionsPurgeResult` and the facade even on error.

Follow the [contract](contracts/purge.md) for notices, Markdown, JSON and human text. Maintain stage order and distinguish cancellation submitted from terminal confirmation. Reuse the current drain activity and aggregate progress, suppress per-key chatter, and route INFO summaries through `renderHumanLine`. Preserve classified causes through `ferrors.FromDomain`, the existing failure renderer and `exitAfterRenderedResult`. One bounded human diagnostic or one JSON envelope must survive partial work. Review changed print calls and error formatting at each output boundary.

### Implementation boundaries for task generation

Keep domain, service and facade types, conversions and any changed interface consumers compiling together. Group the frozen graph and strict discovery with their safety tests. The completion subset helper can be verified independently of the ops coordinator. Integrate the coordinator with the deletion gates and partial evidence before exposing the flag. Keep the command, prompt, report, documentation and required output regressions aligned when exposing it. Split only independently demonstrable outcomes. Do not create separate reading, formatting or bookkeeping tasks.

Every later work unit includes its fixtures, meaningful failures, formatting, comments and closest checks. Use [AGENTS.md](../../AGENTS.md) and [Ralph implementation rules](../ralph-implementation-rules.md) for task consolidation and implementation. Respect the permitted story scope, sharing the underlying behavior across all three stories.

## Validation strategy and traceability

| Requirements | Outcomes | Acceptance evidence |
| --- | --- | --- |
| FR-001–FR-003, FR-012 | SC-001, SC-006 | Local and service validation, preview, terminal approval or refusal, aliases, unattended modes, empty selection, capability and documentation checks |
| FR-004–FR-006 | SC-002, SC-003 | Immutable cross-definition scope, sparse and duplicate pages, late jobs across rounds, mixed new and previously attempted keys |
| FR-007–FR-009 | SC-003, SC-004, SC-007 | Concurrent completion, missing proof, cancellation timeout, fresh post-terminal search, independent drain, history conflict and explicit wait comparison |
| FR-010–FR-011 | SC-005, SC-007 | Detached conversion, audit parity, no invented submissions, separate streams, partial failure, redaction and exact exit classification |

Use the [isolated quickstart](quickstart.md) for targeted checks first. Shared completion safeguards, cross-package changes and worker coordination justify the race-enabled `make test` after implementation. Run `make docs-content` with the command and documentation changes. Never use live services for implementation validation. This planning pass requires only static artifact checks.

## Complexity Tracking

No constitutional violations require justification. The only new coordination is scoped to the opt-in workflow. The [research decisions](research.md) document why existing blocking cancellation, repeated planning and whole-batch replay cannot satisfy the clarified contract.
