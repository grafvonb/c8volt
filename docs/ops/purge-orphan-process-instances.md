---
title: "Purge Orphan Process Instances"
permalink: /ops/purge-orphan-process-instances/
parent: "C8 Ops CLI"
nav_order: 6
has_toc: true
---

# Purge orphan process instances

Find child process instances whose parent is missing, then plan deletion of their affected families.

## Examples

```bash
c8volt ops purge orphan-process-instances --dry-run
c8volt ops purge orphan-process-instances --state completed --report-file orphans.md
```

## Execution

`--limit` caps child candidates inspected, including candidates that still have a parent. The preview expands each orphan's affected family.

Unfinished instances require `--force`. Deletion processes children before parents and waits for disappearance by default. Required cancellation checks run before deletion.

### Basic command flow

The boxes show the closest standalone CLI commands. The ops command coordinates
these steps through services; it does not run the commands as subprocesses.

```mermaid
flowchart TB
    A["get process-instance<br/>Find children whose parents are missing"] --> B["Expand orphan families<br/>Preview affected instances"]
    B -- "Unfinished; no --force" --> X["Stop without deleting"]
    B -- "Unfinished; --force" --> C["cancel process-instance<br/>Wait until affected instances become terminal"]
    B -- "All affected instances finished" --> D["delete process-instance<br/>Remove children before parents"]
    C --> D
    D --> E["get process-instance<br/>Confirm deleted instances are absent"]
```

See the [shared ops controls](/ops/#shared-controls) for discovery, confirmation, tenant scope, and reports.

[Command reference](/cli/c8volt_ops_purge_orphan-process-instances) · [get process-instance](/cli/c8volt_get_process-instance) · [delete process-instance](/cli/c8volt_delete_process-instance)
