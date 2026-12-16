---
title: "c8volt get job"
nav_exclude: true
---

[CLI Reference]({{ "/cli/" | relative_url }})
## c8volt get job

Inspect or search jobs

### Synopsis

Inspect a job by key or search jobs within a process scope.

Job predicates and process predicates combine with AND. Use --state for job
state, --pi-state for process instance state, and --listener-event-type for
the event that triggered a listener job. --pi-key accepts one or more owning
instance keys and cannot be combined with process search predicates.
--key performs an exact job lookup and excludes search filters.
Process filters and multiple --pi-key values use literal job type, worker and
element ID matching.

Use --retries 0 to find jobs with no retries remaining. --batch-size sets the
job page size, --limit caps matching jobs, and --total counts all matches.
An empty scope returns an empty result. Incomplete discovery fails the command.

Inspection and update discover jobs independently. Manual task-listener
completion skips the listener's handler.

```
c8volt get job [flags]
```

### Examples

```
  c8volt get job --key <job-key>
  c8volt get job --state failed --retries 0 --limit 10
  c8volt get job -b order --pi-state active --kind TASK_LISTENER --listener-event-type CANCELING
  c8volt get job --pi-key 2251799813711000,2251799813711001 --keys-only
```

### Options

```
  -n, --batch-size int32                number of jobs to request per page; does not cap total results (max limit 1000 enforced by server) (default 1000)
      --bid string                      exact process instance business ID (Camunda 8.10+)
  -b, --bpmn-process-id string          BPMN process ID to filter jobs
      --children-only                   require child process instances
      --direct-incidents-only           require process instances with direct active incidents
      --element-id string               BPMN element ID to filter in search mode
      --element-instance-key string     element instance key to filter in search mode
      --end-date-after string           require process instance end date >= YYYY-MM-DD
      --end-date-before string          require process instance end date <= YYYY-MM-DD
      --end-date-newer-days int         require process instance end date at most N days ago (0 means today) (default -1)
      --end-date-older-days int         require process instance end date at least N days ago (default -1)
      --error-message-limit int         maximum characters to show for error messages; 0 keeps full messages
  -h, --help                            help for job
      --incident-error-message string   case-insensitive incident error message substring (requires --direct-incidents-only)
      --incident-error-type string      case-insensitive incident error type (requires --direct-incidents-only)
      --incidents-only                  require process instances with incidents
  -k, --key string                      job key for exact lookup; omit to list or search jobs
      --kind string                     Camunda job kind to filter in search mode; case-insensitive
  -l, --limit int32                     maximum number of matching jobs to return across all pages; omit to continue through all matches
      --listener-event-type string      listener event type to filter in search mode; case-insensitive
      --no-incidents-only               require process instances without incidents
      --orphan-children-only            require child process instances with missing parents
      --parent-key string               parent process instance key to filter owning instances
      --pd-key string                   process definition key (exclusive with --bpmn-process-id, --pd-version, and --pd-version-tag)
      --pd-version int32                process definition version (requires --bpmn-process-id)
      --pd-version-tag string           process definition version tag (requires --bpmn-process-id)
      --pi-key stringArray              process instance key to filter jobs (repeat or separate keys with commas)
      --pi-state string                 process instance state: all, active, suspended (Camunda 8.10+), completed, canceled, terminated (default "all")
      --retries int32                   exact retry count to filter in search mode
      --roots-only                      require root process instances
      --start-date-after string         require process instance start date >= YYYY-MM-DD
      --start-date-before string        require process instance start date <= YYYY-MM-DD
      --start-date-newer-days int       require process instance start date at most N days ago (0 means today) (default -1)
      --start-date-older-days int       require process instance start date at least N days ago (default -1)
  -s, --state string                    Camunda job state to filter in search mode; case-insensitive
      --total                           return only the numeric total of matching jobs
      --type string                     job type to filter in search mode
      --var stringArray                 require variable equality or advanced clause(s) (repeat or separate clauses with commas)
      --var-exists stringArray          require variable name(s) to exist (repeat or separate names with commas)
      --var-like stringArray            require variable value pattern clause(s) (repeat or separate clauses with commas)
      --worker string                   worker name to filter in search mode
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

* [c8volt get]({{ "/cli/c8volt_get" | relative_url }})	 - Inspect cluster, process, job, element, incident, tenant, and resource state

