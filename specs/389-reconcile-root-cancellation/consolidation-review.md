# Task consolidation review for #389

**Reviewed**: 2026-12-25 · **Result**: 4 → 3 implementation tasks

## Merge applied

- Original T001 + T002 → final T001. The approved-root POST marker in `internal/services/processinstance/v89/service.go` and `v810/service.go` has no useful consumer until the per-root bulk result in `internal/services/processinstance/bulk.go` retains the marked error. Both change one cancellation boundary and share the same 8.9/8.10 fake-HTTP, mixed-root and fail-fast validation. The merged work unit keeps adapters, bulk result, fixtures, tests, formatting and the targeted check together.
- Original T003 → final T002; original T004 → final T003. All references and the dependency graph were updated.

## Retained boundaries

- Final T001 → T002: The combined alternative would implement both adapter POST provenance and the full ops retry, domain/public mappings, command success output, documentation and tests in one unit. `CancelProcessInstances` currently returns ordered `Reporter` rows but only a joined error; `coordinatePurgeCancellationListeners` currently exits before listener search on that error. The first outcome is independently verifiable with versioned HTTP fakes and bulk worker tests while preserving ordinary callers. The second requires cross-layer frozen-scope rounds, state/identity checks, audit conversion and CLI success tests. Combining both implementation and validation spans a practical iteration, so the boundary remains.
- Final T002 → T003 is the strongest rejected merge. The concrete combined outcome would deliver both successful retry reconciliation and the full blocked-retry diagnostic matrix in one unit. They share `internal/services/ops/all_process_definitions_purge_listeners.go` and the command views, so the split must not duplicate the root workflow. T002 owns its safe core, successful late-listener flow and result shape; T003 extends definitive and timeout failure handling, partial results and configured logger/exit behavior. The two P1 user stories require separately demonstrable acceptance. Combining the versioned success matrix, failure/partial matrix, output formats, redaction and documentation checks would exceed a practical work unit.

## Coverage and execution review

Final T001 retains request provenance, exact per-root status/error, mixed roots, fail-fast, unstarted slots and ordinary-caller compatibility. Final T002 retains exact-key state reconciliation, approved-key listener handling, late creation, all three deletion gates, explicit no-wait, safe root outcome fields, facade mapping, success output, reports and documentation. Final T003 retains active 404/409 failures, identity and unrelated failures, timeout, zero deletion, partial outcomes, logger routing, redaction, JSON EOF and exit class. The constrained `RootCancellationResult.*` fields cite [data-model.md](data-model.md#per-root-operation-evidence) in T001; `PurgeListenerReport.RootOutcomes` and `PurgeRootOutcome.*` cite [data-model.md](data-model.md#reported-root-outcome) in T002.

The final graph is `T001 → T002 → T003`, with no parallel marker or artificial setup/test-only task. Each checkbox includes its implementation, fixtures, tests, formatting and relevant targeted validation. Documentation accompanies the user-visible behavior. The conditional broader check stays behind verification of the isolated testing boundary; no task designates a live environment.
