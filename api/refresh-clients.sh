#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
# SPDX-License-Identifier: GPL-3.0-or-later

# Refresh each unified Camunda client from its own release line.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CAMUNDA_REPOSITORY="https://github.com/camunda/camunda.git"
TARGET="all"
CAMUNDA_TAG=""

usage() {
  cat <<'EOF'
Usage:
  bash api/refresh-clients.sh [--target <all|v88|v89|v810>]
  bash api/refresh-clients.sh --target <v88|v89|v810> --camunda-tag <tag>

Without --camunda-tag, the latest stable numeric patch tag is selected
independently for each requested Camunda minor version. This refreshes only
the unified Camunda clients; legacy Operate/Tasklist and OAuth2 are separate.
EOF
}

minor_for_target() {
  case "$1" in
    v88) printf '8.8\n' ;;
    v89) printf '8.9\n' ;;
    v810) printf '8.10\n' ;;
    *) echo "Unknown target: $1" >&2; exit 1 ;;
  esac
}

validate_tag() {
  local target="$1"
  local minor="$2"
  local tag="$3"
  local stable_pattern="^${minor//./\\.}\.[0-9]+$"
  local prerelease_pattern="^${minor//./\\.}\.[0-9]+-(alpha|rc)[0-9]+$"
  if [[ ! "$tag" =~ $stable_pattern ]] && [[ ! "$tag" =~ $prerelease_pattern ]]; then
    echo "Invalid Camunda tag for $target: $tag" >&2
    exit 1
  fi
}

latest_stable_tag() {
  local minor="$1"
  local refs
  local tag

  if ! refs="$(git ls-remote --tags --refs "$CAMUNDA_REPOSITORY" "refs/tags/$minor.*")"; then
    echo "Could not list Camunda $minor tags" >&2
    return 1
  fi

  tag="$(printf '%s\n' "$refs" | awk -v prefix="$minor." '
    $2 ~ /^refs\/tags\// {
      tag = substr($2, 11)
      if (index(tag, prefix) == 1 && substr(tag, length(prefix) + 1) ~ /^[0-9]+$/)
        print tag
    }
  ' | LC_ALL=C sort -t. -k3,3n | tail -n 1)"
  if [ -z "$tag" ]; then
    echo "No stable Camunda $minor patch tag found" >&2
    return 1
  fi
  printf '%s\n' "$tag"
}

while (($# > 0)); do
  case "$1" in
    --target|--camunda-tag)
      if (($# < 2)) || [[ "$2" == --* ]]; then
        echo "Missing value for $1" >&2
        usage >&2
        exit 1
      fi
      if [ "$1" = --target ]; then TARGET="$2"; else CAMUNDA_TAG="$2"; fi
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

case "$TARGET" in
  *..*|*/*)
    echo "Camunda client output path escapes repository" >&2
    exit 1
    ;;
esac

case "$TARGET" in
  all) targets=(v88 v89 v810) ;;
  v88|v89|v810) targets=("$TARGET") ;;
  *) echo "Unknown target: $TARGET" >&2; usage >&2; exit 1 ;;
esac

if [ -n "$CAMUNDA_TAG" ] && [ "$TARGET" = all ]; then
  echo "--camunda-tag requires one explicit --target" >&2
  exit 1
fi

# Resolve every tag before publishing any client. A missing release line fails
# without leaving an already refreshed client beside an older one.
tags=()
for target in "${targets[@]}"; do
  minor="$(minor_for_target "$target")"
  if [ -n "$CAMUNDA_TAG" ]; then
    validate_tag "$target" "$minor" "$CAMUNDA_TAG"
    tags+=("$CAMUNDA_TAG")
  else
    tag="$(latest_stable_tag "$minor")"
    tags+=("$tag")
  fi
done

for i in "${!targets[@]}"; do
  target="${targets[$i]}"
  tag="${tags[$i]}"
  echo "Refreshing $target from Camunda $tag"
  if [ "$target" = v810 ]; then
    bash "$SCRIPT_DIR/generate-v810-client.sh" --camunda-tag "$tag"
  else
    bash "$SCRIPT_DIR/generate-camunda-client.sh" --target "$target" --camunda-tag "$tag"
  fi
done
