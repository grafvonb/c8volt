# Ralph Memory

Feature: 389-reconcile-root-cancellation
Started: 2026-12-25T15:49:27Z

## Codebase Patterns

- The versioned cancellation adapters validate the approved exact-key identity before posting. They mark typed 404/409 only at that POST boundary and use a separate `CancelResponse.PostAttempted` fact (synthetic 200 prechecks leave it false).
- `processinstance.CancelPurgeRoots` shares the ordinary scheduler and progress. Its ordered result slots carry individual errors and provenance; only a matching marked POST failure is withheld from fail-fast and the aggregate.

## Decisions

- Leave the existing purge coordinator on `CancelProcessInstances` until T002. Ordinary callers retain the original bulk contract and fail-fast policy.

## Gotchas

- A reconcilable failure is not an accepted request. An unstarted slot has its approved key but no reporter or request evidence. Check each slot and the caller context before proceeding.
- The local Go 1.26.10 installation lacked `vet`; building `cmd/vet` and using a session-local `GOROOT` mirror enabled tests without changing the shared installation.

## Reusable Commands

- `go test ./internal/services/processinstance/... -run 'TestCancelProcessInstances|TestPurgeRootCancellation|TestService_CancelProcessInstance' -count=1`
- `go test -race ./internal/services/processinstance/... ./internal/services/ops -count=1`

## Do Not Repeat

- Do not classify an aggregate error or a standalone 404/409 as POST provenance.

## Current Handoff

- T002 (US1) is ready after T001. Switch the skip-listeners purge coordinator to `CancelPurgeRoots`, reconcile each eligible failed request with a fresh exact-key observation, and keep the shared deadline and all three deletion gates. T003 remains dependent on T002.
