# Facade and Service Contract: Process-Scoped Job Selection

**Design**: [plan.md](../plan.md) | **Model**: [data-model.md](../data-model.md)

## Public requests

Keep current job facade method signatures (`SearchJobs`, `SearchJobsPages`, `SearchJobsPage`, `SearchJobsTotal`, `PrepareJobCompletionBatch`, `ExecuteJobCompletionBatch`). Add optional process scope to search and completion-selection values; omitted scope preserves legacy behavior. Preserve old singular `ProcessInstanceKey` input and reject conflicting old/new forms.

The job-owned scope contains instance keys or process filter/local-filter criteria, reusing public `process.ProcessInstanceFilter` and `process.ProcessInstanceSearchLocalFilters`. It does not expose process cursors, limits, enrichment or routing strategy. Supplying these criteria does not require instance discovery: the internal service classifies and compiles them to native filters or the necessary upstream resolution.

`c8volt/job/process_scope.go` owns narrow mechanical mapping/copying. Existing process conversion functions are private; do not assume cross-package access. Test every supported field, optional pointer and variable clause. Conversion performs no route selection, discovery, pagination, retries, remote reads or mutations. Convert service errors with `c8volt/ferrors` and preserve partial values.

## Internal composition and route selection

`internal/services/job.NewWithProcessScope` composes existing job/process-definition/process-instance/incident APIs and invocation configuration. Root client assembly supplies already-created dependencies sharing transport, logger, version and tenant. Only dependencies required by the compiled route may be prerequisites; ID/key-native and explicit instance-key requests require no upstream API. Legacy constructors remain valid. Raw adapters reject unresolved discovery-requiring inputs rather than ignoring them.

| Normalized process selectors | Compiled route |
| --- | --- |
| Definition ID only | Native job `processDefinitionId` equality; no definition/instance/incident calls or existence probe. |
| Definition key only | Native job `processDefinitionKey` equality; no definition/instance/incident calls or existence probe. |
| Explicit instance keys | Old singular equality or native instance-key `$in`; no parent reads. |
| Definition version/tag without instance predicates | Exhaust definition search, then native definition-key equality/`$in`; no instance calls. |
| Any real instance state/business-ID/dates/variables/relationships/incidents, optionally combined with definition selectors | Exhaust existing instance selection with all original process predicates; push direct native definition ID/key into job search as well and AND with the instance set. |
| Neutral/default instance selectors | No instance discovery solely because a neutral/default flag was present; retain ordinary-read and unqualified-completion rules. |

Do not treat inherited job business ID, job dates/state, or element properties as equivalents to instance predicates. Validate every original selector and capability before native compilation/empty shortcuts. No failure may cause an unrestricted or weaker-route retry.

| Entry point | Scoped responsibility |
| --- | --- |
| `SearchJobs` | Use shared compiled route/paged selection; return unique retained jobs. |
| `SearchJobsPages` | Compile once; resolve only necessary upstream evidence once; retain raw traversal, unique counts/caps and read UI visitor. |
| `SearchJobsPage` | Compile/resolve once per standalone call, then constrain one raw job page. No cross-call frozen scope/cache is promised. |
| `SearchJobsTotal` | Use the same route and exhausted unique combined matches; do not accept raw totals after defensive checks. |
| `PrepareJobCompletionBatch` | Validate input/payload/capabilities, compile/resolve once, delegate existing preparation with detached route evidence. |
| `ExecuteJobCompletionBatch` | Validate/delegate existing execution, re-read jobs and check compiled native predicates/frozen sets; no upstream lookup or re-evaluation. |
| Other job methods / absent scope | Existing delegation and behavior. |

Definition version/tag resolution reuses `processdefinition.SearchProcessDefinitionsPages` with exact original selectors, initial page, zero limit and no stopping visitor. Strengthen its completion evidence/continuation checks narrowly; a single-page method, latest-only shortcut or ambiguous empty page is insufficient. Instance selection similarly requires existing uncapped exhausted collection discovery, including local predicates. A mixed instance route evaluates version/tag there, avoiding redundant definition lookup. Preserve tenant/options throughout; never import explicit-job-key tenant bypass into upstream search.

## Adapter and internal observation contract

All three generated clients already expose `JobFilter.ProcessDefinitionId`, `ProcessDefinitionKey`, advanced definition-key `$in`, and advanced instance-key `$in`. Add explicit mappings in the existing versioned job adapters without editing generated clients. Keep existing single-instance equality shape. Sets must be validated and nonempty at the backend boundary; proven exhausted empty upstream sets short-circuit instead.

Map generated job definition ID/key response facts into domain-only fields, preserving 8.10 nullable pointer absence and exact key identity. These facts support defensive filtering and existing job rechecks; no additional remote fetch is required. Native definition predicates, any actual instance-key restriction, job predicates and tenant rules all combine with AND before selected counts/caps. A required fact that cannot be verified fails preparation explicitly, not as a presumed match or silently incomplete scope.

Freeze needed candidate owner/definition observations in detached internal evidence. Do not add these fields to existing public job/candidate/outcome JSON payloads. Raw `RawItemCount`, `NextFrom`, `EndCursor`, request and overflow facts still describe backend pages after local exclusions and must not be derived from selected rows. New scoped query order is ascending numeric `jobKey`; unscoped ordering is unchanged.

The scoped read visitor accounts for unique retained rows and applies the final cap, while underlying traversal receives no premature raw limit. Preserve cursor validation and sparse progression. Explicit UI paging stop retains existing read behavior and never becomes completion proof.

## Prepared value and wire contract

Keep search mode, original job predicates and optional scope provenance. Detached internal preparation data contains strategy, compiled native constraints, any resolved definition/instance sets and their proof, and candidate owner/definition facts. Public prepared values carry a private copied attachment; validate request/strategy/proof agreement and candidate containment after conversion and before execution. Copies must not alias caller inputs. Plans are invocation-local consistency values, not authorization tokens or transactional snapshots. A serialized/deserialized scoped prepared value loses the private attachment and must be prepared again; legacy unscoped handling remains unchanged.

Preserve shared envelopes, existing public rows/candidates/outcomes, partial error evidence, null/array/omission behavior and exits. Optional `selection.processScope` original-input provenance is omitted for legacy inputs and does not dump resolved resource lists or raw cursors. No synthetic entries or opaque serialized proof are introduced to explain zero job pages. Native-only empty queries retain genuine exhausted job pages; zero-page batches require exhausted empty upstream definition/instance proof.

## Version and dependency failure

Business-ID and suspended-state process searches retain 8.10 support and 8.8/8.9 rejection, even if a job property appears similar. Native definition ID/key filters are available in all checked-in client versions. Other selectors retain existing process matching/compatibility. Missing required route dependencies, unavailable selectors/facts, malformed keys, unproven completeness and backend request-size failures return classified errors with zero preparation-time mutations. Native requests must not fail because an unused upstream dependency is absent.
