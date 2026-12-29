# Selection and Execution Contract

**Feature**: [spec.md](../spec.md) | **Model**: [data-model.md](../data-model.md)

## Selection formula

A shared classifier partitions the normalized supplied process criteria into native job constraints and any required upstream definition/instance resolution. Let `N(j)` mean the compiled native definition ID/key/set restrictions, `I(j)` mean membership in an actual explicit/discovered instance-key restriction if one exists, and `J(j)` mean all existing job predicates and established tenant scope. Select unique jobs satisfying `N(j) AND I(j) AND J(j)`. An absent restriction is neutral; a proven empty key restriction makes the whole selection empty.

Direct definition ID/key criteria use native job fields without enumerating instances. Definition version/tag alone resolves matching definition keys; genuine instance-state/business-ID/date/variable/relationship/incident criteria require instance discovery. Mixed queries keep native definition pushdown and the complete instance intersection. Both commands use the same classification and semantics, never job state/dates/business ID as substitutes for instance properties.

New scoped reads and update preparation request ascending numeric job keys. With unchanged data and equivalent caps, selected keys agree. Apply caps after all predicates and uniqueness, never to required upstream discovery or separately per definition/instance. Count mode exhausts the unique combined job selection under current flag rules.

## Discovery sequence

1. Validate command/request shape, genuine selector qualification, keys, payload and version rules. Classify once from all normalized predicates; no selector can be ignored to take a cheaper route.
2. If scope is absent, delegate the legacy path. Compile direct definition ID/key restrictions immediately without upstream lookups/probes; normalize explicit instance keys without parent reads.
3. If version/tag needs definition metadata and no instance predicates are present, exhaust shared definition discovery using exact original definition selectors. Require complete valid continuation and unique keys, then use native definition-key equality/`$in`. Do not replace version/tag with the latest definition, a partial first page or an instance scan.
4. Only when real instance predicates (including instance business ID) require it, exhaust the existing uncapped process selection using all original predicates and tenant/options. Mixed instance/version/tag selection is evaluated there without a separate definition lookup. Retain applicable native definition ID/key constraints in job queries.
5. Any required upstream page/predicate failure, cancellation or unprovable continuation yields failed/incomplete selection and zero completion mutations/confirmation. Exhausted empty upstream definition/instance keys produce authoritative empty with no job query. Never retry with omitted restrictions or change routes to hide failure.
6. Discover jobs under every compiled native restriction, any actual instance-key set, job predicates and tenant scope. Preserve raw continuation; check returned native definition facts, exclude known nonmatches, deduplicate retained keys and apply the final job cap. Required unavailable/malformed scope facts fail preparation. A direct native query with no jobs proves emptiness only by exhausting job pages.
7. Complete the requested job selection and copy route/evidence/candidate facts before approval. Job-discovery failure/cancellation also prohibits execution despite earlier matches. Preview/empty uses existing views; prompt only for eligible nonempty mutations.
8. Execute only approved original job keys using copied native restrictions/frozen sets and observed owners. Retain existing key checks, one-shot submissions, reconciliation, concurrency/fail-fast and outcome accounting.

## Frozen selection

For the instance-search route, filters establish discovery-time membership. Once prepared, later instance state, variables, incidents, dates or relationships neither add nor remove members. For definition-lookup route, resolved definition keys remain frozen even if tags change later. Native-only routes freeze selected jobs and their observed owning instances from job discovery; they do not fabricate an exhausted population of matching instances.

Before submission, re-read the selected job and check compiled native definition predicates, existing job predicates, payload compatibility, effective tenant and frozen ownership/any actual instance membership. Preserve needed native facts internally without adding public result fields. Missing/changed/terminal jobs follow existing errors/outcomes and never cause a replacement job to be selected. No definition, instance or incident lookup belongs in execution. Inspection and a later update still discover independently.

## Empty and incomplete are different

| Evidence / route | Result / eligibility |
| --- | --- |
| Direct native ID/key with exhausted empty job discovery | Success with real job-page proof; zero definition/instance/incident requests. |
| Version/tag definition discovery exhausted, zero keys | Success, zero instance/job requests, complete empty definition proof. |
| Instance discovery exhausted, zero keys | Success, zero job requests, complete empty instance proof. |
| Required upstream discovery incomplete, zero or some keys | Failure, no mutation/prompt; never an empty success or partial eligible scope. |
| Nonempty upstream/native constraints, exhausted job search with zero jobs | Existing successful empty job selection with genuine job-page proof. |
| Sparse definition/instance/job page with continuation | Continue with validated raw progress; page-local emptiness proves no final no-op. |
| Explicit valid instance keys, zero matching jobs | Success only after job discovery; no parent lookup. |
| Explicit empty/invalid selector | Input error, never unrestricted search. |
| Aborted read paging or mutation confirmation | Preserve existing caller-specific stop/abort; do not relabel as authoritative empty or acceptance. |

A zero-job-page complete batch is allowed only for independently exhausted empty upstream definition or instance selection: strategy, original request, tenant, stage completion and empty keys must agree, candidates/observations are zero, `Limited=false`, and reason is existing `exhausted`. Missing/edited/incomplete proof fails before I/O. Direct native, explicit instance-key and legacy routes cannot invent such proof and still require existing job-page evidence.

## Failure evidence and logging

Keep original service classification through facade conversion, existing view/envelope and exit. JSON renders a failed shared envelope once with applicable partial evidence, without a second human renderer. Mutation output truthfully distinguishes unsubmitted/failed/accepted/observed states; no-wait plus zero work is not acceptance.

Human discovery/execution failures use configured logger helpers with one bounded aggregate explanation. Group repeated causes, not one raw transport error per resource. Normal/verbose/quiet/WARN failure tests retain the compact ERROR but no URL/method/body/cursor/transport chain on either stream or logger destination. DEBUG preserves redacted evidence through explicit/configured activation independently of verbose. Plain prompts remain configured stderr; selected-format results remain stdout.

## Isolated acceptance matrix

| Area | Required fixtures / assertions |
| --- | --- |
| Native ID/key | All versions: exact generated native filter, zero definition/instance/incident lookups, no probe fallback, success even if unused upstream ports reject every call. Cover read/count/preview/execution and empty/nonempty jobs. |
| Definition version/tag only | Exhaust multiple/sparse/duplicate definition pages to unique matching keys; native definition-key equality/`$in`; zero instance calls; no latest-only/first-page shortcut. Unknown/nonadvancing/repeated continuation and failures block all mutations. |
| Instance-dependent selectors | State/business-ID/dates/variables/relationships/incidents trigger complete instance discovery; mixed ID/key native constraints remain ANDed with discovered membership. Test neutral defaults do not trigger discovery. |
| Scope exclusion/equivalence | Two processes/tenants with otherwise identical jobs; native results equal equivalent discovery-backed results over fixed fixtures; neither command returns/submits unrelated jobs. |
| Filter families/versions | Existing definition/version/tag/key and instance business ID/state/dates/relationships/incidents/variables semantics; 8.8/8.9/8.10 restrictions. Do not optimize unsupported or non-equivalent instance predicates away. |
| Native job observations | All-version response mapping, 8.10 nullable facts, defensive ID/key/set checks, required-fact failure, frozen per-job rechecks, and unchanged public output schemas. |
| Traversal | Multiple/sparse/duplicate pages at each required stage, raw cursor evidence, final global unique caps/counts, capped read/update parity and no wider fallback. |
| Empty | All supported read/update modes plus quiet-machine/dry-run/automation/no-wait; exact contracts and stage-specific zero requests/submissions/prompts. |
| Failure | Definition/instance page and supporting predicates/job page/cancellation after prior matches; original exits/partial evidence and zero preparation-time mutations. |
| Freeze/copies | Instance predicate or definition-tag drift after approval causes zero upstream reads; job drift still rejected; edited/aliased route/evidence/facts cannot bypass validation. |
| Outputs/logger | One JSON envelope with EOF and existing arrays/schema; configured/inherited routing/severity/plain/structured formats, INFO suppression, repeated transport markers and DEBUG redaction. |
| Terminal | Real stdin terminal with separately captured stdout/stderr and redirected output; nonempty confirmation/abort and prompt-free empty completion. |
| Legacy | Singular pi-key/no parent reads, no-scope reads/counts, explicit job keys/stdin, scalar modes, output restrictions, worker/reconciliation/fail-fast behavior. |

Only test-owned fake services/HTTP responses and isolated command/subprocess/terminal execution are used. No real-engine cancellation progress or throughput is claimed or required as an implementation gate.
