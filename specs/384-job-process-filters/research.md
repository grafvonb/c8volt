# Research: Process-Scoped Job Selection

**Date**: 2026-12-11
**Feature**: [spec.md](spec.md)
**Method**: Static repository research, including separate selection and completion research agents. No runtime tests, live services, cluster discovery, external documentation claims, or mutations were used.

## 1. Prefer native job filters; discover instances only for residual predicates

**Decision**: A shared classifier first compiles BPMN process ID / definition key into native `JobFilter.ProcessDefinitionId` / `ProcessDefinitionKey` equality. Such requests need zero definition, instance or incident lookups. Definition version/tag without instance predicates resolves definition keys (Decision 9). Only real instance-state/business-ID/date/variable/relationship/incident predicates use `internal/services/processinstance.ResolveProcessInstanceSelection`, collection cardinality, an uncapped request (`Limit=0`), and no stopping visitor. Require exhausted discovery before using instance keys and retain native ID/key restrictions in mixed job queries.

**Rationale**: All three checked-in generated clients already expose definition ID/key job filters, so these predicates do not require enumerating their instances. `internal/services/processinstance/search.go` already owns relationship, orphan, direct-incident, variable, duplicate, and sparse-page behavior when instance data is actually required. `selection.go` retains completion and tenant evidence. The command's old local helpers are not the orchestration boundary to reuse. Normal process discovery plus existing local filters covers the required selection semantics without the optional incident-index shortcut.

**Alternatives considered**: Discovering instances for every process scope adds avoidable calls, permissions and failure points. CLI/facade discovery violates layering and duplicates read/update behavior. A new process-discovery engine duplicates existing correctness work. Copying the CLI incident-index optimization introduces unnecessary routing constraints.

**Evidence**: `internal/domain/processinstance.go`, `internal/domain/processinstance_selection.go`, `internal/services/processinstance/{search,selection}.go`, `cmd/get_processinstance_{filtering,search,validation}.go`.

## 2. Compose existing services below the facade

**Decision**: Add a version-neutral job coordinator/decorator in `internal/services/job`, constructed with the already-created job, process-definition, process-instance, and incident APIs. Wire it in `c8volt/client.go` before exposing the job facade. Keep existing service constructors and API method signatures; extend request values additively. Check only dependencies needed by the selected route: native definition ID/key and explicit instance-key routes must work without definition/instance/incident APIs. A route missing a required dependency fails explicitly.

**Rationale**: The root client already constructs all required services with the same configuration, HTTP client, and logger. Dependency wiring is mechanical; discovery and selection stay in the internal coordinator. `processinstance` does not import the job service, so this composition introduces no internal package cycle. Requests without new scope retain their original delegation path.

**Alternatives considered**: Constructing another process/incident stack per job call adds unnecessary setup. Public-facade coordination violates the thin-facade rule. New top-level service methods would multiply API/test-double changes without improving the contract.

**Evidence**: `c8volt/client.go`, `internal/services/job/{api,factory}.go`, `c8volt/job/{client,completion}.go`.

## 3. Map native definition filters, sets and response facts

**Decision**: Add compiled native definition ID/key predicates and optional resolved key sets to domain job queries. Map direct definition equality, definition-key `$in`, and instance-key equality/`$in` in each `v88`, `v89` and `v810` adapter. Keep old singular instance-key requests unchanged. Retain native-predicate checks plus any actual instance-membership check before counts/caps. A proven empty upstream set short-circuits without a job query; a native-only query instead establishes emptiness through job pages.

**Rationale**: Every generated `JobFilter` has `ProcessDefinitionId *StringFilterProperty` and `ProcessDefinitionKey *ProcessDefinitionKeyFilterProperty`; advanced definition/instance key unions support `In`. `JobSearchResult` also supplies definition ID/key, currently omitted by adapter-to-domain mapping. In 8.10 these response fields are nullable pointers, unlike 8.8/8.9 value fields; preserve absence and fail if required scope facts cannot be verified. No generated-client changes are necessary.

**Alternatives considered**: Enumerating instances to simulate native ID/key filters wastes work. Trusting only backend filtering misses fake/malformed out-of-scope responses and execution checks. Expanding existing public job/candidate/outcome JSON schemas to carry internal matching facts is unnecessary: use domain-only facts and detached preparation evidence. Per-instance fan-out and arbitrary silent key caps remain rejected. Backend size rejection fails explicitly with no mutations, without broader fallback or undocumented chunking.

**Evidence**: `internal/clients/camunda/v88/camunda/client.gen.go` `JobFilter` at line 3296, matching v89 at 5032 and v810 at 7725; their `JobSearchResult`, `AdvancedProcessDefinitionKeyFilter.In`, and `AdvancedProcessInstanceKeyFilter.In` definitions. Current mappings are in `internal/services/job/v{88,89,810}/convert.go`.

## 4. Share selection order, count, and limit rules

**Decision**: New scoped reads and completion discovery use ascending numeric job-key order through existing `JobSearchQuery.SortByKey`. Compile one route per high-level invocation and resolve only the upstream metadata/membership needed by it, once. Apply unique-job limits after combined predicates; never apply a job cap to required definition/instance discovery. Scoped totals count unique retained jobs through traversal rather than accepting a raw reported total.

**Rationale**: Completion already requests ascending `jobKey`; ordinary reads do not. Scoped parity needs a common order, while legacy unscoped reads must retain theirs. Existing adapters normalize raw cursors/offsets and tenant exclusions; scoped selection must retain that raw evidence while counting only retained jobs. Sparse or duplicate pages must not exhaust the requested cap.

**Alternatives considered**: Limiting independently per instance can exceed the requested cap and change its meaning. Counting backend totals can inflate the intersection when local checks discard rows. Changing all read ordering would be an unrelated compatibility change.

**Evidence**: `internal/domain/job.go`, `internal/services/job/v88/service.go` and matching version adapters, `internal/services/job/completion/prepare.go`.

## 5. Preserve frozen completion and authoritative empty proofs

**Decision**: Extend existing prepare/execute values with detached process-scope evidence. Preparation compiles native constraints, resolves upstream definition/instance sets only when needed, discovers jobs, and freezes selected jobs/observed owners plus any resolved sets before approval. Execution checks native definition predicates from job responses and optional frozen instance membership alongside existing job predicates and tenant rules; it does not re-read instance state, variables, incidents, or relationships. Add narrow stage-specific exhausted-empty definition/instance proofs permitting zero job pages. Native-only routes must retain actual job-page proof.

**Rationale**: This implements clarification A. `validateExecutionBatch` currently requires a positive job page count for search batches; an exhausted empty upstream definition or instance scope is a different legitimate proof. Keep `exhausted` as the existing completion reason, with internal evidence identifying the exhausted stage. An incomplete scope cannot qualify. Do not invent a job page or execute an unrestricted request.

**Alternatives considered**: Re-evaluating process predicates during execution conflicts with the accepted clarification. Converting a scope into explicit job-key mode would lose original search-predicate rechecks. A blanket zero-page exception would allow unproven empty plans.

**Evidence**: `internal/services/job/completion/{prepare,execute,execution_plan}.go`, `c8volt/job/{convert,completion}.go`, `cmd/update_job_batch.go`.

## 6. Reuse public process models with deliberate mechanical conversion

**Decision**: A job-owned optional scope request reuses public process filter/local-filter values. Map them in a focused `c8volt/job/process_scope.go` to the domain scope criteria, with full field/copy tests. The internal service selects the native or discovery strategy. Do not call process facade conversion helpers that are private, export domain types through new public functions, or perform backend work in the mapping.

**Rationale**: Public `c8volt/process` does not import public `c8volt/job`, so public model reuse is possible. Its conversion helpers are unexported; a narrow explicit job-owned conversion is smaller than reorganizing every process facade converter. Scope inputs expose only keys or filter/local-filter values, not process paging/strategy controls.

**Alternatives considered**: Repeating a new independent filter vocabulary invites drift. An extensive cross-facade conversion refactor expands scope. Passing public models down into services reverses layering.

**Evidence**: `c8volt/process/model.go`, `c8volt/job/model.go`, `c8volt/process/convert.go`.

## 7. Preserve per-command output support and diagnostic contracts

**Decision**: Preserve keys-only for reads and the existing explicit rejection for completion. Treat FR-011 as preservation of each command's established supported output modes, not a new update output feature. Preserve totals/JSON guardrails. New scope details belong in optional selection provenance; the shared envelope and existing candidate/outcome schemas stay intact. Empty preview has `candidates: []`; empty execution has `outcomes: []`.

**Rationale**: `parseUpdateJobBatchRequest` rejects keys-only today, and the previous bulk-completion spec explicitly preserves that restriction. Existing views and failure paths already implement mode-aware summaries, one envelope, partial failures, and accepted-versus-unsubmitted distinctions. Extend those paths and their execution-level assertions rather than printing from discovery.

**Alternatives considered**: Adding keys-only completion expands behavior beyond this issue. Changing machine schemas to solve human formatting is unnecessary. Renderer-only tests miss logger configuration and duplicate emissions.

**Evidence**: `cmd/update_job_batch.go`, `cmd/cmd_views_job.go`, `cmd/cmd_views_job_logging.go`, `c8volt/job/completion.go`, `specs/345-bulk-job-completion/spec.md` FR-013.

## 8. Keep capability checks and validation isolated

**Decision**: Reuse version-specific process validation: exact business-ID search and suspended-state search are available on 8.10 and rejected on 8.8/8.9. Reuse variable filter adapters and incident matching. Validate unsupported selectors before an empty shortcut. Use isolated fake services/HTTP responses and real-terminal subprocess fixtures only.

**Rationale**: Existing version adapters already express compatibility. Planning needs no live target, performance benchmark against an engine, new dependencies, or unverified latency promise. `make test` is race-enabled; live targets are separate Makefile targets and are prohibited for implementation validation.

**Alternatives considered**: Silently dropping unavailable predicates widens scope. Live engine checks are outside the authorized implementation workflow. General dependency upgrades are unrelated.

**Evidence**: `internal/services/processinstance/v{88,89,810}/`, `internal/services/common`, `Makefile`, `testx/cmd_terminal_runner.go`, `cmd/update_job_batch_{logging,terminal}_test.go`.

## 9. Resolve definition-only version/tag selectors without instance enumeration

**Decision**: When version/tag is supplied without instance-dependent predicates, use the existing `processdefinition.SearchProcessDefinitionsPages` with exact BPMN ID/version/tag filter, zero limit, initial page, and no stopping visitor. Normalize/deduplicate all matching definition keys and map them to native job definition-key equality/`$in`. Require explicit exhausted completion; an exhausted empty definition selection returns a successful no-op without job or instance requests. For mixed instance predicates, retain version/tag in the instance search instead of adding a redundant definition traversal.

**Rationale**: `internal/domain/processdefinition.go` and all process-definition adapters already support BPMN ID, version and version tag. The legacy `SearchProcessDefinitions` method reads one page and is insufficient. The shared pages helper currently returns after an empty/no-cursor page even with continuation and does not expose a completion classification; strengthen that helper narrowly to reject contradictory/nonadvancing/repeated continuation and distinguish exhausted from stopped/limited discovery. Consume only proven complete results, preserving tenant and no-limit rules.

**Alternatives considered**: Treating version/tag as requiring an instance scan is avoidable because the metadata belongs to definitions. Taking the first definition page or latest version can omit valid jobs. An invalid/failed traversal must not trigger broader native queries or a partial definition-key plan. No definition lookup is added for direct ID/key requests just to confirm existence.

**Evidence**: `internal/services/processdefinition/{api,search}.go`, `internal/domain/processdefinition.go`, matching versioned `service.go` filters, `c8volt/client.go` existing `pdAPI` assembly. Internal process-definition services have no job-service dependency cycle.

All design unknowns are resolved. Backend behavior beyond the generated contract remains unverified against a real engine; this is a coverage limitation, not an implementation completion gate.
