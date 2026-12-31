#!/usr/bin/env bash
# The committed dashboard ledgers through render-dashboard-ops.sh's rules,
# offline: every row is well formed, and a bundle built from their rows (each
# operation in the entry chunk, each flag called there through both flag chunks'
# hooks, each fragment and enum bex mirrors as its row has it, each URL a
# builder of the urls chunk) reads back as all dispositioned and matching. The
# live comparison is the weekly job's; this catches a bad row on the push that
# adds it.
#
# A file of its own, as it takes well under a second and
# render-dashboard-ops.test.sh, which tests the script itself, about ten: the
# ship gate runs it for a push that changes a ledger (BY_READS in
# scripts/run_tests.py).
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
fixtures="$repo_root/scripts/fixtures/render-dashboard-ops"
ledger="$repo_root/docs/render-artifacts/dashboard-operations.md"
routes="$repo_root/docs/render-artifacts/dashboard-routes.md"

tmp="${TMPDIR:-/tmp}"
sandbox="$(mktemp -d "${tmp%/}/bex-dashboard-ledgers-test.XXXXXX")"
trap 'rm -rf "$sandbox"' EXIT

mkdir -p "$sandbox/assets"
cp "$fixtures/index.html" "$sandbox/index.html"
cp "$fixtures/assets/hooks-HooK5x9Q.js" "$fixtures/assets/featureflags-F1agsAbC.js" "$fixtures/assets/frontendFlag-Fr0ntF1g.js" \
  "$sandbox/assets/"
# The URL table's patterns, each a builder of the urls chunk, and the first one
# also a route.
awk '/^\| Render URL \| bex \| Disposition \| Pointer \|$/ { table = 1; next } !/^\|/ { table = 0 }
  table && /^\| `\// { split($0, cell, "|"); gsub(/[` ]/, "", cell[2]); print cell[2] }' "$routes" >"$sandbox/urls.txt"
{
  awk '{ printf "%su%d=`%s`", (NR > 1 ? "," : "var "), NR, $0 } END { print ";" }' "$sandbox/urls.txt"
  awk '{ printf "%su%d", (NR > 1 ? "," : "export{"), NR } END { print "};" }' "$sandbox/urls.txt"
} >"$sandbox/assets/urls-Ur1s_bCd.js"
{
  echo 'import{n as Qe,y as V}from"./hooks-HooK5x9Q.js";import{t as Mx}from"./featureflags-F1agsAbC.js";import{o as So}from"./frontendFlag-Fr0ntF1g.js";import{u1 as Ux}from"./urls-Ur1s_bCd.js";'
  echo "var Rt0={app:Ux,routes:[{path:\`$(head -1 "$sandbox/urls.txt")\`,Component:Ux}]};"
  # Each row by the table its header names: an operation selecting a field, a
  # flag read through both flag chunks' hooks, a fragment with its row's
  # selection, and an enum with its row's values.
  awk -F'|' '!/^\|/ { table = ""; next } /^\|[ :|-]+\|$/ { next }
    { key = $2; gsub(/[` ]/, "", key) }
    key ~ /^(Operation|Flag|Fragment|Enum)$/ { table = key; next }
    table == "Operation" { kind = $3; gsub(/ /, "", kind); printf "new Qe(V`\n  %s %s {\n    x\n  }\n`);\n", kind, key }
    table == "Flag" { printf "Mx(`%s`,e);So(`%s`);\n", key, key }
    table == "Fragment" { selection = $3; gsub(/^ *`|` *$/, "", selection); printf "V`\n  fragment %s on Mirrored %s\n`;\n", key, selection }
    table == "Enum" {
      count = split($3, values, /[` ]+/); printf "var e%d=function(e){return ", NR
      for (i = 1; i <= count; i++) if (values[i] != "") printf "e.v%d=`%s`,", i, values[i]
      print "e}({});"
    }' "$ledger"
} >"$sandbox/assets/index-Ent1y-_A.js"

want="every operation, flag and URL has a row, and the $(grep -c '^| `[A-Za-z_][A-Za-z0-9_]*` | `{' "$ledger") fragments and"
if ! output="$(RENDER_DASHBOARD_URL="file://$sandbox/index.html" RENDER_DASHBOARD_OPS_LEDGER="$ledger" \
  RENDER_DASHBOARD_ROUTES_LEDGER="$routes" "$repo_root/scripts/render-dashboard-ops.sh" check 2>&1)" ||
  ! grep -qF -- "$want" <<<"$output"; then
  echo "FAIL: the committed ledgers are not well formed, or do not read back as '$want …'" >&2
  echo "$output" | head -8 >&2
  exit 1
fi
echo "ok: the committed ledgers are well formed"
