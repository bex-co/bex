#!/usr/bin/env bash
# sign-image.test.sh — scripts/ops/sign-image.sh against stub cosign, syft,
# timeout and sleep: it signs the digest keyless, retries a failing call within
# its limits, and never attests an image whose signature failed.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

REF="ghcr.io/bex-co/bex-test@sha256:$(printf 'a%.0s' $(seq 64))"
mkdir "$tmp/bin"
# timeout LIMIT CMD…: logs the limit it was given, then runs the command.
cat >"$tmp/bin/timeout" <<'STUB'
#!/usr/bin/env bash
echo "timeout $1 $2 $3" >>"$STATE/calls"
shift
exec "$@"
STUB
cat >"$tmp/bin/sleep" <<'STUB'
#!/usr/bin/env bash
echo "sleep $*" >>"$STATE/calls"
STUB
# cosign and syft log their argv. FAIL_<NAME>=N fails a call's first N
# attempts (124, as timeout reports a hung call); NAME is sign, attest or syft.
cat >"$tmp/bin/cosign" <<'STUB'
#!/usr/bin/env bash
echo "cosign $*" >>"$STATE/calls"
var="FAIL_$(printf %s "$1" | tr a-z A-Z)"; n=$(($(cat "$STATE/n-$1" 2>/dev/null || echo 0) + 1)); echo "$n" >"$STATE/n-$1"
[ "$n" -gt "${!var:-0}" ] || exit 124
if [ "$1" = attest ]; then
  while [ "$1" != --predicate ]; do shift; done
  grep -q SPDX "$2" || { echo "attested predicate $2 is not the SBOM" >&2; exit 1; }
fi
STUB
cat >"$tmp/bin/syft" <<'STUB'
#!/usr/bin/env bash
echo "syft $*" >>"$STATE/calls"
n=$(($(cat "$STATE/n-syft" 2>/dev/null || echo 0) + 1)); echo "$n" >"$STATE/n-syft"
[ "$n" -gt "${FAIL_SYFT:-0}" ] || exit 1
[ "$2" = -o ] && printf '{"spdxVersion":"SPDX-2.3"}' >"${3#spdx-json=}"
STUB
chmod +x "$tmp/bin"/*

# run [ENV=VAL…] [-- ARGS…]: a fresh state dir, the script's exit code in $rc.
run() {
  export STATE="$tmp/state-$RANDOM$RANDOM"
  mkdir "$STATE"
  touch "$STATE/calls"
  local env=() args=("$REF")
  while [ $# -gt 0 ]; do
    [ "$1" = -- ] && { shift; args=("$@"); break; }
    env+=("$1"); shift
  done
  set +e
  env PATH="$tmp/bin:$PATH" RUNNER_TEMP="$tmp" ${env[@]+"${env[@]}"} \
    bash "$root/scripts/ops/sign-image.sh" ${args[@]+"${args[@]}"} >"$STATE/out" 2>&1
  rc=$?
  set -e
}
count() { grep -c "^$1" "$STATE/calls" || true; }

# The happy path: sign, SBOM, attest, each once, in that order, with
# deploy.yml's limits, keyless with the GitHub Actions identity, on the digest.
run
[ "$rc" -eq 0 ] || fail "clean run exited $rc: $(cat "$STATE/out")"
want="timeout 300 cosign sign
cosign sign --yes --oidc-provider=github-actions $REF
timeout 1200 syft $REF
syft $REF -o spdx-json=$tmp/sign-image."
[[ "$(head -4 "$STATE/calls")" == "$want"* ]] || fail "clean run's first calls: $(head -4 "$STATE/calls")"
grep -qE "^cosign attest --yes --oidc-provider=github-actions --type spdxjson --predicate $tmp/sign-image\.[^ ]+/sbom\.spdx\.json $REF\$" "$STATE/calls" \
  || fail "no keyless SBOM attestation of the digest: $(cat "$STATE/calls")"
grep -q '^timeout 300 cosign attest' "$STATE/calls" || fail "attest ran without its 300 s limit"
[ "$(wc -l <"$STATE/calls")" -eq 6 ] || fail "clean run made extra calls: $(cat "$STATE/calls")"
ls -d "$tmp"/sign-image.* >/dev/null 2>&1 && fail "the SBOM's work dir was left behind"

# Two failed signatures, then one that lands: the image is signed and attested.
run FAIL_SIGN=2
[ "$rc" -eq 0 ] || fail "sign after two failures exited $rc: $(cat "$STATE/out")"
[ "$(count 'cosign sign')" -eq 3 ] || fail "want 3 sign attempts, got $(count 'cosign sign')"
[ "$(count 'cosign attest')" -eq 1 ] || fail "want 1 attestation after the retried signature"
[ "$(grep '^sleep' "$STATE/calls" | tr '\n' ' ')" = "sleep 15 sleep 30 " ] || fail "backoff: $(grep '^sleep' "$STATE/calls")"
grep -q '::warning::attempt 2 of 3 failed: cosign sign' "$STATE/out" || fail "a failed attempt was not reported"

# Three failed signatures: non-zero, and no SBOM or attestation of an unsigned image.
run FAIL_SIGN=3
[ "$rc" -ne 0 ] || fail "three failed signatures exited 0"
[ "$(count 'cosign sign')" -eq 3 ] || fail "want 3 sign attempts, got $(count 'cosign sign')"
[ "$(count 'cosign attest')" -eq 0 ] || fail "attested an image whose signature failed"
[ "$(count 'syft')" -eq 0 ] || fail "built an SBOM for an image whose signature failed"
grep -q "::error::signing $REF failed" "$STATE/out" || fail "the signing failure was not reported: $(cat "$STATE/out")"

# The SBOM gets two attempts; two failures fail the run before any attestation.
run FAIL_SYFT=1
[ "$rc" -eq 0 ] && [ "$(count 'syft')" -eq 2 ] && [ "$(count 'cosign attest')" -eq 1 ] \
  || fail "one failed SBOM: rc $rc, $(count 'syft') syft, $(count 'cosign attest') attest"
run FAIL_SYFT=2
[ "$rc" -ne 0 ] && [ "$(count 'syft')" -eq 2 ] && [ "$(count 'cosign attest')" -eq 0 ] \
  || fail "two failed SBOMs: rc $rc, $(count 'syft') syft, $(count 'cosign attest') attest"

# The attestation gets three attempts like the signature.
run FAIL_ATTEST=2
[ "$rc" -eq 0 ] && [ "$(count 'cosign attest')" -eq 3 ] || fail "attest after two failures: rc $rc, $(count 'cosign attest') attempts"
run FAIL_ATTEST=3
[ "$rc" -ne 0 ] && [ "$(count 'cosign attest')" -eq 3 ] || fail "three failed attestations: rc $rc, $(count 'cosign attest') attempts"

# Only one digest ref is signed: a tag, a bare name, a short digest or a second
# ref is refused before any call.
for bad in "ghcr.io/bex-co/bex-test:latest" "ghcr.io/bex-co/bex-test" "ghcr.io/bex-co/bex-test@sha256:abc" \
  "ghcr.io/bex-co/bex-test@" ""; do
  run -- "$bad"
  [ "$rc" -eq 2 ] && [ ! -s "$STATE/calls" ] || fail "ref '$bad': rc $rc, calls $(cat "$STATE/calls")"
done
run -- "$REF" "$REF"
[ "$rc" -eq 2 ] && [ ! -s "$STATE/calls" ] || fail "two refs: rc $rc"

echo "PASS: sign-image"
