# Feature Specification: Skip cancellation listeners during process definition purge

**Feature Branch**: `387-purge-skip-listeners`

**Created**: 2026-12-16

**Status**: Draft

**Input**: [GitHub issue #387 — Add --skip-listeners to process definition purge](https://github.com/grafvonb/c8volt/issues/387)

When a user task is canceled, a listener may need to run business logic before the process instance can finish. If its worker is unavailable, the instance can stay `ACTIVE` and block a forced purge. An operator who accepts the loss of that logic needs a way to complete just the blocking listener jobs during the purge.

```sh
c8volt ops purge all-process-definitions -b C89_SimpleUserTask --force --skip-listeners --dry-run
```

## Clarifications

### Session 2026-12-16

- Q: How should `--skip-listeners` start cascading cancellation without getting stuck waiting for listeners? → A: Apply `--no-wait` implicitly to root cancellation. Once cancellation is accepted, handle listeners while the cascade is pending.
- Q: What must the purge verify before deleting history if a cancellation listener can appear late? → A: Keep checking the approved family and completing eligible listeners until all affected instances have stopped and no pending `CANCELING` task listener remains. An empty search while an instance is active is temporary. Keep the existing definition drain check.
- Q: Should `--skip-listeners` change deletion confirmation after the safety checks pass? → A: No. Keep the existing deletion confirmation unless the operator explicitly supplies `--no-wait`. The implicit setting applies only to starting cancellation.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Unblock cancellation within the approved scope (Priority: P1)

As an operator, I want one purge to handle cancellation listeners across the affected process trees so I can finish cleanup without manually searching for jobs or disturbing unrelated work.

**Why this priority**: A blocked listener can belong to a different process definition from the one selected for deletion. Completing the wrong job can bypass business logic elsewhere.

**Independent Test**: Simulate an unavailable worker, two related instances and an unrelated family. Compare the approved instance keys with all completion attempts and the definitions ultimately deleted.

**Acceptance Scenarios**:

1. **Given** a selected definition used by a child whose root belongs to another definition, **When** I approve a purge with `--force --skip-listeners`, **Then** the purge completes the blocking cancellation listeners on both instances, waits until no unfinished instances remain, removes history and deletes only the selected definition.
2. **Given** a cancellation listener outside the approved tree, a different listener event on the child and an ordinary job on the root, **When** the purge handles listeners, **Then** it submits no completion for any of these three jobs.
3. **Given** cancellation leaves an instance `ACTIVE` and the first search finds no jobs, **When** one listener appears later and a second appears only after the first completes, **Then** the same purge handles both in turn without repeating either submission or requiring another approval.
4. **Given** a worker completes a selected job before submission or while the purge attempts completion, **When** completion is verified, **Then** the purge records the observed outcome, avoids a duplicate submission and continues checking for unfinished instances.
5. **Given** a child listener blocks cascading cancellation, **When** I use `--force --skip-listeners` without typing `--no-wait`, **Then** the purge requests cancellation at the root and looks for the child listener while the cascade is pending. It sends no separate cancellation to the child.
6. **Given** the selected definitions report zero unfinished instances but an approved instance under another definition is still `ACTIVE`, **When** several searches find no jobs before a cancellation listener appears, **Then** the purge keeps checking, handles the listener and waits for that instance to stop. Unrelated instances of the other definition do not delay deletion.

---

### User Story 2 - Review and authorize the bypass (Priority: P1)

As the person responsible for cleanup, I want to see which instances are affected and what business logic could be lost before I consent.

**Why this priority**: Permission to cancel processes alone gives no assurance that skipping listener actions is acceptable.

**Independent Test**: Compare help, preview, interactive approval, refusal and unattended runs against the same isolated scope. Record prompts and every requested change.

**Acceptance Scenarios**:

1. **Given** `--skip-listeners` without `--force`, **When** I request execution or preview, **Then** the command rejects the combination as invalid input, names the missing flag and makes no changes.
2. **Given** an existing purge command without the new opt-in, **When** I use `--force`, `--auto-confirm`, `--automation` or any supported combination, **Then** the purge retains its usual behavior and submits no listener completions.
3. **Given** cancellation has yet to create its jobs, **When** I run the example above, **Then** the preview shows the selected definitions and affected families, warns that completing listeners skips their handlers, explains why future jobs cannot yet be listed and makes no changes or confirmation requests.
4. **Given** a nonempty interactive purge with both flags, **When** the existing confirmation appears, **Then** it describes the impact and bypass before I answer. Declining or failing to confirm leaves all instances, jobs, history and definitions unchanged.
5. **Given** an unattended purge with both flags, **When** automatic confirmation applies, **Then** it uses the same scope and safety checks without prompting.
6. **Given** the command help, README, purge guide and generated reference, **When** I look up the bypass, **Then** each explains which jobs qualify, which handlers are skipped, why a preview may be incomplete and why deletion still waits for cancellation. Each shows both flags in a scoped dry-run.

---

### User Story 3 - Protect history and account for partial work (Priority: P1)

As an operator or automation author, I want to know what changed and why cleanup stopped so I can investigate a blocked purge without guessing whether deletion began.

**Why this priority**: Listener completions may already have taken effect when a later step fails. Operators need the remaining history and a trustworthy record of those changes.

**Independent Test**: Simulate incomplete discovery, a completion with an unknown outcome and a drain timeout, including after an earlier success. Compare recorded operations with the command result and both audit formats.

**Acceptance Scenarios**:

1. **Given** an incomplete cancellation plan or a failed later page of job discovery, **When** the purge cannot establish the full scope for that step, **Then** it reports failure, acts on no partial selection from that step and submits no history or definition deletion.
2. **Given** one successful submission and another listener whose outcome cannot be resolved, **When** the purge stops, **Then** the result identifies the blocker, retains the earlier outcome and reports that deletion did not start. The requested audit report accounts for both jobs.
3. **Given** cancellation was accepted, **When** the deadline expires with an unfinished approved instance, a pending cancellation listener or unfinished work in a selected definition, **Then** the purge reports the remaining blocker and submits neither history nor definition deletion, including with `--no-wait`.
4. **Given** all pre-deletion checks pass, **When** I use `--force --skip-listeners` without explicit `--no-wait`, **Then** the purge waits for the usual deletion confirmations. Repeating the scenario with explicit `--no-wait` performs the same safety checks, then reports accepted deletion without claiming confirmed removal.
5. **Given** equivalent successful or blocked runs, **When** I compare human output, the JSON result and a requested Markdown or JSON report, **Then** they agree on the outcome and work performed. The report distinguishes the purge's attempts from completion observed during a worker race.
6. **Given** a preview or a failure after partial work, **When** I select quiet mode, **Then** informational summaries disappear and failures remain visible. With JSON requested, standard output contains exactly one result including the preview or partial outcomes, with no prompts or diagnostics mixed in.

### Edge Cases

- A completed search with no matching definitions keeps the existing successful empty result, without a prompt or mutation. Selected definitions with no instances to cancel follow ordinary deletion without a listener search.
- A definition limit of one can still include many affected instances and jobs. Overlapping trees, repeated pages and stale results must never cause a second submission for the same job.
- An empty intermediate page with more results must not hide later matches. Even several complete searches with no matches require another check while an affected instance remains unfinished. A fixed delay cannot establish that cancellation finished.
- An accepted completion can remain visible as pending. Do not resubmit it or start deletion. Check again within the same deadline. Historical jobs already verified as completed do not count as pending.
- A newly visible job on an approved instance can qualify. A new instance of the same definition outside the approved set cannot. If it prevents drain, the purge must stop safely.
- If a selected job changes owner, loses eligibility or disappears without evidence of completion, the purge must neither complete a substitute nor assume success.
- A canceled wait, an unreadable drain result or missing permission to inspect or complete required jobs leaves deletion blocked. Previews and declined confirmations have zero attempts. An interruption after submission preserves every known attempt and any uncertainty about its outcome.
- The existing aliases follow the same opt-in rules. Other purge targets, direct deletion and standalone job completion gain no new flag or implicit listener behavior.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: `ops purge all-process-definitions` and its existing aliases MUST accept `--skip-listeners`, disabled by default. Enabling it MUST require `--force` even for dry-run. Validate this before confirmation or mutation. Force and unattended confirmation MUST never imply consent to skip handlers.
- **FR-002**: With the opt-in, dry-run MUST describe the selected definitions, affected roots and descendants, the skipped handler logic and the possibility of jobs appearing only after cancellation starts. It MUST remain prompt-free and submit no cancellations, completions or deletions.
- **FR-003**: When `--skip-listeners` is enabled, interactive confirmation MUST explain the bypass alongside the affected scope before any mutation. Existing refusal, automatic confirmation, automation and empty-selection behavior MUST remain intact.
- **FR-004**: The purge MUST use the existing cancellation plan as the boundary for listener work. Only unique approved root and descendant instance keys qualify, including those under other definitions. Definition selection, limits, tenant restrictions and permissions MUST remain in effect. An empty or incomplete scope MUST never authorize an unrestricted search or completion.
- **FR-005**: With `--skip-listeners`, the purge MUST implicitly use `--no-wait` for root cancellation. Camunda cascades cancellation to descendants. After acceptance, the purge MUST handle listeners while cancellation is pending, without first waiting for the family to finish. The existing scoped job selection and completion safeguards apply. A job MUST belong to an approved instance, have kind `TASK_LISTENER` and have event `CANCELING`. Recheck the job's identity, owner, eligibility and state before submission. The event describes the listener and can occur while its owner is `ACTIVE`.
- **FR-006**: After cancellation is accepted, the purge MUST repeatedly check the approved instances, discover pending `CANCELING` task listeners and complete eligible jobs. Finish each search across all pages before submitting any completion from that search. Keep checking for late or successive listeners even after an empty search if any affected instance is unfinished. All rounds MUST share one deadline and the same approved instance keys. Submit at most once per job per purge.
- **FR-007**: On a concurrent completion or uncertain response, the purge MUST use existing job reconciliation rules. Verified completion satisfies the job without implying who completed it. A missing job or lost response alone MUST NOT establish completion or authorize replay.
- **FR-008**: When `--skip-listeners` is handling a nonempty cancellation scope, the purge MUST verify all three conditions before deleting any history or definition, even with explicit `--no-wait`.
  1. Every approved root and descendant, including those under other definitions, is `CANCELED`, `TERMINATED`, `COMPLETED` or confirmed absent under existing cancellation rules. An active, suspended or unknown state blocks deletion.
  2. A complete search of those instance keys after the family has stopped finds no pending `CANCELING` task listeners. Earlier empty searches and accepted completion requests alone cannot satisfy this check.
  3. The existing drain check confirms zero unfinished instances across all selected definitions.

  Delete history before definitions. The purge MUST preserve existing confirmation of any returned history-deletion batch and definition removal unless the operator explicitly supplies `--no-wait`. Only that explicit choice permits reporting accepted deletion without waiting for confirmation.

- **FR-009**: Incomplete required discovery, failed cancellation, an unresolved listener, failed drain verification, interruption or expiry during cancellation MUST stop the purge before deletion. Report the blocker, partial outcomes and whether deletion started, preserving the existing failure classification and exit behavior.
- **FR-010**: The existing Markdown and JSON purge audit reports MUST identify the opt-in and record each attempted job key, owning instance key, submission outcome and any observed completion, including on failure. Distinguish an observed completion without submission from an accepted, rejected or uncertain attempt. Preserve existing report-file protections and deletion evidence. The report MUST reflect the operator's explicit `--no-wait` choice independently of how cancellation started.
- **FR-011**: Human summaries and errors MUST use the configured log. Group repeated failures into one compact error with counts and a reason. Keep individual job details in verbose output or reports and raw transport details out of normal and verbose messages. Prompts MUST remain plain text on configured standard error. JSON MUST retain exactly one result envelope on standard output, including preview or partial failure evidence. Quiet mode MUST suppress informational summaries while preserving errors and requested machine results.
- **FR-012**: Command help, the README, purge guidance and generated CLI documentation MUST explain the required flags, eligible jobs, handler bypass, preview limitations and mandatory pre-deletion checks, with a scoped dry-run example. Explain that only explicit `--no-wait` skips deletion confirmation. Other purge, deletion and standalone job commands MUST retain their existing behavior.

### Key Entities

- **Approved cancellation scope** — The process instances covered by the purge decision, including affected roots and descendants. Only the selected process definitions are candidates for definition deletion.
- **Cancellation listener job** — A task listener triggered by cancellation, identified by its job key and owning process instance. Its handler may perform business actions that manual completion skips.
- **Listener outcome** — The evidence for what the purge submitted and what was observed for that job, separate from the outcome of the purge as a whole.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Across all previews, refusals, invalid combinations and runs without explicit opt-in, the purge submits zero listener completions. Previews and refusals submit zero changes of any kind.
- **SC-002**: One approved purge handles at least two initially empty job searches followed by two successive rounds of eligible listeners across definitions, without manual job commands. It completes zero unrelated jobs and deletes zero unselected definitions.
- **SC-003**: Across repeated results and worker races, each job receives at most one completion submission from the purge. No completion by another worker is credited to the purge.
- **SC-004**: In every forced cancellation with `--skip-listeners`, deletion starts only after all approved instances have stopped, a complete search finds zero pending cancellation listeners and all selected definitions have drained. A failed check or unresolved listener results in zero deletion requests. New jobs never extend the original deadline.
- **SC-005**: For every successful and failed example, a reviewer can match 100% of attempted completions to their owning instances and outcomes in either audit format and determine whether deletion began.
- **SC-006**: Before approving any changes, an operator can identify the affected scope and the risk of skipping cancellation handlers from both the preview and the confirmation prompt. The preview also explains why the final job list can differ.
- **SC-007**: Two equivalent successful purges with `--skip-listeners`, one with explicit `--no-wait` and one without, satisfy the same pre-deletion checks. Only the run without explicit `--no-wait` waits for the usual deletion confirmations.

## Assumptions

- The operator decides whether bypassing the handler is acceptable. A concurrent worker may still run its own logic. The purge cannot guarantee that no worker acted or undo actions already taken.
- The existing process definition purge support boundary applies (Camunda 8.9 and later). Suspended instances count as unfinished where supported (8.10 and later). The feature depends on existing permission to discover and complete scoped jobs.
- The existing ten-minute drain wait bounds listener handling, family confirmation and definition drain together, subject to earlier interruption. No new timeout control is assumed.
- Approval covers later jobs on the approved instances for this purge only. A dry-run grants no authorization to a later invocation. General job filtering, other listener events and a standalone cancellation workflow are outside scope.
- Acceptance uses isolated scenarios with simulated jobs, time, failures and worker activity. Interactive checks use terminal input with results and diagnostics captured separately. No live environment is required or used for implementation validation.
