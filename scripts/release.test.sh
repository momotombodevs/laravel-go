#!/usr/bin/env bash
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/release.sh"
failures=0
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# gh and curl are stubs that log their arguments. gh keeps the releases it creates
# in a file, and reports the visibility in $work/visibility.
mkdir "$work/bin"
cat > "$work/bin/gh" << 'EOF'
#!/usr/bin/env bash
echo "gh $*" >> "$WORK/calls"
case "$1 $2" in
  "repo view") cat "$WORK/visibility" ;;
  "release view") grep -qxF "$3" "$WORK/releases" 2> /dev/null ;;
  "release create") echo "$3" >> "$WORK/releases" ;;
esac
EOF
cat > "$work/bin/curl" << 'EOF'
#!/usr/bin/env bash
echo "curl ${*: -1}" >> "$WORK/calls"
EOF
chmod +x "$work/bin/gh" "$work/bin/curl"
export WORK="$work" PATH="$work/bin:$PATH"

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

new_repo() {
  rm -rf "$work/origin.git" "$work/repo" "$work/calls" "$work/releases"
  echo PUBLIC > "$work/visibility"
  git init --quiet --bare -b main "$work/origin.git"
  git init --quiet -b main "$work/repo"
  cd "$work/repo"
  git config user.email test@example.com
  git config user.name test
  mkdir scripts demo draft tools
  cp "$script" scripts/
  printf 'module example.com/demo\n\ngo 1.27\n' > demo/go.mod
  printf '# Changelog\n\n## 0.1.0 - 2026-12-09\n\n- First release.\n\n## 0.0.9 - 2026-12-01\n\n- Old.\n' > demo/CHANGELOG.md
  printf 'module example.com/draft\n\ngo 1.27\n' > draft/go.mod
  printf '# Changelog\n\n## Unreleased\n\n- Work in progress.\n' > draft/CHANGELOG.md
  printf 'module example.com/tools\n\ngo 1.27\n' > tools/go.mod
  printf '# Changelog\n\n## 1.0.0 - 2026-12-09\n' > tools/CHANGELOG.md
  git add .
  git commit --quiet -m init
  git remote add origin "$work/origin.git"
  git push --quiet origin main
}

remote_tags() {
  git --git-dir="$work/origin.git" tag | tr '\n' ' '
}

calls() {
  grep -c "$1" "$work/calls" 2> /dev/null || true
}

new_repo
scripts/release.sh > /dev/null
expect "a released version is tagged at origin/main" "$(git --git-dir="$work/origin.git" rev-parse 'demo/v0.1.0^{commit}')" "$(git rev-parse HEAD)"
expect "unreleased modules and tools aren't tagged" "$(remote_tags)" "demo/v0.1.0 "
expect "the release takes its notes from its CHANGELOG.md section" "$(grep -c 'release create demo/v0.1.0 --verify-tag --title demo v0.1.0 --notes' "$work/calls")" "1"
expect "the notes leave out older versions" "$(calls 'Old.')" "0"
expect "the Go proxy is asked for the version" "$(calls 'curl https://proxy.golang.org/example.com/demo/@v/v0.1.0.info')" "1"

scripts/release.sh > /dev/null
expect "a second run doesn't release again" "$(calls 'release create')" "1"
expect "but asks the proxy again" "$(calls 'curl ')" "2"

new_repo
git tag demo/v0.1.0
git push --quiet origin demo/v0.1.0
scripts/release.sh > /dev/null
expect "a run finishes a release whose tag an earlier run pushed" "$(calls 'release create demo/v0.1.0')" "1"

new_repo
scripts/release.sh --dry-run > /dev/null
expect "a dry run pushes no tag" "$(remote_tags)" ""
expect "and creates no release" "$(calls 'release create')" "0"

new_repo
echo PRIVATE > "$work/visibility"
expect "a private repository fails" "$(scripts/release.sh > /dev/null 2>&1 && echo 0 || echo 1)" "1"
expect "before any tag is pushed" "$(remote_tags)" ""

new_repo
git commit --quiet --allow-empty -m unpushed
expect "a commit that isn't on origin/main fails" "$(scripts/release.sh HEAD > /dev/null 2>&1 && echo 0 || echo 1)" "1"
expect "and pushes no tag" "$(remote_tags)" ""

if [ "$failures" -gt 0 ]; then
  echo "$failures test(s) failed."
  exit 1
fi
