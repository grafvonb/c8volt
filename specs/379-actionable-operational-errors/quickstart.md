# Validation Guide: Actionable Operational Errors

This guide is for implementation validation after the planned changes and regression fixtures exist. Planning itself runs document checks only. See [the CLI contract](contracts/cli-failures-and-local-embed.md) for output rules and [data-model.md](data-model.md) for unchanged outcome fields.

## Prerequisites and isolation

- Use branch `379-actionable-operational-errors`, Go 1.26.0 with pinned toolchain `go1.26.10`, and available project dependencies.
- Work from the repository root. Read `AGENTS.md`, this feature's artifacts, and `specs/ralph-implementation-rules.md` for Ralph execution.
- Inspect the chosen test functions/targets before execution. Only unit tests, test-owned HTTP servers/transports/files, and isolated command/subprocess/terminal fixtures are permitted. Do not run `integration-test*`, `integration-cli-*`, smoke workflows, integration build tags, or commands against a configured Camunda target.
- Tests must clear inherited `C8VOLT_*` configuration/profile/helper variables and install explicit temporary config. Reuse existing environment-isolation helpers rather than exposing credentials in logs. Keep helper-process variables explicit; do not let inherited proxies or configuration route requests outside test-owned targets. Reject unexpected targets with fixture transports.
- Clear inherited Go build flags using the command forms below. Check other inherited test/build settings cannot enable live helpers. No running Camunda service, Kubernetes context, deployment, target designation, or live cleanup is required.
- Use existing terminal fixtures for real terminal stdin with separate stdout/stderr. Availability limitations must be reported; pipe input or a mocked terminal check is not equivalent coverage.

## 1. Bootstrap and XML diagnostics

Add named command regressions `TestOperationalErrorBootstrap` and `TestOperationalErrorXML` (proposed names), extending existing process-definition/bootstrap/HTTP diagnostics fixtures. Ensure these names exist and are actually selected before treating a passing command as coverage.

```sh
env GOFLAGS= GOWORK=off go test ./cmd -run 'TestOperationalError(Bootstrap|XML)|TestCommandErrorEnvelopeProcessDefinition|TestGetProcessDefinitionLifecycleSearchDiagnostics|TestBootstrap|TestAPIDiagnosticsCommand' -count=1
```

Expected observations:

- Genuine eager cookie-login failure, with fixture username/password and encoded URL variants, uses the selected leaf's prepared logger and original exit policy. A deferred OAuth refusal alone does not cover this case.
- XML backend retrieval fails with its operation prefix and bounded reason, no XML/diagnostic stdout payload, and original classification. Successful XML and current JSON/keys-only rejection remain unchanged.
- Normal, verbose, quiet, WARN and ERROR retain exactly one final ERROR; full plain and structured records follow configured/inherited destinations, with separate sink capture where configured.
- Both output streams and any logger sink exclude raw URL/method/body/credential markers at ordinary/verbose levels. DEBUG by flag and configuration emits redacted evidence through the logger, independently of verbose and respecting quiet precedence.
- Local configuration validation, migration/fallback handling, request-rate precedence, cancellation, request counts and exit suppression remain covered.

## 2. Incident and partial variable-update failures

Add `TestOperationalErrorIncident`, `TestOperationalErrorProcessVariables`, and `TestOperationalErrorUserTaskVariables` (proposed names) beside the owning command tests. Extend existing outcome fixtures rather than building a separate service workflow.

```sh
env GOFLAGS= GOWORK=off go test ./cmd -run 'TestOperationalError(Incident|ProcessVariables|UserTaskVariables)|TestResolveIncidentCommand|TestRenderIncidentResolution|TestUpdateProcessInstanceOutcome|TestUpdateUserTaskPartial|TestUpdateUserTaskFunctionalAndHTTPDiagnostics|TestUpdateUserTaskOutputModes' -count=1
```

Expected observations:

- Incident resolution with one accepted item and one failed item renders `failed`, original class/detail, both items and accurate counters; no-wait cannot override failure. Update the existing regression that incorrectly expects `accepted`.
- Incident no-item failure and non-generic operation errors retain original classification/exit instead of a generic renderer failure. Dry-run lookup failure is still a failure without claiming submission.
- Process-instance and user-task partial updates retain all results and original exits. JSON decoding produces exactly one envelope followed by EOF, including quiet+JSON and supported confirmation controls; stderr has no duplicate human failure.
- Repeated failures seeded with distinct URL, method, body, credential and key markers produce one bounded aggregate ERROR at normal, verbose, quiet, WARN and ERROR levels. Check all streams/sinks, full severity/format records, and group/count bounds; raw per-resource error text is absent.
- DEBUG by flag and configured level exposes existing redacted HTTP diagnostics, never diagnostic stdout. Normal and verbose alone do not.
- Acceptance and confirmation remain distinct, including accepted confirmation failures, skipped fail-fast work, and user-task shared scope outcomes. Preserve each command's supported keys-only qualification and one key per line.
- A failing output writer does not trigger a second JSON renderer or replace an existing operation error's exit classification.

The assertions must fail if a developer substitutes a direct stderr print for the logger or exposes the raw aggregate at normal level. A substring match is insufficient.

## 3. Local embedded operations and scoped configuration

Add `TestOperationalErrorLocalEmbed` and config regression `TestResolveEffectiveLocalConfig` (proposed names), covering base/profile/environment precedence and remote-only malformed numeric inputs. Keep the full resolver's current tests as controls.

```sh
env GOFLAGS= GOWORK=off go test ./config -run 'TestResolveEffectiveLocalConfig|TestResolveEffectiveConfig|TestResolveRequestRate|TestLog|TestAppNormalize' -count=1
env GOFLAGS= GOWORK=off go test ./cmd -run 'TestOperationalErrorLocalEmbed|TestEmbed|TestBypassRootBootstrap|TestCompletion|TestBootstrapMigration' -count=1
```

Expected observations:

- `embed list` and `embed export` succeed with unavailable cookie/token auth, missing/invalid remote URLs/credentials, and malformed remote-only config values in base/profile/environment. Assert no remote service construction and zero auth/gateway/version requests with a rejecting fixture.
- Readable-config/profile selection, CLI/env/profile/base/default precedence, valid logging settings, omitted version defaults, explicit empty/unsupported version rejection, and invalid local input remain deterministic.
- Listing selection/output and export patterns, explicit cross-version names, no-match errors, existing-file/force behavior, destination errors, and bytes are preserved. Use test-owned directories only.
- `embed deploy` still requires full remote configuration/services. Ordinary full resolution still rejects remote invalid values. Repeated invocation cannot gain a hidden remote dependency.

## 4. Successful output, no-op, and prompt regressions

```sh
env GOFLAGS= GOWORK=off go test ./cmd -run 'TestUpdateProcessInstanceTerminal|TestUpdateUserTaskTerminal|TestUpdateProcessInstanceOutcomeHumanModes|TestUpdateUserTaskOutputModes|TestResolveIncidentCommand_DryRun|TestResolveIncidentCommand_Skips|TestEmbed' -count=1
```

Extend these existing command/terminal fixtures where needed for successful mutation, dry-run, no-change, abort, auto-confirm/automation, and supported no-wait modes. Capture stdout/stderr separately. Require human stdout to be empty for mutation summaries, complete INFO records at the configured/inherited logger destination, suppression under WARN/ERROR and quiet, and requested machine output independent of quiet. Prompts remain plain configured stderr with existing eligibility, wording/defaults, EOF and abort behavior. Use real terminal stdin to prove eligible no-change completion remains prompt-free; retain nonempty prompt controls.

## 5. Formatting, documentation, and broader regression

Run `gofmt` on touched Go files. After command help/metadata, README, and relevant configuration guidance are updated, regenerate CLI references:

```sh
env GOFLAGS= GOWORK=off make docs-content
git diff --check
```

The generator constructs command metadata; it must not execute remote operations. Review generated changes instead of editing `docs/cli` directly. Verify referenced local files and relative documentation links.

After focused tests pass, shared root/context and configuration changes justify one full race-enabled regression run:

```sh
env GOFLAGS= GOWORK=off make test
```

Verify `make test` still means untagged `go test ./... -race -count=1` and cannot enable live tests through inherited settings. Do not substitute `make all` or integration targets. Do not repeat successful checks merely for a docs edit or commit.

Record actual commands, matched test names, outcomes, routing/error-boundary review, and any unavailable checks in implementation progress. This guide records expected coverage, not completed tests. Real-engine behavior remains unverified by this isolated workflow and is not an implementation completion gate.
