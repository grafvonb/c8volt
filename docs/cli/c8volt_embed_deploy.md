---
title: "c8volt embed deploy"
nav_exclude: true
---

[CLI Reference]({{ "/cli/" | relative_url }})
## c8volt embed deploy

Deploy bundled BPMN fixtures

### Synopsis

Deploy bundled BPMN fixtures.

Use `--all` for the configured Camunda version, or pass one or more `--file` names from `embed list`. Full embedded paths from `embed list --with-paths` also work. Add --run to start one process instance per deployed process definition. --all-tenants is not supported because deployment requires one destination tenant.

```
c8volt embed deploy [flags]
```

### Examples

```
  c8volt embed deploy --all
  c8volt embed deploy --file C810_SimpleUserTask.bpmn
```

### Options

```
      --all            deploy all embedded files for the configured Camunda version
  -f, --file strings   embedded filename(s) from embed list or full embedded paths (repeatable)
  -h, --help           help for deploy
      --no-wait        return after deployment is accepted
      --run            start one process instance per deployed process definition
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

* [c8volt embed]({{ "/cli/c8volt_embed" | relative_url }})	 - Use bundled BPMN fixtures

