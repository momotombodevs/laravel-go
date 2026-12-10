#!/usr/bin/env bash
# Usage: scripts/bump-version.sh <module> <patch|minor|major|X.Y.Z>
#
# Turns the `## Unreleased` section of <module>/CHANGELOG.md into
# `## X.Y.Z - <today>`. The newest version in CHANGELOG.md is the module's
# version: scripts/release.sh tags it `<module>/vX.Y.Z` once it reaches main.
set -euo pipefail

if [ $# -ne 2 ]; then
  echo "Usage: $0 <module> <patch|minor|major|X.Y.Z>" >&2
  exit 1
fi

root=$(cd "$(dirname "$0")/.." && pwd)
module="${1%/}"
changelog="$root/$module/CHANGELOG.md"
semver='^[0-9]+\.[0-9]+\.[0-9]+$'

if [ ! -f "$root/$module/go.mod" ] || [ ! -f "$changelog" ]; then
  echo "No module with a CHANGELOG.md at $module/." >&2
  exit 1
fi

current=$(awk '/^## [0-9]+\.[0-9]+\.[0-9]+( |$)/ { print $2; exit }' "$changelog")

if [[ $2 =~ $semver ]]; then
  next="$2"
elif [[ ! $2 =~ ^(patch|minor|major)$ ]]; then
  echo "The version must be patch, minor, major or X.Y.Z, not $2." >&2
  exit 1
elif [ -z "$current" ]; then
  echo "$module has no released version yet, so give the first one as X.Y.Z (for example 0.1.0)." >&2
  exit 1
else
  IFS=. read -r major minor patch <<< "$current"
  case "$2" in
    patch) next="$major.$minor.$((patch + 1))" ;;
    minor) next="$major.$((minor + 1)).0" ;;
    major) next="$((major + 1)).0.0" ;;
  esac
fi

if [[ ${next%%.*} -ge 2 ]]; then
  echo "Version $next needs the module path to end in /v${next%%.*} (Go's major version rule). Change go.mod and the imports first." >&2
  exit 1
fi

if [ -n "$current" ] && [ "$(printf '%s\n%s\n' "$current" "$next" | sort -V | tail -1)" != "$next" ] || [ "$current" = "$next" ]; then
  echo "$next is not newer than $module's current version $current." >&2
  exit 1
fi

if ! grep -q '^## Unreleased$' "$changelog"; then
  echo "Add a '## Unreleased' section with the changes to $module/CHANGELOG.md first." >&2
  exit 1
fi

if [ -z "$(awk '/^## / { found = ($2 == "Unreleased"); next } found && /[^[:space:]]/' "$changelog")" ]; then
  echo "The '## Unreleased' section of $module/CHANGELOG.md is empty." >&2
  exit 1
fi

tmp=$(mktemp)
awk -v heading="## $next - $(date +%Y-%m-%d)" '$0 == "## Unreleased" { print heading; next } { print }' "$changelog" > "$tmp"
cat "$tmp" > "$changelog"
rm "$tmp"

echo "$module: ${current:-unreleased} -> $next"
echo "Next: run make check, commit, and merge into main. The Release workflow, or scripts/release.sh, then tags $module/v$next and creates its GitHub release."
