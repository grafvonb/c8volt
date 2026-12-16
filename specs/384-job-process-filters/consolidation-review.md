# Task Consolidation Review: Issue #384

**Date**: 2026-12-11
**Feature**: [spec.md](spec.md) | **Plan**: [plan.md](plan.md) | **Final work list**: [tasks.md](tasks.md)
**Status**: COMPLETED — reviewed 9 unchecked tasks and saved 5 unchecked tasks. No implementation/progress evidence was absorbed or marked complete.

## Code-grounded baseline

- `internal/services/job/api.go` already exposes every search/count/page and batch prepare/execute method; additive values need no new method family. All three adapter converters already map the same small filter vocabulary. Generated definition ID/key and advanced set filters exist. Types, conversion and their first native collector can be delivered together rather than as an inert prerequisite.
- `internal/services/job/v88/service.go` `SearchJobsPages` and matching adapters already own transport/raw paging, cursor checks and callback control. The new native-read work is a classifier/selected-row policy and mapping/copy validation, not a new HTTP/paging framework.
- `internal/services/processdefinition/search.go` `SearchProcessDefinitionsPages` already loops pages, but its empty/no-cursor early return and lack of an exhausted/stopped result need narrow correction. `internal/services/processinstance/selection.go` `ResolveProcessInstanceSelection` already proves complete filtered collection discovery. These are two branches of the same conditional scope resolver; implementing them separately repeats dispatch, tenant, empty/failure and fake-port setup.
- `internal/services/job/completion/{prepare,execute,execution_plan}.go` already implement freeze, matching, per-job rechecks, concurrency, submission/reconciliation and plan validation; the search plan currently requires positive job-page evidence. `cmd/update_job_batch.go` `runUpdateJobBatch` already prepares once, prompts only for nonempty work and renders/executes once. New proof and selector wiring belong in one completion outcome, not a replacement lifecycle or separate service-to-command handoff.
- `cmd/update_job_batch_logging_test.go`, `cmd/update_job_batch_terminal_test.go` and `cmd/update_job_batch_acceptance_test.go` already supply configured logging, real terminal, scale, paging, reconciliation and mode fixtures. Expand them under one safety acceptance outcome instead of splitting diagnostics from parity/scale and repeating fixture/validation setup.

## Applied merges and ID mapping

| Original IDs | Final ID | Outcome / reason |
| --- | --- | --- |
| T001 + T002 | T001 [US1] | Native-scoped read service with complete contracts, facade copying, version adapters, domain observations, dependency wiring and its focused tests; merges the prerequisite into its first useful consumer. |
| T003 + T004 | T002 [US1] | Conditional upstream resolution with definition completeness and reused instance selection, native pushdown, empty/failure proofs and family/version fixtures; one route-policy consumer owns both branches. |
| T005 | T003 [US1] | Full read CLI, shared typed parser, views, tests, metadata/README/generated docs; ID remap only. |
| T006 + T007 | T004 [US2] | Existing completion lifecycle adapted from proof/preparation through confirmation/execute/render/exit and documentation, with required tests in the same compiling unit. |
| T008 + T009 | T005 [US3] | Expanded full-execution safety matrix across logging/terminal/routes/versions/scale and legacy regressions; reuses existing harnesses and owns justified final race validation. |

The native-read unit also explicitly rejects not-yet-supported scoped completion before preparation/mutation until T004, so additive request fields cannot be silently ignored during intermediate delivery.

All original obligations retain an owner: field/mapping/copy/native request tests → T001; complete definition and instance resolution/version/empty/failure tests → T002; read parser/output/docs → T003; completion proof/copies/qualification/job rechecks/CLI/output/docs → T004; expanded logger/debug/terminal/route-parity/scale/legacy and shared-runtime validation → T005. Required basic output/failure/terminal assertions remain in T003/T004 rather than being deferred to expanded T005.

## Retained boundaries and strongest rejected merge

Every remaining adjacent boundary and the strongest nonadjacent candidate were challenged after the merges. Different package/file names and independent testability were not treated as sufficient reasons.

### T001 → T002: retained for practical implementation-and-validation size

**Draft combined outcome**: Implement all public/domain contracts and detached copying, all-version native definition/instance request/nullable-response mapping, shared route compilation, scoped unique-page/count/cap policy, complete definition-proof correction and all residual instance predicates, then validate every mapping and native no-upstream guarantee alongside seven filter families, three versions and all upstream continuation/failure paths.

**Why not merge**: Even after reusing both existing traversals, this contains two substantial new policies: (1) native query/observation plus unique scoped read/count/copy behavior across every adapter/facade and (2) upstream exhausted-versus-stopped proof, contradiction/cursor validation and conditional resolution. The latter must also preserve unrelated definition search/watch consumers of the corrected shared helper. Combining all field/nullable/copy/schema/no-upstream and upstream compatibility/continuation assertions makes one unit impractical; retain a passing native service before adding this shared-discovery correction. Evidence: adapter converter/`SearchJobsPages` shapes versus definition helper's early-return path and instance selector's existing completion contract. This is the strongest rejected merge.

### T002 → T003: retained for practical implementation-and-validation size

**Draft combined outcome**: Complete both resolver branches and shared definition-proof correction, then expose all date/variable/definition/state/relationship/incident flags with pure parser extraction, execute invalid-input/dependency cases, all supported read formats/paging/terminal cases and logger destination/format/error/DEBUG assertions, update metadata/README and generate docs.

**Why not merge**: Resolver work already adds new completeness/route policy and family/version coverage. CLI work adds a new command-local normalization/validation surface and selected-output/prompt behavior matrix, including global Cobra-state isolation and existing `get pi` parser regressions. Reusing the backend algorithm does not remove these additional parser/output/terminal obligations. Their combined implementation and validation is too large for one practical iteration; no backend behavior is rebuilt across this boundary.

### T003 → T004 and T004 → T005: retained by explicit story rule

`specs/ralph-implementation-rules.md` says: “Do not start another user story or polish section in the same iteration.” The spec assigns read inspection to US1, completion to US2 and expanded safe empty/failure/legacy behavior to US3. Combining these would cross that explicit story scope. Each earlier story retains its necessary immediate fixtures/tests/docs, so this is not a test deferral. No standalone polish checkbox remains.

### Nonadjacent candidates

Moving read and completion CLI wiring into one checkbox would cross US1/US2, hide the working read MVP and introduce an intervening completion-proof dependency; rejected by the same explicit story rule. Merging all acceptance into earlier implementation would likewise cross US3; basic safety assertions remain with their implementations, and T005 adds still-uncovered cross-products and scale rather than repeating checks for bookkeeping. No additional removable boundary was found in the second pass.

## Reference, constraint and progress validation

- Final unchecked task count: 5, IDs T001–T005, no checked progress, no parallel markers.
- Story counts: US1 3, US2 1, US3 1. Setup/foundation/polish headings remain but their responsibilities are included with useful consumers.
- Dependency graph is the acyclic chain T001 → T002 → T003 → T004 → T005. Coverage, checkpoints, examples and counts use final IDs. This review preserves the original-to-final mapping; no external prior progress IDs existed.
- Each constrained input/compiled-scope/generated-native-fact field has an explicit data-model citation within its implementing task description; prepared batch counts/cap/reason/candidates, selection provenance and copy/execute constraints resolve to canonical model sections too.
- All FR-001–FR-016 and SC-001–SC-008 remain mapped. Native ID/key zero-upstream calls, version/tag definition-only routing, true residual instance discovery, frozen membership, tenant safety, empty/incomplete distinctions, diagnostic/terminal contracts, metadata/docs and isolated validation are preserved.
- Final files were read back, checklist/ID/story/dependency/field/requirement checks performed, local links/anchors and whitespace checked, and `git diff --check` run. Application tests were not run for this planning-only change.

## Limitations

Implementation has not begun. No executable or live-engine acceptance result is claimed. The two retained US1 boundaries are judgments about the concrete combined policy and validation load described above, not fixed task-count targets. No blocker or unresolved requirement was identified.
