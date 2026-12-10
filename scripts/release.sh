#!/usr/bin/env bash
# Usage: scripts/release.sh [--dry-run] [commit]
#
# Releases, at a commit of origin/main (origin/main itself by default), every module
# whose newest CHANGELOG.md version has no <module>/v<version> tag yet: it pushes the
# tag, creates a GitHub release from that CHANGELOG.md section, and asks the Go proxy
# for the version so pkg.go.dev lists it. Running it again finishes what an earlier
# run left undone. The Release workflow runs it after CI passes on main.
set -euo pipefail

dry_run=false
if [ "${1:-}" = "--dry-run" ]; then
  dry_run=true
  shift
fi

cd "$(dirname "$0")/.."
git fetch --quiet --tags origin
commit=$(git rev-parse --verify "${1:-origin/main}^{commit}")

if ! git merge-base --is-ancestor "$commit" origin/main; then
  echo "$commit isn't on origin/main: release only what main holds." >&2
  exit 1
fi

if [ "$(gh repo view --json visibility --jq .visibility)" != "PUBLIC" ]; then
  echo "The repository is private, so the Go proxy can't fetch it and nobody else can install a module: make it public first." >&2
  $dry_run || exit 1
fi

for module in $(git ls-tree -d --name-only "$commit"); do
  [ "$module" = "tools" ] && continue
  gomod=$(git show "$commit:$module/go.mod" 2> /dev/null) || continue
  changelog=$(git show "$commit:$module/CHANGELOG.md" 2> /dev/null) || continue

  version=$(awk '/^## [0-9]+\.[0-9]+\.[0-9]+( |$)/ { print $2; exit }' <<< "$changelog")
  if [ -z "$version" ]; then
    echo "$module has no released version yet."
    continue
  fi

  tag="$module/v$version"
  module_path=$(awk '/^module / { print $2; exit }' <<< "$gomod")

  if $dry_run; then
    if git rev-parse --quiet --verify "refs/tags/$tag" > /dev/null; then
      echo "$tag already exists: would finish its release and ask the proxy for $module_path@v$version."
    else
      echo "Would tag $tag at $commit, release it, and ask the proxy for $module_path@v$version."
    fi
    continue
  fi

  if git rev-parse --quiet --verify "refs/tags/$tag" > /dev/null; then
    echo "$tag already exists."
  else
    git tag "$tag" "$commit"
    git push --quiet origin "refs/tags/$tag"
  fi

  if ! gh release view "$tag" > /dev/null 2>&1; then
    notes=$(awk -v version="$version" '
      /^## / { if (found) exit; found = ($2 == version); next }
      found { print }
    ' <<< "$changelog")
    gh release create "$tag" --verify-tag --title "$module v$version" --notes "$notes" > /dev/null
  fi

  curl --silent --show-error --fail --retry 5 --retry-delay 10 --retry-all-errors \
    "https://proxy.golang.org/$module_path/@v/v$version.info" > /dev/null
  echo "Released $tag: go get $module_path@v$version"
done
