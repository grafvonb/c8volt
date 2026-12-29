# Feature Specification: Reconcile repeated root cancellation during purge

**Feature Branch**: `389-reconcile-root-cancellation`

**Created**: 2026-12-25

**Status**: Draft

**Input**: [GitHub issue #389 — Reconcile repeated root cancellation during skip-listeners purge](https://github.com/grafvonb/c8volt/issues/389)

A forced purge may have already requested cascading cancellation when it encounters blocking task listeners. On a later `--force --skip-listeners` retry, a repeated root cancellation can return 404 on Camunda 8.9 or 409 on Camunda 8.10. The operator needs the purge to reconcile each root against its current identity and state, handle eligible listeners when safe, and retain the existing checks before deletion.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Finish a safe purge retry (Priority: P1)

As an operator, I want a purge retry to recognize roots whose cancellation is already underway or finished, so that I can clear blocking cancellation listeners without starting over manually.

**Why this priority**: The reported retry stops before listener discovery, leaving the approved scope blocked even though cancellation may already be in progress.

**Independent Test**: Retry the same approved, frozen scope after a prior root cancellation. Vary the repeated cancellation response and current root state, then observe listener handling and deletion eligibility.

**Acceptance Scenarios**:

1. **Given** a root in the approved scope has already stopped or is confirmed absent, **When** its repeated cancellation returns 404 or 409 and a fresh exact-key observation confirms that outcome, **Then** the purge may continue the scoped listener and pre-deletion checks without claiming that the repeated request was accepted.
2. **Given** an approved root is still active, **When** its repeated cancellation returns 404 or 409 and a fresh observation confirms the same root identity, **Then** the purge searches for eligible cancellation listeners in the approved scope while treating cancellation as unresolved.
3. **Given** an active root is waiting for a cancellation listener that appears after the first complete search, **When** a later scoped search finds that listener, **Then** the purge can handle it and continue checking until the approved instances stop.
4. **Given** multiple approved roots with different cancellation outcomes, **When** one has already stopped and another remains active after a 409, **Then** the purge tracks each root separately and does not infer either root's status from a combined outcome.

---

### User Story 2 - Prevent deletion on unresolved cancellation (Priority: P1)

As an operator or automation author, I want a retry to stop with a useful reason when cancellation is still unresolved, so that history and definitions remain available for investigation.

**Why this priority**: A 404 or 409 alone does not prove that the approved instance family has stopped. A misleading success could erase evidence or affect unrelated work.

**Independent Test**: Exercise an active root that never stops, identity changes, unrelated failures, and incomplete observations. Compare the reported blocker with listener attempts and deletion requests.

**Acceptance Scenarios**:

1. **Given** a matching active root receives a 409 but never stops, **When** the existing purge deadline expires, **Then** the purge fails with a concise hint that root cancellation remains unresolved and submits no history or definition deletion.
2. **Given** a repeated cancellation returns 404 and the same approved root is still active, **When** the purge rechecks it, **Then** the purge may handle scoped cancellation listeners while treating cancellation as unresolved; it does not treat the 404 as acceptance.
3. **Given** a present root's observed identity differs from the approved root, or its state cannot be established, **When** the purge tries to reconcile a 404 or 409, **Then** it stops before listener work based on that root and before deletion.
4. **Given** a 404 or 409 comes from a step other than the root cancellation request, or a root cancellation fails for another reason, **When** the purge processes the failure, **Then** it retains the existing failure behavior and does not use this reconciliation rule.
5. **Given** some listeners have already been handled but a later check fails, **When** the purge reports failure, **Then** it retains the known partial outcomes, identifies the remaining blocker and does not claim deletion began.

### Edge Cases

- A root can become absent or terminal between cancellation submission and the fresh observation. An exact-key absence or an identity-matched terminal root may permit progress.
- A 404 or 409 may coexist with a matching active root and no listeners in the first search. An empty search while any approved instance is unfinished is not proof of completion; later listeners can appear.
- A 404 with a matching active root remains unresolved until the approved instance family stops; neither response proves cancellation acceptance.
- A mixed batch can contain accepted requests, reconciled roots and ordinary failures. One root's outcome must not overwrite or justify another's.
- An unreadable, incomplete or identity-mismatched state observation cannot establish an absent, terminal or active root for reconciliation.
- Listener searches and completions must stay within the frozen approved instance keys, including when a root's cancellation status remains unresolved.
- An interruption or deadline expiry before all required checks complete blocks deletion, including when the operator explicitly selected `--no-wait`.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: During `ops purge all-process-definitions --force --skip-listeners`, the purge MUST retain the response and error for each approved root cancellation separately. A combined error MUST NOT determine the status of an individual root.
- **FR-002**: The purge MUST apply this reconciliation only to a 404 or 409 returned by the cancellation request for that root. Other steps and all other cancellation failures MUST keep their existing failure behavior.
- **FR-003**: After an eligible 404 or 409, the purge MUST obtain a fresh observation of that exact approved root key. A present root MUST match the approved identity before its state can determine whether to continue; an exact-key absence may be treated as confirmed absence. An unreadable, incomplete or mismatched observation MUST block reconciliation.
- **FR-004**: A confirmed absent or terminal approved root MAY proceed to the existing scoped listener and pre-deletion checks after either eligible response. The purge MUST distinguish this observed outcome from acceptance of the repeated cancellation request.
- **FR-005**: A matching active approved root following an eligible 404 or 409 MAY enter scoped cancellation-listener handling as unresolved cancellation. The purge MUST NOT report either response as accepted cancellation or infer success from listener handling alone. An unresolved root MUST block deletion at the existing deadline.
- **FR-006**: Listener discovery and completion after reconciliation MUST use only the approved frozen instance keys and the existing eligibility, identity, state and single-submission safeguards. An empty listener search while an approved instance is unfinished MUST NOT end the wait.
- **FR-007**: Before any history or definition deletion, including with explicit `--no-wait`, the purge MUST confirm that every approved instance has stopped, a complete scoped search after that point finds no pending `CANCELING` task listeners, and the selected definitions have drained. A reconciled root response alone satisfies none of these conditions.
- **FR-008**: If an active root remains unresolved at the existing deadline, or any required observation or check fails, the purge MUST stop before deletion and report a compact, actionable blocker that identifies unresolved cancellation where applicable. It MUST preserve known partial outcomes and the existing failure classification and exit behavior.
- **FR-009**: Human diagnostics MUST follow the configured logging behavior, keep raw transport details out of normal and verbose output, and avoid duplicate failure emission. Existing JSON, quiet and audit results MUST distinguish known work from unresolved cancellation without claiming unverified acceptance or deletion.
- **FR-010**: The behavior MUST remain limited to the skip-listeners process-definition purge retry. Ordinary purge behavior, unrelated commands, approved scope selection and the operator's explicit `--no-wait` choice MUST remain as previously documented.

### Key Entities

- **Approved cancellation scope**: The frozen set of root and descendant instance identities authorized for this purge. It bounds all listener work and family checks.
- **Root cancellation outcome**: The response and error for one approved root's cancellation request, distinct from all other roots and from a later state observation.
- **Root observation**: A fresh identity-checked view of an approved root as active, terminal, absent or unresolved. It determines whether reconciliation can continue.
- **Purge readiness**: The combined proof that approved instances have stopped, no pending scoped cancellation listeners remain and selected definitions have drained before deletion.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In retry scenarios with an approved root confirmed absent or terminal after a cancellation 404 or 409, the purge reaches the existing listener and readiness checks in the same invocation, without a second operator action.
- **SC-002**: A matching active root with a cancellation 404 or 409 can reach a listener that appears after at least one complete empty search. The purge submits zero listener completions outside the approved instance keys.
- **SC-003**: In mixed-root scenarios, 100% of root cancellation outcomes remain individually attributable; no root is reported accepted solely because another root succeeded or an aggregate result was favorable.
- **SC-004**: Across active-root timeout, identity mismatch, unreadable observation and unrelated-failure scenarios, zero history and definition deletion requests occur. The operator receives one actionable failure reason for the blocker.
- **SC-005**: In every successful retry, deletion begins only after all three readiness conditions hold; an empty search before the approved family stops never qualifies. A root that never stops fails within the existing purge deadline.
- **SC-006**: For successful and failed retries, human, machine-readable and requested audit outcomes agree on whether cancellation was accepted, merely observed or unresolved, and on whether deletion began.

## Assumptions

- This feature extends the behavior specified in [issue #387](https://github.com/grafvonb/c8volt/issues/387): listener bypass requires explicit `--force --skip-listeners`, applies to a frozen approved scope and retains its existing shared deadline and pre-deletion checks.
- A terminal root follows the existing purge definition of stopped: canceled, terminated or completed. Confirmed absence also counts under the existing cancellation rules. An active or unknown root is unfinished.
- The existing process-definition purge support boundary applies: Camunda 8.9 and 8.10 are covered. No new flag, timeout, scope expansion or operator approval flow is introduced.
- The retry may follow a prior invocation whose cancellation was submitted. Reconciliation cannot prove that the prior request was accepted solely from the retry's 404 or 409.
