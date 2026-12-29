#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
# SPDX-License-Identifier: GPL-3.0-or-later

set -euo pipefail

repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
manifest="$repo_root/scripts/test-core-full-only.txt"

skip_pattern="$(awk '
FILENAME == ARGV[1] {
  if ($0 ~ /^[[:space:]]*#/ || $0 ~ /^[[:space:]]*$/) next
  if ($0 !~ /^Test[A-Za-z0-9_]+$/) {
    printf "invalid core exclusion at %s:%d: %s\n", FILENAME, FNR, $0 > "/dev/stderr"
    invalid = 1
    next
  }
  if (seen[$0]++) {
    printf "duplicate core exclusion: %s\n", $0 > "/dev/stderr"
    invalid = 1
    next
  }
  names[++count] = $0
  next
}
/^func Test[A-Za-z0-9_]+\(/ {
  name = $2
  sub(/\(.*/, "", name)
  declared[name] = 1
}
END {
  if (count == 0) {
    print "core exclusion manifest is empty" > "/dev/stderr"
    invalid = 1
  }
  for (i = 1; i <= count; i++) {
    if (!(names[i] in declared)) {
      printf "core exclusion is not a cmd test: %s\n", names[i] > "/dev/stderr"
      invalid = 1
    }
  }
  if (invalid) exit 1
  printf "^("
  for (i = 1; i <= count; i++) printf "%s%s", (i == 1 ? "" : "|"), names[i]
  print ")$"
}' "$manifest" "$repo_root"/cmd/*_test.go)"

# Go applies -skip to every package. Reject a future name collision instead of
# silently dropping a non-cmd test from the core suite.
find "$repo_root" -name '*_test.go' ! -path "$repo_root/cmd/*" -print0 |
  xargs -0 awk -v skip="$skip_pattern" '
    /^func Test[A-Za-z0-9_]+\(/ {
      name = $2
      sub(/\(.*/, "", name)
      if (name ~ skip) {
        printf "core exclusion collides with non-cmd test: %s (%s)\n", name, FILENAME > "/dev/stderr"
        invalid = 1
      }
    }
    END { if (invalid) exit 1 }
  '

if [[ ${1:-} == "--check" ]]; then
  exit 0
fi

if (($# == 0)); then
  set -- ./...
fi

# Keep the default suite isolated even when a caller has GOFLAGS with live tags.
export GOFLAGS=
exec go test "$@" -race -count=1 -timeout="${TEST_TIMEOUT:-20m}" -skip="$skip_pattern"
