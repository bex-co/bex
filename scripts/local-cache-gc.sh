#!/usr/bin/env bash
# Copyright 2026.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# local-cache-gc.sh — safe, dry-run-by-default reclamation of local bex test
# and build caches (w36/m1123):
#
#   Step A: dead bex-test-* Docker stacks (via scripts/backend-test-deps.sh gc)
#   Step B: stale custom/orphaned worktrees under $XDG_CACHE_HOME/bex-ship-gates
#           (preserves default <8hex> warm worktrees with live gitdirs and any
#           worktree with a live .lock/pid)
#   Step C: aged files in $(go env GOCACHE) (or opt-in --gocache-full only when
#           no live ship-gates lock and no active go build/test process exist)
#   Step D: Docker reclaimable usage report + opt-in --docker-prune
#           (builder until=48h, dangling images until=72h; never --all, never
#           running/CAPD containers or volumes)
#   Step E: etcd and kube-apiserver processes an interrupted operator test left
#           running, never a real cluster's (scripts/envtest_procs.py)
#
#   bash scripts/local-cache-gc.sh                          # dry-run (default)
#   bash scripts/local-cache-gc.sh --apply                  # clean A + B + aged GOCACHE + E
#   bash scripts/local-cache-gc.sh --apply --gocache-only   # aged GOCACHE alone; ship-gates.sh runs it
#   bash scripts/local-cache-gc.sh --apply --docker-prune   # also prune old Docker cache
#   bash scripts/local-cache-gc.sh --apply --gocache-full   # full `go clean -cache` when idle
set -euo pipefail

usage() {
  cat <<'EOF'
usage: bash scripts/local-cache-gc.sh [options]

Defaults to dry-run (reports reclaimable targets without deleting anything).

Options:
  --apply                     Execute deletions (default: dry-run)
  --dry-run                   Report only; make no changes (default)
  --worktree-age-hours <N>    Min age in hours for stale custom worktrees (default: 48)
  --gocache-age-hours <N>     Min age in hours for aged GOCACHE files (default: 24)
  --gocache-only              Step C alone: leave Docker, worktrees and control
                              planes as they are (not with --gocache-full or
                              --docker-prune)
  --gocache-full              Run `go clean -cache` instead of aged-file pruning
                              (refuses if any ship-gates lock or go build/test is active)
  --docker-prune              Also run `docker builder prune -f --filter until=48h`
                              and `docker image prune -f --filter until=72h`
  -h, --help                  Show this help
EOF
}

require_nonneg_int() {
  local flag=$1 val=$2
  if [[ ! $val =~ ^[0-9]+$ ]]; then
    echo "local-cache-gc: $flag expects a non-negative integer, got '$val'" >&2
    exit 2
  fi
}

apply=0
worktree_age_hours=48
gocache_age_hours=24
gocache_full=0
gocache_only=0
docker_prune=0

while [ $# -gt 0 ]; do
  case "$1" in
    --apply) apply=1 ;;
    --dry-run) apply=0 ;;
    --worktree-age-hours)
      [ $# -ge 2 ] || {
        echo "local-cache-gc: --worktree-age-hours requires a value" >&2
        exit 2
      }
      require_nonneg_int --worktree-age-hours "$2"
      worktree_age_hours=$2
      shift
      ;;
    --worktree-age-hours=*)
      val=${1#--worktree-age-hours=}
      require_nonneg_int --worktree-age-hours "$val"
      worktree_age_hours=$val
      ;;
    --gocache-age-hours)
      [ $# -ge 2 ] || {
        echo "local-cache-gc: --gocache-age-hours requires a value" >&2
        exit 2
      }
      require_nonneg_int --gocache-age-hours "$2"
      gocache_age_hours=$2
      shift
      ;;
    --gocache-age-hours=*)
      val=${1#--gocache-age-hours=}
      require_nonneg_int --gocache-age-hours "$val"
      gocache_age_hours=$val
      ;;
    --gocache-full) gocache_full=1 ;;
    --gocache-only) gocache_only=1 ;;
    --docker-prune) docker_prune=1 ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "local-cache-gc: unknown option '$1'" >&2
      usage >&2
      exit 2
      ;;
  esac
  shift
done
if [ "$gocache_only" = 1 ] && [ "$((gocache_full + docker_prune))" != 0 ]; then
  echo "local-cache-gc: --gocache-only cannot be combined with --gocache-full or --docker-prune" >&2
  exit 2
fi

root=$(cd "$(dirname "$0")/.." && pwd)
cache_home="${XDG_CACHE_HOME:-$HOME/.cache}"
ship_gates_dir="$cache_home/bex-ship-gates"
self_pid=$$
parent_pid=${PPID:-0}

# Single portable Python helper shared by the lock/process check, worktree
# pruning, and aged-GOCACHE pruning (avoids Linux-vs-macOS stat/find drift).
run_py() {
  python3 -B -c '
import os, re, shutil, subprocess, sys, time

def fmt_bytes(n):
    val = float(n)
    for unit in ("B", "KiB", "MiB", "GiB", "TiB"):
        if val < 1024.0 or unit == "TiB":
            return ("%d B" % int(val)) if unit == "B" else ("%.1f %s" % (val, unit))
        val /= 1024.0
    return "%d B" % int(n)

def pid_alive(raw):
    raw = (raw or "").strip()
    if not raw.isdigit():
        return False
    pid = int(raw)
    if pid <= 0:
        return False
    try:
        os.kill(pid, 0)
        return True
    except ProcessLookupError:
        return False
    except PermissionError:
        return True

def lock_pid_if_alive(tree_path):
    try:
        with open(os.path.join(tree_path + ".lock", "pid"), "r", encoding="utf-8") as fh:
            raw = fh.read().strip()
    except OSError:
        return ""
    return raw if pid_alive(raw) else ""

def dir_bytes(path):
    total = 0
    stack = [path]
    while stack:
        cur = stack.pop()
        try:
            with os.scandir(cur) as it:
                for entry in it:
                    try:
                        if entry.is_dir(follow_symlinks=False):
                            stack.append(entry.path)
                        else:
                            st = entry.stat(follow_symlinks=False)
                            blocks = getattr(st, "st_blocks", None)
                            total += blocks * 512 if blocks is not None else st.st_size
                    except OSError:
                        pass
        except OSError:
            pass
    return total

def inspect_gitdir(tree_path):
    """Return (has_git_file, gitdir_exists, gitdir, repo_root)."""
    dot_git = os.path.join(tree_path, ".git")
    if not os.path.isfile(dot_git) or os.path.islink(dot_git):
        return (False, False, "", "")
    try:
        with open(dot_git, "r", encoding="utf-8") as fh:
            first = fh.readline().strip()
    except OSError:
        return (False, False, "", "")
    if not first.startswith("gitdir:"):
        return (False, False, "", "")
    raw = first[len("gitdir:"):].strip()
    if not raw:
        return (True, False, "", "")
    gitdir = raw if os.path.isabs(raw) else os.path.normpath(os.path.join(tree_path, raw))
    if not os.path.isdir(gitdir):
        return (True, False, gitdir, "")
    common = ""
    try:
        with open(os.path.join(gitdir, "commondir"), "r", encoding="utf-8") as fh:
            rel = fh.readline().strip()
        if rel:
            common = rel if os.path.isabs(rel) else os.path.normpath(os.path.join(gitdir, rel))
    except OSError:
        pass
    if not common:
        common = os.path.dirname(os.path.dirname(gitdir))
    repo_root = os.path.dirname(common) if os.path.basename(common) == ".git" else common
    if not os.path.isdir(repo_root):
        repo_root = ""
    return (True, True, gitdir, repo_root)

def cmd_check_full(ship_gates_dir, self_pid, parent_pid):
    ignore_pids = {int(self_pid), int(parent_pid), os.getpid()}
    blockers = []
    if os.path.isdir(ship_gates_dir):
        try:
            entries = sorted(os.scandir(ship_gates_dir), key=lambda e: e.name)
        except OSError:
            entries = []
        for entry in entries:
            if not entry.name.endswith(".lock") or not entry.is_dir(follow_symlinks=False):
                continue
            pid_file = os.path.join(entry.path, "pid")
            try:
                with open(pid_file, "r", encoding="utf-8") as fh:
                    raw_pid = fh.read().strip()
            except OSError:
                continue
            if pid_alive(raw_pid):
                blockers.append("live ship-gates lock %s (pid %s)" % (pid_file, raw_pid))

    active_subcmds = {
        "build", "test", "run", "install", "vet", "generate",
        "list", "tool", "mod", "work", "get",
    }
    for line in sys.stdin.read().splitlines():
        parts = line.strip().split(None, 1)
        if len(parts) < 2 or not parts[0].isdigit():
            continue
        pid = int(parts[0])
        if pid in ignore_pids:
            continue
        cmdline = parts[1].strip()
        tokens = cmdline.split()
        if not tokens:
            continue
        exe = tokens[0]
        base = os.path.basename(exe)
        is_active_go = False
        if base == "go":
            sub = ""
            skip_next = False
            for tok in tokens[1:]:
                if skip_next:
                    skip_next = False
                    continue
                if tok == "-C":
                    skip_next = True
                    continue
                if not tok.startswith("-"):
                    sub = tok
                    break
            if sub in active_subcmds:
                is_active_go = True
        elif "/pkg/tool/" in exe or base == "golangci-lint":
            is_active_go = True
        if is_active_go:
            blockers.append("active go process pid %d (%s)" % (pid, cmdline[:120]))

    if blockers:
        print("local-cache-gc: refusing --gocache-full while builds/gates are active:", file=sys.stderr)
        for b in blockers:
            print("  - " + b, file=sys.stderr)
        print("local-cache-gc: wait for them to finish or omit --gocache-full to prune only aged files", file=sys.stderr)
        sys.exit(1)

def cmd_prune_worktrees(ship_gates_dir, age_hours_s, apply_s, now_s):
    age_hours = float(age_hours_s)
    apply_mode = apply_s == "1"
    now = float(now_s) if now_s else time.time()
    hex8_re = re.compile(r"^[0-9a-f]{8}$")
    acted = 0
    kept = 0
    total_bytes = 0
    try:
        entries = sorted(os.scandir(ship_gates_dir), key=lambda e: e.name)
    except OSError as exc:
        print("could not scan %s: %s" % (ship_gates_dir, exc), file=sys.stderr)
        return
    for entry in entries:
        name = entry.name
        if name.endswith(".lock") or name.endswith(".suites") or not entry.is_dir(follow_symlinks=False):
            continue
        tree_path = entry.path
        if lock_pid_if_alive(tree_path):
            kept += 1
            continue
        has_git_file, gitdir_exists, gitdir, repo_root = inspect_gitdir(tree_path)
        orphaned_gitdir = has_git_file and not gitdir_exists
        if bool(hex8_re.match(name)) and not orphaned_gitdir:
            kept += 1
            continue
        try:
            latest_mtime = entry.stat(follow_symlinks=False).st_mtime
        except OSError:
            continue
        if gitdir_exists and gitdir:
            try:
                head_mtime = os.stat(os.path.join(gitdir, "HEAD")).st_mtime
                if head_mtime > latest_mtime:
                    latest_mtime = head_mtime
            except OSError:
                pass
        age_sec = now - latest_mtime
        if age_sec <= age_hours * 3600:
            kept += 1
            continue
        size = dir_bytes(tree_path)
        reason = ("%s, age %dh > %dh") % (
            "orphaned gitdir" if orphaned_gitdir else "custom worktree",
            int(age_sec // 3600),
            int(age_hours),
        )
        if not apply_mode:
            print("  [dry-run] would remove %s (%s, %s)" % (tree_path, reason, fmt_bytes(size)))
            acted += 1
            total_bytes += size
            continue
        # Re-check lock right before deleting to avoid racing a newly started gate.
        if lock_pid_if_alive(tree_path):
            kept += 1
            continue
        print("  removing %s (%s, %s)" % (tree_path, reason, fmt_bytes(size)))
        removed = False
        if repo_root:
            res = subprocess.run(
                ["git", "-C", repo_root, "worktree", "remove", "--force", tree_path],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
            removed = res.returncode == 0 and not os.path.exists(tree_path)
        if not removed and os.path.exists(tree_path):
            shutil.rmtree(tree_path, ignore_errors=False)
            if repo_root:
                subprocess.run(
                    ["git", "-C", repo_root, "worktree", "prune"],
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                )
        lock_dir = tree_path + ".lock"
        if os.path.isdir(lock_dir) and not lock_pid_if_alive(tree_path):
            shutil.rmtree(lock_dir, ignore_errors=True)
        acted += 1
        total_bytes += size
    if apply_mode:
        print("bex-ship-gates worktrees: removed %d (%s), %d kept" % (acted, fmt_bytes(total_bytes), kept))
    else:
        print("bex-ship-gates worktrees (dry-run): would remove %d (%s), %d kept" % (acted, fmt_bytes(total_bytes), kept))

def cmd_prune_gocache(gocache, age_hours_s, apply_s, now_s):
    age_hours = float(age_hours_s)
    apply_mode = apply_s == "1"
    now = float(now_s) if now_s else time.time()
    cutoff = now - age_hours * 3600.0
    protected_root_files = {"trim.txt", "README"}
    total_files = total_bytes = aged_files = aged_bytes = 0
    stack = [(gocache, True)]
    while stack:
        cur, is_root = stack.pop()
        try:
            with os.scandir(cur) as it:
                for entry in it:
                    try:
                        if entry.is_symlink():
                            continue
                        if entry.is_dir(follow_symlinks=False):
                            stack.append((entry.path, False))
                            continue
                        if not entry.is_file(follow_symlinks=False):
                            continue
                        if is_root and entry.name in protected_root_files:
                            continue
                        st = entry.stat(follow_symlinks=False)
                    except OSError:
                        continue
                    size = st.st_blocks * 512 if hasattr(st, "st_blocks") else st.st_size
                    total_files += 1
                    total_bytes += size
                    if st.st_mtime < cutoff:
                        if apply_mode:
                            try:
                                os.unlink(entry.path)
                            except OSError:
                                continue
                        aged_files += 1
                        aged_bytes += size
        except OSError:
            continue
    if apply_mode:
        print(
            "GOCACHE (%s): removed %d aged file(s) (%s) older than %dh (%d file(s), %s scanned)"
            % (gocache, aged_files, fmt_bytes(aged_bytes), int(age_hours), total_files, fmt_bytes(total_bytes))
        )
    else:
        print(
            "GOCACHE (%s, dry-run): would remove %d aged file(s) (%s) older than %dh (%d file(s), %s total)"
            % (gocache, aged_files, fmt_bytes(aged_bytes), int(age_hours), total_files, fmt_bytes(total_bytes))
        )

cmd = sys.argv[1]
if cmd == "check-full":
    cmd_check_full(*sys.argv[2:5])
elif cmd == "prune-worktrees":
    cmd_prune_worktrees(*sys.argv[2:6])
elif cmd == "prune-gocache":
    cmd_prune_gocache(*sys.argv[2:6])
else:
    raise SystemExit("unknown helper command: " + cmd)
' "$@"
}

if [ "$gocache_full" = 1 ]; then
  if ! ps_out=$(ps -eo pid=,args= 2>/dev/null); then
    echo "local-cache-gc: refusing --gocache-full: could not inspect running processes via ps" >&2
    exit 1
  fi
  run_py check-full "$ship_gates_dir" "$self_pid" "$parent_pid" <<<"$ps_out"
fi

mode_label="dry-run"
[ "$apply" = 0 ] || mode_label="apply"
echo "local-cache-gc ($mode_label)"

if [ "$gocache_only" = 0 ]; then
  echo ""
  echo "== Step A: Dead bex-test-* Docker stacks =="
  if command -v docker >/dev/null 2>&1; then
    if [ "$apply" = 1 ]; then
      bash "$root/scripts/backend-test-deps.sh" gc || echo "local-cache-gc: warning: backend-test-deps gc failed (is Docker running?)" >&2
    else
      bash "$root/scripts/backend-test-deps.sh" gc --dry-run || echo "local-cache-gc: warning: backend-test-deps gc --dry-run failed (is Docker running?)" >&2
    fi
  else
    echo "docker not found; skipping"
  fi

  echo ""
  echo "== Step B: Stale bex-ship-gates worktrees ($ship_gates_dir, age > ${worktree_age_hours}h) =="
  if [ -d "$ship_gates_dir" ]; then
    run_py prune-worktrees "$ship_gates_dir" "$worktree_age_hours" "$apply" "${BEX_LOCAL_CACHE_GC_NOW:-}"
  else
    echo "directory does not exist; nothing to prune"
  fi
fi

echo ""
echo "== Step C: GOCACHE =="
gocache=""
if command -v go >/dev/null 2>&1; then
  gocache=$(go env GOCACHE 2>/dev/null || true)
elif [ -n "${GOCACHE:-}" ]; then
  gocache=$GOCACHE
fi

if [ -z "$gocache" ] || [ "$gocache" = "off" ] || [ ! -d "$gocache" ]; then
  echo "GOCACHE not set or does not exist; skipping"
else
  gocache_real=$(cd "$gocache" && pwd -P)
  home_real=""
  if [ -n "${HOME:-}" ] && [ -d "$HOME" ]; then
    home_real=$(cd "$HOME" && pwd -P)
  fi
  if [ "$gocache_real" = "/" ] || { [ -n "$home_real" ] && [ "$gocache_real" = "$home_real" ]; }; then
    echo "local-cache-gc: refusing unsafe GOCACHE path '$gocache_real'" >&2
    exit 1
  fi
  if [ "$gocache_full" = 1 ]; then
    if ! command -v go >/dev/null 2>&1; then
      echo "local-cache-gc: go not found; cannot run --gocache-full" >&2
      exit 1
    fi
    gocache_kib=$(du -sk "$gocache_real" 2>/dev/null | awk '{print $1}' || true)
    gocache_mib=$((${gocache_kib:-0} / 1024))
    if [ "$apply" = 1 ]; then
      echo "  running: go clean -cache (GOCACHE=$gocache_real, ~${gocache_mib} MiB)"
      go clean -cache
      echo "GOCACHE: cleaned full cache (~${gocache_mib} MiB reclaimed)"
    else
      echo "  [dry-run] would run: go clean -cache (GOCACHE=$gocache_real, ~${gocache_mib} MiB)"
    fi
  else
    run_py prune-gocache "$gocache_real" "$gocache_age_hours" "$apply" "${BEX_LOCAL_CACHE_GC_NOW:-}"
  fi
fi

if [ "$gocache_only" = 0 ]; then
  echo ""
  echo "== Step D: Docker cache =="
  if command -v docker >/dev/null 2>&1; then
    docker system df || echo "local-cache-gc: warning: docker system df failed (is Docker running?)" >&2
    if [ "$docker_prune" = 1 ]; then
      if [ "$apply" = 1 ]; then
        echo "  running: docker builder prune -f --filter \"until=48h\""
        docker builder prune -f --filter "until=48h"
        echo "  running: docker image prune -f --filter \"until=72h\""
        docker image prune -f --filter "until=72h"
      else
        echo "  [dry-run] would run: docker builder prune -f --filter \"until=48h\""
        echo "  [dry-run] would run: docker image prune -f --filter \"until=72h\""
      fi
    else
      echo "Docker prune skipped (pass --apply --docker-prune to prune builder cache >48h and dangling images >72h)"
    fi
  else
    echo "docker not found; skipping"
  fi

  echo ""
  echo "== Step E: Control planes left by operator tests =="
  if [ "$apply" = 1 ]; then
    python3 -B "$root/scripts/envtest_procs.py" leftovers --apply || echo "local-cache-gc: warning: a leftover control plane could not be ended" >&2
  else
    python3 -B "$root/scripts/envtest_procs.py" leftovers || echo "local-cache-gc: warning: could not list leftover control planes" >&2
  fi
fi

if [ "$apply" = 0 ]; then
  echo ""
  echo "local-cache-gc: dry-run complete (no changes made; pass --apply to execute)"
fi
