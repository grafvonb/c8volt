---
title: "c8volt embed list"
nav_exclude: true
---

[CLI Reference]({{ "/cli/" | relative_url }})
## c8volt embed list

List bundled BPMN fixture files

### Synopsis

List bundled BPMN fixture files for the configured Camunda version.

Use before embed deploy or embed export to find exact file names. The selection matches embed deploy --all.
Runs locally without authentication or a gateway connection; remote-only settings are ignored.
Configuration must still be readable, with a valid profile, Camunda version, and logging settings.

```
c8volt embed list [flags]
```

### Examples

```
  c8volt embed list
  c8volt embed list --with-paths
  c8volt --json embed list
```

### Options

```
  -h, --help         help for list
      --with-paths   show full embedded file paths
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

