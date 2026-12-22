# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# The bex-s3 kill switch (w21/m498 t014, docs/runbooks/objectgw-kill-switch.md "The S3 API
# switch"): a plain replica count in the prod overlay's own patch, which Argo CD's selfHeal
# makes the only switch that holds, and the runbook shows exactly that patch. The value may be
# 0 during an incident, so only its shape is asserted. A switch the runbook describes and the
# overlay lacks (or the other way) would send an operator into an incident with nothing to edit.
echo "==> bex-s3 kill switch: the prod overlay patches bex-s3gw's replicas as a plain number and the runbook shows that patch"
s3_replicas="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-s3gw") | .spec.replicas' "$tmp/bex-operator-prod.yaml")"
case "$s3_replicas" in
  ''|*[!0-9]*)
    echo "FAIL: bex-s3gw replicas in the prod render is '$s3_replicas', want a plain number (the kill switch, docs/runbooks/objectgw-kill-switch.md)" >&2
    fail=1
    ;;
esac
s3_switch="$(yq -N -o=json -I=0 '.patches[]? | select(.target.name == "bex-s3gw") | [.target.kind, .patch]' lego/operator/config/prod/kustomization.yaml | jq -r '.[0] + "|" + (.[1] | gsub("\n"; " "))')"
case "$s3_switch" in
  Deployment\|*"path: /spec/replicas"*"value: "[0-9]*) ;;
  *)
    echo "FAIL: lego/operator/config/prod/kustomization.yaml has no replicas patch targeting the bex-s3gw Deployment (got '$s3_switch'); the runbook's S3 step edits it" >&2
    fail=1
    ;;
esac
for needle in 'name: bex-s3gw' 'path: /spec/replicas' 'kubectl -n bex-system get deploy bex-s3gw' '#d3--the-s3-compatible-api-sigv4-verified-by-bex'; do
  grep -qF -- "$needle" docs/runbooks/objectgw-kill-switch.md || {
    echo "FAIL: docs/runbooks/objectgw-kill-switch.md no longer shows '$needle' in its S3 API step" >&2
    fail=1
  }
done
grep -qF -- '### D3 — The S3-compatible API: SigV4 verified by bex' docs/ADR112-object-storage.md || {
  echo "FAIL: ADR112's D3 heading changed, so the runbook's anchor into it (#d3--the-s3-compatible-api-...) points nowhere" >&2
  fail=1
}
# The scrape is one target per pod (pod discovery in bex-system, the objectgw
# component's pod IP on :9090, a pod label), never the Service: the counters
# are per replica and a scrape of the ClusterIP reads one pod's series only, so
# the "Public gateway" panels showed about half of the traffic (the w21/m417
# t008 walk on production).
objectgw_scrape="$(yq -N -o=json -I=0 '
  .spec.source.helm.values | from_yaml |
  .serverFiles."prometheus.yml".scrape_configs[] |
  select(.job_name == "bex-objectgw")' deploy/gitops/base/prometheus.yaml | jq -cS '{
    static: (.static_configs // null),
    sd: [(.kubernetes_sd_configs // [])[] | {role, namespaces: .namespaces.names}],
    relabel: [(.relabel_configs // [])[] | {src: .source_labels, action, regex, target: .target_label, replacement}],
    keep: [(.metric_relabel_configs // [])[] | {regex, action}]}
  | walk(if type == "object" then with_entries(select(.value != null)) else . end)')"
want_scrape='{"keep":[{"action":"keep","regex":"bex_objectgw_.*"}],"relabel":[{"action":"keep","regex":"objectgw","src":["__meta_kubernetes_pod_label_app_bex_co_component"]},{"replacement":"${1}:9090","src":["__meta_kubernetes_pod_ip"],"target":"__address__"},{"src":["__meta_kubernetes_pod_name"],"target":"pod"}],"sd":[{"namespaces":["bex-system"],"role":"pod"}]}'
[ "$objectgw_scrape" = "$want_scrape" ] || {
  echo "FAIL: bex-objectgw scrape job is $objectgw_scrape, want $want_scrape" >&2
  echo "      a static target on the Service reads one replica's counters only; discover the pods (see the job's comment in prometheus.yaml)" >&2
  fail=1
}

# bex-api is scraped the same way (w21/084): production runs two replicas, so a
# static target on the Service reads one pod's counters and the request panels
# showed about half of the traffic. The job keeps each Ready pod's `internal`
# container port (:8091, where /metrics is served) and labels it with the pod
# name. Aggregating rules and panels depend on the replicas being separate
# series, and the keep depends on the Deployment's pod label and port name, so
# both are pinned: renaming the port would otherwise drop every target and the
# alerts would read absent series. The keep-list of metric families is not
# pinned here: scripts/obs-scrape-keep-check.sh guards it against the rules.
bexapi_scrape="$(yq -N -o=json -I=0 '
  .spec.source.helm.values | from_yaml |
  .serverFiles."prometheus.yml".scrape_configs[] |
  select(.job_name == "bex-api")' deploy/gitops/base/prometheus.yaml | jq -cS '{
    static: (.static_configs // null),
    path: .metrics_path,
    sd: [(.kubernetes_sd_configs // [])[] | {role, namespaces: .namespaces.names}],
    relabel: [(.relabel_configs // [])[] | {src: .source_labels, action, regex, target: .target_label, replacement}]}
  | walk(if type == "object" then with_entries(select(.value != null)) else . end)')"
want_bexapi_scrape='{"path":"/metrics","relabel":[{"action":"keep","regex":"bex-api;internal;true","src":["__meta_kubernetes_pod_label_app_kubernetes_io_name","__meta_kubernetes_pod_container_port_name","__meta_kubernetes_pod_ready"]},{"src":["__meta_kubernetes_pod_name"],"target":"pod"}],"sd":[{"namespaces":["bex-system"],"role":"pod"}]}'
[ "$bexapi_scrape" = "$want_bexapi_scrape" ] || {
  echo "FAIL: bex-api scrape job is $bexapi_scrape, want $want_bexapi_scrape" >&2
  echo "      a static target on the Service reads one replica's counters only; discover the Ready pods (see the job's comment in prometheus.yaml)" >&2
  fail=1
}
for render in "$tmp/bex-operator-prod.yaml" "$tmp/bex-operator-default.yaml"; do
  bexapi_target="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "bex-api")' "$render" | jq -cS '{
    label: .spec.template.metadata.labels["app.kubernetes.io/name"],
    ports: [.spec.template.spec.containers[].ports[]? | select(.name == "internal") | .containerPort]}')"
  [ "$bexapi_target" = '{"label":"bex-api","ports":[8091]}' ] || {
    echo "FAIL: bex-api Deployment in $(basename "$render") is $bexapi_target, want pod label app.kubernetes.io/name=bex-api and one container port named internal on 8091" >&2
    echo "      the bex-api scrape job in prometheus.yaml keeps exactly that label and port name; change them together" >&2
    fail=1
  }
done
