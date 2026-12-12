---
title: "c8volt update job"
nav_exclude: true
---

[CLI Reference]({{ "/cli/" | relative_url }})
## c8volt update job

Update a job or complete selected jobs

### Synopsis

Update job retries or timeout, or submit worker outcomes.

Use --set-retries to change retries. --set-timeout requires an activated job.
Inherited --timeout controls HTTP requests only. Use --complete, --fail with
--set-retries, or --throw-bpmn-error with --set-error-code. Add
--set-error-message for context.

Completion accepts job keys or filters. Job and process filters combine with
AND. --state selects jobs and --pi-state selects instances. Scoped job type,
worker and element ID filters match literally. --retries matches job retries,
including zero. Other actions require one key.

Inspection and update discover jobs independently. Job selection and process
membership for an update are frozen before confirmation. Update then rechecks
each selected job. Empty scopes require no confirmation. Incomplete discovery
prevents completion. Completing a task listener skips its handler.

Preview with --dry-run. Retry updates are verified. Timeout updates and worker
outcomes return after acceptance. JSON retains partial failures. Operation
errors keep their exit codes if stdout fails.

```
c8volt update job [-] [flags]
```

### Examples

```
  c8volt update job --key <job-key> --set-retries 3 --dry-run
  c8volt update job --key <job-key> --set-retries 3
  c8volt update job --key <job-key> --complete --set-vars '{"approved":true}'
  c8volt update job -b order --pi-state active --kind TASK_LISTENER --listener-event-type CANCELING --complete --dry-run
```

### Options

```
  -n, --batch-size int32                jobs per discovery page for selector completion (default 1000)
      --bid string                      exact process instance business ID (Camunda 8.10+)
  -b, --bpmn-process-id string          BPMN process ID to filter jobs
      --children-only                   require child process instances
      --complete                        complete the job through the worker outcome API
      --direct-incidents-only           require process instances with direct active incidents
      --dry-run                         preview job updates without submitting mutation
      --element-id string               BPMN element ID selector for --complete
      --element-instance-key string     element instance key selector for --complete
      --end-date-after string           require process instance end date >= YYYY-MM-DD
      --end-date-before string          require process instance end date <= YYYY-MM-DD
      --end-date-newer-days int         require process instance end date at most N days ago (0 means today) (default -1)
      --end-date-older-days int         require process instance end date at least N days ago (default -1)
      --fail                            report a technical job failure
      --fail-fast                       stop scheduling new completions after the first unsatisfied outcome
  -h, --help                            help for job
      --incident-error-message string   case-insensitive incident error message substring (requires --direct-incidents-only)
      --incident-error-type string      case-insensitive incident error type (requires --direct-incidents-only)
      --incidents-only                  require process instances with incidents
  -k, --key stringArray                 job key to update; for --complete, repeat or use comma-separated keys and stdin '-'
      --kind string                     job kind selector for --complete; case-insensitive
  -l, --limit int32                     maximum unique selector completion targets; 0 means uncapped
      --listener-event-type string      listener event selector for --complete; case-insensitive
      --no-incidents-only               require process instances without incidents
      --no-wait                         skip retry confirmation; bulk completion permits one reconciliation read without polling
      --no-worker-limit                 use all queued jobs as workers when --workers is unset
      --orphan-children-only            require child process instances with missing parents
      --parent-key string               parent process instance key to filter owning instances
      --pd-key string                   process definition key (exclusive with --bpmn-process-id, --pd-version, and --pd-version-tag)
      --pd-version int32                process definition version (requires --bpmn-process-id)
      --pd-version-tag string           process definition version tag (requires --bpmn-process-id)
      --pi-key stringArray              process instance key to filter jobs (repeat or separate keys with commas)
      --pi-state string                 process instance state: all, active, suspended (Camunda 8.10+), completed, canceled, terminated (default "all")
      --retries int32                   exact retry count selector with keyless --complete (including 0)
      --roots-only                      require root process instances
      --set-bid string                  assign the first business ID atomically with --complete (only c8.10+)
      --set-error-code string           BPMN error code to submit with --throw-bpmn-error
      --set-error-message string        operator message for worker outcome modes
      --set-retries int32               retry count to set or remaining retries for --fail (including 0)
      --set-retry-backoff string        duration before a failed job becomes retryable, for example 60s, 5m, or 1h
      --set-timeout string              timeout duration to submit for the job, for example 60s, 5m, or 1h
      --set-vars string                 JSON object with variables for BPMN error or completion outcomes
      --start-date-after string         require process instance start date >= YYYY-MM-DD
      --start-date-before string        require process instance start date <= YYYY-MM-DD
      --start-date-newer-days int       require process instance start date at most N days ago (0 means today) (default -1)
      --start-date-older-days int       require process instance start date at least N days ago (default -1)
  -s, --state string                    job state selector for --complete; case-insensitive
      --throw-bpmn-error                throw a BPMN error; requires --set-error-code
      --type string                     job type selector for --complete
      --var stringArray                 require variable equality or advanced clause(s) (repeat or separate clauses with commas)
      --var-exists stringArray          require variable name(s) to exist (repeat or separate names with commas)
      --var-like stringArray            require variable value pattern clause(s) (repeat or separate clauses with commas)
      --worker string                   worker name selector for --complete
  -w, --workers int                     maximum concurrent completion workers; omit for an automatic limit
```

### Options inherited from parent commands

```
      --all-tenants          search all accessible tenants; cannot combine with --tenant
  -y, --auto-confirm         auto-confirm prompts for non-interactive use
      --automation           enable non-interactive mode for commands that explicitly support it
      --config string        path to config file
      --debug                enable debug logging
  -j, --json                 output as JSON (where applicable)
      --keys-only            output keys only (where applicable)
      --log-level string     log level (debug, info, warn, error) (default "info")
      --no-indicator         disable transient terminal activity indicators
      --no-version-check     skip the automatic advisory gateway version check
      --profile string       config active profile name to use (e.g. dev, prod)
  -q, --quiet                suppress output except errors
      --request-rate float   maximum shared request starts per second (fractions allowed; 0 disables pacing)
      --tenant string        tenant for discovery and creation; explicit keys use backend authorization
      --timeout duration     HTTP request timeout (default 30s)
  -v, --verbose              show additional output
```

### SEE ALSO

* [c8volt update]({{ "/cli/c8volt_update" | relative_url }})	 - Update existing resources

