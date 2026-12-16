# Data Model: Process-Scoped Job Selection

**Feature**: [spec.md](spec.md) | **Design**: [plan.md](plan.md)

These are proposed additions to existing invocation-local Go values. No persistent data or new resource is introduced. Public request values use public process types; domain values use their existing domain equivalents. A scope request does not imply that process-instance discovery will run.

## ProcessScopeRequest

Optional input on public `job.SearchRequest` and `job.CompletionSelection`, mirrored in domain query/selection values.

| Field | Meaning / validation |
| --- | --- |
| `Keys` | Explicit process-instance identities, accepted as decimal strings; normalize through existing key rules, preserve exact integer precision, deduplicate. Must be nonempty in key mode. |
| `Search` | Optional process scope criteria containing existing process filter/local-filter values. Mutually exclusive with `Keys`. The service chooses native compilation or required discovery. |
| `Search.Filter` | Definition ID/key/version/tag and instance business ID/state/parent/dates/incidents/variables, preserving existing meanings. |
| `Search.LocalFilters` | Existing root/child/orphan and incident membership predicates, including applicable incident details. |

Absence means legacy behavior. A present request has exactly one valid input form; it never exposes paging, result limits, enrichment or discovery-strategy controls. The original singular `SearchRequest.ProcessInstanceKey` and `CompletionFilter.ProcessInstanceKey` remain available. One CLI instance key maps to the old singular form; multiple keys map to the explicit set. Reject conflicting singular/new forms and explicit job-key/stdin combinations. Neutral `--pi-state all` alone does not qualify otherwise unqualified completion or require instance discovery; unfiltered reads retain existing behavior.

## CompiledJobScope

Internal route/constraint evidence, produced by one shared classifier/compiler. It distinguishes absent restrictions from proven empty sets without inventing instance observations.

| Field | Meaning / invariant |
| --- | --- |
| `Strategy` | `native_job`, `definition_lookup`, or `instance_search`; selected from all normalized predicates. Absent scope takes the legacy route outside this value. |
| `Request` | Detached normalized input criteria for request/proof consistency. |
| `DefinitionID` / `DefinitionKey` | Optional exact native job constraints for supplied BPMN ID / definition key. A direct ID/key does not require upstream lookup or existence probes. |
| `DefinitionKeys` | Optional canonical unique definition set resolved from version/tag; present only with complete definition metadata evidence. Empty means authoritative no-work only after exhausted lookup. |
| `InstanceKeys` | Optional canonical unique instance restriction, from explicit input or complete instance discovery. Absence means no enumerated instance set, not empty membership. |
| `DefinitionEvidence` | Original definition request, exhausted completion, page count and tenant proof when version/tag-only resolution was needed. No invented proof for direct equality. |
| `InstanceEvidence` | Existing complete process selection/request and tenant evidence only when instance search was needed. Explicit instance-key input uses normalized-input provenance, not search proof. |
| `DiscoveryTenant` | Effective tenant context; no added explicit-key tenant bypass. |

Native-job strategy includes direct definition ID/key and explicit instance-key inputs; neither reads instances. Definition-lookup strategy uses complete definition metadata and native job definition-key equality/set restriction, with zero instance discovery. Instance-search strategy uses every original process predicate, retaining direct native definition constraints too. Do not equate job state, job dates or inherited job business ID with instance properties to avoid required discovery.

For upstream searches use initial pages, no limits/stopping visitors, and explicit exhausted completion. Strengthen existing definition-page completion evidence/continuation validation narrowly; do not infer exhaustion from an empty intermediate page or a returned result with no completion classification. Requests with instance predicates can evaluate definition version/tag within that instance search, avoiding redundant definition lookup.

Build membership indexes only for actual key sets. Keep them consistent with copied canonical keys. Missing dependencies are checked per route; a native request must work without definition/instance/incident APIs. Unsupported or unmapped predicates never disappear during compilation, and errors never cause cross-route broadening.

## Native job facts and query

Extend domain `JobSearchQuery` with compiled native definition equality/set fields, optional instance-set restriction and copied route evidence. All adapter predicates combine with existing job/tenant predicates using AND. Definition and instance `$in` restrictions must be nonempty at the backend boundary; exhausted empty upstream results short-circuit before query construction.

Map generated `JobSearchResult.ProcessDefinitionId` and `ProcessDefinitionKey` into domain-only job observation fields. Preserve 8.10 pointer absence; 8.8/8.9 values also require validation when needed by a predicate. Missing/malformed facts required to verify supplied native constraints fail scoped preparation rather than being assumed matching or silently discarded. Native checks and actual instance membership checks occur before uniqueness/counts/caps; raw page facts remain independent.

Keep these additional observed facts out of existing public job/candidate/outcome JSON schemas. Store the required candidate definition facts and observed owning instance key in detached internal preparation evidence keyed by selected job identity. A native route freezes selected jobs and their owners, not a fictional complete population of matching instances.

New scoped paths request ascending numeric `jobKey`; unscoped paths keep existing order. Selected unique counts/caps are separate from raw counts/offsets/cursors. Direct native queries need genuine job discovery to establish an empty selection; they cannot claim an empty upstream membership merely because no instance set was created.

## CompletionSelection and PreparedCompletionBatch

Retain current search/explicit-job selection modes, job predicate inputs and original input-form provenance. Both native definition constraints and explicit *instance* keys belong to search selection. Neither converts the operation into explicit *job* key mode or removes existing job predicate rechecks.

Prepared values retain `CompiledJobScope`, any stage-specific upstream evidence, candidate owner/definition facts, and existing job traversal/count/reason evidence. Public round-trip conversion carries a private copied attachment; no resolved proof is serialized. Optional original `selection.processScope` input provenance is omitted for legacy inputs. Changing public input/provenance must not silently replace attached proof. Prepared values are invocation-local, not persisted authorizations or transactional snapshots.

### State transitions

| State / transition | Required proof and allowed work |
| --- | --- |
| Absent scope → legacy | Existing delegation/order/count behavior; no added discovery. |
| Scope input → compile | Validate all predicates, payload, canonical identifiers, qualification and capability rules; no mutation. |
| Compile → native job query | Supplied ID/key equality or explicit instance keys; zero upstream discovery. |
| Compile → definition lookup | Version/tag-only metadata needs; no instance discovery. |
| Compile → instance search | At least one real instance-dependent predicate; retain native definition pushdown. |
| Required upstream search → incomplete | Any failure/cancellation/contradictory continuation; fail, no mutation/confirmation and no broader fallback. |
| Required upstream search → exhausted empty | Valid empty definition or instance evidence; complete empty batch, no job queries. |
| Required upstream search → exhausted nonempty | Freeze resolved keys, then constrain job traversal. |
| Job traversal → incomplete | Fail preparation and prohibit execution, even after earlier matches. |
| Job traversal → exhausted/limit reached | Complete unique job set with native checks, optional membership, truthful raw/cap evidence. |
| Prepared → preview/abort | Existing preview/abort semantics; zero mutations. |
| Prepared → execution | Validate copied route/evidence/facts, recheck selected jobs and submit only original approved keys. |
| Execution → report | Existing per-target accounting, partial failures, acceptance/observation distinctions and exit classes. |

### Narrow zero-job-page invariant

A complete search batch may have `PageCount=0` only for independently exhausted empty upstream definition or instance selection: strategy, normalized request, tenant, stage-specific completion proof and empty resolved set must agree; candidates/observations are zero, `Limited=false`, and reason is existing `exhausted`. Missing, incomplete, nonempty, mismatched or edited evidence is invalid.

Direct-native, explicit-instance-key and absent-scope paths cannot satisfy that exception. Their empty result requires genuine exhausted job pages. Do not invent a definition/instance page, an empty membership set, or a job request to normalize evidence across strategies.

### Execution invariants

Validate normalized route/constraint/evidence consistency, unique candidates, frozen owner facts, any actual instance-set containment, native definition facts, tenant and existing payload/count/reason rules. Re-read only each selected job through existing execution ports; recheck supplied native definition restrictions and existing job predicates against that response. Keep resolved version/tag definition keys and any discovered instance membership frozen.

No definition/instance/incident read or predicate re-evaluation is added during execution. Later instance-state/variable/incident/relationship changes do not alter membership, per clarification A; later version/tag changes do not re-resolve metadata. Job drift still follows existing scope-changed/terminal/reconciliation behavior and never selects replacements.

## Copying and wire compatibility

Copy keys, native facts, optional pointers, variable clauses, criteria, route/evidence, candidate metadata and existing payloads through facade/preparation/execution boundaries. Extend snapshot/validation tests with input mutation, aliasing and edited-proof cases. Preserve existing envelopes, public rows/candidates/outcomes, error evidence and empty/null/omission behavior. Opaque native facts and resolved keys/proof stay internal and out of ordinary human diagnostics. Serialized/deserialized scoped prepared values lose the private attachment and must be prepared again; legacy unscoped handling remains unchanged.
