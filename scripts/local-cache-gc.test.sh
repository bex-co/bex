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
# local-cache-gc.test.sh — hermetic tests for scripts/local-cache-gc.sh
# (w36/m1123): verifies default dry-run safety, stale custom/orphaned worktree
# pruning, <8hex> warm-worktree and live-lock preservation, aged GOCACHE
# pruning, --gocache-full live-lock/active-go refusal, and opt-in
# --docker-prune without touching real host caches or Docker containers. The
# control planes it ends are scripts/test_envtest_procs.py's to test; here, that
# a dry run ends none.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
leftover=""
trap '[ -z "$leftover" ] || kill "$leftover" 2>/dev/null || true; rm -rf "$tmp"' EXIT

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# Fixed clock for deterministic age comparisons: 2026-12-15T01:00:00Z.
now=1797296400
old_wt=$((now - 72 * 3600))   # 72h old (> 48h default)
fresh_wt=$((now - 12 * 3600)) # 12h old (< 48h default)
old_go=$((now - 36 * 3600))   # 36h old (> 24h default)
fresh_go=$((now - 4 * 3600))  # 4h old (< 24h default)

set_mtime() { # <path> <epoch>
  python3 -B -c 'import os, sys; t = float(sys.argv[2]); os.utime(sys.argv[1], (t, t))' "$1" "$2"
}

# Build a temporary git repository and detached worktrees inside a fake
# XDG_CACHE_HOME/bex-ship-gates directory.
fake_home="$tmp/home"
fake_xdg="$tmp/xdg"
sg_dir="$fake_xdg/bex-ship-gates"
fake_gocache="$tmp/gocache"
# Under HOME: on macOS backend-test-deps.sh takes no other TMPDIR.
fake_tmp="$fake_home/tmpdir"
stub_bin="$tmp/bin"
repo="$tmp/repo"
mkdir -p "$fake_home" "$sg_dir" "$fake_gocache/aa" "$fake_gocache/bb" "$fake_tmp" "$stub_bin" "$repo"

git -C "$repo" init -q -b main
git -C "$repo" config user.email test@example.com
git -C "$repo" config user.name test
echo "hello" >"$repo/file.txt"
git -C "$repo" add file.txt
git -C "$repo" commit -q -m "init"

# 1. Default 8-hex warm worktree with live gitdir (old mtime, must be kept).
git -C "$repo" worktree add -q --detach "$sg_dir/deadbeef" HEAD
set_mtime "$sg_dir/deadbeef" "$old_wt"
set_mtime "$repo/.git/worktrees/deadbeef/HEAD" "$old_wt"

# 2. 8-hex worktree whose gitdir no longer exists (orphaned, >48h -> removed on --apply).
mkdir -p "$sg_dir/cafe1234"
printf 'gitdir: %s\n' "$tmp/deleted-clone/.git/worktrees/cafe1234" >"$sg_dir/cafe1234/.git"
echo "stale" >"$sg_dir/cafe1234/data.txt"
set_mtime "$sg_dir/cafe1234" "$old_wt"

# 3. Stale custom worktree registered in $repo with dead lock PID (>48h -> removed on --apply).
git -C "$repo" worktree add -q --detach "$sg_dir/custom-stale" HEAD
mkdir -p "$sg_dir/custom-stale.lock"
echo "99999999" >"$sg_dir/custom-stale.lock/pid"
set_mtime "$sg_dir/custom-stale" "$old_wt"
set_mtime "$repo/.git/worktrees/custom-stale/HEAD" "$old_wt"

# 4. Custom worktree whose top-level dir is >48h old, but gitdir HEAD was
#    updated 12h ago (recently checked out -> must be kept).
git -C "$repo" worktree add -q --detach "$sg_dir/custom-recent-head" HEAD
set_mtime "$sg_dir/custom-recent-head" "$old_wt"
set_mtime "$repo/.git/worktrees/custom-recent-head/HEAD" "$fresh_wt"

# 5. Fresh custom worktree (<48h -> must be kept).
mkdir -p "$sg_dir/custom-fresh"
echo "fresh" >"$sg_dir/custom-fresh/x"
set_mtime "$sg_dir/custom-fresh" "$fresh_wt"

# 6. Old custom worktree with a live lock PID ($$ -> must be kept).
mkdir -p "$sg_dir/custom-live-lock" "$sg_dir/custom-live-lock.lock"
echo "$$" >"$sg_dir/custom-live-lock.lock/pid"
set_mtime "$sg_dir/custom-live-lock" "$old_wt"

# 7. Adjacent suite cache dir and status/log files (never touched).
mkdir -p "$sg_dir/deadbeef.suites"
echo "suite" >"$sg_dir/deadbeef.suites/backend"
echo "state=passed" >"$sg_dir/deadbeef.status"
echo "log" >"$sg_dir/deadbeef.log"
set_mtime "$sg_dir/deadbeef.suites" "$old_wt"

# Populate fake GOCACHE (root trim.txt/README protected, aa/old aged, bb/fresh kept).
printf 'trim\n' >"$fake_gocache/trim.txt"
printf 'readme\n' >"$fake_gocache/README"
printf 'old-bytes\n' >"$fake_gocache/aa/old-artifact"
printf 'fresh-bytes\n' >"$fake_gocache/bb/fresh-artifact"
set_mtime "$fake_gocache/trim.txt" "$old_go"
set_mtime "$fake_gocache/README" "$old_go"
set_mtime "$fake_gocache/aa/old-artifact" "$old_go"
set_mtime "$fake_gocache/bb/fresh-artifact" "$fresh_go"

# Stub docker for Step A (dead + live + CAPD containers) and Step D.
mkdir -p "$tmp/live-root.lock" "$tmp/live-root" "$fake_tmp/bex-test-dead0001/bin" "$fake_tmp/bex-test-live0002/bin"
echo "$$" >"$tmp/live-root.lock/pid"
cat >"$tmp/docker-inspect.json" <<JSON
[
  {"Id":"c-dead","Name":"/bex-test-dead0001-postgres","Created":"2026-12-10T00:00:00Z","State":{"Status":"exited"},"Config":{"Labels":{"bex.test-deps":"1","bex.test-root":"$tmp/gone-root","bex.test-owner-pid":"99999999"}}},
  {"Id":"c-live","Name":"/bex-test-live0002-postgres","Created":"2026-12-10T00:00:00Z","State":{"Status":"running"},"Config":{"Labels":{"bex.test-deps":"1","bex.test-root":"$tmp/live-root","bex.test-owner-pid":"$$"}}},
  {"Id":"c-capd","Name":"/bex-control-plane","Created":"2026-12-01T00:00:00Z","State":{"Status":"exited"},"Config":{"Labels":{"io.x-k8s.kind.cluster":"bex"}}}
]
JSON
cat >"$stub_bin/docker" <<STUB
#!/bin/sh
echo "\$*" >>"$tmp/docker.log"
case "\$1" in
  ps) printf 'c-dead\nc-live\nc-capd\n' ;;
  inspect) cat "$tmp/docker-inspect.json" ;;
  rm) exit 0 ;;
  system) printf 'TYPE            TOTAL     ACTIVE    SIZE      RECLAIMABLE\nImages          10        2         1.5GB     800MB (53%%)\n' ;;
  builder|image) printf 'Total reclaimed space: 0B\n' ;;
esac
STUB

# Stub go so tests never touch the host's real GOCACHE.
cat >"$stub_bin/go" <<STUB
#!/bin/sh
echo "\$*" >>"$tmp/go.log"
case "\$1 \$2" in
  "env GOCACHE") printf '%s\n' "\${GOCACHE:-$fake_gocache}" ;;
  "clean -cache") rm -rf "\${GOCACHE:-$fake_gocache}/aa" "\${GOCACHE:-$fake_gocache}/bb" ;;
esac
STUB

# Stub ps so concurrent host builds never make --gocache-full tests flaky.
printf '  1 /sbin/init\n 42 bash\n 99 go version\n' >"$tmp/ps.out"
# The one control plane a test left is a process of our own, listed as pid 1's
# child: the host's real ones are never listed.
# Perl, because a macOS framework python3 runs itself again under its own name.
mkdir -p "$tmp/clone/lego/operator/internal/controller"
(cd "$tmp/clone/lego/operator/internal/controller" && exec -a ../../bin/k8s/1.37.0/etcd \
  perl -e 'sleep 300' -- --data-dir=/tmp/k8s_test_framework_1) &
leftover=$!
real_ps=$(command -v ps)
cat >"$stub_bin/ps" <<STUB
#!/bin/sh
case "\$*" in
  *ppid=*) "$real_ps" -ww -o pid=,ppid=,stat=,rss=,etime=,args= -p "$leftover" | awk '{ \$2 = 1; print }' ;;
  *) cat "$tmp/ps.out" ;;
esac
STUB
chmod +x "$stub_bin/docker" "$stub_bin/go" "$stub_bin/ps"

run_gc() {
  HOME="$fake_home" \
    XDG_CACHE_HOME="$fake_xdg" \
    GOCACHE="$fake_gocache" \
    TMPDIR="$fake_tmp" \
    BEX_TEST_GC_NOW="$now" \
    BEX_LOCAL_CACHE_GC_NOW="$now" \
    PATH="$stub_bin:$PATH" \
    bash "$root/scripts/local-cache-gc.sh" "$@" >"$tmp/out" 2>"$tmp/err"
}

# --- Test 1: default dry-run (and dry-run with --docker-prune) makes zero mutations ---
rm -f "$tmp/docker.log" "$tmp/go.log"
run_gc --docker-prune || fail "dry-run failed: $(cat "$tmp/out" "$tmp/err")"
grep -q 'local-cache-gc (dry-run)' "$tmp/out" || fail "missing dry-run banner: $(cat "$tmp/out")"
grep -q 'would remove 1 container(s) (1 kept)' "$tmp/out" || fail "unexpected Step A dry-run: $(cat "$tmp/out")"
grep -q 'would remove 2 (' "$tmp/out" || fail "unexpected Step B dry-run: $(cat "$tmp/out")"
grep -q 'would remove 1 aged file(s)' "$tmp/out" || fail "unexpected Step C dry-run: $(cat "$tmp/out")"
grep -q '\[dry-run\] would run: docker builder prune -f --filter "until=48h"' "$tmp/out" || fail "missing Step D dry-run builder line: $(cat "$tmp/out")"
grep -q '\[dry-run\] would run: docker image prune -f --filter "until=72h"' "$tmp/out" || fail "missing Step D dry-run image line: $(cat "$tmp/out")"
grep -q '^rm ' "$tmp/docker.log" && fail "dry-run called docker rm: $(cat "$tmp/docker.log")"
grep -qE '^(builder|image) prune' "$tmp/docker.log" && fail "dry-run pruned Docker: $(cat "$tmp/docker.log")"
grep -q '^clean ' "$tmp/go.log" && fail "dry-run ran go clean: $(cat "$tmp/go.log")"
[ -d "$sg_dir/cafe1234" ] && [ -d "$sg_dir/custom-stale" ] || fail "dry-run deleted worktrees"
[ -f "$fake_gocache/aa/old-artifact" ] || fail "dry-run deleted GOCACHE file"
[ -d "$fake_tmp/bex-test-dead0001" ] || fail "dry-run deleted shim dir"
grep -q "\[dry-run\] would end etcd pid $leftover (.* from .*/clone)" "$tmp/out" || fail "Step E did not list the leftover etcd: $(cat "$tmp/out" "$tmp/err")"
kill -0 "$leftover" || fail "dry-run ended the leftover etcd"

# --- Test 1b: --apply --gocache-only removes aged GOCACHE files and touches nothing else ---
rm -f "$tmp/docker.log" "$tmp/go.log"
cp -p "$fake_gocache/aa/old-artifact" "$tmp/old-artifact"
run_gc --apply --gocache-only || fail "--gocache-only failed: $(cat "$tmp/out" "$tmp/err")"
[ ! -e "$fake_gocache/aa/old-artifact" ] || fail "--gocache-only did not remove the aged GOCACHE file"
[ -f "$fake_gocache/bb/fresh-artifact" ] || fail "--gocache-only removed a fresh GOCACHE file"
[ ! -e "$tmp/docker.log" ] || fail "--gocache-only called docker: $(cat "$tmp/docker.log")"
if [ -e "$tmp/go.log" ] && grep -q '^clean ' "$tmp/go.log"; then fail "--gocache-only ran go clean"; fi
[ -d "$sg_dir/cafe1234" ] && [ -d "$sg_dir/custom-stale" ] || fail "--gocache-only deleted worktrees"
[ -d "$fake_tmp/bex-test-dead0001" ] || fail "--gocache-only deleted shim dir"
kill -0 "$leftover" || fail "--gocache-only ended the leftover etcd"
cp -p "$tmp/old-artifact" "$fake_gocache/aa/old-artifact"
for other in --gocache-full --docker-prune; do
  rc=0
  run_gc --apply --gocache-only "$other" || rc=$?
  [ "$rc" -eq 2 ] || fail "--gocache-only $other should exit 2, got $rc"
done

# --- Test 2: --apply cleans dead stacks, stale custom/orphaned worktrees, and aged GOCACHE only ---
rm -f "$tmp/docker.log" "$tmp/go.log"
run_gc --apply || fail "--apply failed: $(cat "$tmp/out" "$tmp/err")"
grep -q 'local-cache-gc (apply)' "$tmp/out" || fail "missing apply banner: $(cat "$tmp/out")"
grep -q '^rm -f -v bex-test-dead0001-postgres$' "$tmp/docker.log" || fail "Step A did not remove dead stack: $(cat "$tmp/docker.log")"
grep -q 'bex-test-live0002\|bex-control-plane' "$tmp/docker.log" && fail "Step A touched live/CAPD container: $(cat "$tmp/docker.log")"
grep -qE '^(builder|image) prune' "$tmp/docker.log" && fail "--apply without --docker-prune ran Docker prune: $(cat "$tmp/docker.log")"
grep -q '^clean ' "$tmp/go.log" && fail "--apply without --gocache-full ran go clean: $(cat "$tmp/go.log")"
[ ! -e "$fake_tmp/bex-test-dead0001" ] || fail "Step A did not remove dead shim dir"
[ -d "$fake_tmp/bex-test-live0002" ] || fail "Step A removed live shim dir"
grep -q "envtest control planes: ended 1, 0 kept" "$tmp/out" || fail "Step E did not end the leftover etcd: $(cat "$tmp/out" "$tmp/err")"
if wait "$leftover"; then fail "the leftover etcd was not ended by a signal"; fi
leftover=""

# Worktree assertions: stale custom + orphaned 8-hex removed; warm, recent-head, fresh, live-lock, suites/status/log kept.
[ ! -e "$sg_dir/cafe1234" ] || fail "--apply did not remove orphaned 8-hex worktree"
[ ! -e "$sg_dir/custom-stale" ] || fail "--apply did not remove stale custom worktree"
[ ! -e "$sg_dir/custom-stale.lock" ] || fail "--apply did not remove stale custom dead lock dir"
if git -C "$repo" worktree list --porcelain | grep -q "custom-stale"; then
  fail "git worktree list still references removed custom-stale"
fi
for kept in deadbeef custom-recent-head custom-fresh custom-live-lock deadbeef.suites deadbeef.status deadbeef.log; do
  [ -e "$sg_dir/$kept" ] || fail "--apply removed preserved entry $kept"
done

# GOCACHE assertions: old artifact removed; trim.txt, README, fresh artifact kept.
[ ! -e "$fake_gocache/aa/old-artifact" ] || fail "--apply did not remove aged GOCACHE file"
for kept in trim.txt README bb/fresh-artifact; do
  [ -f "$fake_gocache/$kept" ] || fail "--apply removed preserved GOCACHE file $kept"
done

# --- Test 3: --apply --docker-prune runs scoped builder/image prune only (never --all/volume) ---
rm -f "$tmp/docker.log" "$tmp/go.log"
run_gc --apply --docker-prune || fail "--apply --docker-prune failed: $(cat "$tmp/out" "$tmp/err")"
grep -qxF 'builder prune -f --filter until=48h' "$tmp/docker.log" || fail "missing builder prune call: $(cat "$tmp/docker.log")"
grep -qxF 'image prune -f --filter until=72h' "$tmp/docker.log" || fail "missing image prune call: $(cat "$tmp/docker.log")"
grep -qE -- '--all|volume prune|container prune|system prune' "$tmp/docker.log" && fail "unsafe Docker prune command: $(cat "$tmp/docker.log")"

# --- Test 4: --gocache-full refuses when a live ship-gates lock exists ---
rm -f "$tmp/go.log"
if run_gc --apply --gocache-full; then
  fail "--gocache-full succeeded while custom-live-lock.lock/pid was alive"
fi
grep -q 'refusing --gocache-full' "$tmp/err" || fail "missing refusal message for live lock: $(cat "$tmp/err")"
grep -q 'custom-live-lock.lock/pid' "$tmp/err" || fail "refusal did not name live lock: $(cat "$tmp/err")"
[ ! -e "$tmp/go.log" ] || ! grep -q '^clean ' "$tmp/go.log" || fail "go clean ran despite live lock"

# Remove the live lock, then verify active go build/test processes also block --gocache-full.
rm -rf "$sg_dir/custom-live-lock.lock"

# 4a: plain `go test`
printf '  1 /sbin/init\n 555 /usr/local/go/bin/go test ./...\n' >"$tmp/ps.out"
rm -f "$tmp/go.log"
if run_gc --apply --gocache-full; then
  fail "--gocache-full succeeded while go test was running"
fi
grep -q 'active go process pid 555' "$tmp/err" || fail "missing active go test blocker: $(cat "$tmp/err")"
[ ! -e "$tmp/go.log" ] || ! grep -q '^clean ' "$tmp/go.log" || fail "go clean ran despite active go test"

# 4b: `go -C <dir> build`
printf '  1 /sbin/init\n 556 go -C /tmp/work build ./...\n' >"$tmp/ps.out"
rm -f "$tmp/go.log"
if run_gc --apply --gocache-full; then
  fail "--gocache-full succeeded while go -C build was running"
fi
grep -q 'active go process pid 556' "$tmp/err" || fail "missing active go -C build blocker: $(cat "$tmp/err")"

# 4c: idle host (only `go version`) allows dry-run and --apply --gocache-full.
printf '  1 /sbin/init\n 42 bash\n 99 go version\n' >"$tmp/ps.out"
rm -f "$tmp/go.log"
run_gc --gocache-full || fail "dry-run --gocache-full failed when idle: $(cat "$tmp/out" "$tmp/err")"
grep -q '\[dry-run\] would run: go clean -cache' "$tmp/out" || fail "missing dry-run go clean line: $(cat "$tmp/out")"
grep -q '^clean ' "$tmp/go.log" && fail "dry-run --gocache-full ran go clean"

rm -f "$tmp/go.log"
run_gc --apply --gocache-full || fail "--apply --gocache-full failed when idle: $(cat "$tmp/out" "$tmp/err")"
grep -qxF 'clean -cache' "$tmp/go.log" || fail "--apply --gocache-full did not run go clean -cache: $(cat "$tmp/go.log")"

# --- Test 5: option validation & unsafe GOCACHE refusal ---
rc=0
run_gc --worktree-age-hours abc || rc=$?
[ "$rc" -eq 2 ] || fail "invalid --worktree-age-hours should exit 2, got $rc"
rc=0
run_gc --bogus || rc=$?
[ "$rc" -eq 2 ] || fail "unknown option should exit 2, got $rc"
if GOCACHE="$fake_home" HOME="$fake_home" XDG_CACHE_HOME="$fake_xdg" PATH="$stub_bin:$PATH" bash "$root/scripts/local-cache-gc.sh" >"$tmp/out" 2>"$tmp/err"; then
  fail "unsafe GOCACHE=\$HOME was accepted"
fi
grep -q 'refusing unsafe GOCACHE path' "$tmp/err" || fail "missing unsafe GOCACHE error: $(cat "$tmp/err")"

echo "local-cache-gc.test: ok"
