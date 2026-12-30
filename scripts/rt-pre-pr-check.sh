#!/usr/bin/env bash
# rt-pre-pr-check.sh — fast deterministic pre-PR gate for rt-* routine runs.
# Catches retired routine ledger.md additions/edits and formatting/lint issues locally
# before pushing a branch or opening a draft PR, avoiding avoidable CI rounds.
# Modules are discovered dynamically from nearest go.mod / package.json files so
# newly added modules need no edits here.
#
# macOS runs this with bash 3.2, where an empty "${array[@]}" is unbound: write
# ${array[@]+"${array[@]}"} where the array can be empty.
#
# Usage: bash scripts/rt-pre-pr-check.sh [--allow-test-only] [<base-ref>]   (default: origin/main)
#        bash scripts/rt-pre-pr-check.sh --chains [<base-ref>]   print the kinds of bug the routines keep
#                                                                fixing one place at a time; checks nothing
set -euo pipefail

allow_test_only=0
print_chains=0
base=""
for arg in "$@"; do
  case "$arg" in
    --allow-test-only) allow_test_only=1 ;;
    --chains) print_chains=1 ;;
    -*)
      echo "rt-pre-pr-check: unknown flag $arg" >&2
      exit 2
      ;;
    *) base="$arg" ;;
  esac
done
base="${base:-origin/main}"
root="$(git rev-parse --show-toplevel)"
cd "$root"

collect_changed_files() {
  local filter="${1:-ACMRTUXB}"
  {
    if git rev-parse --verify --quiet "$base" >/dev/null 2>&1; then
      git diff --name-only --diff-filter="$filter" "$base...HEAD" 2>/dev/null || true
    fi
    git diff --name-only --diff-filter="$filter" --cached 2>/dev/null || true
    git diff --name-only --diff-filter="$filter" 2>/dev/null || true
    git ls-files --others --exclude-standard 2>/dev/null || true
  } | awk 'NF' | LC_ALL=C sort -u
}

# Walk up from a repo-relative file path to find the nearest ancestor directory
# (within $root) containing the marker file (e.g. go.mod or package.json).
find_nearest_root() {
  local path="$1" marker="$2"
  local dir
  dir="$(dirname "$path")"
  while true; do
    if [ -f "$root/$dir/$marker" ]; then
      printf '%s\n' "$dir"
      return 0
    fi
    if [ "$dir" = "." ] || [ "$dir" = "/" ]; then
      return 1
    fi
    dir="$(dirname "$dir")"
  done
}

# Skip non-production example/fixture trees when dispatching per-module linters.
is_non_prod_fixture() {
  local p="$1"
  local ex_prefix="examples"
  case "$p" in
    "$ex_prefix/"* | */testdata/* | testdata/* | */fixtures/* | fixtures/*) return 0 ;;
    *) return 1 ;;
  esac
}

is_test_source() {
  local p="$1"
  local base_name
  base_name="$(basename "$p")"
  case "$p" in
    */__tests__/* | __tests__/* | */test/* | test/* | */tests/* | tests/*) return 0 ;;
  esac
  case "$base_name" in
    *_test.* | *.test.* | *.spec.* | test_*.*) return 0 ;;
    *) return 1 ;;
  esac
}

# fix_chains <least> [<git log option>...] prints the chains of at least <least>
# landed fixes. A chain is the bex-co[bot] fixes of the past 14 days whose texts
# name each other's #N: one kind of bug, fixed one place at a time. With log
# options, only the chains that those commits of base..HEAD name.
#
# Only the summary of a PR's text counts, and no sentence about overlap: later
# sections and "No overlap with closed PRs (#434/#440 logstreams)" name work of
# another kind. Whole texts joined twelve text fixes to four of another kind
# through one aside in #627.
fix_chains() {
  local least="$1"
  shift
  python3 -c '
import re, sys

def named(text):
    summary = re.split(r"(?m)^## (?!Summary)", text)[0]
    numbers = set()
    for sentence in re.split(r"(?<=[.!?])\s+|\n\s*\n|\n\s*(?=[-*] )", summary):
        if "overlap" not in sentence.lower():
            numbers.update(int(n) for n in re.findall(r"(?:(?<!\w)#|/pull/)(\d+)\b", sentence))
    return numbers

def read(path):
    return open(path, encoding="utf-8", errors="replace").read()

least = int(sys.argv[1])
fixes = {}
for record in read(sys.argv[2]).split("\x01")[1:]:
    subject, body = record.split("\x02", 1)
    landed = re.match(r"(fix\b.*) \(#(\d+)\)$", subject)
    if landed:
        fixes[int(landed[2])] = (landed[1], body)
chains = []
for number, (_, body) in fixes.items():
    chain = {number} | (named(body) & fixes.keys())
    for other in [c for c in chains if c & chain]:
        chains.remove(other)
        chain |= other
    chains.append(chain)
everything = sys.argv[3] == "0"
wanted = set().union(*map(named, read(sys.argv[4]).split("\x01")))
for chain in sorted(chains, key=max, reverse=True):
    if len(chain) < least or not (everything or wanted & chain):
        continue
    print("  %d fixes: %s" % (len(chain), " ".join("#%d" % n for n in sorted(chain))))
    for n in sorted(chain, reverse=True)[:5]:
        print("    #%d %s" % (n, fixes[n][0]))
' "$least" \
    <(git log -E --author='^bex-co\[bot\] <' --since=14.days --format='%x01%s%x02%b' "$base") \
    "$#" <([ "$#" = 0 ] || git log "$@" --format='%x01%B' "$base..HEAD")
}

if ! git rev-parse --verify --quiet "$base" >/dev/null; then
  echo "rt-pre-pr-check: no such base $base" >&2
  exit 2
fi

if [ "$print_chains" = 1 ]; then
  chains="$(fix_chains 3)"
  if [ -z "$chains" ]; then
    echo "rt-pre-pr-check: no kind of bug was fixed three times on $base in the past 14 days."
    exit 0
  fi
  echo "Kinds of bug that bex-co[bot] fixed three times or more on $base in the past 14 days, one place at a time (newest five of each):"
  printf '%s\n' "$chains"
  echo "The next fix of one of these brings the test that finds the rest: a commit line 'Class-guard: <path of the test>'."
  exit 0
fi

changed="$(collect_changed_files)"
if [ -z "$changed" ]; then
  echo "rt-pre-pr-check: no changed files relative to $base — nothing to ship (valid empty run)." >&2
  exit 1
fi

retired_ledgers=()
while IFS= read -r path; do
  case "$path" in
    .claude/skills/*/ledger.md | .agents/skills/*/ledger.md | */rt-shared/ledger.md)
      retired_ledgers+=("$path")
      ;;
  esac
done <<<"$changed"

if [ "${#retired_ledgers[@]}" -gt 0 ]; then
  echo "rt-pre-pr-check: FAIL — routine ledger.md files are retired (use git history instead). Remove additions/edits to:" >&2
  printf '  %s\n' "${retired_ledgers[@]}" >&2
  exit 1
fi

# A routine that finds no bug ships nothing. A diff whose every changed path is
# a test is padding unless the routine's job is the tests themselves
# (rt-prune-useless-tests, rt-useless-test-pruner, rt-flaky-test-fixer), which
# pass --allow-test-only.
is_test_only_path() {
  local p="$1"
  is_test_source "$p" && return 0
  case "$p" in
    */testdata/* | testdata/* | */fixtures/* | fixtures/*) return 0 ;;
    *) return 1 ;;
  esac
}

# class_guard <kind> reads the branch's `Class-guard:` commit lines. It prints
# nothing when one of them holds, and otherwise what is wrong with them. A line
# holds when it names a file this diff changes, or, unless <kind> is `test`,
# when it reads `none — <why>`.
class_guard() {
  local kind="$1" value path problem="No commit message has a Class-guard line."
  while IFS= read -r value; do
    [ -n "$value" ] || continue
    if [[ "$value" =~ ^[Nn]one([^[:alnum:]_]|$) ]]; then
      if [ "$kind" = test ]; then
        problem="'Class-guard: none' names no test."
      elif [[ "${value:4}" =~ [[:alnum:]] ]]; then
        return 0
      else
        problem="'Class-guard: none' gives no reason."
      fi
      continue
    fi
    path="${value%%[[:space:]]*}"
    path="${path//\`/}"
    path="${path#"$root/"}"
    path="${path#./}"
    path="${path%%:*}"
    path="${path%[,;.]}"
    if [ -f "$path" ] && grep -Fxq -- "$path" <<<"$changed"; then
      return 0
    elif [ -e "$path" ]; then
      problem="Class-guard names $path, which this diff does not change. If that test already finds every place, write 'Class-guard: none — $path already does'."
    else
      problem="Class-guard names $path, which does not exist."
    fi
  done < <(git log --format=%B "$base..HEAD" 2>/dev/null | sed -nE 's/^[Cc]lass-[Gg]uard:[[:space:]]*//p')
  printf '%s\n' "$problem"
}

# A test that finds the next bug of a printed chain ships without a fix beside
# it. guard_only prints nothing for such a branch, and otherwise what it lacks.
guard_only() {
  local problem
  problem="$(class_guard test)"
  if [ -z "$problem" ] && [ -z "$(fix_chains 3 --no-merges)" ]; then
    problem="No commit message names a #N of a chain that --chains prints."
  fi
  printf '%s' "$problem"
}

if [ "$allow_test_only" = 0 ]; then
  only_tests=1
  while IFS= read -r path; do
    if ! is_test_only_path "$path"; then
      only_tests=0
      break
    fi
  done <<<"$(collect_changed_files ACDMRTUXB)"
  not_a_guard=""
  if [ "$only_tests" = 1 ]; then
    not_a_guard="$(guard_only)"
  fi
  if [ -n "$not_a_guard" ]; then
    echo "rt-pre-pr-check: FAIL — this diff changes only tests:" >&2
    printf '%s\n' "$changed" | sed 's/^/  /' >&2
    echo "  A run that finds no real bug ships nothing: discard the tests and end with no commit and no PR." >&2
    echo "  Only routines whose job is the tests themselves pass --allow-test-only." >&2
    echo "  One test does ship alone: the one that finds every place of a kind of bug that --chains prints. Its commit message names a #N of that chain and has the line 'Class-guard: <path of the test>'. Here: $not_a_guard" >&2
    exit 1
  fi
fi

# Ship from a fresh rebase onto the base, never from a merge of it: every
# commit in base..HEAD must be this run's own work on top of the current base.
# A merge of main into the branch, or a branch cut from an older main, carries
# commits that are not the change under review (a copy of a commit main
# already has, #551; a base main later reverted, #530), and the diff, the
# overlap checks below and CI all read the wrong base.
if git rev-parse --verify --quiet "$base" >/dev/null 2>&1; then
  if [ -n "$(git rev-list --merges "$base..HEAD" 2>/dev/null || true)" ]; then
    echo "rt-pre-pr-check: FAIL — merge commits in $base..HEAD:" >&2
    git log --merges --format='  %h %s' "$base..HEAD" >&2
    echo "  Rebase onto $base instead of merging it in: git rebase $base" >&2
    exit 1
  fi
  if ! git merge-base --is-ancestor "$base" HEAD 2>/dev/null; then
    echo "rt-pre-pr-check: FAIL — HEAD is not based on the current $base. Rebase onto it first: git rebase $base" >&2
    exit 1
  fi
fi

# owner/repo of the repository whose PRs are read below. In a bex cloud session
# origin is the platform's Git proxy, which names no repository, and GH_REPO
# does: while this read only origin, both checks skipped there in silence.
github_slug() {
  local origin_url slug="${GH_REPO:-bex-co/bex}"
  origin_url="$(git remote get-url origin 2>/dev/null || true)"
  case "$origin_url" in
    *github.com[:/]*)
      slug="${origin_url#*github.com[:/]}"
      slug="${slug%.git}"
      ;;
  esac
  printf '%s\n' "${slug#github.com/}"
}

# pr_overlaps <closed|open> <trailer> reads changed paths on stdin and prints
# the bex-agent PRs that touch them and that no commit line `<trailer>: #N`
# answers: the open ones, or those closed unmerged in the past 14 days with
# their closing comment. It fails when GitHub did not answer, so that a check
# that did not run is never a pass.
#
# It sends only REST reads of the one repository. A session's gh refuses
# GitHub search with HTTP 403, and `gh pr list` searches when it is given
# --author or --search. When gh is missing or fails, the public API answers
# the same reads without a credential, 60 an hour. RT_GH and RT_CURL replace
# the binaries, for tests. What people wrote on GitHub is only ever printed.
pr_overlaps() {
  local state="$1" trailer="$2" acked branch
  acked="$(git log --format=%B "$base..HEAD" 2>/dev/null \
    | grep -iE "^$trailer:" | grep -oE '[0-9]+' | tr '\n' ' ' || true)"
  branch="$(git rev-parse --abbrev-ref HEAD 2>/dev/null || true)"
  python3 -c '
import datetime, json, subprocess, sys, time

state, repo, branch, acked, gh, curl = sys.argv[1:]
changed = set(sys.stdin.read().splitlines())
since = (datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(days=14)).strftime("%Y-%m-%d")
sources = [
    ("gh", [gh, "api"], "repos/"),
    ("the public API", [curl, "-fsS", "--max-time", "30"], "https://api.github.com/repos/"),
]
problems = []

def printable(text):
    return "".join(c for c in text.expandtabs() if c == "\n" or c.isprintable())

def get(path):
    while sources:
        name, command, prefix = sources[0]
        for pause in (1, 0):
            try:
                run = subprocess.run(command + [prefix + repo + "/" + path],
                                     stdin=subprocess.DEVNULL, capture_output=True, timeout=60)
                if run.returncode == 0:
                    return json.loads(run.stdout)
                problem = printable(run.stderr.decode(errors="replace")).strip()
            except (OSError, ValueError, subprocess.TimeoutExpired) as error:
                problem = str(error)
            time.sleep(pause)
        problems.append("  %s: %s" % (name, problem))
        del sources[0]
    sys.exit("\n".join(problems))

def pages(path, query="", enough=lambda batch: False):
    rows, page = [], 1
    while True:
        batch = get("%s?per_page=100&page=%d%s" % (path, page, query))
        rows += batch
        if len(batch) < 100 or enough(batch):
            return rows
        page += 1

# Newest update first: a PR closed in the window was updated in it.
prs = pages("pulls", "&state=%s&sort=updated&direction=desc" % state,
            lambda batch: state == "closed" and batch[-1]["updated_at"] < since)
read = 0
for pr in prs:
    number, head = pr["number"], pr["head"]["ref"]
    if not head.startswith("bex-agent/") or (pr["user"] or {}).get("login") != "bex-co[bot]":
        continue
    if state == "open" and head == branch:
        continue
    if state == "closed" and (pr["merged_at"] or pr["closed_at"] < since):
        continue
    read += 1
    if str(number) in acked.split():
        continue
    common = sorted({f["filename"] for f in pages("pulls/%d/files" % number)} & changed)
    if not common:
        continue
    print("  #%d %s\n    files: %s" % (number, printable(pr["title"]), ", ".join(common[:5])))
    if state == "closed":
        comments = pages("issues/%d/comments" % number)
        reason = comments[-1]["body"] if comments else "(no closing comment)"
        print("\n".join("    | " + line for line in printable(reason[:900]).splitlines()) + "\n")
print("rt-pre-pr-check: compared with %d %s bex-agent PRs of %s, read through %s"
      % (read, "open" if state == "open" else "rejected", repo, sources[0][0]), file=sys.stderr)
' "$state" "$(github_slug)" "$branch" "$acked" "${RT_GH:-gh}" "${RT_CURL:-curl}"
}

fail_unchecked() {
  echo "rt-pre-pr-check: FAIL — the check against $1 bex-agent PRs did not run, because GitHub did not answer (above). This is not a pass." >&2
  echo "  Run the gate again. While it fails like this, open no PR: report the error and end the run." >&2
  exit 1
}

# A closed, unmerged bex-agent PR from the past 14 days that touched the same
# files was rejected for a reason. Resubmitting the area, narrower or wider,
# must answer that reason: read it, then either drop the change or add a
# commit trailer `Addresses-closed: #N`. The run's own closed PR counts too.
overlaps="$(pr_overlaps closed Addresses-closed <<<"$changed")" || fail_unchecked "rejected"
if [ -n "$overlaps" ]; then
  echo "rt-pre-pr-check: FAIL — closed, unmerged bex-agent PRs from the past 14 days touched the same files. Each was rejected for a reason:" >&2
  printf '%s\n' "$overlaps" >&2
  echo "  A rejected approach stays rejected, narrower or wider redos included. If this diff repeats one, drop it and ship nothing." >&2
  echo "  If it is a different finding, or it removes the reason that PR was closed, add a commit trailer 'Addresses-closed: #<n>' and say how in the PR body." >&2
  exit 1
fi

# An open bex-agent PR that changes the same production files is the same
# finding (a duplicate, as #539 was of #546) or a second change for triage to
# untangle from it. Wait for triage or pick another target. A genuinely
# different finding carries a commit trailer `Overlaps-open: #N` and the PR
# body says why. Tests, fixtures and locale catalogs don't count: unrelated
# fixes share them routinely. The run's own PR (same branch) never counts.
counts_for_open_overlap() {
  local p="$1"
  is_test_only_path "$p" && return 1
  case "$p" in
    */locales/* | */translations/* | */i18n/*) return 1 ;;
  esac
  return 0
}

open_hits="$(while IFS= read -r path; do
  if counts_for_open_overlap "$path"; then
    printf '%s\n' "$path"
  fi
done <<<"$changed" | pr_overlaps open Overlaps-open)" || fail_unchecked "open"
if [ -n "$open_hits" ]; then
  echo "rt-pre-pr-check: FAIL — open bex-agent PRs already change these production files:" >&2
  printf '%s\n' "$open_hits" >&2
  echo "  The same finding is a duplicate: drop it and ship nothing, or pick another target while triage handles the open PR." >&2
  echo "  If it is a different finding, add a commit trailer 'Overlaps-open: #<n>' and say in the PR body why it is distinct." >&2
  exit 1
fi

fail=0

# The third fix of one kind of bug, and each later one, brings the test that
# finds the next: reading for the other places missed them (#617
# cleared the path #619 fixed, #651 the lines #657 and #658 fixed). Only a `fix`
# commit is asked, and only when its message names a fix the kind is made of.
if git rev-parse --verify --quiet "$base" >/dev/null 2>&1; then
  repeated="$(fix_chains 2 -E --grep='^fix(\([^)]*\))?!?: ')"
  if [ -n "$repeated" ]; then
    guard_problem="$(class_guard any)"
    if [ -n "$guard_problem" ]; then
      {
        echo "rt-pre-pr-check: FAIL — a commit of this branch names a kind of bug already fixed at least twice in the past 14 days, one place at a time:"
        printf '%s\n' "$repeated"
        echo "  $guard_problem"
        echo "  Add the test that finds the next one, a test that lists every place and fails on a place nobody handled, and name it on a line of its own in the commit message (git commit --amend):"
        echo "    Class-guard: <path of the test, changed in this diff>"
        echo "  If such a test exists, cannot be written, or this is another kind of bug, this passes too. Repeat it in the PR body:"
        echo "    Class-guard: none — <why>"
      } >&2
      fail=1
    fi
  fi
fi

# 1. Go formatting & per-package golangci-lint (modules discovered via nearest go.mod).
go_files=()
while IFS= read -r path; do
  case "$path" in
    *.go)
      if [ -f "$path" ] && ! is_non_prod_fixture "$path"; then
        go_files+=("$path")
      fi
      ;;
  esac
done <<<"$changed"

if [ "${#go_files[@]}" -gt 0 ]; then
  unformatted="$(gofmt -l "${go_files[@]}")"
  if [ -n "$unformatted" ]; then
    echo "rt-pre-pr-check: FAIL — gofmt needed on:" >&2
    printf '  %s\n' "$unformatted" >&2
    fail=1
  fi

  lint_bin="${BEX_GOLANGCI_LINT:-$root/lego/operator/bin/golangci-lint}"
  if [ -x "$lint_bin" ]; then
    go_mods=()
    while IFS= read -r mod_dir; do
      [ -n "$mod_dir" ] && go_mods+=("$mod_dir")
    done < <(
      for f in "${go_files[@]}"; do
        find_nearest_root "$f" "go.mod" || true
      done | LC_ALL=C sort -u
    )

    for mod_dir in ${go_mods[@]+"${go_mods[@]}"}; do
      pkgs=()
      while IFS= read -r pkg; do
        [ -n "$pkg" ] && pkgs+=("./$pkg")
      done < <(
        for f in "${go_files[@]}"; do
          f_mod="$(find_nearest_root "$f" "go.mod" || true)"
          [ "$f_mod" = "$mod_dir" ] || continue
          if [ "$mod_dir" = "." ]; then
            rel="$f"
          else
            rel="${f#"$mod_dir/"}"
          fi
          dir="$(dirname "$rel")"
          if [ "$dir" = "." ]; then
            printf '.\n'
          else
            printf '%s\n' "$dir"
          fi
        done | LC_ALL=C sort -u
      )
      if [ "${#pkgs[@]}" -gt 0 ]; then
        if ! (cd "$root/$mod_dir" && GOWORK=off "$lint_bin" run "${pkgs[@]}"); then
          echo "rt-pre-pr-check: FAIL — golangci-lint failed in $mod_dir (${pkgs[*]})" >&2
          fail=1
        fi
      fi
    done
  fi
fi

# 2. JS/TS eslint on touched files (packages discovered via nearest package.json).
js_files=()
while IFS= read -r path; do
  case "$path" in
    *.ts | *.tsx | *.js | *.jsx)
      if [ -f "$path" ] && ! is_non_prod_fixture "$path"; then
        js_files+=("$path")
      fi
      ;;
  esac
done <<<"$changed"

if [ "${#js_files[@]}" -gt 0 ]; then
  js_pkgs=()
  while IFS= read -r pkg_dir; do
    [ -n "$pkg_dir" ] && js_pkgs+=("$pkg_dir")
  done < <(
    for f in "${js_files[@]}"; do
      find_nearest_root "$f" "package.json" || true
    done | LC_ALL=C sort -u
  )

  for pkg_dir in ${js_pkgs[@]+"${js_pkgs[@]}"}; do
    [ -x "$root/$pkg_dir/node_modules/.bin/eslint" ] || continue
    rel_files=()
    for f in "${js_files[@]}"; do
      f_pkg="$(find_nearest_root "$f" "package.json" || true)"
      [ "$f_pkg" = "$pkg_dir" ] || continue
      if [ "$pkg_dir" = "." ]; then
        rel_files+=("$f")
      else
        rel_files+=("${f#"$pkg_dir/"}")
      fi
    done
    if [ "${#rel_files[@]}" -gt 0 ]; then
      if ! (cd "$root/$pkg_dir" && "$root/$pkg_dir/node_modules/.bin/eslint" "${rel_files[@]}"); then
        echo "rt-pre-pr-check: FAIL — eslint failed in $pkg_dir" >&2
        fail=1
      fi
    fi
  done
fi

# 3. Shell scripts (when shellcheck is installed).
sh_files=()
while IFS= read -r path; do
  case "$path" in
    *.sh) [ -f "$path" ] && sh_files+=("$path") ;;
  esac
done <<<"$changed"

if [ "${#sh_files[@]}" -gt 0 ] && command -v shellcheck >/dev/null 2>&1; then
  if ! shellcheck "${sh_files[@]}" </dev/null; then
    echo "rt-pre-pr-check: FAIL — shellcheck failed" >&2
    fail=1
  fi
fi

# 4. Skill layout validation when skills changed.
skills_touched=0
while IFS= read -r path; do
  case "$path" in
    .claude/skills/* | .agents/skills/* | .claude/commands/*) skills_touched=1 ;;
  esac
done <<<"$changed"

if [ "$skills_touched" = 1 ] && [ -f "$root/scripts/skill-layout-validate.sh" ]; then
  if ! bash "$root/scripts/skill-layout-validate.sh"; then
    echo "rt-pre-pr-check: FAIL — skill-layout-validate.sh failed" >&2
    fail=1
  fi
fi

# 5. Secret scan on committed range when gitleaks is available.
if command -v gitleaks >/dev/null 2>&1 && [ -f "$root/scripts/gitleaks.sh" ] && git rev-parse --verify --quiet "$base" >/dev/null 2>&1; then
  if [ -n "$(git rev-list "$base..HEAD" 2>/dev/null || true)" ]; then
    if ! bash "$root/scripts/gitleaks.sh" "$base..HEAD"; then
      echo "rt-pre-pr-check: FAIL — gitleaks detected potential secrets in $base..HEAD" >&2
      fail=1
    fi
  fi
fi

# 6. Catch mangled agent-redactor artifacts (e.g. muse's case-insensitive Bearer
# regex rewriting ordinary prose like "bearer token." into a redacted token).
redacted_needle="Bearer "'[REDACTED]'

check_redacted_artifact() {
  local path="$1"
  if git ls-files --error-unmatch "$path" >/dev/null 2>&1 && git rev-parse --verify --quiet "$base" >/dev/null 2>&1; then
    local merge_base
    merge_base="$(git merge-base "$base" HEAD 2>/dev/null || printf '%s' "$base")"
    git diff -U0 "$merge_base" -- "$path" 2>/dev/null \
      | awk '/^\+[^+]/ { print substr($0, 2) }' \
      | grep -F "$redacted_needle" || true
  else
    grep -F "$redacted_needle" "$path" || true
  fi
}

redacted_hits=()
while IFS= read -r path; do
  case "$path" in
    *.go | *.ts | *.tsx | *.js | *.jsx | *.mjs | *.cjs | *.py | *.sh | *.rs)
      if [ -f "$path" ] && ! is_non_prod_fixture "$path" && ! is_test_source "$path"; then
        if [ -n "$(check_redacted_artifact "$path")" ]; then
          redacted_hits+=("$path")
        fi
      fi
      ;;
  esac
done <<<"$changed"

if [ "${#redacted_hits[@]}" -gt 0 ]; then
  printf "rt-pre-pr-check: FAIL — literal '%s' found in added production source lines:\n" "$redacted_needle" >&2
  printf '  %s\n' "${redacted_hits[@]}" >&2
  printf '%s\n' "  Upstream agent redactors (e.g. muse's (?i)\\bBearer\\s+[^\\s,;]+) rewrite ordinary English like 'bearer token.' into '${redacted_needle}'. Rephrase the comment/string before pushing." >&2
  fail=1
fi

if [ "$fail" -ne 0 ]; then
  exit 1
fi
echo "rt-pre-pr-check: OK"
