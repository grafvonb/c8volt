# Data model for #389 — root cancellation reconciliation

[Specification](spec.md) · [Plan](plan.md) · [Contract](contracts/purge-retry.md)

This feature adds invocation-local evidence to the [#387 approved scope](../387-purge-skip-listeners/data-model.md). It introduces no persistent store and does not change the frozen instance membership, definition selection or listener-job identity rules.

## Approved root identity

Each approved root is the root item in one validated `ProcessInstanceMutationFamily`. Preserve its `Key`, `ParentKey`, `ProcessDefinitionKey` and `TenantId` from the reviewed scope. The root key is unique within one purge invocation; related descendants remain in the approved key union. A fresh exact-key read is valid only when a present instance matches all four identity fields and has a recognized state. A genuine not-found result for that exact key is confirmed absence. An error from a different operation is not absence evidence.

## Per-root operation evidence

`RootCancellationResult` is the internal, invocation-local result for one approved root.

| Fact | Representation | Invariant |
| --- | --- | --- |
| `RootCancellationResult.rootKey`, `operationStarted`, `postAttempted` | Approved root key and operation/POST markers, ordered like the frozen roots | Every root has exactly one slot. An unstarted slot remains explicit after fail-fast or interruption. |
| `RootCancellationResult.reporter` | Existing `Reporter` facts plus an optional request status | Status describes this root only. A terminal precheck is not a POST acceptance, even if it returns a synthetic success status. |
| `RootCancellationResult.requestError` | Individual typed error, held internally | Preserve cause and request provenance separately from the aggregate. Never serialize raw transport text into new root fields. |
| `RootCancellationResult.requestProvenance` | Marker created only for an approved root's cancellation POST 404 or 409 | A precheck GET, ancestry lookup, listener request or deletion response cannot acquire this marker. |
| Root observation | Fresh exact-key state or confirmed absence | A present root must pass `ValidatePurgeProcessInstanceObservation`; unknown or mismatched facts cannot authorize continuation. |

The ordered detailed result belongs in `internal/services/processinstance` and is consumed by the internal ops coordinator. The existing generic `Reporter` and ordinary cancellation API remain compatible. Aggregate error construction for the purge uses only definitive, unreconciled root errors. An eligible request failure stays available for classification if reconciliation fails.

## Reported root outcome

Add an optional `PurgeListenerReport.RootOutcomes` slice of `PurgeRootOutcome` values in the version-neutral domain and corresponding public facade model. Clone it wherever the listener report is copied. The same ordered facts appear under `listeners.rootOutcomes` and `report.listeners.rootOutcomes`, and in the Markdown audit section.

| Field | Values | Meaning |
| --- | --- | --- |
| `PurgeRootOutcome.rootKey` | Canonical approved key | Identifies one frozen root; never a descendant or newly discovered instance. |
| `PurgeRootOutcome.request` | `accepted`, `skipped`, `failed`, `not_started` | Records whether the cancellation POST was accepted, bypassed by terminal/absent precheck, failed, or never attempted. |
| `PurgeRootOutcome.statusCode` | Optional integer | Status of an actual cancellation POST when available; do not use a precheck's synthetic 200 as request evidence. |
| `PurgeRootOutcome.observedState` | Optional `ACTIVE`, `SUSPENDED`, `COMPLETED`, `CANCELED`, `TERMINATED`, `ABSENT` | Most recent valid exact-key observation. Omit when no valid state was established. |
| `PurgeRootOutcome.resolution` | `accepted`, `already_stopped`, `unresolved`, `blocked` | The current purge interpretation of this root, distinct from the POST result. |
| `PurgeRootOutcome.reason` | Optional bounded reason code | Identifies a blocker without serializing an HTTP method, URL, body or error chain. |

Rows are ordered by approved root order, remain present on partial failure, and are omitted before root execution. They do not change existing listener counts: `attemptedCount` and `acceptedCount` still count listener-job completions, not root cancellations.

## State transitions

| Request and fresh observation | Root resolution | Next action |
| --- | --- | --- |
| Accepted cancellation request | `accepted` | Run existing family and listener checks; acceptance alone never permits deletion. |
| Terminal or absent precheck, no POST | `already_stopped` | Run existing checks. |
| Marked POST 404 or 409, exact-key absence or matching terminal state | `already_stopped` with `request=failed` | Run existing checks without claiming repeated-request acceptance. |
| Marked POST 404 or 409, matching active state | `unresolved` | Run scoped listener rounds within the same deadline. A later valid terminal/absent observation can change resolution to `already_stopped`. |
| Marked POST 404, matching active state | `blocked` | Stop before listener handling based on this root and before deletion. |
| Marked POST 404/409, suspended, unknown, mismatched or unreadable state | `blocked` | Stop before deletion; preserve the individual failure and observation cause. |
| Unmarked failure, any state | `blocked` | Keep existing failure behavior; do not reconcile. |
| No operation because of fail-fast or interruption | `blocked` with `request=not_started` | Never infer a submission or successful cancellation. |

An active 404 or 409 remains unresolved while the root is active. If the shared deadline expires, the listener phase is blocked with `root_cancellation` and a bounded hint naming the unresolved approved root or a count. A different definitive blocker retains its own stage and original error class. An unresolved row cannot be converted to `accepted` without an accepted POST.

## Deletion gate

The root outcomes are evidence, not permission to delete. Only the existing ordered checks authorize history deletion: every approved instance stopped, a subsequent exhaustive approved-key `CANCELING` listener search with no pending or unresolved job, and zero unfinished instances across every selected definition. The root outcome, a 404/409 status, a single empty search, or explicit `--no-wait` cannot bypass a check. Retain the approved family and listener outcome records if any later gate fails.
