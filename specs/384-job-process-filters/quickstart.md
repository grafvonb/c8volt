# Quickstart: Isolated Validation for Process-Scoped Job Selection

**Feature**: [spec.md](spec.md) | **CLI contract**: [contracts/cli.md](contracts/cli.md) | **Selection contract**: [contracts/selection.md](contracts/selection.md)

This is the implementation validation guide. The planning command does not run these future executable checks or claim that the feature is already implemented. All scenarios use test-owned fixtures; no real Camunda service, local installation, container/cluster, deployment, or live resource mutation/cleanup is part of this guide.

## Prerequisites and boundary review

- Use the repository root on branch `384-job-process-filters`, with the Go toolchain required by `go.mod` available.
- Read the feature artifacts and repository guidance. Before each test target, inspect its build tags, subprocess helpers, config sources and service URLs to confirm it uses mocks or test-owned HTTP servers. Never substitute an environment-backed helper for a missing fake.
- Add new coverage alongside existing job/completion/process-selection tests. Suggested new tests use `TestJobProcessScope...` names so the focused commands below select them. Confirm the new tests are selected; a successful command that matched no new tests is not evidence of feature coverage.
- Use temporary explicit configuration containing only test-owned service URLs, and fake version/authentication/incident endpoints wherever initialization requires them. Unexpected endpoints must fail the fixture. No test may fall back to a real default or user-configured service.
- Remove inherited test/profile/credential activation and Go build flags from subprocesses. Existing real-terminal fixtures must still establish actual terminal stdin and separately capture stdout/stderr. Do not start a terminal-connected CLI against a real engine to replace them.

The following shell helper runs each selected command with a minimal environment, retaining only executable/home/temp locations. It does not expose or pass service credentials, profiles, integration flags, `MAKEFLAGS`, `GOFLAGS`, or helper-process activation inherited from the shell. Test-owned subprocess values are supplied by their fixture after this boundary.

```sh
isolated() {
  env -i PATH="$PATH" HOME="$HOME" TMPDIR="${TMPDIR:-/tmp}" GOFLAGS= GOWORK=off "$@"
}
```

Keeping `HOME` supports the toolchain; it is not permission for tests to load a user's service configuration. Config and service dependencies must remain explicitly fixture-owned. Do not use any integration/smoke target, live build tag, cluster context lookup, or service setup script. Network access required to obtain an absent Go toolchain/dependency is separate from application validation and proves no Camunda behavior.

## 1. Validate scope values and service selection

Start with the layer changed by the implementation unit:

```sh
isolated go test ./internal/services/job/... -run 'Test.*(JobProcessScope|BulkCompletionPrepare|BulkCompletionExecute|Factory)' -count=1
isolated go test ./c8volt/job -run 'Test.*(JobProcessScope|Completion|Search)' -count=1
```

Expected evidence:

- Nil scope and one old singular instance key retain their original job requests, with zero process discovery added.
- Definition ID/key-only requests map to native `JobFilter.ProcessDefinitionId` / `ProcessDefinitionKey` in all three versions. Make definition/instance/incident ports reject any call and assert zero calls for read, count, preview, completion and empty/nonempty cases; native requests must not depend on these unused ports.
- Definition version/tag-only requests exhaust definition pages and use native definition-key equality/`$in`, with zero instance calls. Fail on incomplete/contradictory/repeated/nonadvancing metadata continuation, not a partial key set. Preserve exact selectors; no latest-only or first-page shortcut.
- Multiple instance keys produce the matching generated set filter on each version, normalize duplicates and preserve large decimal identity precision, with zero parent reads.
- Only real instance-state/business-ID/date/variable/relationship/incident selectors consume instance pages. Mixed definition selectors retain native pushdown AND complete instance membership. Neutral `--pi-state all` does not force instance discovery; all supplied predicates still retain existing semantics and compatibility.
- Required definition or instance lookup consumes every relevant page, including sparse/duplicate/filtered-out pages; empty exhaustion produces zero job requests. Direct-native empty cases instead require real exhausted job-page evidence, with zero upstream definition/instance/incident requests.
- Both commands' underlying services retain only the AND intersection, exclude unrelated/foreign-tenant rows even if a fake returns them, count unique matches and apply one final cap.
- Scoped reads and previews choose the same ascending numeric job keys over unchanged fixtures; totals count the complete unique intersection rather than a raw total.
- Unavailable filter capabilities fail explicitly before an empty shortcut; original classifiers and partial evidence survive conversion.
- Field/copy tests cover every process filter/local-filter field, route, compiled native constraint, resolved sets and candidate facts. Test generated definition ID/key response mapping and 8.10 nullable facts; required unavailable/malformed facts fail preparation. Assert unchanged public job/candidate/outcome JSON payloads and legacy omission behavior.

Native-only paths need no process-helper execution to prove routing. For the planned version/tag resolver, validate the shared definition paging changes, and run affected instance/helper regressions when those paths change:

```sh
isolated go test ./internal/services/processdefinition/... -run 'Test.*(JobProcessScope|Search|Watch)' -count=1
isolated go test ./internal/services/processinstance/... -run 'Test.*(Search|Selection|Variable|Incident|Orphan|State|BusinessID)' -count=1
```

## 2. Validate frozen completion and proof

Reuse preparation/execution fake ports and batch fixtures; see [data-model.md](data-model.md) for proof invariants. Inject failures after earlier matching definition, instance or job pages, supporting incident/orphan/variable evaluation failures, and cancellation. Every preparation failure must leave mutation and confirmation counts at zero.

Verify genuine exhausted-empty upstream definition and instance proofs each permit zero job pages. An absent/incomplete/edited/nonempty/mismatched proof or a native-only route claiming zero-page upstream proof must fail. Direct-native no-work needs actual exhausted job discovery; never invent pages, instance membership or an unscoped job request. Check genuine native definition constraints as qualifying completion selectors, as well as version/tag, explicit instance keys and mixed predicates.

After preparation, change fake instance state/variables or definition version-tag metadata, and make every definition/instance/incident read fail if called. Execution must perform zero upstream lookups and preserve frozen resolved sets/native constraints/selected owners. Re-read only jobs: changed native definition ID/key facts or existing job/tenant/owner predicates still fail the appropriate scope check. Retain one-shot submissions, no replacements, partial outcomes, no-wait, reconciliation, concurrency/fail-fast and detached-copy regressions.

## 3. Validate full command paths, logging and prompts

```sh
isolated go test ./cmd -run 'Test.*(JobProcessScope|GetJobCommand|UpdateJobBulkCompletion|BulkCompletionDiagnosticLogging|BulkCompletionSummaryLogging|BulkCompletionTerminal|BulkCompletionAcceptance|CommandContract)' -count=1
```

Use the existing command/subprocess helpers and `testx/cmd_terminal_runner.go`; new fixtures must reject every non-test endpoint. Extend existing command logging and terminal acceptance fixtures rather than relying solely on renderer tests. For the new routing tests, fixture counters distinguish definition searches, instance searches/supporting reads, job searches and mutations; reject unexpected calls so an eager instance scan fails the tests.

| Scenario | Expected evidence |
| --- | --- |
| `-b` / definition key only | Correct native filter, zero definition/instance/incident calls across all modes, unchanged output schema; missing unused dependencies cannot block execution. |
| Definition version/tag only | Complete metadata-to-native-definition-key selection with zero instance calls; both commands retain the same keys/caps/counts. |
| `--pi-state` and other instance predicates, including mixed definition selectors | Complete instance discovery only when needed, native definition pushdown retained, state distinction/dependencies and all-version compatibility. |
| Explicit instance-key set and process-only completion | Valid restrictive selection with identical get/update membership; malformed/empty/conflicting selectors fail before mutation. |
| Nonempty dry-run and approved/aborted completion | Frozen target count, one existing stderr confirmation at most, zero preview/abort submissions, unrelated jobs untouched. |
| Native jobs empty / definitions empty / instances empty / nonempty upstream scope without jobs | Separate route-specific request counts and real completeness evidence. Preserve exact human wording, zero-byte read keys, one JSON envelope with EOF/empty collections, no prompt or submission. |
| Quiet/JSON/keys/dry-run/automation/no-wait | Supported combinations retain precedence, machine output and no-work truthfulness. Completion keys-only retains rejection before requests. |
| Genuine terminal stdin, redirected stdout | Empty selection stays prompt-free; nonempty confirmation uses configured/inherited stderr and leaves results clean. Include decline and EOF regression cases. |
| Discovery and repeated backend failures | One bounded ERROR through configured/inherited logger destination, original exits and partial evidence; JSON exactly once; no raw marker leakage on either stream. |
| Normal/verbose/quiet/WARN and plain/structured formats | Compact failures retained; human mutation/dry-run/verbose INFO suppressed at WARN/quiet; human mutation stdout empty. |
| Explicit `--debug` and configured DEBUG independently | Existing redacted diagnostic evidence available; seeded credentials remain absent; stdout contains no diagnostic records. |
| No-scope regressions | Existing reads/counts, singular instance key with no instance reads, scalar actions, explicit job keys/stdin, output guardrails and paging stops unchanged. |

Failure fixtures must contain distinctive repeated URL, HTTP method, body, resource-key and secret markers. Assert exact record routing/severity/count and the absence of raw transport markers from all normal/verbose streams and destinations. Checks must fail if a diagnostic becomes a direct stderr print or a normal-level raw joined error. Test each real plain/structured handler output; do not assume that structured attributes appear in the plain message. Likewise, successful summaries must fail if moved to stdout/direct stderr or emitted despite INFO suppression.

## 4. Documentation and shared-runtime validation

When command behavior/source metadata and README have changed, regenerate docs and review the generated diff:

```sh
isolated make docs-content
```

Verify help/examples cover parity, AND semantics, explicit-key alternatives, instance/job state distinction, empty/failure behavior, listener handler bypass, discovery-time frozen membership, and independent inspection/update selections. Do not hand-edit generated files. The [CLI contract](contracts/cli.md) contains documentation examples, not live validation commands.

After focused executable checks pass, the planned changes to shared query values, root service composition, page selection and completion safeguards justify one full race-enabled suite:

```sh
isolated make test PKG=./...
git diff --check
```

Inspect `Makefile` and the selected tests before running; this target must remain the ordinary race-enabled Go suite, with no inherited live tags/profile activation. Do not run any `make integration-test*`, `make integration-cli-*`, demo, smoke, deployment, or cleanup target. Run `gofmt` on touched Go files in their implementation unit. Repeat/broaden checks only when a later relevant change or failure requires it, not to commit or record progress.

## Completion evidence

Record the actual commands and results, selected fake/terminal scenarios, command stream/logger assertions, generated documentation changes, and any unavailable platform coverage. Prove FR-001–FR-016 and SC-001–SC-008 using the [selection acceptance matrix](contracts/selection.md). This guide does not claim real-engine cancellation progress, handler execution, throughput, or eventual process termination; those remain unverified and are not implementation gates.

For this planning-only change, use artifact structure, requirement coverage, relative-link and whitespace checks. Do not run Go tests or regenerate runtime CLI docs solely because design Markdown changed.
