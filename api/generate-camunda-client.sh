#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
# SPDX-License-Identifier: GPL-3.0-or-later

# Purpose:
#   Generate one unified Camunda client from a pinned product source tag,
#   preserving every file outside the selected client directory.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
source "$SCRIPT_DIR/generation-tools.sh"

CAMUNDA_REPOSITORY="https://github.com/camunda/camunda.git"
SOURCE_SPEC="zeebe/gateway-protocol/src/main/proto/v2/rest-api.yaml"
TMP_ROOT=""

MUTATION_PATHS=(
  "api/mutations/mutate-search-query-schemas.py"
  "api/mutations/mutate-search-result-schemas.py"
  "api/mutations/mutate-fix-process-instance-filter-fields.py"
  "api/mutations/mutate-fix-jobresult-discriminator.py"
  "api/mutations/mutate-fix-camunda-v2-operation-id-collisions.py"
)
MUTATION_SUFFIXES=(
  "search-query-patched"
  "search-result-patched"
  "process-instance-filter-fields-fixed"
  "jobresult-fixed"
  "opids-fixed"
)
REQUIRED_SYMBOLS=(
  "type ClientWithResponsesInterface interface"
  "func NewClientWithResponses"
  "SearchBatchOperationsWithResponse"
  "GetTopologyWithResponse"
  "SearchElementInstancesWithResponse"
  "SearchIncidentsWithResponse"
  "ResolveIncidentWithResponse"
  "SearchJobsWithResponse"
  "SearchProcessDefinitionsWithResponse"
  "SearchProcessInstancesWithResponse"
  "CancelProcessInstanceWithResponse"
  "GetResourceWithResponse"
  "DeleteResourceOpWithResponse"
  "SearchTenantsWithResponse"
  "SearchUserTasksWithResponse"
  "SearchVariablesWithResponse"
)

usage() {
  cat <<'EOF'
Usage:
  bash api/generate-camunda-client.sh --target <v88|v89|v810> --camunda-tag <tag>

Options:
  --target <target>   Unified client to refresh: v88, v89 or v810.
  --camunda-tag <tag> Source tag from the matching Camunda release line.
EOF
}

cleanup() {
  if [ -n "${TMP_ROOT:-}" ]; then
    rm -rf "$TMP_ROOT"
  fi
}

need() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "missing tool: $1" >&2
    exit 127
  }
}

sha256_file() {
  local path="$1"

  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$path" | awk '{print $1}'
    return 0
  fi

  shasum -a 256 "$path" | awk '{print $1}'
}

sha256_stream() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum | awk '{print $1}'
    return 0
  fi

  shasum -a 256 | awk '{print $1}'
}

checksum_tree() {
  local root="$1"

  if [ ! -d "$root" ]; then
    echo "missing protected tree: $root" >&2
    exit 1
  fi

  (
    cd "$root"
    find . -type f ! -path './.git/*' -print | LC_ALL=C sort | while IFS= read -r path; do
      printf '%s  %s\n' "$(sha256_file "$path")" "${path#./}"
    done
  ) | sha256_stream
}

fingerprint_repository_except_output() {
  (
    cd "$REPO_ROOT"
    python3 - "$OUTPUT_DIR" <<'PY'
import hashlib
import os
import stat
import subprocess
import sys
from pathlib import Path

root = Path.cwd()
output = Path(sys.argv[1]).resolve()
output_rel = output.relative_to(root).as_posix()


def excluded(path: str) -> bool:
    return path == output_rel or path.startswith(output_rel + "/")


digest = hashlib.sha256()
index = subprocess.run(
    ["git", "ls-files", "--stage", "-z"],
    check=True,
    stdout=subprocess.PIPE,
).stdout
for record in index.split(b"\0"):
    if not record:
        continue
    metadata, raw_path = record.split(b"\t", 1)
    path = os.fsdecode(raw_path)
    if excluded(path):
        continue
    digest.update(b"index\0" + metadata + b"\0" + raw_path + b"\0")

listed = subprocess.run(
    ["git", "ls-files", "-co", "--exclude-standard", "-z"],
    check=True,
    stdout=subprocess.PIPE,
).stdout
paths = sorted({os.fsdecode(item) for item in listed.split(b"\0") if item})
for path in paths:
    if excluded(path):
        continue
    raw_path = os.fsencode(path)
    digest.update(b"worktree\0" + raw_path + b"\0")
    try:
        file_stat = os.lstat(path)
    except FileNotFoundError:
        digest.update(b"missing\0")
        continue
    digest.update(f"{stat.S_IMODE(file_stat.st_mode):o}".encode() + b"\0")
    if stat.S_ISLNK(file_stat.st_mode):
        digest.update(b"symlink\0" + os.fsencode(os.readlink(path)) + b"\0")
        continue
    if not stat.S_ISREG(file_stat.st_mode):
        digest.update(b"other\0")
        continue
    digest.update(b"file\0")
    with open(path, "rb") as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(chunk)
    digest.update(b"\0")

print(digest.hexdigest())
PY
  )
}

fingerprint_protected_trees() {
  for version in v88 v89 v810; do
    [ "$version" = "$TARGET" ] && continue
    printf '%s %s\n' "$version" "$(checksum_tree "$REPO_ROOT/internal/clients/camunda/$version")"
  done
}

validate_target_path() {
  local output_parent
  local resolved_parent
  local expected_parent

  case "$OUTPUT_DIR" in
    "$REPO_ROOT"/internal/clients/camunda/$TARGET/camunda)
      ;;
    *)
      echo "$TARGET_LABEL output path escapes repository" >&2
      exit 1
      ;;
  esac

  if [ -L "$OUTPUT_DIR" ]; then
    echo "$TARGET_LABEL output path escapes repository" >&2
    exit 1
  fi

  output_parent="$(dirname "$OUTPUT_DIR")"
  if [ -e "$output_parent" ]; then
    resolved_parent="$(cd "$output_parent" && pwd -P)"
    expected_parent="$(cd "$REPO_ROOT/internal/clients/camunda/$TARGET" && pwd -P)"
    if [ "$resolved_parent" != "$expected_parent" ]; then
      echo "$TARGET_LABEL output path escapes repository" >&2
      exit 1
    fi
  fi
}

validate_tag() {
  local tag="$1"

  local stable_pattern="^${MINOR//./\\.}(\.[0-9]+)?$"
  local prerelease_pattern="^${MINOR//./\\.}\.[0-9]+-(alpha|rc)[0-9]+$"
  if [[ ! "$tag" =~ $stable_pattern ]] && [[ ! "$tag" =~ $prerelease_pattern ]]; then
    echo "Invalid Camunda tag for $TARGET: $tag" >&2
    exit 1
  fi
}

resolve_peeled_commit() {
  local tag="$1"
  local refs
  local peeled

  refs="$(git ls-remote "$CAMUNDA_REPOSITORY" "refs/tags/$tag" "refs/tags/$tag^{}")"
  peeled="$(printf '%s\n' "$refs" | awk -v ref="refs/tags/$tag^{}" '$2 == ref {print $1; exit}')"
  if [ -z "$peeled" ]; then
    peeled="$(printf '%s\n' "$refs" | awk -v ref="refs/tags/$tag" '$2 == ref {print $1; exit}')"
  fi

  if [ -z "$peeled" ]; then
    echo "Could not resolve Camunda tag for $TARGET: $tag" >&2
    exit 1
  fi

  printf '%s\n' "$peeled"
}

verify_commit_policy() {
  local tag="$1"
  local commit="$2"

  if [ "$tag" = "$PINNED_TAG" ] && [ "$commit" != "$PINNED_COMMIT" ]; then
    echo "Commit mismatch for $TARGET tag $tag: expected $PINNED_COMMIT, got $commit" >&2
    exit 1
  fi
}

fetch_source_spec() {
  local tag="$1"
  local commit="$2"
  local source_repo="$TMP_ROOT/camunda"

  mkdir -p "$source_repo"
  git -C "$source_repo" init -q
  git -C "$source_repo" remote add origin "$CAMUNDA_REPOSITORY"
  git -C "$source_repo" sparse-checkout init --no-cone >/dev/null
  git -C "$source_repo" sparse-checkout set "$SOURCE_SPEC_DIR" >/dev/null
  git -C "$source_repo" fetch --depth=1 origin "refs/tags/$tag" >/dev/null
  git -C "$source_repo" checkout -q --detach "$commit"

  if [ ! -f "$source_repo/$SOURCE_SPEC" ]; then
    echo "Missing source spec after fetch: $SOURCE_SPEC" >&2
    exit 1
  fi

  printf '%s\n' "$source_repo/$SOURCE_SPEC"
}

apply_mutation() {
  local input="$1"
  local mutation_path="$2"
  local suffix="$3"
  local mutation="$REPO_ROOT/$mutation_path"
  local base="${input%.yaml}"
  local output="$base-$suffix.yaml"
  local before
  local after

  before="$(sha256_file "$input")"
  python3 "$mutation" "$input" >/dev/null

  if [ ! -f "$output" ]; then
    echo "mutation produced no expected effect: $mutation_path" >&2
    exit 1
  fi

  if ! assert_mutation_semantic_effect "$input" "$output" "$suffix"; then
    echo "mutation produced no expected semantic effect: $mutation_path" >&2
    exit 1
  fi

  after="$(sha256_file "$output")"
  if [ "$before" = "$after" ]; then
    echo "mutation produced no expected effect: $mutation_path" >&2
    exit 1
  fi

  printf '%s\n' "$output"
}

assert_mutation_semantic_effect() {
  local input="$1"
  local output="$2"
  local suffix="$3"

  python3 "$SCRIPT_DIR/validate-v810-mutation-effects.py" "$input" "$output" "$suffix"
}

prepare_spec() {
  local source="$1"
  local prepared_dir="$TMP_ROOT/prepared"
  local bundled="$prepared_dir/rest-api-bundled.yaml"
  local current

  mkdir -p "$prepared_dir"
  generation_redocly bundle "$source" -o "$bundled" >/dev/null || exit 1
  current="$bundled"

  for i in "${!MUTATION_PATHS[@]}"; do
    current="$(apply_mutation "$current" "${MUTATION_PATHS[$i]}" "${MUTATION_SUFFIXES[$i]}")" || exit 1
  done

  printf '%s\n' "$current"
}

generate_client() {
  local prepared_spec="$1"
  local generated_dir="$TMP_ROOT/generated"
  local generated_client="$generated_dir/client.gen.go"

  mkdir -p "$generated_dir"
  "$SCRIPT_DIR/generate-go-client.sh" "$prepared_spec" "$generated_client" camunda || exit 1
  gofmt -w "$generated_client"
  printf '%s\n' "$generated_client"
}

assert_required_symbols() {
  local generated_client="$1"

  for symbol in "${REQUIRED_SYMBOLS[@]}"; do
    if ! grep -Fq "$symbol" "$generated_client"; then
      echo "generated $TARGET client missing required symbol: $symbol" >&2
      exit 1
    fi
  done
}

compile_generated_client() {
  local generated_client="$1"
  local compile_dir="$TMP_ROOT/compile"

  mkdir -p "$compile_dir"
  cp "$generated_client" "$compile_dir/client.gen.go"
  cp "$REPO_ROOT/go.mod" "$REPO_ROOT/go.sum" "$compile_dir/"
  (cd "$compile_dir" && GOWORK=off go mod edit -module=c8volt-$TARGET-generated-compile && GOWORK=off go test -mod=readonly ./...)
}

tool_version() {
  local name="$1"

  case "$name" in
    redocly)
      generation_redocly --version
      ;;
    oapi-codegen)
      generation_oapi_codegen -version 2>&1 | awk '/^v?[0-9]+[.][0-9]+[.][0-9]+/ {version=$0} END {sub(/^v/, "", version); print version}'
      ;;
  esac
}

write_provenance() {
  local tag="$1"
  local commit="$2"
  local source_hash="$3"
  local prepared_spec="$4"
  local generated_client="$5"
  local provenance="$TMP_ROOT/provenance.json"
  local transformation_json="$TMP_ROOT/transformations.json"

  python3 - "$REPO_ROOT" "${MUTATION_PATHS[@]}" >"$transformation_json" <<'PY'
import hashlib
import json
import sys
from pathlib import Path

root = Path(sys.argv[1])
items = []
for path in sys.argv[2:]:
    digest = hashlib.sha256((root / path).read_bytes()).hexdigest()
    items.append({"path": path, "sha256": digest})
print(json.dumps(items, separators=(",", ":")))
PY

  python3 - \
    "$provenance" \
    "$TARGET" \
    "$tag" \
    "$commit" \
    "$SOURCE_SPEC" \
    "$source_hash" \
    "$(cat "$transformation_json")" \
    "$(tool_version redocly)" \
    "$(tool_version oapi-codegen)" \
    "$(sha256_file "$prepared_spec")" \
    "$(sha256_file "$generated_client")" \
    "$(sha256_file "$SCRIPT_DIR/oapi-codegen.yaml")" <<'PY'
import json
import sys
from pathlib import Path

(
    provenance_path,
    target,
    tag,
    commit,
    source_spec,
    source_hash,
    transformations_json,
    redocly_version,
    oapi_codegen_version,
    prepared_hash,
    generated_hash,
    generator_config_hash,
) = sys.argv[1:]

provenance = {
    "schemaVersion": 1,
    "repository": "https://github.com/camunda/camunda.git",
    "tag": tag,
    "commit": commit,
    "sourceSpec": source_spec,
    "sourceSpecSha256": source_hash,
    "transformations": json.loads(transformations_json),
    "tools": {
        "redocly": redocly_version,
        "oapi-codegen": oapi_codegen_version,
    },
    "preparedSpecSha256": prepared_hash,
    "generatedClientSha256": generated_hash,
    "generatorConfigSha256": generator_config_hash,
    "command": f"bash api/refresh-clients.sh --target {target} --camunda-tag {tag}",
}

Path(provenance_path).write_text(
    json.dumps(provenance, indent=2, separators=(",", ": ")) + "\n",
    encoding="utf-8",
)
PY

  printf '%s\n' "$provenance"
}

verify_provenance_hashes() {
  local generated_client="$1"
  local provenance="$2"

  python3 - "$generated_client" "$provenance" <<'PY'
import hashlib
import json
import sys
from pathlib import Path

generated_client = Path(sys.argv[1])
provenance = json.loads(Path(sys.argv[2]).read_text(encoding="utf-8"))
actual = hashlib.sha256(generated_client.read_bytes()).hexdigest()
if provenance.get("generatedClientSha256") != actual:
    raise SystemExit("generated client hash does not match provenance")
PY
}

verify_provenance_identity() {
  local tag="$1"
  local provenance="$2"

  python3 - "$TARGET" "$tag" "$provenance" <<'PY'
import json
import sys
from pathlib import Path

target, tag, provenance_path = sys.argv[1:]
provenance = json.loads(Path(provenance_path).read_text(encoding="utf-8"))
expected_command = f"bash api/refresh-clients.sh --target {target} --camunda-tag {tag}"

if provenance.get("tag") != tag:
    raise SystemExit("provenance tag does not match requested client baseline")
if provenance.get("command") != expected_command:
    raise SystemExit("provenance command does not preserve target identity")
command = provenance.get("command", "")
if any(identity in command for identity in tuple(target + suffix for suffix in ("alpha", "rc", "final"))):
    raise SystemExit("provenance command uses a prerelease-specific client identity")
PY
}

publish_artifacts() {
  local generated_client="$1"
  local provenance="$2"
  local output_parent
  local staging_root
  local staged_dir
  local backup_dir=""
  local had_existing=false

  output_parent="$(dirname "$OUTPUT_DIR")"
  mkdir -p "$output_parent"
  staging_root="$(mktemp -d "$output_parent/.$TARGET-publish.XXXXXX")"
  staged_dir="$staging_root/camunda"
  if ! mkdir -p "$staged_dir"; then
    rm -rf "$staging_root"
    exit 1
  fi

  if [ -d "$OUTPUT_DIR" ]; then
    if ! cp -R "$OUTPUT_DIR/." "$staged_dir/"; then
      echo "Failed to stage existing $TARGET_LABEL generated artifacts" >&2
      rm -rf "$staging_root"
      exit 1
    fi
  fi
  if ! cp "$generated_client" "$staged_dir/client.gen.go"; then
    echo "Failed to stage ${TARGET_LABEL} generated client" >&2
    rm -rf "$staging_root"
    exit 1
  fi
  if ! cp "$provenance" "$staged_dir/provenance.json"; then
    echo "Failed to stage ${TARGET_LABEL} provenance" >&2
    rm -rf "$staging_root"
    exit 1
  fi

  if [ -e "$OUTPUT_DIR" ]; then
    backup_dir="$(mktemp -d "$output_parent/.$TARGET-backup.XXXXXX")"
    if ! rmdir "$backup_dir"; then
      echo "Failed to prepare ${TARGET_LABEL} publication backup" >&2
      rm -rf "$staging_root" "$backup_dir"
      exit 1
    fi
    had_existing=true
    if ! mv "$OUTPUT_DIR" "$backup_dir"; then
      echo "Failed to backup existing $TARGET_LABEL generated artifacts" >&2
      rm -rf "$staging_root" "$backup_dir"
      exit 1
    fi
  fi

  if ! mv "$staged_dir" "$OUTPUT_DIR"; then
    echo "Failed to publish ${TARGET_LABEL} generated artifacts" >&2
    if [ "$had_existing" = true ] && [ -e "$backup_dir" ]; then
      rm -rf "$OUTPUT_DIR"
      if ! mv "$backup_dir" "$OUTPUT_DIR"; then
        echo "Failed to restore existing $TARGET_LABEL generated artifacts" >&2
        rm -rf "$staging_root"
        exit 1
      fi
    fi
    rm -rf "$staging_root"
    exit 1
  fi

  rm -rf "$staging_root"
  if [ "$had_existing" = true ]; then
    rm -rf "$backup_dir"
  fi
}

assert_no_removed_target_dirs() {
  for path in \
    "$REPO_ROOT/internal/clients/camunda/${TARGET}alpha" \
    "$REPO_ROOT/internal/clients/camunda/${TARGET}rc" \
    "$REPO_ROOT/internal/clients/camunda/${TARGET}final"; do
    if [ -e "$path" ]; then
      echo "Unexpected $TARGET_LABEL prerelease output directory: $path" >&2
      exit 1
    fi
  done
}

assert_protected_unchanged() {
  local before="$1"
  local after

  after="$(fingerprint_protected_trees)"
  if [ "$before" != "$after" ]; then
    echo "Protected Camunda client tree changed during $TARGET generation" >&2
    exit 1
  fi
}

assert_repository_allowlist_unchanged() {
  local before="$1"
  local after

  after="$(fingerprint_repository_except_output)"
  if [ "$before" != "$after" ]; then
    echo "Repository changed outside the $TARGET_LABEL output allowlist during generation" >&2
    exit 1
  fi
}

CAMUNDA_TAG=""
TARGET=""
while (($# > 0)); do
  case "$1" in
    --target)
      if (($# < 2)); then
        echo "Missing value for --target" >&2
        exit 1
      fi
      TARGET="$2"
      shift 2
      ;;
    --camunda-tag)
      if (($# < 2)); then
        echo "Missing value for --camunda-tag" >&2
        usage >&2
        exit 1
      fi
      CAMUNDA_TAG="$2"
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

if [ -z "$CAMUNDA_TAG" ]; then
  echo "Missing value for --camunda-tag" >&2
  usage >&2
  exit 1
fi

case "$TARGET" in
  v88)
    MINOR="8.8"
    TARGET_LABEL="V88"
    PINNED_TAG="8.8.51"
    PINNED_COMMIT="7d60f1471726d8c95ef5bbe14e4bd1fdb44814d5"
    SOURCE_SPEC="zeebe/gateway-protocol/src/main/proto/rest-api.yaml"
    MUTATION_PATHS[4]="api/mutations/mutate-v88-operation-ids.py"
    MUTATION_SUFFIXES[4]="v88-opids-fixed"
    ;;
  v810)
    MINOR="8.10"
    TARGET_LABEL="V810"
    PINNED_TAG="8.10.15"
    PINNED_COMMIT="d1b03aa86ff87a77d4bfa57b8b80fb8b3276355d"
    ;;
  v89)
    MINOR="8.9"
    TARGET_LABEL="V89"
    PINNED_TAG="8.9.32"
    PINNED_COMMIT="a2a5451d46bd1cf2b5a973c670f278a787f56055"
    ;;
  *)
    echo "Unknown target: $TARGET" >&2
    usage >&2
    exit 1
    ;;
esac
SOURCE_SPEC_DIR="${SOURCE_SPEC%/*}"
OUTPUT_DIR="$REPO_ROOT/internal/clients/camunda/$TARGET/camunda"

validate_target_path
validate_tag "$CAMUNDA_TAG"

generation_redocly --version >/dev/null
need python3
need go
need git
generation_oapi_codegen -version >/dev/null

TMP_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/c8volt-$TARGET-client.XXXXXX")"
trap cleanup EXIT

protected_before="$(fingerprint_protected_trees)"
repository_before="$(fingerprint_repository_except_output)"
peeled_commit="$(resolve_peeled_commit "$CAMUNDA_TAG")" || exit 1
verify_commit_policy "$CAMUNDA_TAG" "$peeled_commit"

source_spec_path="$(fetch_source_spec "$CAMUNDA_TAG" "$peeled_commit")" || exit 1
source_spec_hash="$(sha256_file "$source_spec_path")"
prepared_spec="$(prepare_spec "$source_spec_path")" || exit 1
generated_client="$(generate_client "$prepared_spec")" || exit 1

assert_required_symbols "$generated_client"
compile_generated_client "$generated_client" >/dev/null

provenance="$(write_provenance "$CAMUNDA_TAG" "$peeled_commit" "$source_spec_hash" "$prepared_spec" "$generated_client")" || exit 1
verify_provenance_hashes "$generated_client" "$provenance"
verify_provenance_identity "$CAMUNDA_TAG" "$provenance"

assert_protected_unchanged "$protected_before"
assert_repository_allowlist_unchanged "$repository_before"
publish_artifacts "$generated_client" "$provenance"
assert_no_removed_target_dirs
assert_protected_unchanged "$protected_before"
assert_repository_allowlist_unchanged "$repository_before"
