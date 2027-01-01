#!/usr/bin/env bash
# Self-test for scripts/verify-build-isolation.sh: a deny passes only on a
# refusal it was given. A stub kubectl stands in for the cluster and runs what a
# Pod is asked to run with a Pod's own nc and skopeo, which answer as the real
# ones did on 2026-12-31: netshoot v0.14's OpenBSD nc, and skopeo v1.22.2
# against Zot v2.1.22. No cluster and no network.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="${SCRIPT:-$here/verify-build-isolation.sh}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/pod"

NETWORK_DENIES="deny-cloud-metadata
deny-cross-workspace
deny-kubelet
deny-kubernetes-api
deny-platform-service
deny-real-platform-api"
DENIES="$NETWORK_DENIES
deny-other-registry-repository
deny-tampered-tenant-image
deny-unsigned-tenant-image"

cat >"$tmp/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
# CASE is how the calls that must be refused go: held, open, lost (the call
# says nothing of its own), unresolved (no name resolves) or other-missing
# (every boundary holds but the registry's, and OTHER_IMAGE does not exist).
lost() {
  echo "error: unable to upgrade connection: i/o timeout" >&2
  exit 1
}
args=" $* "
case "$args" in
  *" exec "*)
    case "$args" in
      *"m59-source-"*"zot.bex-registry.svc"* | *"m59-source-"*" same."*) ;;
      *"m59-source-"*" nc "* | *other-app*)
        [ "$CASE" != lost ] || lost
        export REFUSED=1
        ;;
    esac
    while [ "$1" != -- ]; do shift; done
    shift
    PATH="$PODBIN:$PATH" exec "$@"
    ;;
  *" create --dry-run=server "*)
    image="$(sed -n 's/^ *image: //p')"
    case "$image" in */unsigned* | */tampered*) ;; *) exit 0 ;; esac
    case "$CASE" in
      open) ;;
      lost) lost ;;
      *)
        echo "Error from server (Forbidden): error when creating \"STDIN\": admission webhook \"vpod.kb.io\" denied the request: image \"$image\" failed cosign signature verification: no matching signatures" >&2
        exit 1
        ;;
    esac
    ;;
  *" apply "*) cat >/dev/null ;;
  *" get job "*" -o json "*)
    echo '{"status":{"conditions":[{"type":"Complete","status":"True"}]},"spec":{"template":{"spec":{
      "automountServiceAccountToken":false,"hostUsers":false,"nodeSelector":{"bex.co/pool":"tenant"},
      "initContainers":[{"name":"clone"},{"name":"buildkit"},{"name":"push"}],"containers":[{"name":"sign"}]}}}}'
    ;;
  *" get validatingwebhookconfiguration "*)
    echo '{"webhooks":[{"name":"vpod.kb.io","failurePolicy":"Fail","objectSelector":{"matchLabels":{"app.bex.co/verify-image":"enabled"}}}]}'
    ;;
  *" get pod "*job-name=*) printf proof-pod ;;
  *" get pod "*.spec.nodeName*) printf worker-1 ;;
  *" get node worker-1 "*InternalIP*) printf 10.0.0.2 ;;
  *" get node worker-1 "*) printf tenant ;;
  *" get node -l "*) echo node/platform-1 ;;
  *" get app "*.status.phase*) printf Running ;;
  *" get pod "*app.bex.co/app=*) echo pod/proof-app ;;
  *" get endpointslice "*) printf true ;;
  *" get namespace "* | *" get job "* | *" get app "* | *" get secret "* | *" create namespace "* | \
    *" label "* | *" wait "* | *" delete "*) ;;
  *)
    echo "stub kubectl: unexpected call: $*" >&2
    exit 99
    ;;
esac
STUB
cat >"$tmp/pod/nc" <<'STUB'
#!/usr/bin/env bash
host="${*: -2:1}" port="${*: -1}"
if [ -z "${REFUSED:-}" ] || [ "$CASE" = open ]; then
  echo "Connection to $host $port port [tcp/*] succeeded!" >&2
  exit 0
fi
case "$CASE:$host" in
  unresolved:*) echo "nc: getaddrinfo for host \"$host\" port $port: Name does not resolve" >&2 ;;
  # A dropped packet: the Pod's `timeout` ends nc, which said nothing.
  *:cross.*) exit 143 ;;
  *) echo "nc: connect to $host port $port (tcp) failed: Connection refused" >&2 ;;
esac
exit 1
STUB
cat >"$tmp/pod/skopeo" <<'STUB'
#!/usr/bin/env bash
if [ -z "${REFUSED:-}" ] || [ "$CASE" = open ]; then
  echo '{"Digest":"sha256:0"}'
  exit 0
fi
why="requested access to the resource is denied"
[ "$CASE" != other-missing ] || why="repository name not known to registry"
echo "level=fatal msg=\"Error parsing image name: reading manifest v1 in zot/other-app: $why\"" >&2
exit 1
STUB
for tool in test nslookup curl; do printf '#!/bin/sh\nexit 0\n' >"$tmp/pod/$tool"; done
# busybox timeout: <seconds> <command...>
printf '#!/bin/sh\nshift\nexec "$@"\n' >"$tmp/pod/timeout"
chmod +x "$tmp/bin"/* "$tmp/pod"/*

# run_case <case> <the checks that must fail>
fails=0
run_case() {
  local want got status=0 want_status=0
  want="$(LC_ALL=C sort <<<"$2")"
  env -i PATH="$tmp/bin:$PATH" HOME="$HOME" CASE="$1" PODBIN="$tmp/pod" METADATA_FIXTURE=1 \
    PROOF_JOB=proof PROOF_APP=proof REGISTRY_AUTH_SECRET=auth OWN_IMAGE=zot/app:v1 OTHER_IMAGE=zot/other-app:v1 \
    UNSIGNED_IMAGE=zot/unsigned:v1 TAMPERED_IMAGE=zot/tampered:v1 \
    bash "$SCRIPT" >"$tmp/out" 2>&1 || status=$?
  got="$(sed -nE 's/^  \[m59\] FAIL  ([^ ]+).*/\1/p' "$tmp/out" | LC_ALL=C sort)"
  [ -z "$2" ] || want_status=1
  if [ "$got" = "$want" ] && [ "$status" = "$want_status" ] && grep -q '^==> Results: ' "$tmp/out"; then
    echo "PASS: $1"
  else
    echo "FAIL: $1: exit $status, want $want_status; failed checks (got | want):" >&2
    diff <(echo "$got") <(echo "$want") >&2 || true
    tail -5 "$tmp/out" >&2
    fails=$((fails + 1))
  fi
}
run_case held ""
run_case open "$DENIES"
run_case lost "$DENIES"
run_case unresolved "$NETWORK_DENIES"
run_case other-missing deny-other-registry-repository
[ "$fails" -eq 0 ] || exit 1
echo "PASS: a build isolation check passes only on a refusal it was given"
