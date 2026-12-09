---
title: "c8volt embed export"
nav_exclude: true
---

[CLI Reference]({{ "/cli/" | relative_url }})
## c8volt embed export

Export bundled BPMN fixtures to local files

### Synopsis

Export bundled BPMN fixtures to local files.

Use --all for the configured Camunda version, or repeat --file with exact names or quoted globs.
Runs locally without authentication or a gateway connection; remote-only settings are ignored.
Configuration must still be readable, with a valid profile, Camunda version, and logging settings.

```
c8volt embed export [flags]
```

### Examples

```
  c8volt embed export --all --out ./fixtures
  c8volt embed export --file 'processdefinitions/C810_*.bpmn' --out ./fixtures
  c8volt embed export --file processdefinitions/<embedded-process>.bpmn --out ./fixtures
```

### Options

```
      --all            export all embedded files for the configured Camunda version
  -f, --file strings   embedded file(s) or a glob pattern to export (repeatable, quote patterns in the shell like zsh)
      --force          overwrite if destination file exists
  -h, --help           help for export
  -o, --out string     output base directory (default ".")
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

