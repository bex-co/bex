#!/usr/bin/env bash
# The bex operator's four GitOps image pins in deploy/gitops/base/bex.yaml
# (w6/m470, docs/ADR021-keyvalue-management.md § 10; w37/m1136), for
# deploy.yml.
#
#   operator-pins.sh write <bex.yaml> <image> <digest>
#       Pins controller= to <digest>, as every deploy did. Each held pin, the
#       SNI proxies' (kv-sni-proxy=, pg-sni-proxy=) and the static server's
#       (static-server=), stays where it is while $PROXY_PIN (a built
#       lego/operator/cmd/proxy-pin) finds its binary (/kv-sni-proxy,
#       /pg-sni-proxy, /staticserver) byte-identical in <digest> for
#       linux/amd64, production's platform, so a deploy that leaves its code
#       alone rolls none of its pods: no proxy closes an external connection,
#       and the static server keeps its caches. Any doubt moves the pin to
#       <digest>, which every deploy did before: $PROXY_PIN unset, failing, or
#       answering anything but one of the two digests. Only a pin line that is
#       missing or repeated fails, since the write-back would target the wrong
#       shape. Appends OPERATOR_IMAGE=, KV_SNI_PROXY_IMAGE=,
#       PG_SNI_PROXY_IMAGE= and STATIC_SERVER_IMAGE= (image@digest) to
#       $GITHUB_ENV when it is set.
#
#   operator-pins.sh operator
#       Waits until the operator Deployment's template carries the image the
#       write-back pinned for controller= ($OPERATOR_IMAGE), then for its
#       rollout. Argo CD rolls the operator on every pin commit, so the deploy
#       does not restart it as well (w5/196): that re-pulled the same digest,
#       a second leader handover and a second sweep of every App. It restarts
#       the operator once only when the rollout has not converged within
#       OPERATOR_SETTLE_SECONDS (default 180), which resets crash backoff, or
#       when an input the manager reads only at start changed since the last
#       deploy: a Secret or ConfigMap its pod template reads through env or
#       envFrom, recorded by uid and resourceVersion in the Deployment's
#       bex.co/start-inputs annotation. Mounted volumes refresh in place.
#       OPERATOR_WAIT_SECONDS (default 600) bounds the image wait.
#
#   operator-pins.sh wait
#       Waits until each SNI proxy DaemonSet's template carries the image the
#       write-back pinned for it ($KV_SNI_PROXY_IMAGE, $PG_SNI_PROXY_IMAGE),
#       then until every node it should run on runs a Ready pod of that
#       template that is not terminating. The image wait comes first because
#       an old, already-Ready DaemonSet looks rolled out before Argo has synced
#       the write-back. The pod wait reads the pods, not `rollout status`:
#       the DaemonSet's status counts each node's oldest pod, so it would wait
#       out every old pod's drain (w6/m518). A held image runs the same bytes,
#       so it is exactly as PROXY-protocol capable as the new one (infra.yml
#       waits for this). SNI_PROXY_WAIT_SECONDS (default 600) bounds each image
#       wait, SNI_PROXY_ROLLOUT_SECONDS (default 300) each pod wait. Both are
#       failure bounds: a longer one only hides why a pod is not Ready. A wait
#       that fails stops there, prints both proxies' state once, without
#       waiting (scripts/ops/lib/sni_proxy_diagnose_public.py, w1/195), and exits 1
#       whatever that prints. The run log is public, so node names print as
#       keyed hashes, and a proxy's log only as far as it can hold no
#       customer's data.
#
#   operator-pins.sh static-server
#       When the write-back moved the static server's pin with the operator's
#       ($STATIC_SERVER_IMAGE is $OPERATOR_IMAGE), waits until the
#       bex-static-server Deployment's template carries it and then for its
#       rollout, so a static server that cannot start fails the deploy. A
#       held pin rolls no pod, so it waits for nothing (w37/m1136).
#       STATIC_SERVER_WAIT_SECONDS (default 600) bounds the image wait,
#       STATIC_SERVER_ROLLOUT_SECONDS (default 300) the rollout: each replica
#       drains for 10 s and then up to 25 s, but `rollout status` counts no
#       terminating pod.
set -euo pipefail

lib="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib"
# The pins the write-back holds while their binary is unchanged.
held=(kv-sni-proxy pg-sni-proxy static-server)

die() {
  echo "operator-pins: $*" >&2
  exit 1
}

is_digest() { [[ "$1" =~ ^sha256:[0-9a-f]{64}$ ]]; }

# KV_SNI_PROXY_IMAGE for kv-sni-proxy.
image_var() { printf '%s_IMAGE' "$(printf '%s' "$1" | tr 'a-z-' 'A-Z_')"; }

# The file in the image a held pin's workload runs: /<pin>, except the static
# server's, which lego/Dockerfile names /staticserver.
pin_binary() {
  case "$1" in
    static-server) echo /staticserver ;;
    *) echo "/$1" ;;
  esac
}

# Rewrite <file> through sed -E <expression>, portably (BSD and GNU sed differ
# on -i) and keeping the file's mode.
rewrite() {
  local tmp
  tmp="$(mktemp)"
  sed -E "$2" "$1" >"$tmp"
  cat "$tmp" >"$1"
  rm -f "$tmp"
}

# The lines `- <name>=<image>@sha256:<digest>` in <file>.
pin_lines() {
  grep -E "^[[:space:]]+- $2=${3//./\\.}@sha256:[0-9a-f]{64}\$" "$1" || true
}

write() {
  local file="$1" image="$2" digest="$3"
  [ -f "$file" ] || die "no $file"
  is_digest "$digest" || die "build emitted an invalid image digest"
  local quoted="${image//./\\.}"
  # The bootstrap value may still be a tag (w1/m7 t002), as before.
  rewrite "$file" "s#^([[:space:]]+- controller=${quoted})(:[^@[:space:]]+|@sha256:[0-9a-f]+)\$#\\1@${digest}#"
  [ "$(pin_lines "$file" controller "$image" | grep -c .)" -eq 1 ] &&
    grep -qF -- "- controller=${image}@${digest}" "$file" ||
    die "expected exactly one controller=${image}@${digest} pin in $file"
  if [ -n "${GITHUB_ENV:-}" ]; then
    echo "OPERATOR_IMAGE=${image}@${digest}" >>"$GITHUB_ENV"
  fi

  local pin binary lines current answer
  for pin in "${held[@]}"; do
    binary="$(pin_binary "$pin")"
    lines="$(pin_lines "$file" "$pin" "$image")"
    [ "$(printf '%s' "$lines" | grep -c .)" -eq 1 ] ||
      die "expected exactly one ${pin}=${image}@sha256: pin in $file"
    current="${lines##*@}"
    answer=""
    if [ "$current" = "$digest" ]; then
      echo "${pin}: already pinned to ${digest}"
    elif [ -z "${PROXY_PIN:-}" ]; then
      echo "${pin}: moved to ${digest}: no proxy-pin command to compare ${binary} with"
    else
      # proxy-pin prints its own kept/moved reason on stderr, into the log.
      if ! answer="$("$PROXY_PIN" -image "$image" -current "$current" -candidate "$digest" \
        -file "$binary" -platform linux/amd64)"; then
        echo "${pin}: moved to ${digest}: proxy-pin failed"
        answer=""
      elif [ "$answer" = "$current" ]; then
        echo "${pin}: kept ${current}: ${binary} is byte-identical in ${digest}"
      elif [ "$answer" = "$digest" ]; then
        echo "${pin}: moved to ${digest}"
      else
        echo "${pin}: moved to ${digest}: proxy-pin answered '${answer}', neither digest"
      fi
    fi
    if [ "$answer" != "$current" ]; then
      answer="$digest"
    fi
    rewrite "$file" "s#^([[:space:]]+- ${pin}=${quoted})@sha256:[0-9a-f]{64}\$#\\1@${answer}#"
    grep -qF -- "- ${pin}=${image}@${answer}" "$file" ||
      die "the ${pin} pin did not land in $file"
    if [ -n "${GITHUB_ENV:-}" ]; then
      echo "$(image_var "$pin")=${image}@${answer}" >>"$GITHUB_ENV"
    fi
  done
}

# Reads a DaemonSet and the pods its selector matches, as two JSON documents on
# stdin, and prints "ready" once the DaemonSet controller has observed its
# generation and each node it should run on (desiredNumberScheduled) has a
# Ready pod of the current template that is not terminating. Otherwise it
# prints what is missing. Old pods that still drain do not count either way.
new_pods_verdict() {
  jq -rs '
    .[0] as $ds | .[1].items as $pods
    | ($ds.metadata.annotations["deprecated.daemonset.template.generation"] // "") as $template
    | ($ds.status.observedGeneration // 0) as $observed
    | ($ds.status.desiredNumberScheduled // 0) as $desired
    | [$pods[] | select(any(.metadata.ownerReferences[]?; .controller == true and .uid == $ds.metadata.uid))] as $owned
    | def counted:
        .metadata.deletionTimestamp == null
        and .metadata.labels["pod-template-generation"] == $template
        and any(.status.conditions[]?; .type == "Ready" and .status == "True");
      def why:
        if .metadata.deletionTimestamp != null then "terminating"
        elif .metadata.labels["pod-template-generation"] != $template then
          "template generation \(.metadata.labels["pod-template-generation"] // "none")"
        else "not Ready" end;
      ([$owned[] | select(counted) | .spec.nodeName] | unique | length) as $ready
    | if $observed < $ds.metadata.generation then
        "generation \($ds.metadata.generation) is not observed yet (observedGeneration \($observed))"
      elif $template == "" then "it has no deprecated.daemonset.template.generation annotation"
      elif $ready >= $desired then "ready"
      else
        "\($ready) of \($desired) nodes run a Ready pod of template generation \($template); other pods: "
        + ([$owned[] | select(counted | not) | "\(.metadata.name) on \(.spec.nodeName // "no node") (\(why))"]
          | if length == 0 then "none" else join(", ") end)
      end'
}

# Waits until new_pods_verdict reads "ready" for <daemonset>, for at most
# SNI_PROXY_ROLLOUT_SECONDS (300, the bound `rollout status` had), and fails
# naming what is missing otherwise.
wait_for_new_pods() {
  local daemonset="$1" bound="${SNI_PROXY_ROLLOUT_SECONDS:-300}"
  local deadline=$((SECONDS + bound)) ds selector pods verdict
  while :; do
    verdict="the DaemonSet or its pods could not be read"
    if ds="$(kubectl -n bex-system get daemonset "${daemonset}" -o json 2>/dev/null)" &&
      selector="$(jq -r '.spec.selector.matchLabels // {} | to_entries | map("\(.key)=\(.value)") | join(",")' <<<"${ds}")" &&
      [ -n "${selector}" ] &&
      pods="$(kubectl -n bex-system get pods -l "${selector}" -o json 2>/dev/null)"; then
      verdict="$(printf '%s\n%s\n' "${ds}" "${pods}" | new_pods_verdict)" || verdict="the DaemonSet or its pods could not be parsed"
    fi
    if [ "${verdict}" = ready ]; then
      echo "${daemonset}: every node runs a Ready pod of the current template"
      return 0
    fi
    ((SECONDS < deadline)) || break
    sleep "${SNI_PROXY_POLL_SECONDS:-5}"
  done
  # The verdict names nodes, which a public log must not (ADR019 §Decision 5).
  echo "${daemonset}: ${verdict} after ${bound}s" | python3 "$lib/public_log.py" >&2 ||
    echo "${daemonset}: not ready after ${bound}s; what is missing could not be redacted for this public log" >&2
  return 1
}

# Waits until <kind> <name>'s template image (read by <jsonpath>) is
# <expected>, polling every <poll> seconds for up to <seconds>, and fails
# naming what it found otherwise.
await_template_image() { # <kind> <name> <jsonpath> <expected> <seconds> <poll>
  local expected="$4" deadline=$((SECONDS + $5)) actual=""
  while :; do
    actual="$(kubectl -n bex-system get "$1" "$2" -o jsonpath="$3" 2>/dev/null || true)"
    [ "${actual}" = "${expected}" ] && break
    ((SECONDS < deadline)) || break
    sleep "$6"
  done
  if [ "${actual}" != "${expected}" ]; then
    echo "$2 image is ${actual:-missing}, want ${expected}" >&2
    return 1
  fi
}

# Both proxies' state after a failed wait, which stops at its first failure, so
# the other proxy is read here too. The caller exits 1 whatever happens here.
diagnose_proxies() {
  python3 "$lib/sni_proxy_diagnose_public.py" \
    "bex-pg-sni-proxy=${PG_SNI_PROXY_IMAGE:-}" "bex-kv-sni-proxy=${KV_SNI_PROXY_IMAGE:-}" >&2 ||
    echo "operator-pins: the SNI proxy diagnostics did not finish; the wait failed as above" >&2
}

wait_for_proxies() {
  local proxy daemonset var expected
  for proxy in pg-sni-proxy kv-sni-proxy; do
    daemonset="bex-${proxy}"
    var="$(image_var "$proxy")"
    expected="${!var:-}"
    [ -n "$expected" ] || die "no image was pinned for ${daemonset} (\$${var} is empty): did the write-back run?"
    if ! await_template_image daemonset "$daemonset" '{.spec.template.spec.containers[0].image}' "$expected" \
      "${SNI_PROXY_WAIT_SECONDS:-600}" "${SNI_PROXY_POLL_SECONDS:-5}" ||
      ! wait_for_new_pods "${daemonset}"; then
      diagnose_proxies || true
      exit 1
    fi
  done
}

# The static server's pin moves with the operator's only when /staticserver
# changed. Then Argo rolls bex-static-server onto it, and a replica that cannot
# start fails the deploy instead of passing unseen. A held pin leaves the
# template's image as it runs, so there is nothing to wait for, whatever image
# the Deployment names.
wait_for_static_server() {
  local expected="${STATIC_SERVER_IMAGE:-}" operator_image="${OPERATOR_IMAGE:-}"
  [ -n "$expected" ] || die "no image was pinned for bex-static-server (\$STATIC_SERVER_IMAGE is empty): did the write-back run?"
  [ -n "$operator_image" ] || die "no image was pinned for ${operator} (\$OPERATOR_IMAGE is empty): did the write-back run?"
  if [ "$expected" != "$operator_image" ]; then
    echo "bex-static-server: its pin is held at ${expected##*@}: no roll to wait for"
    return 0
  fi
  await_template_image deployment bex-static-server '{.spec.template.spec.containers[?(@.name=="static-server")].image}' \
    "$expected" "${STATIC_SERVER_WAIT_SECONDS:-600}" "${STATIC_SERVER_POLL_SECONDS:-5}" || exit 1
  kubectl -n bex-system rollout status deployment/bex-static-server --timeout="${STATIC_SERVER_ROLLOUT_SECONDS:-300}s" ||
    die "bex-static-server did not roll out onto ${expected##*@}"
}

operator=bex-controller-manager
inputs_annotation=bex.co/start-inputs

# The Secrets and ConfigMaps the operator Deployment <json> reads through env
# or envFrom, as sorted comma-separated `<kind>/<name>=<uid>:<resourceVersion>`
# (`=absent` for a missing optional one). Fails when one cannot be read.
start_inputs() {
  local refs ref state
  refs="$(jq -r '
    .spec.template.spec | [(.containers // [])[], (.initContainers // [])[]]
    | [.[] | ((.env // [])[] | .valueFrom // empty
          | (.secretKeyRef // empty | "secret/\(.name)"), (.configMapKeyRef // empty | "configmap/\(.name)")),
        ((.envFrom // [])[]
          | (.secretRef // empty | "secret/\(.name)"), (.configMapRef // empty | "configmap/\(.name)"))]
    | unique[]' <<<"$1")" || return 1
  for ref in $refs; do
    state="$(kubectl -n bex-system get "$ref" --ignore-not-found \
      -o jsonpath='{.metadata.uid}:{.metadata.resourceVersion}')" || return 1
    printf '%s=%s\n' "$ref" "${state:-absent}"
  done | paste -sd, -
}

roll_operator() {
  local expected="${OPERATOR_IMAGE:-}"
  [ -n "$expected" ] || die "no image was pinned for ${operator} (\$OPERATOR_IMAGE is empty): did the write-back run?"
  await_template_image deployment "$operator" '{.spec.template.spec.containers[?(@.name=="manager")].image}' \
    "$expected" "${OPERATOR_WAIT_SECONDS:-600}" "${OPERATOR_POLL_SECONDS:-5}" || exit 1

  local reason="" deployment="" inputs="" recorded="" inputs_read=1
  if ! kubectl -n bex-system rollout status "deployment/${operator}" --timeout="${OPERATOR_SETTLE_SECONDS:-180}s"; then
    reason="its rollout has not converged"
  fi
  deployment="$(kubectl -n bex-system get deployment "$operator" -o json)" &&
    recorded="$(jq -r --arg key "$inputs_annotation" '.metadata.annotations[$key] // ""' <<<"$deployment")" &&
    inputs="$(start_inputs "$deployment")" || inputs_read=0
  if [ -z "$reason" ]; then
    if [ "$inputs_read" -eq 0 ]; then
      reason="its start inputs could not be read"
    elif [ -z "$recorded" ] && [ -n "$inputs" ]; then
      reason="no deploy has recorded its start inputs yet"
    elif [ "$inputs" != "$recorded" ]; then
      # Names only: the uid and resourceVersion stay out of the public log.
      reason="a Secret or ConfigMap it reads at start changed: $(comm -3 \
        <(tr , '\n' <<<"$recorded" | sort) <(tr , '\n' <<<"$inputs" | sort) |
        tr -d '\t' | cut -d= -f1 | sort -u | paste -sd' ' -)"
    fi
  fi

  if [ -n "$reason" ]; then
    echo "restarting ${operator} once: ${reason}"
    kubectl -n bex-system rollout restart "deployment/${operator}"
    kubectl -n bex-system rollout status "deployment/${operator}" --timeout=300s ||
      die "${operator} did not converge after its restart"
  else
    echo "${operator} runs ${expected} from Argo's rollout and its start inputs are unchanged: not restarted"
  fi
  # Every running pod started after these inputs were written: record them.
  if [ "$inputs_read" -eq 1 ] && [ "$inputs" != "$recorded" ]; then
    kubectl -n bex-system annotate deployment "$operator" --overwrite "${inputs_annotation}=${inputs}"
  fi
}

case "${1:-}" in
  write)
    [ "$#" -eq 4 ] || die "usage: operator-pins.sh write <bex.yaml> <image> <digest>"
    write "$2" "$3" "$4"
    ;;
  wait)
    [ "$#" -eq 1 ] || die "usage: operator-pins.sh wait"
    wait_for_proxies
    ;;
  operator)
    [ "$#" -eq 1 ] || die "usage: operator-pins.sh operator"
    roll_operator
    ;;
  static-server)
    [ "$#" -eq 1 ] || die "usage: operator-pins.sh static-server"
    wait_for_static_server
    ;;
  *)
    die "usage: operator-pins.sh write <bex.yaml> <image> <digest> | wait | operator | static-server"
    ;;
esac
