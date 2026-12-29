# CLI Contract: Process-Scoped Job Selection

**Feature**: [spec.md](../spec.md) | **Model**: [data-model.md](../data-model.md)

## Commands and selection

`get job` and keyless `update job --complete` accept the same process-instance selectors. They select jobs matching all job predicates whose owner belongs to the selected process instances. OR applies within an explicit instance-key set; it does not change AND between process scope and job predicates.

| Selector | Contract |
| --- | --- |
| `--bpmn-process-id`, `-b` | Existing BPMN process ID matching. |
| `--pd-key`, `--pd-version`, `--pd-version-tag` | Existing definition selector dependencies/exclusions, including version/tag requiring BPMN process ID. |
| `--pi-state` | Instance state, default all; use existing supported state grammar and version checks. Never reinterpret job `--state`/`-s`. |
| `--bid` | Exact process business ID, literal commas/spaces/wildcards, 8.10 restriction. Distinct from existing completion assignment `--set-bid`. |
| `--pi-key` | Repeat or comma-separate explicit instance keys; preserve the singular form, normalize/deduplicate, do not fetch instances. |
| `--parent-key`, `--roots-only`, `--children-only`, `--orphan-children-only` | Existing relationship membership and conflict rules. |
| `--incidents-only`, `--direct-incidents-only`, `--no-incidents-only` | Existing incident membership and conflicts. Direct-incident error type/message selectors retain applicable `get pi` rules. |
| `--incident-error-type`, `--incident-error-message` | Restrict direct-incident selection using existing grammar/matching and dependent-flag validation; do not introduce enrichment-only incident switches. |
| `--start-date-after`, `--start-date-before`, `--end-date-after`, `--end-date-before` | Existing absolute date syntax/inclusive boundaries and range validation. |
| `--start-date-older-days`, `--start-date-newer-days`, `--end-date-older-days`, `--end-date-newer-days` | Existing relative-day meaning, zero/today handling, mixed-style/range validation. Resolve once per command using existing clock rules. |
| `--var-exists`, `--var`, `--var-like` | Existing variable clause grammar, repeated inputs, advanced operators and value-pattern matching. |

Enrichment/display switches, process-specific result controls, and `--has-user-tasks` are not new job selectors. Existing job options continue to mean job selection/output/execution controls. `--batch-size` controls job pages, not an instance result cap; `--limit` caps final unique matching jobs. Required definition/instance discovery is uncapped and prompt-free. Direct definition ID/key searches and explicit instance keys do not enumerate instances. Scoped totals count the complete intersection and retain existing exclusions with JSON, keys-only and limits.

Explicit instance keys cannot combine with process search predicates. Both forms may combine with job predicates. Explicit job `--key`/stdin cannot combine with these search selectors. Process selectors are rejected for scalar retry/timeout/failure/BPMN-error updates. A genuine process predicate alone qualifies completion; controls alone and neutral `--pi-state all` alone do not enable unqualified completion.

An explicitly supplied job `--key` conflicts with process selectors even when its value is blank. With process search filters or multiple owning instances, both commands match nonempty job type, worker and element ID values literally, including whitespace, and normalize validated element-instance keys to positive decimal form.

## Native and discovery routing

Both commands share a service-owned classifier. `-b` / `--bpmn-process-id` maps to native job `processDefinitionId`; `--pd-key` maps to native `processDefinitionKey`. These direct routes make no definition/instance/incident lookup or existence probe. Definition version/tag-only selectors resolve matching definition keys and then use the native job key filter, still with no instance discovery.

Only supplied instance state/date/business-ID/variable/relationship/incident predicates require complete instance selection. Mixed requests preserve every predicate: native definition ID/key is ANDed with discovered instance keys and job filters. Neutral defaults such as `--pi-state all` do not force instance enumeration. Job state/time/business-ID fields are not substitutes for instance predicates.

Direct queries establish an empty selection by exhausting job discovery. Exhausted empty definition or instance resolution returns empty without job queries; failures never produce a weaker fallback. Route choice does not change result formats, selection semantics, limits, confirmation or frozen job approval.

## Inspection and completion examples

These are future CLI usage examples for documentation, not commands to run against an environment during implementation validation.

```text
c8volt get job -b order --pi-state active --kind TASK_LISTENER --listener-event-type CANCELING
c8volt update job -b order --pi-state active --kind TASK_LISTENER --listener-event-type CANCELING --complete --dry-run
c8volt get job --pi-key 2251799813711000,2251799813711001 --state created --keys-only
c8volt update job --pi-key 2251799813711000 --pi-key 2251799813711001 --kind TASK_LISTENER --complete --dry-run
```

Manual task-listener completion skips its handler. These commands do not decide whether skipping is safe, cancel/delete an instance, or prove that a cancellation finishes. An active instance can own a `CANCELING` listener. `--state` selects job state, `--pi-state` selects instance state, and listener event is a separate predicate.

Inspection and update discover separate selections whose matching sets may change. One update freezes selected job keys/observed owners, native constraints and any required resolved definition/instance sets before confirmation. Instance predicates and definition metadata are not re-evaluated during execution. Existing per-job checks can still reject a changed job. There is no cross-command reservation or persisted approval.

## Output, prompts and empty selections

| Mode / operation | Required contract |
| --- | --- |
| Human read | Existing job rows and empty-result wording; ordinary result rows remain stdout results. Quiet empty reads remain silent. |
| Keys-only read | One job key per stdout line; empty output is zero bytes, including no newline. |
| Human completion / dry-run | Empty stdout; summaries and verbose outcomes use configured INFO logger and established wording. Quiet/WARN suppress informational records. |
| JSON read | One shared successful envelope with existing empty collection payload, including `items: []` under existing rules; retain requested output under quiet. |
| JSON completion preview | One existing preview envelope with `candidates: []` when empty; no invented execution outcomes. |
| JSON completion execution | One existing execution envelope with `outcomes: []` when empty; no submitted/accepted claim when no mutation occurred. |
| Keys-only completion | Existing validation rejection before discovery; this feature adds no output mode. |
| Total read | Existing numeric total format, zero for empty, with established flag exclusions. |
| Empty scope | No mutation confirmation or job mutation. Exhausted empty definition/instance membership needs no job query; a direct native empty result needs real job discovery and no upstream requests. No unrestricted fallback. |
| Nonempty completion | At most the existing single mutation confirmation on configured stderr, after complete selection; plain text without logger prefixes. |

Retain current JSON/verbose/confirmation guardrails, automation support and flag precedence. Empty scopes stay prompt-free with supported auto-confirm, automation, dry-run and no-wait combinations, including genuine terminal stdin and redirected stdout. Empty is established by completed discovery, never an intermediate page, rendering absence, abort, or error.

## Failure and diagnostics

Discovery failures/cancellation return original classifications and failure exits without processing a partial completion scope. Preserve partial inspection/preparation evidence where existing contracts support it. Under JSON, emit exactly one failed envelope and no second error renderer. Preserve exit-code suppression semantics.

Human failures use the configured command-context ERROR logger with a bounded useful reason. New process-selection failures use existing error conversion and bounded diagnostics. Normal and verbose output exclude full URLs, HTTP methods/bodies, cursors and raw transport chains. DEBUG evidence remains available through both `--debug` and configured DEBUG level with existing redaction. Success/dry-run/verbose summaries use INFO; diagnostics never become stdout records. Plain prompts remain independent of logging format/level/destination.
