# Data Model: Actionable Operational Errors

This feature changes presentation and initialization boundaries, not persistent data. Existing domain/facade models and JSON tags remain authoritative. See [plan.md](plan.md) and [the CLI contract](contracts/cli-failures-and-local-embed.md).

## Failure evidence and command context

| Entity | Existing owner / fields | Invariants |
| --- | --- | --- |
| Operation error | Service/domain error, facade `ferrors.FromDomain`, typed transport/auth annotations, normalized class | Remains the authoritative input for outcome and exit; human wording does not replace or reclassify it |
| Prepared local context | Effective config, configured logger, activity writer, config source and tenant provenance | Attached before remote setup; selected leaf retains it on failure; root reporting cannot assume child context inheritance |
| Human explanation | Operation prefix, bounded recognized reason or class fallback, safe counts/status groups | No raw error/message strings, transport chains, credentials, bodies or full URLs; at most three failure groups plus overflow |
| Result envelope (`ResultEnvelope`) | `outcome`, optional `class`, `command`, optional `tenantContext`, `payload`, `detail` | Existing schema and omission semantics; error wins over no-wait; exactly one envelope |
| Result detail (`ResultDetail`) | `message`, optional `class`, optional `suggestion` | Existing normalized machine evidence, separate from the human explanation |

A bootstrap authentication error is already annotated by `httpc.AuthenticationFailure`; no facade conversion occurs on that path. Request-rate evidence retains precedence. An unknown cause retains the bounded class fallback. Fallback logging is used only when valid command logging could not be prepared.

## Incident resolution

Existing public owner: `c8volt/incident/model.go`.

- `ResolutionResults`: `operation`, `items`, `total`, `submitted`, `confirmed`, `skipped`, `failed`, `dryRun`, `mutationSubmitted`.
- `ResolutionResult`: `incidentKey`, optional `processInstanceKey`, `mutationAccepted`, `status`, optional `confirmationStatus`, `statusCode`, `message`, `error`, `dryRun`, `mutationSubmitted`, optional `wouldResolve`, `incidentState`, and `incident` evidence. Existing JSON tags define omission for every field.
- Statuses: `planned`, `submitted`, `confirmed`, `skipped`, `mutation_failed`, `confirmation_failed`.

Service-produced aggregate counters and per-item facts remain unchanged. A non-nil operation error determines the failed envelope and exit even when every returned item is successful or no item was returned. The renderer must not synthesize a generic operation error from counts.

| Observed state | Reporting rule |
| --- | --- |
| Planned/dry-run | Preview only; no submission or accepted envelope merely because no-wait is set |
| Skipped/non-active | Preserve skip/no-submission facts |
| Submitted with skipped confirmation | Accepted, not confirmed |
| Confirmed | Requires existing service confirmation evidence |
| Mutation failed | Do not infer acceptance from status alone |
| Confirmation failed | Preserve any acceptance evidence while reporting overall failure |

## Process-instance variable updates

Existing owner: `c8volt/process/model.go`.

- `ProcessInstanceVariableUpdateResults`: optional `selection`, ordered optional `items`.
- Each item (`ProcessInstanceVariableUpdateResult`): `key`, `status`, `mutationAccepted`, optional `confirmationStatus`, `statusCode`, `message`, `error`, and `variables` under existing JSON tags.
- Statuses: `submitted`, `confirmed`, `mutation_failed`, `confirmation_failed`, `unchanged`, `skipped`.

Use existing acceptance/unchanged/failure/skipped counting semantics. An accepted write with failed confirmation contributes acceptance evidence and failure evidence; those are not mutually exclusive populations. Existing keys-only selection remains acceptance-based, including an accepted write whose confirmation failed. Human failure formatting never reads raw `error`/`message` as display text; JSON retains both.

## User-task variable updates and scopes

Existing owner: `c8volt/task/model.go`.

- `UserTaskVariableUpdateResults`: ordered optional `items`.
- Task item (`UserTaskVariableUpdateResult`): `key`, `status`, `mutationAccepted`, optional `confirmationStatus`, `message`, `error`, `variables`, optional `scopes` under existing JSON tags.
- Scope outcome (`ScopeVariableUpdateOutcome`): `scopeKey`, variable `names`, `status`, `accepted`, optional `statusCode`, `message`, `error`.
- Task statuses: `confirmed`, `submitted`, `mutation_failed`, `confirmation_failed`, `unchanged`, `skipped`.
- Scope statuses: `submitted`, `mutation_failed`, `skipped`.

Several tasks can depend on one physical scope write. Task outcome counts and physical scope counts must retain their units and must not be combined into an invented mutation total. Existing keys-only selection prints confirmed/submitted task keys. Scope evidence remains intact in machine output; verbose human scope facts use known labels only.

## Local configuration projection

Existing config source/profile/precedence primitives remain the source of truth. A proposed `config.ResolveEffectiveLocalConfig` returns the existing context-compatible `Config` with local consumed settings resolved; it is not a persisted model or a new configuration format.

| Included local evidence | Required validation |
| --- | --- |
| Config source and selected profile identity (`Config.Config`, `Config.ActiveProfile`, `Config.Profiles`) | Read/parse errors and missing selected profile remain failures |
| Effective Camunda version (`App.CamundaVersion`) | Existing aliases/default when omitted; explicitly empty/unsupported selection is rejected |
| Logger configuration (`Config.Log`, `Log.Level`, `Log.Format`, `Log.WithSource`, `Log.WithRequestBody`) | Existing normalization, level/format validation, quiet/debug precedence and destination |
| Automation and exit controls (`App.Automation`, `App.NoErrCodes`) | Existing precedence and command behavior |
| Local command flags | Selection/pattern/destination/overwrite checks remain command-owned |

Remote auth/API/HTTP and remote-only backoff/paging values are outside this projection, including inactive or selected profile fields. Do not decode those values first and then ignore their errors. The ordinary full resolver, remote validation, and remote commands are unchanged. No settings or profiles are written back.

## Local embedded-resource selection

Existing owners: `embedded`, `cmd/embed_files.go`, `cmd/embed_list.go`, `cmd/embed_export.go`.

The conceptual `EmbeddedResourceSelection` has fields `version`, `paths`, `names`, `patterns`, `outputBase`, and `overwrite`; these identify existing command inputs and do not introduce a production struct. Selection consists of configured version, existing bundled paths, explicit names/patterns, output base, and overwrite choice. Version-filtered listing/`--all` preserve their family selection; explicit exports retain supported cross-version selection. Export remains a local read/write operation with existing directory, existence, and byte-content behavior. There is no HTTP/auth/facade dependency or lifecycle transition.

## Changes explicitly absent

No migrations, new public result fields, generated-client types, domain transitions, retry state, worker state, or polling logic are introduced. Error strings remain machine evidence, not a source for reconstructing typed human causes. Nil/omitted/empty payload conventions remain those of the existing models.
