#!/usr/bin/env bash
# Fail unless ci.yml is green on an exact commit (BEC-261, BEC-289).
#
#   scripts/ci-green-gate.sh <owner/repo> <full-sha>
#
# Run by release.yml before anything is built. Lists the ci.yml runs of the commit
# and decides with jq: at least one run with status "completed" and conclusion
# "success". The runs API `status=success` filter is not used, it missed a green run
# (BEC-289). Then the api-unit, api-integration and web jobs of that run must all be
# green (the api image job needs the first two).
#
# Polls to absorb indexing lag and a run still in progress. When the attempts are
# exhausted, fails with the runs found and their conclusions.
#
# Environment (defaults in brackets):
#   CI_GATE_ATTEMPTS  list attempts [10]
#   CI_GATE_SLEEP     seconds between attempts [30]
set -euo pipefail

repo=${1:?usage: ci-green-gate.sh <owner/repo> <full-sha>}
sha=${2:?usage: ci-green-gate.sh <owner/repo> <full-sha>}
attempts=${CI_GATE_ATTEMPTS:-10}
sleep_s=${CI_GATE_SLEEP:-30}

# --limit 100: `gh run list` has no exact-SHA mode beyond --commit, keep the page wide.
runs='[]'
run_id=
for ((i = 1; i <= attempts; i++)); do
  runs=$(gh run list --repo "$repo" --workflow ci.yml --commit "$sha" --limit 100 \
    --json databaseId,headSha,status,conclusion)
  run_id=$(jq -r --arg sha "$sha" \
    '[.[] | select(.headSha == $sha and .status == "completed" and .conclusion == "success")][0].databaseId // empty' \
    <<<"$runs")
  [ -z "$run_id" ] || break
  echo "no green ci.yml run for $sha yet (attempt $i/$attempts)"
  if [ "$i" -lt "$attempts" ]; then sleep "$sleep_s"; fi
done

if [ -z "$run_id" ]; then
  echo "::error::no green ci.yml run for $sha after $attempts attempts, wait for CI or re-run the failed jobs"
  echo "runs found for this commit:"
  jq -r --arg sha "$sha" \
    '[.[] | select(.headSha == $sha)] | if length == 0 then "  none" else .[] | "  run \(.databaseId): status=\(.status) conclusion=\(.conclusion // "none")" end' \
    <<<"$runs"
  exit 1
fi

gh run view "$run_id" --repo "$repo" --json jobs \
  --jq '[.jobs[] | select(.name == "API unit tests" or .name == "API integration tests" or .name == "Web") | select(.conclusion == "success")] | length' \
  | grep -qx 3 \
  || { echo "::error::ci run $run_id is missing a green api-unit, api-integration or web job"; exit 1; }
echo "CI run $run_id is green for $sha"
