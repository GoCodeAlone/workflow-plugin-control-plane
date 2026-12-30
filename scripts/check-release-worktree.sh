#!/usr/bin/env bash
# Fail closed around the one legitimate GoReleaser worktree mutation.
# Run from a fresh, exclusively owned checkout. Never log file contents.
set -euo pipefail

refuse() {
  printf 'release worktree refused: %s\n' "$1" >&2
  exit 1
}

[[ $# -ge 2 && $# -le 3 ]] || refuse arguments
phase=$1
head=$2
[[ "$head" =~ ^[0-9a-f]{40}$ ]] || refuse source-identity
observed=$(git rev-parse HEAD) || refuse source-identity
[[ "$observed" == "$head" ]] || refuse source-identity
root=$(pwd -P)
top=$(git rev-parse --show-toplevel) || refuse checkout-root
[[ "$top" == "$root" ]] || refuse checkout-root
git diff --cached --quiet HEAD -- || refuse staged-drift
flags=$(git ls-files -v)
while IFS= read -r row; do
  [[ "$row" != [a-z]* && "$row" != S\ * ]] || refuse hidden-index-entry
done <<< "$flags"
tracked_dist=$(git ls-files -- dist) || refuse tracked-dist
[[ -z "$tracked_dist" ]] || refuse tracked-dist
[[ -f plugin.json && ! -L plugin.json && ! -x plugin.json ]] || refuse manifest-file
[[ "$(git ls-files --stage -- plugin.json | cut -d ' ' -f 1)" == 100644 ]] || refuse manifest-mode

case "$phase" in
  before)
    [[ $# == 2 ]] || refuse arguments
    [[ ! -e dist && ! -L dist ]] || refuse preexisting-dist
    git diff --quiet HEAD -- || refuse tracked-drift
    # Do not hide ignored inputs either: this must be a pristine runner.
    untracked=$(git ls-files --others) || refuse untracked-input
    [[ -z "$untracked" ]] || refuse untracked-input
    ;;
  after)
    [[ $# == 3 ]] || refuse arguments
    version=$3
    [[ "$version" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-SNAPSHOT-[0-9a-f]{7,40})?$ ]] || refuse version
    paths=$(git diff --name-only HEAD --)
    [[ -z "$paths" || "$paths" == plugin.json ]] || refuse tracked-drift
    git diff --quiet HEAD -- go.mod go.sum || refuse lock-drift
    [[ -d "${RUNNER_TEMP:-}" && ! -L "$RUNNER_TEMP" ]] || refuse temp-root
    expected=$(mktemp "$RUNNER_TEMP/crm-stamp.XXXXXX")
    trap 'rm -f -- "$expected"' EXIT
    git show HEAD:plugin.json | sed -e 's/"version": ".*"/"version": "'"$version"'"/' > "$expected"
    cmp -s "$expected" plugin.json || refuse manifest-stamp
    # Only this exact previously absent output root is admitted, not a
    # blanket gitignore exception. Never follow links or special files.
    [[ -d dist && ! -L dist && "$(realpath -- dist)" == "$root/dist" ]] || refuse generated-root
    unsafe=$(find -P dist -mindepth 1 \( ! -type f ! -type d -o -type f -links +1 \) -print -quit)
    [[ -z "$unsafe" ]] || refuse generated-file-type
    for file in dist/artifacts.json dist/checksums.txt; do
      [[ -f "$file" && -s "$file" && ! -L "$file" ]] || refuse generated-inventory
    done
    # Classify one exact NUL-delimited census, without pathspec exclusions
    # or quoting assumptions. The anchored generated root was checked above.
    census=$(mktemp "$RUNNER_TEMP/crm-untracked.XXXXXX" 2>/dev/null) || refuse untracked-census
    trap 'rm -f -- "$expected" "$census"' EXIT
    git ls-files --others -z > "$census" 2>/dev/null || refuse untracked-census
    outside=0
    while IFS= read -r -d '' path; do
      case "$path" in
        dist/*) ;;
        *) outside=$((outside + 1)) ;;
      esac
    done < "$census"
    if (( outside != 0 )); then
      digest=$(sha256sum < "$census" 2>/dev/null) || refuse untracked-census
      printf 'release worktree census: outside=%d sha256=%s\n' "$outside" "${digest%% *}" >&2
      refuse untracked-outside-dist
    fi
    ;;
  *) refuse arguments ;;
esac
