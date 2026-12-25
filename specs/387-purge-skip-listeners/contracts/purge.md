# Interface contract for #387 — purge cancellation listeners

[Specification](../spec.md) · [Data model](../data-model.md) · [Validation](../quickstart.md)

## Command and consent

`c8volt ops purge all-process-definitions` and its aliases `all-pds` and `apd` gain one local Boolean flag, `--skip-listeners`, default false. It has no shorthand, persistent default or independent command. It applies to the existing full-history purge on Camunda 8.9 and 8.10. Preserve the existing 8.8 unsupported result.

Example for the help text and documentation, shown here as a syntax example only.

```sh
c8volt ops purge all-process-definitions -b C89_SimpleUserTask --force --skip-listeners --dry-run
```

| Invocation | Contract |
| --- | --- |
| Flag omitted or false | Existing behavior and output, including ordinary force cancellation. No new job lookup or completion. |
| Enabled without `--force` | Invalid input even for dry-run or automation. Explain `--skip-listeners requires --force` before client work or prompts. |
| Enabled with `--force --dry-run` | Preview definitions, distinct roots and affected instances. Explain that completing `CANCELING` task listeners skips their handlers and cancellation can create jobs that cannot yet be listed. No job search is required for preview. No confirmation, cancellation, completion or deletion. |
| Enabled with `--force` | Confirm the reviewed scope as usual. Submit cascading cancellation at the roots without waiting for terminal state first. Run the required checks and retain normal deletion confirmation. |
| Also explicit `--no-wait` | Apply identical checks through the start of deletion. Skip the usual deletion confirmation waits. Do not claim verified removal. |
| `--auto-confirm` or `--automation` | Existing unattended confirmation policy. Both force and listener opt-in remain required for the bypass. Preserve the selected output mode. |
| No matching definitions | Existing successful empty result, no mutation or confirmation. No listener or history work. |
| Selected definitions, no cancellation scope | Preview or confirm definition deletion normally. No listener search. Never broaden empty membership. |

`--limit` applies to definitions. `--batch-size` retains its definition discovery meaning. Existing key, filter, tenant, worker, fail-fast, logging and report controls remain in effect. The flag adds no job selectors. Leave other commands, aliases and output capabilities untouched.

## Before deletion

For each root, Camunda cascades cancellation. Process only jobs on approved roots and descendants, including those under other definitions. Match both `TASK_LISTENER` and `CANCELING`. This is a listener event, so an `ACTIVE` owner is eligible. A later job can qualify without a new prompt. A later instance cannot.

Keep looking for late jobs while any approved member is unfinished. Use the same deadline for all rounds. Before any deletion require all three observations in order.

1. All approved instances are terminal or confirmed absent.
2. A fresh, complete scoped search finds no pending cancellation listeners and all targeted outcomes are resolved.
3. All selected definitions have zero unfinished instances under the existing version rules.

If the check fails, preserve earlier work and report what blocked deletion. A known positive count can still change before expiry. An incomplete search or unresolvable outcome fails safely. After success, delete approved history child first, then the selected definitions. A history failure stops definition deletion.

## Public facade

Keep `PurgeAllProcessDefinitions(ctx, request, opts...)` and its result/error contract. Add `SkipListeners` to the request and report, and optional listener evidence to the result and report. Carry an opaque `ApprovedPlan` from the internal preview result into the execution request for interactive approval. It is an invocation-local value excluded from JSON and Markdown. A separate command run always plans afresh.

For opt-in, reject an incomplete or edited attachment, a changed scope or tenant, and the legacy keys-only planning handoff without matching approval. A direct, explicitly authorized one-call request with no prior discovery plans once inside the service. Enforce effective force and dry-run independently of the CLI. Copy slices and nested evidence. Preserve partial results alongside the original converted error.

## Human output

- Keep the existing impact summary. For enabled previews include distinct root and affected counts and the handler warning. For interactive consent append the warning before the existing question, preserving default answer, abort, EOF and existing eligibility. Plain prompts go to configured standard error.
- Suggested warning text — “Completing CANCELING task listeners skips their handler logic. Cancellation can create more listener jobs after this preview.” Use corresponding future tense for interactive confirmation. Do not promise that another worker cannot run.
- In normal execution, summarize counts once via the configured INFO logger. Keep job keys and individual outcomes under verbose or in the audit report. Do not print a record per poll. Existing activity and progress policies control stage updates.
- On a blocked run, emit a single configured ERROR with the phase, bounded reason, counts, earlier work and whether deletion started. Group repeated failures. Preserve errors under quiet and omit informational output at quiet or WARN. Never expose raw transport data in normal or verbose messages. Existing redacted DEBUG controls remain independent.
- Human mutation and preview stdout stays empty. Supported modes remain one-line and JSON. Do not add a keys-only mode.

## JSON and audit reports

Use one existing command envelope on stdout. Keep `payload.request`, `payload.discovery`, `payload.deletePlan`, `payload.deletion`, `payload.report` and workflow outcomes. The JSON file stays a standalone `ops.all-process-definitions.v1` report. These additive names are proposed for implementation. Omit new fields entirely on non-opt-in runs.

| Field | Meaning |
| --- | --- |
| `request.skipListeners`, `report.skipListeners` | True when enabled. The existing `noWait` values describe only the explicit option. Preserve false-value omission. |
| `listeners` and `report.listeners` | Same typed evidence on the result and in its report. Use `planned` for a preview with scope, `skipped` for no work or refusal, `confirmed` after the safety checks, `blocked` or `failed` on a blocker. A later deletion failure does not erase confirmed checks. |
| `listeners.rootCount`, `instanceCount`, `rounds` | Unique roots, approved instances including roots and fully exhausted searches. Never count an incomplete search as an empty round. |
| `listeners.attemptedCount`, `acceptedCount`, `observedCompletedCount` | Actual submissions, accepted submissions and observed completions among handled targets. Observations can overlap attempts or include a worker race. |
| `listeners.items`, `listeners.blocker` | First-selection order with one row per handled target. Omit empty items and absent blocker. Use a bounded reason for a blocker. |
| `deletion.historyStarted`, `deletion.historyStatus` | Track actual instance-history dispatch and stage outcome separately. Use `skipped`, `submitted`, `confirmed` or `failed` when applicable. Omit a false start flag. No listener action constitutes a deletion. |

Each item contains `jobKey`, `processInstanceKey`, `submission` and `observation`. Keep canonical decimal keys as strings. Use the existing submission values `not_submitted`, `accepted`, `rejected`, `uncertain` and observation values `completed`, `not_completed`, `missing`, `unreadable`, `unknown`, `skipped`. Include an optional stable `reason` for unsatisfied or unstarted work. Never count a mere selection as a submission. The following example is a listener fragment after a concurrent completion.

```json
{
  "status": "confirmed",
  "rootCount": 1,
  "instanceCount": 2,
  "rounds": 3,
  "attemptedCount": 1,
  "acceptedCount": 1,
  "observedCompletedCount": 2,
  "items": [
    {"jobKey": "701", "processInstanceKey": "101", "submission": "accepted", "observation": "completed"},
    {"jobKey": "702", "processInstanceKey": "102", "submission": "not_submitted", "observation": "completed"}
  ]
}
```

Include the preview warning in existing structured notices. The Markdown report adds the opt-in and a cancellation listener section before deletion with the same counts, ordered outcomes, blocker and history evidence. Preserve report format inference, creation permissions and overwrite safeguards. A listener attempt alone never authorizes overwrite. Report a write failure without losing the primary failure or claiming a file was written.

## Failure and completion

| Situation | Required evidence |
| --- | --- |
| Invalid option or unsupported version | Established invalid-input or unsupported class and exit. No mutation. |
| Declined confirmation | Existing abort and `confirmation_failed` behavior, zero attempts. |
| Discovery, cancellation, listener or drain failure before deletion | Failed result with partial facts and a blocker. No submitted history, definition keys or delete rows. Preserve the original class and exit. |
| History started, definition deletion blocked | Retain history evidence and prior listener results. No fabricated definition submission. |
| Default deletion | Preserve batch and definition checks. Never infer confirmation of deferred history without a returned batch. |
| Explicit no-wait success | Existing envelope `succeeded` and workflow `deleted`. The authoritative deletion fields are `status=submitted`, `submitted=true`, `noWait=true` and no positive confirmation. |
| Partial definition failure | Retain established partial-result semantics and accurate submitted keys. Unstarted worker slots are not submissions. |

Use the command's current failure renderer and exit-after-render flow. Emit exactly one JSON envelope even for failure after partial work. Preserve existing machine-readable diagnostic evidence and exit-code overrides.
