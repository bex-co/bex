#!/usr/bin/env bash
# Self-test for what the live sandbox scripts leave behind when they end early: the
# probe pods of scripts/ops/verify-sandbox-isolation.sh and the sandboxes of a
# measurement leg (scripts/ops/lib/sandbox-measure.sh). Both go on a failure and on
# real signals: Ctrl-C, `timeout` and a closed terminal signal the whole process
# group, and a second signal comes while the cleanup runs. Stub kubectl and curl
# keep the pods and sandboxes as files; no cluster and no network.
# scripts/ops/verify-sandbox-isolation-live.test.sh holds the same of the wrapper
# that runs them.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

mkdir "$tmp/bin"
# Each removal takes long enough for a second signal to come while it runs.
cat >"$tmp/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
case "$*" in
  *" run "*) touch "$STATE/made-$4" "$STATE/left-$4" ;;
  *" delete pod "*) touch "$STATE/cleaning" && sleep 0.05 && rm -f "$STATE/left-$5" ;;
esac
STUB
cat >"$tmp/bin/curl" <<'STUB'
#!/usr/bin/env bash
while [ $# -gt 0 ]; do
  case "$1" in
    --output) out="$2"; shift ;;
    http*) path="${1#https://api.test}" ;;
  esac
  shift
done
case "$path" in
  /v1/sandboxes)
    id="sbx-$(find "$STATE" -name 'made-*' | wc -l | tr -d ' ')"
    touch "$STATE/made-$id" "$STATE/left-$id"
    echo "{\"id\":\"$id\"}" >"$out"
    printf 201
    ;;
  /v1/sandboxes/*/terminate*)
    id="${path#/v1/sandboxes/}"
    touch "$STATE/cleaning" && sleep 0.1 && rm "$STATE/left-${id%%/*}"
    printf 204
    ;;
esac
STUB
printf '#!/usr/bin/env bash\n' >"$tmp/bin/go"
chmod +x "$tmp"/bin/*

# The isolation check's own start, with its cleanup and its traps, and then a pod in
# each platform namespace.
ln -s "$here/lib" "$tmp/lib"
{
  sed '/^verify_tried=true$/,$d' "${SCRIPT:-$here/verify-sandbox-isolation.sh}"
  cat <<'RUN'
install_netprobe() { :; }
fixtures_started=true
probe_pod bex-system "$ports_allowed_pod" app.kubernetes.io/name=bex-sandbox-ports bex-sandbox-ports
probe_pod traefik "$ports_traefik_pod" "app.bex.co/m35-fixture=$run_id" traefik
probe_pod opensandbox-system "$controller_probe_pod" app.kubernetes.io/name=opensandbox opensandbox-controller-manager
RUN
} >"$tmp/check.sh"
# A leg creates its sandboxes in command substitutions.
cat >"$tmp/leg.sh" <<LEG
. "${LIB:-$here/lib/sandbox-measure.sh}"
for n in 1 2 3; do id="\$(create_sandbox "\$fixture_dir/\$n.json" '{"type":"deny-all"}')"; done
LEG
# Then each fails, or holds in a command substitution with a pipe, where a hangup
# makes bash skip the EXIT trap in two runs of three.
for script in check leg; do
  cat >>"$tmp/$script.sh" <<'END'
echo "$fixture_dir" >"$STATE/fixture-dir"
[ "$ENDS" != midway ] || fail "a check in the middle of the run"
held="$(touch "$STATE/holding" && sleep 600 | cat)"
END
done

# leaves_nothing <check | leg> <midway | signal> [<second signal>]
leaves_nothing() {
  local script="$1" first="$2" second="${3:-}" state pid left
  state="$(mktemp -d "$tmp/state-XXXXXX")"
  set -m
  env PATH="$tmp/bin:$PATH" STATE="$state" TMPDIR="$state" ENDS="$first" KUBECONFIG=/dev/null BEX_MEASURE_REAP_WAIT=0 \
    BEX_API_URL=https://api.test BEX_WORKSPACE_A=tea-a BEX_WORKSPACE_B=tea-b BEX_WS_A_OWNER_TOKEN=t \
    BEX_WS_A_MEMBER_TOKEN=t BEX_WS_A_ADMIN_TOKEN=t BEX_WS_B_OWNER_TOKEN=t \
    bash "$tmp/$script.sh" </dev/null >"$state/output" 2>&1 &
  pid=$!
  set +m
  { # The braces hide bash's own "Terminated" notice too.
    if [ "$first" != midway ]; then
      until [ -e "$state/holding" ] || ! kill -0 "$pid"; do sleep 0.1; done
      kill -s "$first" -- "-$pid" || true
    fi
    if [ -n "$second" ]; then
      until [ -e "$state/cleaning" ] || ! kill -0 "$pid"; do sleep 0.02; done
      kill -s "$second" -- "-$pid" || true
    fi
    wait "$pid" || true
  } 2>/dev/null
  left="$(find "$state" -name 'left-*' -exec basename {} \;)"
  if [ "$(find "$state" -name 'made-*' | wc -l)" -eq 3 ] && [ -z "$left" ] && [ ! -e "$(cat "$state/fixture-dir")" ]; then
    echo "ok   $script $first${second:+ $second}: the three it made are gone, and so are its credentials"
  else
    echo "FAIL $script $first${second:+ $second}: left behind: ${left:-no fixture}; its scratch directory: $(cat "$state/fixture-dir" 2>/dev/null)"
    sed 's/^/     /' "$state/output"
    fails=$((fails + 1))
  fi
}
for script in check leg; do
  leaves_nothing "$script" midway
  for signals in INT TERM "INT INT" "INT TERM" "HUP HUP"; do
    read -r first second <<<"$signals"
    leaves_nothing "$script" "$first" "$second"
  done
  for _ in 1 2 3 4 5; do leaves_nothing "$script" HUP; done
done

if [ "$fails" -gt 0 ]; then
  echo "$fails case(s) failed"
  exit 1
fi
echo "all cases passed"
