---
title: "Execute Retention Policy"
permalink: /ops/execute-retention-policy/
parent: "C8 Ops CLI"
nav_order: 2
has_toc: true
---

# Execute retention policy

Delete finished process instances older than the retention age. The workflow fixes the candidate set, plans family deletion, and records the outcome.

## Examples

```bash
c8volt ops execute retention-policy --retention-days 90 --bpmn-process-id order --dry-run
c8volt ops execute retention-policy --retention-days 90 --bpmn-process-id order --auto-confirm --report-file retention.md
```

## Execution

The age filter uses instance end dates. `--limit` caps eligible selected instances; family expansion can include newer relatives. Review that scope before scheduling recurring cleanup.

Instances whose root is still unfinished are skipped, even with `--force`. Unfinished descendants of a finished root require `--force`.

Deletion processes children before parents and waits for disappearance by default. Required cancellation checks run before deletion.

### Basic command flow

The boxes show the closest standalone CLI commands. The ops command coordinates
these steps through services; it does not run the commands as subprocesses.

```mermaid
flowchart TB
    A["get process-instance<br/>Find finished instances older than the retention age"] --> B["Expand affected families<br/>Preview every instance deletion can reach"]
    B -- "Root still unfinished" --> X["Skip that family"]
    B -- "Unfinished descendants; no --force" --> Y["Stop without deleting"]
    B -- "Unfinished descendants; --force" --> C["cancel process-instance<br/>Wait for affected descendants to become terminal"]
    B -- "All affected instances finished" --> D["delete process-instance<br/>Remove children before parents"]
    C --> D
    D --> E["get process-instance<br/>Confirm deleted instances are absent"]
```

See the [shared ops controls](/ops/#shared-controls) for discovery, confirmation, tenant scope, and reports.

[Command reference](/cli/c8volt_ops_execute_retention-policy) · [get process-instance](/cli/c8volt_get_process-instance) · [delete process-instance](/cli/c8volt_delete_process-instance)
