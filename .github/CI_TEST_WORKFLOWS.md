<!--
SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
SPDX-License-Identifier: GPL-3.0-or-later
-->

# GitHub Actions Workflows: Testing

See the [Overview](WORKFLOWS_OVERVIEW.md) for all four workflows.

The [Build and Test workflow](workflows/go.yml) always runs `make build`
before choosing a test suite. Its choice depends on the GitHub event and, for a
pull request, the target branch:

```mermaid
flowchart TD
    push["Branch push except main"] --> coreBuild["Build and Test: make build"]
    otherPR["PR to another branch"] --> coreBuild
    coreBuild --> core["make test-core"]

    protectedPR["PR to develop or main"] --> fullBuild["Build and Test: make build"]
    queue["Merge queue request"] --> fullBuild
    manual["Manual Build and Test run"] --> fullBuild
    fullBuild --> full["make cover"]
    full --> coverage["Coverage report and optional Codecov upload"]

```

| Event | Test target |
| --- | --- |
| Branch push except `main`; PR to another branch | `make test-core` |
| PR to `develop` or `main`; merge queue; manual Build and Test run | `make cover` |

`make test-core` runs the race-enabled default Go tests in every package except
the 100 `cmd` scenarios in
[`scripts/test-core-full-only.txt`](../scripts/test-core-full-only.txt). New tests
enter core by default. `make cover` runs **all** default Go tests with the race
detector and records coverage. Local `make test` also runs all default tests with
the race detector, without coverage; GitHub does not call that target. None of
these targets enables the separate live integration test suite.

A push to a branch with an open PR can start two independent runs. For example,
a push to a branch whose PR targets `develop` starts a core push run and a full
PR run. A merge queue adds a full run only when a PR is placed in a configured
queue; it checks the queued combination before merge. The separate
[Docs CI workflow](workflows/docs.yml) runs for PRs and pushes to
`main`.

The [Release workflow](workflows/release.yaml) also runs `make cover` before
publishing; see [Release and Documentation](RELEASE_WORKFLOWS.md).
