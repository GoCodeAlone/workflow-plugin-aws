#!/usr/bin/env bash
# Offline driver for the real script. Only the empty fixture root can be copied.
set -euo pipefail
runner="$(cd "$(dirname "$0")" && pwd)/workflow-iac-host-conformance.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/bin" "$tmp/empty"
for tool in bash mktemp mkdir rm rsync tee jq; do
  ln -s "$(type -P "$tool")" "$tmp/bin/$tool"
done
cat > "$tmp/bin/git" <<'GIT'
#!/bin/bash
[[ "$*" == "rev-parse --show-toplevel" ]] || exit 90
echo "$TMPDIR/empty"
GIT
cat > "$tmp/bin/go" <<'GO'
#!/bin/bash
set -eu
module=github.com/GoCodeAlone/workflow
pkg=github.com/GoCodeAlone/workflow-plugin-aws/internal
test=TestWorkflowHostConformance_LoadsTypedIaCPlugin
case "$1" in
  mod)
    [[ "$*" == "mod edit -require $module@$VERSION" || "$*" == "mod tidy" ]] || exit 91
    exit 0 ;;
  list)
    [[ "$*" == "list -m -json $module" && "$GOWORK" == off ]] || exit 92
    replacement=""
    if [[ "$CASE" == replaced ]]; then replacement=',"Replace":{"Path":"other"}'; fi
    if [[ "$CASE" == drift ]]; then VERSION=v0.85.2; fi
    printf '{"Path":"%s","Version":"%s"%s}\n' "$module" "$VERSION" "$replacement"
    exit 0 ;;
  test)
    [[ "$WORKFLOW_IAC_HOST_CONFORMANCE" == 1 && "$GOWORK" == off ]] || exit 93
    [[ "$*" == "test ./internal -run ^${test}$ -count=1 -v -json" ]] || exit 94
    echo tested >> "$TMPDIR/calls" ;;
  *) exit 95 ;;
esac
event() {
  printf '{"Package":"%s","Action":"%s","Test":"%s"}\n' "$pkg" "$1" "$test"
}
if [[ "$CASE" == wrong-package ]]; then pkg=other; fi
if [[ "$CASE" == wrong-test ]]; then test+=Suffix; fi
printf '{"Package":"%s","Action":"start"}\n' "$pkg"
if [[ "$CASE" != no-match ]]; then
  if [[ "$CASE" == reversed ]]; then event pass; fi
  event run
  event output
  case "$CASE" in
    reversed) ;;
    duplicate) event pass; event pass ;;
    skip|fail) event "$CASE" ;;
    *) event pass ;;
  esac
fi
if [[ "$CASE" != missing-end ]]; then printf '{"Package":"%s","Action":"pass"}\n' "$pkg"; fi
if [[ "$CASE" == malformed ]]; then echo '{'; fi
if [[ "$CASE" == exit42 ]]; then exit 42; fi
GO
chmod +x "$tmp/bin/git" "$tmp/bin/go"

check() {
  local scenario="$1" expected="$2" version="${3:-0.73.0}" status=0
  : > "$tmp/calls"
  env -i PATH="$tmp/bin" TMPDIR="$tmp" VERSION="v${version#v}" CASE="$scenario" \
    bash "$runner" "$version" "$scenario" > "$tmp/log" 2>&1 || status=$?
  if [[ "$status" != "$expected" ]]; then
    cat "$tmp/log" >&2
    echo "$scenario: expected $expected, got $status" >&2
    exit 1
  fi
  case "$scenario" in
    drift|replaced) [[ ! -s "$tmp/calls" ]] ;;
    *) [[ "$(cat "$tmp/calls")" == tested ]] && grep -q '"Action":"start"' "$tmp/log" || exit 1 ;;
  esac
  echo "PASS $scenario"
}
check min 0
check current 0 v0.85.2
for scenario in drift replaced no-match wrong-package wrong-test reversed duplicate skip fail missing-end malformed; do
  check "$scenario" 1
done
check exit42 42
