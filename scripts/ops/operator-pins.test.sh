#!/usr/bin/env bash
# Unit test for scripts/ops/operator-pins.sh (w6/m470): `unchanged` names an SNI
# proxy pin, the static server's (w37/m1136), the control-plane hand-off
# agent's (ADR134 D3) and the shared-filesystems agent's (ADR104) only when
# proxy-pin answers that its binary is byte-identical, the write-back keeps
# those pins, moves every other and refuses a line of any other form, and the
# wait expects each DaemonSet's own pinned image. The
# static-server mode waits for the Deployment's rollout only when its pin
# moved. The operator mode (w5/196) waits for Argo's rollout of the
# pinned digest and restarts the operator only when that rollout does not
# converge or an input it reads at start changed, and so do the api,
# ssh-gateway and dashboard modes (w33/m1199). A failed wait prints both
# proxies' state and nothing a public log must not carry, and still fails
# (w1/195). proxy-pin and kubectl are shell fakes; nothing leaves the host.
set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/operator-pins.sh"
[ -x "$SCRIPT" ] || { echo "FAIL: $SCRIPT not executable" >&2; exit 1; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

IMAGE=ghcr.io/bex-co/bex-operator
OLD="sha256:$(printf 'a%.0s' {1..64})"
NEW="sha256:$(printf 'b%.0s' {1..64})"

fail() {
  echo "FAIL: $*" >&2
  fails=$((fails + 1))
}

# bex.yaml as deploy/gitops/base/bex.yaml carries it.
manifest() { # <controller ref> <kv digest> <pg digest> <static-server digest> <apiserver-handoff digest> <sfs-agent digest>
  cat <<EOF
spec:
  source:
    kustomize:
      images:
        - controller=${IMAGE}$1
        - kv-sni-proxy=${IMAGE}@$2
        - pg-sni-proxy=${IMAGE}@$3
        - static-server=${IMAGE}@$4
        - apiserver-handoff=${IMAGE}@$5
        - sfs-agent=${IMAGE}@$6
  destination:
    namespace: bex-system
EOF
}

# A fake proxy-pin: records its arguments, then answers per -file from
# $FAKE_ANSWER_<KV|PG|SS|HO|SA> (a digest, "current", "candidate", or "fail").
cat >"$tmp/proxy-pin" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_CALLS"
while [ "$#" -gt 0 ]; do
  case "$1" in
    -current) current="$2" ;;
    -candidate) candidate="$2" ;;
    -file) file="$2" ;;
  esac
  shift 2
done
case "$file" in
  /kv-sni-proxy) answer="$FAKE_ANSWER_KV" ;;
  /pg-sni-proxy) answer="$FAKE_ANSWER_PG" ;;
  /staticserver) answer="$FAKE_ANSWER_SS" ;;
  /apiserver-handoff) answer="$FAKE_ANSWER_HO" ;;
  /sfs-agent) answer="$FAKE_ANSWER_SA" ;;
esac
case "$answer" in
  current) echo "kept: $file unchanged" >&2; echo "$current" ;;
  candidate) echo "moved: $file changed" >&2; echo "$candidate" ;;
  fail) echo "proxy-pin: crashed" >&2; exit 1 ;;
  *) echo "$answer" ;;
esac
EOF
chmod +x "$tmp/proxy-pin"

# write_case <label> <kv answer> <pg answer> <static-server answer> <apiserver-handoff answer> <sfs-agent answer>
#   <want kv digest> <want pg digest> <want static-server digest> <want apiserver-handoff digest> <want sfs-agent digest>
#   [proxy-pin path]
# Runs the comparison and the write-back on a fresh bex.yaml pinned to OLD and
# checks the diff: the comparison changes nothing; controller always moves; each
# held pin lands where it should, and nothing else.
write_case() {
  local label="$1" kv="$2" pg="$3" ss="$4" ho="$5" sa="$6" want_kv="$7" want_pg="$8" want_ss="$9" want_ho="${10}" want_sa="${11}" pin="${12-$tmp/proxy-pin}"
  manifest "@$OLD" "$OLD" "$OLD" "$OLD" "$OLD" "$OLD" >"$tmp/bex.yaml"
  manifest "@$NEW" "$want_kv" "$want_pg" "$want_ss" "$want_ho" "$want_sa" >"$tmp/want.yaml"
  : >"$tmp/env" && : >"$tmp/calls"
  cp "$tmp/bex.yaml" "$tmp/before.yaml"
  local unchanged
  if ! unchanged="$(FAKE_ANSWER_KV="$kv" FAKE_ANSWER_PG="$pg" FAKE_ANSWER_SS="$ss" FAKE_ANSWER_HO="$ho" FAKE_ANSWER_SA="$sa" FAKE_CALLS="$tmp/calls" PROXY_PIN="$pin" GITHUB_ENV="$tmp/env" \
    "$SCRIPT" unchanged "$tmp/bex.yaml" "$IMAGE" "$NEW" 2>"$tmp/out")"; then
    fail "$label: the comparison failed: $(cat "$tmp/out")"
    return
  fi
  if ! cmp -s "$tmp/before.yaml" "$tmp/bex.yaml" || [ -s "$tmp/env" ]; then
    fail "$label: the comparison wrote bex.yaml or GITHUB_ENV"
    return
  fi
  if ! UNCHANGED_PINS="$unchanged" GITHUB_ENV="$tmp/env" \
    "$SCRIPT" write "$tmp/bex.yaml" "$IMAGE" "$NEW" >"$tmp/out" 2>&1; then
    fail "$label: the write-back failed: $(cat "$tmp/out")"
    return
  fi
  if ! diff -u "$tmp/want.yaml" "$tmp/bex.yaml" >"$tmp/diff"; then
    fail "$label: bex.yaml is not as expected:"
    cat "$tmp/diff" >&2
    return
  fi
  local want_env="OPERATOR_IMAGE=${IMAGE}@${NEW}
KV_SNI_PROXY_IMAGE=${IMAGE}@${want_kv}
PG_SNI_PROXY_IMAGE=${IMAGE}@${want_pg}
STATIC_SERVER_IMAGE=${IMAGE}@${want_ss}
APISERVER_HANDOFF_IMAGE=${IMAGE}@${want_ho}
SFS_AGENT_IMAGE=${IMAGE}@${want_sa}"
  if [ "$(cat "$tmp/env")" != "$want_env" ]; then
    fail "$label: GITHUB_ENV is '$(cat "$tmp/env")', want '$want_env'"
    return
  fi
  echo "ok: $label"
}

third="sha256:$(printf 'c%.0s' {1..64})"
write_case "every binary identical: only controller= moves" current current current current current "$OLD" "$OLD" "$OLD" "$OLD" "$OLD"
write_case "every binary changed: all six move" candidate candidate candidate candidate candidate "$NEW" "$NEW" "$NEW" "$NEW" "$NEW"
write_case "only kv-sni-proxy identical: only its pin stays" current candidate candidate candidate candidate "$OLD" "$NEW" "$NEW" "$NEW" "$NEW"
write_case "only pg-sni-proxy identical: only its pin stays" candidate current candidate candidate candidate "$NEW" "$OLD" "$NEW" "$NEW" "$NEW"
write_case "only /staticserver identical: only static-server= stays" candidate candidate current candidate candidate "$NEW" "$NEW" "$OLD" "$NEW" "$NEW"
write_case "only /apiserver-handoff identical: only apiserver-handoff= stays" candidate candidate candidate current candidate "$NEW" "$NEW" "$NEW" "$OLD" "$NEW"
write_case "only /sfs-agent identical: only sfs-agent= stays" candidate candidate candidate candidate current "$NEW" "$NEW" "$NEW" "$NEW" "$OLD"
write_case "only /staticserver changed: static-server= moves alone" current current candidate current current "$OLD" "$OLD" "$NEW" "$OLD" "$OLD"
write_case "only /sfs-agent changed: sfs-agent= moves alone" current current current current candidate "$OLD" "$OLD" "$OLD" "$OLD" "$NEW"
write_case "proxy-pin fails: all six move" fail fail fail fail fail "$NEW" "$NEW" "$NEW" "$NEW" "$NEW"
write_case "proxy-pin fails for /staticserver only: only static-server= moves" current current fail current current "$OLD" "$OLD" "$NEW" "$OLD" "$OLD"
write_case "proxy-pin answers a third digest: all six move" "$third" "$third" "$third" "$third" "$third" "$NEW" "$NEW" "$NEW" "$NEW" "$NEW"
write_case "proxy-pin answers garbage: all six move" "not a digest" "" "garbage" "garbage" "garbage" "$NEW" "$NEW" "$NEW" "$NEW" "$NEW"
write_case "no proxy-pin (it did not build): all six move" current current current current current "$NEW" "$NEW" "$NEW" "$NEW" "$NEW" ""
write_case "a proxy-pin path that does not exist: all six move" current current current current current "$NEW" "$NEW" "$NEW" "$NEW" "$NEW" "$tmp/missing"

# proxy-pin compares production's platform for each pin's own file, the
# current pin against the new digest: the static server's is /staticserver,
# as lego/Dockerfile names it, not /static-server.
manifest "@$OLD" "$OLD" "$OLD" "$OLD" "$OLD" "$OLD" >"$tmp/bex.yaml" && : >"$tmp/calls"
FAKE_ANSWER_KV=current FAKE_ANSWER_PG=current FAKE_ANSWER_SS=current FAKE_ANSWER_HO=current FAKE_ANSWER_SA=current FAKE_CALLS="$tmp/calls" PROXY_PIN="$tmp/proxy-pin" \
  "$SCRIPT" unchanged "$tmp/bex.yaml" "$IMAGE" "$NEW" >/dev/null 2>&1
want_calls="-image $IMAGE -current $OLD -candidate $NEW -file /kv-sni-proxy -platform linux/amd64
-image $IMAGE -current $OLD -candidate $NEW -file /pg-sni-proxy -platform linux/amd64
-image $IMAGE -current $OLD -candidate $NEW -file /staticserver -platform linux/amd64
-image $IMAGE -current $OLD -candidate $NEW -file /apiserver-handoff -platform linux/amd64
-image $IMAGE -current $OLD -candidate $NEW -file /sfs-agent -platform linux/amd64"
if [ "$(cat "$tmp/calls")" = "$want_calls" ]; then
  echo "ok: proxy-pin compares each pin's file for linux/amd64"
else
  fail "proxy-pin was called as '$(cat "$tmp/calls")', want '$want_calls'"
fi

# A re-run whose pins are already the new digest reads nothing.
manifest "@$NEW" "$NEW" "$NEW" "$NEW" "$NEW" "$NEW" >"$tmp/bex.yaml" && cp "$tmp/bex.yaml" "$tmp/want.yaml" && : >"$tmp/calls"
if unchanged="$(FAKE_CALLS="$tmp/calls" PROXY_PIN="$tmp/proxy-pin" "$SCRIPT" unchanged "$tmp/bex.yaml" "$IMAGE" "$NEW" 2>/dev/null)" &&
  UNCHANGED_PINS="$unchanged" "$SCRIPT" write "$tmp/bex.yaml" "$IMAGE" "$NEW" >/dev/null 2>&1 &&
  diff -q "$tmp/want.yaml" "$tmp/bex.yaml" >/dev/null && [ ! -s "$tmp/calls" ]; then
  echo "ok: pins already on the new digest stay, with no comparison"
else
  fail "a re-run on pinned digests changed bex.yaml or called proxy-pin ($(cat "$tmp/calls"))"
fi

# The bootstrap controller tag (w1/m7 t002) still pins.
manifest ":latest" "$OLD" "$OLD" "$OLD" "$OLD" "$OLD" "$OLD" >"$tmp/bex.yaml"
manifest "@$NEW" "$OLD" "$OLD" "$OLD" "$OLD" "$OLD" >"$tmp/want.yaml"
all_kept="kv-sni-proxy=$OLD pg-sni-proxy=$OLD static-server=$OLD apiserver-handoff=$OLD sfs-agent=$OLD"
if UNCHANGED_PINS="$all_kept" \
  "$SCRIPT" write "$tmp/bex.yaml" "$IMAGE" "$NEW" >/dev/null 2>&1 && diff -q "$tmp/want.yaml" "$tmp/bex.yaml" >/dev/null; then
  echo "ok: a bootstrap controller tag pins to the digest"
else
  fail "a bootstrap controller tag did not pin"
fi

# The write-back keeps a pin only where it already is.
written() { # <label> <$UNCHANGED_PINS> <want kv digest>: the other four move
  manifest "@$OLD" "$OLD" "$OLD" "$OLD" "$OLD" "$OLD" >"$tmp/bex.yaml"
  manifest "@$NEW" "$3" "$NEW" "$NEW" "$NEW" "$NEW" >"$tmp/want.yaml"
  if UNCHANGED_PINS="$2" "$SCRIPT" write "$tmp/bex.yaml" "$IMAGE" "$NEW" >"$tmp/out" 2>&1 &&
    diff -u "$tmp/want.yaml" "$tmp/bex.yaml" >>"$tmp/out"; then
    echo "ok: $1"
  else
    fail "$1: $(cat "$tmp/out")"
  fi
}
written "a pin named with the digest it has stays" "kv-sni-proxy=$OLD" "$OLD"
written "a pin named with a digest main no longer has moves" "kv-sni-proxy=$third" "$NEW"
written "a name that is no held pin keeps nothing" "controller=$OLD other=$OLD" "$NEW"

# What the write-back cannot read or pin fails the step instead of pinning the
# wrong line.
refuse() { # <label> <bex.yaml content> [digest] [$UNCHANGED_PINS]
  printf '%s\n' "$2" >"$tmp/bex.yaml"
  if UNCHANGED_PINS="${4-$all_kept}" \
    "$SCRIPT" write "$tmp/bex.yaml" "$IMAGE" "${3:-$NEW}" >"$tmp/out" 2>&1; then
    fail "$1: the write-back succeeded"
  else
    echo "ok: $1 fails"
  fi
}
pinned="$(manifest "@$OLD" "$OLD" "$OLD" "$OLD" "$OLD" "$OLD")"
refuse "a missing kv-sni-proxy pin" "$(grep -v kv-sni-proxy <<<"$pinned")"
refuse "a repeated pg-sni-proxy pin" "$pinned
        - pg-sni-proxy=${IMAGE}@${OLD}"
refuse "an SNI pin held by tag" "$(sed "s#kv-sni-proxy=${IMAGE}@${OLD}#kv-sni-proxy=${IMAGE}:latest#" <<<"$pinned")"
refuse "an SNI pin on another image" "$(sed "s#pg-sni-proxy=${IMAGE}#pg-sni-proxy=ghcr.io/bex-co/other#" <<<"$pinned")"
refuse "a missing static-server pin" "$(grep -v static-server= <<<"$pinned")"
refuse "a repeated static-server pin" "$pinned
        - static-server=${IMAGE}@${NEW}"
refuse "a static-server pin held by tag" "$(sed "s#static-server=${IMAGE}@${OLD}#static-server=${IMAGE}:latest#" <<<"$pinned")"
refuse "a missing apiserver-handoff pin" "$(grep -v apiserver-handoff= <<<"$pinned")"
refuse "a missing sfs-agent pin" "$(grep -v sfs-agent= <<<"$pinned")"
refuse "a missing controller pin" "$(grep -v controller= <<<"$pinned")"
refuse "an invalid build digest" "$pinned" "sha256:abc"
for malformed in "$OLD" "kv-sni-proxy=sha256:abc" "kv-sni-proxy=${OLD}0" "kv-sni-proxy=$OLD " " kv-sni-proxy=$OLD" \
  "kv-sni-proxy=$OLD,pg-sni-proxy=$OLD" "kv-sni-proxy=$OLD"$'\n'"pg-sni-proxy=$OLD" "kv-sni-proxy=$OLD"$'\n' \
  "kv-sni-proxy=$OLD x" "kv-sni-proxy=ghcr.io/bex-co/other@$OLD" "kv/sni=$OLD"; do
  refuse "\$UNCHANGED_PINS of another form ($(printf '%q' "$malformed" | cut -c1-40)…)" "$pinned" "$NEW" "$malformed"
done

# The comparison leaves out a pin it finds no single line of, and compares the rest.
grep -v pg-sni-proxy <<<"$pinned" >"$tmp/bex.yaml"
got="$(FAKE_ANSWER_KV=current FAKE_ANSWER_PG=current FAKE_ANSWER_SS=current FAKE_ANSWER_HO=candidate FAKE_ANSWER_SA=fail FAKE_CALLS="$tmp/calls" PROXY_PIN="$tmp/proxy-pin" \
  "$SCRIPT" unchanged "$tmp/bex.yaml" "$IMAGE" "$NEW" 2>/dev/null)"
if [ "$got" = "kv-sni-proxy=$OLD static-server=$OLD" ]; then
  echo "ok: the comparison answers one line, without a missing, a changed or a failed pin"
else
  fail "the comparison answered '$got'"
fi

# --- wait --------------------------------------------------------------------
# A fake kubectl over $FAKE_K8S:
#   - get daemonset <name> -o jsonpath=…: the template image, <name>
#   - get daemonset <name> -o json: <name>.json
#   - get pods -l app.bex.co/component=<proxy> -o json: <proxy>.pods
#   - rollout status daemonset/<name>: what kubectl decides from <name>.json's
#     status, so a wait that falls back to it fails the cases it should
# Each file is replaced by its .next after .after reads, and every read is
# logged to $FAKE_K8S/reads. The diagnostics after a failed wait read the same
# files, plus nodes.json, events/<name>, logs/<pod> and logs/<pod>.previous,
# all logged to $FAKE_K8S/diagnose: unreachable makes the API server answer
# nothing, and hang-logs makes `kubectl logs` never answer.
mkdir -p "$tmp/bin" "$tmp/k8s"
cat >"$tmp/bin/kubectl" <<'FAKE'
#!/usr/bin/env bash
serve() {
  local file="$FAKE_K8S/$1" polls
  if [ -f "$file.next" ]; then
    polls=$(($(cat "$file.polls" 2>/dev/null || echo 0) + 1))
    echo "$polls" >"$file.polls"
    [ "$polls" -le "$(cat "$file.after")" ] || mv "$file.next" "$file"
  fi
  cat "$file" 2>/dev/null || exit 1
}
args="$*"
case "$args" in
  "get namespace kube-system -o jsonpath={.metadata.uid}"*) echo 11111111-2222-3333-4444-555555555555; exit ;;
  "get nodes -o jsonpath="*) jq -r '[.items[].metadata.name] | join(" ")' "$FAKE_K8S/nodes.json"; exit ;;
  "get machines.cluster.x-k8s.io "*) exit ;;
  "-n "*) ;;
  *) echo "$args" >>"$FAKE_K8S/diagnose" ;;
esac
case "$args" in
  "get --raw=/readyz "*)
    [ ! -f "$FAKE_K8S/unreachable" ] || { echo "Unable to connect to the server: dial tcp 198.51.100.7:6443: i/o timeout" >&2; exit 1; }
    ;;
  "get nodes --request-timeout="*) cat "$FAKE_K8S/nodes.json" ;;
  "get daemonset "*" -n bex-system --request-timeout="*) cat "$FAKE_K8S/$3.json" ;;
  "get pods -n bex-system -l app.bex.co/component="*) cat "$FAKE_K8S/${6#*=}.pods" ;;
  "get events -n bex-system --field-selector "*)
    cat "$FAKE_K8S/events/${6##*=}" 2>/dev/null || echo '{"items": []}'
    ;;
  "logs -n bex-system "*)
    [ ! -f "$FAKE_K8S/hang-logs" ] || exec sleep 30
    case "$args" in
      *" --previous "*) cat "$FAKE_K8S/logs/$4.previous" ;;
      *) cat "$FAKE_K8S/logs/$4" ;;
    esac
    ;;
  "-n bex-system get daemonset "*" -o jsonpath="*) serve "$5" ;;
  "-n bex-system get daemonset "*" -o json")
    echo "daemonset $5" >>"$FAKE_K8S/reads"
    serve "$5.json"
    ;;
  "-n bex-system get pods -l "*" -o json")
    echo "pods $6" >>"$FAKE_K8S/reads"
    serve "${6#*=}.pods"
    ;;
  "-n bex-system rollout status daemonset/"*)
    echo "rollout status $5" >>"$FAKE_K8S/reads"
    jq -e '.metadata.generation <= .status.observedGeneration
      and .status.updatedNumberScheduled >= .status.desiredNumberScheduled
      and .status.numberAvailable >= .status.desiredNumberScheduled' \
      "$FAKE_K8S/${5#daemonset/}.json" >/dev/null || { echo "error: timed out waiting for the condition" >&2; exit 1; }
    ;;
  *) echo "unexpected kubectl $args" >&2; exit 2 ;;
esac
FAKE
chmod +x "$tmp/bin/kubectl"

# ds_json <proxy> <generation> <observedGeneration> <template generation> <desired> <updated> <available>
# The DaemonSet's status is what the controller computes from each node's
# oldest pod, as on a real cluster.
ds_json() {
  jq -n --arg proxy "$1" --argjson gen "$2" --argjson observed "$3" --arg template "$4" \
    --argjson desired "$5" --argjson updated "$6" --argjson available "$7" '{
      metadata: {name: "bex-\($proxy)", uid: "uid-bex-\($proxy)", generation: $gen,
        annotations: {"deprecated.daemonset.template.generation": $template}},
      spec: {selector: {matchLabels: {"app.bex.co/component": $proxy}}},
      status: {observedGeneration: $observed, desiredNumberScheduled: $desired,
        updatedNumberScheduled: $updated, numberAvailable: $available}}'
}

# A node named as Cluster API names production's platform nodes.
node_name() { printf 'bex-platform-x1y2z-node%s' "$1"; }

# pod_json <proxy> <node> <template generation> <Ready: True|False> [terminating] [owner=<uid>] [name=<name>]
pod_json() {
  local proxy="$1" node="$2" template="$3" ready="$4" terminating=false owner="uid-bex-$1" name=""
  shift 4
  for flag in "$@"; do
    case "$flag" in
      terminating) terminating=true ;;
      owner=*) owner="${flag#owner=}" ;;
      name=*) name="${flag#name=}" ;;
    esac
  done
  jq -n --arg proxy "$proxy" --arg node "$(node_name "$node")" --arg template "$template" --arg ready "$ready" \
    --argjson terminating "$terminating" --arg owner "$owner" --arg name "${name:-bex-$proxy-$node-g$template}" '{
      metadata: ({name: $name,
        labels: {"app.bex.co/component": $proxy, "pod-template-generation": $template},
        ownerReferences: [{apiVersion: "apps/v1", kind: "DaemonSet", name: "bex-\($proxy)", uid: $owner, controller: true}]}
        + (if $terminating then {deletionTimestamp: "2026-11-19T12:00:00Z"} else {} end)),
      spec: {nodeName: $node},
      status: {conditions: [{type: "Ready", status: $ready}]}}'
}

pods_json() { jq -s '{items: .}'; }

# wait_setup <kv pinned> <pg pinned> <kv running> <pg running> [kv after N polls]
# A fresh fake cluster: each DaemonSet's template image, and two nodes that
# each run one Ready pod of the current template.
wait_setup() {
  rm -rf "$tmp/k8s" && mkdir -p "$tmp/k8s/events" "$tmp/k8s/logs"
  jq -n --arg a "$(node_name a)" --arg b "$(node_name b)" '{items: [$a, $b | {
    metadata: {name: ., labels: {"bex.co/pool": "platform"}},
    status: {conditions: [{type: "Ready", status: "True"}], addresses: [{type: "InternalIP", address: "10.10.0.17"}]}}]}' \
    >"$tmp/k8s/nodes.json"
  printf '%s' "$3" >"$tmp/k8s/bex-kv-sni-proxy"
  printf '%s' "$4" >"$tmp/k8s/bex-pg-sni-proxy"
  if [ -n "${5:-}" ]; then
    printf '%s' "$1" >"$tmp/k8s/bex-kv-sni-proxy.next"
    echo "$5" >"$tmp/k8s/bex-kv-sni-proxy.after"
  fi
  wait_pins=("$1" "$2")
  local proxy
  for proxy in kv-sni-proxy pg-sni-proxy; do
    ds_json "$proxy" 7 7 7 2 2 2 >"$tmp/k8s/bex-$proxy.json"
    { pod_json "$proxy" a 7 True && pod_json "$proxy" b 7 True; } | pods_json >"$tmp/k8s/$proxy.pods"
  done
}

# wait_run <label> <want rc>
wait_run() {
  local label="$1" want="$2" got=0
  PATH="$tmp/bin:$PATH" FAKE_K8S="$tmp/k8s" SNI_PROXY_WAIT_SECONDS=2 SNI_PROXY_ROLLOUT_SECONDS=2 \
    SNI_PROXY_POLL_SECONDS=0.1 KV_SNI_PROXY_IMAGE="${wait_pins[0]}" PG_SNI_PROXY_IMAGE="${wait_pins[1]}" \
    "$SCRIPT" wait >"$tmp/out" 2>&1 || got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$label: exit $got, want $want: $(cat "$tmp/out")"
    return 1
  fi
  echo "ok: $label (exit $got)"
}

# wait_case <label> <want rc> <kv pinned> <pg pinned> <kv running> <pg running> [kv after N polls]
wait_case() {
  wait_setup "$3" "$4" "$5" "$6" "${7:-}"
  wait_run "$1" "$2"
}

held="${IMAGE}@${OLD}" moved="${IMAGE}@${NEW}"
if wait_case "a held DaemonSet already runs its pin" 0 "$held" "$moved" "$held" "$moved" &&
  [ "$(grep '^pods ' "$tmp/k8s/reads")" = "$(printf 'pods app.bex.co/component=pg-sni-proxy\npods app.bex.co/component=kv-sni-proxy')" ]; then
  echo "ok: each DaemonSet's pods are read once its pin is in the template"
else
  fail "the wait did not read both DaemonSets' pods: $(cat "$tmp/k8s/reads" 2>/dev/null)"
fi
wait_case "a moved DaemonSet reaches its pin after Argo syncs" 0 "$moved" "$moved" "$held" "$moved" 3 || true
wait_case "a held DaemonSet that Argo moved to the new digest times out" 1 "$held" "$held" "$moved" "$held" || true
if wait_case "a moved DaemonSet that never gets its pin times out" 1 "$moved" "$moved" "$held" "$moved"; then
  if grep -qxF "bex-kv-sni-proxy image is ${held}, want ${moved}" "$tmp/out"; then
    echo "ok: a timed-out wait names the DaemonSet, its image and the pin"
  else
    fail "a timed-out wait does not name the DaemonSet: $(cat "$tmp/out")"
  fi
fi
wait_case "a missing DaemonSet times out" 1 "$moved" "$moved" "" "$moved" || true
wait_case "no pin recorded for a DaemonSet fails at once" 1 "" "$moved" "$moved" "$moved" || true

# The pod wait (w6/m518): bex-kv-sni-proxy rolls from template generation 7 to
# 8 on nodes a and b; bex-pg-sni-proxy stays settled.
kv_state() { # <ds_json args after the proxy> -- <pod_json lines as "node gen ready [flags]">...
  local ds=() pod
  while [ "$1" != -- ]; do ds+=("$1") && shift; done
  shift
  ds_json kv-sni-proxy "${ds[@]}" >"$tmp/k8s/bex-kv-sni-proxy.json"
  for pod in "$@"; do
    # shellcheck disable=SC2086
    pod_json kv-sni-proxy $pod
  done | pods_json >"$tmp/k8s/kv-sni-proxy.pods"
}
pods_case() { # <label> <want rc>; the fake cluster is already staged
  wait_run "$1" "$2"
}

wait_setup "$moved" "$moved" "$moved" "$moved"
# Node a's old pod drains beside its Ready new pod; it is a's oldest pod, so
# the controller counts 1 of 2 updated and `rollout status` would wait it out.
kv_state 8 8 8 2 1 2 -- "a 7 True terminating" "a 8 True" "b 8 True"
pods_case "an old pod that drains beside its node's Ready new pod does not hold the wait" 0 || true

wait_setup "$moved" "$moved" "$moved" "$moved"
kv_state 8 8 8 2 1 2 -- "a 7 True" "a 8 False" "b 8 True"
if pods_case "a new pod that never becomes Ready fails at the bound" 1; then
  # Both pods are on one node, whose name is a hash in this public log.
  node_tag="$(grep -oE 'bex-kv-sni-proxy-a-g7 on node#[0-9a-f]{6}' "$tmp/out" | sed 's/.* //' || true)"
  if [ -n "$node_tag" ] &&
    grep -qxF "bex-kv-sni-proxy: 1 of 2 nodes run a Ready pod of template generation 8; other pods: bex-kv-sni-proxy-a-g7 on $node_tag (template generation 7), bex-kv-sni-proxy-a-g8 on $node_tag (not Ready) after 2s" "$tmp/out" &&
    ! grep -qF "$(node_name "")" "$tmp/out"; then
    echo "ok: a timed-out pod wait names the DaemonSet, the count and each pod it did not count, but no node"
  else
    fail "a timed-out pod wait does not say what is missing: $(cat "$tmp/out")"
  fi
fi

wait_setup "$moved" "$moved" "$moved" "$moved"
# A spec change the controller has not observed: the pods still look complete.
kv_state 9 8 8 2 2 2 -- "a 8 True" "b 8 True"
if pods_case "a stale observedGeneration waits" 1; then
  grep -qF "bex-kv-sni-proxy: generation 9 is not observed yet (observedGeneration 8)" "$tmp/out" ||
    fail "a stale observedGeneration is not named: $(cat "$tmp/out")"
fi
ds_json kv-sni-proxy 9 9 8 2 2 2 >"$tmp/k8s/bex-kv-sni-proxy.json.next" && echo 1 >"$tmp/k8s/bex-kv-sni-proxy.json.after"
kv_state 9 8 8 2 2 2 -- "a 8 True" "b 8 True"
pods_case "a stale observedGeneration passes once the controller observes it" 0 || true

wait_setup "$moved" "$moved" "$moved" "$moved"
kv_state 8 8 8 2 1 2 -- "a 8 True" "b 7 True"
pods_case "a node that still runs only its old pod waits" 1 || true
{ pod_json kv-sni-proxy a 8 True && pod_json kv-sni-proxy b 7 True terminating && pod_json kv-sni-proxy b 8 True; } |
  pods_json >"$tmp/k8s/kv-sni-proxy.pods.next" && echo 1 >"$tmp/k8s/kv-sni-proxy.pods.after"
pods_case "that node passes once its new pod is Ready" 0 || true

wait_setup "$moved" "$moved" "$moved" "$moved"
# Node a's current pod is being deleted and its replacement is not up yet.
kv_state 8 8 8 2 2 2 -- "a 8 True terminating" "b 8 True"
pods_case "a node whose only current pod is terminating waits" 1 || true

wait_setup "$moved" "$moved" "$moved" "$moved"
kv_state 8 8 8 2 1 2 -- "a 8 True owner=uid-other" "b 8 True"
pods_case "a pod the DaemonSet does not own does not count" 1 || true

wait_setup "$moved" "$moved" "$moved" "$moved"
kv_state 8 8 8 2 1 2 -- "a 8 True name=first" "a 8 True name=second"
pods_case "two Ready pods on one node count as one node" 1 || true

# --- diagnostics after a failed wait (w1/195) ----------------------------------
# set_status <proxy> <pod> <jq object>: merges into that pod's status.
set_status() {
  jq --arg name "$2" '(.items[] | select(.metadata.name == $name) | .status) += '"$3" \
    "$tmp/k8s/$1.pods" >"$tmp/pods.new" && mv "$tmp/pods.new" "$tmp/k8s/$1.pods"
}
want() { # <label> <string>...: each is in the output
  local label="$1" string missing=0
  shift
  for string in "$@"; do
    grep -qF -- "$string" "$tmp/out" || { fail "$label: no '$string' in: $(cat "$tmp/out")" && missing=1; }
  done
  [ "$missing" -ne 0 ] || echo "ok: $label"
}
refuse_leaks() { # <label> <string>...: none is in the output
  local label="$1" string leaked=0
  shift
  for string in "$@"; do
    ! grep -qF -- "$string" "$tmp/out" || { fail "$label: '$string' printed: $(grep -F -- "$string" "$tmp/out" | head -1)" && leaked=1; }
  done
  [ "$leaked" -ne 0 ] || echo "ok: $label"
}

wait_setup "$moved" "$moved" "$moved" "$moved"
[ ! -e "$tmp/k8s/diagnose" ] && pods_case "a passing wait" 0 && [ ! -e "$tmp/k8s/diagnose" ] &&
  echo "ok: a passing wait reads nothing for diagnostics" || fail "a passing wait ran the diagnostics"

# The roll of run 46268628409: Postgres's new pod on node a never becomes
# Ready beside its old one. Every private value below is synthetic, in the
# shapes the proxies, the kubelet and the Go runtime write them.
wait_setup "$moved" "$moved" "$moved" "$moved"
ds_json pg-sni-proxy 12 12 8 2 1 2 >"$tmp/k8s/bex-pg-sni-proxy.json"
jq --arg image "$moved" '.spec.template.spec.containers = [{name: "pg-sni-proxy", image: $image}]' \
  "$tmp/k8s/bex-pg-sni-proxy.json" >"$tmp/ds.new" && mv "$tmp/ds.new" "$tmp/k8s/bex-pg-sni-proxy.json"
{ pod_json pg-sni-proxy a 7 True && pod_json pg-sni-proxy a 8 False && pod_json pg-sni-proxy b 8 True; } |
  pods_json >"$tmp/k8s/pg-sni-proxy.pods"
new=bex-pg-sni-proxy-a-g8
set_status pg-sni-proxy "$new" '{phase: "Running",
  conditions: [{type: "PodScheduled", status: "True"}, {type: "Ready", status: "False", reason: "ContainersNotReady",
    message: "SECRET-CONDITION-TEXT"}],
  containerStatuses: [{name: "pg-sni-proxy", ready: false, restartCount: 4,
    state: {waiting: {reason: "CrashLoopBackOff", message: "SECRET-WAITING-TEXT"}},
    lastState: {terminated: {reason: "Error", exitCode: 2, message: "SECRET-TERMINATION-TEXT"}}}]}'
jq -n '{items: [
  {type: "Normal", reason: "Pulled", count: 1, lastTimestamp: "2026-11-29T14:10:00Z",
    message: "Successfully pulled image \"ghcr.io/bex-co/bex-operator@sha256:aa\" in 4m12.5s (5m1.25s including waiting). Image size: 213456789 bytes."},
  {type: "Warning", reason: "Failed", count: 2, lastTimestamp: "2026-11-29T14:11:00Z",
    message: "Failed to pull image: Get \"https://blobs.example.net/x?sig=SIGNED-URL-TOKEN\": dial tcp 203.0.113.80:443: i/o timeout"},
  {type: "Warning", reason: "Unhealthy", count: 41, lastTimestamp: "2026-11-29T14:12:00Z",
    message: "Readiness probe failed: Get \"http://10.244.3.9:9092/metrics\": dial tcp 10.244.3.9:9092: connect: connection refused"},
  {type: "Warning", reason: "Unhealthy", count: 1, lastTimestamp: "2026-11-29T14:12:30Z",
    message: "Readiness probe failed: HTTP probe failed with statuscode: 503"},
  {type: "Warning", reason: "FailedMount", count: 1, lastTimestamp: "2026-11-29T14:09:00Z",
    message: "MountVolume.SetUp failed for volume \"SECRET-VOLUME\" on 10.10.0.17: i/o timeout"},
  {type: "Warning", reason: "FailedScheduling", count: 2, lastTimestamp: "2026-11-29T14:08:40Z",
    message: "0/9 nodes are available: 1 Insufficient memory on 10.10.0.17."}]}' >"$tmp/k8s/events/$new"
jq -n '{items: [{type: "Warning", reason: "FailedCreate", count: 3, lastTimestamp: "2026-11-29T14:08:30Z",
  message: "Error creating: pods \"bex-pg-sni-proxy-\" is forbidden: SECRET-QUOTA-TEXT"}]}' >"$tmp/k8s/events/bex-pg-sni-proxy"
cat >"$tmp/k8s/logs/$new" <<'LOG'
{"level":"info","ts":"2026-11-29T14:12:00Z","logger":"pg-sni-proxy","msg":"routes loaded, accepting clients","addr":":5432"}
{"level":"error","ts":"2026-11-29T14:12:01Z","logger":"controller-runtime.source.Kind","msg":"failed to get informer from cache","error":"failed to get server groups: Get \"https://10.96.0.1:443/api\": dial tcp 10.96.0.1:443: connect: connection refused","stacktrace":"SECRET-STACK"}
{"level":"error","ts":"2026-11-29T14:12:11Z","logger":"controller-runtime.source.Kind","msg":"failed to get informer from cache","error":"failed to get server groups: Get \"https://10.96.0.1:443/api\": dial tcp 10.96.0.1:443: connect: connection refused"}
{"level":"error","ts":"2026-11-29T14:12:12Z","msg":"Reconciler error","Database":{"name":"dpg-c0ffee0000000000000b","namespace":"tea-c0ffee00000000000001"},"error":"invalid allowlist CIDR \"203.0.113.64/99\""}
{"level":"SECRET-LEVEL","ts":"SECRET-TIME","msg":"manager exited"}
{"level":"info","ts":"2026-11-29T14:12:13Z","logger":"pg-sni-proxy","msg":"no route for SNI","sni":"acme-orders.db.bex.co"}
{"level":"info","ts":"2026-11-29T14:12:13Z","logger":"pg-sni-proxy","msg":"connection rejected: route at capacity","route":"tea-c0ffee00000000000001/acme-orders/acme-orders","capacity":200}
{"level":"info","ts":"2026-11-29T14:12:13Z","logger":"pg-sni-proxy","msg":"connection rejected: handshake limit reached","source":"203.0.113.55"}
{"level":"info","msg":"manager exited for acme-orders"}
{"level":"info","msg":["drained"]}
postgresql://acme:s3cr3t-pass@acme-orders.db.bex.co:5432/orders
["drained"]
LOG
cat >"$tmp/k8s/logs/$new.previous" <<'LOG'
	/src/secret_before_crash.go:7 +0x1c
panic: acme-orders: runtime error: invalid memory address or nil pointer dereference

goroutine 1 [running]:
main.handleConn({0x14000, 0x2}, "acme-orders.db.bex.co")
	/workspace/operator/cmd/pg-sni-proxy/main.go:512 +0x1c
github.com/bex-co/bex/lego/operator/internal/sniproxy.Serve(0x1400)
	/workspace/operator/internal/sniproxy/serve.go:127 +0x88
LOG
if pods_case "Postgres's failed wait still exits 1 with its diagnostics" 1; then
  tag="$(grep -oE '^node#[0-9a-f]{6}: its new pod' "$tmp/out" | cut -d: -f1 || true)"
  want "a failed wait shows why the new pod is not Ready" \
    "bex-pg-sni-proxy: 1 of 2 nodes run a Ready pod of template generation 8; other pods: " \
    "== bex-pg-sni-proxy" "template generation 8  carries the pinned image=yes  generation=12 observed=12  desired=2" \
    "event Warning FailedCreate x3 (" "ago): forbidden" \
    "${tag:-no node tag}  pool=platform  Ready=True  schedulable=yes" \
    "bex-system/$new  new (template generation 8)  phase=Running  Ready=no" \
    "condition Ready=False reason=ContainersNotReady" \
    "waiting reason=CrashLoopBackOff ready=False restarts=4; last terminated reason=Error exitCode=2" \
    "event Normal Pulled x1 (" "): pulled in 4m12.5s, 5m1.25s including waiting, 213456789 bytes" \
    "event Warning Failed x2 (" "ago): i/o timeout" "event Warning Unhealthy x41 (" "ago): connection refused" "ago): HTTP 503" \
    "event Warning FailedMount x1 (" "ago): i/o timeout, volume mount failed" \
    "ago): 0/9 nodes are available: 1 Insufficient memory on ip#"
  want "it shows the current log's known messages, and only counts the rest" \
    '    info "routes loaded, accepting clients" x1 at 2026-11-29T14:12:00Z' \
    '    error "failed to get informer from cache" (connection refused) x2 from 2026-11-29T14:12:01Z to 2026-11-29T14:12:11Z' \
    '    error "Reconciler error" (error text not shown) x1 at 2026-11-29T14:12:12Z' '    - "manager exited" x1 at -' \
    "    7 other lines not shown"
  want "it shows the previous log's crash and where it happened" \
    "  previous log (last 2000 lines):" "    Go panic (nil pointer dereference) x1 at -" \
    "    Go frames: main.go:512 serve.go:127"
  want "it says whether the old pod is Ready" \
    "${tag:-no node tag}: its new pod is not Ready or is terminating; its old pod is Ready and not terminating, so the node still has a Ready pod" \
    "bex-system/bex-pg-sni-proxy-a-g7  old (template generation 7)"
  refuse_leaks "nothing private reaches the public log" \
    SECRET SIGNED-URL-TOKEN sig= blobs.example.net s3cr3t-pass postgresql:// acme .db.bex.co secret_before_crash \
    tea-c0ffee dpg-c0ffee 203.0.113. 198.51.100. 10.244. 10.96. 10.10. ghcr.io "$(node_name "")"
  if [ "$(grep -c '^get pods -n bex-system -l app.bex.co/component=kv-sni-proxy ' "$tmp/k8s/diagnose")" = 1 ] &&
    [ "$(grep -c '^pods app.bex.co/component=kv-sni-proxy' "$tmp/k8s/reads")" = 0 ] &&
    sed -n '/^== bex-kv-sni-proxy/,$p' "$tmp/out" | grep -qxF "2 of 2 nodes run a Ready pod of this template generation"; then
    echo "ok: Key Value is read once, without a wait, when Postgres fails"
  else
    fail "Key Value was not read exactly once when Postgres failed: $(cat "$tmp/k8s/diagnose" "$tmp/out")"
  fi
fi

# Nothing the diagnostics meet turns the failure into a pass, hides what the
# wait found, or outlasts their own bound. Postgres still fails as above.
wait_fails() { # <label> <string>...
  local label="$1"
  shift
  pods_case "$label: the wait still exits 1" 1 &&
    want "$label: says so beside the wait's own failure" "$@"
}
touch "$tmp/k8s/unreachable"
wait_fails "the API server stops answering" "bex-pg-sni-proxy: 1 of 2 nodes" \
  "the API server did not answer: not read (i/o timeout)" "diagnostics did not finish; the wait failed as above"
refuse_leaks "an API server that stops answering keeps its address out" 198.51.100.
rm "$tmp/k8s/unreachable"

touch "$tmp/k8s/hang-logs"
started=$SECONDS
SNI_PROXY_DIAGNOSE_SECONDS=3 wait_fails "kubectl logs never answers" "bex-pg-sni-proxy: 1 of 2 nodes" \
  "    not read (kubectl timed out)" "the 3 s for these diagnostics are used up"
[ $((SECONDS - started)) -lt 20 ] && echo "ok: a read that never answers stops at the diagnostics' bound" ||
  fail "a read that never answers held the failed wait for $((SECONDS - started)) s"
rm "$tmp/k8s/hang-logs"

cp "$tmp/k8s/nodes.json" "$tmp/nodes.good" && echo '{"items": [{"spec": "SECRET"}]}' >"$tmp/k8s/nodes.json"
wait_fails "a reply of another shape" "bex-pg-sni-proxy: 1 of 2 nodes" "the diagnostics stopped: KeyError"
refuse_leaks "a reply of another shape prints no traceback" SECRET Traceback
cp "$tmp/nodes.good" "$tmp/k8s/nodes.json"

# A python3 that fails: no verdict either, since the redactor is Python too.
mkdir -p "$tmp/nopy" && printf '#!/usr/bin/env bash\nexit 3\n' >"$tmp/nopy/python3" && chmod +x "$tmp/nopy/python3"
mv "$tmp/bin" "$tmp/bin.kubectl" && mkdir "$tmp/bin" && cp "$tmp/bin.kubectl/kubectl" "$tmp/nopy/python3" "$tmp/bin/"
wait_fails "no working python3" \
  "bex-pg-sni-proxy: not ready after 2s; what is missing could not be redacted for this public log" \
  "diagnostics did not finish; the wait failed as above"
refuse_leaks "no working python3 prints no node name" "$(node_name "")"
rm -rf "${tmp:?}/bin" && mv "$tmp/bin.kubectl" "$tmp/bin"

# Key Value fails after Postgres passed: a new pod still pulling its image, an
# old pod that is not Ready either, and a second node with no pod at all.
wait_setup "$moved" "$moved" "$moved" "$moved"
kv_state 8 8 8 3 1 1 -- "a 7 False" "a 8 False" "b 8 True"
set_status kv-sni-proxy bex-kv-sni-proxy-a-g8 '{phase: "Pending",
  containerStatuses: [{name: "kv-sni-proxy", ready: false, restartCount: 0, state: {waiting: {reason: "ContainerCreating"}}}]}'
if pods_case "Key Value's failed wait still exits 1 with its diagnostics" 1; then
  want "it covers a node with no Ready pod, a container that never started, and a missing pod" \
    "== bex-pg-sni-proxy" "== bex-kv-sni-proxy" "carries the pinned image=no" \
    "1 of 3 nodes run a Ready pod of this template generation" "1 nodes that should run a pod have none" \
    "its new pod is not Ready or is terminating; its old pod is not Ready" "waiting reason=ContainerCreating" \
    "current log: none, the container has not started" "previous log: none, no restarts" "no events are left for this Pod"
fi
kv_state 8 8 8 2 1 1 -- "a 7 True terminating" "b 8 True"
pods_case "a node whose old pod is terminating and has no new pod" 1 &&
  want "it says that the old pod is Ready but terminating" "no new pod; its old pod is Ready but terminating"

wait_setup "$moved" "$moved" "$moved" "$held"
pods_case "a template that never gets its pin" 1 &&
  want "a failed image wait prints both proxies' state too" \
    "bex-pg-sni-proxy image is ${held}, want ${moved}" "== bex-pg-sni-proxy" "== bex-kv-sni-proxy"

# A message the proxies no longer log would silently leave the diagnostics.
if missing="$(python3 - "$(dirname "$SCRIPT")" <<'PY'
import pathlib
import sys

scripts = pathlib.Path(sys.argv[1])
sys.path.insert(0, str(scripts / "lib"))
from sni_proxy_diagnose_public import PROXY_MESSAGES

operator = scripts.parents[1] / "lego/operator"
source = "".join(
    (operator / path).read_text()
    for path in (
        "cmd/pg-sni-proxy/main.go", "cmd/kv-sni-proxy/main.go",
        "internal/sniproxy/env.go", "internal/sniproxy/startup.go",
    )
)
print("\n".join(sorted(m for m in PROXY_MESSAGES if f'"{m}"' not in source)), end="")
PY
)" && [ -z "$missing" ]; then
  echo "ok: the proxies still log every message the diagnostics show"
else
  fail "the proxies no longer log: $missing"
fi

# --- operator ----------------------------------------------------------------
# A fake kubectl for one Deployment, the operator's unless $FAKE_NS and
# $FAKE_NAME name another, all state under $FAKE_OP:
#   image (+ image.next after image.after polls)  the manager's template image
#   deployment.json                               what `get -o json` answers
#   secret_<name> / configmap_<name>              an input's "<uid>:<rv>" (absent: no file)
#   read-fails                                    every input read fails
#   status-rcs                                    exit codes of successive rollout statuses (default 0)
# Every call is appended to $FAKE_OP/calls.
mkdir -p "$tmp/opbin"
cat >"$tmp/opbin/kubectl" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_OP/calls"
ns="${FAKE_NS:-bex-system}" name="${FAKE_NAME:-bex-controller-manager}"
case "$*" in
  "-n $ns get deployment $name -o jsonpath="*)
    if [ -f "$FAKE_OP/image.next" ]; then
      polls=$(($(cat "$FAKE_OP/image.polls" 2>/dev/null || echo 0) + 1))
      echo "$polls" >"$FAKE_OP/image.polls"
      [ "$polls" -le "$(cat "$FAKE_OP/image.after")" ] || mv "$FAKE_OP/image.next" "$FAKE_OP/image"
    fi
    cat "$FAKE_OP/image" 2>/dev/null || exit 1
    ;;
  "-n $ns get deployment $name -o json")
    cat "$FAKE_OP/deployment.json"
    ;;
  "-n $ns get secret/"* | "-n $ns get configmap/"*)
    [ ! -f "$FAKE_OP/read-fails" ] || { echo "the server is currently unable to handle the request" >&2; exit 1; }
    cat "$FAKE_OP/${4/\//_}" 2>/dev/null || true
    ;;
  "-n $ns rollout status deployment/$name --timeout="*)
    n=$(($(cat "$FAKE_OP/status.n" 2>/dev/null || echo 0) + 1))
    echo "$n" >"$FAKE_OP/status.n"
    rc="$(sed -n "${n}p" "$FAKE_OP/status-rcs" 2>/dev/null)"
    exit "${rc:-0}"
    ;;
  "-n $ns rollout restart deployment/$name") ;;
  "-n $ns annotate deployment $name --overwrite bex.co/start-inputs="*) ;;
  *) echo "unexpected kubectl $*" >&2; exit 2 ;;
esac
EOF
chmod +x "$tmp/opbin/kubectl"

pinned="${IMAGE}@${NEW}" previous="${IMAGE}@${OLD}"
uid=0f5c6a8e-2b1d-4e44-9a7c-6d1e8f0b3a21
# The production manager's env (lego/operator/config/manager/manager.yaml):
# plain values, a fieldRef and one optional secretKeyRef.
manager_spec='{"containers":[{"name":"manager","image":"x","env":[
  {"name":"POD_NAME","valueFrom":{"fieldRef":{"fieldPath":"metadata.name"}}},
  {"name":"BEX_RUNTIME"},
  {"name":"BEX_DISK_SNAPSHOT_S3_SECRET","value":"bex-disk-snapshot"},
  {"name":"BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY","valueFrom":{"secretKeyRef":{"name":"bex-disk-snapshot","key":"BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY","optional":true}}}]}]}'

# op_setup <running image> <recorded inputs, "-" for none> [pod spec json]
# Resets $FAKE_OP to an operator Deployment running <image>.
op_setup() {
  rm -rf "$tmp/op" && mkdir "$tmp/op"
  printf '%s' "$1" >"$tmp/op/image"
  jq -n --arg rec "$2" --argjson spec "${3:-$manager_spec}" '{
    metadata: {annotations: (if $rec == "-" then {} else {"bex.co/start-inputs": $rec} end)},
    spec: {template: {spec: $spec}}}' >"$tmp/op/deployment.json"
}

# op_run <label> <want rc>: runs the operator mode, or $OP_MODE, against $FAKE_OP.
op_run() {
  local got=0
  env PATH="$tmp/opbin:$PATH" FAKE_OP="$tmp/op" "${OP_IMAGE_VAR:-OPERATOR_IMAGE}=${OP_PINNED-$pinned}" \
    ROLL_WAIT_SECONDS="${OP_WAIT:-2}" ROLL_POLL_SECONDS=0.1 "$SCRIPT" "${OP_MODE:-operator}" >"$tmp/out" 2>&1 || got=$?
  if [ "$got" -ne "$2" ]; then
    fail "$1: exit $got, want $2: $(cat "$tmp/out")"
    return 1
  fi
}

restarts() { grep -c "^-n ${FAKE_NS:-bex-system} rollout restart " "$tmp/op/calls" || true; }
statuses() { grep -c "^-n ${FAKE_NS:-bex-system} rollout status " "$tmp/op/calls" || true; }
# The value the run recorded, or "-" when it recorded none.
recorded() {
  local line
  line="$(grep "^-n ${FAKE_NS:-bex-system} annotate " "$tmp/op/calls" || true)"
  [ -n "$line" ] && printf '%s' "${line#*bex.co/start-inputs=}" || printf -- '-'
}

# op_case <label> <want rc> <want restarts> <want record>
op_case() {
  op_run "$1" "$2" || return 0
  local got_restarts got_record
  got_restarts="$(restarts)" got_record="$(recorded)"
  if [ "$got_restarts" != "$3" ]; then
    fail "$1: $got_restarts restart(s), want $3: $(cat "$tmp/out")"
  elif [ "$got_record" != "$4" ]; then
    fail "$1: recorded '$got_record', want '$4'"
  else
    echo "ok: $1"
  fi
}

current="secret/bex-disk-snapshot=${uid}:41"

op_setup "$pinned" "$current" && printf '%s' "${uid}:41" >"$tmp/op/secret_bex-disk-snapshot"
op_case "Argo already rolled the pin and no start input changed: no restart" 0 0 -
if [ "$(statuses)" = 1 ] && grep -q 'not restarted' "$tmp/out"; then
  echo "ok: the unrestarted rollout is still awaited once, and the log says why it stands"
else
  fail "want one rollout status and a 'not restarted' line: $(cat "$tmp/out")"
fi

op_setup "$previous" "$current" && printf '%s' "${uid}:41" >"$tmp/op/secret_bex-disk-snapshot"
printf '%s' "$pinned" >"$tmp/op/image.next" && echo 3 >"$tmp/op/image.after"
op_case "the template reaches the pin after Argo syncs: no restart" 0 0 -

op_setup "$previous" "$current"
OP_WAIT=0 op_case "a template that never gets the pin fails without a restart" 1 0 -
grep -qxF "bex-controller-manager image is ${previous}, want ${pinned}" "$tmp/out" &&
  echo "ok: a timed-out wait names the Deployment, its image and the pin" ||
  fail "a timed-out wait does not name the Deployment: $(cat "$tmp/out")"

op_setup "$pinned" "$current" && : >"$tmp/op/calls"
OP_PINNED="" op_run "no pin recorded for the operator fails at once" 1 &&
  if [ "$(grep -c . "$tmp/op/calls")" -eq 0 ]; then
    echo "ok: no pin recorded for the operator fails at once"
  else
    fail "an empty OPERATOR_IMAGE still called kubectl"
  fi

op_setup "$pinned" "$current" && printf '%s' "${uid}:42" >"$tmp/op/secret_bex-disk-snapshot"
op_case "a Secret it reads at start was rewritten: one restart, then the new record" 0 1 "secret/bex-disk-snapshot=${uid}:42"
if grep -q 'changed: secret/bex-disk-snapshot$' "$tmp/out" && ! grep -q "$uid" "$tmp/out"; then
  echo "ok: the restart names the changed Secret, not its uid or resourceVersion"
else
  fail "the restart's reason is not the Secret's name alone: $(cat "$tmp/out")"
fi
if [ "$(sed -n '$p' "$tmp/op/calls")" = "-n bex-system annotate deployment bex-controller-manager --overwrite bex.co/start-inputs=secret/bex-disk-snapshot=${uid}:42" ] &&
  [ "$(statuses)" = 2 ]; then
  echo "ok: the new record lands only after the restarted rollout converged"
else
  fail "the record was not written last, after a second rollout status: $(cat "$tmp/op/calls")"
fi

op_setup "$pinned" "$current" && printf '%s' "1d2e3f40-0000-4000-8000-000000000000:41" >"$tmp/op/secret_bex-disk-snapshot"
op_case "a Secret it reads at start was deleted and created again: one restart" 0 1 "secret/bex-disk-snapshot=1d2e3f40-0000-4000-8000-000000000000:41"

op_setup "$pinned" "$current"
op_case "a Secret it reads at start was deleted: one restart, recorded absent" 0 1 "secret/bex-disk-snapshot=absent"

op_setup "$pinned" "secret/bex-disk-snapshot=absent"
op_case "an optional Secret still absent: no restart" 0 0 -

op_setup "$pinned" - && printf '%s' "${uid}:41" >"$tmp/op/secret_bex-disk-snapshot"
op_case "no deploy recorded its start inputs yet: one restart, then the record" 0 1 "$current"
grep -q 'no deploy has recorded its start inputs yet' "$tmp/out" &&
  echo "ok: the first record's restart says why" || fail "the first record's restart gives no reason: $(cat "$tmp/out")"

op_setup "$pinned" - '{"containers":[{"name":"manager","env":[{"name":"A","value":"b"}]}]}'
op_case "no Secret or ConfigMap read at start: nothing to record, no restart" 0 0 -

op_setup "$pinned" "$current" && printf '%s' "${uid}:41" >"$tmp/op/secret_bex-disk-snapshot" && printf '1\n0\n' >"$tmp/op/status-rcs"
op_case "a rollout that has not converged: one restart, nothing new to record" 0 1 -

op_setup "$pinned" - && printf '%s' "${uid}:41" >"$tmp/op/secret_bex-disk-snapshot" && printf '1\n0\n' >"$tmp/op/status-rcs"
op_case "a rollout that has not converged with no record yet: one restart, then the record" 0 1 "$current"

op_setup "$pinned" - && printf '%s' "${uid}:41" >"$tmp/op/secret_bex-disk-snapshot" && printf '1\n1\n' >"$tmp/op/status-rcs"
op_case "a rollout that converges neither before nor after its restart fails, recording nothing" 1 1 -

op_setup "$pinned" "$current" && : >"$tmp/op/read-fails"
op_case "start inputs that cannot be read: one restart, recording nothing" 0 1 -

# Every container's env and envFrom count, init containers included, each
# Secret or ConfigMap once, in one sorted record.
op_setup "$pinned" - '{"initContainers":[{"name":"init","env":[{"name":"T","valueFrom":{"secretKeyRef":{"name":"zeta","key":"t"}}}]}],
  "containers":[{"name":"manager","envFrom":[{"configMapRef":{"name":"cfg"}},{"secretRef":{"name":"alpha"}}],
    "env":[{"name":"C","valueFrom":{"configMapKeyRef":{"name":"cfg","key":"c"}}},{"name":"Z","valueFrom":{"secretKeyRef":{"name":"zeta","key":"z"}}}]}]}'
printf 'u1:1' >"$tmp/op/configmap_cfg" && printf 'u2:2' >"$tmp/op/secret_alpha" && printf 'u3:3' >"$tmp/op/secret_zeta"
op_case "env, envFrom and init containers all count as start inputs" 0 1 "configmap/cfg=u1:1,secret/alpha=u2:2,secret/zeta=u3:3"

# A release that adds or drops a reference: Argo's new pods read the new set.
# The added Secret may have been written after they started; the dropped one
# matters to none of them.
op_setup "$pinned" "$current,secret/dropped=${uid}:7" && printf '%s' "${uid}:41" >"$tmp/op/secret_bex-disk-snapshot"
op_case "a release dropped a Secret it read at start: no restart, and a record without it" 0 0 "$current"
op_setup "$pinned" "secret/other=${uid}:7" "$(jq -c '.containers[0].env += [{name: "O", valueFrom: {secretKeyRef: {name: "other", key: "o"}}}]' <<<"$manager_spec")"
printf '%s' "${uid}:7" >"$tmp/op/secret_other" && printf '%s' "${uid}:41" >"$tmp/op/secret_bex-disk-snapshot"
op_case "a release added a Secret it reads at start: one restart" 0 1 "$current,secret/other=${uid}:7"
grep -q 'changed: secret/bex-disk-snapshot$' "$tmp/out" &&
  echo "ok: the restart names the added Secret alone" || fail "the restart does not name the added Secret alone: $(cat "$tmp/out")"

# The operator reloads the certificates it mounts, so a renewed one is not a
# reason to restart it.
op_setup "$pinned" "$current" '{"volumes":[{"name":"webhook-certs","secret":{"secretName":"webhook-server-cert"}}],
  "containers":[{"name":"manager","env":[{"name":"K","valueFrom":{"secretKeyRef":{"name":"bex-disk-snapshot","key":"k"}}}]}]}'
printf '%s' "${uid}:41" >"$tmp/op/secret_bex-disk-snapshot" && printf '%s' "${uid}:99" >"$tmp/op/secret_webhook-server-cert"
op_case "a certificate the operator mounts was renewed: no restart" 0 0 -

# --- api, ssh-gateway, dashboard (w33/m1199) ---------------------------------
# The operator's rule on the three other Deployments a deploy rolls, each in
# its own namespace, by its own container and pin. Their pods read what they
# mount once, at start, so a mounted Secret counts like one named in env.
export FAKE_NS FAKE_NAME
for target in "api bex-system bex-api api OPERATOR_IMAGE" \
  "ssh-gateway bex-system bex-ssh-gateway ssh-gateway OPERATOR_IMAGE" \
  "dashboard dashboard dashboard dashboard DASHBOARD_PINNED_IMAGE"; do
  read -r OP_MODE FAKE_NS FAKE_NAME container OP_IMAGE_VAR <<<"$target"
  spec="$(jq -nc --arg c "$container" '{
    volumes: [{name: "key", secret: {secretName: "host-key"}},
      {name: "bundle", projected: {sources: [{secret: {name: "bundle-key"}}, {configMap: {name: "bundle-ca"}},
        {serviceAccountToken: {path: "token"}}]}},
      {name: "conf", configMap: {name: "conf"}}, {name: "tmp", emptyDir: {}}],
    containers: [{name: $c, env: [{name: "T", valueFrom: {secretKeyRef: {name: "token", key: "t"}}}]}]}')"
  before="configmap/bundle-ca=u1:1,configmap/conf=u2:1,secret/bundle-key=u3:1,secret/host-key=u4:1,secret/token=u5:1"
  # three_setup <running image> <recorded inputs, "-" for none>: every input at its first version.
  three_setup() {
    op_setup "$1" "$2" "$spec"
    printf 'u1:1' >"$tmp/op/configmap_bundle-ca" && printf 'u2:1' >"$tmp/op/configmap_conf"
    printf 'u3:1' >"$tmp/op/secret_bundle-key" && printf 'u4:1' >"$tmp/op/secret_host-key" && printf 'u5:1' >"$tmp/op/secret_token"
  }

  three_setup "$pinned" "$before"
  op_case "$OP_MODE: Argo already rolled the pin and no start input changed: no restart" 0 0 -
  grep -qF "jsonpath={.spec.template.spec.containers[?(@.name==\"$container\")].image}" "$tmp/op/calls" &&
    grep -q "^$FAKE_NAME runs $pinned .*: not restarted\$" "$tmp/out" &&
    echo "ok: $OP_MODE reads the image of the container $container, and the log says why it stands" ||
    fail "$OP_MODE read another container or gave no reason: $(cat "$tmp/op/calls" "$tmp/out")"

  three_setup "$previous" "$before"
  printf '%s' "$pinned" >"$tmp/op/image.next" && echo 3 >"$tmp/op/image.after"
  op_case "$OP_MODE: the template reaches the pin after Argo syncs: no restart" 0 0 -

  three_setup "$previous" "$before"
  OP_WAIT=0 op_case "$OP_MODE: a template that never gets the pin fails without a restart" 1 0 -

  three_setup "$pinned" "$before" && printf 'u5:2' >"$tmp/op/secret_token"
  op_case "$OP_MODE: a Secret in env was rewritten: one restart, then the new record" 0 1 "${before%u5:1}u5:2"

  three_setup "$pinned" "$before" && printf 'u4:2' >"$tmp/op/secret_host-key"
  op_case "$OP_MODE: a mounted Secret was rewritten: one restart, then the new record" 0 1 "${before/host-key=u4:1/host-key=u4:2}"
  grep -q 'changed: secret/host-key$' "$tmp/out" && ! grep -q 'u4' "$tmp/out" &&
    echo "ok: $OP_MODE names the mounted Secret, not its uid or resourceVersion" ||
    fail "$OP_MODE: the restart's reason is not the Secret's name alone: $(cat "$tmp/out")"

  three_setup "$pinned" "$before" && printf 'u1:2' >"$tmp/op/configmap_bundle-ca" && printf 'u3:2' >"$tmp/op/secret_bundle-key"
  op_case "$OP_MODE: a projected Secret and ConfigMap were rewritten: one restart" 0 1 \
    "configmap/bundle-ca=u1:2,configmap/conf=u2:1,secret/bundle-key=u3:2,secret/host-key=u4:1,secret/token=u5:1"

  three_setup "$pinned" "$before" && printf '1\n0\n' >"$tmp/op/status-rcs"
  op_case "$OP_MODE: a rollout that has not converged: one restart, nothing new to record" 0 1 -

  three_setup "$pinned" "$before" && printf '1\n1\n' >"$tmp/op/status-rcs"
  op_case "$OP_MODE: a rollout that converges neither before nor after its restart fails" 1 1 -

  three_setup "$pinned" -
  op_case "$OP_MODE: no deploy recorded its start inputs yet: one restart, then the record" 0 1 "$before"

  three_setup "$pinned" "$before" && : >"$tmp/op/calls"
  OP_PINNED="" op_run "$OP_MODE: no pin recorded fails at once" 1 && [ ! -s "$tmp/op/calls" ] &&
    echo "ok: $OP_MODE: no pin recorded fails at once" || fail "$OP_MODE: an empty $OP_IMAGE_VAR still called kubectl"
done
unset FAKE_NS FAKE_NAME OP_MODE OP_IMAGE_VAR

# --- static-server (w37/m1136) -----------------------------------------------
# A fake kubectl for bex-static-server, all state under $FAKE_SS:
#   image (+ image.next after image.after polls)  the static-server container's template image
#   rollout-rc                                    the exit code of `rollout status` (default 0)
# Every call is appended to $FAKE_SS/calls.
mkdir -p "$tmp/ssbin"
cat >"$tmp/ssbin/kubectl" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_SS/calls"
case "$*" in
  '-n bex-system get deployment bex-static-server -o jsonpath={.spec.template.spec.containers[?(@.name=="static-server")].image}')
    if [ -f "$FAKE_SS/image.next" ]; then
      polls=$(($(cat "$FAKE_SS/image.polls" 2>/dev/null || echo 0) + 1))
      echo "$polls" >"$FAKE_SS/image.polls"
      [ "$polls" -le "$(cat "$FAKE_SS/image.after")" ] || mv "$FAKE_SS/image.next" "$FAKE_SS/image"
    fi
    cat "$FAKE_SS/image" 2>/dev/null || exit 1
    ;;
  "-n bex-system rollout status deployment/bex-static-server --timeout=300s")
    exit "$(cat "$FAKE_SS/rollout-rc" 2>/dev/null || echo 0)"
    ;;
  *) echo "unexpected kubectl $*" >&2; exit 2 ;;
esac
EOF
chmod +x "$tmp/ssbin/kubectl"

# ss_case <label> <want rc> <operator pin> <static-server pin> <running image> [rollout rc] [image.next after N polls]
# Runs the static-server mode; the template's image moves to the static
# server's pin after N polls when given.
ss_case() {
  local label="$1" want="$2" got=0
  rm -rf "$tmp/ss" && mkdir "$tmp/ss" && : >"$tmp/ss/calls"
  printf '%s' "$5" >"$tmp/ss/image"
  [ -z "${6:-}" ] || printf '%s' "$6" >"$tmp/ss/rollout-rc"
  if [ -n "${7:-}" ]; then
    printf '%s' "$4" >"$tmp/ss/image.next" && echo "$7" >"$tmp/ss/image.after"
  fi
  PATH="$tmp/ssbin:$PATH" FAKE_SS="$tmp/ss" OPERATOR_IMAGE="$3" STATIC_SERVER_IMAGE="$4" \
    STATIC_SERVER_WAIT_SECONDS=2 STATIC_SERVER_POLL_SECONDS=0.1 "$SCRIPT" static-server >"$tmp/out" 2>&1 || got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$label: exit $got, want $want: $(cat "$tmp/out")"
    return 1
  fi
  echo "ok: $label (exit $got)"
}
ss_rollouts() { grep -c '^-n bex-system rollout status ' "$tmp/ss/calls" || true; }

# Held: the Deployment names controller= (before config/staticserver took its
# own placeholder) or the held pin; either way nothing is read.
if ss_case "a held pin waits for nothing while the Deployment still runs controller=" 0 "$pinned" "$previous" "$pinned" &&
  [ ! -s "$tmp/ss/calls" ] && grep -qxF "bex-static-server: its pin is held at ${OLD}: no roll to wait for" "$tmp/out"; then
  echo "ok: a held pin reads nothing and says it is held"
else
  fail "a held pin read the cluster or did not say it is held: $(cat "$tmp/ss/calls") $(cat "$tmp/out")"
fi
ss_case "a held pin waits for nothing on the held image either" 0 "$pinned" "$previous" "$previous" || true
if ss_case "a moved pin waits for Argo to put it in the template, then for the rollout" 0 "$pinned" "$pinned" "$previous" "" 3 &&
  [ "$(ss_rollouts)" = 1 ]; then
  echo "ok: a moved pin awaits one rollout"
else
  fail "a moved pin did not await one rollout: $(cat "$tmp/ss/calls")"
fi
if ss_case "a moved pin Argo never puts in the template fails before any rollout" 1 "$pinned" "$pinned" "$previous" &&
  [ "$(ss_rollouts)" = 0 ] && grep -qxF "bex-static-server image is ${previous}, want ${pinned}" "$tmp/out"; then
  echo "ok: a timed-out wait names the Deployment, its image and the pin"
else
  fail "a timed-out image wait rolled out or did not say why: $(cat "$tmp/out")"
fi
ss_case "a rollout that does not finish fails the deploy" 1 "$pinned" "$pinned" "$pinned" 1 || true
ss_case "no pin recorded for the static server fails at once" 1 "$pinned" "" "$pinned" || true
ss_case "no pin recorded for the operator fails at once" 1 "" "$pinned" "$pinned" || true

if [ "$fails" -eq 0 ]; then
  echo "PASS: operator-pins.sh"
else
  echo "FAIL: $fails case(s)" >&2
  exit 1
fi
