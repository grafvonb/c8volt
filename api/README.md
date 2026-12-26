# Camunda client generation

From the repository root, refresh the unified 8.8, 8.9, and 8.10 clients
from the latest stable numeric patch tag in **each** release line:

```sh
make generate-clients
# equivalent: bash api/refresh-clients.sh
```

Select one line to refresh only that unified client:

```sh
bash api/refresh-clients.sh --target v89
```

For reproducibility or an intentional older version, pin a tag for one line:

```sh
bash api/refresh-clients.sh --target v88 --camunda-tag 8.8.51
bash api/refresh-clients.sh --target v810 --camunda-tag 8.10.15
```

The no-target command resolves all three tags before generating anything.
Only stable `major.minor.patch` tags are selected automatically; an explicit
tag can also name a supported prerelease. Each target uses the matching
Camunda OpenAPI source and records its tag, commit, and hashes in provenance.
The three publications happen in order, so a later generation failure can
leave earlier clients refreshed. Inspect the diff before committing.

The 8.8 adapter follows that contract: root-instance metadata and job creation timestamps are unavailable, and incident root-key filtering returns an unsupported error before I/O. Optional response fields use their domain defaults.

The 8.8 chain ends with `mutate-v88-operation-ids.py` to retain the existing `DeleteResourceOp` client name; 8.9/8.10 retain their collision-fix mutation.

Generation fetches upstream OpenAPI sources, applies local mutations, and
generates Go code. It does not contact a running Camunda cluster.

The scripts use the `oapi-codegen` tool pinned in `go.mod`, regardless of the binary on PATH. Redocly must match the version in `api/generation-tools.sh`:

```sh
npm install --global @redocly/cli@2.76.0
```

Generation also requires Python 3 with PyYAML. The generated-client compile check uses the repository's Go toolchain and dependency pins.

Keep `go-yit` on the YAML v3-compatible revision required by `yaml-jsonpath`; its newer YAML v4 revision does not compile with the generator.

## Client inventory

| Version | Runtime clients | Refresh |
| --- | --- | --- |
| 8.10 | Unified Camunda API | `--target v810` (optional `--camunda-tag <tag>`) |
| 8.9 | Unified API, Tasklist | `--target v89` for unified API; Tasklist is separate |
| 8.8 | Unified API, Operate, Tasklist | `--target v88` for unified API; Operate and Tasklist are separate |

The legacy Operate/Tasklist clients and OAuth2 are not refreshed by this
command. The older `3-generate-clients-from-fetched-specs.sh` script remains
in the repository, but it also overwrites both v88/v89 unified clients from
one shared product spec. Do not use it for versioned unified refreshes.
Do not remove component clients with runtime consumers.

## Update the 8.10 generated client

1. Choose the upstream tag or let the script select the latest stable 8.10 patch; run the targeted refresh command.
2. Check `internal/clients/camunda/v810/camunda/provenance.json` and `client.gen.go`.
3. Align `toolx/camunda_baseline.go` with the provenance tag, commit, and release status.
4. Run the guards below and relevant isolated Go tests. Regenerate CLI docs only if command metadata changes.

The currently checked-in generated client uses upstream tag `8.10.15`, commit `d1b03aa86ff87a77d4bfa57b8b80fb8b3276355d`. A later source pin replaces the same `v810/camunda` client; runtime selection remains `8.10`.

The source is `zeebe/gateway-protocol/src/main/proto/v2/rest-api.yaml` in `camunda/camunda`. Provenance records source, generated-client and generator-configuration hashes, ordered mutation hashes, tool versions, and the reproduction command. `api/oapi-codegen.yaml` keeps unused validation/getter helpers out of the generated client. Publication stages files and restores the previous directory if the final move fails. Older client directories remain unchanged.

## Validation

Tool selection, provenance, and boundary checks use local files or test-owned fixtures:

```sh
bash api/tests/generation_tools_test.sh
bash -n api/refresh-clients.sh
python3 api/tests/refresh_clients_test.py
bash api/tests/v810_generation_test.sh
python3 api/tests/v810_provenance_test.py
python3 api/tests/v89_provenance_test.py
python3 api/tests/v88_provenance_test.py
bash api/tests/v810_repository_boundary_test.sh
go test ./internal/clients/camunda/v810/camunda -count=1
```

The generation guard suite also fetches pinned upstream specifications for mutation and publication checks. It does not contact a running Camunda cluster.

The boundary guard can also wrap generation:

```sh
bash api/tests/v810_repository_boundary_test.sh -- bash api/refresh-clients.sh --target v810 --camunda-tag 8.10.15
```

Networked reproducibility is separate. `C8VOLT_V810_NETWORK_REPRODUCIBILITY=1 python3 api/tests/v810_provenance_test.py` fetches the pinned tag and generates twice in a temporary worktree using the recorded tools. It does not refresh the developer checkout.

## Generation scripts

| Script | Purpose |
| --- | --- |
| `1-fetch-camunda-product-v2-spec.sh` | Fetch unified API specs from `camunda/camunda` |
| `1-fetch-camunda-docs-api-specs.sh` | Fetch legacy component specs from `camunda/camunda-docs` |
| `3-generate-clients-from-fetched-specs.sh` | Historical shared-spec generation; also overwrites v88/v89 unified clients, so do not use for versioned unified refresh |
| `generate-go-client.sh` | Generate one client with `oapi-codegen` |
| `generate-camunda-client.sh` | Shared isolated generation and provenance for v88/v89/v810 |
| `2-bundle-camunda-docs-v2-spec.sh` | Optional legacy bundler, outside the current refresh pipeline |

The 8.10 mutation chain under `api/mutations/` preserves search queries, search results, process-instance filters, and job-result discrimination, then resolves operation-ID collisions. Keep its order and hashes aligned with provenance. Prefer changing this chain and regenerating over editing generated clients.

The unified refresh command does not commit. Review changes and update pinned
provenance expectations and `toolx/camunda_baseline.go` before committing a
new baseline. The older retained-generation script still supports `--commit`.
