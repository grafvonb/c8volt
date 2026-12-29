# Research for #387 — cancellation listeners during purge

[Specification](spec.md) · [Plan](plan.md) · [Issue #387](https://github.com/grafvonb/c8volt/issues/387)

The decisions below use the clarified behavior and repository source on `387-purge-skip-listeners`. They resolve the planning questions by inspection. Real engine timing, indexing delays and worker races remain unverified.

## 1. Where can cancellation make progress?

**Decision** — Keep the new orchestration in `internal/services/ops`, entered only for a valid opt-in. Submit cancellation once per distinct approved root through `processinstance.CancelProcessInstances`. Apply implicit `NoWait` to that call only. Start listener handling as soon as root submissions have succeeded. Leave the existing command and service methods in place.

**Rationale** — `internal/services/processinstance/v89/service.go` and `v810/service.go` normally wait for the family inside `CancelProcessInstance`. A listener needed by that wait would never get a chance to run if handling started at the later definition drain. Camunda cascades the root request. `c8volt/client.go` already injects `job.NewWithProcessScope` into `ops.NewWithAnalysisDependencies`. The ops service can call all three resource areas without a dependency cycle.

**Alternatives considered** — A post-cancellation job sweep arrives too late. Global `--no-wait` also weakens reconciliation and deletion confirmation. A worker alongside a blocking cancel would introduce competing deadlines, error ordering and shutdown concerns. Importing the job service from process definitions would reverse the dependency in `internal/services/job/process_scope.go`.

## 2. What exactly did the operator approve?

**Decision** — Keep definition discovery and existing force-impact planning. For opt-in, require authoritative evidence before approval. Retain the full graph from the same expansion as the preview. Carry a detached, in-memory approval through the existing interactive two-call path. Validate and consume it without a second selection. Unattended execution builds the same plan once.

**Rationale** — `cmd/ops_purge_all_processdefinitions.go` currently forwards definition keys and status. `internal/services/ops/all_process_definitions_purge.go` rebuilds the plan and `processdefinition.DeleteProcessDefinitions` plans again. A new child or changed root could otherwise acquire authorization. `internal/services/processinstance/dryrun.go` already has both the expansion and descendant results. `selected_cancel.go` and `internal/services/ops/cleanup_plan.go` show how to preserve ordered members and parent evidence. Treat partial ancestry, unverified membership or a positive unfinished count with no usable scope as blockers.

For filtered discovery, reuse the validated page traversal in `internal/services/processdefinition/search.go`. Preserve the purge's original filter (including `IsLatestVersion`), page order, limit, duplicate accounting and progress through its page visitor. Use raw validated page order before final sorting. Keep the existing single-key lookup. The current purge helper can interpret an empty intermediate page or an unknown continuation as complete, and its frozen-key helper can manufacture completion. Neither is sufficient evidence for bypass. An intentional definition limit bounds definitions only.

**Alternatives considered** — Definition IDs miss related instances from other definitions and can include unrelated work. Repeating selectors after consent can change intent. A stored approval file creates replay and expiry concerns. A private snapshot needs no new external format.

## 3. How can each round find new work without resubmitting old jobs?

**Decision** — Use `jobAPI.PrepareJobCompletionBatch` in search mode with approved instance keys, task-listener kind, cancellation event and no job cap. Keep all observations for deciding whether the scope is clear. Execute only the previously unattempted eligible subset through `ExecuteJobCompletionBatch`. Keep a single ordered record per canonical job key for the invocation.

**Rationale** — `internal/services/job/completion/prepare.go` covers native process scope, sparse pages, raw advancement, contradictory totals, duplicates and exhaustion. `internal/domain/job_completion_scope.go` binds preparation evidence to exact candidates, selection and pagination. Editing the batch in place breaks that proof. A small helper inside `job/completion` can validate the original batch with the existing validation routines, derive an order-preserving subset from matching candidates and their original owner facts, rebuild first-seen tenant IDs and attach new immutable evidence. It must reject incomplete, edited or differently scoped inputs even when the derived set is empty. The normal executor validates again and rechecks every candidate.

**Alternatives considered** — Replaying whole batches could submit an accepted job twice. A job-key-only second selection drops scope checks. Searching only `CREATED` misses other eligible job states. A zero-size execution subset can still conceal an accepted job visible as pending.

## 4. What evidence resolves a race or permits deletion?

**Decision** — Preserve the original submission status alongside later observations. Use existing one-shot submission and reconciliation, including races on recheck, conflicts and uncertain responses. Treat an unresolved targeted job as a blocker. An accepted request stays recorded as accepted. Require evidence of completion for a targeted job that disappears, using a bounded same-key observation when the full search cannot resolve it. Never replay that key or infer who ran its handler.

**Rationale** — `internal/services/job/completion/execute.go` separates acceptance, observation and failure. `reconcile.go` treats absence as inconclusive and limits reads under `NoWait`. The adapters in `internal/services/job/v89/completion.go` and `v810/completion.go` already perform one intentional attempt. A later positive observation can settle a worker race while preserving an earlier rejection or uncertainty. An unrelated historical terminal job needs no submission.

**Alternatives considered** — Counting every search hit as pending would block forever on history. Treating an empty search, a missing key, or an accepted request as proof could release deletion prematurely. A second bulk update would lose the initial submission evidence.

## 5. How long should the purge wait?

**Decision** — Use one cancellation-phase context bounded by the earlier of the caller deadline and `poller.DefaultCompletionTimeout` (ten minutes). Begin at root submission. Check the family, then exhaust a fresh listener search, then check selected definitions when the family and listener conditions hold. Repeat with bounded backoff and cancellation while progress is possible. On success leave this context and use the original caller context for deletion.

**Rationale** — `toolx/poller/poller.go` supplies pacing, but its local elapsed-time check alone cannot interrupt work inside a poll. A context deadline bounds reads, rate limiting, execution and reconciliation too. Use one-shot state observations under `toolx/pool` and the terminal semantics in `internal/domain/state.go` and `processinstance/waiter/waiter.go`. Expose a narrow one-pass wrapper around `unfinishedProcessInstanceCountForCurrentProcessDefinitions` in `internal/services/processdefinition/delete.go`. Its current enclosing wait owns a separate budget. Counts on selected definitions cannot establish that an approved member under another definition has stopped.

**Alternatives considered** — Fixed sleeps, consecutive empty results, serial waits on individual instances or restarting the timeout on each round fail the delayed-listener or bounded-wait cases. No new timeout flag is needed.

## 6. How can existing deletion safeguards be retained?

**Decision** — Use exact child-first instance history deletion on the verified frozen family graph, then `processdefinition.DeleteProcessDefinitionResources` on the original definition items. Reuse the validated frozen deletion implementation in `internal/services/processinstance/selected_delete.go` with a narrow opt-in path to skip confirmed-absent nodes without losing graph order. Clear force escalation for exact operations. Carry only the operator's deletion wait choice into deletion.

**Rationale** — The recursive instance path rediscovers descendants and a forced conflict can trigger another cancellation. The frozen executor validates the graph and preserves partial per-family results. Exact keys already have approval. The existing definition helper preserves first-request compatibility checks, worker policy, resource history handling and removal confirmation. The resource adapters enforce the 8.9 batch requirement and the 8.10 deferred-history case without a returned batch.

**Alternatives considered** — Calling the general forced delete again after the checks can expand scope and repeat cancellation. Copying version logic into ops would split the source of truth. No new client endpoint or public deletion option is necessary.

## 7. How do operators audit a partial purge?

**Decision** — Add optional typed listener evidence to the existing result and report, including separate history-start evidence. Keep `ops.all-process-definitions.v1`, stable field meanings, logger routing and the current JSON envelope. Preserve omission for non-opt-in runs. Report only actual definition submissions.

**Rationale** — `internal/services/ops/all_process_definitions_purge.go` currently copies candidate keys into the deletion result even if cleanup failed. Opt-in blockers need an early failure path carrying listener outcomes without apparent definition submissions. `cmd/ops_report_purge_all_processdefinitions.go` serializes JSON directly but builds Markdown explicitly. `cmd/ops_purge_all_processdefinitions_test.go` checks the established successful envelope and `deleted` workflow outcome with `deletion.status=submitted` under explicit no-wait. The status and confirmation fields convey the assurance level.

**Alternatives considered** — A second report, progress-only evidence or a new envelope would split the audit trail or break consumers. Raw backend error strings in human summaries would bypass the bounded diagnostics contract.

All design questions above are resolved for planning. The [quickstart](quickstart.md) defines isolated tests for the remaining runtime risks.
