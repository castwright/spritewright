#!/usr/bin/env bash
# Wait for a workflow run to pass: scripts/wait-for-run.sh <run id>
# GitHub sometimes has no Mac free and fails a job that never started. Those
# get run again, up to three times. A job that ran and failed (it has steps)
# fails this too. Needs gh, GH_TOKEN and GITHUB_REPOSITORY.
set -euo pipefail

id="${1:?run id}"
pause="${WAIT_PAUSE:-15}" # seconds; the test sets 0
reruns=0
while :; do
  gh run watch "$id" -R "$GITHUB_REPOSITORY" --interval 15 >/dev/null || true
  state=$(gh run view "$id" -R "$GITHUB_REPOSITORY" --json status,conclusion --jq '.status + " " + .conclusion')
  if [[ "$state" == "completed success" ]]; then
    exit 0
  fi
  if [[ "$state" != completed* ]]; then # the watch dropped, not the run
    sleep "$pause"
    continue
  fi
  # A job skipped because one it needs never started isn't a failure of its own.
  ran=$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/$id/jobs?per_page=100" \
    --jq '[.jobs[] | select(.conclusion != "success" and .conclusion != "skipped" and (.steps | length) > 0)] | length')
  if [[ "$ran" != 0 || "$reruns" -ge 3 ]]; then
    echo "Run $id: $state; $ran job(s) ran and didn't pass, $reruns rerun(s)"
    exit 1
  fi
  reruns=$((reruns + 1))
  echo "Run $id: no runner picked up a job; rerun $reruns"
  gh run rerun "$id" -R "$GITHUB_REPOSITORY" --failed
  sleep "$pause"
done
