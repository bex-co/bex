# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Static-server GitOps codification (w1/m57, docs/ADR029-static-sites.md): the
# three hand-applied prod fixes are now git-owned, and these render-level
# invariants are the CI twin of the drift that motivated the milestone —
# a singular Argo-managed static-server, config-complete via bex-static-config,
# whose serve origin equals the manager's publish origin, with the origin config
# kept OUT of the local base (else the credential-less CAPD static-server
# CrashLoops instead of serving the intentional degraded-503).
echo "==> static-server is singular + config-complete (prod) and origin-free (local)"
# $tmp/bex-operator-prod.yaml was rendered above (config/prod).
prod_static_count="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-static-server") | .metadata.name' "$tmp/bex-operator-prod.yaml" | grep -c . || true)"
if [ "$prod_static_count" != "1" ]; then
  echo "FAIL: prod render has $prod_static_count bex-static-server Deployments, want exactly 1" >&2
  fail=1
fi
static_envfrom="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-static-server") | .spec.template.spec.containers[].envFrom[] | select(has("configMapRef")) | .configMapRef.name + ":" + ((.configMapRef.optional // false) | tostring)' "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
if [ "$static_envfrom" != "bex-static-config:true" ]; then
  echo "FAIL: static-server envFrom ConfigMap is '$static_envfrom', want bex-static-config:true (optional so local renders without it)" >&2
  fail=1
fi
# Peer routing (w37/m1135): each replica looks up the headless peers Service
# it is told about, beside the edge's ClusterIP Service, which the operator's
# ExternalName aliases name and which stays as it was.
static_peers_svc="$(yq -N 'select(.kind == "Service" and .metadata.name == "bex-static-server-peers") | .spec.clusterIP + " " + (.spec.publishNotReadyAddresses | tostring) + " " + .spec.selector["app.bex.co/component"] + " " + (.spec.ports[0].port | tostring)' "$tmp/bex-operator-prod.yaml")"
static_peers_env="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-static-server") | .spec.template.spec.containers[0].env[] | select(.name == "BEX_STATIC_PEERS") | .value' "$tmp/bex-operator-prod.yaml")"
static_edge_ip="$(yq -N 'select(.kind == "Service" and .metadata.name == "bex-static-server") | .spec.clusterIP' "$tmp/bex-operator-prod.yaml")"
scalar static_peers_svc "$static_peers_svc" || fail=1
scalar static_peers_env "$static_peers_env" || fail=1
scalar static_edge_ip "$static_edge_ip" || fail=1
if [ "$static_peers_svc" != "None false static-server 8080" ] ||
  [ "$static_peers_env" != "bex-static-server-peers.bex-system.svc.cluster.local:8080" ] ||
  [ "$static_edge_ip" != "null" ]; then
  echo "FAIL: static-server peers: headless Service $static_peers_svc, BEX_STATIC_PEERS '$static_peers_env', edge Service clusterIP '$static_edge_ip'; want a headless bex-static-server-peers on 8080 the Deployment names, and the edge Service untouched" >&2
  fail=1
fi
# Env completeness + serve-origin==publish-origin: the ConfigMap the server reads
# must carry exactly the three origin keys AND match the manager env that
# dispatches the publish Job. BEX_BASE_DOMAIN is intentionally absent until a
# dedicated tenant-hosting suffix is registered in the Public Suffix List.
static_cfg_kv="$(yq -N 'select(.kind == "ConfigMap" and .metadata.name == "bex-static-config") | .data | to_entries | map(.key + "=" + .value) | sort | join(",")' "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
mgr_origin_kv="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") | .spec.template.spec.containers[] | select(.name == "manager") | [.env[] | select(.name == "BEX_STATIC_S3_ENDPOINT" or .name == "BEX_STATIC_S3_BUCKET" or .name == "BEX_STATIC_S3_REGION") | .name + "=" + .value] | sort | join(",")' "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
expected_origin_kv='BEX_STATIC_S3_BUCKET=bex-static,BEX_STATIC_S3_ENDPOINT=https://s3.eu-central-2.wasabisys.com,BEX_STATIC_S3_REGION=eu-central-2'
if [ "$static_cfg_kv" != "$expected_origin_kv" ]; then
  echo "FAIL: bex-static-config keys/values are '$static_cfg_kv', want '$expected_origin_kv'" >&2
  fail=1
fi
if [ "$static_cfg_kv" != "$mgr_origin_kv" ]; then
  echo "FAIL: static serve origin (bex-static-config) != publish origin (manager env): '$static_cfg_kv' vs '$mgr_origin_kv'" >&2
  fail=1
fi
# NOTE: this used to assert the OPPOSITE — that prod carries NO BEX_BASE_DOMAIN
# "until a dedicated suffix is in the PSL PRIVATE section" (815e003b). That
# inverted guard is gone: the PSL gap is an accepted risk (.pm/DO_NOT_DO.md
# #PSL), and pinning the absence made an outage the only CI-passing state —
# every App silently lost its platform host. The live assertion is now the
# non-empty check earlier in this script; do not reintroduce an absence gate.
kubectl kustomize lego/operator/config/default >"$tmp/bex-operator-default.yaml"
if yq -e 'select(.kind == "ConfigMap" and .metadata.name == "bex-static-config")' - <"$tmp/bex-operator-default.yaml" >/dev/null 2>&1; then
  echo "FAIL: config/default (local) renders bex-static-config — the CAPD static-server would CrashLoop on a missing Wasabi read credential" >&2
  fail=1
fi
