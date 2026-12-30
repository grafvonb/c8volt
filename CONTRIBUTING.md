<!--
SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
SPDX-License-Identifier: GPL-3.0-or-later
-->

# Contributing

Thank you for helping improve `c8volt`.

## Project License

Unless a file says otherwise, this project is licensed under
`GPL-3.0-or-later`.

By contributing to this project, you agree that your contribution is submitted
under the same license as the file or project area you modify. This project does
not require a separate Contributor License Agreement.

## Developer Certificate of Origin

Contributions must include a Developer Certificate of Origin sign-off in each
commit message:

```text
Signed-off-by: Your Name <your.email@example.com>
```

The sign-off means that you certify:

- you wrote the contribution, or you otherwise have the right to submit it;
- the contribution may be distributed under this project's open source license;
- the contribution and its commit metadata may be maintained publicly as part of
  the project history.

You can add the sign-off automatically with:

```bash
git commit -s
```

## Trademarks

The `c8volt` name and logo are covered by [TRADEMARKS.md](./TRADEMARKS.md).
Modified versions must not present themselves as the official `c8volt` project.

## Contribution Quality

Please keep changes focused, documented, and tested. When a change affects
commands, configuration, generated documentation, release artifacts, licensing,
or security behavior, update the related docs in the same pull request.

## Tests and Coverage

See [GitHub Actions Workflows: Overview](./.github/WORKFLOWS_OVERVIEW.md) for all CI and
publishing paths, and [Testing](./.github/CI_TEST_WORKFLOWS.md) for the
core and full test suites.

Run `make test-core` for the race-enabled development suite. It runs the default
tests in every package except the selected `cmd` cases listed in
`scripts/test-core-full-only.txt`; new tests run in core by default. Branch
pushes use this suite. Pull requests into `develop` or `main`, merge queues and
release tags run the complete suite before merging or publishing.
Run `./scripts/test-core.sh --check` to validate the exclusion list without
executing tests.

Run `make test` for the complete race-enabled suite or `make cover` for complete
race-enabled coverage. The complete targets retain every core and full-only
test. All three targets use a 20-minute per-package timeout because the CLI
subprocess tests can exceed Go's default 10-minute limit. Override it when
needed, for example with `make cover TEST_TIMEOUT=30m`. `make cover.html` uses
the same limit when collecting coverage. Live integration tests are a separate
workflow and are not part of these targets.

## Local Documentation Site

Run `make docs-content` to generate the CLI reference and homepage from command
metadata and `README.md`. These outputs are ignored by Git; edit their sources
instead. The `docs-site-build` and `docs-site-serve` targets generate them before
building or serving the site.

The local Jekyll documentation site uses Ruby gems with native extensions.
Before running `make docs-site-install`, make sure Ruby, Bundler, and a working C
compiler such as `gcc` or `clang` are available on `PATH`. On Debian or Ubuntu
systems, install the compiler toolchain with `sudo apt-get install
build-essential`.
