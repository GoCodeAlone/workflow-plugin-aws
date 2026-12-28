#!/usr/bin/env bash
# Offline wiring check. Exercise only the current compiler gate with two stubs.
set -euo pipefail
workflow="$(dirname "$0")/../.github/workflows/iac-host-conformance.yml"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Check the real step sequence and guards, without simulating the Actions scheduler.
pin=actions/setup-go@4a3601121dd01d1626a1e23e37211e3254c1c06c
[[ "$(grep -c 'uses: actions/setup-go@' "$workflow")" == 2 ]]
grep -A3 -F "      - uses: $pin " "$workflow" > "$tmp/min"
grep -Fxq '          go-version-file: go.mod' "$tmp/min"
grep -Fxq '          cache: false' "$tmp/min"
sed -n '/^      - name: Conformance against declared minimum engine$/,/^        run: |$/p' "$workflow" > "$tmp/steps"
diff -u - "$tmp/steps" <<'STEPS'
      - name: Conformance against declared minimum engine
        id: minimum
        run: ./scripts/workflow-iac-host-conformance.sh "${{ steps.versions.outputs.min }}" min

      - name: Set up Go for current engine
        id: current_go
        if: success() && steps.minimum.outcome == 'success' && steps.versions.outputs.current != steps.versions.outputs.min
        uses: actions/setup-go@4a3601121dd01d1626a1e23e37211e3254c1c06c # v6.4.0
        with:
          go-version: '1.27.5'
          cache: false

      - name: Conformance against current engine release
        if: success() && steps.minimum.outcome == 'success' && steps.current_go.outcome == 'success' && steps.versions.outputs.current != steps.versions.outputs.min
        env:
          GOTOOLCHAIN: local
          CURRENT_ENGINE: ${{ steps.versions.outputs.current }}
        run: |
STEPS
awk '/^      - name: Conformance against current engine release$/ { current=1; next }
     current && /^        run: \|$/ { body=1; next }
     body && !/^          / { exit }
     body { print substr($0,11) }' "$workflow" > "$tmp/current.sh"
cd "$tmp"
mkdir bin scripts
cat > bin/go <<'GO'
#!/bin/bash
[[ "$*" == 'env GOVERSION GOTOOLCHAIN' && "$GOTOOLCHAIN" == local ]] || exit 91
echo probe >> calls
echo "$COMPILER"
echo "$TOOLCHAIN"
exit "$PROBE_RC"
GO
cat > scripts/workflow-iac-host-conformance.sh <<'RUN'
#!/bin/bash
[[ "$*" == 'v0.99.0 current' && "$GOTOOLCHAIN" == local ]] || exit 92
echo run >> calls
exit "$RUN_RC"
RUN
chmod +x bin/go scripts/workflow-iac-host-conformance.sh
check() {
  local rc=0
  : > calls
  env -i PATH="$tmp/bin" GOTOOLCHAIN=local CURRENT_ENGINE=v0.99.0 COMPILER="$1" TOOLCHAIN="${6:-local}" PROBE_RC="$2" RUN_RC="$3" \
    /bin/bash current.sh || rc=$?
  [[ "$rc" == "$4" && "$(cat calls)" == "$5" ]]
}
check go1.26.4 0 0 1 probe
check go1.27.5 0 0 1 probe auto
check go1.27.5 42 0 42 probe
check go1.27.5 0 43 43 $'probe\nrun'
check go1.27.5 0 0 0 $'probe\nrun'
