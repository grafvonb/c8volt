# Tasks: Actionable Operational Errors

**Input**: Design documents in `specs/379-actionable-operational-errors/`.
**Branch / issue**: `379-actionable-operational-errors` / #379.
**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md), [CLI contract](contracts/cli-failures-and-local-embed.md), [quickstart.md](quickstart.md), repository constitution and `specs/ralph-implementation-rules.md`.
**Tests**: Required by FR-013. Write or strengthen the isolated regression checks first, demonstrate the relevant defect, then implement and pass them within the same compiling work unit. Test-only intermediate work is not a completed task.
**Organization**: User-story outcomes; each checkbox includes implementation, fixtures/tests, documentation, formatting, and relevant validation.

## Format and path conventions

Checklist lines use `- [ ] Tnnn [USn] Description with exact repository-relative file paths`. `[P]` appears only for independently executable tasks with disjoint files and no incomplete dependencies; none are currently marked. Paths in task prose are relative to the repository root; design-document links resolve from this directory. Proposed files/test names are explicitly identified.

## Completion rules for every implementation unit

1. Follow `AGENTS.md` and the Ralph rules. Reuse existing package ownership, #381 formatting, `c8volt/ferrors`, `toolx`, and `testx`. No service workflow, public/domain schema, generated-client, dependency, flag, or unrelated wording changes. Keep renderer/command interfaces, callers, and tests compiling together.
2. Use isolated HTTP fakes, rejecting child-owned transports, temporary files, subprocesses, and real terminal fixtures only. Clear inherited configuration/profile/helper variables, use explicit test config, and prevent unexpected remote targets. Clear inherited Go build flags as in [quickstart.md](quickstart.md). No integration tags, live environment, cluster inspection, deployment, smoke workflow, or live cleanup.
3. **Diagnostic matrix D**: Exercise affected command execution with separate stdout/stderr and separate logger sink when configured. Require complete ERROR records, one final error, configured/inherited routing, plain/structured formats, activity compatibility, normal/verbose/quiet/WARN/ERROR modes, and no diagnostic stdout. Repeated multi-resource errors carry distinctive raw URL/method/body/credential/key markers: ordinary and verbose output on both streams/sinks must exclude them. DEBUG by flag and configuration independently of verbose retains redacted evidence; respect quiet/flag precedence. Assertions must detect a direct stderr print, raw aggregate exposure, or duplicate diagnostic. Do not rely on substring or renderer-only assertions.
4. **Mutation matrix M**: Decode exactly one JSON envelope and require EOF, preserving original class/exit and existing suppression policy, partial payloads, order, omission/null rules and submission/confirmation facts. Cover all-failed/no-item and partial failures, supported no-wait/quiet+machine/automation/auto-confirm controls, genuine writer failures with no second envelope, and accepted-but-unconfirmed work. Preserve supported keys-only qualification, zero bytes for no keys, successful/preview/no-change/abort behavior, exact human wording, INFO logger routing/suppression, and plain prompts. Real terminal stdin with separately captured stdout/stderr must prove applicable prompt/no-prompt routing, defaults, EOF/abort behavior, and configured/inherited destinations. Preserve sparse-page regressions where existing selection paths apply; do not add traversal to renderers.
5. In the same unit update its affected command source help metadata, relevant `README.md` / `docs/configuration.md` guidance, regenerate `docs/cli/` and `docs/index.md` with `env GOFLAGS= GOWORK=off make docs-content`, and review generated changes. Do not hand-edit generated docs or postpone story documentation to a final standalone task. Run targeted `gofmt` on touched Go files and `git diff --check`.
6. Trace each changed failure from existing service/facade conversion through view, logger, and exit; bootstrap starts at authentication rather than a facade. Review every changed direct print/error-string output boundary. Record actual checks and limitations in `specs/379-actionable-operational-errors/progress.md` during implementation, mark a task complete only after its relevant checks pass, and use Conventional Commits ending in ` #379` if committing. Context reading, progress, routine review and branch checks are responsibilities, not separate tasks. Inventory added mode declarations and apply the dedicated-file rule if a new lifecycle emerges.

## Phase 1: Setup (existing project)

No setup checkbox is needed: the Go/Cobra project, test harnesses, formatter, envelopes, and fixture infrastructure already exist. Do not create a framework or project initialization task.

## Phase 2: Foundational (existing prerequisites)

The #381 bounded formatter and existing service-owned execution/results are available. No blocking foundation implementation is necessary. Any narrowly shared helper adaptation belongs with its first story consumer and corresponding tests.

## Phase 3: User Story 1 — Understand failures without exposing credentials (P1, MVP)

**Goal**: Eager authentication bootstrap and XML retrieval use safe explanations through the selected command's configured logger.
**Independent test**: Controlled cookie startup/XML failures retain original exit behavior and safe ERROR routing/redaction across matrix D; successful XML and local-validation/migration controls remain intact.

- [ ] T001 [US1] Make bootstrap and XML failure reporting safe in `cmd/root.go`, `cmd/bootstrap_errors.go`, and `cmd/get_processdefinition.go`, with regression coverage in `cmd/bootstrap_errors_test.go`, `cmd/get_processdefinition_error_envelope_test.go`, and `cmd/root_api_diagnostics_test.go`; include affected source help, `README.md`, `docs/configuration.md`, generated docs, formatting, and targeted validation in this unit.

  First extend the existing execution fixtures with `TestOperationalErrorBootstrap` and `TestOperationalErrorXML` (proposed names). A genuine eager cookie-login transport failure with encoded credential-bearing URL evidence is required; a deferred OAuth refusal alone is insufficient. Reuse existing fakes and capture helpers.

  Attach local config/logger/activity/tenant context to the selected leaf before remote validation/initialization and retain that leaf through ordinary `Execute` bootstrap reporting. Preserve migration mode, useful local validation text, no-error-code policy, pre-context fallback, and repeated-invocation isolation. Apply an explicit bounded human override at affected typed remote/authentication boundaries, preserving the original wrapped error for machine evidence and exit. Use the existing #381 formatter; do not globally rewrite `handleCommandError`/`ferrors`.

  Replace raw XML retrieval-error handling with the established bounded override pattern. Preserve successful raw XML output, XML JSON/keys-only guards, cancellation/request-rate/fallback behavior, and genuine stdout-writing failures. Retain existing DEBUG redaction; edit `internal/services/httpc/diagnostics_redaction.go` only if new failing-login assertions expose a concrete gap, keeping its focused tests in this same unit.

  Canonical field constraints: preserve [data-model.md — Failure evidence and command context](data-model.md#failure-evidence-and-command-context), specifically `ResultEnvelope.outcome`, `ResultEnvelope.class`, `ResultEnvelope.command`, `ResultEnvelope.tenantContext`, `ResultEnvelope.payload`, `ResultEnvelope.detail`, `ResultDetail.message`, `ResultDetail.class`, and `ResultDetail.suggestion`; preserve the prepared-local-context invariants in that same section. No new model or schema is introduced.

  Apply matrix D and applicable machine/exit checks from matrix M. Include configured and inherited logger writers, structured/plain records, quiet/WARN/ERROR, both DEBUG activation paths, redaction, no duplicate final error, zero diagnostic stdout, unchanged request counts, cancellation/request-rate precedence and local/bootstrap fallback controls. Required test selection: `env GOFLAGS= GOWORK=off go test ./cmd -run 'TestOperationalError(Bootstrap|XML)|TestCommandErrorEnvelopeProcessDefinition|TestGetProcessDefinitionLifecycleSearchDiagnostics|TestBootstrap|TestAPIDiagnosticsCommand' -count=1`. Verify the proposed tests exist and are selected. Broaden only for concrete uncovered affected paths; conditional redaction changes also require targeted helper and consumer checks.

**Checkpoint**: US1 is independently usable and is the suggested MVP.

## Phase 4: User Story 2 — Trust failed and partially completed mutations (P1)

**Goal**: Incident and variable-update failures preserve authoritative partial results, error classification and submission facts, with one compact failure explanation.
**Independent test**: Mixed and complete failures return one failed JSON envelope with original exits; human failures remain a bounded aggregate ERROR across matrix D; successful/dry-run/no-change/prompt behavior passes matrix M.

- [ ] T002 [US2] Deliver one truthful mutation-failure reporting policy across incident resolution and both partial variable updates in `cmd/resolve_incident.go`, `cmd/update_processinstance.go`, `cmd/update_usertask.go`, `cmd/cmd_views_resolve.go`, `cmd/cmd_views_processinstance_update.go`, and `cmd/cmd_views_usertask_update.go`, with their execution/logger/terminal regressions, source metadata, `README.md`, relevant `docs/configuration.md`, regenerated docs, formatting and targeted validation in the same unit.

  First prepare the incident and both variable-update failing regressions described below. Then establish the existing failure-first envelope / one bounded non-JSON ERROR / original-error exit policy once, mechanically adapt all three consumers and their callers together, and validate the complete US2 result. Reuse the already implemented `cmd/update_element_variables.go` / `cmd/cmd_views_element_update.go` pattern and existing result-envelope, count and formatter primitives; do not build a new mutation framework or split repeated policy/fixtures into another task.

  **Incident consumer and its regression coverage**: Strengthen `cmd/resolve_incident_test.go` and `cmd/cmd_views_resolve_test.go`, adding `TestOperationalErrorIncident` (proposed name). Replace the old regression expectation that a failed no-wait mutation returns `accepted`. Pass the original operation error into rendering; select a failed envelope with partial results before no-wait/success branches. Remove synthetic renderer operation errors; return actual output failures only. Preserve original error classification even when results are empty or all returned items look successful. Keep dry-run/no-submission outcomes truthful, retain original evidence, and never invoke another envelope renderer after a result write.

  Use one bounded aggregate ERROR through the configured command logger on non-JSON failure and safe known lifecycle facts for any human details. Preserve exact established success/skip/preview behavior. Matrix D and matrix M apply in full, including fail-fast, non-generic errors, dry-run lookup failure, skipped/no-op, no-wait, single-envelope EOF, writer failure, INFO suppression and applicable terminal controls.

  Canonical field constraints from [data-model.md — Incident resolution](data-model.md#incident-resolution): `ResolutionResults.operation`, `ResolutionResults.items`, `ResolutionResults.total`, `ResolutionResults.submitted`, `ResolutionResults.confirmed`, `ResolutionResults.skipped`, `ResolutionResults.failed`, `ResolutionResults.dryRun`, `ResolutionResults.mutationSubmitted`, `ResolutionResult.incidentKey`, `ResolutionResult.processInstanceKey`, `ResolutionResult.mutationAccepted`, `ResolutionResult.status`, `ResolutionResult.confirmationStatus`, `ResolutionResult.statusCode`, `ResolutionResult.message`, `ResolutionResult.error`, `ResolutionResult.dryRun`, `ResolutionResult.mutationSubmitted`, `ResolutionResult.wouldResolve`, `ResolutionResult.incidentState`, and `ResolutionResult.incident`. Shared envelope/detail constraints are [data-model.md — Failure evidence and command context](data-model.md#failure-evidence-and-command-context): `ResultEnvelope.outcome`, `ResultEnvelope.class`, `ResultEnvelope.command`, `ResultEnvelope.tenantContext`, `ResultEnvelope.payload`, `ResultEnvelope.detail`, `ResultDetail.message`, `ResultDetail.class`, and `ResultDetail.suggestion`.

  Keep unrelated process-instance incident-resolution behavior unchanged. Its existing checks are compatibility controls, not additional production scope.

  **Variable-update consumers and their regression coverage**:

  First strengthen `cmd/update_processinstance_outcomes_test.go`, `cmd/update_usertask_error_test.go`, `cmd/update_usertask_output_test.go`, `cmd/update_processinstance_terminal_test.go`, and `cmd/update_usertask_terminal_test.go`, adding `TestOperationalErrorProcessVariables` / `TestOperationalErrorUserTaskVariables` (proposed names). Retain both commands' original failed envelopes and all partial evidence; after non-JSON rendering, log one bounded aggregate ERROR then exit by the original operation error. Handle no-item failure safely as well. Genuine output-writing failures must not cause a second envelope or replace an existing operation classification.

  Replace failure-branch raw per-item error/message interpolation with known statuses/counts and safe verbose lifecycle facts. Build shared mechanical grouping once where justified, leaving wording in area view files. Apply existing aggregate bounds and #381 reason fallback; do not parse per-item error strings or add fields to recover missing typed evidence. Keep accepted-vs-confirmed populations accurate and task outcomes distinct from shared physical scopes. Preserve success/preview/no-change output and each command's existing key qualification.

  Canonical constraints from [data-model.md — Process-instance variable updates](data-model.md#process-instance-variable-updates): `ProcessInstanceVariableUpdateResults.selection`, `ProcessInstanceVariableUpdateResults.items`, `ProcessInstanceVariableUpdateResult.key`, `ProcessInstanceVariableUpdateResult.status`, `ProcessInstanceVariableUpdateResult.mutationAccepted`, `ProcessInstanceVariableUpdateResult.confirmationStatus`, `ProcessInstanceVariableUpdateResult.statusCode`, `ProcessInstanceVariableUpdateResult.message`, `ProcessInstanceVariableUpdateResult.error`, and `ProcessInstanceVariableUpdateResult.variables`. From [data-model.md — User-task variable updates and scopes](data-model.md#user-task-variable-updates-and-scopes): `UserTaskVariableUpdateResults.items`, `UserTaskVariableUpdateResult.key`, `UserTaskVariableUpdateResult.status`, `UserTaskVariableUpdateResult.mutationAccepted`, `UserTaskVariableUpdateResult.confirmationStatus`, `UserTaskVariableUpdateResult.message`, `UserTaskVariableUpdateResult.error`, `UserTaskVariableUpdateResult.variables`, `UserTaskVariableUpdateResult.scopes`, `ScopeVariableUpdateOutcome.scopeKey`, `ScopeVariableUpdateOutcome.names`, `ScopeVariableUpdateOutcome.status`, `ScopeVariableUpdateOutcome.accepted`, `ScopeVariableUpdateOutcome.statusCode`, `ScopeVariableUpdateOutcome.message`, and `ScopeVariableUpdateOutcome.error`. Shared envelope/detail constraints are [data-model.md — Failure evidence and command context](data-model.md#failure-evidence-and-command-context): `ResultEnvelope.outcome`, `ResultEnvelope.class`, `ResultEnvelope.command`, `ResultEnvelope.tenantContext`, `ResultEnvelope.payload`, `ResultEnvelope.detail`, `ResultDetail.message`, `ResultDetail.class`, and `ResultDetail.suggestion`.

  Apply matrix D and M to both commands, including seeded repeated backend failures, original exits, no-wait/accepted confirmation failures, fail-fast skips, shared scopes, successful/no-change/dry-run INFO routing/suppression, quiet+JSON and supported keys-only/confirmation combinations, and real terminal prompts/no-prompt completion. Validate with `env GOFLAGS= GOWORK=off go test ./cmd -run 'TestOperationalError(Incident|ProcessVariables|UserTaskVariables)|TestResolveIncidentCommand|TestRenderIncidentResolution|TestUpdateProcessInstanceOutcome|TestUpdateUserTaskPartial|TestUpdateUserTaskFunctionalAndHTTPDiagnostics|TestUpdateUserTaskOutputModes|TestUpdateProcessInstanceTerminal|TestUpdateUserTaskTerminal' -count=1`; include affected view tests when changed.

**Checkpoint**: US2 failures are truthful and actionable without requiring DEBUG.

## Phase 5: User Story 3 — List and export embedded resources offline (P2)

**Goal**: Local embedded operations do not decode/validate unrelated remote settings or initialize remote services; local behavior stays intact.
**Independent test**: Both commands succeed with unavailable authentication and invalid remote-only base/profile/environment settings, with zero service initialization/requests, preserved selection/export bytes, and remote-command validation controls.

- [ ] T003 [US3] Make `embed list` and `embed export` fully local through `cmd/cmd_checks.go`, `cmd/root_config.go`, `cmd/embed_list.go`, `cmd/embed_export.go`, and a scoped resolver in proposed `config/local.go` reusing `config/config.go` primitives; include config/command regressions, local help/docs, formatting and integrated validation.

  First add `TestResolveEffectiveLocalConfig` in proposed `config/local_test.go` and `TestOperationalErrorLocalEmbed` in `cmd/embed_test.go` (proposed names), extending `cmd/completion_test.go`, `cmd/bootstrap_errors_test.go`, and existing embed export/list tests. Decode only consumed local fields before remote-only values can fail; reuse existing binding/profile/configured-key/normalization primitives and leave full `ResolveEffectiveConfig` behavior unchanged. Bypass only exact canonical leaf paths; export retrieves local config/logger instead of `NewCli`. Retain migration/fallback behavior and avoid stale initialized services across repeated invocations.

  Cover missing/unavailable/invalid auth/API/HTTP and remote-only backoff/paging settings in base, selected and inactive profiles, and environment, including malformed numeric inputs that currently fail before root bypass. Retain config parse failures, unknown profiles, local flag syntax, logging validation, source precedence, omitted version defaults and explicit empty/unsupported version rejection. Preserve version-family listing/`--all`, explicit cross-version names/globs, sorting/no-match handling, destination errors, force/overwrite controls, export bytes and summary. Prove zero remote service/facade construction, auth requests, gateway requests and version probes; keep `embed deploy` and other remote commands as full-validation controls. Never swallow arbitrary resolver errors or mutate the configuration source.

  Canonical constraints from [data-model.md — Local configuration projection](data-model.md#local-configuration-projection): `Config.Config`, `Config.ActiveProfile`, `Config.Profiles`, `Config.Log`, `App.CamundaVersion`, `Log.Level`, `Log.Format`, `Log.WithSource`, `Log.WithRequestBody`, `App.Automation`, and `App.NoErrCodes`. From [data-model.md — Local embedded-resource selection](data-model.md#local-embedded-resource-selection): conceptual `EmbeddedResourceSelection.version`, `EmbeddedResourceSelection.paths`, `EmbeddedResourceSelection.names`, `EmbeddedResourceSelection.patterns`, `EmbeddedResourceSelection.outputBase`, and `EmbeddedResourceSelection.overwrite`; do not create a new production model for these input descriptions.

  Apply matrix D to local failures and verify established local selected-format output and INFO summary routing/suppression in plain/structured logging. Update `README.md`, `docs/configuration.md`, `cmd/embed_list.go` / `cmd/embed_export.go` metadata and regenerate docs in this unit. Targeted validation: `env GOFLAGS= GOWORK=off go test ./config -run 'TestResolveEffectiveLocalConfig|TestResolveEffectiveConfig|TestResolveRequestRate|TestLog|TestAppNormalize' -count=1` then `env GOFLAGS= GOWORK=off go test ./cmd -run 'TestOperationalErrorLocalEmbed|TestEmbed|TestBypassRootBootstrap|TestCompletion|TestBootstrapMigration' -count=1`. After targeted checks pass, run `env GOFLAGS= GOWORK=off make test` once against verified untagged isolated targets: integrated root/context and config changes affect multiple command families. Reuse still-valid earlier checks rather than rerunning each story without cause; record actual coverage in `specs/379-actionable-operational-errors/progress.md`.

**Checkpoint**: US3 local operations work offline and remote commands retain required initialization.

## Phase 6: Polish & Cross-Cutting Concerns

No separate polish checkbox is needed. Documentation/generation, formatting, error-boundary review, relevant compatibility coverage and progress evidence are completion requirements of each task. The integrated race run belongs to T003's shared config/root outcome, not an isolated test-only work unit.

## Dependencies & Execution Order

Functional story dependencies: no new foundation is required and stories have independent acceptance paths. Delivery order is US1 (MVP), then US2, then US3. T002 handles all US2 consumers together, without a separate incident-to-variable handoff. T003 runs after earlier stories for integrated validation and serialized root/docs changes.

```text
Existing #381 formatter + current services/results
  → T001 [US1: bootstrap + XML]
  → T002 [US2: incident + paired variable failure reporting]
  → T003 [US3: local embeds + integrated regression]
```

No task adds a backend algorithm or execution lifecycle. Each unit begins with its failing checks and ends compiling with targeted validation, formatting and docs complete.

## Coverage mapping

| Requirements / criteria | Owning task(s) |
| --- | --- |
| FR-001–FR-004; SC-001–SC-002 | T001; D also applies to T002–T003 |
| FR-005–FR-009; mutation portions FR-012; SC-003–SC-004 | T002 |
| FR-010–FR-011; SC-005 | T003 |
| FR-012–FR-014; SC-006 | Each task's relevant regression/docs obligations; integrated regression in T003 |

## Parallel opportunities and examples

No checkbox is marked `[P]`: tasks share command globals/test fixtures, `README.md`, generated references, and root/config touchpoints. Do not create extra tasks for hypothetical parallelism.

- **US1 example**: Investigate cookie startup and XML fixtures independently, then implement/test the single T001 outcome serially; concurrent root/test-global mutations are not supported.
- **US2 example**: Inspect incident and variable payloads independently, then execute the single T002 work unit with shared error/render/exit policy and serialized docs updates; do not split tests from implementation.
- **US3 example**: Compare local/full resolver inputs and export-selection fixtures independently, then complete T003's resolver and its two consumers together. A resolver-only or bypass-only intermediate task would not deliver offline execution.

## Implementation strategy

1. Deliver T001 as the independent MVP: safe cookie bootstrap and XML errors with routing/redaction tests and docs.
2. Deliver T002 as one US2 work unit; preserve one operation-error-aware reporting policy across all named mutation commands.
3. Deliver T003 with local projection plus both consumers and remote controls, then the integrated isolated race suite.
4. Update evidence only for checks actually performed. No deployment, live service validation, commit, or Ralph launch is part of task generation.

## Generation validation

Final list after mandatory consolidation: 3 unchecked tasks (US1: 1, US2: 1, US3: 1). Setup/foundation/polish contribute zero artificial tasks. All requirements and constrained field definitions retain explicit owners. All checklist lines have sequential IDs, story labels and repository file paths. Adjacent and nonadjacent merges were reviewed; the original-to-final mappings are recorded in the consolidation review. Cross-story boundaries are retained under the explicit single-story Ralph execution rule. See [consolidation-review.md](consolidation-review.md) for the obligation mapping and retained-boundary evidence.
