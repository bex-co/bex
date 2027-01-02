#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/hosting-namespaces-admit-platform-callers.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
operator="$(gitops_render bex-operator-prod)"
apps="$(gitops_render prod-apps)"
sources="$(gitops_render argo-sources)"
charts="$(gitops_render registry-charts)"

# bex-api writes each workspace's NetworkPolicies, so no render holds them: the
# golden file does, and TestHostingPlatformIngressGolden keeps it what bex-api
# writes. Every rule that admits another namespace's pods is resolved here to
# the production workloads it takes, and must take exactly the callers below
# (ADR043 D8.3). So a renamed label, a wider rule or a scrape job on another
# port fails here and not on production, where it would stall a new Postgres,
# cut external database connections or empty a metrics series.
echo "==> hosting namespaces admit exactly the platform workloads that connect to them, each on its ports"

golden=lego/backend/internal/store/testdata/hosting_platform_ingress.golden.jsonl
apps_only='{"matchExpressions":[{"key":"app.bex.co/app","operator":"Exists"}]}'
datastores='{"matchExpressions":[{"key":"app.bex.co/app","operator":"DoesNotExist"}]}'

# Prometheus's own ports come from its scrape jobs: every job that finds its
# targets in all namespaces can find a datastore's pod. cnpg-tenant-db-load
# scrapes the metrics port CNPG declares on an instance, as cnpg-tenant-db does.
scraped="$(yq -o=json -I=0 'select(.kind == "ArgoChartValues" and .metadata.name == "prometheus")' "$sources" | jq -r '
  [ .spec.values.serverFiles["prometheus.yml"].scrape_configs[]
    | select(any(.kubernetes_sd_configs[]?; .role != "node" and (.namespaces.names // []) == []))
    | .job_name as $job
    | [.relabel_configs[]? | select(.target_label == "__address__").replacement | split(":")[-1]] as $ports
    | if $ports != [] then $ports[] elif $job == "cnpg-tenant-db-load" then "9187" else "the port \($job) finds" end
    | "TCP/\(.)" ] | unique | join(",")')"

want="$(sort <<WANT
allow-activator-ingress: bex-system/bex-activator -> every port of $apps_only
allow-datastore-control-ingress: bex-system/bex-api -> TCP/5432 of $datastores
allow-datastore-control-ingress: bex-system/bex-kv-sni-proxy -> TCP/6380,TCP/6381 of $datastores
allow-datastore-control-ingress: bex-system/bex-pg-sni-proxy -> TCP/5432 of $datastores
allow-datastore-control-ingress: cnpg-system/cnpg-operator-cloudnative-pg -> TCP/8000 of $datastores
allow-datastore-control-ingress: monitoring/prometheus-server -> $scraped of $datastores
allow-operator-probe-ingress: bex-system/bex-controller-manager -> every port of {}
allow-traefik-ingress: traefik/traefik -> every port of {}
WANT
)"

got="$(yq -o=json -I=0 'select(.kind | test("^(CronJob|DaemonSet|Deployment|Job|StatefulSet)$"))' "$operator" "$apps" "$sources" "$charts" \
  | jq -rs --slurpfile policies "$golden" '
  [ .[] | {namespace: .metadata.namespace, name: .metadata.name,
           labels: ((.spec.jobTemplate.spec // .spec).template.metadata.labels // {})} ] as $workloads
  | $policies[] | .name as $policy | (.podSelector | tojson) as $pods | .ingress[]
  | ([(.ports // [])[] | "\(.protocol)/\(.port)\(if .endPort then "-\(.endPort)" else "" end)"] | sort | join(",")) as $ports
  | .from[] | . as $peer
  | ([ $workloads[] | select(.namespace == $peer.namespaceSelector.matchLabels["kubernetes.io/metadata.name"])
       | select(.labels + ($peer.podSelector.matchLabels // {}) == .labels) | "\(.namespace)/\(.name)" ]) as $callers
  | (if $callers == [] then "no workload (\($peer | tojson))" else $callers[] end)
  | "\($policy): \(.) -> \(if $ports == "" then "every port" else $ports end) of \($pods)"' | sort)"
same "$want" "$got" \
  "hosting namespaces do not admit exactly the platform workloads that connect to them; change lego/backend/internal/store/namespaces.go, its golden file and this check with the workload or the scrape job"
