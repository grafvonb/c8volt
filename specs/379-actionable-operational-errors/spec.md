# Feature Specification: Actionable Operational Errors

**Feature Branch**: `379-actionable-operational-errors`

**Created**: 2026-11-20

**Status**: Draft

**Input**: [GitHub issue #379](https://github.com/grafvonb/c8volt/issues/379), “fix(cli): make operational errors actionable without debug”. Operators need safe failure explanations, accurate mutation outcomes, and local embedded-resource operations independent of remote authentication.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Understand failures without exposing credentials (Priority: P1)

As an operator, I want authentication startup and process-definition XML failures to explain the problem through my configured logging destination, so I can investigate without enabling DEBUG or exposing sensitive transport details.

**Why this priority**: Ordinary diagnostics can expose raw errors, including cookie-login URLs containing credentials. Safe explanations are essential for routine troubleshooting and collected logs.

**Independent Test**: Execute affected commands against isolated authentication and XML-retrieval failures, capturing stdout, stderr, and any separate configured logging destination across human output and logging modes.

**Acceptance Scenarios**:

1. **Given** a cookie-login startup failure containing username/password query parameters, **When** a command fails in normal or verbose human mode, **Then** the configured ERROR logger reports the operation and a bounded reason, offers the established next check for a recognized cause, and exposes neither credential nor raw transport details on either stream or logging destination.
2. **Given** a failed `get process-definition --key <key> --xml` request, **When** human output is selected, **Then** the established bounded failure explanation is logged, stdout contains no diagnostic text or fabricated XML result, and original error classification and exit behavior remain intact.
3. **Given** configured or inherited destinations and plain or structured logging, **When** an affected failure occurs, **Then** exactly one final ERROR diagnostic follows that configuration, including under quiet and WARN/ERROR levels, with no diagnostic stdout output.
4. **Given** either controlled failure, **When** DEBUG is enabled through `--debug` or configured debug level independently of verbose, **Then** existing diagnostic evidence remains available with credential redaction through the logger; verbose alone does not reveal that evidence.
5. **Given** an unrecognized cause, cancellation, or request-rate wait failure, **When** the affected failure is explained, **Then** established fallback, cancellation semantics, or request-rate guidance retains precedence without an invented cause or claim of unsubmitted work being accepted.

---

### User Story 2 - Trust failed and partially completed mutations (Priority: P1)

As an operator or automation author, I want incident-resolution and variable-update failures to retain actual outcomes and useful explanations, so I can distinguish completed work, failed work, and work whose completion was not confirmed.

**Why this priority**: A successful-looking failure result or an explanation hidden by logging levels can cause incorrect recovery decisions.

**Independent Test**: Execute incident resolution and process-instance/user-task variable updates with isolated complete failures and mixed outcomes. Check original exit classification, separate output streams, logger records, partial results, and the single JSON result where supported.

**Acceptance Scenarios**:

1. **Given** incident resolution returns some successful results and an operation error, **When** supported JSON output is selected, **Then** exactly one failed envelope retains all available partial results and existing error evidence, and the exit reflects the original operation error without a second error rendering or a generic renderer error replacing it.
2. **Given** incident resolution fails with no successful results, **When** JSON is selected, **Then** the envelope reports failure using the established empty payload representation and original classification rather than reporting success.
3. **Given** a process-instance or user-task variable update partly succeeds and repeated failures contain a distinctive URL, method, body, and resource key, **When** human output is selected at normal, verbose, quiet, WARN, or ERROR level, **Then** one compact aggregate ERROR diagnostic retains the failure explanation, outcome counts, and grouped bounded causes without raw per-resource transport details on either stream or logging destination.
4. **Given** either variable-update operation partly succeeds, **When** supported JSON output is selected, including with quiet, **Then** exactly one failed envelope retains partial results, existing machine evidence, original classification, and accurate submission/confirmation status, with no second human error rendering.
5. **Given** a failed mutation using supported wait or `--no-wait` behavior, **When** results are reported, **Then** submitted, accepted, confirmed, failed, and unsubmitted outcomes reflect available evidence; acceptance alone does not imply confirmed completion.
6. **Given** a covered mutation succeeds, previews a dry-run, finds no changes, or is aborted, **When** output is produced, **Then** established semantics remain intact: human summaries and verbose outcome details use the configured INFO logger and are suppressed under quiet or WARN/ERROR, machine results remain stdout output, and prompts retain plain configured stderr routing, wording, and eligibility.

---

### User Story 3 - List and export embedded resources offline (Priority: P2)

As an operator, I want to list and export bundled resources without contacting remote services, so I can inspect or prepare files independently of infrastructure readiness.

**Why this priority**: These local operations should remain usable when authentication or gateway services are unavailable or remote settings are incomplete.

**Independent Test**: Run `embed list` and `embed export` with test-owned files, rejecting remote-request fixtures, and unavailable authentication or invalid remote-only settings. Verify selection, exported bytes, destination handling, and zero remote work.

**Acceptance Scenarios**:

1. **Given** valid local settings and unavailable cookie or token authentication, **When** either local operation runs, **Then** it completes with the established result without initializing remote services or making authentication, gateway, or version-check requests.
2. **Given** missing or invalid remote-only authentication or gateway settings in otherwise readable configuration, **When** either operation runs, **Then** unrelated remote configuration does not block listing or export.
3. **Given** configured version selection, explicit file names, or supported export patterns, **When** resources are listed or exported, **Then** existing selection rules, output, contents, and no-match handling are preserved.
4. **Given** malformed configuration, an invalid locally relevant setting, missing export selection, an unwritable destination, or an existing file, **When** a local operation runs, **Then** applicable validation, overwrite controls, and failure behavior remain intact without remote authentication.
5. **Given** `embed deploy` or another remote command, **When** it runs, **Then** existing authentication and remote execution requirements remain intact.

### Edge Cases

- Authentication may fail before any gateway request; advice must follow available evidence and add no diagnostic probe.
- Cookie credentials may appear in wrapped URLs and encoded query values; existing DEBUG redaction must cover them.
- Arbitrary error text resembling a known failure must not acquire an invented explanation.
- Repeated failures may accompany partial results or no results. Neither case implies success, and repeated causes must not produce an unbounded raw error list.
- Rendering an operation failure must preserve its classification. A genuine independent output-writing failure remains an output failure under established handling.
- Quiet combined with JSON retains the requested envelope. Existing restrictions on JSON with verbose or confirmation settings remain in force.
- Dry-run, no-change, abort, accepted-but-unconfirmed, and confirmed outcomes remain distinct, with no additional mutation or prompt caused by reporting.
- Local operations still require readable configuration and settings governing local selection and output; remote independence does not bypass malformed local input.
- Repeated invocations must not depend on previously initialized remote services for local commands.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Affected raw human-error paths, including authentication bootstrap and process-definition XML retrieval, MUST use the established bounded failure explanation from #381, preserving operation context, recognized guidance, fallback behavior, request-rate precedence, and cancellation semantics.
- **FR-002**: Normal and verbose human diagnostics MUST exclude credentials, full URLs, HTTP methods, raw request/response bodies, cursors, and wrapped transport chains. Cookie-login username/password query parameters MUST remain secret, including in existing redacted DEBUG diagnostics.
- **FR-003**: Human failures MUST use the configured command-context logger at ERROR level, respecting configured/inherited destination, plain/structured format, level, activity handling, and quiet behavior. Each covered failure MUST emit one final human ERROR diagnostic and zero diagnostic bytes on stdout. Bootstrap failures MUST retain the established fallback when normal logging is not yet available.
- **FR-004**: Existing DEBUG evidence MUST remain available through both `--debug` and configured DEBUG level independently of verbose, subject to existing mode precedence and redaction. Failure reporting MUST add zero remote requests.
- **FR-005**: Failed incident resolution MUST emit exactly one correctly classified failed JSON envelope retaining all available partial results and existing machine-readable error evidence. Rendering operation results MUST NOT replace the original operation error or exit classification with a generic rendering failure.
- **FR-006**: Partial process-instance and user-task variable-update failures MUST emit one compact aggregate human ERROR diagnostic before exit, including useful outcome counts and grouped bounded causes. The explanation MUST survive quiet and WARN/ERROR levels; INFO-only failure details are insufficient. Summary size MUST follow established aggregate bounds rather than grow with repeated identical errors.
- **FR-007**: Covered mutation failures MUST preserve original error classification, exit status, existing exit-code suppression behavior, machine-readable evidence, and partial results. JSON output MUST contain exactly one shared envelope followed by end of output, without duplicate human error rendering.
- **FR-008**: Submission and confirmation status MUST match actual evidence. Dry-run, unsent, aborted, failed, accepted-but-unconfirmed, and confirmed work MUST retain their established meanings, including supported `--no-wait` paths. Reporting changes MUST NOT alter request, retry, confirmation, or mutation execution behavior.
- **FR-009**: Human mutation summaries, dry-run summaries, and verbose outcome details touched by this correction MUST remain informational records through the configured logger, suppressed under quiet or WARN/ERROR. Machine results MUST remain selected-format stdout output; prompts MUST remain plain configured stderr text with existing wording and eligibility.
- **FR-010**: `embed list` and `embed export` MUST execute without remote authentication, remote-service initialization, version probes, or other remote requests. Missing, invalid, or unavailable remote-only settings and services MUST NOT block these operations.
- **FR-011**: Local embedded operations MUST preserve necessary local validation, configured-version resource selection, listing formats, export selection/patterns, contents, destination handling, and overwrite controls. Remote commands, including `embed deploy`, MUST retain existing remote initialization requirements.
- **FR-012**: Existing successful output, supported modes, mode precedence, confirmation controls, automation behavior, and machine schemas MUST remain unchanged except for explicitly corrected failure status and classification. Empty/no-change outcomes MUST retain established payloads and wording without invented submission or extra prompts.
- **FR-013**: Acceptance coverage MUST execute affected command paths with isolated fakes and test-owned fixtures, separately capturing stdout, stderr, and configured/inherited logger destinations. It MUST cover plain/structured logging, quiet, WARN/ERROR, verbose, both DEBUG activation paths, repeated distinctive transport failures, redaction, partial results, one JSON envelope with end of output, original exits, and zero remote work for local operations. Checks MUST detect direct diagnostic prints and raw aggregate exposure. Interactive prompt regressions MUST use real terminal stdin where eligibility matters.
- **FR-014**: Directly relevant troubleshooting guidance and command documentation MUST describe corrected diagnostics and local listing/export behavior consistently with actual output and unchanged controls.

### Key Entities

- **Operational failure**: A failed command outcome with operation context, original classification, bounded human explanation, and existing machine-readable evidence.
- **Mutation outcome**: Per-resource results and aggregate counts identifying submitted, confirmed, failed, and unsubmitted work; partial success does not remove the overall failure.
- **Embedded resource selection**: Bundled resources selected by configured version, explicit names, or supported patterns, with export destination and overwrite choices.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Every covered authentication-startup and XML-retrieval failure provides a bounded reason at ordinary logging levels, with the established next check for recognized causes and no DEBUG rerun needed for that explanation.
- **SC-002**: Zero seeded credentials or raw transport-detail markers appear in normal/verbose human output or logging destinations across covered single and repeated failures; zero seeded credentials appear in DEBUG diagnostics.
- **SC-003**: Every covered human mutation failure retains one final aggregate ERROR explanation under quiet and WARN/ERROR, with zero diagnostic bytes on stdout and correct configured/inherited routing in both logging formats.
- **SC-004**: Every covered failed mutation in JSON mode returns exactly one failed envelope, retains 100% of available partial results and original classification, and accurately distinguishes submission from confirmation without trailing human text.
- **SC-005**: Both local embedded operations succeed in all covered unavailable-authentication and remote-only misconfiguration scenarios with zero remote requests; selected resources and exported bytes match established behavior.
- **SC-006**: All covered successful, dry-run, empty/no-change, abort, and remote-command regression scenarios retain established behavior, with zero extra requests, mutation submissions, or prompts caused by reporting.

## Assumptions

- The current issue body is authoritative. Findings come from static inspection; this specification claims no runtime reproduction or live-environment verification.
- The bounded formatter introduced by [#381](../381-explain-connection-failures/spec.md) is an existing dependency. This feature reuses its recognized explanations, guidance, redaction conventions, and fallback; no new error framework or general wording rewrite is required.
- Scope is limited to named failure paths, directly shared behavior necessary to correct them, and local `embed list`/`embed export` initialization. Repository-wide diagnostic migration, unrelated mutation changes, and remote deployment changes are excluded.
- Existing machine-readable evidence retains its schema and content contract. Human safety improvements do not authorize a machine-result redesign.
- Local operations may load readable configuration for logging and resource selection. Only settings required by that local operation are validation prerequisites; unrelated remote settings are not.
- Implementation verification uses isolated fakes, test-owned files/responses, and isolated command/subprocess/terminal execution only. Live Camunda services, cluster discovery, deployments, and live-resource mutation or cleanup are not completion gates.
- This invocation creates specification artifacts only. Planning will select implementation work and proportionate validation under current repository guidance and the constitution.
