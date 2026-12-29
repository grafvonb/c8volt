# Feature Specification: Process-Scoped Job Selection

**Feature Branch**: `384-job-process-filters`

**Created**: 2026-12-10

**Status**: Draft

**Input**: [GitHub issue #384: support process-instance filters in job queries and updates](https://github.com/grafvonb/c8volt/issues/384)

Operators need to inspect and complete jobs within a chosen process-instance scope. Today, job-kind and listener-event filters alone can select task listeners from unrelated instances. This is especially consequential for manual completion, which skips the listener's handler logic. Both job commands must support the same process scope, intersect it with job filters, and fail safely if discovery is incomplete.

## Clarifications

### Session 2026-12-11

- Q: After an update selects its jobs, should it recheck whether their process instances still match the process filters before completing them? → A: Freeze process-instance membership after discovery; retain existing checks on each job before submission. Process-instance filters are not re-evaluated during execution.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Inspect jobs within a process scope (Priority: P1)

As an operator, I want to find jobs belonging to process instances selected by their process definition, lifecycle, or other supported characteristics, so I can inspect the intended scope before taking action.

**Why this priority**: Reliable inspection establishes which jobs belong to the intended process scope and makes the same scope available for subsequent updates.

**Independent Test**: Using isolated fixtures with matching and unrelated instances and jobs, run `get job` with process and job filters. Verify that only their intersection appears, including matches on later pages, and that counting and supported result formats describe that intersection.

**Acceptance Scenarios**:

1. **Given** instances of two BPMN processes with otherwise identical jobs, **When** an operator selects one BPMN process using `--bpmn-process-id` or `-b`, **Then** only jobs belonging to matching instances are returned.
2. **Given** matching process instances with jobs of different states, kinds, and listener events, **When** process-instance and job filters are combined, **Then** each returned job satisfies every supplied job predicate and belongs to a matching instance.
3. **Given** active instances whose cancellation is blocked by task listeners, **When** the operator selects `--pi-state active --kind TASK_LISTENER --listener-event-type CANCELING`, **Then** matching listener jobs are included even though the instances remain `ACTIVE`; `--state` continues to mean job state.
4. **Given** one or several explicit instance keys, **When** jobs are selected with `--pi-key`, **Then** jobs belonging to any specified instance may match, other instances are excluded, and additional job filters still narrow the selection.
5. **Given** definition/version, business-ID, date, relationship, incident, or variable selectors supported by `get pi`, **When** their applicable job-command equivalents are used, **Then** the same process-instance matching and validation rules apply, including version-dependent availability.
6. **Given** unchanged fixture data, **When** the same combined selectors are used for job listing and update dry-run without a limiting result cap, **Then** both identify the same unique job keys; `get job --total` reports their count.

---

### User Story 2 - Complete only jobs in the intended scope (Priority: P1)

As an operator resolving a stalled cancellation, I want to complete selected cancellation listeners only for the intended process instances, so unrelated listener handlers are not bypassed.

**Why this priority**: An unrestricted completion can skip business logic in unrelated instances. Process scoping must constrain the actual submitted work as well as the inspection output.

**Independent Test**: With isolated matching and unrelated instances and listener jobs, execute a dry-run and an approved completion. Record submitted job keys, confirmation behavior, and outcomes; compare the selection with an equivalent inspection over unchanged data.

**Acceptance Scenarios**:

1. **Given** `CANCELING` task-listener jobs on matching active instances and unrelated instances, **When** process-scoped `update job --complete` runs, **Then** only matching jobs are submitted and unrelated jobs remain untouched.
2. **Given** a valid combined scope, **When** the operator requests `--dry-run`, **Then** the preview identifies the selected jobs without submitting mutations or claiming acceptance or completion.
3. **Given** multiple process and job discovery pages, **When** completion runs, **Then** discovery of the requested target set finishes before confirmation and before the first mutation, and each unique selected job is submitted at most once.
4. **Given** a completed discovery and a confirmation prompt, **When** additional jobs start matching afterward, **Then** the approved operation uses the frozen target set and does not expand it during execution. If a selected instance subsequently stops matching the process filters, its discovered membership remains frozen; existing per-job safety checks still govern submission, without re-evaluating process-instance filters.
5. **Given** a job changes or disappears after selection, **When** completion is attempted, **Then** existing reconciliation, partial-failure, and exit behavior applies without substituting an unrelated job or claiming an unobserved outcome.
6. **Given** command help and operational examples, **When** the operator reviews process-scoped completion, **Then** the guidance explicitly states that manual listener completion skips its handler and that inspection and update are separate selections whose matching sets may change.

---

### User Story 3 - Trust empty scopes, failures, and existing workflows (Priority: P2)

As an operator or automation author, I want empty and incomplete selections to remain safe and clearly distinguishable, while existing job operations retain their contracts.

**Why this priority**: Empty scopes and discovery errors must never broaden a mutation, and automation must be able to distinguish no work from failure.

**Independent Test**: Execute both commands against isolated empty, sparse, duplicate, and failing discovery fixtures. Capture results, diagnostics, prompts, exit classifications, and request counts separately across supported output and execution modes.

**Acceptance Scenarios**:

1. **Given** authoritative discovery finds no matching instances, or finds instances with no matching jobs, **When** either command finishes, **Then** it returns the established successful empty result without an unrestricted fallback, confirmation prompt, or mutation request.
2. **Given** an intermediate page has no retained matches but discovery can continue, **When** the command searches, **Then** it continues and includes matching instances or jobs on later pages.
3. **Given** instance discovery, supporting filter evaluation, or job discovery fails after earlier matches, **When** an update is planned, **Then** the operation fails before confirmation or mutation and does not process a partial scope. Inspection also reports failure rather than presenting discovery as complete.
4. **Given** an empty scope in normal or dry-run execution, **When** human, JSON, keys-only, or quiet output is selected, including supported quiet-plus-machine combinations, **Then** established empty wording/payloads, exactly one JSON envelope, zero-byte keys output, and quiet suppression are preserved.
5. **Given** supported auto-confirm, automation, or `--no-wait` settings and an otherwise prompt-eligible terminal, **When** the scope is empty, **Then** no confirmation or mutation occurs, and no accepted or pending work is reported.
6. **Given** a job command without new process-instance filters, **When** existing single-key lookup, single-instance `--pi-key`, unfiltered search, explicit-job-key completion, or scalar update workflows run, **Then** their selection, restrictions, outputs, and exit behavior remain unchanged.
7. **Given** invalid or conflicting selectors, **When** the command is invoked, **Then** established validation fails without submitting a mutation; a selector is never silently ignored.

### Edge Cases

- Repeated instance keys and jobs encountered on multiple pages must not duplicate results or mutation submissions.
- An explicitly supplied but empty or invalid process selector is invalid input, not permission to search all jobs.
- Valid explicit instance keys with no discoverable jobs produce an empty job selection; inaccessible discovery produces a failure, not a successful no-op.
- Root, child, orphan-child, direct-incident, and variable predicates may exclude an entire intermediate page; their exclusions do not establish end of discovery.
- An unsupported process state or business-ID filter must fail explicitly on versions where `get pi` rejects it; it must not be dropped.
- Result limits apply to matching jobs after process and job predicates. They must not truncate instance discovery or spend the limit on unrelated jobs. Page size is not a total-result cap.
- Tenant selection remains effective throughout instance and job selection; a broader discovery step must not bypass the established tenant scope.
- Job state, process-instance state, and listener event are separate predicates; `CANCELING` listeners do not require a fictitious `CANCELING` instance state.
- A discovery cancellation or failure after earlier pages is not an authoritative empty or complete result. Existing partial inspection evidence, if emitted, must remain associated with failure.
- Dry-run, aborted confirmation, submitted work, accepted-but-unconfirmed work, and confirmed outcomes retain distinct meanings.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: `get job` and selector-based `update job --complete` MUST expose identical process-instance selection capabilities and semantics. For unchanged data and equivalent result controls, their selected unique job keys MUST agree.
- **FR-002**: Both commands MUST accept `--bpmn-process-id` with shorthand `-b`, preserving the established `get pi` matching, definition/version dependencies, and conflicting-selector validation.
- **FR-003**: Applicable process-instance search selectors MUST cover the following existing `get pi` capabilities. Their meanings, accepted values, mutual exclusions, tenant rules, and version restrictions MUST match `get pi`; they MUST select instance membership rather than add instance detail fields to job output.

  | Process-instance characteristic | Required selection capabilities |
  | --- | --- |
  | Process definition | BPMN process ID, definition key, version, and version tag (`--bpmn-process-id`/`-b`, `--pd-key`, `--pd-version`, `--pd-version-tag`) |
  | Business identity | Exact business ID (`--bid`), with existing literal-value semantics and version restrictions |
  | Lifecycle state | `--pi-state`, with the states and case handling supported by `get pi` |
  | Time ranges | Existing absolute start/end date bounds and relative older/newer-day bounds, including their validation and inclusivity |
  | Relationships | Parent key, roots-only, children-only, and orphan-children-only selectors |
  | Incidents | Incidents-only, direct-incidents-only, no-incidents-only, and applicable direct-incident error-type/message restrictions |
  | Variables | Variable existence, equality/advanced clauses, and value-pattern selectors (`--var-exists`, `--var`, `--var-like`) |

- **FR-004**: `--pi-key` MUST support an explicit set of process-instance keys in both commands, accepting repeated or comma-separated keys and retaining the existing single-key syntax. Membership within the key set is OR; membership and all supplied job predicates combine with AND. Duplicate keys MUST not duplicate jobs. Explicit instance-key selection remains an alternative to process-instance search filters, following `get pi` exclusivity; job filters remain combinable with either selection form.
- **FR-005**: `--state`/`-s` MUST retain its job-state meaning. `--pi-state` MUST mean process-instance state, with no implicit active-only restriction when omitted. Help, validation, and examples MUST distinguish both from listener event type.
- **FR-006**: The selected jobs MUST be exactly those satisfying the supplied job predicates and belonging to the selected process instances, within established tenant scope and explicit job result limits. No match in either selection MUST yield no jobs, never an unrestricted fallback.
- **FR-007**: Process-instance discovery and any supporting predicate evaluation MUST finish across all applicable pages before its scope is considered complete or empty. Job discovery MUST continue across pages until exhaustion or the command's explicit matching-job cap is satisfied. Sparse/filtered-out pages and page sizes MUST not terminate discovery prematurely; totals MUST describe the combined selection under existing counting semantics.
- **FR-008**: Update planning MUST finish discovery of the requested unique job target set before confirmation or any mutation and freeze that set, including process-instance membership, for execution. Process-instance filters MUST NOT be re-evaluated during execution; later changes to instance state, variables, or other process predicates MUST NOT change that frozen membership. Existing per-job pre-submission safety checks MUST remain effective. A failure or cancellation during required discovery or discovery-time predicate evaluation MUST prevent all mutations from that invocation; inspection MUST report incomplete discovery as a failure.
- **FR-009**: Explicit job-key lookup/completion and stdin job keys MUST preserve their existing exclusions against search selectors. Process filters MUST NOT silently override explicit job keys. Filter-based updates MUST remain limited to the existing `--complete` workflow; other update actions retain their current single-key restrictions.
- **FR-010**: Invocations without new process-instance selectors MUST retain existing job behavior, including the existing single `--pi-key` path. Existing job filters, actions, confirmation, limits, paging controls, automation, and outcome verification MUST retain their meanings.
- **FR-011**: Empty selections MUST use existing mode-aware job output contracts: established human wording, one successful shared JSON envelope with the existing command-appropriate empty payload, zero bytes for keys-only output, and informational suppression under quiet. Quiet MUST NOT suppress explicitly requested JSON output or alter established mode precedence.
- **FR-012**: Empty scopes MUST require no mutation confirmation and submit no mutations in ordinary execution, dry-run, or supported auto-confirm/automation/`--no-wait` combinations. Dry-run MUST remain a preview; no-work output MUST NOT claim accepted, pending, or completed mutations.
- **FR-013**: Human diagnostics MUST use the configured command-context logger and established bounded explanations; human mutation/dry-run summaries and verbose outcomes MUST use its informational output. Results MUST retain selected-format stdout routing, and prompts MUST retain plain configured stderr routing. Discovery and execution failures MUST preserve existing error classification, exit behavior, partial-result evidence, and one-envelope JSON handling, without raw transport detail at normal or verbose levels.
- **FR-014**: Existing completion safeguards and outcome reporting MUST remain effective for the frozen selection, including confirmation abort, concurrency controls, partial failures, reconciliation, and `--no-wait`. New selection logic MUST NOT imply that acceptance proves handler execution or confirmed process cancellation.
- **FR-015**: Command help, examples, README guidance, and generated CLI documentation MUST describe the new selectors, AND semantics, explicit-key restrictions, state distinction, and empty/failure behavior. Guidance MUST explicitly warn that manual task-listener completion skips its handler and that `get job` inspection and `update job` selection are separate operations whose matching sets may change.
- **FR-016**: Isolated acceptance coverage MUST exercise both command paths for scope exclusion, selector parity, combined predicates, all supported selector families and version restrictions, multiple/sparse pages, duplicate keys, caps/counts, empty results, discovery failures, and existing workflows. Empty-scope coverage MUST capture stdout/stderr separately, require one JSON envelope followed by EOF, check request and mutation counts, and use real terminal stdin for prompt-eligible cases. Changed logging paths MUST verify configured/inherited routing, severity, plain/structured formats, quiet/WARN suppression of informational output, bounded failures, and redacted DEBUG evidence through both debug activation paths. No live environment is an implementation acceptance gate.

### Key Entities

- **Process-instance scope**: Unique instance identities chosen either by explicit keys or by process-instance search predicates, subject to existing tenant and compatibility rules.
- **Job selection**: Unique jobs satisfying job predicates whose owning instance belongs to the process-instance scope, subject to existing job result controls.
- **Frozen completion scope**: The completed selection approved for one update invocation; later discoveries cannot enlarge it.
- **Selection outcome**: Complete nonempty selection, authoritative empty selection, or incomplete/failed discovery, with distinct result and mutation eligibility.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Across all scope-exclusion acceptance scenarios, zero jobs outside the selected process-instance scope appear as matches or receive mutation submissions.
- **SC-002**: For every covered selector family and combination over unchanged fixtures, inspection and update preview select identical unique job keys, and the reported total equals the uncapped matching-key count.
- **SC-003**: In all complete multi-page and sparse-page scenarios, 100% of matching jobs within the requested final job cap are found, with zero duplicate results or submissions.
- **SC-004**: Every covered empty selection finishes with zero confirmation prompts and zero mutation submissions in all supported tested execution modes, while producing the exact established empty-result contract for the chosen output mode.
- **SC-005**: Every injected discovery failure or cancellation produces a failure outcome; update invocations submit zero mutations even when an earlier discovery page contained matches.
- **SC-006**: The stalled-cancellation scenario lets an operator inspect and preview only `CANCELING` task-listener jobs belonging to matching `ACTIVE` instances, while leaving unrelated listeners untouched during completion.
- **SC-007**: Every covered pre-existing job workflow retains its selection, output, confirmation, and exit behavior when no new process-instance filters are supplied.
- **SC-008**: Both command help texts and the documented cancellation-listener example explain the state distinction, handler bypass, and separate inspection/update selections; no documented workflow requires automatically canceling or deleting an instance.

## Assumptions

- The current body of issue #384 is the feature authority. Existing command semantics were reviewed statically; no live reproduction or engine verification is claimed.
- Applicable `get pi` capabilities mean membership-selecting search predicates listed in FR-003. Enrichment/display switches (`--with-*` and display truncation), process-instance counting/paging controls, and reverse lookup from user-task keys (`--has-user-tasks`) are not additional job selectors. Existing job result and execution controls continue to apply.
- New process selectors use the established `get pi` spelling where it is unambiguous. The process-instance state is named `--pi-state` because the established `--state`/`-s` job selector must remain compatible. Exact flag registration and shared code organization belong to planning.
- Explicit instance keys follow the existing `get pi` alternative-to-search convention. Their existing single-key job usage must not acquire an unnecessary instance lookup or new discovery prerequisite; the job membership constraint remains authoritative for that form.
- Scope parity compares the same underlying data and equivalent result controls. Inspection does not reserve jobs or create a reusable approval; updates discover and freeze their own scope. Process-instance predicates describe discovery-time membership, not a guarantee that each instance still matches at submission time.
- Existing authentication, tenant visibility, filter availability, and job completion capabilities remain prerequisites. Unsupported filters fail explicitly rather than weakening the scope.
- A dedicated Ops cancellation/deletion command, automatic process cancellation or deletion, extending filter updates to other actions, and deciding whether handler logic is safe to skip are outside scope.
- Validation uses isolated fakes and test-owned command/subprocess/terminal fixtures. Live Camunda services, cluster inspection, deployments, and live resource changes or cleanup are excluded from implementation validation.
- This invocation creates specification artifacts only. Implementation design, work breakdown, and proportionate executable checks belong to subsequent planning.
