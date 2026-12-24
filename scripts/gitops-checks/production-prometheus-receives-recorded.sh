# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Recorded request-log series (w22/m1206): bex-api's recorder remote-writes
# each minute's request-line counts and latency buckets to production
# Prometheus, so its receiver stays on; and the receiver writes whatever
# reaches it, so monitoring admits only itself and bex-system.
echo "==> production Prometheus receives the recorded request-log series, from bex-system and monitoring only (w22/m1206)"
prom_flags="$(yq -N 'select(.kind == "Application" and .metadata.name == "prometheus") | .spec.source.helm.values' "$tmp/prod-apps.yaml" | yq -o=json -I=0 '.server.extraFlags')"
[ "$prom_flags" = '["web.enable-lifecycle","web.enable-remote-write-receiver"]' ] \
  || { echo "FAIL: production Prometheus's server.extraFlags are $prom_flags; bex-api's request-log recorder needs web.enable-remote-write-receiver (and the chart's own web.enable-lifecycle); change prometheus.yaml, this guard and ADR010 § Recorded request-log series together (w22/m1206)" >&2; fail=1; }
monitoring_peers="$(yq ea -o=json -I=0 '[select(.kind == "NetworkPolicy" and .metadata.name == "deny-tenant-ingress" and .metadata.namespace == "monitoring")] | map([.spec.podSelector, .spec.ingress[].from[].namespaceSelector.matchLabels["kubernetes.io/metadata.name"]])' deploy/gitops/base/network-policies.yaml)"
[ "$monitoring_peers" = '[[{},"monitoring","bex-system"]]' ] \
  || { echo "FAIL: monitoring's deny-tenant-ingress must admit only monitoring and bex-system to every pod ($monitoring_peers): Prometheus's remote-write receiver keeps whatever any peer writes (w22/m1206)" >&2; fail=1; }

# Operator day-to-day RBAC guard (w7/m37, docs/ADR019-infra-credentials.md): the
# scoped ClusterRole must NOT grant write verbs on cluster-administrative resources
# (namespaces, ClusterRoles, ClusterRoleBindings, nodes, or CRDs). Day-to-day ops
# need read + exec + one-shot-job; admin writes are break-glass territory.
DAYTODAY_RBAC="deploy/gitops/base/operator-daytoday-rbac.yaml"
if [ -f "$DAYTODAY_RBAC" ]; then
  echo "==> $DAYTODAY_RBAC does not grant admin writes"
  dangerous_write="$(yq -N \
    '. | select(.kind == "ClusterRole" and .metadata.name == "bex-operator-day-to-day") |
      .rules[] | select(.verbs[] | test("^(create|update|patch|delete|deletecollection)$")) |
      .resources[]?' \
    "$DAYTODAY_RBAC" \
    | grep -E '^(namespaces|clusterroles|clusterrolebindings|nodes|customresourcedefinitions)$' \
    || true)"
  if [ -n "$dangerous_write" ]; then
    echo "FAIL: bex-operator-day-to-day ClusterRole grants write access to admin resources: $dangerous_write" >&2
    fail=1
  fi
fi

# Tenant-node egress policy guards. The deny policy must
# carve out CNPG-managed pods (cnpg.io/cluster label) so CNPG init/instance
# pods can reach the Kubernetes API (10.96.0.1:443). The workspace label stays
# on CNPG pods (same-workspace isolation needs it), so the fix is a
# DoesNotExist clause in the deny's matchExpressions, not a label removal.
# Deny-overrides-allow means silently removing this exclusion breaks managed
# Postgres on any fresh tenant node — this guard catches that regression in CI.
#
# The label-independent metadata deny selects every apps-namespace endpoint.
# It must explicitly disable default-deny so non-App platform workloads (CNPG,
# backup-purge Jobs, and the autoscaler) retain their ordinary egress. App Pods
# remain default-denied by their operator-managed Kubernetes NetworkPolicy.
EGRESS="deploy/gitops/base/tenant-node-egress.yaml"
if [ -f "$EGRESS" ]; then
  echo "==> $EGRESS CNPG exclusion from node/metadata deny"
  cnpg_excl="$(yq -N \
    'select(.kind == "CiliumNetworkPolicy" and .metadata.name == "deny-tenant-node-and-metadata-egress") |
      .spec.endpointSelector.matchExpressions[] | select(.key == "cnpg.io/cluster") | .operator' \
    "$EGRESS")"
  [ "$cnpg_excl" = "DoesNotExist" ] \
    || { echo "FAIL: deny-tenant-node-and-metadata-egress must exclude cnpg.io/cluster pods (DoesNotExist matchExpression) — CNPG init pods need k8s API reachability (w7/m33)" >&2; fail=1; }

  echo "==> $EGRESS metadata deny does not enable namespace-wide default-deny"
  metadata_deny_shape="$(yq -N \
    'select(.kind == "CiliumNetworkPolicy" and .metadata.name == "deny-metadata-egress-all-pods") |
      [.metadata.namespace,
       (.spec.enableDefaultDeny.egress | tostring),
       (.spec.egressDeny | length | tostring),
       (.spec.egressDeny[0].toCIDR | join(",")),
       ((.spec.egress // []) | length | tostring)] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$metadata_deny_shape" = "default:false:1:169.254.0.0/16:0" ] \
    || { echo "FAIL: deny-metadata-egress-all-pods must deny only metadata without enabling default-deny; got '$metadata_deny_shape'" >&2; fail=1; }

  obsolete_platform_allows="$(yq -N \
    'select(.kind == "CiliumNetworkPolicy" and
      (.metadata.name == "allow-cluster-autoscaler-kube-apiserver" or .metadata.name == "allow-cnpg-kube-apiserver")) |
      .metadata.name' "$EGRESS" | tr '\n' ' ')"
  [ -z "$obsolete_platform_allows" ] \
    || { echo "FAIL: obsolete egress allows remain after disabling metadata-policy default-deny: $obsolete_platform_allows" >&2; fail=1; }

  echo "==> $EGRESS free-plan SMTP deny refuses exactly TCP 25/465/587 (w8/m127)"
  smtp_deny_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "deny-free-plan-smtp-egress") |
      [.spec.endpointSelector.matchLabels."app.bex.co/free-plan",
       (.spec.enableDefaultDeny.egress | tostring),
       (.spec.egressDeny | length | tostring),
       (.spec.egressDeny[0].toEntities | join(",")),
       ([.spec.egressDeny[0].toPorts[].ports[] | .protocol + "/" + .port] | join(",")),
       ((.spec.egress // []) | length | tostring)] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$smtp_deny_shape" = "true:false:1:world:TCP/25,TCP/465,TCP/587:0" ] \
    || { echo "FAIL: deny-free-plan-smtp-egress must select app.bex.co/free-plan=true, keep enableDefaultDeny.egress=false and deny only TCP 25/465/587 to world; got '$smtp_deny_shape'" >&2; fail=1; }

  echo "==> $EGRESS send-only private-ingress deny refuses only workspace-labeled tenant sources (w6/m640, free web services w8/m130)"
  bash scripts/private-ingress-deny-check.sh "$EGRESS" || fail=1

  # The allow is additive (enableDefaultDeny.egress=false strands no CNPG pod in
  # a namespace without default-deny), it reaches the API server only on 443
  # and the 6443 backend (the control-plane nodes carry the kube-apiserver
  # identity), and no host/remote-node egressDeny ever selects CNPG pods: the
  # control-plane nodes are those entities too (w7/004). The check also runs
  # against the shapes it must refuse, so a weakened check fails here too.
  echo "==> CNPG apiserver allow is additive and reaches the API server on its ports only"
  DSCTL="deploy/gitops/base/datastore-control-egress.yaml"
  cnpg_allow_want="false:Exists:0:1:toEntities,toPorts:kube-apiserver:TCP/443-443,TCP/6443-6443"
  cnpg_allow_shape() {
    yq -N \
      'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "allow-cnpg-apiserver-egress") |
        [(.spec.enableDefaultDeny.egress | tostring),
         (.spec.endpointSelector.matchExpressions[] | select(.key == "cnpg.io/cluster") | .operator),
         ((.spec.egressDeny // []) | length | tostring),
         ((.spec.egress // []) | length | tostring),
         (.spec.egress[0] | keys | sort | join(",")),
         (.spec.egress[0].toEntities | join(",")),
         ([.spec.egress[0].toPorts[].ports[] | .protocol + "/" + .port + "-" + ((.endPort // .port) | tostring)] | join(","))] | join(":")' \
      "$1" | tr -d '\n'
  }
  cnpg_allow_shape_now="$(cnpg_allow_shape "$DSCTL")"
  [ "$cnpg_allow_shape_now" = "$cnpg_allow_want" ] \
    || { echo "FAIL: allow-cnpg-apiserver-egress must select cnpg.io/cluster Exists with enableDefaultDeny.egress=false and no egressDeny, in one rule allowing ONLY kube-apiserver on TCP 443 and 6443 (want '$cnpg_allow_want', got '$cnpg_allow_shape_now'). A rule that enables default-deny strands every CNPG cluster in a namespace without one (ADR043 D8.3); a host/remote-node deny cuts managed Postgres off the API server (w7/004)" >&2; fail=1; }
  for cnpg_allow_mutation in \
    'del(.spec.egress[0].toPorts)' \
    '.spec.egress[0].toPorts[0].ports += [{"port": "10250", "protocol": "TCP"}]' \
    '.spec.egress[0].toPorts[0].ports[1].endPort = 65535' \
    '.spec.egress[0].toPorts[0].ports[0].protocol = "ANY"' \
    '.spec.egress[0].toEntities += ["remote-node"]' \
    '.spec.egress += [{"toEntities": ["host"]}]' \
    '.spec.egressDeny = [{"toEntities": ["host", "remote-node"]}]' \
    '.spec.enableDefaultDeny.egress = true' \
    '.spec.endpointSelector.matchExpressions[0].operator = "DoesNotExist"'; do
    yq "$cnpg_allow_mutation" "$DSCTL" >"$tmp/cnpg-allow-mutated.yaml"
    [ "$(cnpg_allow_shape "$tmp/cnpg-allow-mutated.yaml")" != "$cnpg_allow_want" ] \
      || { echo "FAIL: the allow-cnpg-apiserver-egress check accepts the mutation: $cnpg_allow_mutation" >&2; fail=1; }
  done

  # Cilium's policyCIDRMatchMode=nodes lets CIDR rules select node addresses.
  # Every tenant namespace's allow-internet-egress is 0.0.0.0/0 minus private
  # ranges, so with it a pod the node deny leaves out (CNPG pods, above) would
  # reach every node's public address on every port. The option's only value is
  # `nodes`, so no Cilium install or config this repository holds may name it.
  echo "==> no Cilium install lets CIDR rules select nodes (policyCIDRMatchMode)"
  # cidr_match_mode_hits reads NUL-separated paths and prints those naming it.
  cidr_match_mode_hits() {
    xargs -0 grep -lIE 'policyCIDRMatchMode|policy-cidr-match-mode' || true
  }
  cidr_match_mode_set="$(git ls-files -z -- '*.yml' '*.yaml' '*.sh' '*.json' '*.tf' '*.tpl' '*.py' \
    ':!scripts/gitops-checks/production-prometheus-receives-recorded.sh' | cidr_match_mode_hits | tr '\n' ' ')"
  [ -z "$cidr_match_mode_set" ] \
    || { echo "FAIL: Cilium's policyCIDRMatchMode lets the tenant namespaces' 0.0.0.0/0 egress allow select node addresses; remove it from: $cidr_match_mode_set" >&2; fail=1; }
  printf '%s\n' "helm upgrade --install cilium \"\$chart\" --set 'policyCIDRMatchMode={nodes}'" >"$tmp/cidr-match-helm.sh"
  printf 'data:\n  policy-cidr-match-mode: nodes\n' >"$tmp/cidr-match-config.yaml"
  for cidr_match_sample in "$tmp/cidr-match-helm.sh" "$tmp/cidr-match-config.yaml"; do
    [ -n "$(printf '%s\0' "$cidr_match_sample" | cidr_match_mode_hits)" ] \
      || { echo "FAIL: the policyCIDRMatchMode check misses $(cat "$cidr_match_sample")" >&2; fail=1; }
  done

  echo "==> sandbox Cilium DNS/FQDN/SNI and lifecycle-server egress boundaries"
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
  sandbox_selector="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-default-deny") |
      .spec.endpointSelector.matchLabels."app.bex.co/regime"' "$EGRESS" | tr -d '\n')"
  [ "$sandbox_selector" = "sandbox" ] \
    || { echo "FAIL: sandbox egress policy must select app.bex.co/regime=sandbox" >&2; fail=1; }

  structural_positive_rules="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-default-deny") |
      (.spec.egress | length)' "$EGRESS" | tr -d '\n')"
  [ "$structural_positive_rules" = "0" ] \
    || { echo "FAIL: structural sandbox default-deny regained positive egress rules" >&2; fail=1; }

  legacy_selector="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-legacy-allowlist") |
      [.spec.endpointSelector.matchLabels."app.bex.co/regime",
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/agent-session") | .operator),
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/egress") | .operator)] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$legacy_selector" = "sandbox:DoesNotExist:DoesNotExist" ] \
    || { echo "FAIL: legacy sandbox egress policy must exclude agent sessions and Render-policy sandboxes (bex.co/egress): '$legacy_selector'" >&2; fail=1; }

  # Render's allow-all sandbox posture (w32/m283): any public destination, but
  # only for Pods bex stamped allow-all, never agent sessions, never a private,
  # loopback, link-local or reserved range, and never an entity rule (which
  # would admit nodes or the cluster). The structural deny above still wins.
  allow_all_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-allow-all") |
      [.spec.endpointSelector.matchLabels."app.bex.co/regime",
       .spec.endpointSelector.matchLabels."bex.co/egress",
       (.spec.endpointSelector.matchLabels | length | tostring),
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/agent-session") | .operator),
       (.spec.egress | length | tostring),
       (.spec.egress[0].toEndpoints[0].matchLabels."k8s:k8s-app"),
       .spec.egress[0].toPorts[0].ports[0].port,
       (.spec.egress[1].toCIDRSet | map(.cidr) | join(",")),
       ((.spec.egressDeny // []) | length | tostring)] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$allow_all_shape" = "sandbox:allow-all:2:DoesNotExist:2:kube-dns:53:0.0.0.0/0,::/0:0" ] \
    || { echo "FAIL: sandbox-egress-allow-all shape is '$allow_all_shape'" >&2; fail=1; }
  allow_all_excepts="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-allow-all") |
      .spec.egress[1].toCIDRSet[].except[]' "$EGRESS" | sort | paste -sd, -)"
  [ "$allow_all_excepts" = "0.0.0.0/8,10.0.0.0/8,100.64.0.0/10,127.0.0.0/8,169.254.0.0/16,172.16.0.0/12,192.0.0.0/24,192.168.0.0/16,198.18.0.0/15,224.0.0.0/4,240.0.0.0/4,::1/128,fc00::/7,fe80::/10,ff00::/8" ] \
    || { echo "FAIL: sandbox-egress-allow-all except list drifted: '$allow_all_excepts'" >&2; fail=1; }
  if yq -e \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-allow-all") |
      .spec.egress[] | select(has("toEntities") or has("toServices") or has("toCIDR") or has("toFQDNs"))' \
    "$EGRESS" >/dev/null 2>&1; then
    echo "FAIL: sandbox-egress-allow-all carries an entity/service/CIDR/FQDN rule beyond its excepted CIDR set" >&2
    fail=1
  fi

  expected_sandbox_names=$'api.anthropic.com\napi.github.com\napi.openai.com\nfiles.pythonhosted.org\ngithub.com\nobjects.githubusercontent.com\npypi.org\nraw.githubusercontent.com\nregistry.npmjs.org'
  expected_sandbox_dns_names=$'api.anthropic.com\napi.github.com\napi.openai.com\nbex-ssh-gateway.bex-system.svc.cluster.local\nfiles.pythonhosted.org\ngithub.com\nobjects.githubusercontent.com\npypi.org\nraw.githubusercontent.com\nregistry.npmjs.org'
  dns_names="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-legacy-allowlist") |
      .spec.egress[].toPorts[]?.rules.dns[]?.matchName' "$EGRESS" | sort)"
  fqdn_names="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-legacy-allowlist") |
      .spec.egress[].toFQDNs[]?.matchName' "$EGRESS" | sort)"
  sni_names="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-legacy-allowlist") |
      .spec.egress[].toPorts[]?.serverNames[]?' "$EGRESS" | sort)"
  [ "$dns_names" = "$expected_sandbox_dns_names" ] \
    || { echo "FAIL: sandbox dns_names allowlist drifted: $dns_names" >&2; fail=1; }
  for surface in fqdn_names sni_names; do
    actual="${!surface}"
    [ "$actual" = "$expected_sandbox_names" ] \
      || { echo "FAIL: sandbox $surface allowlist drifted: $actual" >&2; fail=1; }
  done
  if yq -e \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and
      (.metadata.name == "sandbox-egress-default-deny" or .metadata.name == "sandbox-egress-legacy-allowlist")) |
      .. | select(tag == "!!str" and (test("\\*") or . == "world" or . == "0.0.0.0/0"))' \
    "$EGRESS" >/dev/null 2>&1; then
    echo "FAIL: sandbox egress policy contains a wildcard/world/public-CIDR allow" >&2
    fail=1
  fi
  sandbox_deny="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-default-deny") |
      [(.spec.egressDeny[0].toEntities | sort | join(",")),
       (.spec.egressDeny[1].toCIDR | sort | join(",")),
       (.spec.egressDeny[2].toCIDR | sort | join(",")),
       .spec.egressDeny[2].toPorts[0].ports[0].port,
       .spec.egressDeny[2].toPorts[0].ports[0].protocol] | join(":")' "$EGRESS" | tr -d '\n')"
  [ "$sandbox_deny" = "host,kube-apiserver,remote-node:169.254.0.0/16,fe80::/10:10.0.0.0/8,100.64.0.0/10,172.16.0.0/12,192.168.0.0/16,fc00::/7:443:TCP" ] \
    || { echo "FAIL: sandbox host/node/metadata/private-rebinding deny is '$sandbox_deny'" >&2; fail=1; }

  # Nothing calls OpenSandbox's execd (w22/m957): no policy admits any identity
  # to a sandbox Pod's 44772 but the edge, and only on a Pod that runs none
  # (sandbox-ports-execd-free-ingress, checked below).
  execd_admitted="$(yq -N -o=json -I=0 'select(.kind == "CiliumClusterwideNetworkPolicy")' "$EGRESS" | jq -r '
    select(.metadata.name != "sandbox-ports-execd-free-ingress" and .metadata.name != "sandbox-ports-edge-egress") |
    select([.spec.ingress[]?, .spec.egress[]? | .toPorts[]?.ports[]? |
      (.port | tonumber) as $p | $p == 44772 or ($p <= 44772 and (.endPort // 0) >= 44772)] | any) |
    .metadata.name' | sort -u | tr '\n' ' ')"
  [ -z "$execd_admitted" ] \
    || { echo "FAIL: these Cilium policies admit a sandbox Pod's 44772, where an old Pod runs execd: $execd_admitted" >&2; fail=1; }

  agent_driver_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-agent-driver-ingress") |
      [.spec.endpointSelector.matchLabels."app.bex.co/regime",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:app.kubernetes.io/name",
       .spec.ingress[0].toPorts[0].ports[0].protocol,
       .spec.ingress[0].toPorts[0].ports[0].port] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$agent_driver_ingress" = "sandbox:bex-system:bex-ssh-gateway:bex-ssh-gateway:TCP:8787" ] \
    || { echo "FAIL: agent-driver ingress identity is '$agent_driver_ingress'" >&2; fail=1; }

  server_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-ingress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingress | length | tostring),
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingress[0].toPorts | length | tostring),
       .spec.ingress[0].toPorts[0].ports[0].protocol,
       .spec.ingress[0].toPorts[0].ports[0].port] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$server_ingress" = "opensandbox-system:opensandbox-server:1:bex-system:bex-api:bex-api:1:TCP:8077" ] \
    || { echo "FAIL: lifecycle-server ingress identity is '$server_ingress'" >&2; fail=1; }

  exec_gateway_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-exec-gateway-ingress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingressDeny | length | tostring),
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:app.kubernetes.io/name",
       .spec.ingress[0].toPorts[0].ports[0].protocol,
       .spec.ingress[0].toPorts[0].ports[0].port] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$exec_gateway_ingress" = "bex-system:bex-ssh-gateway:bex-ssh-gateway:4:bex-system:bex-api:bex-api:TCP:8081" ] \
    || { echo "FAIL: sandbox exec-gateway ingress identity is '$exec_gateway_ingress'" >&2; fail=1; }
  exec_gateway_deny_keys="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-exec-gateway-ingress") |
      .spec.ingressDeny[].fromEndpoints[]?.matchExpressions[]?.key' "$EGRESS" | sort)"
  [ "$exec_gateway_deny_keys" = $'k8s:app.kubernetes.io/name\nk8s:io.cilium.k8s.policy.serviceaccount\nk8s:io.kubernetes.pod.namespace' ] \
    || { echo "FAIL: sandbox exec-gateway deny complement drifted: '$exec_gateway_deny_keys'" >&2; fail=1; }

  # Public sandbox ports (w22/m937): the edge reaches /v1/sandboxes Pods on every
  # TCP port but 44772 and no agent-session Pod, and 44772 only on a Pod that
  # runs no execd (bex.co/execd=none, w22/m957), and bex-api's :8095 resolve
  # verb admits the edge alone. Each side is pinned by exact identity.
  sandbox_ports_ingress="$(yq -N -o=json -I=0 \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-ports-ingress")' "$EGRESS" | jq -cS '
      {"selector": .spec.endpointSelector, "rules": (.spec.ingress | length), "denies": (.spec.ingressDeny | length),
       "from": .spec.ingress[0].fromEndpoints, "ports": .spec.ingress[0].toPorts}')"
  [ "$sandbox_ports_ingress" = '{"denies":0,"from":[{"matchLabels":{"k8s:app.kubernetes.io/name":"bex-sandbox-ports","k8s:io.cilium.k8s.policy.serviceaccount":"bex-sandbox-ports","k8s:io.kubernetes.pod.namespace":"bex-system"}}],"ports":[{"ports":[{"endPort":44771,"port":"1","protocol":"TCP"},{"endPort":65535,"port":"44773","protocol":"TCP"}]}],"rules":1,"selector":{"matchExpressions":[{"key":"bex.co/sandbox-id","operator":"Exists"},{"key":"bex.co/agent-session","operator":"DoesNotExist"}],"matchLabels":{"app.bex.co/regime":"sandbox"}}}' ] \
    || { echo "FAIL: sandbox-ports ingress is '$sandbox_ports_ingress': only the edge, only /v1/sandboxes Pods, every TCP port but 44772" >&2; fail=1; }
  sandbox_ports_execd_free="$(yq -N -o=json -I=0 \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-ports-execd-free-ingress")' "$EGRESS" | jq -cS '
      {"selector": .spec.endpointSelector, "rules": (.spec.ingress | length), "denies": (.spec.ingressDeny | length),
       "from": .spec.ingress[0].fromEndpoints, "ports": .spec.ingress[0].toPorts}')"
  [ "$sandbox_ports_execd_free" = '{"denies":0,"from":[{"matchLabels":{"k8s:app.kubernetes.io/name":"bex-sandbox-ports","k8s:io.cilium.k8s.policy.serviceaccount":"bex-sandbox-ports","k8s:io.kubernetes.pod.namespace":"bex-system"}}],"ports":[{"ports":[{"port":"44772","protocol":"TCP"}]}],"rules":1,"selector":{"matchExpressions":[{"key":"bex.co/sandbox-id","operator":"Exists"},{"key":"bex.co/agent-session","operator":"DoesNotExist"}],"matchLabels":{"app.bex.co/regime":"sandbox","bex.co/execd":"none"}}}' ] \
    || { echo "FAIL: sandbox-ports-execd-free-ingress is '$sandbox_ports_execd_free': only the edge, only 44772, only /v1/sandboxes Pods labelled bex.co/execd=none" >&2; fail=1; }
  sandbox_ports_egress="$(yq -N -o=json -I=0 \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-ports-edge-egress")' "$EGRESS" | jq -cS '
      {"selector": .spec.endpointSelector.matchLabels, "rules": (.spec.egress | length),
       "sandbox": .spec.egress[2], "execdFree": .spec.egress[3], "api": .spec.egress[1]}')"
  [ "$sandbox_ports_egress" = '{"api":{"toEndpoints":[{"matchLabels":{"k8s:app.kubernetes.io/name":"bex-api","k8s:io.cilium.k8s.policy.serviceaccount":"bex-api","k8s:io.kubernetes.pod.namespace":"bex-system"}}],"toPorts":[{"ports":[{"port":"8095","protocol":"TCP"}]}]},"execdFree":{"toEndpoints":[{"matchExpressions":[{"key":"k8s:bex.co/sandbox-id","operator":"Exists"},{"key":"k8s:bex.co/agent-session","operator":"DoesNotExist"}],"matchLabels":{"k8s:app.bex.co/regime":"sandbox","k8s:bex.co/execd":"none"}}],"toPorts":[{"ports":[{"port":"44772","protocol":"TCP"}]}]},"rules":4,"sandbox":{"toEndpoints":[{"matchExpressions":[{"key":"k8s:bex.co/sandbox-id","operator":"Exists"},{"key":"k8s:bex.co/agent-session","operator":"DoesNotExist"}],"matchLabels":{"k8s:app.bex.co/regime":"sandbox"}}],"toPorts":[{"ports":[{"endPort":44771,"port":"1","protocol":"TCP"},{"endPort":65535,"port":"44773","protocol":"TCP"}]}]},"selector":{"k8s:app.kubernetes.io/name":"bex-sandbox-ports","k8s:io.cilium.k8s.policy.serviceaccount":"bex-sandbox-ports","k8s:io.kubernetes.pod.namespace":"bex-system"}}' ] \
    || { echo "FAIL: sandbox-ports edge egress is '$sandbox_ports_egress': DNS, bex-api :8095, /v1/sandboxes Pods but 44772, and 44772 of Pods labelled bex.co/execd=none, nothing else" >&2; fail=1; }
  resolver_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-ports-resolver-ingress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingressDeny | length | tostring),
       ([.spec.ingressDeny[].toPorts[0].ports[0].port] | unique | join(",")),
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:app.kubernetes.io/name",
       .spec.ingress[0].toPorts[0].ports[0].protocol,
       .spec.ingress[0].toPorts[0].ports[0].port] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$resolver_ingress" = "bex-system:bex-api:bex-api:4:8095:bex-system:bex-sandbox-ports:bex-sandbox-ports:TCP:8095" ] \
    || { echo "FAIL: sandbox-ports resolver ingress identity is '$resolver_ingress'" >&2; fail=1; }
  resolver_deny_values="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-ports-resolver-ingress") |
      .spec.ingressDeny[].fromEndpoints[]?.matchExpressions[]? | .key + "=" + (.values | join(","))' "$EGRESS" | sort | paste -sd' ' -)"
  [ "$resolver_deny_values" = "k8s:app.kubernetes.io/name=bex-sandbox-ports k8s:io.cilium.k8s.policy.serviceaccount=bex-sandbox-ports k8s:io.kubernetes.pod.namespace=bex-system" ] \
    || { echo "FAIL: sandbox-ports resolver deny complement drifted: '$resolver_deny_values'" >&2; fail=1; }

  credential_gateway_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "agent-credential-gateway-ingress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingressDeny | length | tostring),
       .spec.ingress[0].fromEndpoints[0].matchLabels."app.bex.co/regime",
       (.spec.ingress[0].toPorts[0].ports | map(.protocol + ":" + .port) | join(","))] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$credential_gateway_ingress" = "bex-system:bex-ssh-gateway:bex-ssh-gateway:2:sandbox:TCP:8082,TCP:8084,TCP:8085" ] \
    || { echo "FAIL: agent credential-gateway ingress identity is '$credential_gateway_ingress'" >&2; fail=1; }
  credential_gateway_deny_key="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "agent-credential-gateway-ingress") |
      .spec.ingressDeny[].fromEndpoints[]?.matchExpressions[]?.key' "$EGRESS" | tr -d '\n')"
  [ "$credential_gateway_deny_key" = "app.bex.co/regime" ] \
    || { echo "FAIL: agent credential-gateway deny complement drifted: '$credential_gateway_deny_key'" >&2; fail=1; }
  credential_gateway_deny_ports="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "agent-credential-gateway-ingress") |
      .spec.ingressDeny[].toPorts[].ports[].port' "$EGRESS" | sort -u | paste -sd, -)"
  [ "$credential_gateway_deny_ports" = "8082,8084,8085" ] \
    || { echo "FAIL: agent credential-gateway deny ports drifted: '$credential_gateway_deny_ports'" >&2; fail=1; }

  # Sandbox credential broker egress & gateway ingress (w2/m535, ADR122 D6):
  # ONLY allow-all and allow-list /v1/sandboxes Pods carrying bex.co/sandbox-group
  # (never deny-all, never agent-session Pods) reach bex-ssh-gateway:8086 and
  # CoreDNS for bex-ssh-gateway.bex-system.svc.cluster.local.
  broker_egress_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-egress") |
      [.spec.endpointSelector.matchLabels."app.bex.co/regime",
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/egress") | .operator + ":" + ((.values // []) | sort | join(","))),
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/agent-session") | .operator),
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/sandbox-group") | .operator),
       (.spec.egress | length | tostring),
       .spec.egress[0].toEndpoints[0].matchLabels."k8s:k8s-app",
       .spec.egress[0].toPorts[0].ports[0].port,
       (.spec.egress[0].toPorts[0].rules.dns | map(.matchName) | join(",")),
       .spec.egress[1].toEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.egress[1].toEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.egress[1].toEndpoints[0].matchLabels."k8s:app.kubernetes.io/name",
       .spec.egress[1].toPorts[0].ports[0].protocol,
       .spec.egress[1].toPorts[0].ports[0].port] | join("|")' \
    "$EGRESS" | tr -d '\n')"
  [ "$broker_egress_shape" = "sandbox|In:allow-all,allow-list|DoesNotExist|Exists|2|kube-dns|53|bex-ssh-gateway.bex-system.svc.cluster.local|bex-system|bex-ssh-gateway|bex-ssh-gateway|TCP|8086" ] \
    || { echo "FAIL: sandbox-credential-broker-egress shape drifted: '$broker_egress_shape'" >&2; fail=1; }
  if yq -e \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-egress") |
      .spec.egress[] | select(has("toEntities") or has("toServices") or has("toCIDR") or has("toCIDRSet") or has("toFQDNs"))' \
    "$EGRESS" >/dev/null 2>&1; then
    echo "FAIL: sandbox-credential-broker-egress carries a non-endpoint egress rule" >&2
    fail=1
  fi

  broker_gateway_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-gateway-ingress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingressDeny | length | tostring),
       .spec.ingress[0].fromEndpoints[0].matchLabels."app.bex.co/regime",
       (.spec.ingress[0].fromEndpoints[0].matchExpressions[] | select(.key == "bex.co/egress") | .operator + ":" + ((.values // []) | sort | join(","))),
       (.spec.ingress[0].fromEndpoints[0].matchExpressions[] | select(.key == "bex.co/agent-session") | .operator),
       (.spec.ingress[0].fromEndpoints[0].matchExpressions[] | select(.key == "bex.co/sandbox-group") | .operator),
       (.spec.ingress[0].toPorts[0].ports | map(.protocol + ":" + .port) | join(","))] | join("|")' \
    "$EGRESS" | tr -d '\n')"
  [ "$broker_gateway_ingress" = "bex-system|bex-ssh-gateway|bex-ssh-gateway|5|sandbox|In:allow-all,allow-list|DoesNotExist|Exists|TCP:8086,TCP:8087" ] \
    || { echo "FAIL: sandbox-credential-broker-gateway-ingress drifted: '$broker_gateway_ingress'" >&2; fail=1; }
  broker_gateway_deny_keys="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-gateway-ingress") |
      .spec.ingressDeny[].fromEndpoints[]?.matchExpressions[]?.key' "$EGRESS" | sort | paste -sd, -)"
  [ "$broker_gateway_deny_keys" = "app.bex.co/regime,bex.co/agent-session,bex.co/egress,bex.co/sandbox-group" ] \
    || { echo "FAIL: sandbox-credential-broker-gateway-ingress deny keys drifted: '$broker_gateway_deny_keys'" >&2; fail=1; }
  broker_gateway_deny_ports="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-gateway-ingress") |
      .spec.ingressDeny[].toPorts[].ports[].port' "$EGRESS" | sort -u | paste -sd, -)"
  [ "$broker_gateway_deny_ports" = "8086,8087" ] \
    || { echo "FAIL: sandbox-credential-broker-gateway-ingress deny ports drifted: '$broker_gateway_deny_ports'" >&2; fail=1; }
  # The transparent entry (8087, w4/m1208) is reached only by Cilium's Envoy on
  # a group sandbox's behalf. No egress rule admits it, so a sandbox cannot
  # open it from its own address (the broker refuses that peer too, ADR122 D6).
  if yq -N '.spec.egress[]?.toPorts[]?.ports[]?.port' "$EGRESS" | grep -qx '8087'; then
    echo "FAIL: an egress rule in $EGRESS admits the broker's transparent entry 8087; only Cilium's Envoy may reach it" >&2
    fail=1
  fi

  # The transparent entry's redirect (w4/m1208, ADR122 D6 item 8): only an
  # allow-all group sandbox, never deny-all or an agent session, has exactly
  # its world TCP 443 handed to the broker's sandbox-tcp-443 listener, which
  # reads nothing first (w8-routine/m987), over allow-all's own CIDR set; the
  # listener tunnels to :8087 from the node's Cilium address with the Pod's
  # address and original destination, which the broker requires. A Pod bex-api
  # stamped bex.co/sandbox-https: direct, started while its group had no
  # credential, is left out (w8-routine/m989); NotIn keeps an unstamped Pod in.
  BROKER="deploy/gitops/base/sandbox-credential-broker.yaml"
  echo "==> $BROKER redirects only an allow-all group sandbox's TCP 443 to the broker (w4/m1208)"
  grep -qE '^  - sandbox-credential-broker\.yaml( |$)' deploy/gitops/base/kustomization.yaml \
    || { echo "FAIL: deploy/gitops/base/kustomization.yaml must list sandbox-credential-broker.yaml" >&2; fail=1; }
  redirect_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-redirect") |
      [.spec.endpointSelector.matchLabels."app.bex.co/regime",
       .spec.endpointSelector.matchLabels."bex.co/egress",
       (.spec.endpointSelector.matchLabels | length | tostring),
       ((.spec.endpointSelector.matchExpressions // []) | map(.key + ":" + .operator + ((.values // []) | map("=" + .) | join(""))) | sort | join(",")),
       (.spec.egress | length | tostring),
       (.spec.egress[0] | keys | sort | join(",")),
       (.spec.egress[0].toPorts | length | tostring),
       (.spec.egress[0].toPorts[0] | keys | sort | join(",")),
       (.spec.egress[0].toPorts[0].ports | map(.protocol + "/" + .port) | join(",")),
       .spec.egress[0].toPorts[0].listener.envoyConfig.kind,
       .spec.egress[0].toPorts[0].listener.envoyConfig.name,
       .spec.egress[0].toPorts[0].listener.name,
       (.spec | keys | sort | join(","))] | join("|")' \
    "$BROKER" | tr -d '\n')"
  [ "$redirect_shape" = "sandbox|allow-all|2|bex.co/agent-session:DoesNotExist,bex.co/sandbox-group:Exists,bex.co/sandbox-https:NotIn=direct|1|toCIDRSet,toPorts|1|listener,ports|TCP/443|CiliumClusterwideEnvoyConfig|sandbox-credential-broker|sandbox-tcp-443|egress,endpointSelector" ] \
    || { echo "FAIL: sandbox-credential-broker-redirect shape drifted: '$redirect_shape'" >&2; fail=1; }
  redirect_cidrs="$(yq -N -o=json -I=0 \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-redirect") |
      .spec.egress[0].toCIDRSet' "$BROKER")"
  allow_all_cidrs="$(yq -N -o=json -I=0 \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-allow-all") |
      .spec.egress[1].toCIDRSet' "$EGRESS")"
  [ -n "$redirect_cidrs" ] && [ "$redirect_cidrs" = "$allow_all_cidrs" ] \
    || { echo "FAIL: sandbox-credential-broker-redirect's toCIDRSet must equal sandbox-egress-allow-all's" >&2; fail=1; }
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
  [ "$cluster_shape" = "bex-system/bex-ssh-gateway:8087|MAGLEV|16384,16384,16384" ] \
    || { echo "FAIL: the sandbox-credential-broker cluster drifted (MAGLEV, 16384 connections a node): '$cluster_shape'" >&2; fail=1; }
  # A sandbox holds Render's per-sandbox connections on its 443 (4,096 under
  # allow-all, 1,024 under allow-list, render.com/docs/outbound-connections),
  # a replica two allow-all sandboxes at theirs, and its memory limit carries
  # them at 90 KiB a passthrough tunnel beside the 768Mi the rest of the
  # gateway is sized to (ADR122 D6 item 8 Caps, w8-routine/m987).
  GATEWAY="lego/operator/config/ssh/deployment.yaml"
  transparent_sizing="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "ssh-gateway")' "$GATEWAY" | jq -r '
    .spec.template.spec.containers[0] as $c |
    def env($n): [$c.env[]? | select(.name == $n) | .value] | first;
    [env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS"), env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS_ALLOW_ALL"),
     env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS_ALLOW_LIST"), (env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS_PER_POD") // "unset")] as $caps |
    ($c.resources.limits.memory // "") as $mem |
    if ($mem | test("^[0-9]+Mi$")) | not then "limits.memory=\($mem) must be set in Mi"
    elif ($caps | join(",")) != "8192,4096,1024,unset" then "transparent caps \($caps | join(",")), want 8192,4096,1024 and no _PER_POD"
    elif ($mem | rtrimstr("Mi") | tonumber) < 768 + (8192 * 90 / 1024 | ceil) then "8192 transparent connections need \(768 + (8192 * 90 / 1024 | ceil))Mi, the limit is \($mem)"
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

  server_selector="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-egress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name"] | join(":")' "$EGRESS" | tr -d '\n')"
  server_ports="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-egress") |
      .spec.egress[].toPorts[]?.ports[]?.port' "$EGRESS" | sort -nu | paste -sd, -)"
  server_entities="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-egress") |
      .spec.egress[].toEntities[]?' "$EGRESS" | sort | paste -sd, -)"
  if [ "$server_selector" != "opensandbox-system:opensandbox-server" ] \
    || [ "$server_ports" != "53,443,6443,8091" ] \
    || [ "$server_entities" != "kube-apiserver" ]; then
    echo "FAIL: lifecycle-server egress is selector=$server_selector ports=$server_ports entities=$server_entities" >&2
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
