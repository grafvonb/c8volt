# Implementation Plan: Process-Scoped Job Selection

**Branch**: `384-job-process-filters` | **Date**: 2026-12-11 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/384-job-process-filters/spec.md`, including the accepted discovery-time membership clarification.

## Summary

Extend `get job` and selector-based `update job --complete` with matching process-scope selectors. Compile process definition ID/key directly to native job filters. Resolve definition version/tag through definition metadata when those are the only additional selectors; discover process instances only when supplied predicates need instance data. Combine every applicable native restriction, any discovered instance membership, and existing job predicates with AND, then freeze completion targets before approval. An authoritative empty upstream selection performs no job query, prompt, or mutation; a direct native query proves no work by exhausting job discovery. Execution retains existing job checks without re-evaluating instance filters or re-resolving definition metadata.

Use a version-neutral coordinator in `internal/services/job`, composed with the existing job, process-definition, process-instance, and incident APIs. Add optional typed scope inputs, a shared route classifier and detached preparation evidence, retain existing service method signatures, and map native definition ID/key equality or key-set filters plus any nonempty instance set in each version's generated `JobFilter`. Keep ordinary single `--pi-key` and unscoped paths unchanged. [Research](research.md) records the code evidence and rejected alternatives.

## Technical Context

**Language/Version**: Go 1.26.0; repository toolchain directive `go1.26.10`.

**Primary Dependencies**: Existing Cobra/pflag command plumbing, slog command logger, public facade options/error conversion, conditional definition/instance discovery, common service helpers, and generated Camunda 8.8/8.9/8.10 clients. No dependency upgrade, new runtime dependency, or generated-client changes.

**Storage**: Invocation-local copied selection/proof values only. No persisted plans, cache, database, or approval token.

**Testing**: Go unit tests, testify, generated-client fakes/test-owned HTTP servers, existing isolated subprocess and real-terminal helpers in `testx`. The planning invocation uses document/link/whitespace checks only.

**Target Platform**: Existing cross-platform CLI/library platforms; retain the repository's platform-specific terminal test support and skips.

**Project Type**: CLI and public Go facades with version-neutral service coordination and explicit versioned adapters.

**Performance Goals**: Zero process-instance discovery for definition ID/key-only and explicit instance-key requests. Version/tag-only requests use one exhaustive definition traversal, also with zero instance discovery. Requests with instance-dependent predicates use at most one exhaustive instance-selection pass, then one ordered job traversal; no per-instance job fan-out. Build membership indexes only for actual key restrictions. Job caps count retained unique jobs, not pages or instances. No new latency SLA is inferred from this safety feature.

**Constraints**: Shared route selection must depend on normalized supplied predicates, not merely the presence of a scope object. All required definition/instance discovery precedes completion approval and mutation; resolved empty differs from absent restriction. Preserve tenant/configuration/options, normal/verbose diagnostic bounds, single-envelope machine output, mode precedence, and no-scope behavior. Memory/request space grows with discovered membership and job evidence. Backend request-size rejection fails explicitly with no mutation; there is no silent cap, widening, or undocumented chunking.

**Scale/Scope**: Two commands, seven process-filter families plus explicit instance-key sets, three version adapters. Cover multiple/sparse/duplicate pages and existing 1,000-job isolated acceptance fixtures where applicable. Scale fixtures prove selection/accounting, not a real-engine throughput claim.

## Constitution Check

*Gate evaluated before research and re-evaluated after Phase 1 design.*

| Principle / repository rule | Before research | Post-design evidence |
| --- | --- | --- |
| I. Operational proof | PASS: retain existing completion lifecycle and honest outcomes | PASS: frozen membership, per-job rechecks, one-shot submission/reconciliation and accepted-versus-confirmed reporting; [selection contract](contracts/selection.md) |
| II. CLI-first, script-safe | PASS: extend existing commands and supported formats | PASS: state names, key exclusions, caps, empty modes and exits specified in [CLI contract](contracts/cli.md); unsupported completion keys-only remains unsupported |
| III. Proportionate validation | PASS: planning is documentation-only | PASS: isolated focused tests and regression anchors in [quickstart](quickstart.md); full race suite justified for shared query/completion changes only during implementation |
| IV. Documentation matches behavior | PASS: metadata/README/generated docs required | PASS: update source help/examples and README with handler bypass and separate selections; regenerate through `make docs-content` during implementation |
| V. Small repository-native changes | PASS: existing selection and completion mechanisms identified | PASS: shared native-first classifier, existing definition/instance discovery only as needed, native ID/key/set filters, no new framework or client generation |
| Layer ownership and command cohesion | PASS: no CLI/facade backend loops | PASS: shared flags/parser in a focused command support file; service coordination and batch execution remain below facades |
| Isolated testing boundary | PASS: no live environment requirement | PASS: no cluster probing, service provisioning, deployments, or live resource mutation/cleanup in any acceptance gate |
| Issue identity and task cohesion | PASS: issue #384 branch and directory reused | PASS: implementation outcomes include their models, adapters/test doubles, tests, formatting and checks together; no context-reading or speculative parallelization tasks |

No gate violations or unresolved design clarifications remain. The keys-only interpretation preserves existing per-command contracts rather than adding a mutation output mode. This plan does not amend the feature's accepted clarification.

## Project Structure

### Documentation (this feature)

```text
specs/384-job-process-filters/
├── spec.md
├── checklists/requirements.md
├── plan.md
├── research.md
├── data-model.md
├── contracts/
│   ├── cli.md
│   ├── facade.md
│   └── selection.md
└── quickstart.md
```

`tasks.md` is produced by `$speckit-tasks`, not this planning command.

### Source Code (repository root)

The following layout identifies existing ownership and proposed focused files; it is not a claim that implementation files already exist.

```text
cmd/
├── get_job.go                       # construction and ordinary read dispatch
├── update_job.go                    # construction and ordinary/scalar dispatch
├── update_job_request.go            # action/input exclusions
├── update_job_batch.go              # existing prepare/confirm/execute lifecycle
├── job_process_scope.go             # new shared flag registration and typed parsing
├── cmd_views_job.go                 # final formatting
├── cmd_views_job_logging.go         # existing bounded diagnostic formatting
└── *_job*test.go                    # command, logger, subprocess and terminal checks
c8volt/
├── client.go                        # wire existing service instances
└── job/
    ├── model.go                     # additive scope request fields
    ├── process_scope.go             # new mechanical mapping and copied proof attachment
    ├── client.go
    ├── completion.go
    └── convert.go
internal/
├── domain/
│   ├── job.go
│   ├── job_completion.go
│   ├── processdefinition.go          # internal exhausted/stopped discovery evidence
│   └── job_process_scope.go         # new input/proof values
└── services/
    ├── job/
    │   ├── process_scope.go         # new native-first classification/composition/resolution
    │   ├── scoped_search.go         # new read/count visitor policy, no HTTP mechanics
    │   ├── completion/              # existing prepare, matches and execution validation
    │   └── v88/, v89/, v810/        # native definition/instance filters and internal job facts
    ├── processdefinition/           # reuse version/tag discovery; require proven exhaustion
    ├── processinstance/             # discover only for instance-dependent predicates
    ├── incident/                    # reuse existing incident lookup dependencies
    └── common/                      # reuse existing page, error and transport helpers
testx/                              # reuse existing isolated subprocess/terminal helpers
README.md
docs/cli/                           # generated from command source during implementation
```

**Structure Decision**: Extend existing packages and use dedicated support/coordinator files for new cohesive behavior. Do not copy process-discovery loops into `cmd`, public facades, or versioned job adapters. Existing process flag helpers may be factored into explicit-value pure helpers where necessary, retaining wrappers and behavior for `get pi`; do not bind both commands to shared mutable flag globals.

## Phase 0 — Research Decisions

Completed [research.md](research.md) resolves service composition, public conversion ownership, native definition ID/key availability, route classification, conditional complete discovery, deterministic scoped ordering, empty proof validation, output support, and version constraints. Generated clients for all three versions already expose definition ID/key filters and response facts; current job adapters omit them. No live service was used to establish these contracts.

## Phase 1 — Design

### Input normalization and command integration

- Add an optional scope to job search and completion-selection requests. Scope is either normalized explicit instance keys or process filter/local-filter values. Absence preserves legacy behavior; searched empty membership is never represented by absence.
- Register identical process selectors for both commands through command-local flag sets. Preserve `--state`/`-s` for jobs and use `--pi-state` for instances. Keep `-b`, existing process-selector dependencies, relative-date boundaries, variable grammar, and version constraints.
- Parse repeated/comma-separated `--pi-key` values. A single canonical key retains the original singular job filter and no instance read; multiple keys create an explicit membership scope, also without instance reads. Reject mixing instance keys with process search predicates, and explicit job keys/stdin with either selector form.
- Count a genuinely qualifying process selector as sufficient for keyless completion even with no job-specific predicate. Controls alone, empty inputs, and a neutral `--pi-state all` alone do not authorize an otherwise unqualified completion. This preserves the existing ban on unqualified completion; it does not prohibit ordinary unfiltered reads.
- Keep process flags out of scalar retry/timeout/failure/error actions. Extend every selector-detection/exclusion path, capability metadata and parser tests. Reuse pure variable/date validation while reporting process-state errors as `--pi-state` errors.

### Service composition and scoped search

- Compose `jsvc.NewWithProcessScope(rawJobs, pdAPI, piAPI, incAPI, ...)` in existing root service assembly, reusing already-created services. Existing constructors/legacy delegation remain valid. Missing dependencies are checked only for the selected route: a direct native job query must not require definition, instance, or incident APIs. Raw adapters reject unresolved discovery-requiring inputs rather than dropping predicates.
- Introduce one shared pure classifier/compiler used by reads, counts and completion preparation. Validate original selector dependencies, values, tenant and version capabilities before selecting a route. Do not copy backend request semantics into commands or facades.

| Supplied normalized selectors | Route and required work |
| --- | --- |
| No new scope | Existing delegation/order/count behavior unchanged. |
| BPMN process ID (`-b` / `--bpmn-process-id`) and/or definition key (`--pd-key`), subject to existing mutual exclusions | Map to job `processDefinitionId` / `processDefinitionKey` equality; zero definition/instance/incident lookups or existence probes. |
| Explicit instance keys | Existing singular equality or native instance-key `$in`; no parent lookup/discovery. |
| Definition version/tag without instance-dependent predicates | Exhaust definition search using existing BPMN ID/version/tag semantics, then use native job definition-key equality/`$in`; zero instance discovery. |
| Any real instance state/business-ID, dates, variables, parent/root/child/orphan or incident predicate (with or without definition selectors) | Exhaust existing process-instance selection with all original process predicates; push native definition ID/key into the job query as well and AND with discovered instance keys. No separate definition traversal is required when the instance search already evaluates version/tag. |

- Treat neutral defaults such as `--pi-state all` as no residual instance predicate, not a reason to enumerate instances. Preserve the existing completion qualification guard. A supported selector without a semantics-preserving native equivalent takes the instance route; never silently drop it or infer job business ID/time/state fields are equivalent to instance properties.
- Resolve version/tag-only criteria with `processdefinition.SearchProcessDefinitionsPages` at zero limit, initial page and no stopping visitor. Do not use the single-page `SearchProcessDefinitions` or a latest-only shortcut. Require explicit proof of valid exhausted continuation, unique matching definition keys and original tenant; strengthen the existing helper narrowly where needed because its current empty/no-cursor early return and repeated/nonadvancing cursors do not establish completeness. A failure or unprovable continuation is a preparation failure, not empty success or a partial definition-key set. An exhausted empty definition selection short-circuits without instance or job requests.
- Only the instance route builds the existing process search request with all original filter/local-filter values, zero limit and initial page, default discovery page size, no incident-index optimization and no interactive visitor. Require `ResolveProcessInstanceSelection` to finish exhausted with original tenant/options. Exhausted empty instance membership short-circuits without a job query.
- Compile direct native constraints without upstream I/O; resolve any necessary upstream evidence once per high-level search/count/preparation. The low-level single-page API classifies/resolves once per standalone call; it is not a reusable frozen approval or cross-call cache.
- Map `ProcessDefinitionId`, `ProcessDefinitionKey`, advanced definition-key `$in`, and instance-key equality/`$in` explicitly in `v88`, `v89` and `v810`. Apply defensive native-predicate checks, any actual instance-membership restriction, and existing tenant checks to returned rows before accounting. Never turn an empty definition/instance key set into an omitted restriction or retry with a broader query.
- Map generated job definition ID/key response facts into domain-only fields for defensive filtering and per-job execution checks. Preserve 8.10 nullable facts as absent; when a supplied native predicate cannot be verified because its required fact is missing/malformed, fail preparation explicitly. Freeze needed candidate facts in internal copied evidence; do not add fields to existing public job/candidate/outcome JSON payloads for this correction.
- Scoped reads wrap the existing service-owned page visitor: pass no raw job limit to the underlying traversal; accumulate unique retained keys, trim only after every native/job/membership predicate, preserve raw continuation, compute selected cumulative counts, and stop at the final cap or existing explicit read-paging stop. Return the coordinator's selected aggregate. Scoped count uses exhausted unique traversal and ignores raw exact totals after defensive checks. Existing unscoped search/count methods retain their paths.
- New scoped reads and completion request ascending numeric `jobKey`, so equivalent caps select the same keys over unchanged fixtures. Read paging remains UI policy; an operator's explicit early paging stop never supplies completion proof.

### Completion preparation, freezing, and execution

- Classify/compile native constraints and resolve only the upstream evidence required by that route before delegating existing versioned batch preparation. Retain the strategy, original scope, compiled native predicates and optional resolved definition/instance sets in detached internal evidence; do not convert selected jobs into explicit-key mode. Native-only requests have no discovered-instance set or process-discovery proof.
- Extend qualification, normalization, `searchQuery`, `Matches`, snapshot copying, domain job-response mapping, and prepared-plan validation together. A genuine native definition restriction is a qualifying predicate without an instance set; version/tag resolution and explicit instance keys also qualify. Preserve original job predicates and compiled native definition constraints for pre-submission checks.
- Exhausted empty upstream definition or instance selection produces a complete empty batch with existing `exhausted` reason, zero job pages/observations/candidates and stage-specific validated discovery proof. Permit the zero-page exception only for proven exhausted empty upstream membership with matching request/tenant, no cap-reached claim and zero jobs. Direct native, explicit instance-key and unscoped selections still need actual exhausted job-page evidence to report no work; fabricated upstream proof and incomplete/edited evidence remain invalid.
- Native and nonempty resolved routes use the existing complete job traversal and frozen candidate accounting. Required definition/instance discovery, predicate evaluation or job preparation failures/cancellation return incomplete evidence and zero mutations/confirmation. There is no discovery-based widening or cross-route fallback after a failure.
- Execution validates detached route/constraint evidence and frozen candidate ownership, then retains existing original-key rechecks, tenant/job predicates, payload checks, workers/fail-fast, one-shot submission, reconciliation and no-wait. Recheck native definition constraints from the job response and resolved key sets from frozen evidence. If instances were discovered, keep that membership frozen; native-only routes freeze selected jobs and their observed owners without enumerating other instances. `ExecutionPorts` gains no definition/instance/incident lookup dependency. Later instance-state/variable changes and version/tag metadata changes do not trigger upstream re-resolution, preserving clarification A.

### Output and documentation

Preserve each command's existing formats and restrictions. Read keys-only empty output has zero bytes; completion keys-only remains rejected before requests. Empty JSON uses the existing command payload and exactly one envelope; no synthetic report entries or invented submissions. Preserve preview `candidates: []`, execution `outcomes: []`, omitted alternative collections, original error classification and exits.

Use existing job views for selected results, command-context logger helpers for diagnostics and mutation/dry-run/verbose summaries, and plain configured stderr for prompts. Add bounded process-selection context to existing summaries only where useful; do not print discovered keys or raw transport chains by default. Scope provenance is an optional nested selection field for new inputs; internal resolved proof is not serialized. Existing top-level schemas and unscoped wire output remain unchanged.

Update command metadata/help/examples and README with filter parity, state distinction, AND semantics, explicit-key alternatives, no-work/failure behavior, handler bypass, frozen discovery-time membership, and separate inspection/update matching sets. Regenerate CLI docs through `make docs-content`; never hand-edit generated files.

### Implementation outcome boundaries for task generation

1. Establish additive input/strategy/proof values, mechanical facade conversion, shared classifier, dependency wiring, qualification and native definition/instance filter plus internal response-fact mapping together with required test-double updates and focused tests. Keep affected interfaces and implementations compiling in the same unit.
2. Deliver native-first scoped read/count selection, definition resolution or instance discovery only when required, proof of exhaustive upstream traversal, unique caps/order and empty/error behavior with fake-backed service and facade tests. Do not build a single-instance mechanism and later replace it for collections.
3. Integrate the same selection evidence into completion prepare/execute, including zero-job-page proof and frozen-membership checks, with service/facade mutation-count and copy/invariant tests.
4. Expose both commands through shared flags/parser and existing lifecycles, with basic output/logging/empty/failure/terminal coverage plus source metadata, README and regenerated CLI docs in the same behavior unit.
5. Close remaining cross-command/version/scale regression coverage and required shared-runtime race checks, including affected definition search/watch regressions. Do not duplicate already-passing checks solely to commit or track progress.

These are planning boundaries, not `tasks.md`. Task generation must review adjacency: model/adapter changes are kept together for compilation, while service read behavior, mutation proof, and CLI exposure have distinct independently verifiable results. Context reading, branch checks, formatting, routine review and progress tracking belong within each implementation unit. Any further split must preserve a compiling outcome and necessary tests; no split exists solely to enable hypothetical parallel work.

## Validation Strategy

The runnable guide is [quickstart.md](quickstart.md). Start with targeted tests for the changed layer, then expand once for shared service/completion blast radius. Use only mocks and test-owned fake servers with isolated subprocess/terminal execution. Inspect test tags/helpers and inherited flags/configuration before running them. No live target discovery, setup, BPMN deployment, environment mutation or cleanup is authorized or required.

Required coverage includes all filter families and versions; native definition ID/key equality and set mapping, internal nullable response facts, route equivalence and exact zero-upstream-request assertions for direct paths; local scope exclusion; process-only qualification; duplicates/sparse pages; capped read/update parity and totals; authoritative empty versus incomplete discovery; unchanged singular/unscoped modes; frozen instance membership with retained job checks; partial failures; machine EOF/schema rules; configured/inherited logger routing and suppression; repeated distinctive transport markers and redacted DEBUG; real-terminal empty and nonempty prompt cases.

For shared query values, root dependency wiring, page selection and completion concurrency, run the full race-enabled `make test` after focused checks, with inherited tags/profile overrides removed and the default package scope verified. This is justified by runtime blast radius, not by planning or committing. This planning invocation runs no Go tests or documentation generator because executable/source behavior has not changed.

## Requirement Coverage

| Requirement | Design / acceptance coverage |
| --- | --- |
| FR-001 | One scoped selection policy and ascending order; read/preview parity, capped and uncapped. |
| FR-002 | Shared BPMN ID/`-b` syntax and validation; native `processDefinitionId` with zero instance requests. |
| FR-003 | Native ID/key first, definition-only version/tag resolution, instance discovery only for residual predicates; existing filter semantics/version coverage. |
| FR-004 | Canonical explicit instance-key sets, OR membership, job AND predicates, duplicates and input exclusions. |
| FR-005 | Separate `--pi-state` and job `--state`/`-s`, default all and version-aware validation. |
| FR-006 | Native definition and optional key-set restrictions AND job/membership/tenant checks, then final unique-job caps. |
| FR-007 | Exhaust any required definition/instance selection; direct routes exhaust jobs only; sparse/raw continuation and unique counts preserved. |
| FR-008 | Copied route/evidence, no mutation before complete selection, frozen optional instance membership and native/job/owner rechecks. |
| FR-009 | Central selector detection rejects job keys/stdin and non-completion action conflicts. |
| FR-010 | Nil-scope delegation, unchanged singular pi-key/no parent reads, scalar/explicit/unscoped regressions. |
| FR-011 | Existing per-command empty view/schema/quiet behavior; zero-byte read keys and unchanged completion keys rejection. |
| FR-012 | Empty proof prevents job queries where possible, mutation/prompt counts zero, accurate preview/no-wait output. |
| FR-013 | Existing error conversion/views/logger/exit path, one-envelope EOF, stream/configuration/redaction assertions. |
| FR-014 | Existing completion execution ports, concurrency/fail-fast/reconciliation/abort/no-wait and outcome accounting. |
| FR-015 | Command source metadata, README and generated docs with handler bypass and independent selection warnings. |
| FR-016 | Isolated layered, command, logging, version, scale and genuine-terminal acceptance matrix; no live validation. |

SC-001 is proved by exclusion/zero unrelated writes; SC-002 by parity/counts; SC-003 by sparse/duplicate/cap discovery; SC-004 by no-op mode/terminal checks; SC-005 by injected preparation failures; SC-006 by the isolated active-instance/CANCELING-listener scenario; SC-007 by no-scope regressions; SC-008 by help/example review. The detailed scenario matrix is in [contracts/selection.md](contracts/selection.md).

## Complexity Tracking

No constitutional exceptions are required. One shared classifier/coordinator selects the smallest semantics-preserving native or discovery route below the facade. Reuse process-definition paging for version/tag-only selectors, with narrowly scoped completeness checks rather than an instance scan or a second paging engine. Native equality/set filters avoid fan-out/merge infrastructure. Copied route-specific proof distinguishes native restrictions with no instance set from genuinely exhausted empty upstream selection. Large-set chunking, persisted snapshots, global sorting changes and new mutation modes are intentionally excluded.
