# Research: Actionable Operational Errors

Date: 2026-11-20. Scope: [spec.md](spec.md), issue #379. Findings are from repository inspection; no runtime reproduction or live-service check was performed. The plan skill's research agents investigated bootstrap/local configuration and shared rendering/XML; mutation reporting was investigated in the primary planning session.

## Questions resolved

| Question | Resolution |
| --- | --- |
| Is the #381 formatter available? | Yes: `boundedCommandFailureReason` already delegates typed connection recognition and preserves request-rate precedence. |
| Why can bootstrap ignore configured logging? | Local context is created before authentication, but attached to the leaf only after remote initialization succeeds; ordinary bootstrap reporting also selects the root. |
| Why does failed incident JSON look successful? | The renderer receives results without the operation error and calls the success/accepted renderer. |
| Why can incident exit classification change? | The human renderer creates a generic error when result counts include failures, preempting the original operation error. |
| Why do partial variable failures disappear under quiet? | Their human renderer emits INFO records, then the command exits without an ERROR diagnostic. It also interpolates raw per-item error text. |
| Is a bootstrap bypass sufficient for offline embeds? | No. Export calls `NewCli`, and full configuration decoding can reject remote-only fields before bypass. |
| Are new models or execution mechanics needed? | No. Existing service results and original operation errors carry the required facts. |

## Decision 1: Reuse bounded human overrides at named boundaries

**Decision**: Use the existing `handleCommandError` human-message override and `boundedCommandFailureReason` for affected remote failures. Keep the original wrapped error for normalization, machine evidence, and exit resolution.

**Rationale**: `cmd/cmd_views_contract.go` already separates human text from `resultEnvelopeForError`; `cmd/cmd_views_config_test_connection.go` owns recognized connection wording. `cmd/get_processdefinition.go:runGetProcessDefinitionXML` still uses raw `ferrors.HandleAndExit`, unlike the nearby by-key branch. XML rejects JSON/keys-only in `validateProcessDefinitionXMLFlags`; this guard stays intact.

**Alternatives considered**: Changing `ferrors` or every `handleCommandError` caller would rewrite unrelated validation messages. Sanitizing or replacing original errors would change machine evidence. Neither is necessary.

## Decision 2: Preserve bootstrap context and selected command

**Decision**: Attach the prepared local context before remote validation/initialization, report ordinary bootstrap failures against the selected leaf, and apply a bounded human override specifically to remote authentication/transport failures. Preserve migration reporting and local validation fallback.

**Rationale**: `cmd/root.go` currently installs context after `installRemoteCommandServices`; `Execute` uses the root except for migration errors. `cmd/bootstrap_errors.go` otherwise logs raw normalized errors through `ferrors.HandleAndExit`. `cmd/root_services.go` already annotates initialization failures using `httpc.AuthenticationFailure`. A cookie `Init` failure can contain the entire login URL.

**Alternatives considered**: A new fallback/global logger loses command configuration; blanket bounding loses useful local configuration messages. Use existing bootstrap helpers when configuration/logging cannot yet be prepared. Do not assume a child context is visible from the root.

## Decision 3: Retain existing DEBUG redaction

**Decision**: Leave cookie request mechanics and HTTP diagnostic redaction intact unless new isolated failing-login assertions expose a gap.

**Rationale**: `internal/services/auth/cookie/service.go` uses the existing login query contract. `internal/services/httpc/diagnostics_redaction.go` collects configured and URL secrets, removes sensitive query fields, and covers encoded variants. `diagnostics.go` emits redacted evidence through DEBUG. Successful cookie redaction already has coverage; failing eager startup needs command-level coverage.

**Alternatives considered**: Removing diagnostic evidence reduces troubleshooting value; logging raw errors at DEBUG would bypass the existing redaction boundary. No new sanitizer or transport redesign is planned.

## Decision 4: Make mutation rendering error-aware

**Decision**: Pass the original operation error into incident result rendering; select failure before success/no-wait; use `resultEnvelopeForError` with the unchanged partial payload. Remove synthetic incident operation errors from the renderer. Commands retain exit ownership after one render.

**Rationale**: `cmd/resolve_incident.go` currently renders first. `cmd/cmd_views_resolve.go:renderIncidentResolutionResults` emits an accepted/succeeded envelope without error evidence, or returns a generic human failure. `TestResolveIncidentCommand_JSONPartialFailurePrintsSingleEnvelope` currently asserts the incorrect `accepted` outcome and must be corrected. The nearby element-variable command already demonstrates failure-first rendering and exit without a second envelope.

**Alternatives considered**: Adding a second error envelope loses the single-value contract. Inferring classification from result strings loses typed evidence. Changing service execution is unnecessary.

## Decision 5: Aggregate safe failures once, retain raw evidence only in machine results

**Decision**: For incident resolution and the two named partial variable-update paths, format one bounded aggregate ERROR from known statuses/counts and the original error's bounded reason. Group status-derived reasons in first-seen order, at most three named groups plus an `other failures` count. Keep any verbose per-resource details limited to known status/acceptance/confirmation facts. Never interpolate result `Error` or arbitrary `Message` into human output.

**Rationale**: `cmd/cmd_views_processinstance_update.go` and `cmd/cmd_views_usertask_update.go` currently render raw item errors at INFO. `cmd/cmd_views_element_update.go` and `cmd/cmd_views_job_logging.go` already demonstrate safe bounded grouping. Existing result helpers compute relevant counts. User-task task-level results and physical scope outcomes are different units; do not double-count shared scope writes as task mutations.

**Alternatives considered**: Promoting every item line to ERROR remains noisy and leaks details. Parsing error strings is unsafe. A generic batching/error framework is unnecessary; retain small area-owned formatters and reuse existing primitives, extracting only directly duplicated mechanical grouping if needed.

## Decision 6: Keep service and facade contracts unchanged

**Decision**: Treat results and operation errors as independent authoritative inputs. Do not add domain/facade fields or move worker pools, retries, or confirmation into `cmd`.

**Rationale**: `internal/services/incident/bulk.go` returns summarized results alongside the pool error. `internal/services/processinstance/update.go` and `internal/services/usertask/update.go` retain ordered outcomes alongside execution errors. `c8volt/incident/client.go`, `c8volt/process/variable_updates.go`, and `c8volt/task/client.go` mechanically map those results and use `ferrors.FromDomain`. Raw per-item evidence remains intentionally available to machine consumers.

**Alternatives considered**: Rebuilding error classification from counts or raw strings changes failure semantics. Re-querying backend state during rendering changes requests and can misstate the frozen operation.

## Decision 7: Resolve only local settings for local embedded commands

**Decision**: Add exact canonical `embed list` and `embed export` bootstrap bypass paths. Replace export's `NewCli` dependency with config/logger context retrieval. Add a narrow local-resolution entry point in `config` sharing existing source binding, profile selection/overlay, configured-key tracking, and normalization primitives; decode only local settings before remote fields can fail.

**Rationale**: `cmd/cmd_checks.go` already owns exact utility paths. `embed list` already uses local context. `config.ResolveEffectiveConfig` validates raw `http.request_rate`, unmarshals all remote fields/profiles, then normalizes the entire config. Merely skipping `cfg.Validate()` still fails for malformed remote-only values. A scoped local projection must retain config-file parse errors, unknown profiles, logging validation, effective version selection, automation and exit controls. It must ignore remote-only settings in base, profiles, and environment without mutating their source or weakening the default resolver.

**Alternatives considered**: Adding the entire `embed` tree would bypass deploy authentication. Discarding resolver errors could hide malformed local inputs. Duplicating file/env/profile precedence in `cmd` would diverge. A transport-only bypass misses decoding failures. The scoped entry point is a directly required shared-helper change, with unchanged full-resolution behavior for all remote commands.

Local version validation must preserve omission defaults and explicitly reject empty/unsupported configured versions; do not let version-based selection silently become empty. Explicit export file selection may legitimately cross configured version families, as existing tests document. Profiles currently do not contain a `Log` block; preserve that existing behavior.

## Decision 8: Use isolated command execution as the acceptance boundary

**Decision**: Extend existing subprocess/HTTP/terminal fixtures. Capture stdout, stderr, and any separate logger destination; decode one JSON envelope and require EOF. Assert complete logger records and exact final error count, not substrings. Use child-owned transports to produce credential-bearing failures and reject unexpected targets.

**Rationale**: Existing fixtures in `get_processdefinition_error_envelope_test.go`, `bootstrap_errors_test.go`, `root_api_diagnostics_test.go`, `resolve_incident_test.go`, `update_processinstance_outcomes_test.go`, `update_usertask_error_test.go`, `update_usertask_output_test.go`, and embed/terminal tests cover relevant execution paths. Some old tests encode the defect or capture combined streams and must be strengthened. An OAuth request-time refusal is not an eager cookie startup failure.

**Alternatives considered**: Renderer-only tests do not prove routing/exit behavior. Real environments violate the implementation boundary. New service integration infrastructure is unnecessary.

No unresolved design questions or constitution exceptions remain. This planning change needs document checks only; implementation test commands are in [quickstart.md](quickstart.md).
