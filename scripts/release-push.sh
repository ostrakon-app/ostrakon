#!/usr/bin/env bash
# Commit the changelog, tag the release and push both to the remote, atomically.
#
#   scripts/release-push.sh <version>
#
# Run by release.yml after the images are built (not pushed) and before any image
# is pushed. HEAD is the released commit (the one the images were built from) and
# CHANGELOG.md is already generated in the working tree. The script:
#
#   1. commits CHANGELOG.md on HEAD as "chore(release): <version>" (R), and tags R.
#      The tag therefore always means "released commit + changelog", as before.
#   2. pushes R (branch) and the tag in one `git push --atomic`.
#      - branch did not move: R is a fast-forward, pushed as is.
#      - branch moved: R is merged (no-ff) into the new tip and the merge is pushed.
#        The tag stays on R, so it never includes commits the images lack, and the
#        pushed branch contains the tagged commit. A merge conflict (CHANGELOG.md
#        edited upstream) aborts: nothing is pushed.
#      - push rejected (race): fetch again and retry, RELEASE_MAX_RETRIES times.
#
# Environment (defaults in brackets):
#   RELEASE_REMOTE       remote name or URL [origin]
#   RELEASE_BRANCH       branch to update [main]
#   RELEASE_SHA          if set, HEAD must equal it (the dispatched commit)
#   RELEASE_MAX_RETRIES  push attempts [3]
#   RELEASE_RETRY_SLEEP  seconds between attempts [2]
#
# git user.name / user.email must be configured by the caller.
set -euo pipefail

die() {
  echo "release-push: $*" >&2
  exit 1
}

if [ "$#" -ne 1 ]; then
  echo "usage: $0 <version>" >&2
  exit 2
fi

version=$1
remote=${RELEASE_REMOTE:-origin}
branch=${RELEASE_BRANCH:-main}
max_retries=${RELEASE_MAX_RETRIES:-3}
base_ref=refs/release-push/base

released=$(git rev-parse --verify HEAD) || die "no HEAD"
if [ -n "${RELEASE_SHA:-}" ] && [ "$released" != "$RELEASE_SHA" ]; then
  die "HEAD ${released} is not the released commit ${RELEASE_SHA}"
fi
[ -f CHANGELOG.md ] || die "CHANGELOG.md not found: generate it before running this script"

# The tag must not exist anywhere yet.
if git rev-parse --verify --quiet "refs/tags/${version}" >/dev/null; then
  die "tag ${version} already exists locally"
fi
rc=0
git ls-remote --exit-code --tags "$remote" "refs/tags/${version}" >/dev/null 2>&1 || rc=$?
case "$rc" in
  0) die "tag ${version} already exists on ${remote}" ;;
  2) ;;
  *) die "cannot list tags on ${remote} (git exit ${rc})" ;;
esac

# 1. changelog commit + tag, both on the released commit.
git add CHANGELOG.md
if git diff --cached --quiet; then
  committed=0
else
  git commit -q -m "chore(release): ${version}"
  committed=1
fi
release_commit=$(git rev-parse HEAD)

# The merge below runs on a detached checkout of the new branch tip. The images
# are built from the working tree afterwards, so always leave it on the released
# commit (the tag target), on success and on every failure exit.
restore_tree() {
  local status=$?
  if [ "$(git rev-parse HEAD 2>/dev/null || true)" != "$release_commit" ]; then
    git merge --abort >/dev/null 2>&1 || true
    git checkout -q --detach "$release_commit" || echo "release-push: could not restore ${release_commit}" >&2
  fi
  exit "$status"
}
trap restore_tree EXIT

git tag -a "$version" -m "release: ${version}" "$release_commit"

# 2. push, retrying on a moving branch.
attempt=1
while :; do
  if [ "$committed" -eq 0 ]; then
    # Nothing to commit: only the tag (on the released commit) goes out.
    if git push "$remote" "refs/tags/${version}"; then
      break
    fi
  else
    git fetch -q "$remote" "+refs/heads/${branch}:${base_ref}" \
      || die "cannot fetch ${branch} from ${remote}"
    base=$(git rev-parse --verify "$base_ref")
    if git merge-base --is-ancestor "$base" "$release_commit"; then
      push_sha=$release_commit
    else
      echo "release-push: ${branch} moved (${base}), merging ${release_commit} into it"
      git checkout -q --detach "$base"
      if ! git merge --no-ff -q -m "chore(release): merge ${version} into ${branch}" "$release_commit"; then
        git merge --abort || true
        die "merge conflict with ${branch} at ${base}: nothing pushed, resolve by hand"
      fi
      push_sha=$(git rev-parse HEAD)
    fi
    if git push --atomic "$remote" "${push_sha}:refs/heads/${branch}" "refs/tags/${version}"; then
      break
    fi
  fi
  if [ "$attempt" -ge "$max_retries" ]; then
    die "push still rejected after ${attempt} attempts: nothing pushed"
  fi
  attempt=$((attempt + 1))
  echo "release-push: push rejected, retrying (${attempt}/${max_retries})" >&2
  sleep "${RELEASE_RETRY_SLEEP:-2}"
done

echo "release-push: ${version} -> ${release_commit} pushed to ${remote}/${branch}"
