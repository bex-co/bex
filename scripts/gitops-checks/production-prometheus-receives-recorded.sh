# shellcheck shell=bash disable=SC2034 # its variables are read by name
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Recorded request-log series (w22/m1206): bex-api's recorder remote-writes
# each minute's request-line counts and latency buckets to production
# Prometheus, so its receiver stays on. Who reaches it is
# platform-network-policies-are-as-reviewed.sh's.
echo "==> production Prometheus receives the recorded request-log series (w22/m1206)"
prom_flags="$(yq -N 'select(.kind == "Application" and .metadata.name == "prometheus") | .spec.source.helm.values' "$tmp/prod-apps.yaml" | yq -o=json -I=0 '.server.extraFlags')"
[ "$prom_flags" = '["web.enable-lifecycle","web.enable-remote-write-receiver"]' ] \
  || { echo "FAIL: production Prometheus's server.extraFlags are $prom_flags; bex-api's request-log recorder needs web.enable-remote-write-receiver (and the chart's own web.enable-lifecycle); change prometheus.yaml, this guard and ADR010 § Recorded request-log series together (w22/m1206)" >&2; fail=1; }

# Cilium policy guards. What each policy admits or denies is
# platform-network-policies-are-as-reviewed.sh's; these hold what no single
# policy's spec shows.
EGRESS="deploy/gitops/base/tenant-node-egress.yaml"
if [ -f "$EGRESS" ]; then
  echo "==> $EGRESS keeps no allow that only a default-denying metadata policy needed"
  obsolete_platform_allows="$(yq -N \
    'select(.kind == "CiliumNetworkPolicy" and
      (.metadata.name == "allow-cluster-autoscaler-kube-apiserver" or .metadata.name == "allow-cnpg-kube-apiserver")) |
      .metadata.name' "$EGRESS" | tr '\n' ' ')"
  [ -z "$obsolete_platform_allows" ] \
    || { echo "FAIL: obsolete egress allows remain after disabling metadata-policy default-deny: $obsolete_platform_allows" >&2; fail=1; }

  echo "==> $EGRESS send-only private-ingress deny refuses only workspace-labeled tenant sources (w6/m640, free web services w8/m130)"
  bash scripts/private-ingress-deny-check.sh "$EGRESS" || fail=1

  # Cilium's policyCIDRMatchMode=nodes lets CIDR rules select node addresses.
  # Every tenant namespace's allow-internet-egress is 0.0.0.0/0 minus private
  # ranges, so with it a pod the node deny leaves out (a CNPG pod) would
  # reach every node's public address on every port. The option's only value is
  # `nodes`, so no Cilium install or config this repository holds may name it.
  # The board (.pm/) holds none, and CI's sparse checkout leaves it out, so a
  # board file git still lists is skipped rather than read as missing.
  echo "==> no Cilium install lets CIDR rules select nodes (policyCIDRMatchMode)"
  # cidr_match_mode_hits reads NUL-separated paths and prints those naming it.
  cidr_match_mode_hits() {
    xargs -0 grep -lIE 'policyCIDRMatchMode|policy-cidr-match-mode' || true
  }
  cidr_match_mode_set="$(git ls-files -z -- '*.yml' '*.yaml' '*.sh' '*.json' '*.tf' '*.tpl' '*.py' \
    ':!scripts/gitops-checks/production-prometheus-receives-recorded.sh' ':!.pm' |
    cidr_match_mode_hits 2>"$tmp/cidr-match.err" | tr '\n' ' ')"
  # A file the scan cannot read is a file it did not check.
  [ ! -s "$tmp/cidr-match.err" ] \
    || { echo "FAIL: the policyCIDRMatchMode scan could not read: $(cat "$tmp/cidr-match.err")" >&2; fail=1; }
  [ -z "$cidr_match_mode_set" ] \
    || { echo "FAIL: Cilium's policyCIDRMatchMode lets the tenant namespaces' 0.0.0.0/0 egress allow select node addresses; remove it from: $cidr_match_mode_set" >&2; fail=1; }
  printf '%s\n' "helm upgrade --install cilium \"\$chart\" --set 'policyCIDRMatchMode={nodes}'" >"$tmp/cidr-match-helm.sh"
  printf 'data:\n  policy-cidr-match-mode: nodes\n' >"$tmp/cidr-match-config.yaml"
  for cidr_match_sample in "$tmp/cidr-match-helm.sh" "$tmp/cidr-match-config.yaml"; do
    [ -n "$(printf '%s\0' "$cidr_match_sample" | cidr_match_mode_hits)" ] \
      || { echo "FAIL: the policyCIDRMatchMode check misses $(cat "$cidr_match_sample")" >&2; fail=1; }
  done

  echo "==> Cilium is installed as the sandbox policies need, and no policy but the edge's admits execd"
  grep -qF -- '--set l7Proxy=true' .github/workflows/app-cluster.yml \
    || { echo "FAIL: sandbox TLS SNI policy requires Cilium l7Proxy=true at cluster bootstrap" >&2; fail=1; }
  # The credential broker's transparent entry (w4/m1208, ADR122 D6) is a
  # CiliumClusterwideEnvoyConfig listener a policy redirects a group sandbox's
  # TCP 443 to; Cilium reads such configs only with envoyConfig.enabled, in
  # production and in the kind matrices that mirror its flags.
  for cilium_install in .github/workflows/app-cluster.yml scripts/verify-egress-gateway.sh scripts/verify-egress-meter.sh scripts/verify-sandbox-transparent-broker.sh; do
    grep -qF -- '--set envoyConfig.enabled=true' "$cilium_install" \
      || { echo "FAIL: $cilium_install must install Cilium with envoyConfig.enabled=true (the sandbox credential broker's transparent listener, w4/m1208)" >&2; fail=1; }
  done
  # Every allow-list sandbox outside a group on a node shares one cluster of
  # that node's Envoy, so its connection bound is sized for sixteen sandboxes
  # at Render's 1,024, in production and in the matrix that proves two hold
  # theirs at once; cilium-envoy reads it only at start, so a change must roll
  # it, and the install checks every node's bootstrap carries it (w41/019).
  for cilium_install in .github/workflows/app-cluster.yml scripts/verify-egress-meter.sh; do
    for envoy_flag in '--set envoy.clusterMaxConnections=16384' '--set envoy.rollOutPods=true'; do
      grep -qF -- "$envoy_flag" "$cilium_install" \
        || { echo "FAIL: $cilium_install must install Cilium with $envoy_flag: each allow-list sandbox outside a group holds Render's 1,024 through its node's Envoy, which reads the bound only at start (w41/019)" >&2; fail=1; }
    done
  done
  grep -qF -- 'sys.exit(n != [16384, 16384])' .github/workflows/app-cluster.yml \
    || { echo "FAIL: .github/workflows/app-cluster.yml must check after the roll that cilium-envoy's egress clusters allow 16,384 connections (w41/019)" >&2; fail=1; }
  # helm upgrade returns before the agents roll, and rolls them at all only when
  # cilium-config's checksum is on their templates: production's install
  # stamps it, watches the operator, cilium and cilium-envoy to Ready and
  # checks that the agents read Envoy configs (w4/m1208/t003).
  for roll_check in '--set rollOutCiliumPods=true' '--set operator.rollOutPods=true' 'rollout status "$r"' 'deploy/cilium-operator ds/cilium ds/cilium-envoy' '{.data.enable-envoy-config}' 'test "$envoy_config" = true'; do
    grep -qF -- "$roll_check" .github/workflows/app-cluster.yml \
      || { echo "FAIL: .github/workflows/app-cluster.yml must watch the Cilium roll (cilium, cilium-envoy) and check enable-envoy-config after the install; missing: $roll_check (w4/m1208)" >&2; fail=1; }
  done

  # Nothing calls OpenSandbox's execd (w22/m957): no policy admits any identity
  # to a sandbox Pod's 44772 but the edge, and only on a Pod that runs none
  # (sandbox-ports-execd-free-ingress).
  execd_admitted="$(yq -N -o=json -I=0 'select(.kind == "CiliumClusterwideNetworkPolicy")' "$EGRESS" | jq -r '
    select(.metadata.name != "sandbox-ports-execd-free-ingress" and .metadata.name != "sandbox-ports-edge-egress") |
    select([.spec.ingress[]?, .spec.egress[]? | .toPorts[]?.ports[]? |
      (.port | tonumber) as $p | $p == 44772 or ($p <= 44772 and (.endPort // 0) >= 44772)] | any) |
    .metadata.name' | sort -u | tr '\n' ' ')"
  [ -z "$execd_admitted" ] \
    || { echo "FAIL: these Cilium policies admit a sandbox Pod's 44772, where an old Pod runs execd: $execd_admitted" >&2; fail=1; }

  # The transparent entry (8087, w4/m1208) is reached only by Cilium's Envoy on
  # a group sandbox's behalf. No egress rule admits it, so a sandbox cannot
  # open it from its own address (the broker refuses that peer too, ADR122 D6).
  egress_ports="$(yq -N '.spec.egress[]?.toPorts[]?.ports[]?.port' "$EGRESS")"
  if grep -qx '8087' <<<"$egress_ports"; then
    echo "FAIL: an egress rule in $EGRESS admits the broker's transparent entry 8087; only Cilium's Envoy may reach it" >&2
    fail=1
  fi

  # The transparent entry's redirect (w4/m1208, ADR122 D6 item 8): the
  # sandbox-credential-broker-redirect policy hands an allow-all group
  # sandbox's world TCP 443 to the sandbox-tcp-443 listener, which tunnels to
  # :8087 from the node's Cilium address with the Pod's address and original
  # destination, which the broker requires.
  BROKER="deploy/gitops/base/sandbox-credential-broker.yaml"
  echo "==> $BROKER tunnels a redirected sandbox connection to the broker with its origin (w4/m1208)"
  grep -qE '^  - sandbox-credential-broker\.yaml( |$)' deploy/gitops/base/kustomization.yaml \
    || { echo "FAIL: deploy/gitops/base/kustomization.yaml must list sandbox-credential-broker.yaml" >&2; fail=1; }
  envoy_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideEnvoyConfig" and .metadata.name == "sandbox-credential-broker") |
      [.metadata.annotations."cec.cilium.io/use-original-source-address",
       (.spec.backendServices | map(.namespace + "/" + .name + ":" + (.number | join(","))) | join(",")),
       (.spec.resources | map(.name) | join(","))] | join("|")' \
    "$BROKER" | tr -d '\n')"
  [ "$envoy_shape" = "false|bex-system/bex-ssh-gateway:8087|sandbox-https,sandbox-tcp-443,bex-system/bex-ssh-gateway:8087" ] \
    || { echo "FAIL: the sandbox-credential-broker Envoy config drifted (original source off, :8087, its two listeners and the gateway cluster): '$envoy_shape'" >&2; fail=1; }
  # Each listener tunnels to :8087 with both headers, hashed by the sandbox's
  # address so one replica holds all of a sandbox's connections and its cap
  # is the sandbox's (w8-routine/m987). sandbox-https reads the SNI, which an
  # allow-list policy's serverNames needs, and closes a connection that sends
  # none rather than pass it on: Cilium's cilium.bpf_metadata runs after the
  # inspector, and a passed-on connection hangs without it. sandbox-tcp-443
  # reads nothing and names the address, which the broker reads the host of.
  listener_shapes="$(yq -N \
    'select(.kind == "CiliumClusterwideEnvoyConfig" and .metadata.name == "sandbox-credential-broker") |
      .spec.resources[] | select(."@type" == "type.googleapis.com/envoy.config.listener.v3.Listener") |
      [.name,
       ((.listener_filters // []) | map(.name) | join(",")),
       ((.continue_on_listener_filters_timeout // false) | tostring),
       (.filter_chains | length | tostring),
       (.filter_chains[0].filters | map(.name) | join(",")),
       .filter_chains[0].filters[0].typed_config.cluster,
       ((.filter_chains[0].filters[0].typed_config.hash_policy // []) | map(keys | join(",")) | join(",")),
       .filter_chains[0].filters[0].typed_config.tunneling_config.hostname,
       (.filter_chains[0].filters[0].typed_config.tunneling_config.headers_to_add | map(.header.key + "=" + .header.value) | join(","))] | join("|")' \
    "$BROKER")"
  broker_headers="X-Bex-Sandbox-Addr=%DOWNSTREAM_REMOTE_ADDRESS%,X-Bex-Original-Dst=%DOWNSTREAM_LOCAL_ADDRESS%"
  want_listeners="sandbox-https|envoy.filters.listener.tls_inspector|false|1|envoy.filters.network.tcp_proxy|bex-system/bex-ssh-gateway:8087|source_ip|%REQUESTED_SERVER_NAME%:443|$broker_headers
sandbox-tcp-443||false|1|envoy.filters.network.tcp_proxy|bex-system/bex-ssh-gateway:8087|source_ip|%DOWNSTREAM_LOCAL_ADDRESS%|$broker_headers"
  [ "$listener_shapes" = "$want_listeners" ] \
    || { printf 'FAIL: the sandbox-credential-broker listeners drifted:\n%s\nwant:\n%s\n' "$listener_shapes" "$want_listeners" >&2; fail=1; }
  # The cluster hashes as the listeners ask (MAGLEV) and lets a node open as
  # many connections as the gateway holds, so the gateway's caps bind.
  cluster_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideEnvoyConfig" and .metadata.name == "sandbox-credential-broker") |
      .spec.resources[] | select(."@type" == "type.googleapis.com/envoy.config.cluster.v3.Cluster") |
      [.name, .lb_policy,
       (.circuit_breakers.thresholds[0] | [.max_connections, .max_pending_requests, .max_requests] | map(tostring) | join(","))] | join("|")' \
    "$BROKER")"
  [ "$cluster_shape" = "bex-system/bex-ssh-gateway:8087|MAGLEV|24576,24576,24576" ] \
    || { echo "FAIL: the sandbox-credential-broker cluster drifted (MAGLEV, 24576 connections a node, both gateway replicas' 12288): '$cluster_shape'" >&2; fail=1; }
  # A sandbox holds Render's per-sandbox connections on its 443 (4,096 under
  # allow-all, 1,024 under allow-list, render.com/docs/outbound-connections),
  # a replica two allow-all sandboxes of one workspace at theirs beside another
  # workspace's, and its memory limit carries them at 90 KiB a passthrough
  # tunnel beside the 768Mi the rest of the gateway is sized to (ADR122 D6
  # item 8 Caps, w8-routine/m987).
  GATEWAY="lego/operator/config/ssh/deployment.yaml"
  transparent_sizing="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "ssh-gateway")' "$GATEWAY" | jq -r '
    .spec.template.spec.containers[0] as $c |
    def env($n): [$c.env[]? | select(.name == $n) | .value] | first;
    [env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS"), env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS_PER_WORKSPACE"),
     env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS_ALLOW_ALL"),
     env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS_ALLOW_LIST"), (env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS_PER_POD") // "unset")] as $caps |
    ($c.resources.limits.memory // "") as $mem |
    if ($mem | test("^[0-9]+Mi$")) | not then "limits.memory=\($mem) must be set in Mi"
    elif ($caps | join(",")) != "12288,8192,4096,1024,unset" then "transparent caps \($caps | join(",")), want 12288,8192,4096,1024 and no _PER_POD"
    elif ($mem | rtrimstr("Mi") | tonumber) < 768 + (12288 * 90 / 1024 | ceil) then "12288 transparent connections need \(768 + (12288 * 90 / 1024 | ceil))Mi, the limit is \($mem)"
    else "ok" end')"
  [ "$transparent_sizing" = "ok" ] \
    || { echo "FAIL: $GATEWAY: $transparent_sizing" >&2; fail=1; }
  # An allow-list sandbox's own policy names the same listener (sessionegress).
  for listener_ref in 'brokerEnvoyConfig   = "sandbox-credential-broker"' 'brokerHTTPSListener = "sandbox-https"'; do
    grep -qF -- "$listener_ref" lego/backend/internal/sessionegress/sandbox.go \
      || { echo "FAIL: lego/backend/internal/sessionegress/sandbox.go must name the broker listener of $BROKER: $listener_ref" >&2; fail=1; }
  done

  # Sandbox Broker CA private key custody (w2/m535/t001): cert-manager issues
  # bex-sandbox-broker-ca in bex-system and ONLY bex-ssh-gateway mounts it;
  # bex-api, operator, and sandbox templates must never reference that Secret,
  # and port 8086 must never be exposed on any external Ingress/IngressRoute.
  echo "==> Sandbox Broker CA custody and cluster-internal broker port (w2/m535)"
  for cfg_dir in lego/operator/config/default lego/operator/config/prod; do
    broker_render="$(kubectl kustomize "$cfg_dir")"
    broker_ca_cert="$(yq -N \
      'select(.kind == "Certificate" and .metadata.name == "bex-sandbox-broker-ca") |
        [.metadata.namespace, (.spec.isCA | tostring), .spec.secretName, .spec.issuerRef.name, .spec.privateKey.algorithm] | join(":")' \
      - <<<"$broker_render" | tr -d '\n')"
    [ "$broker_ca_cert" = "bex-system:true:bex-sandbox-broker-ca:bex-selfsigned-issuer:ECDSA" ] \
      || { echo "FAIL: $cfg_dir bex-sandbox-broker-ca Certificate drifted: '$broker_ca_cert'" >&2; fail=1; }
    broker_ca_mounters="$(yq -N \
      'select((.kind == "Deployment" or .kind == "DaemonSet" or .kind == "StatefulSet") and
        ((.spec.template.spec.volumes[]?.secret.secretName == "bex-sandbox-broker-ca") or
         (.spec.template.spec.containers[]?.env[]?.valueFrom.secretKeyRef.name == "bex-sandbox-broker-ca"))) |
        .metadata.name' - <<<"$broker_render" | sed '/^$/d' | sort | paste -sd, -)"
    [ "$broker_ca_mounters" = "bex-ssh-gateway" ] \
      || { echo "FAIL: $cfg_dir bex-sandbox-broker-ca Secret must be mounted ONLY in bex-ssh-gateway, found: '$broker_ca_mounters'" >&2; fail=1; }
    broker_svc_port="$(yq -N \
      'select(.kind == "Service" and .metadata.name == "bex-ssh-gateway") |
        .spec.ports[] | select(.name == "sandbox-broker") | (.port | tostring) + ":" + .targetPort + ":" + .protocol' \
      - <<<"$broker_render" | tr -d '\n')"
    [ "$broker_svc_port" = "8086:sandbox-broker:TCP" ] \
      || { echo "FAIL: $cfg_dir bex-ssh-gateway Service sandbox-broker port drifted: '$broker_svc_port'" >&2; fail=1; }
    broker_transparent_port="$(yq -N \
      'select(.kind == "Service" and .metadata.name == "bex-ssh-gateway") |
        .spec.ports[] | select(.name == "sbx-transparent") | (.port | tostring) + ":" + .targetPort + ":" + .protocol' \
      - <<<"$broker_render" | tr -d '\n')"
    [ "$broker_transparent_port" = "8087:sbx-transparent:TCP" ] \
      || { echo "FAIL: $cfg_dir bex-ssh-gateway Service sbx-transparent port drifted: '$broker_transparent_port' (w4/m1208)" >&2; fail=1; }
    if yq -e \
      'select(.kind == "Ingress" or .kind == "IngressRoute" or .kind == "IngressRouteTCP") |
        .. | select(. == 8086 or . == "8086" or . == "sandbox-broker" or . == 8087 or . == "8087" or . == "sbx-transparent")' \
      - <<<"$broker_render" >/dev/null 2>&1; then
      echo "FAIL: $cfg_dir exposes sandbox-broker port 8086 or its transparent entry 8087 on an external Ingress/IngressRoute" >&2
      fail=1
    fi
  done
  if grep -qF 'bex-sandbox-broker-ca' deploy/opensandbox/batchsandbox-template.yaml lego/operator/config/api/rbac.yaml deploy/gitops/base/tenant-namespace-clusterroles.yaml; then
    echo "FAIL: bex-sandbox-broker-ca private key Secret must never appear in sandbox templates or tenant/API RBAC" >&2
    fail=1
  fi

  local_cilium="$(kubectl kustomize deploy/gitops/overlays/local | yq -N \
    'select(.kind == "CiliumClusterwideEnvoyConfig" or .kind == "CiliumClusterwideNetworkPolicy" and
      (.metadata.name == "sandbox-egress-default-deny" or
       .metadata.name == "sandbox-egress-legacy-allowlist" or
       .metadata.name == "sandbox-egress-allow-all" or
       .metadata.name == "sandbox-credential-broker-egress" or
       .metadata.name == "sandbox-credential-broker-gateway-ingress" or
       .metadata.name == "sandbox-credential-broker-redirect" or
       .metadata.name == "opensandbox-server-ingress" or
       .metadata.name == "sandbox-exec-gateway-ingress" or
       .metadata.name == "agent-credential-gateway-ingress" or
       .metadata.name == "sandbox-ports-ingress" or
       .metadata.name == "sandbox-ports-execd-free-ingress" or
       .metadata.name == "sandbox-ports-resolver-ingress" or
       .metadata.name == "sandbox-ports-edge-egress" or
       .metadata.name == "opensandbox-server-egress" or
       .metadata.name == "opensandbox-controller-egress")) |
      .metadata.name' - | tr '\n' ' ')"
  [ -z "$local_cilium" ] \
    || { echo "FAIL: non-Cilium local overlay retained sandbox policy resources: $local_cilium" >&2; fail=1; }
fi
