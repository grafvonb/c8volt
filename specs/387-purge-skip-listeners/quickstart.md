# Isolated validation for #387

[Plan](plan.md) · [Purge contract](contracts/purge.md) · [Data model](data-model.md)

This guide is for the implementation phase. It describes expected outcomes. No runtime check is claimed by this plan.

## Prerequisites and isolation

Use the repository root on `387-purge-skip-listeners` with the Go toolchain from `go.mod` and a race-enabled build environment. Read `AGENTS.md` and `specs/ralph-implementation-rules.md`. Review each selected test, its build tags, subprocess helpers and target before running it. Use only unit tests, mocks, test-owned HTTP servers and isolated CLI or terminal fixtures. Never point a command at a live Camunda installation. No integration tags, smoke scripts, cluster checks, deployments or live cleanup.

Use a clean shell environment for the checks. The following preserves the local Go caches and gives tools a temporary home. Run it in the same shell as the commands below.

```sh
git branch --show-current
git status --short
purge_test_home="$(mktemp -d)"
purge_go_cache="$(GOENV=off GOFLAGS= GOWORK=off go env GOCACHE)"
purge_go_path="$(GOENV=off GOFLAGS= GOWORK=off go env GOPATH)"
run_purge_check() {
  env -i PATH="$PATH" HOME="$purge_test_home" TMPDIR="${TMPDIR:-/tmp}" \
    GOPATH="$purge_go_path" GOCACHE="$purge_go_cache" \
    GOENV=off GOFLAGS= GOWORK=off "$@"
}
run_purge_check go version
```

Use explicit temporary test configuration with only fixture-owned URLs. Fake authentication and version checks when needed. Reject unexpected endpoints, including requests outside the fixture. The command example in the contract is for documentation only.

Use `TestPurgeSkipListeners...` for new checks or adjust the focused expressions to the implemented names. Existing regression names are included below. Inspect verbose output for the new cases. A green run matching only existing tests or no tests does not establish feature coverage.

## 1. Prove discovery, approval and one-shot completion

```sh
run_purge_check go test ./internal/services/processinstance/... -run 'Test(PurgeSkipListeners|DryRunCancelOrDeletePlan|BusinessIDDeleteFrozenMembers)' -count=1 -v
run_purge_check go test ./internal/services/processdefinition/... -run 'Test(PurgeSkipListeners|SearchProcessDefinitionsPages|CleanupProcessDefinitionDeletePlanForceScope)' -count=1 -v
run_purge_check go test ./internal/services/job/... -run 'Test(PurgeSkipListeners|JobProcessScope|BulkCompletion)' -count=1 -v
```

- Include explicit definition keys, filters, latest and a definition limit of one. Exercise overlapping trees, cross-definition children, large decimal keys, sparse advancing pages, repeated cursors, contradictory totals, missing ancestors and partial results. A failed plan authorizes no changes.
- Prove detached approval, empty versus missing scope, tenant and selection mismatch, altered members and no widening after approval. Verify exact child-first deletion does not revisit descendants or submit a second cancellation on conflict. A confirmed-absent member has no delete request.
- Validate one and multiple owner keys on 8.9 and 8.10. Reject incomplete or edited batch evidence. Test stale accepted job plus new job in the same round, repeated pages, a different event, wrong kind, foreign tenant, changed owner and already completed history. Assert submitted job keys and order-independent counts. No completion body may set variables or a business ID.
- Simulate concurrent completion before submission, a conflict then positive observation, missing and unreadable keys, an ambiguous transport failure, fail-fast and interruption. An unresolved job cannot be replayed or hidden by a later empty page.

## 2. Verify orchestration and the public boundary

```sh
run_purge_check go test ./internal/services/ops/... -run 'Test(PurgeSkipListeners|PurgeAllProcessDefinitions)' -count=1 -v
run_purge_check go test ./c8volt/ops -run 'Test(PurgeSkipListeners|ClientPurgeAllProcessDefinitions)' -count=1 -v
run_purge_check go test ./internal/services/resource/... -run 'TestService_Delete' -count=1
```

Use scripted observations and controlled time. Record actual calls, stage options, context deadlines and responses with a concurrency-safe collector. Check causal order across stages without assuming stable scheduling among workers.

| Fixture step | Expected observations |
| --- | --- |
| Select definition `20` with child `102` and root `101` under definition `10` | Approve both instances, delete only definition `20`. An unrelated family also using `10` remains outside scope. |
| Root cancellation accepted | One root cancellation with no terminal wait. The fake keeps the family active until listener work is handled. No cancellation of `102`. |
| Two empty searches, then job `701` on `102` | No deletion during empty rounds. Exactly one completion of `701`. |
| Return stale `701` plus new job `702` on `101` | Exactly one completion of `702` and no replay. Simulate a worker winning instead in a second case. |
| Definition `20` reports zero while `101` remains active | No history or definition deletion. Continue looking for delayed listeners. |
| Family stopped, post-terminal search pending or incomplete | A pending result prevents deletion. A failed final page fails the purge. A subsequent complete clean round can release a transient pending result. |
| Family stopped, no pending jobs, both outcomes resolved, definition drained | History in child-first order, then deletion of `20`. No deletion of `10`. |

Repeat with explicit `--no-wait`. Compare the traces up to first deletion. Only subsequent confirmation waits change. Verify the default waits for returned history batches and definition removal, and the 8.10 deferred case makes no claim about a missing batch. Check supported suspended instances, unsupported 8.8 and no-job dependency on ordinary purges.

Force a positive definition count, partial job page, denied access, failed root, failed history, missing job proof, interrupted wait and shared deadline expiry. Simulate expiry without a ten-minute sleep. Verify partial results survive conversion and each failing prerequisite yields zero later mutations. Include failure after a successful listener attempt and an existing report path.

## 3. Exercise command and report contracts

```sh
run_purge_check go test ./cmd -run 'Test(PurgeSkipListeners|OpsPurgeAllProcessDefinitions|CommandCapabilityForCommand_OpsPurgeAllProcessDefinitionsContract|CommandContractFlagIntentSurface)' -count=1 -v
```

Extend the nested purge server and `TestOpsPurgeAllProcessDefinitionsCommandHelper`. Use `testx.RunCmdSubprocessSeparate`, `runDefinitionDeleteTerminal`, `definitionDeleteLogConfig` and `bulkCompletionDiagnosticRecords`. Keep tests that mutate global Cobra state serial and reset the new flag.

- Check both aliases, help, metadata, ordinary force, invalid dependency, explicit false, dry-run, confirmation, refusal, EOF, automatic confirmation and automation. Capture real terminal stdin with redirected stdout and configured or inherited stderr. Assert exact plain prompts and no extra confirmation per round. Assert zero mutations on preview and decline.
- Exercise an authoritative empty definition selection, selected definitions without families, sparse pages and nonempty execution across supported human, quiet, JSON, quiet-plus-JSON, auto-confirm, automation and no-wait combinations. Verify exact human text, request counts, no empty-scope prompt, no claimed mutation, unchanged payload omission and output precedence. Preserve the command's existing keys-only support boundary.
- Require empty human stdout. Assert INFO summaries and verbose outcomes on the configured logger, plain and structured formats, inherited and explicit destinations, and suppression at WARN and quiet. Capture the activity writer and reject progress leakage into machine output.
- Inject repeated failures for multiple jobs with distinctive method, URL, body, resource keys and synthetic secrets. Require one bounded ERROR with counts and a grouped reason, no raw transport details on either stream under normal, verbose or quiet, and redacted DEBUG evidence independently via `--debug` and configured debug level. Assert severity and destination so a direct print fails.
- Decode exactly one JSON envelope followed by EOF, check exit classification and compare its evidence with the Markdown and JSON audit files on success and partial failure. Assert actual submissions, concurrent observations, omission for disabled runs, safe file creation and overwrite protection. Exercise report-write failure without losing the primary failure or printing a second envelope.

## 4. Documentation and broader validation

Format touched Go files with `gofmt -w` in each implementation unit. After updating command metadata, README and the purge guide, regenerate and review the CLI reference and homepage. Once focused checks pass, changes spanning shared selection, mutation and concurrent execution justify the ordinary race-enabled suite. Recheck the Makefile and build tags first.

```sh
run_purge_check make docs-content
git diff -- README.md docs/ops/purge-all-process-definitions.md docs/cli docs/index.md
run_purge_check make test PKG=./...
git diff --check
```

Record the checks actually run and any gaps. These fixtures establish observable client behavior under controlled responses. Real engine job visibility, worker timing and cascading cancellation remain outside this validation.
