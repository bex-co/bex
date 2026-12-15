#!/usr/bin/env bash
# Unit tests for adr018-owners.py. Offline: a synthetic repository holds a .pm
# board and ADR018 section files. An `**Unsigned divergence:**` paragraph must
# name an open or blocked item or a DO_NOT_DO.md / #AUTH- anchor before the next
# bold lead-in; every other spelling of an open divergence fails wherever it
# stands, while a past one ("had no sign-off") passes; a ◐ or ✖ row needs a live
# owner, an anchor or a dated sign-off. Each failure names the file, the line
# and the reason, and a change under .pm/ alone that closes a paragraph's last
# owner fails that paragraph. references.yml runs the script itself on the
# committed section files.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="$repo_root/scripts/adr018-owners.py"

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
sandbox="$(mktemp -d "${tmp%/}/bex-adr018-owners-test.XXXXXX")"
trap 'rm -rf "$sandbox"' EXIT

mkdir -p "$sandbox/.pm/w1/m10" "$sandbox/.pm/w1/blocked/m11" "$sandbox/.pm/w1/done/m12" \
  "$sandbox/.pm/w1/done" "$sandbox/docs/ADR018"
for path in .pm/w1/m10/README.md .pm/w1/blocked/m11/README.md .pm/w1/done/m12/README.md \
  .pm/w1/020.md .pm/w1/done/022.md; do
  echo "x" >"$sandbox/$path"
done

cat >"$sandbox/docs/ADR018/markers.md" <<'EOF'
# Markers

| Render capability | REST | GraphQL | MCP | UI | Evidence / divergence |
| --- | --- | --- | --- | --- | --- |
| Open owner | ✅ | ✅ | ✅ | ✅ | **Unsigned divergence:** [w1/m10](../../.pm/w1/m10/README.md) builds it. |
| Blocked owner | ✅ | ✅ | ✅ | ✅ | **Unsigned divergence:** w1/m11 asks the user. |
| Done owner | ✅ | ✅ | ✅ | ✅ | **Unsigned divergence:** w1/m12 owned it. |
| No owner | ✅ | ✅ | ✅ | ✅ | **Unsigned divergence:** nobody owns this. |
| DO_NOT_DO anchor | ✅ | ✅ | ✅ | ✅ | **Unsigned divergence:** [`.pm/DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md) declines building it. |
| AUTH anchor | ✅ | ✅ | ✅ | ✅ | **Unsigned divergence:** `#AUTH-UPSTREAM` forbids building it. |
| Owner after the paragraph | ✅ | ✅ | ✅ | ✅ | **Unsigned divergence:** bex differs. **Owner:** w1/m10. |
| Bold word inside | ✅ | ✅ | ✅ | ✅ | **Unsigned divergence:** the menu also holds **Edit**, which w1/020 removes. |
| Two markers | ✅ | ✅ | ✅ | ✅ | **Unsigned divergence:** w1/m10 builds it. **Unsigned divergence:** w1/022 did. |
EOF

cat >"$sandbox/docs/ADR018/phrases.md" <<'EOF'
# Phrases

**Open, not signed off:** bex differs.
**Differences that stay, none signed off:** bex differs.
A divergence awaiting the user's sign-off (w1/m10).
Status: ⚠️ divergence, **awaiting user sign-off**.
**Pending sign-off:** the user has not approved it (w1/m10).
**Different, unsigned:** bex differs (w1/m10).
Partial until the user decides (w1/m10).
**bex's own choice, a recommendation without the user's sign-off:** bex differs (w1/m10).
Replacing the `—` row w5/m146 added, which had no sign-off.
The 38/38 matrix of signing, unsigned-deny and tamper-deny cases.
**Unsigned divergence:** w1/m10 owns it, though it is not signed off.
EOF

cat >"$sandbox/docs/ADR018/rows.md" <<'EOF'
# Rows

| Render capability | REST | GraphQL | MCP | UI | Evidence / divergence |
| --- | --- | --- | --- | --- | --- |
| Partial with an owner | ◐ | ◐ | ◐ | ◐ | the rest is [w1/m11](../../.pm/w1/blocked/m11/README.md)'s |
| Partial with an anchor | ◐ | ◐ | ◐ | ◐ | declined in `.pm/DO_NOT_DO.md` |
| Partial signed off | ◐ | ◐ | ◐ | ◐ | **Signed-off divergence (user decision 2026-10-20, w1/m12).** |
| Partial with a done owner | ◐ | ◐ | ◐ | ✅ | shipped by w1/m12 |
| Missing with nobody | ✖ | ✖ | ✖ | ✖ | Render has it |
| Not a sign-off | ◐ | ◐ | ◐ | ◐ | an open gap, not a signed-off divergence (2026-11-08) |
| Parity | ✅ | ✅ | ✅ | ✅ | nothing to own |
| A mark in the evidence only | ✅ | ✅ | ✅ | ✅ | an older ◐ does not count |

| Omitted operation | Status | Reason |
| --- | --- | --- |
| Streams | ◐ divergence, **signed off 2026-12-06** | Signed off by the user on 2026-12-06 |
| Cap | ◐ divergence | bex's own cap |
EOF

cat >"$sandbox/docs/ADR018/clean.md" <<'EOF'
# Clean

| Render capability | REST | GraphQL | MCP | UI | Evidence / divergence |
| --- | --- | --- | --- | --- | --- |
| Ports | ◐ | ◐ | ◐ | ◐ | **Unsigned divergence:** [w1/020](../../.pm/w1/020.md) builds it. Before 2026-11-01 the cap had no sign-off. |
EOF

run() { python3 -B "$script" --root "$sandbox" "$@"; }
markers=docs/ADR018/markers.md

check "a marker with a done owner fails naming the file, line and owner's state" 1 \
  "$markers:7: **Unsigned divergence:** names no open or blocked owner and no DO_NOT_DO.md / #AUTH- anchor (owners: w1/m12 done)" run "$markers"
check "a marker with no owner fails" 1 "$markers:8: **Unsigned divergence:** names no open or blocked owner" run "$markers"
check "an owner after the next bold lead-in is not the paragraph's" 1 \
  "$markers:11: **Unsigned divergence:** names no open or blocked owner" run "$markers"
check "the second marker on a line is judged on its own" 1 "$markers:13: **Unsigned divergence:** names no open or blocked owner and no DO_NOT_DO.md / #AUTH- anchor (owners: w1/022 done)" run "$markers"
check "the failure is a GitHub annotation on the line" 1 "::error file=$markers,line=7::" run "$markers"
check "the count names the problems" 1 "4 problem(s) in 1 ADR018 section files" run "$markers"
refute "a marker with an open owner passes" "$markers:5:" run "$markers"
refute "a marker with a blocked owner passes" "$markers:6:" run "$markers"
refute "a marker with a DO_NOT_DO.md anchor passes" "$markers:9:" run "$markers"
refute "a marker with an #AUTH- anchor passes" "$markers:10:" run "$markers"
refute "a bold word inside a paragraph does not end it" "$markers:12:" run "$markers"

phrases=docs/ADR018/phrases.md
check "'not signed off' outside a marker fails" 1 "$phrases:3: 'not signed off' outside an **Unsigned divergence:** marker" run "$phrases"
check "'none signed off' fails" 1 "$phrases:4: 'none signed off' outside" run "$phrases"
check "'awaiting the user's sign-off' fails" 1 "$phrases:5: \"awaiting the user's sign-off\" outside" run "$phrases"
check "'awaiting user sign-off' in a status cell fails" 1 "$phrases:6: 'awaiting user sign-off' outside" run "$phrases"
check "'Pending sign-off' fails" 1 "$phrases:7: 'Pending sign-off' outside" run "$phrases"
check "'unsigned' fails" 1 "$phrases:8: 'unsigned' outside" run "$phrases"
check "'until the user decides' fails" 1 "$phrases:9: 'until the user decides' outside" run "$phrases"
check "'without the user's sign-off' fails" 1 "$phrases:10: \"without the user's sign-off\" outside" run "$phrases"
check "a phrase inside a marker's own paragraph still fails" 1 "$phrases:13: 'not signed off' outside" run "$phrases"
refute "a past mention passes" "$phrases:11:" run "$phrases"
refute "an image-signing case named unsigned-deny passes" "$phrases:12:" run "$phrases"

rows=docs/ADR018/rows.md
check "a ◐ row whose only owner is done fails naming the row and its owner" 1 \
  "$rows:8: row 'Partial with a done owner' (◐) names no open or blocked owner, no DO_NOT_DO.md / #AUTH- anchor and no dated sign-off (owners: w1/m12 done)" run "$rows"
check "a ✖ row with nobody fails" 1 "$rows:9: row 'Missing with nobody' (✖)" run "$rows"
check "'not a signed-off divergence' is no sign-off" 1 "$rows:10: row 'Not a sign-off' (◐)" run "$rows"
check "a ◐ status cell with nobody fails" 1 "$rows:17: row 'Cap' (◐)" run "$rows"
refute "a ◐ row with a blocked owner passes" "$rows:5:" run "$rows"
refute "a ◐ row with a DO_NOT_DO.md anchor passes" "$rows:6:" run "$rows"
refute "a ◐ row with a dated sign-off passes" "$rows:7:" run "$rows"
refute "a parity row is not judged" "$rows:11:" run "$rows"
refute "a mark in the evidence column is not judged" "$rows:12:" run "$rows"
refute "a ◐ status signed off with a date passes" "$rows:16:" run "$rows"

check "a clean file passes" 0 "every unsigned divergence and every ◐/✖ row in 1 section files names a live owner" \
  run docs/ADR018/clean.md
check "with no files named, every section file is read" 1 "problem(s) in 4 ADR018 section files" run
check "an unknown option is a usage error" 2 "adr018-owners.py" run --strict

# Closing a paragraph's last owner under .pm/ alone fails it, unchanged.
mv "$sandbox/.pm/w1/020.md" "$sandbox/.pm/w1/done/020.md"
check "a .pm-only close of a marker's last owner fails that marker" 1 \
  "docs/ADR018/clean.md:5: **Unsigned divergence:** names no open or blocked owner and no DO_NOT_DO.md / #AUTH- anchor (owners: w1/020 done)" \
  run docs/ADR018/clean.md

if ((failures)); then
  echo "$failures check(s) failed" >&2
  exit 1
fi
echo "adr018-owners: all checks passed"
