---
title: "Execute Smoke Test"
permalink: /ops/execute-smoke-test/
parent: "C8 Ops CLI"
nav_order: 8
has_toc: true
---

# Execute smoke test

Check that a profile can connect, deploy a bundled fixture, start instances, inspect their families, and clean up.

## Examples

```bash
c8volt ops execute smoke-test --dry-run
c8volt ops execute smoke-test --report-file smoke-test.md
```

## Execution

Dry-run checks connectivity and previews the steps without deploying or starting instances. The workflow requires one destination tenant and rejects `--all-tenants`.

Execution creates and deletes cluster data. Cleanup tracks every deployed fixture definition, including dependencies, and removes it only when no unrelated instances use it. Identical deployments can reuse existing definition versions, which cleanup can also remove. Retained or failed cleanup is reported.

Deployment and instance creation are confirmed before inspecting the families.

### Basic command flow

The boxes show the closest standalone CLI commands. The ops command coordinates
these steps through services; it does not run the commands as subprocesses.

```mermaid
flowchart TB
    A["get cluster topology<br/>Check cluster connectivity"]
    A -- "--dry-run" --> Z["Show planned steps without changing cluster data"]
    A -- "Execute" --> B["deploy process-definition<br/>Deploy the bundled fixture and dependencies"]
    B --> C["run process-instance<br/>Start the requested instances"]
    C --> D["walk process-instance<br/>Inspect the created families"]
    D --> E["delete process-instance<br/>Remove the created families"]
    E --> F["get process-instance<br/>For each deployed definition, check for unrelated instances"]
    F -- "Unused" --> G["delete process-definition<br/>Remove eligible deployed definitions"]
    F -- "In use" --> H["Retain the definition and report why"]
    G --> I["Report the observed outcome"]
    H --> I
```

See the [shared ops controls](/ops/#shared-controls) for discovery, confirmation, tenant scope, and reports.

[Command reference](/cli/c8volt_ops_execute_smoke-test) · [config test-connection](/cli/c8volt_config_test-connection) · [run process-instance](/cli/c8volt_run_process-instance) · [walk process-instance](/cli/c8volt_walk_process-instance)
