# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Untrusted-execution boundary (w2/m59, ADR039 O-01/O-02). These assertions are
# intentionally source-level as well as covered by kustomize rendering above:
# they fail if an environment value, selector, or deny rule silently drifts.
echo "==> m59 dedicated untrusted-execution boundary"
BUILD_BOUNDARY="deploy/gitops/base/build-boundary.yaml"
# bex-build enforces privileged, for BuildKit; kpack's Pods need no more than
# restricted (bex-build-kpack).
for boundary in bex-build:privileged bex-build-kpack:restricted; do
  build_ns="${boundary%:*}"
  build_ns_shape="$(yq -N "select(.kind == \"Namespace\" and .metadata.name == \"$build_ns\") | [.metadata.labels.\"app.bex.co/execution-boundary\", .metadata.labels.\"pod-security.kubernetes.io/enforce\", .metadata.labels.\"pod-security.kubernetes.io/audit\", .metadata.labels.\"pod-security.kubernetes.io/warn\"] | join(\":\")" "$BUILD_BOUNDARY" | sed '/^$/d')"
  if [ "$build_ns_shape" != "untrusted:${boundary#*:}:restricted:restricted" ]; then
    echo "FAIL: $build_ns namespace boundary/PSS labels drifted: '$build_ns_shape'" >&2
    fail=1
  fi

  # Cross-namespace finalization inventories every operator-owned build artifact
  # before releasing the App finalizer. Keep the extra list/delete authority
  # namespaced to the build namespaces and pin the exact resource/verb set so it
  # cannot drift into a broader Secret, ServiceAccount, or Pod grant.
  build_credential_rbac="$(yq -N "select(.kind == \"Role\" and .metadata.name == \"bex-build-credentials\" and .metadata.namespace == \"$build_ns\") | .rules[] | [(.resources | sort | join(\",\")), (.verbs | sort | join(\",\"))] | join(\":\")" "$BUILD_BOUNDARY" | sed '/^[[:space:]]*$/d' | sort)"
  if [ "$build_credential_rbac" != $'pods:delete,get,list\nsecrets,serviceaccounts:create,delete,get,list,patch,update' ]; then
    echo "FAIL: $build_ns/bex-build-credentials must remain exactly scoped to Pod inventory/delete and Secret/ServiceAccount lifecycle; got '$build_credential_rbac'" >&2
    fail=1
  fi
done

for manifest in lego/operator/config/manager/manager.yaml lego/operator/config/api/deployment.yaml; do
  for build_setting in BEX_BUILD_NAMESPACE=bex-build BEX_KPACK_BUILD_NAMESPACE=bex-build-kpack; do
    build_ns_env="$(yq -N "select(.kind == \"Deployment\") | .spec.template.spec.containers[].env[]? | select(.name == \"${build_setting%=*}\") | .value" "$manifest")"
    if [ "$build_ns_env" != "${build_setting#*=}" ]; then
      echo "FAIL: $manifest has ${build_setting%=*}='$build_ns_env', want ${build_setting#*=}" >&2
      fail=1
    fi
  done
done

# w1/m68 F3: bex-api is deployed behind Traefik, so it MUST know which peers may
# assert a client IP. Unset, every IP-keyed budget (above all the w1/m67 pre-auth
# failure limiter) keys on the Traefik pod IP, giving the whole internet one
# shared bucket — an anonymous flood then 429s every uncached login. The value
# must equal the cluster's pod CIDR; an empty or drifted value is the bug.
cluster_pod_cidr="$(yq -N 'select(.kind == "Cluster") | .spec.clusterNetwork.pods.cidrBlocks[]' infra/clusterapi/overlays/hetzner-caph/cluster.yaml | head -1)"
api_proxy_cidrs="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_TRUSTED_PROXY_CIDRS") | .value' lego/operator/config/api/deployment.yaml)"
if [ -z "$api_proxy_cidrs" ]; then
  echo "FAIL: bex-api deployment must set BEX_TRUSTED_PROXY_CIDRS — behind Traefik an empty set collapses every client onto one shared rate-limit bucket (w1/m68 F3)" >&2
  fail=1
elif [ "$api_proxy_cidrs" != "$cluster_pod_cidr" ]; then
  echo "FAIL: bex-api BEX_TRUSTED_PROXY_CIDRS='$api_proxy_cidrs' but the cluster pod CIDR is '$cluster_pod_cidr' — a wrong trust set is worse than none (it lets the named range spoof X-Forwarded-For)" >&2
  fail=1
fi

# w6/m132: the ssh IngressRouteTCP and the gateway Deployment are two halves of
# one contract. If Traefik wraps the connection in a PROXY header (proxyProtocol
# set on the route) but the gateway is not told to strip it
# (BEX_SSH_PROXY_PROTOCOL_TRUSTED_CIDRS unset), the binary header is fed into the
# SSH version exchange and the handshake never sends KEXINIT — a silent, total
# loss of `ssh <svc>@ssh.bex.co`. w4/m82 shipped exactly that half-done change
# (sender on, receiver off), unnoticed for weeks. Assert the two stay in lockstep.
ssh_proxy_version="$(yq -N 'select(.kind == "IngressRouteTCP" and .metadata.name == "ssh-gateway") | .spec.routes[].services[].proxyProtocol.version' lego/operator/config/ssh/ingressroutetcp.yaml | head -1)"
ssh_proxy_cidrs="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_SSH_PROXY_PROTOCOL_TRUSTED_CIDRS") | .value' lego/operator/config/ssh/deployment.yaml)"
if [ -n "$ssh_proxy_version" ] && [ "$ssh_proxy_version" != "null" ]; then
  if [ -z "$ssh_proxy_cidrs" ]; then
    echo "FAIL: ssh-gateway IngressRouteTCP sends PROXY protocol v$ssh_proxy_version but the gateway Deployment does not set BEX_SSH_PROXY_PROTOCOL_TRUSTED_CIDRS — the un-stripped header breaks the SSH handshake before KEXINIT (w6/m132)" >&2
    fail=1
  elif [ "$ssh_proxy_cidrs" != "$cluster_pod_cidr" ]; then
    echo "FAIL: ssh-gateway BEX_SSH_PROXY_PROTOCOL_TRUSTED_CIDRS='$ssh_proxy_cidrs' but Traefik forwards from the cluster pod CIDR '$cluster_pod_cidr' — a wrong trust set means the real client PROXY header is refused as untrusted (w6/m132)" >&2
    fail=1
  fi
fi

# w6/m482, w6/152: a terminating gateway keeps accepting for
# BEX_SSH_ACCEPT_WINDOW while Traefik still routes new connections to it, then
# keeps its open sessions for BEX_SSH_SHUTDOWN_TIMEOUT (Render's one hour) and
# gives the ended ones 10 s to say why. The window must be set, and the pod's
# grace period must cover all three, or the kubelet SIGKILLs a draining pod and
# cuts every session it holds; the roll must start each new pod before it
# stops an old one; and readiness must be the probe that fails at SIGTERM.
ssh_deploy=lego/operator/config/ssh/deployment.yaml
ssh_env() { yq -N ".spec.template.spec.containers[] | select(.name == \"ssh-gateway\") | .env[]? | select(.name == \"$1\") | .value" "$ssh_deploy"; }
# A whole number of s, m or h in seconds; nothing for any other spelling.
ssh_seconds() {
  [[ "$1" =~ ^([0-9]+)([smh])$ ]] || return 0
  case "${BASH_REMATCH[2]}" in
    s) echo $(( 10#${BASH_REMATCH[1]} )) ;;
    m) echo $(( 10#${BASH_REMATCH[1]} * 60 )) ;;
    h) echo $(( 10#${BASH_REMATCH[1]} * 3600 )) ;;
  esac
}
ssh_shutdown="$(ssh_env BEX_SSH_SHUTDOWN_TIMEOUT)"
ssh_window="$(ssh_env BEX_SSH_ACCEPT_WINDOW)"
ssh_grace="$(yq -N '.spec.template.spec.terminationGracePeriodSeconds' "$ssh_deploy")"
ssh_unavailable="$(yq -N '.spec.strategy.rollingUpdate.maxUnavailable' "$ssh_deploy")"
ssh_ready_path="$(yq -N '.spec.template.spec.containers[] | select(.name == "ssh-gateway") | .readinessProbe.httpGet.path' "$ssh_deploy")"
ssh_shutdown_s="$(ssh_seconds "$ssh_shutdown")"
ssh_window_s="$(ssh_seconds "$ssh_window")"
if ! [[ "$ssh_window_s" =~ ^[0-9]+$ ]] || [ "$ssh_window_s" -lt 1 ]; then
  echo "FAIL: ssh-gateway BEX_SSH_ACCEPT_WINDOW='$ssh_window' must be a positive duration in whole s, m or h, or a new connection Traefik routes to a terminating gateway is closed before the SSH banner (w6/152)" >&2
  fail=1
elif ! [[ "$ssh_shutdown_s" =~ ^[0-9]+$ ]] || ! [[ "$ssh_grace" =~ ^[0-9]+$ ]] || [ "$ssh_grace" -lt $(( ssh_window_s + ssh_shutdown_s + 30 )) ]; then
  echo "FAIL: ssh-gateway terminationGracePeriodSeconds='$ssh_grace' must be at least BEX_SSH_ACCEPT_WINDOW='$ssh_window' plus BEX_SSH_SHUTDOWN_TIMEOUT='$ssh_shutdown' plus 30 s, or the kubelet kills a draining gateway mid-session (w6/m482, w6/152)" >&2
  fail=1
fi
if [ "$ssh_unavailable" != "0" ] || [ "$ssh_ready_path" != "/readyz" ]; then
  echo "FAIL: ssh-gateway rollingUpdate.maxUnavailable='$ssh_unavailable' and readinessProbe path='$ssh_ready_path', want 0 and /readyz so a release starts new pods first and a draining pod leaves the Service (w6/m482)" >&2
  fail=1
fi

# w2/m90: the Web Shell Ingress and the shared bex-shell-ticket Secret wiring are
# one activation contract. The route alone is not enough (w2/m55 shipped it; the
# edge stayed dark until the Secret existed). Keep the public host/path, the
# gateway listener addr, and both Deployments' optional Secret refs in lockstep
# so a future manifest edit cannot silently strand wss://ssh.bex.co/shell again.
shell_ingress_host="$(yq -N 'select(.kind == "Ingress" and .metadata.name == "ssh-shell") | .spec.rules[0].host' lego/operator/config/ssh/ingress-shell.yaml)"
shell_ingress_path="$(yq -N 'select(.kind == "Ingress" and .metadata.name == "ssh-shell") | .spec.rules[0].http.paths[0].path' lego/operator/config/ssh/ingress-shell.yaml)"
shell_ingress_port="$(yq -N 'select(.kind == "Ingress" and .metadata.name == "ssh-shell") | .spec.rules[0].http.paths[0].backend.service.port.number' lego/operator/config/ssh/ingress-shell.yaml)"
shell_ws_addr="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_SHELL_WS_ADDR") | .value' lego/operator/config/ssh/deployment.yaml)"
shell_gw_secret="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_SHELL_TICKET_SECRET") | .valueFrom.secretKeyRef.name' lego/operator/config/ssh/deployment.yaml)"
shell_api_secret="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_SHELL_TICKET_SECRET") | .valueFrom.secretKeyRef.name' lego/operator/config/api/deployment.yaml)"
shell_api_ws_url="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_SHELL_WS_URL") | .value' lego/operator/config/api/deployment.yaml)"
if [ "$shell_ingress_host" != "ssh.bex.co" ] || [ "$shell_ingress_path" != "/shell" ] || [ "$shell_ingress_port" != "8080" ]; then
  echo "FAIL: ssh-shell Ingress is host='$shell_ingress_host' path='$shell_ingress_path' port='$shell_ingress_port', want ssh.bex.co /shell → 8080 (w2/m90)" >&2
  fail=1
fi
if [ "$shell_ws_addr" != ":8080" ]; then
  echo "FAIL: gateway BEX_SHELL_WS_ADDR='$shell_ws_addr', want :8080 to match the ssh-shell Ingress backend (w2/m90)" >&2
  fail=1
fi
if [ "$shell_gw_secret" != "bex-shell-ticket" ] || [ "$shell_api_secret" != "bex-shell-ticket" ]; then
  echo "FAIL: Web Shell ticket Secret refs are gateway='$shell_gw_secret' api='$shell_api_secret', want both bex-shell-ticket (w2/m90)" >&2
  fail=1
fi
if [ "$shell_api_ws_url" != "wss://ssh.bex.co/shell" ]; then
  echo "FAIL: bex-api BEX_SHELL_WS_URL='$shell_api_ws_url', want wss://ssh.bex.co/shell (w2/m90)" >&2
  fail=1
fi
