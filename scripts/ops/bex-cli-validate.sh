#!/usr/bin/env bash
# Verify the deliberately narrow boundary between bex and render-oss/cli.
# Check the local pin records, build and resolved module graph without
# contacting Bex or Render.
set -euo pipefail
cd "$(dirname "$0")/../.."

readonly UPSTREAM_MODULE=github.com/render-oss/cli
readonly EXPECTED_RELEASE=v2.46.0
readonly EXPECTED_COMMIT=b9cd95553564a95d968a503ba6092bbc547c00dd
readonly EXPECTED_VERSION=v1.1.3-0.20261222004255-b9cd95553564
readonly PIN_RECORD=lego/cli/UPSTREAM_RENDER_CLI.md

fail() {
  echo "error: $*" >&2
  exit 1
}

[ -f "$PIN_RECORD" ] || fail "missing $PIN_RECORD"
grep -Fq "**Render release:** \`$EXPECTED_RELEASE\`" "$PIN_RECORD" \
  || fail "pin record must name Render release $EXPECTED_RELEASE"
grep -Fq "**Upstream commit:** \`$EXPECTED_COMMIT\`" "$PIN_RECORD" \
  || fail "pin record must name upstream commit $EXPECTED_COMMIT"
grep -Fq "**Go module version:** \`$EXPECTED_VERSION\`" "$PIN_RECORD" \
  || fail "pin record must name Go module version $EXPECTED_VERSION"
grep -Fq "readonly upstream_version=${EXPECTED_RELEASE#v}" scripts/ops/bex-cli-build.sh \
  || fail "build script must embed upstream version ${EXPECTED_RELEASE#v}"
grep -Fq "current pin (**$EXPECTED_RELEASE**, \`${EXPECTED_COMMIT:0:12}\`)" docs/bex-cli.md \
  || fail "refresh the branding inventory in docs/bex-cli.md for $EXPECTED_RELEASE (${EXPECTED_COMMIT:0:12}) as described in $PIN_RECORD"

actual_version="$(cd lego/cli && go list -m -f '{{.Version}}' "$UPSTREAM_MODULE")"
[ "$actual_version" = "$EXPECTED_VERSION" ] \
  || fail "$UPSTREAM_MODULE version is $actual_version, want $EXPECTED_VERSION; update $PIN_RECORD and review compatibility"

grep -Fq '"github.com/render-oss/cli/cmd"' lego/cli/main.go \
  || fail "lego/cli/main.go no longer imports upstream cmd package"
if find lego/cli -type f -path '*/cmd/*' -print -quit | grep -q .; then
  fail "lego/cli contains a copied cmd tree; keep command implementation upstream"
fi

echo "✓ bex CLI uses $UPSTREAM_MODULE $EXPECTED_VERSION ($EXPECTED_RELEASE) through an import boundary"
