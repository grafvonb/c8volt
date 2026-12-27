<!--
SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
SPDX-License-Identifier: GPL-3.0-or-later
-->

# GitHub Actions Workflows: Release and Documentation

The [Release workflow](workflows/release.yaml) starts on a `v*.*.*` tag. The
[Docs Release workflow](workflows/docs-release.yaml) is a separate manual path
for publishing docs with a supplied `release_version`.

```mermaid
flowchart TD
    tag["Tag v*.*.*"] --> tests["Release: make cover"]
    tests -->|Pass| binaries["GoReleaser publishes binaries"]
    tests -->|Pass and stable tag| releaseDocs["Build docs for root host"]
    releaseDocs --> releasePublish["Publish docs to IONOS via SFTP"]

    manual["Manual Docs Release run"] --> version["Validate release_version: vN.N.N"]
    version --> manualDocs["Build docs with release version"]
    manualDocs --> manualPublish["Publish docs to IONOS via SFTP"]
```

The full test job must pass before either Release publishing job starts.
GoReleaser and stable-tag docs publishing can then run independently. A tag
containing `-` skips the Release docs job.

Docs Release validates the supplied version, builds with that version in the
docs header and publishes without running Go tests. It uses a shared
`docs-release` concurrency group and does not cancel an in-progress publish
when another run starts. [Docs CI](workflows/docs.yml) only builds the site; it
never publishes. For the full test suite's contents, see
[Testing](CI_TEST_WORKFLOWS.md).
