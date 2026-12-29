# Task Consolidation Review: Actionable Operational Errors

**Date**: 2026-11-20
**Feature**: [spec.md](spec.md)
**Inputs**: [tasks.md](tasks.md), [plan.md](plan.md), [data-model.md](data-model.md), [research.md](research.md), [CLI contract](contracts/cli-failures-and-local-embed.md), [quickstart.md](quickstart.md), `AGENTS.md`, constitution and Ralph rules.
**Result**: COMPLETED — 4 unchecked implementation tasks reviewed; 3 saved. No completed or partial implementation progress existed or was absorbed.

## Applied merge

| Original IDs | Final owner | Outcome and code-grounded reason |
| --- | --- | --- |
| T001 | T001 [US1] | Bootstrap plus XML safety already form one unit using the existing bounded formatter; retain all context, fallback, redaction and execution checks |
| T002 + T003 | T002 [US2] | One failure-first render / bounded ERROR / original-error exit policy for incident resolution and both variable commands; remove the repeated policy/fixture/docs handoff |
| T004 | T003 [US3] | Local resolver plus both embedded consumers and controls stay together; a resolver-only or bypass-only task would still leave local commands dependent on remote work |

The US2 merge is an implementation consolidation, not a reference-only repair. `cmd/resolve_incident.go` renders before checking its operation error; `renderIncidentResolutionResults` in `cmd/cmd_views_resolve.go` cannot select failure without that error and returns synthetic human failure errors. Both `cmd/update_processinstance.go` and `cmd/update_usertask.go` already have original operation errors and partial renderers but exit without a final ERROR. Their area views interpolate raw item errors at INFO. All are consumers of the same existing result/error boundary, not separate execution algorithms.

`cmd/update_element_variables.go:runUpdateElementVariables` and `cmd/cmd_views_element_update.go:renderElementVariableResults` already demonstrate the required failure-first envelope, no second renderer after write failure, bounded non-JSON ERROR, and original operation exit. `formatElementVariableFailure` demonstrates bounded status grouping. `cmd/cmd_views_contract.go` supplies `resultEnvelopeForError`, `renderResultEnvelope`, `boundedCommandFailureReason`, and `exitAfterRenderedResult`. Reuse means the combined US2 unit is practical; no new pool, retry, polling, or mutation engine is estimated as work. Its existing command-specific payloads and test fixtures require adaptation, not a separate policy implementation.

The final T002 explicitly sequences all failing regressions first, one reporting policy, consumer adaptations/callers together, then the combined targeted selection. Incident-specific no-item/dry-run/no-wait and variable-specific acceptance/shared-scope/key behavior all survive the merge. Source metadata, docs, formatting and both mandatory matrices remain inside the task.

## Retained boundaries and strongest rejected merge

Drafted strongest cross-story combined outcome: **Deliver safe, truthful operational failure reporting for cookie bootstrap, XML retrieval, incident resolution and both variable-update commands, with configured logger/redaction tests and one-envelope/original-exit mutation checks.** It would remove one formatter/context-to-mutation handoff and some shared documentation setup. The production work uses existing mechanisms, so different files or independent testability alone would not justify rejection.

This combined outcome is not retained because it spans US1 and US2. The repository explicitly requires honoring Ralph's permitted story scope (`AGENTS.md`, Task Planning For Ralph), and `.agents/skills/speckit-ralph-iterate/SKILL.md` states: “Never mix story and non-story work, span multiple non-story phases, or work on more than one user story in an iteration.” Its scope selection also requires all selected work to stay within one story. The task-generation workflow requires story organization. These explicit execution constraints, not a generic complexity assertion, preserve T001 → T002.

Also challenged the nonadjacent T001 + T003 merge: **Deliver prepared local bootstrap context, safe remote initialization errors and remote-independent embedded listing/export in one root/config unit**, with startup redaction and local projection/full-resolution controls. It would share root-context inspection, but spans US1 and US3 under the same explicit rule. T002 + T003 would combine mutation reporting with local configuration decoding across US2/US3 and is rejected by that rule as well. Story labels are not changed to bypass the execution constraint.

Within T001, bootstrap context/leaf handling and XML are formatter adaptations, so no new boundary is added. Within T003, `config.ResolveEffectiveConfig` performs raw request-rate validation and full unmarshal before root bypass; `embed export` still calls `NewCli`. The local projection, exact `utilityCommandPaths` additions, and both local consumers must therefore remain one useful outcome. The full resolver and remote deploy controls remain unchanged. No standalone foundation, test, documentation, formatting or final-review task is warranted.

Second pass: no remaining within-story checkbox boundary exists. Every retained boundary is cross-story and covered by the explicit execution rule; no additional merges are permitted without changing that rule. No task is marked parallel: shared root/docs/global test state prevents safe concurrent implementation, and hypothetical parallelism is not a task boundary.

## Obligation preservation

| Original obligations | Final owner and retained coverage |
| --- | --- |
| Bootstrap context/selected leaf, migration/fallback/local validation, cookie encoded secrets, XML result/guards and retrieval errors | T001; FR-001–FR-004, matrix D and applicable M, same named regressions and source/docs/generation obligations |
| Incident failed envelope, original non-generic error, retained partial/no-item payload, no-wait/dry-run truth, no synthetic renderer error | T002 incident consumer section; all incident fields explicitly cite canonical data-model constraints |
| Paired variable-update ERROR, raw-error removal, bounded grouping, original exit and partial JSON | T002 variable consumer section; both model groups plus scope fields explicitly cite canonical constraints |
| All mutation success/dry-run/no-change/abort, supported keys-only/quiet+machine/confirmation controls, real-terminal prompts and genuine writer errors | T002 through mandatory matrices D/M and combined test selection; no validation obligation discarded |
| Scoped local decode, base/profile/environment precedence, malformed remote-only values, exact leaf bypass and local context | T003; FR-010–FR-011, local model/selection constraints and tests preserved |
| File selection/patterns/cross-version exports, destinations/force/bytes, zero service construction/requests and remote/full-resolver controls | T003; existing/proposed config/embed tests retained |
| Docs/source metadata/generation, gofmt/diff review, output-boundary trace, actual progress evidence | All tasks retain completion rules; integrated race regression remains in T003 |
| All FR/SC coverage, story labels, independent criteria, constraints, tests-first order | Updated coverage table/dependency graph and canonical citations in tasks.md |

No uncertain requirement was dropped. No model constraint or application behavior was changed by this consolidation. Data-model field names were clarified earlier during task generation so citations resolve; the consolidation itself writes only tasks.md and this review.

## Checks and limitations

Checks passed after saved-file readback: 3 unchecked tasks with sequential IDs, story labels and source paths; original-to-final mappings; acyclic T001 → T002 → T003 delivery order; all FR/SC owners; 74 explicit canonical field citations; local Markdown links/anchors, balanced fences, whitespace and final newlines; feature pointer; and `git diff --check`. Proposed files/test names remain explicitly identified as future implementation work. Application tests were not run for this planning-only change; required execution/terminal checks remain implementation obligations. No live-engine verification is claimed. No blocker or coverage loss identified.
