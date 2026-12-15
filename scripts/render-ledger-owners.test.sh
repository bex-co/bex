#!/usr/bin/env bash
# Unit tests for render-ledger-owners.py. Offline: a synthetic
# repository holds a .pm board, one ADR018 section file and ledgers shaped like
# the three under docs/render-artifacts/ (a docs page table, a changelog table
# and a dashboard operation table). A gap whose owner is done, a gap with no
# owner and a partial whose only ADR018 row is at parity must fail naming the
# ledger, the row and each pointer's state; a partial on an ADR018 divergence or
# a blocked owner and a clean table must pass; and a change under .pm/ alone
# that closes a row's last owner must fail naming that row. references.yml runs
# the script itself on the committed ledgers.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="$repo_root/scripts/render-ledger-owners.py"

failures=0
check() { # check <name> <expected exit> <expected text> <command...>
  local name="$1" expected_exit="$2" expected_text="$3" actual_exit=0 output
  shift 3
  output="$("$@" 2>&1)" || actual_exit=$?
  if [[ "$actual_exit" != "$expected_exit" ]]; then
    echo "FAIL: $name — exit $actual_exit, want $expected_exit" >&2
    echo "$output" | head -12 >&2
    failures=$((failures + 1))
    return
  fi
  if [[ -n "$expected_text" ]] && ! grep -qF -- "$expected_text" <<<"$output"; then
    echo "FAIL: $name — output missing '$expected_text'" >&2
    echo "$output" | head -12 >&2
    failures=$((failures + 1))
    return
  fi
  echo "ok: $name"
}
refute() { # refute <name> <unexpected text> <command...>
  local name="$1" unexpected="$2" output
  shift 2
  output="$("$@" 2>&1)" || true
  if grep -qF -- "$unexpected" <<<"$output"; then
    echo "FAIL: $name — output names '$unexpected'" >&2
    failures=$((failures + 1))
    return
  fi
  echo "ok: $name"
}

tmp="${TMPDIR:-/tmp}"
sandbox="$(mktemp -d "${tmp%/}/bex-render-ledger-owners-test.XXXXXX")"
trap 'rm -rf "$sandbox"' EXIT

mkdir -p "$sandbox/.pm/w1/m10" "$sandbox/.pm/w1/blocked/m11" "$sandbox/.pm/w1/done/m12" \
  "$sandbox/.pm/w1/done" "$sandbox/docs/ADR018" "$sandbox/ledgers"
for path in .pm/w1/m10/README.md .pm/w1/blocked/m11/README.md .pm/w1/done/m12/README.md \
  .pm/w1/020.md .pm/w1/done/022.md; do
  echo "x" >"$sandbox/$path"
done
cat >"$sandbox/docs/ADR018/services-lifecycle.md" <<'EOF'
# Services & lifecycle

| Render capability | REST | GraphQL | MCP | UI | Evidence / divergence |
| --- | --- | --- | --- | --- | --- |
| Open ports | ◐ | ◐ | ◐ | ◐ | bex reports fewer ports |
| Create service | ✅ | ✅ | ✅ | ✅ | parity |
EOF

cat >"$sandbox/ledgers/pages.md" <<'EOF'
# Pages

| Page | Disposition | Pointer | Hash |
| --- | --- | --- | --- |
| [`alpha`](https://render.com/docs/alpha) | gap | owned by `w1/m12` | `000000000001` |
| [`beta`](https://render.com/docs/beta) | gap | someone should build it | `000000000002` |
| [`gamma`](https://render.com/docs/gamma) | partial | ports diverge as ADR018 § Services & lifecycle: Open ports records | `000000000003` |
| [`delta`](https://render.com/docs/delta) | partial | the rest is parked on [w1/m11](../.pm/w1/blocked/m11/README.md) | `000000000004` |
| [`epsilon`](https://render.com/docs/epsilon) | partial | ADR018 § Services & lifecycle: Create service; the rest was w1/022 | `000000000005` |
| [`zeta`](https://render.com/docs/zeta) | matched | shipped by `w1/m12` | `000000000006` |
EOF

cat >"$sandbox/ledgers/changelog.md" <<'EOF'
# Changelog

| Date | Entry | Disposition | Pointer |
| --- | --- | --- | --- |
| 2024-06-04 | [Admin apps](https://render.com/changelog/admin-apps) | partial | the rest was `w1/m12` |
| 2024-06-03 | [Open thing](https://render.com/changelog/open-thing) | gap | `w1/020` |
EOF

cat >"$sandbox/ledgers/operations.md" <<'EOF'
# Operations

| Flag | Called from | Disposition | Pointer |
| --- | --- | --- | --- |
| `some-flag` | `index` | flagged | gates nothing bex lacks |

| Operation | Kind | Disposition | Pointer |
| --- | --- | --- | --- |
| `openThing` | query | gap | `w1/m10` |
| `parkedThing` | mutation | partial | [w1/m11](../.pm/w1/blocked/m11/README.md) owns the rest |
EOF

cat >"$sandbox/ledgers/clean.md" <<'EOF'
| Page | Disposition | Pointer | Hash |
| --- | --- | --- | --- |
| [`gamma`](https://render.com/docs/gamma) | partial | ADR018 § Services & lifecycle: Open ports | `000000000003` |
| [`delta`](https://render.com/docs/delta) | gap | `w1/020` | `000000000004` |

| Prose table | Without | A disposition column |
| --- | --- | --- |
| gap | w1/m12 | ignored |
EOF

run() { python3 -B "$script" --root "$sandbox" "$@"; }

check "a gap whose owner is done fails naming the ledger, row and state" 1 \
  "ledgers/pages.md:5: \`alpha\` (gap): owners: w1/m12 done" run ledgers/pages.md
check "a gap with no owner fails" 1 \
  "ledgers/pages.md:6: \`beta\` (gap): owners: no board item" run ledgers/pages.md
check "a partial on a parity-only ADR018 row fails naming the row and owner" 1 \
  "ledgers/pages.md:9: \`epsilon\` (partial): owners: w1/022 done; 'ADR018 § Services & lifecycle: Create service" run ledgers/pages.md
check "the failure is a GitHub annotation on the row" 1 \
  "::error file=ledgers/pages.md,line=5::" run ledgers/pages.md
check "the count names the rows judged" 1 "3 of 5 gap/partial rows name no live owner" run ledgers/pages.md
refute "a partial on an ADR018 divergence passes" "\`gamma\`" run ledgers/pages.md
refute "a partial with a blocked owner passes" "\`delta\`" run ledgers/pages.md
refute "a matched row is not judged" "\`zeta\`" run ledgers/pages.md
check "a changelog row is named by its date and entry" 1 \
  "ledgers/changelog.md:5: 2024-06-04 Admin apps (partial): owners: w1/m12 done" run ledgers/changelog.md
check "operation tables with open and blocked owners pass" 0 \
  "all 2 gap/partial rows in 1 ledgers name live owners" run ledgers/operations.md
check "a clean table passes and a table with no Disposition column is not read" 0 \
  "all 2 gap/partial rows in 1 ledgers name live owners" run ledgers/clean.md
check "an unknown option is a usage error" 2 "render-ledger-owners.py" run --strict

# Closing a row's last owner under .pm/ alone fails that row, unchanged.
mkdir -p "$sandbox/.pm/w1/done"
mv "$sandbox/.pm/w1/020.md" "$sandbox/.pm/w1/done/020.md"
check "a .pm-only close of a row's last owner fails that row" 1 \
  "ledgers/clean.md:4: \`delta\` (gap): owners: w1/020 done" run ledgers/clean.md

if ((failures)); then
  echo "$failures check(s) failed" >&2
  exit 1
fi
echo "render-ledger-owners: all checks passed"
