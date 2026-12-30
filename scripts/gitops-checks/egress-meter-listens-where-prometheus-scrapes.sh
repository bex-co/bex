#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/egress-meter-listens-where-prometheus-scrapes.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
operator="$(gitops_render bex-operator-prod)"
render="$(gitops_render prod-apps)"

# Outbound traffic is billed from this meter, so the address it listens on and
# the one Prometheus dials are held together. On the host network the Pod's
# address is its node's internal one; a $(HOST_IP) set after the variable that
# uses it stays unexpanded, so the order of the two counts.
echo "==> the egress meter listens on its node's internal address, where Prometheus scrapes it (ADR023)"
want='{"env":[{"name":"HOST_IP","valueFrom":{"fieldRef":{"fieldPath":"status.hostIP"}}},{"name":"BEX_EGRESS_METRICS_ADDR","value":"$(HOST_IP):9091"}],"hostNetwork":true,"port":9091}'
got="$(yq -N -o=json -I=0 'select(.kind == "DaemonSet" and .metadata.namespace == "bex-system" and .metadata.name == "bex-egress-meter") | .spec.template.spec |
  (.containers[] | select(.name == "egress-meter")) as $meter |
  {"env": [$meter.env[] | select(.name == "HOST_IP" or .name == "BEX_EGRESS_METRICS_ADDR")],
   "hostNetwork": .hostNetwork,
   "port": ($meter.ports[] | select(.name == "metrics") | .containerPort)}' "$operator")"
if [ "$got" != "$want" ]; then
  echo "FAIL: the egress meter must listen on its node's internal address, port 9091 (lego/operator/config/egress-meter/daemonset.yaml)" >&2
  echo "  want: $want" >&2
  echo "  got:  ${got:-no such meter}" >&2
  fail=1
fi
want='{"replacement":"${1}:9091","source_labels":["__meta_kubernetes_pod_ip"],"target_label":"__address__"}'
got="$(yq -N -o=json -I=0 'select(.kind == "Application" and .metadata.name == "prometheus") | .spec.source.helm.values | from_yaml |
  .serverFiles."prometheus.yml".scrape_configs[] | select(.job_name == "bex-egress-meter") |
  .relabel_configs[] | select(.target_label == "__address__") | sort_keys(.)' "$render")"
if [ "$got" != "$want" ]; then
  echo "FAIL: Prometheus must scrape the egress meter at its Pod's address, port 9091 (deploy/gitops/base/prometheus.yaml)" >&2
  echo "  want: $want" >&2
  echo "  got:  ${got:-no such scrape}" >&2
  fail=1
fi
