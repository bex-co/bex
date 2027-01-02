# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# The sandbox ports edge (w22/m937, docs/ADR104-sandbox-render-parity.md § Ports
# and public URLs) fronts tenant sandbox processes from the internet. Pinned in
# both renders: no secret and no Kubernetes API access, a /readyz readiness probe
# on the internal listener, the identity the Cilium policies name, and the two
# routes above every App route on bex-api's BEX_SANDBOX_PORTS_DOMAIN (else
# BEX_BASE_DOMAIN). Under the base domain they take only the sbx-<xid>--<port>
# shape, beside the Apps' hosts; under a domain of their own, every one-label
# host, as Render's edge takes onrender.run's (w22/059). bex-api's resolve
# listener (:8095) must be on, on the port those policies confine.
echo "==> sandbox-ports: secretless edge, no API access, routes match the ports domain, bex-api :8095 resolve"
sp_domain="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-api") |
  .spec.template.spec.containers[0].env[]? | select(.name == "BEX_SANDBOX_PORTS_DOMAIN") | .value' \
  "$tmp/bex-operator-prod.yaml")"
sp_domain="${sp_domain:-$objectgw_domain}"
sp_label='[^.]+'
[ "$sp_domain" != "$objectgw_domain" ] || sp_label='sbx-[0-9a-v]{20}--[1-9][0-9]{0,4}'
# A domain of its own brings its wildcard into the default TLSStore, which the
# routes' `tls: {}` reads ($onbex_tls_render is
# production-onbex-co-wildcard-default-tls.sh's).
if [ "$sp_domain" != "$objectgw_domain" ]; then
  sp_secret="$(SP_WILDCARD="*.$sp_domain" yq -N '
    select(.kind == "Certificate" and .metadata.namespace == "traefik") |
    select(.spec.dnsNames[] == strenv(SP_WILDCARD)) | .spec.secretName' - <<<"$onbex_tls_render")"
  sp_stored="$(yq -N 'select(.kind == "TLSStore" and .metadata.name == "default") | .spec.certificates[]?.secretName' - <<<"$onbex_tls_render")"
  if [ -z "$sp_secret" ] || ! grep -qxF -- "$sp_secret" <<<"$sp_stored"; then
    echo "FAIL: sandbox URLs are served under $sp_domain, but deploy/gitops/charts/onbex-default-tls issues no *.$sp_domain Certificate into a Secret the default TLSStore lists" >&2
    fail=1
  fi
fi
for render in "$tmp/bex-operator-prod.yaml" "$tmp/bex-operator-default.yaml"; do
  render_name="$(basename "$render")"
  sp_shape="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "bex-sandbox-ports")' "$render" | jq -cS '
    .spec.template.spec.containers[0] as $c |
    {"command": $c.command,
     "envNames": ([$c.env[]?.name] | sort),
     "envFrom": $c.envFrom,
     "readiness": $c.readinessProbe.httpGet,
     "automount": .spec.template.spec.automountServiceAccountToken,
     "serviceAccount": .spec.template.spec.serviceAccountName,
     "identity": .spec.template.metadata.labels["app.kubernetes.io/name"]}')"
  want_sp='{"automount":false,"command":["/sandbox-ports"],"envFrom":null,"envNames":["BEX_SANDBOX_PORTS_MAX_OPEN","GOMEMLIMIT"],"identity":"bex-sandbox-ports","readiness":{"path":"/readyz","port":"metrics"},"serviceAccount":"bex-sandbox-ports"}'
  [ "$sp_shape" = "$want_sp" ] || {
    echo "FAIL: bex-sandbox-ports Deployment in $render_name is '$sp_shape', want exactly one $want_sp" >&2
    echo "      the identity (namespace + ServiceAccount + app.kubernetes.io/name) is what deploy/gitops/base/tenant-node-egress.yaml sandbox-ports-* admit" >&2
    fail=1
  }
  # A full ceiling must fit the memory limit (ADR104 D11, w22/m938): a held
  # WebSocket measured about 110 KiB on dev-10, and an OOM-killed replica ends
  # every visitor on it, so each slot gets 160 KiB of the limit.
  sp_sizing="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "bex-sandbox-ports")' "$render" | jq -r '
    .spec.template.spec.containers[0] as $c |
    ([$c.env[]? | select(.name == "BEX_SANDBOX_PORTS_MAX_OPEN") | .value | tonumber] | first) as $open |
    ($c.resources.limits.memory // "") as $mem |
    if ($mem | test("^[0-9]+Mi$")) and $open != null then
      (($mem | rtrimstr("Mi") | tonumber) * 1024) as $kib |
      if $kib >= $open * 160 then "ok" else "\($open) slots need \($open * 160 / 1024 | ceil)Mi, the limit is \($mem)" end
    else "BEX_SANDBOX_PORTS_MAX_OPEN=\($open) and limits.memory=\($mem) must both be set, the limit in Mi" end')"
  [ "$sp_sizing" = "ok" ] || {
    echo "FAIL: bex-sandbox-ports in $render_name: $sp_sizing (160 KiB a slot; ADR104 D11)" >&2
    fail=1
  }
  # The Service picks its pods' ports by name, so a pod that only carries the
  # label serves nothing.
  sp_ports="$(yq -N -o=json -I=0 'select(.kind == "Service" and .metadata.name == "bex-sandbox-ports")' "$render" \
    | jq -c '[.spec.ports[] | [.name, .port, .targetPort]]') $(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "bex-sandbox-ports")' "$render" \
    | jq -c '[.spec.template.spec.containers[0].ports[] | [.name, .containerPort]]')"
  want_sp_ports='[["http",8080,"http"],["metrics",9090,"metrics"]] [["http",8080],["metrics",9090]]'
  [ "$sp_ports" = "$want_sp_ports" ] || {
    echo "FAIL: the bex-sandbox-ports Service and container ports in $render_name are $sp_ports, want $want_sp_ports" >&2
    echo "      a target port must be the container port's name: by number, any ready pod with the label would be an endpoint" >&2
    fail=1
  }
  sp_bindings="$(yq -N 'select(.kind == "RoleBinding" or .kind == "ClusterRoleBinding") | .subjects[]? | select(.kind == "ServiceAccount" and .name == "bex-sandbox-ports") | .name' "$render" | grep -c . || true)"
  [ "$sp_bindings" = "0" ] || {
    echo "FAIL: bex-sandbox-ports ServiceAccount is bound to a Role in $render_name; it needs no Kubernetes API access" >&2
    fail=1
  }
  sp_routes="$(yq -N -o=json -I=0 '
    select(.kind == "IngressRoute" and (.metadata.name | test("^bex-sandbox-ports-public"))) |
    {"name": .metadata.name, "entryPoints": .spec.entryPoints,
     "match": .spec.routes[0].match, "highPriority": (.spec.routes[0].priority >= 1000),
     "services": [.spec.routes[0].services[] | .name + ":" + (.port | tostring)],
     "middlewares": [.spec.routes[0].middlewares[]?.name], "tls": .spec.tls}' "$render" | jq -cS . | sort | tr '\n' ' ')"
  want_sp_match="HostRegexp(\`^${sp_label}\\.${sp_domain//./\\.}\\.?\$\`)"
  want_sp_routes="$(jq -cnS --arg m "$want_sp_match" '{"name":"bex-sandbox-ports-public","entryPoints":["websecure"],"match":$m,"highPriority":true,"services":["bex-sandbox-ports:8080"],"middlewares":["bex-sandbox-ports-rndr-id"],"tls":{}}')"
  want_sp_routes_http="$(jq -cnS --arg m "$want_sp_match" '{"name":"bex-sandbox-ports-public-http","entryPoints":["web"],"match":$m,"highPriority":true,"services":["bex-sandbox-ports:8080"],"middlewares":["bex-platform-host-fallback-https"],"tls":null}')"
  [ "$sp_routes" = "$(printf '%s\n%s\n' "$want_sp_routes" "$want_sp_routes_http" | sort | tr '\n' ' ')" ] || {
    echo "FAIL: sbx- IngressRoutes in $render_name are $sp_routes, want match '$want_sp_match' on websecure (tls: {}, rndr-id middleware) and web (redirect middleware), priority >= 1000, service bex-sandbox-ports:8080" >&2
    echo "      the host suffix is bex-api's BEX_SANDBOX_PORTS_DOMAIN, else BEX_BASE_DOMAIN ('$sp_domain'); keep lego/operator/config/sandbox-ports/ingressroute.yaml in sync with it" >&2
    fail=1
  }
  # The edge answers with the request's Rndr-Id itself, on all but its 404
  # (w9/163), so the route must drop the entrypoint's and exist before it.
  sp_rndr="$(yq -N -o=json -I=0 'select(.kind == "Middleware" and .metadata.name == "bex-sandbox-ports-rndr-id") | {"plugin": .spec.plugin, "wave": .metadata.annotations["argocd.argoproj.io/sync-wave"]}' "$render" | jq -cS .)"
  [ "$sp_rndr" = '{"plugin":{"bexClientIPHeaders":{"dropRndrID":true,"httpsRedirect":true,"workspace":"sandbox-ports"}},"wave":"-1"}' ] || {
    echo "FAIL: bex-sandbox-ports-rndr-id Middleware in $render_name is '$sp_rndr', want httpsRedirect with dropRndrID and the workspace sandbox-ports, its own share of the edge's room for held bodies, at sync wave -1" >&2
    fail=1
  }
  sp_resolve="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "bex-api")' "$render" | jq -cS '
    .spec.template.spec.containers[0] as $c |
    {"addr": ([$c.env[]? | select(.name == "BEX_SANDBOX_PORTS_RESOLVE_ADDR") | .value] | .[0]),
     "port": ([$c.ports[]? | select(.name == "sandbox-ports") | .containerPort] | .[0])}')"
  sp_service="$(yq -N -o=json -I=0 'select(.kind == "Service" and .metadata.name == "bex-api")' "$render" | jq -c '[.spec.ports[] | select(.name == "sandbox-ports") | [.port, .targetPort]] | .[0]')"
  [ "$sp_resolve" = '{"addr":":8095","port":8095}' ] && [ "$sp_service" = '[8095,"sandbox-ports"]' ] || {
    echo "FAIL: bex-api in $render_name must listen for the sandbox ports edge on :8095 (BEX_SANDBOX_PORTS_RESOLVE_ADDR, container port sandbox-ports, Service port 8095); got $sp_resolve and $sp_service" >&2
    echo "      sandbox-ports-resolver-ingress confines exactly TCP 8095 to the edge, and the edge dials bex-api:8095" >&2
    fail=1
  }
done
