#!/usr/bin/env bash
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/bump-version.sh"
failures=0
repos=$(mktemp -d)
trap 'rm -rf "$repos"' EXIT

new_repo() {
  local root
  root=$(mktemp -d "$repos/repo.XXXXXX")
  mkdir -p "$root/scripts" "$root/demo"
  cp "$script" "$root/scripts/"
  printf 'module example.com/demo\n\ngo 1.27\n' > "$root/demo/go.mod"
  printf '%b' "$1" > "$root/demo/CHANGELOG.md"
  echo "$root"
}

expect() {
  if [ "$2" != "$3" ]; then
    echo "FAIL: $1"
    echo "  expected: $3"
    echo "  actual:   $2"
    failures=$((failures + 1))
  else
    echo "ok: $1"
  fi
}

bump() {
  "$1/scripts/bump-version.sh" "${@:2}" > /dev/null 2>&1
  echo $?
}

today=$(date +%Y-%m-%d)

root=$(new_repo '# Changelog\n\n## Unreleased\n\n- Fix.\n\n## 0.1.3 - 2026-01-01\n\n- Old.\n')
expect "patch succeeds" "$(bump "$root" demo patch)" "0"
expect "Unreleased becomes the next patch, dated" "$(sed -n 3p "$root/demo/CHANGELOG.md")" "## 0.1.4 - $today"
expect "older sections stay" "$(sed -n 7p "$root/demo/CHANGELOG.md")" "## 0.1.3 - 2026-01-01"

root=$(new_repo '# Changelog\n\n## Unreleased\n\n- Break.\n\n## 0.1.3 - 2026-01-01\n\n- Old.\n')
bump "$root" demo/ minor > /dev/null
expect "minor resets the patch and accepts a trailing slash" "$(sed -n 3p "$root/demo/CHANGELOG.md")" "## 0.2.0 - $today"

root=$(new_repo '# Changelog\n\n## Unreleased\n\n- First release.\n')
expect "a first release needs an exact version" "$(bump "$root" demo patch)" "1"
expect "and changes nothing" "$(sed -n 3p "$root/demo/CHANGELOG.md")" "## Unreleased"
bump "$root" demo 0.1.0 > /dev/null
expect "an exact version is used as given" "$(sed -n 3p "$root/demo/CHANGELOG.md")" "## 0.1.0 - $today"

root=$(new_repo '# Changelog\n\n## Unreleased\n\n- Break.\n\n## 1.4.0 - 2026-01-01\n\n- Old.\n')
expect "a v2 needs a new module path" "$(bump "$root" demo major)" "1"

root=$(new_repo '# Changelog\n\n## Unreleased\n\n- Fix.\n\n## 0.3.0 - 2026-01-01\n\n- Old.\n')
expect "an older exact version fails" "$(bump "$root" demo 0.2.9)" "1"
expect "the same version fails" "$(bump "$root" demo 0.3.0)" "1"

root=$(new_repo '# Changelog\n\n## 0.1.3 - 2026-01-01\n\n- Old.\n')
expect "no Unreleased section fails" "$(bump "$root" demo patch)" "1"

root=$(new_repo '# Changelog\n\n## Unreleased\n\n## 0.1.3 - 2026-01-01\n\n- Old.\n')
expect "an empty Unreleased section fails" "$(bump "$root" demo patch)" "1"

root=$(new_repo '# Changelog\n\n## Unreleased\n\n- Fix.\n')
expect "an unknown module fails" "$(bump "$root" missing 0.1.0)" "1"
expect "a bad version word fails" "$(bump "$root" demo huge)" "1"

if [ "$failures" -ne 0 ]; then
  echo "$failures failed"
  exit 1
fi
