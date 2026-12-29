# Ralph Memory

Feature: 389-reconcile-root-cancellation
Started: 2026-12-25T15:49:27Z

## Codebase Patterns

- The versioned cancellation adapters validate the approved exact-key identity before posting. They mark typed 404/409 only at that POST boundary and use a separate `CancelResponse.PostAttempted` fact (synthetic 200 prechecks leave it false).
- `processinstance.CancelPurgeRoots` shares the ordinary scheduler and progress. Its ordered result slots carry individual errors and provenance; only a matching marked POST failure is withheld from fail-fast and the aggregate.
- The skip-listeners coordinator now reads only marked roots again before entering the existing rounds. The exact-key observation helper is shared with family polling. A matching active 409 stays unresolved until a valid terminal or absent observation; the request still reads `failed`. Deletion still depends on all three readiness checks.

## Decisions

- Only the skip-listeners coordinator uses `CancelPurgeRoots`; ordinary callers retain the original bulk contract and fail-fast policy. The opt-in root outcomes reach the result and audit as detached, bounded facts, separate from listener-job counts.
- A failed fresh read keeps the original POST class; prior conflicts never override a different definitive blocker. At the shared deadline an unresolved active 409 becomes a root-cancellation timeout, with the POST cause and partial job results still available. Human diagnostics use only the primary cause; blocked Markdown audits use the safe blocker, while JSON retains existing error evidence.

## Gotchas

- A reconcilable failure is not an accepted request. An unstarted slot has its approved key but no reporter or request evidence. Check each slot and the caller context before proceeding.
- The local Go 1.26.10 installation lacked `vet`; building `cmd/vet` and using a session-local `GOROOT` mirror enabled tests without changing the shared installation.

## Reusable Commands

- `go test ./internal/services/processinstance/... -run 'TestCancelProcessInstances|TestPurgeRootCancellation|TestService_CancelProcessInstance' -count=1`
- `go test -race ./internal/services/processinstance/... ./internal/services/ops -count=1`
- `go test ./internal/services/ops ./c8volt/ops ./cmd -run 'TestPurge|TestClientPurgeAllProcessDefinitions|TestOpsPurgeAllProcessDefinitions' -count=1`

## Do Not Repeat

- Do not classify an aggregate error or a standalone 404/409 as POST provenance.
- Keep command help at or below the 150-word budget. Put details about retry and audit behavior in the operator guide.

## Current Handoff

- Feature complete; no handoff required.
