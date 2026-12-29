---
title: "Purge All Process Definitions"
permalink: /ops/purge-all-process-definitions/
parent: "C8 Ops CLI"
nav_order: 7
has_toc: true
---

# Purge all process definitions

Delete selected process-definition versions and associated history after reviewing instance impact (c8.9+).

## Examples

```bash
c8volt ops purge all-process-definitions --bpmn-process-id order --dry-run
c8volt ops purge all-process-definitions --bpmn-process-id order --force --report-file definitions.md
```

## Standard purge

Select definition versions by key or filters. `--limit` caps selected definitions; expanded families can include instances outside those definitions.

Use `--dry-run` to review the selected definitions and affected instances without submitting changes.

Unfinished instances block deletion. `--force` cancels affected roots, waits for unfinished work to drain, deletes instance history, then deletes definitions. Suspended instances count as unfinished (c8.10+).

By default, confirm definition removal and any returned history-deletion batch. Required drain checks run before deletion. Deferred history deletion without a returned batch cannot be independently confirmed.

### Basic command flow

This diagram shows the closest standalone CLI commands for each operation. The
ops command coordinates these steps through services; it does not run the
commands as subprocesses.

```mermaid
flowchart TB
    A["get process-definition<br/>Select versions"] --> B["get process-instance<br/>Inspect affected families"]
    B -- "No unfinished instances" --> P["get process-definition<br/>Confirm zero unfinished instances for each selected definition"]
    B -- "Unfinished; no --force" --> X["Stop: deletion is blocked"]
    B -- "Unfinished; --force" --> D["cancel process-instance<br/>Request root cancellation"]

    D -- "Ordinary --force" --> F["get process-instance<br/>Wait for affected instances to become terminal or absent"]
    D -- "With --skip-listeners" --> J["get job<br/>Search approved scope for CANCELING task listeners"]
    J -- "Pending jobs" --> L["update job --complete<br/>Skip those handlers"]
    J -- "None found" --> G["Confirm approved instances are terminal or absent<br/>and no pending CANCELING task listeners remain"]
    L --> G
    F --> P
    G --> P

    P -- "Fail" --> Y["Stop without deleting"]
    P -- "Pass" --> H["delete process-instance<br/>Remove history, children first"]
    H --> I["delete process-definition<br/>Remove selected versions"]
    I --> Z["Confirm deletion result"]
```

With `--skip-listeners`, scoped job searches and completions repeat while
cancellation drains. The diagram shows one pass so the flow stays top to bottom.

## When cancellation must drain

For ordinary `--force`, the preview checks affected process instances for pending `CANCELING` task listener jobs. A finding appears before confirmation. The purge checks again while cancellation waits, since jobs can appear later. These checks are read only; a worker must handle a pending listener before cancellation can finish. A failed or incomplete check reports that its result is unknown, and a pending job alone does not prove that its worker is unavailable. The ordinary purge never completes listener jobs.

## Completing cancellation listeners

Use `--force --skip-listeners` on Camunda 8.9 and 8.10 when pending `CANCELING`
jobs of kind `TASK_LISTENER` would hold up cancellation. Completing those jobs
skips their handler logic. A worker can still win the race and run the handler.
The purge handles jobs only on the approved root instances and their
descendants, including owners that are still active.

```bash
c8volt ops purge all-process-definitions -b C89_SimpleUserTaskWithCancelingLsnr --force --skip-listeners --dry-run
```

The bundled `C89_SimpleUserTaskWithCancelingLsnr` and
`C810_SimpleUserTaskWithCancelingLsnr` examples each create a job of type
`c8volt-canceling-task-listener` when their user task is canceled. Use the model
for your Camunda version in an isolated environment: without a worker or explicit
job completion, cancellation can remain pending.

`--dry-run` shows the selected definitions, distinct roots and affected
instances without submitting any changes. Cancellation can create more
listener jobs after the preview. Interactive confirmation approves the
displayed instance scope.

### Unattended approval

`--auto-confirm` or supported `--automation` approves an unattended purge.
Listener completion still requires `--force --skip-listeners`.

### Retry after a cancellation request error

On retry, a fresh exact-key read can reconcile a root cancellation POST that
returns 404 or 409 if the approved root is absent or stopped. Either response
for the same still-active root can continue scoped listener handling within the
existing deadline, including when a listener appears after an empty search. Neither
response counts as an accepted request. The result and audit record the root
request and its observed resolution separately. An unverifiable root blocks
the retry. If a 404 or 409 remains unresolved at
the purge deadline, the purge reports a timeout and retains any completed
listener work in the result and audit. No deletion is submitted in these cases,
even with `--no-wait`.

### Pre-deletion checks

The purge checks all three conditions before deleting anything.

1. Every approved instance is terminal or confirmed absent.
2. A fresh, complete scoped listener search finds no pending cancellation
   listeners, and every targeted job outcome is resolved.
3. Every selected definition has zero unfinished instances.

### Reduced deletion waiting

The purge deletes approved instance history child first, then deletes the
selected definitions. Only explicit `--no-wait` skips the usual deletion
confirmation waits. All three checks still apply. Use `--report-file` for the
listener outcomes and the separate history and definition deletion evidence.
After a successful listener purge, normal human output summarizes reconciled
roots, completed listeners, history deletion, and definition deletion once.
Use `--verbose` for individual root and listener outcomes. With `--no-wait`,
the summary reports submitted deletion work instead of confirmed removal.

See the [shared ops controls](/ops/#shared-controls) for discovery, confirmation, tenant scope, and reports.

[Command reference](/cli/c8volt_ops_purge_all-process-definitions) · [get process-definition](/cli/c8volt_get_process-definition) · [delete process-definition](/cli/c8volt_delete_process-definition)
