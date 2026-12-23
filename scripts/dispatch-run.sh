#!/usr/bin/env bash
# Start a workflow and print its run id: scripts/dispatch-run.sh <workflow> <ref> [input=value...]
# The id comes from the dispatch itself. Looking the run up by commit can find
# an older run instead, when a release job is run again on the same commit.
# Needs gh, GH_TOKEN and GITHUB_REPOSITORY.
set -euo pipefail

workflow="${1:?workflow file}"
ref="${2:?branch or tag}"
shift 2
pause="${WAIT_PAUSE:-5}" # seconds; the test sets 0
args=()
for input in "$@"; do
  args+=(-f "inputs[${input%%=*}]=${input#*=}")
done
id=$(gh api -X POST "repos/$GITHUB_REPOSITORY/actions/workflows/$workflow/dispatches" \
  -f ref="$ref" -F return_run_details=true ${args[@]+"${args[@]}"} --jq '.workflow_run_id // empty')
[[ "$id" =~ ^[0-9]+$ ]] || { echo "$workflow on $ref: GitHub gave no run id" >&2; exit 1; }
# The run can take a moment to show up.
for _ in $(seq 1 30); do
  if gh api "repos/$GITHUB_REPOSITORY/actions/runs/$id" >/dev/null 2>&1; then
    echo "$id"
    exit 0
  fi
  sleep "$pause"
done
echo "$workflow on $ref: run $id never showed up" >&2
exit 1
