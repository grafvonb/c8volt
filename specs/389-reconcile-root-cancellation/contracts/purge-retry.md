# Interface contract for #389 — purge retry reconciliation

[Specification](../spec.md) · [Data model](../data-model.md) · [Validation](../quickstart.md)

## Command behavior

The contract applies only to `c8volt ops purge all-process-definitions --force --skip-listeners` and existing aliases on Camunda 8.9 and 8.10. The selector, preview, approval, tenant, force, quiet, JSON, report and explicit `--no-wait` rules from [#387](../../387-purge-skip-listeners/contracts/purge.md) remain in force. No new flag or independent command is added. A retry plans and approves a fresh frozen scope; it does not reuse an earlier invocation's approval.

| Root cancellation result | Required behavior |
| --- | --- |
| Accepted request or terminal/absent precheck | Preserve ordinary flow and accurate submission evidence. |
| Cancellation POST 404 or 409, root now absent or terminal | Record the failed request and the fresh state separately; continue scoped listener and readiness checks. |
| Cancellation POST 409, same approved root still active | Continue scoped listener rounds with unresolved cancellation. Never label the 409 accepted. |
| Cancellation POST 404, same root still active | Stop before listener handling based on that root and before deletion. |
| Present root with changed identity, suspended/unknown state, or unreadable read | Stop before deletion with the original error class and a bounded reason. |
| 404/409 from precheck, job lookup or any other step; any other cancellation failure | Preserve existing failure behavior. Do not apply retry reconciliation. |

Reconciliation is per root. An accepted sibling does not make a failed root successful. A definitive failure or incomplete root result prevents deletion even if another root was reconciled. Preserve known partial listener and cancellation facts when a later stage fails.

## Public facade and machine result

Keep `PurgeAllProcessDefinitions(ctx, request, opts...)` and its result/error contract. Preserve the existing `ops.all-process-definitions.v1` report version and JSON envelope. Add an optional `rootOutcomes` array inside existing `listeners` evidence, mirrored in `report.listeners`; omit it when no root operation ran and on non-opt-in runs. Each ordered row follows the [data model](../data-model.md#reported-root-outcome). The public facade returns a detached copy; it does not expose internal errors or mutable approval evidence.

The following fragment illustrates a mixed retry after the approved family eventually stopped:

```json
{
  "listeners": {
    "status": "confirmed",
    "rootOutcomes": [
      {"rootKey": "101", "request": "failed", "statusCode": 409, "observedState": "CANCELED", "resolution": "already_stopped"},
      {"rootKey": "201", "request": "accepted", "statusCode": 202, "resolution": "accepted"}
    ]
  }
}
```

The fragment does not assert that a 409 was accepted. An active 409 at expiry instead remains `resolution=unresolved` and the listener phase is blocked. `statusCode` reflects an actual root cancellation request only. Existing listener-job counts and `items` keep their meanings; root outcomes are not job attempts. The original error classification, exit code, partial result and machine-readable error evidence remain available through the existing envelope. Exactly one envelope is rendered on a failed JSON run, with EOF immediately after it.

## Human and Markdown output

- Normal human output stays compact. Summarize the reconciliation and any blocker once through the configured command-context logger. Do not add a per-root line at normal level or write mutation summaries to stdout.
- Verbose may show each root's key, request disposition, safe status, observed state and resolution. It does not expose raw methods, URLs, bodies or wrapped transport text. DEBUG diagnostics remain in the existing redacted path and are independent of verbose.
- On an active 409 that never stops, report a single actionable root-cancellation hint with unresolved-root count or bounded key, known listener work and whether deletion started. Preserve ERROR logging under quiet; suppress informational lines under quiet or WARN.
- Markdown audits include the same ordered root outcomes in the cancellation-listener section, before job outcomes and deletion evidence. JSON audit and command result agree on each row. Preserve report-file creation, overwrite and partial-failure rules.
- Interactive prompts remain plain configured stderr text. Successful human mutation stdout is empty. The retry changes no prompt eligibility, wording, default answer or approval rule.

## Pre-deletion and exit contract

Even after a root is reconciled, deletion starts only after all approved instances have stopped, a complete scoped search *after that point* finds no pending `CANCELING` task listener and all selected definitions have drained. A newly appearing listener on an approved key can be handled in a later round. The approved instance set never expands. Explicit `--no-wait` skips only later deletion confirmation; it cannot waive these checks.

Before deletion, any definitive error, identity mismatch, missing root result, unresolved active root at deadline, incomplete listener search or failed drain yields the existing failed purge outcome and corresponding error class/exit. History and definition deletion evidence remains unsubmitted. If earlier listener work occurred, retain it in the partial result and requested audit file. No duplicate human diagnostic or second JSON error renderer follows a partial envelope.
