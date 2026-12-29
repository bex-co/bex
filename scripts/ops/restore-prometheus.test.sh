#!/usr/bin/env bash
# Hermetic tests for scripts/ops/restore-prometheus.sh. The bucket is a
# directory, age and kubectl are stand-ins, and the fixture archives are packed
# by the backup's own blocks.py, so a format change on either side fails here.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(cd "$HERE/../.." && pwd)"
TMP="$(mktemp -d "${TMPDIR:-/tmp}/bex-prometheus-restore-test.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT
FAKE="$TMP/bin"
BUCKET="$TMP/bucket"
mkdir -p "$FAKE" "$BUCKET/prometheus-blocks"

pass=0
fail() { echo "not ok: $*" >&2; exit 1; }
ok() { pass=$((pass + 1)); echo "ok $pass - $*"; }

# aws: list and fetch from $BUCKET, recording which key asked.
cat >"$FAKE/aws" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s %s\n' "$AWS_ACCESS_KEY_ID" "$*" >>"$TEST_CALLS"
case " $* " in
  *" s3api list-objects-v2 "*)
    keys="$(cd "$TEST_BUCKET" && find prometheus-blocks -type f | sort | tr '\n' '\t')"
    printf '%s\n' "${keys:-None}" ;;
  *" s3 cp "*)
    uri="${*: -2:1}"
    cp "$TEST_BUCKET/${uri#s3://*/}" "${!#}" ;;
  *) exit 1 ;;
esac
EOF
# age: an object is "FAKEAGE <identity>" and then its plaintext. It decrypts
# only with that identity in the key file.
cat >"$FAKE/age" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
out="" in="" identity=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -d) shift ;;
    -i) identity="$2"; shift 2 ;;
    -o) out="$2"; shift 2 ;;
    *) in="$1"; shift ;;
  esac
done
header="$(head -n 1 "$in")"
[ "${header%% *}" = FAKEAGE ] && grep -Fxq "${header#FAKEAGE }" "$identity" || exit 1
tail -n +2 "$in" >"$out"
EOF
# kubectl: runs the command after -- here, so --data names a local directory.
cat >"$FAKE/kubectl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >>"$TEST_KUBECTL"
while [ "$1" != -- ]; do shift; done
shift
exec "$@"
EOF
# python3: as the real one, and when $TEST_KILL_ULID names the block an
# extraction just unpacked, kills the restore before it can rename the block.
REAL_PYTHON="$(command -v python3)"
cat >"$FAKE/python3" <<EOF
#!/usr/bin/env bash
rc=0
"$REAL_PYTHON" "\$@" || rc=\$?
if [ -n "\${TEST_KILL_ULID:-}" ] && [[ "\$*" == *tarfile.open*"\$TEST_KILL_ULID"* ]]; then
  kill -KILL "\$PPID"
fi
exit "\$rc"
EOF
chmod +x "$FAKE"/*

export PATH="$FAKE:$PATH" TEST_BUCKET="$BUCKET" TEST_CALLS="$TMP/calls" TEST_KUBECTL="$TMP/kubectl"
export RESTORE_SKIP_DOTENV=1 TF_STATE_BUCKET=fixture TF_STATE_ENDPOINT=https://s3.invalid
export TF_STATE_ACCESS_KEY=root-id TF_STATE_SECRET_KEY=root-secret-value
export AGE_BACKUP_PRIVATE_KEY=AGE-SECRET-KEY-FIXTURE
READER=(BEX_BACKUP_READER_PROMETHEUS_ACCESS_KEY_ID=reader-id BEX_BACKUP_READER_PROMETHEUS_SECRET_ACCESS_KEY=reader-secret-value)

# Fixture blocks, by maxTime: OLD 40 days ago, B1 10, B2 5, BAD 3 (encrypted
# to another key), TRUNC 2 (cut short) and KILL 1. Each has a 256 KiB chunk.
NOW_MS="$(( $(date +%s) * 1000 ))"
OLD=01MA0000000000000000000001 B1=01MA0000000000000000000002 B2=01MA0000000000000000000003
BAD=01MA0000000000000000000004 TRUNC=01MA0000000000000000000005 KILL=01MA0000000000000000000006
"$REAL_PYTHON" - "$TMP/data" "$NOW_MS" "$OLD:40" "$B1:10" "$B2:5" "$BAD:3" "$TRUNC:2" "$KILL:1" <<'PY'
import json, os, sys
data, now = sys.argv[1], int(sys.argv[2])
for spec in sys.argv[3:]:
    ulid, days = spec.split(":")
    hi = now - int(days) * 86_400_000
    os.makedirs(f"{data}/{ulid}/chunks")
    meta = {"ulid": ulid, "minTime": hi - 7_200_000, "maxTime": hi, "version": 1,
            "compaction": {"level": 1, "sources": [ulid]}}
    json.dump(meta, open(f"{data}/{ulid}/meta.json", "w"))
    open(f"{data}/{ulid}/index", "wb").write(os.urandom(4096))
    open(f"{data}/{ulid}/chunks/000001", "wb").write(os.urandom(262144))
PY
: >"$TMP/none"
"$REAL_PYTHON" -I "$REPO/deploy/gitops/charts/prometheus-backup/blocks.py" --data "$TMP/data" \
  --remote "$TMP/none" --out "$TMP/packed" --now-ms "$NOW_MS" --retention-ms 9999999999999 >/dev/null
for f in "$TMP"/packed/blocks/*.tar.gz; do
  name="${f##*/}"
  case "$name" in
    "$OLD"_*) cp "$f" "$BUCKET/prometheus-blocks/$name" ;;
    "$BAD"_*) { echo "FAKEAGE AGE-SECRET-KEY-OTHER"; cat "$f"; } >"$BUCKET/prometheus-blocks/$name.age" ;;
    "$TRUNC"_*) head -c "$(( $(wc -c <"$f") * 7 / 10 ))" "$f" >"$BUCKET/prometheus-blocks/$name" ;;
    *) { echo "FAKEAGE AGE-SECRET-KEY-FIXTURE"; cat "$f"; } >"$BUCKET/prometheus-blocks/$name.age" ;;
  esac
done
# EVIL carries a link, ALIEN's meta.json names another block, DOTDOT a file
# named <ulid>/../escaped and ABS one named <ulid>/$TMP/abs-escaped.
EVIL=01MA0000000000000000000007 ALIEN=01MA0000000000000000000008
DOTDOT=01MA0000000000000000000009 ABS=01MA000000000000000000000A
"$REAL_PYTHON" - "$BUCKET/prometheus-blocks" "$NOW_MS" "$EVIL" "$ALIEN" "$DOTDOT" "$ABS" "$TMP/abs-escaped" <<'PY'
import io, json, sys, tarfile
out, now, evil, alien, dotdot, absolute, escaped = sys.argv[1], int(sys.argv[2]), *sys.argv[3:]
def archive(ulid, days, meta_ulid, extra=None):
    hi = now - days * 86_400_000
    with tarfile.open(f"{out}/{ulid}_{hi - 7_200_000}_{hi}_{ulid}.tar.gz", "w:gz") as tar:
        body = json.dumps({"ulid": meta_ulid}).encode()
        info = tarfile.TarInfo(f"{ulid}/meta.json")
        info.size = len(body)
        tar.addfile(info, io.BytesIO(body))
        if extra:
            tar.addfile(extra, io.BytesIO(b"x") if extra.isfile() else None)
def member(name, link=None):
    info = tarfile.TarInfo(name)
    if link:
        info.type, info.linkname = tarfile.SYMTYPE, link
    else:
        info.size = 1
    return info
archive(evil, 4, evil, member(f"{evil}/index", link="meta.json"))
archive(alien, 7, evil)
archive(dotdot, 6, dotdot, member(f"{dotdot}/../escaped"))
archive(absolute, 8, absolute, member(f"{absolute}/{escaped}"))
PY

# A stand-in for a python3 whose tarfile has no extraction filter, as macOS's
# own 3.9 has none: on a newer one, sitecustomize takes the filter away.
NO_FILTER="$TMP/no-data-filter"
mkdir "$NO_FILTER"
cat >"$NO_FILTER/sitecustomize.py" <<'PY'
import tarfile
if hasattr(tarfile, "data_filter"):
    del tarfile.data_filter
    def no_filter(method):
        def call(self, *args, numeric_owner=False):
            return method(self, *args, numeric_owner=numeric_owner)
        return call
    tarfile.TarFile.extract = no_filter(tarfile.TarFile.extract)
    tarfile.TarFile.extractall = no_filter(tarfile.TarFile.extractall)
PY
PYTHONPATH="$NO_FILTER" "$REAL_PYTHON" -c 'import sys, tarfile; sys.exit(hasattr(tarfile, "data_filter"))' || \
  fail "the stand-in's tarfile still has data_filter"
touch "$BUCKET/prometheus-blocks/notes.txt"

# run <args...>: runs the restore with the reader set; $rc and $out.
run() {
  : >"$TEST_CALLS"
  : >"$TEST_KUBECTL"
  rc=0
  out="$(env "${READER[@]}" "$HERE/restore-prometheus.sh" "$@" 2>&1)" || rc=$?
}
whole() { # whole <dir> <ulid>: the block is there and matches its source
  [ -f "$1/$2/meta.json" ] && cmp -s "$1/$2/chunks/000001" "$TMP/data/$2/chunks/000001"
}
refused() { # refused <dir> <ulid>...: $out names each block as not whole, and <dir> holds none of it
  local dir="$1" ulid
  shift
  for ulid in "$@"; do
    [[ "$out" == *"error: $ulid: the archive is not a whole block"* ]] && [ ! -e "$dir/$ulid" ] && \
      [ ! -e "$dir/$ulid.tmp-for-creation" ] || return 1
  done
}

rc=0
out="$(env -u TF_STATE_ACCESS_KEY -u TF_STATE_SECRET_KEY "$HERE/restore-prometheus.sh" "$TMP/none-dest" 2>&1)" || rc=$?
[ "$rc" != 0 ] && [[ "$out" == *BEX_BACKUP_READER_PROMETHEUS_ACCESS_KEY_ID* ]] && [ ! -s "$TEST_CALLS" ] || \
  fail "a restore with no read credential ran (exit $rc): $out"
ok "refuses to run with no read credential, before any bucket call"

DEST="$TMP/dest"
run "$DEST"
whole "$DEST" "$B1" && whole "$DEST" "$B2" || fail "B1 and B2 were not restored: $out"
[ ! -e "$DEST/$OLD" ] || fail "a block older than 30 days was restored by default"
ok "restores the last 30 days' blocks, encrypted and plain, and leaves older ones out"

[ "$rc" = 1 ] && [[ "$out" == *"error: $BAD: decryption failed"* ]] && [ ! -e "$DEST/$BAD" ] || \
  fail "the block that does not decrypt (exit $rc): $out"
ok "a block that does not decrypt is named and left out, and the run exits 1"

refused "$DEST" "$TRUNC" || fail "the cut-short block: $out; $(ls "$DEST")"
ok "a cut-short archive is named and leaves nothing behind"

refused "$DEST" "$EVIL" "$ALIEN" || fail "the link and the other block's meta.json: $out"
ok "an archive holding a link, or whose meta.json names another block, is refused"

refused "$DEST" "$DOTDOT" "$ABS" && [ ! -e "$DEST/escaped" ] && [ ! -e "$TMP/abs-escaped" ] || \
  fail "a member named with .. or an absolute path: $out; $(ls "$DEST")"
ok "an archive with a member named with .. or by an absolute path is refused, and nothing lands outside the block"

grep -q '^reader-id .* s3 cp ' "$TEST_CALLS" && ! grep -qv '^reader-id ' "$TEST_CALLS" || \
  fail "a bucket call used another key: $(cut -d' ' -f1 "$TEST_CALLS" | sort -u)"
[[ "$out" != *reader-secret-value* && "$out" != *root-secret-value* && "$out" != *AGE-SECRET-KEY* ]] || \
  fail "the output carries a credential"
ok "every bucket call uses the reader over TF_STATE_*, and no credential is printed"

NF="$TMP/no-filter"
rc=0
out="$(env "${READER[@]}" PYTHONPATH="$NO_FILTER" "$HERE/restore-prometheus.sh" "$NF" 2>&1)" || rc=$?
[ "$rc" = 1 ] && whole "$NF" "$B1" && whole "$NF" "$B2" && refused "$NF" "$TRUNC" "$EVIL" "$ALIEN" "$DOTDOT" "$ABS" && \
  [ ! -e "$NF/escaped" ] && [ ! -e "$TMP/abs-escaped" ] || \
  fail "the restore on a python3 with no extraction filter (exit $rc): $out; $(ls "$NF")"
ok "on a python3 whose tarfile has no extraction filter, the same blocks are restored and the same archives refused"

rm "$BUCKET"/prometheus-blocks/"$BAD"_* "$BUCKET"/prometheus-blocks/"$TRUNC"_* \
  "$BUCKET"/prometheus-blocks/"$EVIL"_* "$BUCKET"/prometheus-blocks/"$ALIEN"_* \
  "$BUCKET"/prometheus-blocks/"$DOTDOT"_* "$BUCKET"/prometheus-blocks/"$ABS"_*
run "$DEST"
[ "$rc" = 0 ] && [[ "$out" == *"restored 0 block(s); 0 failed"* ]] && ! grep -q ' s3 cp ' "$TEST_CALLS" || \
  fail "a second run (exit $rc): $out"
ok "a second run downloads nothing and exits 0"

run "$TMP/since" --since "$("$REAL_PYTHON" -c 'import datetime as d; print((d.datetime.now(d.timezone.utc) - d.timedelta(days=41)).strftime("%Y-%m-%dT%H:%M:%SZ"))')"
whole "$TMP/since" "$OLD" && whole "$TMP/since" "$B1" || fail "--since 41 days ago: $out"
run "$TMP/since6" --since "$("$REAL_PYTHON" -c 'import datetime as d; print((d.datetime.now(d.timezone.utc) - d.timedelta(days=6)).strftime("%Y-%m-%dT%H:%M:%S+00:00"))')"
whole "$TMP/since6" "$B2" && [ ! -e "$TMP/since6/$B1" ] || fail "--since 6 days ago: $out"
ok "--since moves the cutoff both ways"

# Killed after unpacking KILL, the newest, and before its rename: a server must
# not find a partial block under its final name. The next run replaces it.
KILLED="$TMP/killed"
rc=0
{ env "${READER[@]}" TEST_KILL_ULID="$KILL" "$HERE/restore-prometheus.sh" "$KILLED" >/dev/null 2>&1; } 2>/dev/null || rc=$?
[ "$rc" != 0 ] && [ ! -e "$KILLED/$KILL" ] && [ -d "$KILLED/$KILL.tmp-for-creation" ] || \
  fail "a restore killed mid-block (exit $rc) left: $(ls "$KILLED")"
run "$KILLED"
[ "$rc" = 0 ] && whole "$KILLED" "$KILL" && [ ! -e "$KILLED/$KILL.tmp-for-creation" ] || \
  fail "the run after the kill (exit $rc): $out"
ok "a block appears under its own name only when whole, and a killed run's leftover is replaced"

POD_DATA="$TMP/pod-data"
mkdir -p "$POD_DATA/$B1"
run --pod monitoring/deploy/prometheus-server --container prometheus-server --data "$POD_DATA"
[ "$rc" = 0 ] && whole "$POD_DATA" "$B2" && whole "$POD_DATA" "$KILL" && [ -z "$(ls -A "$POD_DATA/$B1")" ] || \
  fail "the pod restore (exit $rc): $out"
grep -q -- '^-n monitoring exec -i deploy/prometheus-server -c prometheus-server -- sh -c ' "$TEST_KUBECTL" || \
  fail "the pod restore did not write through the server's pod: $(cat "$TEST_KUBECTL")"
ok "--pod restores through the server's pod and skips the blocks it holds"

echo "all $pass checks passed"
