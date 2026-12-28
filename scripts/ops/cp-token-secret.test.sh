#!/usr/bin/env bash
# Tests for cp-token-secret.sh (w33/m1199): bex-api restarts when the token the
# script writes differs from the one it holds, and only then, and the deploy's
# own wait (operator-pins.sh api) does not restart it a second time for the same
# token. No cluster: kubectl is a stub on PATH that keeps the Secret, its
# resourceVersion and the Deployment's record between calls.
#
#   bash scripts/ops/cp-token-secret.test.sh
set -uo pipefail
cd "$(dirname "$0")/../.." || exit 1

SCRIPT="scripts/ops/cp-token-secret.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export STATE="$tmp/state"
OLD="stub-token-before-0123456789abcdef"
NEW="stub-token-after-0123456789abcdef"
IMAGE="ghcr.io/bex-co/bex-operator@sha256:$(printf 'a%.0s' {1..64})"

# $STATE holds: token (base64), version, record (the annotation), no-deployment,
# read-fails, calls.
mkdir "$tmp/bin"
cat >"$tmp/bin/kubectl" <<'EOF_STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STATE/calls"
case "$*" in
  "-n bex-system get secret bex-control-plane --ignore-not-found -o jsonpath={.data.token}")
    [ ! -f "$STATE/read-fails" ] || { echo "the server is currently unable to handle the request" >&2; exit 1; }
    cat "$STATE/token" 2>/dev/null; exit 0 ;;
  "apply -f -")
    applied="$(sed -n 's/^  token: //p')"
    [ "$applied" = "$(cat "$STATE/token" 2>/dev/null)" ] || echo "$(($(cat "$STATE/version" 2>/dev/null || echo 0) + 1))" >"$STATE/version"
    printf '%s' "$applied" >"$STATE/token"; exit 0 ;;
  "-n bex-system get deployment bex-api --ignore-not-found -o name")
    [ -f "$STATE/no-deployment" ] || echo deployment.apps/bex-api; exit 0 ;;
  "-n bex-system get deployment bex-api -o json")
    jq -n --arg rec "$(cat "$STATE/record" 2>/dev/null)" '{metadata: {annotations: {"bex.co/start-inputs": $rec}},
      spec: {template: {spec: {containers: [{name: "api", env: [{name: "BEX_CP_TOKEN",
        valueFrom: {secretKeyRef: {name: "bex-control-plane", key: "token"}}}]}]}}}}'; exit 0 ;;
  "-n bex-system get deployment bex-api -o jsonpath="*) printf '%s' "$PINNED"; exit 0 ;;
  "-n bex-system get secret/bex-control-plane --ignore-not-found -o jsonpath="*)
    printf 'uid-1:%s' "$(cat "$STATE/version")"; exit 0 ;;
  "-n bex-system rollout restart deployment/bex-api") exit 0 ;;
  "-n bex-system rollout status deployment/bex-api --timeout="*) exit 0 ;;
  "-n bex-system annotate deployment bex-api --overwrite bex.co/start-inputs="*)
    call="$*"
    printf '%s' "${call#*bex.co/start-inputs=}" >"$STATE/record"; exit 0 ;;
esac
echo "stub kubectl: unexpected call: $*" >&2
exit 99
EOF_STUB
chmod +x "$tmp/bin/kubectl"

FAILURES=0
ok() { echo "ok   $1"; }
bad() {
  echo "FAIL $1"
  FAILURES=$((FAILURES + 1))
}

# cluster [TOKEN]: a cluster whose bex-api runs with TOKEN, recorded by its last
# restart; none without TOKEN.
cluster() {
  rm -rf "$STATE" && mkdir "$STATE"
  [ -n "${1:-}" ] || return 0
  printf '%s' "$1" | base64 | tr -d '\n' >"$STATE/token"
  echo 1 >"$STATE/version"
  printf 'secret/bex-control-plane=uid-1:1' >"$STATE/record"
}

# run [ENV=VALUE ...]: runs the script; sets $out and $rc. deploy_waits does the
# same for the deploy's step that follows it.
run() {
  : >"$STATE/calls"
  out="$(env -u BEX_CP_TOKEN -u ROTATE PATH="$tmp/bin:$PATH" PINNED="$IMAGE" "$@" bash "$SCRIPT" 2>&1)"
  rc=$?
}
deploy_waits() {
  : >"$STATE/calls"
  out="$(PATH="$tmp/bin:$PATH" PINNED="$IMAGE" OPERATOR_IMAGE="$IMAGE" bash scripts/ops/operator-pins.sh api 2>&1)"
  rc=$?
}
restarts() { grep -c 'rollout restart' "$STATE/calls"; }
token() { base64 --decode <"$STATE/token"; }

cluster "$OLD"
run
[ "$rc" -eq 0 ] && [ "$(restarts)" = 0 ] && [ "$(token)" = "$OLD" ] \
  && ok "a deploy with the token in place restarts nothing" \
  || bad "an unchanged token: exit $rc, $(restarts) restart(s): $out"
grep -qx 'the token is unchanged: bex-api not restarted' <<<"$out" \
  && ok "and says so" || bad "the log does not say why bex-api stands: $out"

run BEX_CP_TOKEN="$OLD"
[ "$rc" -eq 0 ] && [ "$(restarts)" = 0 ] \
  && ok "the same token given in the environment restarts nothing" \
  || bad "the same BEX_CP_TOKEN: exit $rc, $(restarts) restart(s): $out"

run BEX_CP_TOKEN="$NEW"
[ "$rc" -eq 0 ] && [ "$(restarts)" = 1 ] && [ "$(token)" = "$NEW" ] \
  && ok "a new BEX_CP_TOKEN restarts bex-api once" \
  || bad "a new BEX_CP_TOKEN: exit $rc, $(restarts) restart(s): $out"
awk '/^apply /{a=NR} /rollout restart/{r=NR} /rollout status/{s=NR} /annotate/{n=NR} END {exit !(a && a<r && r<s && s<n)}' "$STATE/calls" \
  && ok "after the Secret is written, and waits for the rollout before it records it" \
  || bad "wrong order: $(cat "$STATE/calls")"
[[ "$out" != *"$NEW"* && "$out" != *"$(cat "$STATE/token")"* && "$out" != *"$OLD"* ]] \
  && ok "neither token reaches the output" || bad "the output holds a token"
deploy_waits
[ "$rc" -eq 0 ] && [ "$(restarts)" = 0 ] \
  && ok "the next deploy does not restart bex-api again for that token" \
  || bad "the deploy after a rotation: exit $rc, $(restarts) restart(s): $out"

cluster "$OLD"
run ROTATE=1
[ "$rc" -eq 0 ] && [ "$(restarts)" = 1 ] && [[ "$(token)" =~ ^[0-9a-f]{64}$ ]] \
  && ok "ROTATE=1 writes a random token and restarts bex-api once" \
  || bad "ROTATE=1: exit $rc, $(restarts) restart(s): $out"

# A run that wrote the Secret and died before the restart: the next one finds
# its token in place, and the record still names the old version.
cluster "$OLD"
printf '%s' "$NEW" | base64 | tr -d '\n' >"$STATE/token" && echo 2 >"$STATE/version"
run
[ "$rc" -eq 0 ] && [ "$(restarts)" = 0 ] || bad "a token in place restarted bex-api: $out"
deploy_waits
[ "$rc" -eq 0 ] && [ "$(restarts)" = 1 ] \
  && ok "a rotation that died before its restart reaches bex-api at the next deploy" \
  || bad "a half-done rotation: exit $rc, $(restarts) restart(s): $out"

cluster
: >"$STATE/no-deployment"
run
[ "$rc" -eq 0 ] && [ "$(restarts)" = 0 ] && [[ "$(token)" =~ ^[0-9a-f]{64}$ ]] \
  && ok "a first install writes a token and restarts nothing" \
  || bad "a first install: exit $rc, $(restarts) restart(s): $out"

cluster "$OLD"
: >"$STATE/read-fails"
run
[ "$rc" -ne 0 ] && [ "$(token)" = "$OLD" ] && [ "$(restarts)" = 0 ] \
  && ok "a Secret that cannot be read is not taken for a missing one: no new token" \
  || bad "an unreadable Secret: exit $rc, $(restarts) restart(s): $out"

[ "$FAILURES" -eq 0 ] || { echo "$FAILURES failure(s)"; exit 1; }
echo "all cp-token-secret tests passed"
