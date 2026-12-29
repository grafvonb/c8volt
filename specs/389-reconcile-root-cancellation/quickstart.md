# Isolated validation guide for #389

[Specification](spec.md) · [Plan](plan.md) · [Contract](contracts/purge-retry.md)

This guide is for implementation validation after the planned changes exist. It does not record tests as already passed. Use test-owned fakes, generated-client mocks, a test-owned HTTP server and isolated CLI execution. No running Camunda service, cluster, integration suite or smoke target is part of this workflow.

## Prerequisites

1. Work on branch `389-reconcile-root-cancellation` with the [#387 listener workflow](../387-purge-skip-listeners/plan.md) available.
2. Keep any inherited live-test tags, profile selections, credentials or environment flags out of validation. Review a proposed test target before invoking it; use only the isolated test files described below.
3. Use the reviewed frozen scope and outcome meanings in the [data model](data-model.md). Count every mutation through the fake service or HTTP handler, including requests that fail.

## 1. Prove cancellation provenance and per-root results

Extend the adjacent process-instance bulk and Camunda 8.9/8.10 adapter tests. Use a test-owned HTTP handler to return 404 on an 8.9 root cancellation POST and 409 on an 8.10 root cancellation POST. Give the response a distinctive URL, method and body. Also return 404 or 409 from a root precheck read and an unrelated operation. Assert only the actual approved-root cancellation POST receives the reconcilable marker, the original typed status and individual root error survive, and no second cancellation is submitted. Include two roots with different outcomes and fail-fast enabled; unstarted roots must remain explicit.

```sh
go test ./internal/services/processinstance/... -run 'TestCancelProcessInstances|TestPurgeRootCancellation' -count=1
```

Expected: root outcomes stay in approved order; the original cancellation API remains compatible; an aggregate error cannot make another root accepted. The non-POST 404/409 cases remain ordinary failures.

## 2. Prove the retry and deletion gate

Extend `internal/services/ops/all_process_definitions_purge_listeners_test.go` with isolated coordinator scenarios for:

- 8.9 POST 404 followed by exact-key absence or an identity-matched terminal root;
- 8.9 POST 404 and 8.10 POST 409 followed by a matching active root, at least one complete empty listener search, a later eligible `CANCELING` job, and eventual terminal observation;
- mixed accepted, reconciled, failed and unstarted roots; changed key, parent, definition or tenant; suspended/unknown or unreadable state; and a POST failure unrelated to root cancellation;
- an active 404 or 409 that never stops by the shared deadline, including explicit `--no-wait`;
- partial listener work followed by a blocker, with zero history and definition deletion.

```sh
go test ./internal/services/ops -run 'TestPurgeSkipListeners' -count=1
```

Expected: every listener completion belongs to the frozen approved key set, each job is submitted at most once, and deletion begins only after all approved members stop, a complete post-stop search finds no pending listener and all selected definitions drain. An unresolved active root fails with a root-cancellation hint. The three checks remain mandatory with `--no-wait`.

## 3. Prove output and audit behavior through command execution

Extend `cmd/ops_purge_all_processdefinitions_listeners_test.go` and `cmd/ops_report_purge_all_processdefinitions_test.go`. Run the command against only isolated fakes. Capture stdout and configured/inherited stderr separately, with plain and structured logger formats. Check success, partial failure, quiet, verbose, JSON, `--debug` and configured DEBUG independently.

```sh
go test ./cmd -run 'TestPurgeSkipListeners' -count=1
```

Expected: successful human mutation stdout is empty; summaries use INFO on the configured logger and disappear at WARN or under quiet. One compact ERROR survives quiet. Verbose root facts omit the distinctive URL, method and body on both streams. Redacted DEBUG details are available through either debug route. A failed JSON run decodes as exactly one envelope with EOF, preserves partial root and job outcomes and the original exit class. Markdown and JSON audit reports agree with the command result on root outcomes and whether deletion started. Unmodified ordinary purges retain their prior output.

## 4. Documentation and broader checks

If the command explanation or source metadata changes, update `README.md` and `docs/ops/purge-all-process-definitions.md`, then regenerate the CLI reference from source:

```sh
make docs-content
```

Review the generated difference and examples. After targeted tests pass, consider `make test` because a shared bulk runner and concurrent root handling affect several packages. First verify the target and inherited environment cannot enable live tests; otherwise report that limitation and retain the targeted isolated evidence. Run `gofmt` on touched Go files. Do not execute integration or smoke validation as part of implementation.
