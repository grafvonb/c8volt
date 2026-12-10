---
title: "Configuration"
permalink: /configuration/
nav_order: 7
has_toc: true
---

# Configuration

Set the gateway URL, authentication, and Camunda version before running operational commands. These examples target Camunda 8.10. Match `app.camunda_version` to your cluster; 8.9 and 8.8 remain supported.

## Local cluster

Save `config.yaml` in your working directory, or pass `--config /path/to/config.yaml`:

```yaml
app:
  camunda_version: "8.10"
apis:
  camunda_api:
    base_url: "http://localhost:8080"
auth:
  mode: "none"
```

Without `--config`, c8volt searches the working directory, then the XDG and user configuration directories, then `/etc/c8volt`. The built-in version default remains 8.9; set 8.10 explicitly as shown. Use `c8volt config template` for the full template, or the release archive's `config.example.yaml`.

## Protected cluster

For OAuth, replace the authentication block and set the gateway URL under `apis.camunda_api.base_url`:

```yaml
auth:
  mode: "oauth2"
  oauth2:
    token_url: "https://login.example.com/oauth"
    client_id: "c8volt"
    client_secret: ""
```

Set `token_url` to the provider path before `/token`; c8volt appends `/token`. Supply the secret through `C8VOLT_AUTH_OAUTH2_CLIENT_SECRET`. Cookie authentication is also supported; see the [config reference](/cli/c8volt_config).

## Profiles and precedence

Settings resolve as **flag > environment > profile > base config > default**. Profiles override the base settings:

```yaml
profiles:
  production:
    app:
      camunda_version: "8.10"
      tenant: "tenant-a"
    apis:
      camunda_api:
        base_url: "https://camunda.example.com"
```

```bash
c8volt --profile production config validate
c8volt --profile production config test-connection
c8volt --profile production config show
```

`config show` redacts secrets. Validation is local; `test-connection` contacts Camunda and uses the same topology response to check the gateway version. Failures report a concise reason and a suggested check, including network, TLS and authentication problems. Other API commands run an automatic version advisory before their operation. A mismatch warns without changing the configured adapter.

## Offline embedded resources

`embed list` and `embed export` read only local selection and reporting settings: the configuration source, selected profile, Camunda version, logging, automation and exit-code controls. The usual flag > environment > profile > base > default precedence applies; logging remains outside profiles.

Neither command initializes remote services, authenticates, or checks the gateway version. Missing or invalid remote-only authentication, API, HTTP, paging and backoff settings are ignored, including malformed numeric values in base configuration, selected/inactive profiles and environment variables. Malformed configuration files, unknown selected profiles, invalid local settings and invalid flag syntax still fail. An omitted version keeps the 8.9 default; an explicitly empty or unsupported version is rejected.

```bash
c8volt embed list --with-paths
c8volt embed export --all --out ./fixtures
c8volt embed export --file 'processdefinitions/C810_*.bpmn' --out ./fixtures
```

Listing and export `--all` select the configured version. Explicit names and quoted globs can export other version families. Existing files require `--force` to overwrite. Export summaries are INFO logger records, suppressed by quiet or WARN/ERROR levels; listing results remain on stdout, including requested JSON. `embed deploy` and other remote commands retain full remote validation and authentication.

## Tenant scope

`app.tenant` sets the default tenant. `--tenant tenant-a` overrides it; `--all-tenants` clears the discovery filter within the authenticated identity's access. The two flags cannot be combined. Explicit keys use backend authorization without discovery filtering. Creation, deployment, and smoke tests require one destination tenant.

## Timeouts and load

`--timeout` bounds an HTTP request; it does not set a job timeout. Use `update job --set-timeout` for that. Workflow waiting uses the backoff settings in the full config template.

Use `--request-rate 10` to pace shared request starts per second. The default, zero, disables pacing. Pacing does not change worker concurrency or extend timeouts.

## Output and diagnostics

Query results, JSON, and keys use stdout. Human mutation summaries and diagnostics use the configured logger; interactive prompts use stderr. `--quiet` suppresses informational output while retaining errors and requested machine results.

Known connection and authentication failures explain the cause and suggest a next check without DEBUG. For example, an authentication service connection refusal directs you to check its configured host, port, and availability. Unknown failures retain their existing error class; machine error details and exit codes are unchanged.

Authentication startup (including cookie login) and process-definition XML retrieval failures use the selected command's configured logger and format at ERROR level, even under `--quiet` or WARN/ERROR logging. Normal and verbose diagnostics exclude credentials, full request URLs, and response bodies. Cookie credentials are also omitted from DEBUG HTTP records. Local configuration failures retain their validation details. Authentication bootstrap failures on commands supporting the shared JSON contract return one failed envelope with the original error evidence and exit policy; XML retains its existing JSON/keys-only restrictions.

Incident resolution and process-instance/user-task variable updates keep the original failure exit and all available partial results. `--no-wait` does not turn a failed operation into an accepted result, and a dry-run or skipped incident does not claim submission. JSON emits one failed envelope without a duplicate error record. Other formats log one compact aggregate ERROR, including under quiet and WARN/ERROR levels. Accepted-but-unconfirmed writes remain visible; user-task counts describe tasks, not physical scope writes. If writing the result fails, c8volt logs a bounded output error without attempting a second envelope or replacing an existing operation failure's exit class.

Use `--verbose` for per-resource outcomes. `--debug` or `log.level: debug` enables redacted HTTP diagnostics independently of verbose. Configure logging with `log.level` and `log.format`; formats are `plain-time`, `plain`, `text`, and `json`.
