#!/usr/bin/env bash
# Test scripts/release-push.sh against local bare repos. No network, no registry.
#
#   scripts/test-release-push.sh
#
# "Image push" is modelled by a marker file written only after the script exits 0,
# like release.yml pushes images only after the release-push step succeeds.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
script="$root/scripts/release-push.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export RELEASE_RETRY_SLEEP=0
fails=0

ok() { echo "ok   - $1"; }
ko() { echo "FAIL - $1"; fails=$((fails + 1)); }
check() { # check <description> <command...>
  local d=$1
  shift
  if "$@"; then ok "$d"; else ko "$d"; fi
}

# setup <name>: bare origin with main (CHANGELOG.md, deploy/selfhost/.env.example + one commit), clones a (release) and b (other dev)
setup() {
  local n=$1 c
  mkdir -p "$tmp/$n"
  git init -q --bare -b main "$tmp/$n/origin.git"
  git clone -q "$tmp/$n/origin.git" "$tmp/$n/a" 2>/dev/null
  git clone -q "$tmp/$n/origin.git" "$tmp/$n/b" 2>/dev/null
  for c in a b; do
    git -C "$tmp/$n/$c" config user.name test
    git -C "$tmp/$n/$c" config user.email test@example.invalid
  done
  git -C "$tmp/$n/a" checkout -q -b main
  echo "# Changelog" > "$tmp/$n/a/CHANGELOG.md"
  echo one > "$tmp/$n/a/f"
  mkdir -p "$tmp/$n/a/deploy/selfhost"
  printf '# Image tag\n#OSTRAKON_VERSION=latest\nOSTRAKON_VERSION=v0.0.0\n# end\n' > "$tmp/$n/a/deploy/selfhost/.env.example"
  git -C "$tmp/$n/a" add .
  git -C "$tmp/$n/a" commit -q -m "feat: one"
  git -C "$tmp/$n/a" push -q origin main
  git -C "$tmp/$n/b" pull -q origin main
}

# release <name> [version]: the "build" phase (generate the changelog), then the push phase.
# Sets rc, and writes $tmp/<name>/images.pushed only if the script succeeded.
release() {
  local n=$1
  printf '# Changelog\n\n## [0.1.0]\n' > "$tmp/$n/a/CHANGELOG.md"
  rc=0
  (cd "$tmp/$n/a" && RELEASE_REMOTE=origin RELEASE_BRANCH=main "$script" "${2:-v0.1.0}" >"$tmp/$n/out" 2>&1) || rc=$?
  if [ "$rc" -eq 0 ]; then touch "$tmp/$n/images.pushed"; fi
  return 0
}

remote_tag() { git -C "$tmp/$1/origin.git" rev-parse --verify --quiet "refs/tags/v0.1.0^{commit}" || true; }
remote_main() { git -C "$tmp/$1/origin.git" rev-parse main; }
tag_absent() { [ -z "$(remote_tag "$1")" ]; }
no_images() { [ ! -e "$tmp/$1/images.pushed" ]; }
has_file() { git -C "$tmp/$1/origin.git" ls-tree -r --name-only "$2" | grep -qx "$3"; }
# on_release <name> <released-sha>: the release clone is back on the changelog commit (child of the released one) with a clean tree
on_release() { [ "$(git -C "$tmp/$1/a" rev-parse 'HEAD^')" = "$2" ] && [ "$(git -C "$tmp/$1/a" rev-parse HEAD)" = "$(git -C "$tmp/$1/a" rev-parse 'v0.1.0^{commit}')" ] && [ -z "$(git -C "$tmp/$1/a" status --porcelain)" ]; }

# env_pinned <name> <released-sha> <tagged-sha>: released..tagged differs by the two release files only,
# and .env.example by its active OSTRAKON_VERSION line only
env_pinned() {
  local o="$tmp/$1/origin.git" d
  [ "$(git -C "$o" diff --name-only "$2" "$3")" = "$(printf 'CHANGELOG.md\ndeploy/selfhost/.env.example')" ] || return 1
  d=$(git -C "$o" diff -U0 "$2" "$3" -- deploy/selfhost/.env.example | grep '^[-+][^-+]') || return 1
  [ "$d" = "$(printf -- '-OSTRAKON_VERSION=v0.0.0\n+OSTRAKON_VERSION=v0.1.0')" ]
}
# env_line <name> <sha>: the active OSTRAKON_VERSION line of .env.example at <sha>
env_line() { git -C "$tmp/$1/origin.git" show "$2:deploy/selfhost/.env.example" | grep '^OSTRAKON_VERSION='; }
# untouched <name> <released-sha>: failed before any commit: HEAD is the released commit, only the generated changelog is modified
untouched() { [ "$(git -C "$tmp/$1/a" rev-parse HEAD)" = "$2" ] && [ "$(git -C "$tmp/$1/a" status --porcelain)" = " M CHANGELOG.md" ]; }

echo "== 1. main does not move"
setup s1
released=$(git -C "$tmp/s1/a" rev-parse HEAD)
check "no image marker before the push phase" no_images s1
release s1
check "exit 0" [ "$rc" -eq 0 ]
check "tag on the changelog commit (= main)" [ "$(remote_tag s1)" = "$(remote_main s1)" ]
check "changelog commit is a child of the released commit" [ "$(git -C "$tmp/s1/origin.git" rev-parse 'main^')" = "$released" ]
check "images pushed after the tag" [ -e "$tmp/s1/images.pushed" ]
check "tagged .env.example pins v0.1.0" [ "$(env_line s1 "$(remote_tag s1)")" = "OSTRAKON_VERSION=v0.1.0" ]
check "released..tag differs by CHANGELOG.md and the pinned line only" env_pinned s1 "$released" "$(remote_tag s1)"
echo "-- deploy/selfhost/.env.example, released..tag:"
git -C "$tmp/s1/origin.git" diff "$released" "$(remote_tag s1)" -- deploy/selfhost/.env.example | tail -n +5

echo "== 2. main moves between build and push"
setup s2
released=$(git -C "$tmp/s2/a" rev-parse HEAD)
echo two > "$tmp/s2/b/g"
git -C "$tmp/s2/b" add g
git -C "$tmp/s2/b" commit -q -m "fix: two"
git -C "$tmp/s2/b" push -q origin main
other=$(git -C "$tmp/s2/b" rev-parse HEAD)
release s2
check "exit 0" [ "$rc" -eq 0 ]
tagged=$(remote_tag s2)
check "tag parent is the released commit (not the new main)" [ "$(git -C "$tmp/s2/origin.git" rev-parse "${tagged}^")" = "$released" ]
# The single quotes are intended: $1 and $2 belong to the inner bash -c, they are passed as arguments below.
# shellcheck disable=SC2016
check "tagged tree has no file from the new commit" bash -c '! git -C "$1" ls-tree -r --name-only "$2" | grep -qx g' _ "$tmp/s2/origin.git" "$tagged"
check "main contains the other commit" git -C "$tmp/s2/origin.git" merge-base --is-ancestor "$other" main
check "main contains the tagged commit" git -C "$tmp/s2/origin.git" merge-base --is-ancestor "$tagged" main
check "tagged .env.example pins v0.1.0" [ "$(env_line s2 "$tagged")" = "OSTRAKON_VERSION=v0.1.0" ]
check "released..tag differs by CHANGELOG.md and the pinned line only" env_pinned s2 "$released" "$tagged"
check "main tree has the new file and the changelog" has_file s2 main g
check "images pushed only after success" [ -e "$tmp/s2/images.pushed" ]
check "release clone HEAD is the tagged commit" [ "$(git -C "$tmp/s2/a" rev-parse HEAD)" = "$tagged" ]
check "file from the new commit is not in the working tree" test ! -e "$tmp/s2/a/g"
check "working tree clean on the released changelog commit" on_release s2 "$released"

echo "== 3. merge conflict (CHANGELOG.md edited upstream)"
setup s3
released=$(git -C "$tmp/s3/a" rev-parse HEAD)
echo "other edit" >> "$tmp/s3/b/CHANGELOG.md"
git -C "$tmp/s3/b" commit -q -am "doc: edit changelog"
git -C "$tmp/s3/b" push -q origin main
before=$(remote_main s3)
release s3
check "non-zero exit" [ "$rc" -ne 0 ]
check "conflict reported" grep -q "merge conflict" "$tmp/s3/out"
check "no tag on the remote" tag_absent s3
check "main untouched" [ "$(remote_main s3)" = "$before" ]
check "no image marker" no_images s3
check "tree restored on the changelog commit, clean" on_release s3 "$released"
check "no merge left in progress" test ! -e "$tmp/s3/a/.git/MERGE_HEAD"

echo "== 4. tag already exists"
setup s4
git -C "$tmp/s4/b" tag -a v0.1.0 -m old
git -C "$tmp/s4/b" push -q origin refs/tags/v0.1.0
old=$(remote_tag s4)
before=$(remote_main s4)
release s4
check "non-zero exit" [ "$rc" -ne 0 ]
check "already-exists reported" grep -q "already exists" "$tmp/s4/out"
check "tag unchanged" [ "$(remote_tag s4)" = "$old" ]
check "main untouched" [ "$(remote_main s4)" = "$before" ]
check "no image marker" no_images s4

echo "== 5. push rejected once (race), then accepted"
setup s5
released=$(git -C "$tmp/s5/a" rev-parse HEAD)
flag="$tmp/s5/reject-once"
touch "$flag"
cat > "$tmp/s5/origin.git/hooks/pre-receive" <<HOOK
#!/bin/sh
if [ -e "$flag" ]; then rm -f "$flag"; echo "simulated race" >&2; exit 1; fi
HOOK
chmod +x "$tmp/s5/origin.git/hooks/pre-receive"
release s5
check "exit 0 after a retry" [ "$rc" -eq 0 ]
check "retry reported" grep -q "retrying" "$tmp/s5/out"
check "tag pushed" [ -n "$(remote_tag s5)" ]
check "tree on the changelog commit, clean" on_release s5 "$released"

echo "== 6. push always rejected"
setup s6
released=$(git -C "$tmp/s6/a" rev-parse HEAD)
printf '#!/bin/sh\nexit 1\n' > "$tmp/s6/origin.git/hooks/pre-receive"
chmod +x "$tmp/s6/origin.git/hooks/pre-receive"
release s6
check "non-zero exit after retries" [ "$rc" -ne 0 ]
check "no tag on the remote" tag_absent s6
check "no image marker" no_images s6
check "tree on the changelog commit, clean" on_release s6 "$released"

echo "== 7. .env.example has no active OSTRAKON_VERSION line"
setup s7
printf '# Image tag\n#OSTRAKON_VERSION=latest\n' > "$tmp/s7/a/deploy/selfhost/.env.example"
git -C "$tmp/s7/a" commit -q -am "doc: drop the pin"
released=$(git -C "$tmp/s7/a" rev-parse HEAD)
git -C "$tmp/s7/a" push -q origin main
before=$(remote_main s7)
release s7
check "non-zero exit" [ "$rc" -ne 0 ]
check "missing line reported" grep -q "exactly one active OSTRAKON_VERSION" "$tmp/s7/out"
check "no tag on the remote" tag_absent s7
check "main untouched" [ "$(remote_main s7)" = "$before" ]
check "no image marker" no_images s7
check "no release commit, only the changelog modified" untouched s7 "$released"

echo "== 8. malformed version argument"
setup s8
released=$(git -C "$tmp/s8/a" rev-parse HEAD)
before=$(remote_main s8)
release s8 0.1.0
check "non-zero exit" [ "$rc" -ne 0 ]
check "bad version reported" grep -q "vMAJOR.MINOR.PATCH" "$tmp/s8/out"
check "no tag on the remote" [ -z "$(git -C "$tmp/s8/origin.git" tag)" ]
check "main untouched" [ "$(remote_main s8)" = "$before" ]
check "no image marker" no_images s8
check "no release commit, only the changelog modified" untouched s8 "$released"

echo
if [ "$fails" -ne 0 ]; then
  echo "$fails check(s) failed"
  exit 1
fi
echo "all checks passed"
