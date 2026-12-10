# Implementation Plan: Actionable Operational Errors

**Branch**: `379-actionable-operational-errors` | **Date**: 2026-11-20 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/379-actionable-operational-errors/spec.md`; [issue #379](https://github.com/grafvonb/c8volt/issues/379).

## Summary

Reuse the #381 bounded formatter at affected bootstrap/authentication and process-definition XML failure boundaries. Preserve the prepared command logger context through bootstrap failure. Make incident rendering consume the original operation error before choosing a JSON outcome; retain partial results and original exit classification. Add one safe aggregate ERROR for partial process-instance/user-task variable updates and remove raw failure text from their human details. Keep `embed list` and `embed export` local through exact command bypass, scoped configuration resolution, and local context access.

No new error framework, flags, machine schema, service workflow, or backend request is required. Services keep execution/confirmation ownership. The design is limited to the named paths and directly shared helpers, with isolated regression coverage and matching documentation.

## Technical Context

**Language/Version**: Go 1.26.0, pinned toolchain `go1.26.10`.

**Primary Dependencies**: Existing Cobra 1.10.2, Viper 1.21.0, standard `errors`, `log/slog`, `c8volt/ferrors`, `toolx/logging`, `internal/services/httpc` failure annotations/diagnostics. No dependency changes.

**Storage**: Existing readable config and embedded files; export uses the selected local filesystem destination. No new persistence or migrations.

**Testing**: Go testing/testify 1.12.1, existing `testx` subprocess and terminal helpers, test-owned IPv4 HTTP servers and rejecting transports, temporary config/output files. Separate stdout/stderr/logger captures.

**Target Platform**: Existing c8volt CLI platforms; reuse existing terminal-test support without adding platform-specific production behavior.

**Project Type**: CLI with public Go facades; production changes belong primarily in `cmd` plus a narrowly scoped local resolver in `config`.

**Performance Goals**: Zero added requests/retries/confirmation reads. Aggregate formatting is linear in available outcomes with at most three named failure groups plus an overflow count; repeated identical failures do not expand the final diagnostic.

**Constraints**: Preserve original typed error/classification, machine evidence/schema, partial results, accepted-versus-confirmed facts, output precedence, prompt behavior, and full remote-command validation. Raw error strings are not human display facts. No live-environment validation.

**Scale/Scope**: Authentication bootstrap, XML retrieval, incident resolution, two partial variable-update commands, and two local embedded commands. Camunda 8.8/8.9/8.10 adapters, domain/public models, generated clients, execution pools, and polling remain unchanged.

## Constitution Check

*GATE: assessed before research and re-evaluated after Phase 1 design.*

| Principle / repository gate | Initial assessment | Post-design evidence |
| --- | --- | --- |
| I. Operational proof | PASS: truthful failure/submission reporting required | Existing service facts remain authoritative; failure precedes no-wait acceptance; no new success or confirmation inference |
| II. CLI-first, script-safe | PASS: existing commands and formats | Single shared JSON envelope, unchanged payload tags/omission, original exits and suppression; XML format guards preserved |
| III. Proportionate validation | PASS: documents checked during planning | Implementation starts with focused isolated tests; shared root/context and config changes justify one full race suite after targeted checks |
| IV. Documentation matches behavior | PASS: user-visible changes require docs | README, relevant diagnostics guidance, affected command help metadata, and regenerated CLI reference are part of implementation units |
| V. Small, compatible changes | PASS: reuse existing formatter and area views | No service redesign/dependencies; scoped resolver reuses precedence/profile primitives rather than duplicating configuration loading |
| Logger/confidentiality | PASS: command logger required | Complete ERROR/INFO routing assertions, plain/structured formats, both streams/sinks, seeded repeated errors, DEBUG redaction |
| Implementation test boundary | PASS: isolated fixtures only | No live services, clusters, deployment, target discovery, smoke/integration targets, or cleanup gate |
| File cohesion/layering | PASS: no new execution mode | Formatting remains in area view files; local resolution in `config`; no generated clients/versioned adapters imported into commands |
| Issue identity | PASS: existing branch and feature use 379 | Feature pointer selects 379; active plan reference updated without deleting #381 artifacts |

All gates pass after design. No unresolved clarification or exception remains.

## Project Structure

### Documentation (this feature)

```text
specs/379-actionable-operational-errors/
├── spec.md
├── checklists/requirements.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
└── contracts/cli-failures-and-local-embed.md
```

`tasks.md` belongs to the subsequent `$speckit-tasks` phase and is not created here.

### Source Code (repository root)

```text
cmd/
├── root.go                               # early context attachment, selected leaf reporting
├── root_config.go                        # choose narrow local resolver for exact local commands
├── cmd_checks.go                         # exact local embed paths
├── bootstrap_errors.go                   # bounded remote failure override, existing fallback
├── get_processdefinition.go              # bounded XML retrieval failure
├── resolve_incident.go                    # operation-error-aware render and original exit
├── update_processinstance.go             # partial failure ERROR/exit ownership
├── update_usertask.go                     # same contract for task variables
├── embed_list.go                         # local context contract and help metadata
├── embed_export.go                       # local logger/config instead of NewCli
├── cmd_views_resolve.go                   # incident failure-first envelope and safe human facts
├── cmd_views_processinstance_update.go    # bounded partial-failure summary/details
├── cmd_views_usertask_update.go           # bounded partial-failure summary/details
└── *_test.go                             # extend owning execution/logger/terminal fixtures
config/
├── config.go                             # reuse source/profile/configured-key primitives
├── local.go                              # proposed narrow local-resolution entry point
└── *_test.go                             # local projection and unchanged full-resolution tests
README.md
docs/configuration.md
docs/cli/                                 # generated via docs-content
AGENTS.md                                 # active plan pointer only
```

**Structure Decision**: Keep pure formatting in existing area view files and errors/dispatch in command support files. Keep scoped decoding in `config`, selected only for the two local leaf paths. No new lifecycle mode is introduced. If implementation adds a distinct runner/mode with three or more mode-specific declarations, apply the mandatory dedicated-file rule before completion. Reference-only dependencies include #381 view helpers, `c8volt/ferrors`, service-owned execution, existing redaction, and `testx`.

## Design and Implementation Boundaries

### 1. Bootstrap context and safe retrieval errors

Attach `localCommandLogContext` plus tenant provenance to the leaf immediately after preparation, before full remote validation or `installRemoteCommandServices`. Report ordinary `Execute` bootstrap errors using the actual selected leaf so the prepared context, selected output contract, logger writer, and `NoErrCodes` survive. Preserve the special migration reporting mode and pre-context fallback; verify no stale context leaks across repeated invocations.

At `handleBootstrapError`, distinguish affected remote authentication/transport failures using existing typed evidence, not text matching. Pass the original normalized error and an operation-prefixed bounded human override into the existing command error boundary. Keep useful local validation messages and migration handling unchanged. Reuse the existing bootstrap fallback when no valid local logger exists; do not create a replacement logger.

For XML retrieval, use the same explicit override pattern already present in by-key process-definition retrieval: original wrapped error for class/evidence, operation prefix plus `boundedCommandFailureReason` for human text. Keep successful raw XML writes and current XML flag guards. No XML JSON mode is added.

Cookie request construction is unchanged. Existing HTTP DEBUG redaction must be tested with failed startup and encoded credentials; only a demonstrated redaction defect justifies a directly scoped redaction fix. Never log raw error chains as DEBUG evidence.

### 2. Mutation result, diagnostic, and exit ownership

Change `renderIncidentResolutionResults` and every direct caller/test together so it receives `operationErr`. In JSON, check that error first, create `resultEnvelopeForError`, attach unchanged results as payload, and render once. Success/accepted rendering remains available only without an operation error. Dry-run stays a preview even with no-wait; retain successful no-op behavior and existing mode eligibility.

Remove synthetic operation-failure returns from the incident renderer. A renderer returns only an actual output/rendering failure. Commands retain the original operation error for exit resolution; a non-generic original class must not become `internal` merely because results were rendered.

For the two variable failure renderers, preserve their existing failed envelopes and payloads. In human failure branches use safe status/count facts rather than the successful-result renderer's raw `item.Error` lines. Keep established count meanings and successful/preview output. Verbose may show known lifecycle, acceptance, and confirmation facts; it never displays arbitrary result `Error`, `Message`, unknown status strings, or joined errors.

After successful result rendering, commands emit exactly one compact aggregate ERROR for non-JSON failure, then call `exitAfterRenderedResult` with the original operation error. This applies to partial-result and exit-after-render paths and cannot be suppressed by quiet or WARN/ERROR. Supported keys-only results retain their existing key-selection semantics and one-key-per-line stdout contract; their compact failure diagnostic remains on the logger destination. JSON exits without a second human error renderer.

Aggregate failures use existing counts, known mutation/confirmation/skipped statuses, at most three first-seen cause groups plus overflow, and the original bounded reason when useful. Existing models cannot supply independent typed transport causes for every item; do not recover them by parsing strings or inventing new public fields. Distinguish task outcomes from shared physical scope outcomes.

If writing a result fails, never invoke a second JSON renderer after a partial write. Use one bounded output-failure diagnostic through the command logger. If an operation error already exists, retain its original exit classification; otherwise exit by the actual output error. Do not mislabel a real writer error as a backend cause.

### 3. Local configuration and embedded operations

Add only canonical `embed list` and `embed export` paths to the existing bootstrap bypass mechanism. Do not bypass `embed deploy` or all embedded commands. Export retrieves logger/config from local context through established error helpers instead of calling `NewCli`; listing keeps its local acquisition.

Introduce a narrow `config.ResolveEffectiveLocalConfig` entry point backed by shared source binding, profile overlay, configured-key tracking, and normalization primitives. The default `ResolveEffectiveConfig` contract remains unchanged. Decode a local projection before remote fields can fail: effective Camunda version, logging configuration, active profile identity/existence, automation and exit controls, and any settings actually consumed by these local operations. Exclude auth/API/HTTP fields and remote-only app backoff/paging fields, including values inside profiles. Do not unmarshal the entire `Config` before filtering it.

Retain configuration file parsing errors, unknown selected profiles, applicable CLI parse/flag errors, logger validation, omitted-versus-explicit version semantics, and existing precedence among flags/environment/profile/base/default. Reject an explicitly empty or unsupported effective local version rather than reporting an accidental empty selection. Preserve the current profile shape: logging is not profile-scoped. Do not discard arbitrary resolver errors or mutate the Viper source to make validation pass.

Validate malformed remote-only numeric settings as well as missing credentials/URLs, in base, profile, and environment sources. Remote-command controls must still reject those settings. Local commands must never construct remote HTTP/auth/version/facade services, even when reusable context exists from an earlier invocation.

Selection, sorting, explicit cross-version export names, patterns, file bytes, destination creation, existing-file/force controls, and export summary remain unchanged. No prompt or additional discovery is introduced.

### 4. Failure trace and validation

Trace each changed failure through its existing service result/error, facade `ferrors.FromDomain`, view selection, logger, and `ResolveExitCode`. Bootstrap failures start at authenticator initialization; they do not pass through a facade. Raw item errors remain machine evidence and never enter human formatting. Review every changed direct print and `err.Error()`/error interpolation at an output boundary.

Extend existing fixtures rather than adding live integration infrastructure. Proposed new command regression names use `TestOperationalError...`; [quickstart.md](quickstart.md) defines runnable groups and their required assertions. Existing tests that assert an accepted incident envelope on failure must change to failed/class/detail assertions with retained partial payload. Check complete records, destinations, severity, duplicates, no stdout diagnostics, plain/structured logging, quiet/WARN/ERROR, normal/verbose leakage on both streams, both DEBUG activation paths, redaction, and configured precedence. JSON decoding must require EOF.

Keep successful mutation, dry-run, no-change, abort, automation/auto-confirm, accepted/confirmed, supported keys-only, and prompt coverage close to affected command execution. Terminal checks use actual terminal stdin and separate captured stdout/stderr, including configured/inherited stderr. Export checks use temporary destinations and byte comparisons. Fixture transports reject any unexpected target; sanitize inherited command/profile/test-helper environment before subprocess execution.

Start with focused `cmd` and `config` tests. Because root bootstrap context and shared config resolution affect multiple command families, run the full race-enabled `make test` once after focused checks pass and the fixture/build-tag boundary is verified. Do not repeat tests just for documentation, commit, or phase completion. No integration tags, real Camunda targets, cluster inspection, deployment, or live cleanup are authorized or required.

### 5. Documentation and task-generation guidance

Update README troubleshooting/output guidance and relevant `docs/configuration.md` content. Update affected command source help metadata to describe safe failures and remote-independent embedded listing/export, then run `make docs-content`; inspect generated changes and never hand-edit CLI references. No new options or configuration keys are introduced.

Future tasks should be cohesive compiling units with implementation, fixtures, necessary tests, formatting, relevant docs, and targeted validation together. Suggested outcomes: bootstrap/XML safety; incident failure truthfulness; the paired process/task variable failure correction; local embedded bootstrap/config independence. Keep each service/result/error interface change and its callers/test doubles in the same unit. Deliberately separate local resolution from mutation rendering because they have independent behavior and validation. The two variable commands share the same reporting defect and should be handled together instead of rebuilding the same solution twice, within Ralph's permitted story scope.

Do not create tasks for reading context, branch checks, progress tracking, or hypothetical parallel execution. Review adjacent tasks for consolidation before finalizing `tasks.md`. Every implementation unit follows `specs/ralph-implementation-rules.md` when executed through Ralph. This planning invocation does not launch Ralph or implement tasks.

## Planning validation evidence

On 2026-11-20, document checks passed for template section presence/order, all seven feature artifacts, resolved placeholders, balanced Markdown fences, trailing whitespace, final newlines, relative links, issue/branch/feature selection, and the active plan pointer. Existing test names used by the validation guide were inspected; proposed regression names are explicitly marked as future implementation work. A read-only design review found no bootstrap/local-configuration blockers. All post-design constitution gates pass.

Requirement coverage: FR-001–FR-004 map to bootstrap/XML safety; FR-005–FR-009 and FR-012 to failure-first mutation rendering, safe aggregate diagnostics and compatibility; FR-010–FR-011 to scoped local resolution/embedded execution; FR-013 to the isolated execution matrix; FR-014 to source metadata, README and regenerated docs. The three user stories remain independently verifiable.

No executable code was changed. No Go tests, documentation generator, live service checks, or implementation acceptance tests were run during planning. Only the active-plan marker in `AGENTS.md` changed outside the feature artifacts. Optional commit hooks were surfaced and not executed; no mandatory planning hooks were registered.

## Complexity Tracking

No constitution exceptions. The local resolver is necessary because bootstrap bypass alone cannot satisfy independence from malformed remote-only settings. It reuses existing precedence/profile primitives and leaves full remote resolution unchanged; no generic configuration framework is justified.
