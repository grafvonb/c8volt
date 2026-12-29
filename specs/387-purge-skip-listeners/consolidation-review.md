# Task consolidation review for issue #387

[Tasks](tasks.md) · [Plan](plan.md) · [Specification](spec.md) · [Validation](quickstart.md)

Reviewed 10 unchecked tasks and retained six unchecked work units. No completed checkboxes, partial progress file or external feature references to the original IDs were present.

## Mapping and ownership

| Draft | Final | Outcome and evidence |
| --- | --- | --- |
| T001 + T002 | T001 | Deliver the first safe preview with its typed approval, public conversion and rejection paths. [The facade](../../c8volt/ops/client.go) already returns the mapped result on error. [The existing expansion](../../internal/services/processinstance/dryrun.go) already returns descendant observations. Copy and tamper tests can use the actual plan from the same traversal, avoiding a temporary approval format and a separate handoff. |
| T003 | T002 | Derive the listener subset under immutable selection evidence. Preserve invalid, empty, stale and mixed-batch cases, exact rechecks, ownership and payload tests. |
| T004 | T003 | Coordinate roots, bounded rounds and the final drain. Retain tests for controlled time, fail-fast, repeated observations, interruption and partial outcomes. Verify a failed check blocks deletion. |
| T005 + T006 | T004 | Connect the successful checks directly to child-first history and selected definition deletion. [Frozen deletion](../../internal/services/processinstance/selected_delete.go) already validates the graph and orders children. [Definition deletion](../../internal/services/processdefinition/delete.go) accepts prepared items. Use one trace to verify absence handling, conflict behavior, wait policy, started operations and partial results through the facade. |
| T007 + T008 | T005 | Deliver the flag, warning, review handoff, output and documentation together. [Command wiring](../../cmd/ops_purge_all_processdefinitions.go) already owns the confirmation and report paths. Use shared fixtures to verify preview and audit formatting as well as real terminal consent, logger routing, one envelope, help and generated docs. |
| T009 + T010 | T006 | Verify and preserve partial work with a single versioned request log. [The existing terminal and HTTP fixtures](../../cmd/ops_purge_all_processdefinitions_unfinished_test.go) already record ordered events and inspect logger records. Pair wait modes on the same fixtures used for audit parity, report failures and exit checks. Include the cross-package race check here. |

Setup uses the existing module. Shared contract work belongs with T001. The final validation instructions belong to T006. This removes separate setup and polish handoffs before Ralph selects an iteration. All checks remain part of their owning change.

## Retained boundaries after the second review

**T002 and T003 were the strongest remaining merge candidate.** The combined outcome would submit root cancellation, derive a safe subset in each round, complete successive jobs, reconcile outstanding keys and decide when deletion can start. It would share the approved keys and stale-job fixture. [MatchesBatch](../../internal/domain/job_completion_scope.go) binds the exact candidates, selection and page evidence. [Execution validation](../../internal/services/job/completion/execution_plan.go) checks owner facts and tenant order. The new derivation must prove both the original and narrowed batches, including malformed and empty cases through both supported adapters. Independently, [Execute](../../internal/services/job/completion/execute.go) can return acceptance with observation skipped, and [reconcile](../../internal/services/job/completion/reconcile.go) limits reads under no-wait. T003 must add cross-round observations, staged options and a single deadline with interrupted, late, lost-response and failed-drain traces. Covering every malformed batch alongside the timing and failure cases across services would exceed one practical iteration.

**T001 and T002** could share sample owner keys. T001 must bind a reviewed selector to a graph from [paged selection](../../internal/services/processdefinition/search.go) and [force impact](../../internal/services/processdefinition/delete.go). It must prove copying, sparse and limited discovery, conflicting families and changed approval across the public boundary. Adding the batch derivation and adversarial execution tests above would put two new authorization decisions and their full validation into one iteration. They share no mutable implementation or fixture setup. Both can run first.

**T003 and T004** could share a single successful cascade fixture. T003 needs deterministic time, late work, missing proof, cancellation and repeated observation under one deadline. Adding exact history would also require absent intermediate nodes, partial families, conflicts and distinguishing actual dispatch from accepted or unstarted work. [The current purge](../../internal/services/ops/all_process_definitions_purge.go) copies all candidate keys, while [the resource executor](../../internal/services/processdefinition/delete.go) can stop after its first call. Testing that change through both confirmation modes and facade error conversion together with every cancellation failure is too large for one iteration. T004 reuses the successful trace and tests the transition.

**T004 to T005 and T005 to T006** follow the [one-story rule](../ralph-implementation-rules.md) and [repository planning rules](../../AGENTS.md#task-planning-for-ralph). The service workflow, consent and partial-failure accountability are separate P1 stories. T005 retains immediate failure, report, stream and terminal checks. T006 extends [the failure renderer](../../cmd/cmd_views_ops_purge_all_processdefinitions.go) for compound failures and tests actual file writes and classified exits.

**Nonadjacent work** — Combining approval in T001 with execution in T004 would either depend on T003 before its own input exists or require absorbing both batch proof and all round logic. Moving paired wait traces into T004 would require the CLI wiring in T005 and duplicate the file-failure server. No further merger removes a handoff without those costs.

## Final checks

The dependency order is T001 and T002 together, then T003 → T004 → T005 → T006. The first pair can also run serially. The [coverage table](tasks.md#acceptance-coverage) assigns all 12 requirements and seven success criteria. The six task descriptions retain citations to all 76 constrained fields in the [data model](data-model.md). Implementation and runtime validation remain pending.
