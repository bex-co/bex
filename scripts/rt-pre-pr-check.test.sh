#!/usr/bin/env bash
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/rt-pre-pr-check.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# A fake GitHub, run as gh or as curl. It answers the REST reads of any
# repository from $FAKE_PRS, and refuses everything else as a bex session's gh
# refuses a search. A row of $FAKE_PRS is a bex-co[bot] PR closed unmerged
# today, except for what it says. $FAKE_GITHUB_LOG gets the arguments.
cat >"$tmp/github" <<'PY'
#!/usr/bin/env python3
import datetime, json, os, re, sys

print(*sys.argv[1:], file=open(os.environ.get("FAKE_GITHUB_LOG", os.devnull), "a"))
read = re.search(r"(?:^|api\.github\.com/)repos/[^/]+/[^/]+/([^?]+)\?per_page=100&page=(\d+)(.*)$", sys.argv[-1])
if not read:
    sys.exit("HTTP 403: bex: gh in this session reads only its own repository")
path, page, query = read[1], int(read[2]), read[3]
rows = json.load(open(os.environ["FAKE_PRS"]))
if path == "pulls":
    answer = []
    for row in rows:
        day = datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(days=row.get("days", 0))
        at = day.strftime("%Y-%m-%dT%H:%M:%SZ")
        if "state=" + row.get("state", "closed") + "&" in query:
            answer.append({"number": row["number"], "title": row["title"], "head": {"ref": row["head"]},
                           "user": {"login": row.get("login", "bex-co[bot]")}, "updated_at": at,
                           "closed_at": at, "merged_at": at if row.get("merged") else None})
elif path.startswith("pulls/"):
    answer = [{"filename": f} for row in rows if path == "pulls/%d/files" % row["number"] for f in row["files"]]
else:
    number = path.split("/")[1]
    answer = [{"body": "An earlier comment."},
              {"body": "Closing: guards an input no caller can send (fake reason for %s).\x1b[2J $(touch pwned) `touch pwned`" % number}]
print(json.dumps(answer[(page - 1) * 100:page * 100]))
PY
printf '#!/usr/bin/env bash\necho "HTTP 502: fake outage" >&2\nexit 1\n' >"$tmp/down"
chmod +x "$tmp/github" "$tmp/down"
printf '[]\n' >"$tmp/no-prs.json"
unset GH_REPO
export RT_GH="$tmp/github" RT_CURL="$tmp/down" FAKE_PRS="$tmp/no-prs.json"

init_repo() {
  local dir="$1"
  mkdir -p "$dir/scripts" "$dir/.claude/skills/rt-fix-logic-bugs" "$dir/lego/types"
  cp "$script" "$dir/scripts/rt-pre-pr-check.sh"
  git -C "$dir" init -q -b main
  git -C "$dir" config user.email test@example.com
  git -C "$dir" config user.name test
  printf 'module example.com/types\n\ngo 1.24\n' >"$dir/lego/types/go.mod"
  printf 'package types\n\nconst X = 1\n' >"$dir/lego/types/x.go"
  git -C "$dir" add .
  git -C "$dir" commit -q -m "base"
  git -C "$dir" checkout -q -b feature
}

assert_rc() {
  local name="$1" want="$2" dir="$3" needle="${4:-}"
  shift 4 || shift $#
  local out rc=0
  out="$(cd "$dir" && bash scripts/rt-pre-pr-check.sh "$@" main 2>&1)" || rc=$?
  if [ "$rc" -ne "$want" ]; then
    echo "FAIL [$name]: got rc=$rc want rc=$want; output: $out" >&2
    exit 1
  fi
  if [ -n "$needle" ] && [[ "$out" != *"$needle"* ]]; then
    echo "FAIL [$name]: output missing '$needle': $out" >&2
    exit 1
  fi
  echo "PASS [$name]"
}

# 1. Empty diff is rejected (nothing to ship).
d1="$tmp/empty"
init_repo "$d1"
assert_rc "empty diff rejected" 1 "$d1" "no changed files"

# 2. Any retired routine ledger.md addition/edit is rejected (alone or alongside code).
d2="$tmp/retired-ledger"
init_repo "$d2"
printf 'package types\n\nconst X = 2\n' >"$d2/lego/types/x.go"
printf -- '- 2026-11-22 foo — deferred\n' >"$d2/.claude/skills/rt-fix-logic-bugs/ledger.md"
git -C "$d2" add .
git -C "$d2" commit -q -m "fix(types): update X with retired ledger"
assert_rc "retired ledger.md rejected" 1 "$d2" "ledger.md"

# 3. Unformatted Go file is rejected.
d3="$tmp/bad-gofmt"
init_repo "$d3"
printf 'package types\n\nconst   X =   2\n' >"$d3/lego/types/x.go"
assert_rc "unformatted go rejected" 1 "$d3" "gofmt needed"

# 4. Formatted Go file passes.
d4="$tmp/good-go"
init_repo "$d4"
printf 'package types\n\nconst X = 2\n' >"$d4/lego/types/x.go"
git -C "$d4" commit -q -am "fix(types): update X"
assert_rc "formatted go passes" 0 "$d4" "rt-pre-pr-check: OK"

# 5. Any newly added Go module is discovered automatically via its go.mod.
d5="$tmp/new-module"
init_repo "$d5"
mkdir -p "$d5/lego/newmod/sub" "$d5/bin"
printf 'module example.com/newmod\n\ngo 1.24\n' >"$d5/lego/newmod/go.mod"
printf 'package sub\n\nconst Y = 1\n' >"$d5/lego/newmod/sub/y.go"
cat >"$d5/bin/fake-lint" <<'LINT'
#!/usr/bin/env bash
printf '%s %s\n' "$PWD" "$*" >"$FAKE_LINT_LOG"
LINT
chmod +x "$d5/bin/fake-lint"
lint_log="$d5/lint.log"
(cd "$d5" && FAKE_LINT_LOG="$lint_log" BEX_GOLANGCI_LINT="$d5/bin/fake-lint" bash scripts/rt-pre-pr-check.sh main >/dev/null)
if ! grep -q "lego/newmod run ./sub" "$lint_log"; then
  echo "FAIL [dynamic Go module discovery]: unexpected lint invocation: $(cat "$lint_log")" >&2
  exit 1
fi
echo "PASS [dynamic Go module discovery]"

# 6. Example and testdata fixtures do not trigger production Go linters.
d6="$tmp/skip-fixtures"
init_repo "$d6"
mkdir -p "$d6/examples/demo" "$d6/lego/types/testdata/fix" "$d6/bin"
printf 'module example.com/demo\n\ngo 1.24\n' >"$d6/examples/demo/go.mod"
printf 'package demo\n\nconst   Bad =   1\n' >"$d6/examples/demo/main.go"
printf 'package fix\n\nconst   Bad =   1\n' >"$d6/lego/types/testdata/fix/bad.go"
cat >"$d6/bin/fail-lint" <<'LINT'
#!/usr/bin/env bash
echo "should not run on examples/testdata" >&2
exit 1
LINT
chmod +x "$d6/bin/fail-lint"
(cd "$d6" && BEX_GOLANGCI_LINT="$d6/bin/fail-lint" bash scripts/rt-pre-pr-check.sh main >/dev/null)
echo "PASS [examples and testdata skipped by linter]"

# 7. Mangled 'Bearer [REDACTED]' in added production source lines is rejected.
d7="$tmp/redacted-prod"
init_repo "$d7"
printf 'package types\n\n// A snapshot is never a Bearer [REDACTED]\nconst X = 2\n' >"$d7/lego/types/x.go"
assert_rc "Bearer [REDACTED] in prod source rejected" 1 "$d7" "Bearer [REDACTED]"

# 8. Test files legitimately asserting 'Bearer [REDACTED]' are allowed.
d8="$tmp/redacted-test"
init_repo "$d8"
printf 'package types\n\nconst want = "Bearer [REDACTED]"\n' >"$d8/lego/types/x_test.go"
assert_rc "Bearer [REDACTED] in test source allowed" 0 "$d8" "rt-pre-pr-check: OK" --allow-test-only

# 9. A diff that changes only tests is padding: rejected unless the routine's job
#    is the tests themselves and it passes --allow-test-only.
d9="$tmp/test-only"
init_repo "$d9"
mkdir -p "$(dirname "$d9/lego/types/x_test.go")"
printf 'package types\n\nfunc helper() {}\n' >"$d9/lego/types/x_test.go"
git -C "$d9" add .
git -C "$d9" commit -q -m "test: pin an invariant"
assert_rc "test-only diff rejected" 1 "$d9" "changes only tests"
assert_rc "test-only diff allowed with --allow-test-only" 0 "$d9" "rt-pre-pr-check: OK" --allow-test-only

# 10. A closed, unmerged bex-agent PR from the past 14 days that touched the same
#     files fails the gate and prints its closing reason. Merged PRs and closed
#     PRs from non-agent branches never count.
# pr_repo <dir> <rows> <message>: a branch that changes x.go, and the PRs GitHub has.
pr_repo() {
  local dir="$1" rows="$2" message="$3"
  init_repo "$dir"
  git -C "$dir" remote add origin https://github.com/example/repo.git
  printf 'package types\n\nconst X = 3\n' >"$dir/lego/types/x.go"
  git -C "$dir" commit -q -am "$message"
  export FAKE_PRS="$dir.json"
  printf '%s\n' "$rows" >"$FAKE_PRS"
}

rejected='[
  {"number": 41, "title": "fix: refuse X", "head": "bex-agent/ags-old", "files": ["lego/types/x.go"]},
  {"number": 42, "title": "fix: merged", "head": "bex-agent/ags-merged", "merged": true, "files": ["lego/types/x.go"]},
  {"number": 43, "title": "human PR", "head": "feature/human", "login": "someone", "files": ["lego/types/x.go"]},
  {"number": 44, "title": "fix: long ago", "head": "bex-agent/ags-ancient", "days": 16, "files": ["lego/types/x.go"]}
]'
d10="$tmp/rejected"
pr_repo "$d10" "$rejected" "fix: refuse X again"
git -C "$d10" branch -q -m bex-agent/ags-old # a run's own closed PR counts too
assert_rc "rejected PR overlap fails with its closing reason" 1 "$d10" "fake reason for 41"
assert_rc "a closing comment is printed, never run" 1 "$d10" "for 41).[2J "
if [ -e "$d10/pwned" ]; then
  echo "FAIL [a closing comment is printed, never run]: it ran" >&2
  exit 1
fi

# 11. A commit trailer answering the rejected PR passes (and #42 to #44 never
#     fire).
d11="$tmp/rejected-answered"
pr_repo "$d11" "$rejected" "fix: refuse X where #41 could not reach

Addresses-closed: #41"
assert_rc "answered rejected PR passes" 0 "$d11" "rt-pre-pr-check: OK"

# 12. An open bex-agent PR that changes the same production file fails the gate.
#     The run's own PR (same branch) never counts, and an Overlaps-open trailer
#     answers it.
open50='[{"number": 50, "state": "open", "title": "fix: refuse X", "head": "bex-agent/ags-open", "files": ["lego/types/x.go"]}]'
d12="$tmp/open-overlap"
pr_repo "$d12" "$open50" "fix: refuse X another way"
assert_rc "open PR overlap fails" 1 "$d12" "#50 fix: refuse X"

d13="$tmp/open-own-branch"
pr_repo "$d13" '[{"number": 51, "state": "open", "title": "fix: this run", "head": "bex-agent/ags-own", "files": ["lego/types/x.go"]}, {"number": 52, "state": "open", "title": "human PR", "head": "feature/human", "login": "someone", "files": ["lego/types/x.go"]}]' "fix: refuse X"
git -C "$d13" branch -q -m bex-agent/ags-own
assert_rc "own branch and non-agent open PRs never count" 0 "$d13" "rt-pre-pr-check: OK"

d14="$tmp/open-answered"
pr_repo "$d14" "$open50" "fix: a different invariant in X

Overlaps-open: #50"
assert_rc "answered open overlap passes" 0 "$d14" "rt-pre-pr-check: OK"

# 13. Tests, fixtures and locale catalogs shared with an open PR don't count.
d15="$tmp/open-shared-catalogs"
pr_repo "$d15" '[{"number": 53, "state": "open", "title": "fix: copy", "head": "bex-agent/ags-copy", "files": ["lego/types/x_test.go", "dashboard/src/features/a/locales/en.ts"]}]' "fix: refuse X with copy"
mkdir -p "$d15/dashboard/src/features/a/locales"
printf 'package types\n\nfunc helper() {}\n' >"$d15/lego/types/x_test.go"
printf 'export const en = {};\n' >"$d15/dashboard/src/features/a/locales/en.ts"
git -C "$d15" add .
git -C "$d15" commit -q -m "fix: the copy of X"
assert_rc "shared tests and locale catalogs don't overlap" 0 "$d15" "rt-pre-pr-check: OK"

# 13a. In a bex cloud session origin is the platform's Git proxy: GH_REPO names
#      the repository there, and without it the gate reads its own.
d15a="$tmp/session"
pr_repo "$d15a" "$rejected" "fix: refuse X again"
git -C "$d15a" remote set-url origin http://git-proxy.example:8082/git/bmFtZXNwYWNl/c2Vzc2lvbg
GH_REPO=example/repo assert_rc "rejected PR found behind a Git proxy" 1 "$d15a" "fake reason for 41"
FAKE_PRS="$tmp/no-prs.json" assert_rc "no GH_REPO reads this repository" 0 "$d15a" "rejected bex-agent PRs of bex-co/bex,"

# 13b. Every rejection of the window counts, not the first page of closed PRs.
d15b="$tmp/second-page"
pr_repo "$d15b" "$(python3 -c '
import json
print(json.dumps([{"number": n, "title": "fix: merged", "head": "bex-agent/ags-%d" % n, "merged": True, "files": []} for n in range(200, 330)]
                 + [{"number": 41, "title": "fix: refuse X", "head": "bex-agent/ags-old", "days": 13, "files": ["lego/types/x.go"]}]))')" "fix: refuse X again"
assert_rc "rejected PR on the second page found" 1 "$d15b" "fake reason for 41"

# 13c. gh that fails or is missing falls back to the public API, without a
#      credential. When that fails too, the checks did not run: never a pass.
fallback_log="$tmp/fallback.log"
for case in "failing:$tmp/down" "missing:$tmp/no-such-gh"; do
  export RT_GH="${case#*:}"
  export RT_CURL="$tmp/github" FAKE_PRS="$d10.json" FAKE_GITHUB_LOG="$fallback_log"
  assert_rc "gh ${case%%:*}: the public API finds the rejected PR" 1 "$d10" "fake reason for 41"
  FAKE_PRS="$d12.json" assert_rc "gh ${case%%:*}: the public API finds the open PR" 1 "$d12" "#50 fix: refuse X"
  assert_rc "gh ${case%%:*}: an answered PR passes" 0 "$d11" "read through the public API"
  export RT_CURL="$tmp/down"
  assert_rc "gh ${case%%:*} and no public API: not a pass" 1 "$d11" "This is not a pass"
done
if ! grep -q ' https://api.github.com/repos/' "$fallback_log" \
  || grep -iE 'authorization|token|--user|-H' "$fallback_log"; then
  echo "FAIL [the public API is read without a credential]" >&2
  exit 1
fi
echo "PASS [the public API is read without a credential]"
unset FAKE_GITHUB_LOG
export RT_GH="$tmp/github" FAKE_PRS="$tmp/no-prs.json"

# 13d. A base that does not resolve has no commits to check.
rc=0
out="$(cd "$d11" && bash scripts/rt-pre-pr-check.sh origin/gone 2>&1)" || rc=$?
if [ "$rc" -ne 2 ] || [[ "$out" != *"no such base origin/gone"* ]]; then
  echo "FAIL [unknown base refused]: rc=$rc; $out" >&2
  exit 1
fi
echo "PASS [unknown base refused]"

# 14. A merge of the base into the branch is refused: rebase instead.
d16="$tmp/merge-commit"
init_repo "$d16"
printf 'package types\n\nconst X = 2\n' >"$d16/lego/types/x.go"
git -C "$d16" commit -q -am "fix: update X"
git -C "$d16" checkout -q main
printf 'package types\n\nconst Y = 1\n' >"$d16/lego/types/y.go"
git -C "$d16" add .
git -C "$d16" commit -q -m "main moves"
git -C "$d16" checkout -q feature
git -C "$d16" merge -q --no-edit main
assert_rc "merge commit in range rejected" 1 "$d16" "merge commits in main..HEAD"

# 15. A branch cut from an older base is refused until it is rebased.
d17="$tmp/stale-base"
init_repo "$d17"
printf 'package types\n\nconst X = 2\n' >"$d17/lego/types/x.go"
git -C "$d17" commit -q -am "fix: update X"
git -C "$d17" checkout -q main
printf 'package types\n\nconst Y = 1\n' >"$d17/lego/types/y.go"
git -C "$d17" add .
git -C "$d17" commit -q -m "main moves"
git -C "$d17" checkout -q feature
assert_rc "stale base rejected" 1 "$d17" "not based on the current main"
git -C "$d17" rebase -q main
assert_rc "rebased branch passes" 0 "$d17" "rt-pre-pr-check: OK"

# 16. A chain is the landed bex-co[bot] fixes whose summaries name each other.
#     An aside in a later section, a sentence about overlap, a refactor and
#     another author's commit join nothing.
land() {
  local dir="$1" author="$2" subject="$3" body="$4"
  git -C "$dir" -c user.name="$author" commit -q --allow-empty -m "$subject" -m "$body"
}

# chain_repo <dir>: main holds the chain #101 #102 #103, the pair #201 #202 and
# fixes of other kinds; feature starts from it.
chain_repo() {
  local dir="$1" bot='bex-co[bot]'
  init_repo "$dir"
  git -C "$dir" checkout -q main
  printf 'package types\n\nfunc listed() {}\n' >"$dir/lego/types/old_test.go"
  git -C "$dir" add .
  land "$dir" "$bot" "fix(types): the first text is storable (#101)" $'## Summary\n\nThe first of its kind.'
  land "$dir" "$bot" "fix(types): the second text is storable (#102)" $'## Summary\n\nAs #101 did for the first.'
  land "$dir" "$bot" "fix(types): the third text is storable (#103)" $'## Summary\n\nThe same rule\n[#102](https://github.com/example/repo/pull/102) keeps.'
  land "$dir" "$bot" "fix(types): a price is exact (#201)" $'## Summary\n\nNo overlap with open PRs (#103 text).'
  land "$dir" "$bot" "fix(types): another price is exact (#202)" $'## Summary\n\nAs #201 did.\n\n## Changes\n\n- Rebased after #103 changed the type.'
  land "$dir" "$bot" "refactor(types): one helper for text (#301)" $'## Summary\n\nMerges the copies of #103.'
  land "$dir" "someone" "fix(types): a person fixed a text (#302)" $'## Summary\n\nAs #103 did.'
  git -C "$dir" checkout -q -B feature
}

d18="$tmp/chains"
chain_repo "$d18"
assert_rc "a chain is printed" 0 "$d18" "3 fixes: #101 #102 #103" --chains
printed="$(cd "$d18" && bash scripts/rt-pre-pr-check.sh --chains main)"
if [ "$(grep -c ' fixes: ' <<<"$printed")" -ne 1 ]; then
  echo "FAIL [only the chain of three is printed]: $printed" >&2
  exit 1
fi
echo "PASS [only the chain of three is printed]"
assert_rc "no chain on a base without one" 0 "$d1" "no kind of bug was fixed three times" --chains

# 17. A fix that names a chain brings the test that finds the next one, or says
#     why not.
fix_in() {
  local dir="$1" message="$2"
  printf 'package types\n\nconst X = 5\n' >"$dir/lego/types/x.go"
  printf 'package types\n\nfunc everyText() {}\n' >"$dir/lego/types/every_test.go"
  git -C "$dir" add .
  git -C "$dir" commit -q -m "$message"
}
reword() { git -C "$1" commit -q --amend -m "$2"; }

d19="$tmp/chain-fix"
chain_repo "$d19"
named="fix(types): a fourth text is storable, as #102 did"
fix_in "$d19" "$named"
assert_rc "missing guard refused" 1 "$d19" "No commit message has a Class-guard line"
assert_rc "the refusal says what passes" 1 "$d19" "Class-guard: none — <why>"
reword "$d19" "$named

Class-guard: lego/types/gone_test.go"
assert_rc "guard path that does not exist refused" 1 "$d19" "names lego/types/gone_test.go, which does not exist"
reword "$d19" "$named

Class-guard: lego/types/old_test.go"
assert_rc "guard the diff does not change refused" 1 "$d19" "names lego/types/old_test.go, which this diff does not change"
reword "$d19" "$named

Class-guard: none"
assert_rc "none without a reason refused" 1 "$d19" "gives no reason"
reword "$d19" "$named

Class-guard: none — old_test.go already lists every text"
assert_rc "none with a reason passes" 0 "$d19" "rt-pre-pr-check: OK"
reword "$d19" "$named

Class-guard: lego/types/every_test.go"
assert_rc "guard in the diff passes" 0 "$d19" "rt-pre-pr-check: OK"
reword "$d19" "$named

Class-guard: \`$(git -C "$d19" rev-parse --show-toplevel)/lego/types/every_test.go\` (everyText)"
assert_rc "guard written as an absolute path in backticks passes" 0 "$d19" "rt-pre-pr-check: OK"

# 18. The branch's own fix counts, so the third of a kind is asked too. Fixes
#     that name no such kind are not.
reword "$d19" "fix(types): a third price is exact, as #202 did"
assert_rc "third fix of a kind asked" 1 "$d19" "2 fixes: #201 #202"
reword "$d19" "fix(types): X is five"
assert_rc "fix that names nothing passes" 0 "$d19" "rt-pre-pr-check: OK"
reword "$d19" "fix(types): X is five

No overlap with recently landed fixes (#102, #202)."
assert_rc "fix that names a chain only as no overlap passes" 0 "$d19" "rt-pre-pr-check: OK"
reword "$d19" "refactor(types): one constant for the value #102 used"
assert_rc "refactor that names a chain passes" 0 "$d19" "rt-pre-pr-check: OK"

# 19. The test alone ships when it is the guard of a printed chain.
d20="$tmp/guard-only"
chain_repo "$d20"
printf 'package types\n\nfunc everyText() {}\n' >"$d20/lego/types/every_test.go"
git -C "$d20" add .
git -C "$d20" commit -q -m "test(types): every stored text is listed, after #101 to #103

Class-guard: lego/types/every_test.go"
assert_rc "guard-only branch accepted" 0 "$d20" "rt-pre-pr-check: OK"
reword "$d20" "test(types): every stored text is listed, after #101"
assert_rc "test-only branch without the guard line refused" 1 "$d20" "No commit message has a Class-guard line"
reword "$d20" "test(types): every stored text is listed, after #101

Class-guard: none — it is only a test"
assert_rc "test-only branch with no guard refused" 1 "$d20" "changes only tests"
reword "$d20" "test(types): every price is listed, after #201

Class-guard: lego/types/every_test.go"
assert_rc "guard of a chain not printed refused" 1 "$d20" "names a #N of a chain"
