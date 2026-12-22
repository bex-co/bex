# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# objectgw, the public object-storage gateway (w21/m417, docs/ADR112-object-storage.md
# D4/D9). It fronts tenant bytes from the internet with a read-only object-store
# identity, so its contract is pinned in both renders: credentials only (no
# BEX_BASE_DOMAIN, no endpoint or bucket variables) from the OPTIONAL read Secret
# (absent = degraded 503 but Ready, so local never crash-loops), no Kubernetes API
# access, a /healthz readiness probe on the internal listener, and a replica count
# that is a plain number in prod (the kill switch, docs/runbooks/objectgw-kill-switch.md:
# the value may be 0 during an incident, so it is not asserted nonzero). The two
# pub-<xid> routes must name the prod suffix, derived from BEX_BASE_DOMAIN here
# rather than written as a literal, and must outrank every other route.
echo "==> objectgw: credentials-only contract, no API access, pub- routes match the base domain"
objectgw_domain="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[].env[]? | select(.name == "BEX_BASE_DOMAIN") | .value' \
  "$tmp/bex-operator-prod.yaml")"
scalar objectgw_domain "$objectgw_domain" || fail=1
for render in "$tmp/bex-operator-prod.yaml" "$tmp/bex-operator-default.yaml"; do
  render_name="$(basename "$render")"
  # yq only selects the document; jq shapes it. A `select(..) | {.. | tag ..}`
  # object re-materializes for every filtered-out document under CI's yq 4.44.6
  # (one {"replicasIsInt":false} line per document, see scalar() above), which
  # failed this check on every push from a378042b9 while passing on a newer yq.
  objectgw_shape="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "bex-objectgw")' "$render" | jq -cS '
    .spec.template.spec.containers[0] as $c |
    {"count": 1,
     "command": $c.command,
     "envNames": ([$c.env[].name] | sort),
     "envFrom": $c.envFrom,
     "metadataFallback": ([$c.env[] | select(.name == "AWS_EC2_METADATA_DISABLED") | .value] | .[0]),
     "readiness": $c.readinessProbe.httpGet,
     "automount": .spec.template.spec.automountServiceAccountToken,
     "replicasIsInt": ((.spec.replicas | type) == "number" and .spec.replicas == (.spec.replicas | floor))}')"
  want_shape='{"automount":false,"command":["/objectgw"],"count":1,"envFrom":[{"secretRef":{"name":"bex-object-storage-read","optional":true}}],"envNames":["AWS_EC2_METADATA_DISABLED","GOMEMLIMIT"],"metadataFallback":"true","readiness":{"path":"/healthz","port":"metrics"},"replicasIsInt":true}'
  [ "$objectgw_shape" = "$want_shape" ] || {
    echo "FAIL: bex-objectgw Deployment in $render_name is $objectgw_shape, want $want_shape" >&2
    fail=1
  }
  objectgw_count="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-objectgw") | .metadata.name' "$render" | grep -c . || true)"
  [ "$objectgw_count" = "1" ] || {
    echo "FAIL: $render_name has $objectgw_count bex-objectgw Deployments, want exactly 1" >&2
    fail=1
  }
  objectgw_bindings="$(yq -N 'select(.kind == "RoleBinding" or .kind == "ClusterRoleBinding") | .subjects[]? | select(.kind == "ServiceAccount" and .name == "bex-objectgw") | .name' "$render" | grep -c . || true)"
  [ "$objectgw_bindings" = "0" ] || {
    echo "FAIL: bex-objectgw ServiceAccount is bound to a Role in $render_name; it needs no Kubernetes API access" >&2
    fail=1
  }
  # Each public route: the exact host pattern (prod suffix when the render has one),
  # the 20-character xid label, a priority above anything an App route reaches,
  # and bex-objectgw:8080 behind it.
  objectgw_routes="$(yq -N -o=json -I=0 '
    select(.kind == "IngressRoute" and (.metadata.name | test("^bex-objectgw-public"))) |
    {"name": .metadata.name, "entryPoints": .spec.entryPoints,
     "match": .spec.routes[0].match, "highPriority": (.spec.routes[0].priority >= 1000),
     "services": [.spec.routes[0].services[] | .name + ":" + (.port | tostring)],
     "middlewares": [.spec.routes[0].middlewares[]?.name], "tls": .spec.tls}' "$render" | jq -cS . | sort | tr '\n' ' ')"
  want_match="HostRegexp(\`^pub-[0-9a-v]{20}\\.${objectgw_domain//./\\.}\$\`)"
  want_routes="$(jq -cnS --arg m "$want_match" '{"name":"bex-objectgw-public","entryPoints":["websecure"],"match":$m,"highPriority":true,"services":["bex-objectgw:8080"],"middlewares":[],"tls":{}}')"
  want_routes_http="$(jq -cnS --arg m "$want_match" '{"name":"bex-objectgw-public-http","entryPoints":["web"],"match":$m,"highPriority":true,"services":["bex-objectgw:8080"],"middlewares":["bex-platform-host-fallback-https"],"tls":null}')"
  [ "$objectgw_routes" = "$(printf '%s\n%s\n' "$want_routes" "$want_routes_http" | sort | tr '\n' ' ')" ] || {
    echo "FAIL: pub- IngressRoutes in $render_name are $objectgw_routes, want match '$want_match' on websecure (tls: {}, default wildcard certificate) and web (redirect middleware), priority >= 1000, service bex-objectgw:8080" >&2
    echo "      the host suffix is BEX_BASE_DOMAIN ('$objectgw_domain'); keep lego/operator/config/objectgw/ingressroute.yaml in sync with it" >&2
    fail=1
  }
  yq -e 'select(.kind == "Middleware" and .metadata.name == "bex-platform-host-fallback-https")' - <"$render" >/dev/null 2>&1 || {
    echo "FAIL: $render_name lost the bex-platform-host-fallback-https Middleware the pub- HTTP route redirects through" >&2
    fail=1
  }
  # The direct host of the object storage API (ADR112 D3): api.<base domain> is
  # Cloudflare-proxied and the proxy refuses a body over 100 MiB, so S3 objects of up
  # to 5 GiB need this DNS-only host. The Cloudflare-shaped route that once shared it
  # (bex-api-objects) is gone (w21/m500), so the host is S3 alone and no render may
  # carry that route again.
  api_objects_count="$(yq -N -o=json -I=0 '.' "$render" | jq -c '
    select(.kind == "IngressRoute" and (.metadata.name | test("^bex-api-objects"))) | .metadata.name' | grep -c . || true)"
  [ "$api_objects_count" = "0" ] || {
    echo "FAIL: $render_name has $api_objects_count bex-api-objects IngressRoutes, want 0: objects.<BEX_BASE_DOMAIN> serves S3 only, from bex-s3 (ADR112 D3)" >&2
    fail=1
  }
  # The S3-compatible API's route on that host: exactly one, for the whole host, above
  # every App route, the default wildcard certificate, no plain-HTTP twin (an access key's
  # id travels in every request) and bex-s3gw:8080 behind it, never bex-api and never
  # :8091. yq only converts the stream; jq selects and shapes (see objectgw_shape above).
  s3_objects="$(yq -N -o=json -I=0 '.' "$render" | jq -cS '
    select(.kind == "IngressRoute" and (.metadata.name | test("^bex-s3gw-objects"))) |
    {"name": .metadata.name, "entryPoints": .spec.entryPoints, "routes": (.spec.routes | length),
     "match": .spec.routes[0].match, "priorityAboveApps": (.spec.routes[0].priority >= 1000),
     "services": [.spec.routes[0].services[] | .name + ":" + (.port | tostring)],
     "middlewares": [.spec.routes[0].middlewares[]?.name], "tls": .spec.tls}' | sort | tr '\n' ' ')"
  want_s3_match="Host(\`objects.${objectgw_domain}\`)"
  want_s3="$(jq -cnS --arg m "$want_s3_match" '{"name":"bex-s3gw-objects","entryPoints":["websecure"],"routes":1,"match":$m,"priorityAboveApps":true,"services":["bex-s3gw:8080"],"middlewares":["bex-s3gw-metadata-case"],"tls":{}}')"
  [ "$s3_objects" = "$want_s3 " ] || {
    echo "FAIL: the S3 API route in $render_name is $s3_objects, want exactly $want_s3" >&2
    echo "      objects.<BEX_BASE_DOMAIN> is DNS-only so an object of up to 5 GiB is not stopped by Cloudflare's 100 MiB proxy limit on api.<BEX_BASE_DOMAIN>; keep lego/operator/config/s3gw/ingressroute.yaml in sync" >&2
    fail=1
  }
  # Its one middleware writes x-amz-meta-* names in lowercase (w21/113) with Traefik's
  # local plugin bexS3MetadataCase, which the Traefik release must load (the plugin
  # check above). Traefik disables a router whose middleware is missing, which would
  # take the whole S3 host down, so the Middleware must exist and name that plugin.
  s3_case_plugin="$(yq -N 'select(.kind == "Middleware" and .metadata.name == "bex-s3gw-metadata-case" and .metadata.namespace == "bex-system") | .spec.plugin | keys | .[]' "$render")"
  [ "$s3_case_plugin" = bexS3MetadataCase ] || {
    echo "FAIL: $render_name lacks the bex-system/bex-s3gw-metadata-case Middleware using plugin bexS3MetadataCase (got '$s3_case_plugin'); the S3 route names it (w21/113)" >&2
    fail=1
  }
  for traefik_render in base prod; do
    # Captured first: grep -q closing the pipe early would fail yq under pipefail.
    traefik_plugin_args="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[] | select(.name == "traefik") | .args[]' "$tmp/traefik-$traefik_render.yaml")"
    grep -qxF -- "--experimental.localPlugins.bexS3MetadataCase.moduleName=github.com/bex-co/bex-s3-metadata-case" <<<"$traefik_plugin_args" || {
      echo "FAIL: the $traefik_render Traefik release does not load the bexS3MetadataCase plugin the S3 route's middleware uses" >&2
      fail=1
    }
  done
  s3_count="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-s3gw") | .metadata.name' "$render" | grep -c . || true)"
  [ "$s3_count" = "1" ] || {
    echo "FAIL: $render_name has $s3_count bex-s3gw Deployments, want exactly 1" >&2
    fail=1
  }
  s3_bindings="$(yq -N 'select(.kind == "RoleBinding" or .kind == "ClusterRoleBinding") | .subjects[]? | select(.kind == "ServiceAccount" and .name == "bex-s3gw") | .name' "$render" | grep -c . || true)"
  [ "$s3_bindings" = "0" ] || {
    echo "FAIL: bex-s3gw ServiceAccount is bound to a Role in $render_name; it needs no Kubernetes API access" >&2
    fail=1
  }
done
