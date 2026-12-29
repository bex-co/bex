#!/usr/bin/env bash
# Hermetic tests for scripts/ops/restore-loki.sh. The bucket is a directory,
# age and kubectl are stand-ins, and the fixture objects are packed by the
# backup's own pack.py, so a format change on either side fails here.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(cd "$HERE/../.." && pwd)"
TMP="$(mktemp -d "${TMPDIR:-/tmp}/bex-loki-restore-test.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT
FAKE="$TMP/bin"
OBJECTS="$TMP/bucket/loki-logs"
mkdir -p "$FAKE" "$OBJECTS"

pass=0
fail() { echo "not ok: $*" >&2; exit 1; }
ok() { pass=$((pass + 1)); echo "ok $pass - $*"; }

# aws: list and fetch the prefix from the bucket, recording which key asked.
# The object whose name holds $TEST_LOST does not arrive, and the copy exits 1.
cat >"$FAKE/aws" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s %s\n' "$AWS_ACCESS_KEY_ID" "$*" >>"$TEST_CALLS"
case " $* " in
  *" s3api list-objects-v2 "*)
    keys="$(cd "$TEST_BUCKET" && find loki-logs -type f | sort | tr '\n' '\t')"
    printf '%s\n' "${keys:-None}" ;;
  *" s3 cp "*" --recursive "*)
    status=0
    for object in "$TEST_BUCKET"/loki-logs/*; do
      if [ -n "${TEST_LOST:-}" ] && [[ "$object" == *"$TEST_LOST"* ]]; then status=1; else cp "$object" "${!#}/"; fi
    done
    exit "$status" ;;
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
# kubectl: Loki runs on node n1, and an exec in the pod beside it runs here,
# with $TEST_VOLUME in place of /data.
cat >"$FAKE/kubectl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "${*:1:5}" >>"$TEST_KUBECTL"
case " $* " in
  *" get pod loki-0 "*)
    [ -z "${TEST_NO_LOKI:-}" ] || { echo 'pods "loki-0" not found' >&2; exit 1; }
    echo '{"spec":{"nodeName":"n1","securityContext":{"runAsUser":10001},"volumes":[{"name":"tmp"},{"name":"storage","persistentVolumeClaim":{"claimName":"storage-loki-0"}}]}}' ;;
  *" create -f - "*) cat >"$TEST_POD" ;;
  *" exec -i "*)
    while [ "$1" != -- ]; do shift; done
    shift
    set -- "${@:1:$#-1}" "$TEST_VOLUME"
    exec "$@" ;;
esac
EOF
chmod +x "$FAKE"/*

export PATH="$FAKE:$PATH" TEST_BUCKET="$TMP/bucket" TEST_CALLS="$TMP/calls" TEST_KUBECTL="$TMP/kubectl"
export TEST_VOLUME="$TMP/volume" TEST_POD="$TMP/pod.yaml" TMPDIR="$TMP"
export RESTORE_SKIP_DOTENV=1 TF_STATE_BUCKET=fixture TF_STATE_ENDPOINT=https://s3.invalid
export TF_STATE_ACCESS_KEY=root-id TF_STATE_SECRET_KEY=root-secret-value
export AGE_BACKUP_PRIVATE_KEY=AGE-SECRET-KEY-FIXTURE
READER=(BEX_BACKUP_READER_LOKI_ACCESS_KEY_ID=reader-id BEX_BACKUP_READER_LOKI_SECRET_ACCESS_KEY=reader-secret-value)

DAY=86400
# Noon UTC yesterday, whatever the time is now. The backup packs a chunk with
# its hour and an index file with the last hour of its day, so in a run at
# 23:xx UTC they would share an object, and the counts below would not hold.
NOW="$(($(date +%s) / DAY * DAY - DAY / 2))"
# store <days...>: a chunk and an index file, both that many days old.
store() {
  python3 - "$TMP/store" "$NOW" "$@" <<'PY'
import base64, gzip, os, sys
store, now = sys.argv[1], int(sys.argv[2])
def put(path, at, body):
    os.makedirs(os.path.dirname(f"{store}/{path}"), exist_ok=True)
    with open(f"{store}/{path}", "wb") as f:
        f.write(body)
    os.utime(f"{store}/{path}", (at, at))
for days in map(int, sys.argv[3:]):
    at = now - days * 86400
    name = base64.b64encode(b"%x:%x:abc" % ((at - 60) * 1000, at * 1000)).decode()
    put(f"chunks/fake/{days:04d}/{name}", at, os.urandom(4096))
    put(f"chunks/index/index_{at // 86400}/fake/{days:04d}-compactor.tsdb.gz", at, gzip.compress(os.urandom(512)))
PY
}
# seal <archive> <object> [identity]: puts an archive in the bucket, encrypted.
seal() { { echo "FAKEAGE ${3:-AGE-SECRET-KEY-FIXTURE}"; cat "$1"; } >"$OBJECTS/$2"; }
# back_up <now>: one run of the backup over the store.
back_up() {
  local out f
  out="$(mktemp -d)"
  (cd "$TMP/bucket" && find loki-logs -type f) >"$out/remote.txt"
  echo "this cluster" >"$out/ca.crt"
  python3 -I "$REPO/deploy/gitops/charts/loki-backup/pack.py" --data "$TMP/store" --cluster-ca "$out/ca.crt" \
    --remote "$out/remote.txt" --out "$out" --now "$1" >/dev/null
  for f in "$out"/packs/*; do seal "$f" "${f##*/}.age"; done
}
# The run of 39 days ago left objects that are past 30 days now.
store 40
back_up "$((NOW - 39 * DAY))"
store 10 5 2
back_up "$NOW"
echo "not a backup" >"$OBJECTS/notes.txt"

# run <args...>: runs the restore with the reader set; $rc and $out.
run() {
  : >"$TEST_CALLS"
  : >"$TEST_KUBECTL"
  rc=0
  out="$(env "${READER[@]}" "$HERE/restore-loki.sh" "$@" 2>&1)" || rc=$?
}
files() { (cd "$1" && find . -type f | LC_ALL=C sort); }
recent() { files "$TMP/store" | grep -v /0040; }
as_it_was() { # as_it_was <dir> <file>: the same bytes and the same time as in the store
  cmp -s "$1/$2" "$TMP/store/$2" && [ ! "$1/$2" -nt "$TMP/store/$2" ] && [ ! "$1/$2" -ot "$TMP/store/$2" ]
}

: >"$TEST_CALLS"
rc=0
out="$(env -u TF_STATE_ACCESS_KEY -u TF_STATE_SECRET_KEY "$HERE/restore-loki.sh" "$TMP/none" 2>&1)" || rc=$?
[ "$rc" != 0 ] && [[ "$out" == *BEX_BACKUP_READER_LOKI_ACCESS_KEY_ID* ]] && [ ! -s "$TEST_CALLS" ] || \
  fail "a restore with no read credential ran (exit $rc): $out"
ok "refuses to run with no read credential, before any bucket call"

run "$TMP/dest"
[ "$rc" = 0 ] && [ "$(files "$TMP/dest")" = "$(recent)" ] || fail "the restore (exit $rc): $out; $(files "$TMP/dest")"
while IFS= read -r file; do
  as_it_was "$TMP/dest" "$file" || fail "$file is not as it was"
done < <(recent)
ok "restores every file of the last 30 days as it was, its time included, and nothing older"

grep -q '^reader-id .* s3 cp ' "$TEST_CALLS" && ! grep -qv '^reader-id ' "$TEST_CALLS" || \
  fail "a bucket call used another key: $(cut -d' ' -f1 "$TEST_CALLS" | sort -u)"
[[ "$out" != *reader-secret-value* && "$out" != *root-secret-value* && "$out" != *AGE-SECRET-KEY* ]] || \
  fail "the output carries a credential"
[ -z "$(find "$TMP/dest/chunks" -perm -004)" ] || fail "others can read the restored logs"
[ -z "$(find "$TMP" -maxdepth 1 -name 'bex-loki-restore.*')" ] || fail "the restore left its working copy behind"
ok "reads with the reader over TF_STATE_*, prints no credential, and leaves no copy that others can read"

# A store that is not empty: a new cluster's Loki, with a file of its own and
# one of the backup's, whose content here shows whether it was replaced.
mine=chunks/fake/beef/bmV3
theirs="$(recent | grep /fake/0002/ | cut -c3-)"
mkdir -p "$TEST_VOLUME/${mine%/*}" "$TEST_VOLUME/${theirs%/*}"
echo "the new cluster's" >"$TEST_VOLUME/$mine"
echo "already here" >"$TEST_VOLUME/$theirs"
run --pod monitoring/loki-0
[ "$rc" = 0 ] && [ "$(cat "$TEST_VOLUME/$theirs")" = "already here" ] && \
  [ "$(cat "$TEST_VOLUME/$mine")" = "the new cluster's" ] && \
  [ "$(files "$TEST_VOLUME" | grep -v beef)" = "$(recent)" ] || fail "the restore into a store with files (exit $rc): $out"
ok "a restore into a store that is not empty keeps every file it has and adds the rest"

grep -q 'kubernetes.io/hostname: n1 }$' "$TEST_POD" && grep -q 'claimName: storage-loki-0 }$' "$TEST_POD" && \
  grep -q ' runAsUser: 10001$' "$TEST_POD" && grep -q ' image: python:.*@sha256:' "$TEST_POD" || \
  fail "the pod beside Loki: $(cat "$TEST_POD")"
[ "$(grep -c '^-n monitoring delete pod loki-0$' "$TEST_KUBECTL")" = 1 ] && \
  tail -n 1 "$TEST_KUBECTL" | grep -q '^-n monitoring delete pod loki-restore-' || \
  fail "Loki was not restarted, or the pod beside it stayed: $(cat "$TEST_KUBECTL")"
ok "the files go in through a pod on Loki's node, which is deleted, and Loki is restarted"

run --pod monitoring/loki-0
[ "$rc" = 0 ] && [[ "$out" == *"restored 0 file(s)"* ]] && grep -q 'delete pod loki-0$' "$TEST_KUBECTL" || \
  fail "a second restore (exit $rc): $out; $(cat "$TEST_KUBECTL")"
ok "a second restore changes no file, and restarts Loki in case the first was cut off before it"

rc=0
out="$(env "${READER[@]}" TEST_NO_LOKI=1 "$HERE/restore-loki.sh" --pod monitoring/loki-0 2>&1)" || rc=$?
[ "$rc" != 0 ] && [[ "$out" == *"Loki must be running"* ]] || fail "a restore with no Loki running (exit $rc): $out"
ok "says so when there is no running Loki to restore into"

# Of today's objects: one is lost on the way, one was encrypted to another key
# and one is cut short. Two more were made by someone else, to write outside
# the store and to put a link in it.
mv "$OBJECTS" "$TMP/whole"
cp -R "$TMP/whole" "$OBJECTS"
today=("$OBJECTS"/*_000?-0006_*)
lost="${today[0]##*/}" other="${today[1]##*/}" short="${today[2]##*/}"
tail -n +2 "$TMP/whole/$other" >"$TMP/other"
seal "$TMP/other" "$other" AGE-SECRET-KEY-OTHER
head -c "$(($(wc -c <"$TMP/whole/$short") * 6 / 10))" "$TMP/whole/$short" >"$OBJECTS/$short"
python3 - "$TMP/outside" "$TMP/link" <<'PY'
import io, sys, tarfile
with tarfile.open(sys.argv[1], "w:gz") as tar:
    info = tarfile.TarInfo("chunks/fake/../../../escaped")
    info.size = 4
    tar.addfile(info, io.BytesIO(b"evil"))
with tarfile.open(sys.argv[2], "w:gz") as tar:
    info = tarfile.TarInfo("chunks/fake/0a/bGluaw==")
    info.type, info.linkname = tarfile.SYMTYPE, "/etc/passwd"
    tar.addfile(info)
PY
hour="$(date -u +%Y%m%dT%HZ)"
outside="20991231T000000Z_0001-0002_${hour}_0123456789ab.tar.gz.age"
link="20991231T000000Z_0002-0002_${hour}_0123456789ab.tar.gz.age"
seal "$TMP/outside" "$outside"
seal "$TMP/link" "$link"
export TEST_LOST="$lost"
run "$TMP/a/b/partial"
unset TEST_LOST
[ "$rc" = 1 ] && [[ "$out" == *"5 object(s) failed"* ]] || fail "five bad objects (exit $rc): $out"
for object in "$lost" "$other" "$short" "$outside" "$link"; do
  [[ "$out" == *"error: $object was not restored whole"* ]] || fail "$object is not named: $out"
done
[ "$(files "$TMP/a/b/partial" | wc -l)" -eq 3 ] || fail "the three good objects were not restored: $(files "$TMP/a/b/partial")"
while IFS= read -r file; do
  as_it_was "$TMP/a/b/partial" "$file" || fail "$file is not whole"
done < <(files "$TMP/a/b/partial")
[ -z "$(find "$TMP" -name escaped)" ] && [ -z "$(find "$TMP/a" -type l)" ] || fail "an archive wrote outside the store, or a link into it"
ok "an object that is lost, does not decrypt, is cut short or holds anything but log files is named and left out"
mv "$OBJECTS" "$TMP/broken"
mv "$TMP/whole" "$OBJECTS"

# Two runs hold a file of the same name: the newer run's copy is the one kept.
echo "a later copy" >"$TMP/store/$theirs"
back_up "$((NOW + 2 * DAY))"
run "$TMP/newest"
[ "$rc" = 0 ] && [ "$(cat "$TMP/newest/$theirs")" = "a later copy" ] || fail "two copies of a file (exit $rc): $out"
ok "of two copies of a file, the newer run's is restored"

mv "$OBJECTS" "$TMP/moved"
mkdir "$OBJECTS"
run --pod monitoring/loki-0
[ "$rc" != 0 ] && [[ "$out" == *"no log backup of the last 30 days"* ]] && ! grep -q -e create -e delete "$TEST_KUBECTL" || \
  fail "an empty bucket (exit $rc): $out"
ok "an empty bucket is an error, and nothing in the cluster is touched"

echo "all $pass checks passed"
