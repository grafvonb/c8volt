---
title: "c8volt ops purge all-process-definitions"
nav_exclude: true
---

## c8volt ops purge all-process-definitions

Purge all selected process definitions

### Synopsis

Delete selected process definitions and associated history. Select
definitions by key or filters and use --dry-run to review their affected scope.
Unfinished instances block deletion. With --force, the workflow cancels
affected roots and waits for them to stop. By default, confirm removal and
wait for deletion outcomes.

Ordinary --force reports pending CANCELING task listeners but does not complete
them. On Camunda 8.9 and 8.10, --force --skip-listeners can complete eligible
TASK_LISTENER jobs in the approved scope, skipping their handlers; cancellation
may create more jobs after preview. Before deletion, approved instances must
stop, a complete scoped listener search must find no pending jobs, and selected
definitions must drain. Every targeted listener outcome must be resolved.

Use --auto-confirm or supported --automation for unattended approval.
--no-wait skips deletion confirmation only. Use --report-file to save an audit.
See the definition purge guide for retry behavior and audit details.

```
c8volt ops purge all-process-definitions [flags]
```

### Examples

```
  c8volt ops purge all-process-definitions --bpmn-process-id order --dry-run
  c8volt ops purge all-process-definitions --bpmn-process-id order --force --report-file purge.md
  c8volt ops purge all-process-definitions -b C89_SimpleUserTaskWithCancelingLsnr --force --skip-listeners --dry-run
```

### Options

```
  -n, --batch-size int32               process definitions per discovery page (server maximum 1000) (default 1000)
  -b, --bpmn-process-id string         BPMN process ID to filter candidate process definitions
      --dry-run[=true|false]           discover and validate process-definition cleanup without submitting deletion requests
      --fail-fast[=true|false]         stop scheduling validation or deletion work after the first error
      --force[=true|false]             force cancellation of affected unfinished process instances before deleting process definitions
  -h, --help[=true|false]              help for all-process-definitions
  -k, --key string                     process definition key to select for candidate discovery
      --latest[=true|false]            only include the latest matching process-definition version(s)
  -l, --limit int32                    maximum number of matching process definitions to freeze for purge; omit to discover all matches
      --no-wait[=true|false]           return after deletion requests are accepted without deletion confirmation
      --no-worker-limit[=true|false]   use all queued jobs as workers when --workers is unset
      --pd-version int32               process definition version to filter candidate discovery
      --pd-version-tag string          process definition version tag to filter candidate discovery
      --report-file string             write an audit report to the given path
      --report-format string           audit report format: markdown, json (default inferred from report-file extension)
      --skip-listeners[=true|false]    complete CANCELING task listeners in the approved cancellation scope (requires --force)
  -w, --workers int                    maximum concurrent workers; omit for an automatic limit
```

### Options inherited from parent commands

```
      --all-tenants[=true|false]        search all accessible tenants; cannot combine with --tenant
  -y, --auto-confirm[=true|false]       auto-confirm prompts for non-interactive use
      --automation[=true|false]         enable non-interactive mode for commands that explicitly support it
      --config string                   path to config file
      --debug[=true|false]              enable debug logging
  -j, --json[=true|false]               output as JSON (where applicable)
      --keys-only[=true|false]          output keys only (where applicable)
      --log-level string                log level (debug, info, warn, error) (default "info")
      --no-indicator[=true|false]       disable transient terminal activity indicators
      --no-version-check[=true|false]   skip the automatic advisory gateway version check
      --profile string                  config active profile name to use (e.g. dev, prod)
  -q, --quiet[=true|false]              suppress output except errors
      --request-rate float              maximum shared request starts per second (fractions allowed; 0 disables pacing)
      --tenant string                   tenant for discovery and creation; explicit keys use backend authorization
      --timeout duration                HTTP request timeout (default 30s)
  -v, --verbose[=true|false]            show additional output
```

### SEE ALSO

* [c8volt ops purge]({{ "/cli/c8volt_ops_purge" | relative_url }})	 - Discover destructive operational cleanup workflows

