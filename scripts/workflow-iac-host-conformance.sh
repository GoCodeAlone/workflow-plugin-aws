#!/usr/bin/env bash
set -euo pipefail

engine_version="${1:?usage: workflow-iac-host-conformance.sh <workflow-engine-version> [label]}"
label="${2:-${engine_version}}"

case "${engine_version}" in
  v*) ;;
  *) engine_version="v${engine_version}" ;;
esac

repo_root="$(git rev-parse --show-toplevel)"
tmp_dir="$(mktemp -d)"
trap 'rm -rf "${tmp_dir}"' EXIT

work_dir="${tmp_dir}/repo"
mkdir -p "${work_dir}"

rsync -a \
  --exclude '.git' \
  --exclude '.worktrees' \
  --exclude '_worktrees' \
  --exclude 'data' \
  "${repo_root}/" "${work_dir}/"

cd "${work_dir}"

echo "==> workflow IaC host conformance (${label}): github.com/GoCodeAlone/workflow@${engine_version}"
go mod edit -require "github.com/GoCodeAlone/workflow@${engine_version}"
GOWORK=off go mod tidy

# Tidy can raise the requested minimum to satisfy another dependency.
GOWORK=off go list -m -json github.com/GoCodeAlone/workflow > "$tmp_dir/engine.json"
if ! jq -es --arg version "$engine_version" '
  length == 1 and .[0].Path == "github.com/GoCodeAlone/workflow"
  and .[0].Version == $version and .[0].Replace == null
' "$tmp_dir/engine.json" >/dev/null; then
  echo "Expected unreplaced Workflow $engine_version after tidy ($label)" >&2
  exit 1
fi

# Go can return success when no test matched or the selected test skipped.
test_name=TestWorkflowHostConformance_LoadsTypedIaCPlugin
WORKFLOW_IAC_HOST_CONFORMANCE=1 GOWORK=off go test ./internal -run "^${test_name}$" -count=1 -v -json |
  tee "$tmp_dir/events.json"
if ! jq -es --arg name "$test_name" --arg pkg github.com/GoCodeAlone/workflow-plugin-aws/internal '
  map(select(.Action != "output" and .Action != "build-output") | [.Package, .Test, .Action]) ==
  [[$pkg, null, "start"], [$pkg, $name, "run"], [$pkg, $name, "pass"], [$pkg, null, "pass"]]
' "$tmp_dir/events.json" >/dev/null; then
  echo "Expected one complete RUN and PASS for $test_name ($label)" >&2
  exit 1
fi
