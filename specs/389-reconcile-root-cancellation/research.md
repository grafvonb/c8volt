# Research for #389 — repeated root cancellation

[Specification](spec.md) · [Plan](plan.md) · [Data model](data-model.md)

## Decision 1: Identify the cancellation request that failed

**Decision**: Mark an eligible 404 or 409 at the root cancellation request boundary in the Camunda 8.9 and 8.10 process-instance adapters. Preserve the original typed error and its HTTP status. Apply this marker only when the request targets a root in the approved purge scope. Precheck, state-read, ancestry and later-stage failures do not receive it.

**Rationale**: Both adapters currently validate approved identity before the request. A failed cancellation response becomes `httpc.HttpStatusErr`, with typed status evidence, but the adapter returns an empty `CancelResponse`. Its error text can contain method, URL and response body. Status alone or `errors.Is(err, ErrNotFound/ErrConflict)` cannot prove that the *cancellation request* failed.

**Alternatives considered**: Infer provenance from the joined batch error, or reconcile every 404/409 in the purge. Both can misclassify unrelated lookup, listener or deletion failures. Parse error strings or raw response text. That loses typed classification and risks exposing HTTP details.

## Decision 2: Preserve each root's error without changing the general cancellation contract

**Decision**: Add a focused internal bulk cancellation result containing the ordered root key, existing `Reporter`, whether the root operation and cancellation POST actually started, and its own error. Share the existing scheduling/progress behavior with the ordinary `CancelProcessInstances` path rather than duplicate root submissions. Keep the existing function and public API signatures intact. In the purge-only path, candidate 404/409 request failures remain visible in their own result slot and do not trigger fail-fast before reconciliation; definitive failures retain fail-fast behavior. Missing or unstarted slots block the purge. Do not infer POST submission only from a synthetic precheck status.

**Rationale**: `toolx/pool.ExecuteSlice` preserves results by input index but joins worker errors separately. `domain.Reporter` has no error field; a failed HTTP request yields a zero response. The aggregate cannot safely establish an individual root's status. The approved scope requires one logical operation per root and no parent escalation.

**Alternatives considered**: Add an error field to generic `Reporter`, change `CancelProcessInstances`' return signature, or run cancellation twice after a batch error. These broaden unrelated callers or risk a second mutation. A concurrent callback map would complicate ordering and fail-fast behavior.

## Decision 3: Reconcile from a fresh exact-key observation

**Decision**: For each marked request failure, read that approved root by its exact key under the existing cancellation deadline. Treat a genuine `ErrNotFound` from that read as confirmed absence. For a present root, use `ValidatePurgeProcessInstanceObservation` to compare key, parent, process-definition key and tenant, and to require a recognized state. A terminal root is already stopped. A matching active root after 404 or 409 enters listener rounds as unresolved cancellation; an 8.9 retry can return 404 while cancellation listeners still hold an active root. A suspended or unknown root, an identity mismatch, and unreadable or incomplete reads block reconciliation. Preserve the individual request cause when it remains blocking; a later timeout keeps the established timeout classification while naming unresolved cancellation. Never turn a failed request into accepted submission.

**Rationale**: The same validator already protects approved family observations. The retry response can race a state transition, so only a new observation can determine whether it is safe to continue. Only an exact-key absence proves absence; an arbitrary 404 from another operation does not.

**Alternatives considered**: Accept 404/409 as success, use the earlier precheck, or broaden to suspended roots. None proves the approved root is stopped or that cancellation is progressing.

## Decision 4: Keep existing deletion gates and original deadline

**Decision**: Reuse the current `coordinatePurgeCancellationListeners` rounds after root reconciliation. Its member-state check, exhaustive approved-key `CANCELING` listener search and selected-definition drain remain ordered and mandatory. Retain an unresolved active 404 or 409 until all checks pass; on deadline, report a root cancellation hint and block deletion. Explicit `--no-wait` continues to affect only later deletion confirmation.

**Rationale**: The coordinator already handles late listeners, repeated empty searches, job reconciliation, and the shared ten-minute or earlier caller deadline. A 404 or 409 cannot authorize deletion or reset that deadline.

**Alternatives considered**: Start a second wait or search only the failed root. That can extend the operation or miss approved descendants. Treat an empty job search as completion. That misses delayed listeners.

## Decision 5: Record bounded per-root evidence in the existing result

**Decision**: Add an optional ordered `listeners.rootOutcomes` collection to the existing opt-in listener report, mirrored into the result's audit report and Markdown report. Each row identifies the approved root, whether the request was accepted, skipped, failed or never started, an optional HTTP status, the fresh observed state when available, and whether reconciliation is accepted, already stopped, unresolved or blocked. Keep raw per-root errors internal; expose only bounded reason codes and a compact aggregate human error. Omit the collection for ordinary purges and previews without root execution.

**Rationale**: Today's `PurgeListenerReport` only exposes aggregate phase/counts and job outcomes. Private `[]Reporter` roots cannot show operators or automation which root was accepted versus merely observed. Additive evidence satisfies the specification without changing existing `ops.all-process-definitions.v1` field meanings.

**Alternatives considered**: Rely on `listeners.blocker` and joined error text. They cannot attribute mixed roots and can leak transport details. Print each error at normal level. That violates configured logging and makes failures noisy.

## Decision 6: Validate in isolation

**Decision**: Use adjacent unit tests, generated-client mocks, test-owned HTTP servers and existing command execution fixtures with captured streams. Cover 8.9 cancellation 404, 8.10 cancellation 409, delayed listeners, mixed roots, active-root timeout, identity mismatch, unrelated failures, audit parity, logger routing, redaction and exit classification. Check the smallest affected packages first. If implementation changes the shared bulk runner or concurrent behavior, run the race-enabled repository test target after verifying it stays within the isolated testing boundary. Do not use a running Camunda environment for implementation validation.

**Rationale**: The issue is about a specific failure provenance and cross-layer output. Isolated scenarios can control each request and prove zero unauthorized mutation. The constitution requires validation proportional to the actual diff.

**Alternatives considered**: A live purge retry. It is not part of implementation validation and cannot reliably reproduce every race or unsafe-deletion condition.
