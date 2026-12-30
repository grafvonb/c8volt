<!--
SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
SPDX-License-Identifier: GPL-3.0-or-later
-->

# GitHub Actions Workflows: Overview

This directory contains four workflows. The diagram shows which events start
them; the table summarizes what each workflow does.

```mermaid
flowchart TD
    branch["Branch push except main"] --> go["Build and Test"]
    pr["Pull request"] --> go
    pr --> docsCI["Docs CI"]
    queue["Merge queue request"] --> go
    manualGo["Manual Build and Test run"] --> go
    main["Push to main"] --> docsCI
    manualDocsCI["Manual Docs CI run"] --> docsCI
    tag["Tag v*.*.*"] --> release["Release"]
    manualDocsRelease["Manual run with release_version"] --> docsRelease["Docs Release"]
```

| Workflow | Main behavior |
| --- | --- |
| [Build and Test](workflows/go.yml) | Builds the CLI, then runs the core or full Go suite according to the event and PR target. Full runs record coverage. |
| [Docs CI](workflows/docs.yml) | Generates the CLI reference and builds the documentation site for PRs, pushes to `main`, or a manual run. It does not publish. |
| [Release](workflows/release.yaml) | On a `v*.*.*` tag, requires the full Go suite before publishing binaries and, for stable tags, documentation. |
| [Docs Release](workflows/docs-release.yaml) | On a manual run with a stable release version, builds and publishes the documentation site. It does not run the Go test suite. |

See [Testing](CI_TEST_WORKFLOWS.md) for core and full selection, including
overlapping push and PR runs. See [Release and Documentation](RELEASE_WORKFLOWS.md)
for the release gates and the two documentation publishing paths.
