#!/usr/bin/env bash
# Every independent GitOps check (scripts/lib/gitops-check.sh) passes on
# production's render and refuses a render broken the way it guards against,
# so none can be green without looking; so do the sourced checks that grep
# yq's output for a violation, every time (w22/148). Needs kubectl, helm, yq
# v4 and jq.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/good" "$tmp/bad" "$tmp/empty"
kubectl kustomize lego/operator/config/prod >"$tmp/good/bex-operator-prod.yaml"
kubectl kustomize deploy/gitops/overlays/prod >"$tmp/good/prod-apps.yaml"
bash scripts/lib/gitops-argo-sources.sh "$tmp/good/prod-apps.yaml" >"$tmp/good/argo-sources.yaml"
bash scripts/lib/gitops-registry-charts.sh "$tmp/good/argo-sources.yaml" "$tmp/charts" >"$tmp/good/registry-charts.yaml"
bash scripts/ops/argocd-manifest.sh >"$tmp/good/argocd-install.yaml"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# edit_render RENDER YQ_EDIT: bad/ holds the good renders, RENDER changed by YQ_EDIT.
edit_render() {
  cp "$tmp/good/"*.yaml "$tmp/bad/"
  yq "$2" "$tmp/good/$1.yaml" >"$tmp/bad/$1.yaml"
  ! cmp -s <(yq . "$tmp/good/$1.yaml") "$tmp/bad/$1.yaml" || fail "the edit of $1 changed nothing: $2"
}

tested=" "
# refuses CHECK MESSAGE YQ_EDIT [RENDER]: CHECK passes on the good renders (run
# once a check) and, with RENDER (bex-operator-prod) changed by YQ_EDIT, exits
# non-zero saying MESSAGE.
refuses() {
  local check="scripts/gitops-checks/$1.sh" message="$2" edit="$3" render="${4:-bex-operator-prod}"
  if [[ "$tested" != *" $check "* ]]; then
    GITOPS_RENDERS="$tmp/good" bash "$check" >"$tmp/out" 2>&1 || fail "$check refuses production's render: $(cat "$tmp/out")"
    tested+="$check "
  fi
  edit_render "$render" "$edit"
  if GITOPS_RENDERS="$tmp/bad" bash "$check" >"$tmp/out" 2>&1; then fail "$check passes a render with: $edit"; fi
  grep -qF "$message" "$tmp/out" || fail "$check did not say '$message': $(cat "$tmp/out")"
}

kv='select(.kind == "DaemonSet" and .metadata.name == "bex-kv-sni-proxy")'
cert='select(.kind == "Certificate" and .metadata.name == "bex-kv-regional-tls")'
api='select(.kind == "Deployment" and .metadata.name == "bex-api")'

refuses datastore-proxies-trust-fixed-terraform-load "kv-sni-proxy trusts '0.0.0.0/0'" \
  "($kv | .spec.template.spec.containers[].env[] | select(.name == \"BEX_PROXY_PROTOCOL_TRUSTED_CIDRS\") | .value) = \"0.0.0.0/0\""
surge=sni-proxy-daemonsets-surge-drain-within
refuses $surge "must roll with maxSurge 1" "($kv | .spec.updateStrategy.rollingUpdate.maxSurge) = 0"
refuses $surge "must pause in preStop" "($kv | .spec.template.spec.terminationGracePeriodSeconds) = 1"
tls=key-value-regional-multi-san-tls-certificate
refuses $tls "want all five Render regions" "del($cert | .spec.dnsNames[0])"
refuses $tls "issuer/secret" "($cert | .spec.issuerRef.name) = \"selfsigned\""
refuses $tls "regional-tls mount" "($kv | .spec.template.spec.volumes[] | select(.name == \"regional-tls\") | .secret.optional) = false"
refuses agent-session-hibernation-stays-retired "retired agent-snapshot env: BEX_AGENT_SNAPSHOT_X" \
  "($api | .spec.template.spec.containers[] | select(.name == \"api\") | .env) += [{\"name\": \"BEX_AGENT_SNAPSHOT_X\", \"value\": \"1\"}]"
billing=prod-bex-api-declares-billing-settings
api_env="$api | .spec.template.spec.containers[] | select(.name == \"api\") | .env"
refuses $billing "must declare BEX_STRIPE_EPOCH once as an RFC 3339 time" \
  "($api_env | .[] | select(.name == \"BEX_STRIPE_EPOCH\")) = {\"name\": \"BEX_STRIPE_EPOCH\", \"valueFrom\": {\"secretKeyRef\": {\"name\": \"bex-stripe\", \"key\": \"BEX_STRIPE_EPOCH\"}}}"
refuses $billing "got: '2026-12-16'" "($api_env | .[] | select(.name == \"BEX_STRIPE_EPOCH\") | .value) = \"2026-12-16\""
refuses $billing "got: '1 all'" "($api_env) |= [{\"name\": \"BEX_REQUIRE_PAYMENT_METHOD\", \"value\": \"1\"}] + ."
refuses $billing "must declare BEX_STRIPE_PORTAL_CONFIGURATION_ID once" "del($api_env | .[] | select(.name == \"BEX_STRIPE_PORTAL_CONFIGURATION_ID\"))"
refuses $billing "must declare BEX_REQUIRE_PAYMENT_METHOD once as 1 or all" "($api_env | .[] | select(.name == \"BEX_REQUIRE_PAYMENT_METHOD\") | .value) = \"0\""
refuses $billing "must declare BEX_STRIPE_TAX_BEHAVIOR once" "($api_env) += [{\"name\": \"BEX_STRIPE_TAX_CODE\", \"value\": \"txcd_10102000\"}]"
refuses disk-snapshot-location-agrees-across-operator-bex-api "must list disk snapshots where the operator writes them" \
  "($api_env | .[] | select(.name == \"BEX_DISK_SNAPSHOT_BUCKET\") | .value) = \"elsewhere\""
waves=daemonsets-sync-in-last-wave
wave='.metadata.annotations."argocd.argoproj.io/sync-wave"'
refuses $waves "DaemonSet bex-system/bex-kv-sni-proxy is in sync wave 0 of bex-operator-prod, whose last is 1" "del($kv | $wave)"
refuses $waves "DaemonSet bex-system/bex-egress-meter is in sync wave 1 of bex-operator-prod, whose last is 2" "($api | $wave) = \"2\""
refuses $waves "DaemonSet kube-system/seccomp-profiles is in sync wave 0 of prod-apps, whose last is 10" \
  "(select(.kind == \"DaemonSet\" and .metadata.name == \"seccomp-profiles\") | $wave) = \"0\"" prod-apps
refuses $waves "Deployment bex-system/tenant-headroom is in sync wave 3 of prod-apps, whose last is 10" \
  "(select(.kind == \"Deployment\" and .metadata.name == \"tenant-headroom\") | $wave) = \"3\"" prod-apps
refuses $waves "lists DaemonSet bex-system/bex-agent-image-prewarm as early" \
  "(select(.kind == \"DaemonSet\" and .metadata.name == \"bex-agent-image-prewarm\") | $wave) = \"1\""
refuses $waves "prod-apps renders no DaemonSet" 'select(.kind != "DaemonSet")' prod-apps
readers=bex-db-readers-roll-beside-bex-api
for name in bex-ssh-gateway bex-log-forwarder; do
  refuses $readers "Deployment/$name reads bex-db in sync wave 0, before bex-api migrates it in wave 1" \
    "del(select(.kind == \"Deployment\" and .metadata.name == \"$name\") | $wave)"
done
refuses $readers "so this check looks at nothing" "del($api)"
for name in bex-s3gw bex-log-forwarder; do
  login="select(.kind == \"Deployment\" and .metadata.name == \"$name\") | .spec.template.spec.containers[].env[] | select(.name == \"BEX_CP_DB_URI\") | .valueFrom.secretKeyRef"
  refuses $readers "want bex-api alone" "($login | .name) = \"bex-db-app\""
  refuses $readers "the bex-db login of Deployment/$name is optional" "($login | .optional) = true"
done
credentials=operator-credentials-keep-sessions-apart
# grant ROLE GROUP RESOURCE VERB: the yq edit that adds the grant to the ClusterRole.
grant() {
  printf '(select(.kind == "ClusterRole" and .metadata.name == "%s") | .rules) += [{"apiGroups": ["%s"], "resources": ["%s"], "verbs": ["%s"]}]' "$@"
}
for subresource in exec attach portforward; do
  refuses $credentials "/pods/$subresource: get" "$(grant bex-operator-day-to-day "" "pods/$subresource" get)" prod-apps
done
refuses $credentials "/pods/*: create" "$(grant bex-operator-day-to-day "" "pods/*" create)" prod-apps
refuses $credentials "batch/jobs: create" "$(grant bex-operator-day-to-day batch jobs create)" prod-apps
refuses $credentials "/secrets: get" "$(grant bex-operator-exec "" secrets get)" prod-apps
# The session role held by the day-to-day credential: under its own name, as the
# user Kubernetes knows it by, through its namespace's group, and from a chart.
refuses $credentials "extra:   cluster-wide /pods/exec: create,get" \
  '(select(.kind == "ClusterRoleBinding" and .metadata.name == "bex-operator-exec") | .subjects[0].name) = "bex-operator"' prod-apps
for subject in '"User", "name": "system:serviceaccount:kube-system:bex-operator"' '"Group", "name": "system:serviceaccounts:kube-system"'; do
  refuses $credentials "extra:   cluster-wide /pods/exec: create,get" \
    "(select(.kind == \"ClusterRoleBinding\" and .metadata.name == \"bex-operator-exec\") | .subjects) += [{\"kind\": $subject}]" prod-apps
done
refuses $credentials "extra:   cluster-wide /pods/exec: create,get" \
  '(select(.kind == "ClusterRoleBinding" and .metadata.name == "etcd-metrics-auth")) |= (.roleRef.name = "bex-operator-exec" | .subjects = [{"kind": "ServiceAccount", "name": "bex-operator", "namespace": "kube-system"}])' argo-sources
refuses $credentials "must render the bex-operator-exec-namespaces policy" \
  '(select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "bex-operator-exec-namespaces") | .spec.validationActions) = ["Audit"]' prod-apps
refuses $credentials "must render the bex-operator-exec-namespaces policy" \
  'select(.metadata.name != "bex-operator-exec-namespaces")' prod-apps
host=host-privileged-pods-stay-out-operator-sessions
session_policy='select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-operator-exec-namespaces")'
# variable NAME EDIT: the yq edit that changes the session policy's variable NAME so.
variable() {
  printf '(%s | .spec.variables[] | select(.name == "%s") | .expression) |= %s' "$session_policy" "$@"
}
meter='select(.kind == "DaemonSet" and .metadata.name == "bex-egress-meter")'
refuses $host "DaemonSet bex-system/bex-traffic-meter has the host network, a host path" "($meter | .metadata.name) = \"bex-traffic-meter\""
refuses $host "Deployment bex-system/bex-api has the host network" "($api | .spec.template.spec.hostNetwork) = true"
refuses $host "Deployment bex-system/bex-api has the host PID namespace" "($api | .spec.template.spec.hostPID) = true"
refuses $host "Deployment bex-system/bex-api has the host IPC namespace" "($api | .spec.template.spec.hostIPC) = true"
refuses $host "Deployment bex-system/bex-api has a privileged container" \
  "($api | .spec.template.spec.initContainers) += [{\"name\": \"setup\", \"image\": \"x\", \"securityContext\": {\"privileged\": true}}]"
refuses $host "Deployment bex-system/bex-api has a host path" \
  "($api | .spec.template.spec.volumes) += [{\"name\": \"node\", \"hostPath\": {\"path\": \"/\"}}]"
refuses $host "DaemonSet monitoring/seccomp-profiles has a host path" \
  '(select(.kind == "DaemonSet" and .metadata.name == "seccomp-profiles") | .metadata.namespace) = "monitoring"' prod-apps
refuses $host "DaemonSet bex-system/bex-listener-reader has the host PID namespace" \
  "$(variable refusedPods 'sub(", .bex-listener-reader-."; "")')" prod-apps
for list in openNamespaces forwardNamespaces; do
  refuses $host "DaemonSet kube-system/bex-apiserver-handoff has a host path" "$(variable $list "sub(\"\\[\"; \"['kube-system', \")")" prod-apps
  refuses $host "renders no bex-operator-exec-namespaces policy with a $list variable" \
    "del($session_policy | .spec.variables[] | select(.name == \"$list\"))" prod-apps
done
refuses $host "DaemonSet /bex-egress-meter has the host network" "del($meter | .metadata.namespace)"
# What the other Argo CD sources deploy: an in-repo chart, a chart's own values
# and a subchart's, and Pods a ServiceAccount creates where no render shows them.
refuses $host "DaemonSet monitoring/etcd-metrics has the host network" "$(variable refusedPods 'sub(".etcd-metrics-., "; "")')" prod-apps
refuses $host "Application monitoring/log-shipper's chart gives log-shipper-… a host path (alloy.mounts.varlog)" \
  "$(variable refusedPods 'sub(", .log-shipper-."; "")')" prod-apps
refuses $host "Application monitoring/prometheus's chart gives prometheus-prometheus-node-exporter-… the host root filesystem" \
  "$(variable refusedPods 'sub(", .prometheus-prometheus-node-exporter-."; "")')" prod-apps
refuses $host "Application monitoring/loki's chart gives loki-… the host network (singleBinary.hostNetwork)" \
  '(select(.kind == "ArgoChartValues" and .metadata.name == "loki") | .spec.values.singleBinary.hostNetwork) = true' argo-sources
refuses $host "RoleBinding opensandbox-snapshot/opensandbox-snapshot-jobs lets opensandbox-system/opensandbox-controller-manager create Pods where Pod Security admits privileged Pods" \
  "$(variable forwardNamespaces "sub(\"\\[\"; \"['opensandbox-snapshot', \")")" prod-apps
refuses $host "RoleBinding bex-system/bex-operator-backup-minter lets bex-system/bex-controller-manager create Pods where Pod Security admits privileged Pods" \
  '(select(.kind == "RoleBinding" and .metadata.name == "bex-operator-backup-minter") | .roleRef) = {"apiGroup": "rbac.authorization.k8s.io", "kind": "ClusterRole", "name": "edit"}' prod-apps
refuses $host "the policy's refusedPods is not a literal of quoted strings" "$(variable refusedPods '"params.pods"')" prod-apps
hardened=gitops-pods-are-hardened
prewarm='select(.kind == "DaemonSet" and .metadata.name == "build-image-prewarm")'
for edit in "del($prewarm | .spec.template.spec.securityContext.runAsNonRoot)" \
  "($prewarm | .spec.template.spec.containers[0].securityContext.readOnlyRootFilesystem) = false" \
  "del($prewarm | .spec.template.spec.automountServiceAccountToken)"; do
  refuses $hardened "extra:   bex-system/build-image-prewarm" "$edit" prod-apps
done
refuses $hardened "extra:   bex-system/coredns" \
  '(select(.kind == "Deployment" and .metadata.name == "coredns") | .metadata.namespace) = "bex-system"' prod-apps
refuses $hardened "missing: kube-system/seccomp-profiles" \
  'del(select(.kind == "DaemonSet" and .metadata.name == "seccomp-profiles"))' prod-apps
refuses $hardened "extra:   bex-system/tenant-headroom" \
  '(select(.kind == "Deployment" and .metadata.name == "tenant-headroom") | .spec.template.spec.initContainers) = [{"name": "setup", "image": "x"}]' prod-apps
refuses $hardened "extra:   bex-system/tenant-headroom" \
  '(select(.kind == "Deployment" and .metadata.name == "tenant-headroom")) |= (.kind = "StatefulSet" | del(.spec.template.spec.securityContext))' prod-apps
reviewed=prod-applications-use-reviewed-sources
# app NAME: the yq path of Application NAME's spec.
app() {
  printf '(select(.kind == "Application" and .metadata.name == "%s") | .spec)' "$1"
}
refuses $reviewed "Application prometheus is in project default, not bex-platform" "$(app prometheus).project = \"default\"" prod-apps
refuses $reviewed "Application etcd-metrics is in project null, not bex-platform" "del($(app etcd-metrics).project)" prod-apps
refuses $reviewed "Application etcd-metrics names no source" "del($(app etcd-metrics).source)" prod-apps
# A source of its own, and one of several.
refuses $reviewed "Application prometheus deploys prometheus of https://prometheus-community.github.io/helm-charts at 25.27.0, which is neither" \
  "$(app prometheus).source = {\"repoURL\": \"https://prometheus-community.github.io/helm-charts\", \"chart\": \"prometheus\", \"targetRevision\": \"25.27.0\"}" prod-apps
refuses $reviewed "Application grafana deploys charts of git@github.com:other/charts.git at main, which is neither" \
  "$(app grafana).sources += [{\"repoURL\": \"git@github.com:other/charts.git\", \"path\": \"charts\", \"targetRevision\": \"main\"}]" prod-apps
refuses $reviewed "Application etcd-metrics deploys etcd-metrics of git@github.com:bex-co/bex.git at main, which is neither" \
  "$(app etcd-metrics).source.chart = \"etcd-metrics\"" prod-apps
# A mirror chart by a digest the lock does not hold, by a tag, and by another chart's digest.
stale="sha256:$(printf '0%.0s' {1..64})"
for revision in "$stale" 25.27.0 "$(awk -F '|' '$1 == "loki" { print $5 }' deploy/helm-artifacts.lock)"; do
  refuses $reviewed "Application prometheus deploys . of oci://ghcr.io/bex-co/bex-charts/prometheus at $revision, which is neither" \
    "$(app prometheus).source.targetRevision = \"$revision\"" prod-apps
done
# A chart the lock holds without a mirror digest, and one it does not hold.
for chart in cilium unknown; do
  refuses $reviewed "Application prometheus deploys . of oci://ghcr.io/bex-co/bex-charts/$chart at -, which is neither" \
    "$(app prometheus).source |= (.repoURL = \"oci://ghcr.io/bex-co/bex-charts/$chart\" | .targetRevision = \"-\")" prod-apps
done
refuses $reviewed "prod-apps renders no Application" 'select(.kind != "Application")' prod-apps
refuses client-side-applied-objects-fit-annotation "ConfigMap monitoring/prometheus-alerting-rules is" \
  'del(select(.kind == "ConfigMap" and .metadata.name == "prometheus-alerting-rules") | .metadata.annotations)' prod-apps
edge=edge-pods-memory-is-bounded
edge_resources='(select(.kind == "ArgoChartValues" and .metadata.name == "traefik") | .spec.values.resources)'
refuses $edge "edge pods have no memory limit" "$edge_resources = {}" argo-sources
refuses $edge "edge pods have a memory limit of 512Mi" "$edge_resources.limits.memory = \"512Mi\"" argo-sources
refuses $edge "edge pods have a memory limit of 4Gi" "$edge_resources.limits.memory = \"4Gi\"" argo-sources
refuses $edge "edge pods do not request both CPU and memory" "del($edge_resources.requests.memory)" argo-sources
refuses $edge "edge pods have a CPU limit" "$edge_resources.limits.cpu = \"1\"" argo-sources
nodes=workspace-pods-reach-no-node-or-metadata
deny='select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "deny-tenant-node-and-metadata-egress")'
for edit in "del($deny)" "($deny | .kind) = \"CiliumNetworkPolicy\"" "del($deny | .spec.egressDeny[1])" \
  "($deny | .spec.egressDeny[0].toEntities) -= [\"remote-node\"]" \
  "($deny | .spec.egressDeny[0].toPorts) = [{\"ports\": [{\"port\": \"443\", \"protocol\": \"TCP\"}]}]" \
  "($deny | .spec.endpointSelector.matchExpressions) += [{\"key\": \"app.bex.co/app\", \"operator\": \"Exists\"}]" \
  "($deny | .spec.endpointSelector.matchExpressions[0].key) = \"bex.co/workspace\""; do
  refuses $nodes "deny-tenant-node-and-metadata-egress must be as on the left" "$edit" prod-apps
done
tier=edge-cache-tier-boundary
# ccnp_edit NAME EDIT: the yq edit that changes CiliumClusterwideNetworkPolicy NAME's spec so.
ccnp_edit() {
  printf '(select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "%s") | .spec) |= (%s)' "$1" "$2"
}
for edit in \
  '.enableDefaultDeny.ingress = true' \
  '.enableDefaultDeny.egress = true' \
  '.endpointSelector.matchLabels = {"app.bex.co/edge-cache": "hello"}' \
  '.ingressDeny[0].fromEndpoints = [{}]' \
  '.ingressDeny[0].fromEntities = ["host"]' \
  '.ingressDeny[0].fromEndpoints[0].matchExpressions |= [.[0]]' \
  '.ingressDeny[0].fromEndpoints[0].matchLabels = {"k8s:io.kubernetes.pod.namespace": "default"}' \
  '.ingressDeny[0].toPorts = [{"ports": [{"port": "80", "protocol": "TCP"}]}]' \
  'del(.ingressDeny)' \
  '.egressDeny[0].toEntities = ["all"]' \
  '.egressDeny[0].toPorts = [{"ports": [{"port": "80", "protocol": "TCP"}]}]' \
  'del(.egressDeny)' \
  '.egress = [{"toEntities": ["world"]}]'; do
  refuses $tier "edge-cache-tier-boundary must deny" "$(ccnp_edit $tier "$edit")" prod-apps
done
refuses $tier "no such policy" 'select(.metadata.name != "edge-cache-tier-boundary")' prod-apps
ports=control-plane-ports-refuse-edge-monitoring
for edit in \
  'del(.ingressDeny[0].fromEndpoints[0])' \
  'del(.ingressDeny[0].fromEndpoints[2])' \
  '.ingressDeny[0].fromEndpoints[1].matchExpressions[1].values += ["grafana"]' \
  '.ingressDeny[0].fromEndpoints = [{"matchExpressions": [{"key": "k8s:io.kubernetes.pod.namespace", "operator": "NotIn", "values": ["bex-system"]}]}]' \
  '.ingressDeny[0].toPorts[0].ports[0].port = "8090"' \
  '.enableDefaultDeny.ingress = true' \
  '.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount" = "bex-api"' \
  'del(.ingressDeny)'; do
  refuses $ports "bex-api-internal-ingress must deny" "$(ccnp_edit bex-api-internal-ingress "$edit")" prod-apps
done
for edit in \
  'del(.ingressDeny[1])' \
  'del(.ingressDeny[0].fromEndpoints[0])' \
  '.ingressDeny[0].fromEndpoints[1].matchExpressions[1].values += ["loki"]' \
  '.ingressDeny[1].fromEndpoints[1] = {"matchExpressions": [{"key": "k8s:io.kubernetes.pod.namespace", "operator": "In", "values": ["monitoring"]}, {"key": "k8s:app.kubernetes.io/name", "operator": "NotIn", "values": ["grafana"]}]}' \
  '.ingressDeny += [{"fromEntities": ["host", "remote-node"], "toPorts": [{"ports": [{"port": "8000", "protocol": "TCP"}]}]}]' \
  '.endpointSelector.matchLabels."k8s:cnpg.io/cluster" = "auth-db"'; do
  refuses $ports "bex-db-ingress must deny" "$(ccnp_edit bex-db-ingress "$edit")" prod-apps
done
for edit in \
  '.enableDefaultDeny.ingress = true' \
  '.ingressDeny[0].fromEndpoints = [{}]' \
  '.ingressDeny[0].fromEndpoints[0].matchExpressions = [{"key": "k8s:io.kubernetes.pod.namespace", "operator": "NotIn", "values": ["bex-system"]}]' \
  '.ingressDeny[0].fromEntities = ["remote-node"]' \
  '.ingressDeny += [{"fromEntities": ["host", "kube-apiserver"], "toPorts": [{"ports": [{"port": "9443", "protocol": "TCP"}]}]}]' \
  'del(.ingressDeny[0].toPorts)' \
  '.ingressDeny[0].toPorts[0].ports[0].port = "8081"' \
  'del(.endpointSelector.matchLabels."k8s:control-plane")' \
  'del(.ingressDeny)'; do
  refuses $ports "operator-webhook-ingress must deny" "$(ccnp_edit operator-webhook-ingress "$edit")" prod-apps
done
for edit in \
  'del(.ingressDeny[0].toPorts[0].ports[0])' \
  'del(.ingressDeny[0].toPorts[0].ports[1])' \
  'del(.ingressDeny[0].toPorts[0].ports[2])' \
  '.ingressDeny[0].fromEndpoints[0].matchExpressions[1].values += ["monitoring"]' \
  'del(.ingressDeny[0].fromEndpoints[0].matchExpressions[0])' \
  'del(.ingressDeny[0].fromEndpoints[0].matchExpressions[1])' \
  '.ingressDeny[0].fromEntities = ["host"]' \
  '.enableDefaultDeny.ingress = true' \
  'del(.ingressDeny)'; do
  refuses $ports "ssh-gateway-edge-ingress must deny" "$(ccnp_edit ssh-gateway-edge-ingress "$edit")" prod-apps
done
refuses $ports "no such policy" 'select(.metadata.name != "bex-api-internal-ingress")' prod-apps
refuses $ports "no such policy" 'select(.metadata.name != "bex-db-ingress")' prod-apps
refuses $ports "no such policy" 'select(.metadata.name != "operator-webhook-ingress")' prod-apps
refuses $ports "no such policy" 'select(.metadata.name != "ssh-gateway-edge-ingress")' prod-apps
probe_job='select(.kind == "CronJob" and .metadata.name == "analytics-datasource-probe")'
refuses $ports "must carry app.kubernetes.io/name: analytics-datasource-probe" "del($probe_job | .spec.jobTemplate.spec.template.metadata)" prod-apps
refuses $ports "must carry app.kubernetes.io/name: analytics-datasource-probe" \
  "($probe_job | .spec.jobTemplate.spec.template.metadata.labels.\"app.kubernetes.io/name\") = \"probe\"" prod-apps
callers=monitoring-admits-its-callers
rules="monitoring's rules for bex-system are not the five this check names"
workloads="the bex-system workloads monitoring admits are not the ones whose manifests name Loki or Prometheus"
# monitoring_edit NAME EDIT: the yq edit that changes monitoring's NetworkPolicy NAME's spec so.
monitoring_edit() {
  printf '(select(.kind == "NetworkPolicy" and .metadata.namespace == "monitoring" and .metadata.name == "%s") | .spec) |= (%s)' "$1" "$2"
}
for edit in \
  '.ingress += [{"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}}}]}]' \
  '.ingress += [{"from": [{"namespaceSelector": {}}], "ports": [{"port": 9093}]}]' \
  '.ingress += [{"from": [{"namespaceSelector": {"matchExpressions": [{"key": "kubernetes.io/metadata.name", "operator": "NotIn", "values": ["default"]}]}}]}]' \
  '.ingress += [{"ports": [{"port": 3100}]}]'; do
  refuses $callers "$rules" "$(monitoring_edit deny-tenant-ingress "$edit")" prod-apps
done
for edit in \
  'del(.ingress[0].ports)' \
  '.ingress[0].ports[0].port = 9095' \
  '.ingress[0].ports[0].endPort = 9095' \
  '.podSelector = {}' \
  'del(.ingress[0].from[1])' \
  'del(.ingress[0].from[0].podSelector)' \
  '.ingress[0].from[0].podSelector = {"matchExpressions": [{"key": "app.bex.co/component", "operator": "Exists"}]}'; do
  refuses $callers "$rules" "$(monitoring_edit allow-bex-system-loki "$edit")" prod-apps
done
refuses $callers "$rules" "$(monitoring_edit allow-bex-system-prometheus 'del(.podSelector.matchLabels."app.kubernetes.io/component")')" prod-apps
refuses $callers "$rules" 'select(.kind != "NetworkPolicy" or .metadata.name != "allow-bex-system-prometheus")' prod-apps
refuses $callers "$rules" \
  '(select(.kind == "CiliumNetworkPolicy" and .metadata.name == "allow-node-image-pulls") | .metadata.namespace) = "monitoring"' prod-apps
refuses $callers "$workloads" "($api | .spec.template.metadata.labels.\"app.kubernetes.io/name\") = \"api\""
refuses $callers "$workloads" \
  'del(select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") | .spec.template.metadata.labels."control-plane")'
refuses $callers "extra:   bex-kv-sni-proxy ->" "($kv | .spec.template.metadata.labels.\"app.bex.co/component\") = \"log-forwarder\""
refuses $callers "missing: bex-kv-sni-proxy -> prometheus-alertmanager" \
  "($kv | .spec.template.spec.containers[0].env) += [{\"name\": \"ALERTS\", \"value\": \"http://prometheus-alertmanager.monitoring.svc:9093\"}]"
hosting=hosting-namespaces-admit-platform-callers
pg='select(.kind == "DaemonSet" and .metadata.name == "bex-pg-sni-proxy")'
# prometheus_job NAME EDIT: the yq edit that changes scrape job NAME so.
prometheus_job() {
  printf '(select(.kind == "ArgoChartValues" and .metadata.name == "prometheus") | .spec.values.serverFiles."prometheus.yml".scrape_configs[] | select(.job_name == "%s")) |= (%s)' "$1" "$2"
}
refuses $hosting "missing: allow-datastore-control-ingress: bex-system/bex-pg-sni-proxy -> TCP/5432" "($pg | .spec.template.metadata.labels.\"app.bex.co/component\") = \"pg-proxy\""
refuses $hosting "extra:   allow-datastore-control-ingress: bex-system/bex-objectgw -> TCP/5432" \
  '(select(.kind == "Deployment" and .metadata.name == "bex-objectgw") | .spec.template.metadata.labels."app.bex.co/component") = "pg-sni-proxy"'
refuses $hosting "extra:   allow-datastore-control-ingress: monitoring/prometheus-alertmanager -> TCP/9121" \
  '(select(.kind == "StatefulSet" and .metadata.name == "prometheus-alertmanager") | .spec.template.metadata.labels) += {"app.kubernetes.io/name": "prometheus", "app.kubernetes.io/component": "server"}' registry-charts
refuses $hosting "missing: allow-datastore-control-ingress: cnpg-system/cnpg-operator-cloudnative-pg -> TCP/8000" \
  'del(select(.kind == "Deployment" and .metadata.name == "cnpg-operator-cloudnative-pg") | .spec.template.metadata.labels."app.kubernetes.io/name")' registry-charts
refuses $hosting "missing: allow-datastore-control-ingress: monitoring/prometheus-server -> TCP/9092,TCP/9121,TCP/9127,TCP/9187" \
  "$(prometheus_job bex-pg-proxy 'del(.kubernetes_sd_configs[].namespaces)')" argo-sources
refuses $hosting "TCP/the port cnpg-tenant-pooler finds" \
  "$(prometheus_job cnpg-tenant-pooler 'del(.relabel_configs[] | select(.target_label == "__address__"))')" argo-sources
store=openbao-admits-its-callers
rules="the network policies in secrets are not the two this check names"
workloads="the bex-system workloads OpenBao admits are not the ones whose manifests name a host in secrets"
# secrets_edit NAME EDIT: the yq edit that changes secrets' NetworkPolicy NAME's spec so.
secrets_edit() {
  printf '(select(.kind == "NetworkPolicy" and .metadata.namespace == "secrets" and .metadata.name == "%s") | .spec) |= (%s)' "$1" "$2"
}
for edit in \
  'del(.ingress[0].ports)' \
  '.ingress[0].ports[0].endPort = 8201' \
  'del(.ingress[0].from[0].podSelector)' \
  '.ingress[0].from += [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "traefik"}}}]' \
  'del(.ingress[1])' \
  '.ingress += [{"ports": [{"port": 8200}]}]'; do
  refuses $store "$rules" "$(secrets_edit deny-tenant-ingress "$edit")" prod-apps
done
for edit in \
  'del(.ingress[0].from[0].podSelector)' \
  'del(.ingress[0].from[0].podSelector.matchLabels."app.kubernetes.io/component")' \
  '.podSelector = {}'; do
  refuses $store "$rules" "$(secrets_edit allow-monitoring-openbao-metrics "$edit")" prod-apps
done
refuses $store "$rules" 'select(.kind != "NetworkPolicy" or .metadata.name != "allow-monitoring-openbao-metrics")' prod-apps
refuses $store "$rules" \
  '(select(.kind == "CiliumNetworkPolicy" and .metadata.name == "allow-node-image-pulls") | .metadata.namespace) = "secrets"' prod-apps
refuses $store "$workloads" "$(secrets_edit deny-tenant-ingress 'del(.ingress[0].from[2])')" prod-apps
refuses $store "missing: bex-system/bex-s3gw" \
  'del(select(.kind == "Deployment" and .metadata.name == "bex-s3gw") | .spec.template.metadata.labels."app.bex.co/component")'
refuses $store "extra:   bex-system/bex-kv-sni-proxy" "($kv | .spec.template.metadata.labels.\"app.bex.co/component\") = \"s3gw\""
refuses $store "missing: bex-system/bex-kv-sni-proxy" \
  "($kv | .spec.template.spec.containers[0].env) += [{\"name\": \"STORE\", \"value\": \"http://openbao.secrets.svc:8200\"}]"
callers=edge-admits-its-callers
rules="the network policies in traefik are not edge-ingress"
edge_ingress='(select(.kind == "NetworkPolicy" and .metadata.name == "edge-ingress") | .spec)'
# A yq edit of the policy's spec, and the line the check then names.
while IFS='~' read -r edit message; do
  refuses $callers "$rules" "$edge_ingress |= ($edit)" prod-apps
  grep -qF -- "$message" "$tmp/out" || fail "$callers did not name '$message': $(cat "$tmp/out")"
done <<'CASES'
.ingress[0].from = [{"ipBlock": {"cidr": "10.10.0.7/32"}}]~extra:   {"ipBlock":{"cidr":"10.10.0.7/32"}} -> TCP/8443
del(.ingress[0].ports[1])~missing: anyone -> TCP/8443
del(.ingress[0].ports[2])~missing: anyone -> TCP/2222
del(.ingress[0].ports)~extra:   anyone -> every port
.ingress[0].ports[0].endPort = 9102~extra:   anyone -> TCP/8000-9102
.ingress[0].ports[0].protocol = "UDP"~extra:   anyone -> UDP/8000
.ingress[0].ports += [{"port": 9101}]~extra:   anyone -> TCP/9101
del(.ingress[1].from)~extra:   anyone -> TCP/9100
del(.ingress[1].from[0].podSelector)~extra:   {"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"monitoring"}}} -> TCP/9102
.ingress[1].from += [{"podSelector": {}}]~extra:   {"podSelector":{}} -> TCP/9100
del(.ingress[1].ports[2])~"kubernetes.io/metadata.name":"monitoring"}},"podSelector":{"matchLabels":{"app.kubernetes.io/component":"server","app.kubernetes.io/name":"prometheus"}}} -> TCP/9102
del(.ingress)~missing: anyone -> TCP/8000
del(.ingress[2])~missing: {"podSelector":{"matchLabels":{"app.kubernetes.io/name":"traefik"}}} -> UDP/9103
del(.ingress[2].from)~extra:   anyone -> UDP/9103
.podSelector = {}~extra:   NetworkPolicy edge-ingress {} ["Ingress"]
.policyTypes = ["Ingress", "Egress"]~extra:   NetworkPolicy edge-ingress {"matchLabels":{"app.kubernetes.io/name":"traefik"}} ["Ingress","Egress"]
CASES
refuses $callers "$rules" 'select(.metadata.name != "edge-ingress")' prod-apps
refuses $callers "$rules" '(select(.kind == "CiliumNetworkPolicy" and .metadata.name == "cert-manager-egress") | .metadata.namespace) = "traefik"' prod-apps
edge_ports='(select(.kind == "ArgoChartValues" and .metadata.name == "traefik") | .spec.values.ports)'
refuses $callers "missing: anyone -> TCP/8444" "$edge_ports.websecure.port = 8444" argo-sources
refuses $callers '"traefik"}}} -> TCP/9104' \
  '(select(.kind == "ArgoChartValues" and .metadata.name == "traefik") | .spec.values.extraObjects) += [{"kind": "Service", "spec": {"ports": [{"port": 9104}]}}]' argo-sources
refuses $callers "neither the load balancer nor Prometheus connects to: postgres on 5432" "$edge_ports.postgres.port = 5432" argo-sources
refuses $callers "}} -> TCP/9103" \
  '(select(.kind == "ArgoChartValues" and .metadata.name == "prometheus") | .spec.values.serverFiles."prometheus.yml".scrape_configs[] | select(.job_name == "traefik-request-hold") | .relabel_configs[] | select(.target_label == "__address__") | .replacement) = "${1}:9103"' argo-sources
images=sandbox-images-admission-knows-every-image
images_binding='select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "bex-sandbox-images")'
# sandbox_images NAME EDIT: the yq edit that changes the sandbox images policy's variable NAME so.
sandbox_images() {
  printf '(select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-sandbox-images") | .spec.variables[] | select(.name == "%s") | .expression) |= %s' "$@"
}
refuses $images "must bind bex-sandbox-images with Warn,Audit, not ''" "del($images_binding)" prod-apps
refuses $images "must bind bex-sandbox-images with Warn,Audit, not 'bex-sandbox-images Deny,Audit'" \
  "($images_binding | .spec.validationActions) = [\"Deny\", \"Audit\"]" prod-apps
refuses $images "the base image is 'ghcr.io/bex-co/bex-operator:sandbox-base-" "$(sandbox_images platformImages 'sub("bex-operator"; "bex-other")')" prod-apps
refuses $images "the execd image is 'ghcr.io/bex-co/bex-operator:sandbox-execd-" "$(sandbox_images platformImages 'sub("bex-operator"; "bex-other")')" prod-apps
refuses $images "the base image is 'ghcr.io/bex-co/bex-sandbox@sha256:x'" \
  "($api | .spec.template.spec.containers[] | select(.name == \"api\") | .env) += [{\"name\": \"BEX_SANDBOX_IMAGE\", \"value\": \"ghcr.io/bex-co/bex-sandbox@sha256:x\"}]"
refuses $images "the agent image is 'ghcr.io/bex-co/agent@sha256:x'" \
  '(select(.kind == "Application" and .metadata.name == "bex-operator") | .spec.source.kustomize.images[] | select(test("^agent-image="))) = "agent-image=ghcr.io/bex-co/agent@sha256:x"' prod-apps
refuses $images "an imported image is 'registry.example/snapshots/tea-x-sandbox/images/" \
  "($api | .spec.template.spec.containers[] | select(.name == \"api\") | .env[] | select(.name == \"BEX_SANDBOX_SNAPSHOT_REGISTRY_URL\") | .value) = \"http://registry.example\""
refuses $images "a suspended disk is 'zot.bex-registry.svc:5000/snapshots/tea-x-sandbox/" "$(sandbox_images workspaceImages 'sub("zot"; "registry")')" prod-apps
refuses $images "a suspended disk is 'zot.bex-registry.svc:5000/snapshots/tea-x-sandbox/" "$(sandbox_images workspaceImages '"request.namespace"')" prod-apps
snapshots=sandbox-snapshot-jobs-admission-knows-its-nodes
snapshot_jobs='select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-sandbox-snapshot-jobs")'
refuses $snapshots "the controller runs as system:serviceaccount:opensandbox-system:opensandbox-controller-manager" \
  "($snapshot_jobs | .spec.matchConditions[0].expression) |= sub(\"-manager\"; \"\")" prod-apps
refuses $snapshots "the controller saves to 'zot.bex-registry.svc:5000/snapshots', which is not the registry the policy lets a Job save to" \
  "($snapshot_jobs | .spec.validations[2].expression) |= sub(\"zot\"; \"registry\")" prod-apps
refuses $snapshots "MachineDeployment bex-sandbox (nodes like bex-sandbox-abcde-fghij): sandbox pool yes, but a sandbox node to the policy no" \
  "($snapshot_jobs | .spec.validations[0].expression) |= sub(\"bex-sandbox\"; \"bex-other\")" prod-apps
refuses $snapshots "MachineDeployment bex-tenant-0 (nodes like bex-tenant-0-abcde-fghij): sandbox pool no, but a sandbox node to the policy yes" \
  "($snapshot_jobs | .spec.validations[0].expression) |= sub(\"bex-sandbox\"; \"bex\")" prod-apps
refuses $snapshots "must bind bex-sandbox-snapshot-jobs with Deny,Audit, not 'bex-sandbox-snapshot-jobs Audit'" \
  '(select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "bex-sandbox-snapshot-jobs") | .spec.validationActions) = ["Audit"]' prod-apps
refuses $snapshots "the policy has no rule on the node's name" "del($snapshot_jobs | .spec.validations[0])" prod-apps
node_pools=node-pool-labels-know-every-pool
node_labels_binding='select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "bex-kubelet-pool-labels")'
# node_labels NAME EDIT: the yq edit that changes the kubelets' policy's variable NAME so.
node_labels() {
  printf '(select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-kubelet-pool-labels") | .spec.variables[] | select(.name == "%s") | .expression) |= %s' "$@"
}
refuses $node_pools "must bind bex-kubelet-pool-labels with Warn,Audit, not ''" "del($node_labels_binding)" prod-apps
refuses $node_pools "must bind bex-kubelet-pool-labels with Warn,Audit, not 'bex-kubelet-pool-labels Deny,Audit'" \
  "($node_labels_binding | .spec.validationActions) = [\"Deny\", \"Audit\"]" prod-apps
refuses $node_pools "MachineDeployment bex-platform (nodes like bex-platform-abcde-fghij) registers bex.co/pool=platform" \
  "$(node_labels poolLabels 'sub("bex-platform-"; "bex-system-")')" prod-apps
refuses $node_pools "MachineDeployment bex-sandbox (nodes like bex-sandbox-abcde-fghij) registers bex.co/sandbox=true" \
  "$(node_labels poolLabels "sub(\", 'bex.co/sandbox': 'true'\"; \"\")")" prod-apps
refuses $node_pools "MachineDeployment bex-tenant-xl (nodes like bex-tenant-xl-abcde-fghij) registers bex.co/serving-pool=xl" \
  "$(node_labels poolLabels 'sub("bex-tenant-xl-"; "bex-xl-")')" prod-apps
refuses $node_pools "cannot read the policy's poolLabels" "$(node_labels poolLabels 'sub("startsWith"; "contains")')" prod-apps
refuses $node_pools "cannot read the policy's poolLabels" "$(node_labels placement '"variables.labels"')" prod-apps
unguarded="production places pods by node labels that bex-kubelet-pool-labels does not guard"
refuses $node_pools "$unguarded" "$(node_labels placement 'sub("cluster"; "other")')" prod-apps
refuses $node_pools "$unguarded" "($api | .spec.template.spec.nodeSelector) += {\"example.com/pool\": \"x\"}"
refuses $node_pools "$unguarded" \
  "($api | .spec.template.spec.affinity.nodeAffinity.preferredDuringSchedulingIgnoredDuringExecution) = [{\"weight\": 1, \"preference\": {\"matchExpressions\": [{\"key\": \"example.com/pool\", \"operator\": \"Exists\"}]}}]"
# The pools are the tree's, so these cases change a copy of it.
mkdir -p "$tmp/tree/scripts/gitops-checks" "$tmp/tree/infra/clusterapi/overlays"
cp -R scripts/lib "$tmp/tree/scripts/"
cp "scripts/gitops-checks/$node_pools.sh" "$tmp/tree/scripts/gitops-checks/"
while IFS='~' read -r message edit; do
  rm -rf "$tmp/tree/infra/clusterapi/overlays/hetzner-caph"
  cp -R infra/clusterapi/overlays/hetzner-caph "$tmp/tree/infra/clusterapi/overlays/"
  yq -i "$edit" "$tmp/tree/infra/clusterapi/overlays/hetzner-caph/cluster.yaml"
  if GITOPS_RENDERS="$tmp/good" bash "$tmp/tree/scripts/gitops-checks/$node_pools.sh" >"$tmp/out" 2>&1; then fail "$node_pools passes pools with: $edit"; fi
  grep -qF -- "$message" "$tmp/out" || fail "$node_pools did not say '$message': $(cat "$tmp/out")"
done <<'CASES'
MachineDeployment bex-gpu (nodes like bex-gpu-abcde-fghij) registers bex.co/pool=platform~(select(.kind == "MachineDeployment" and .metadata.name == "bex-platform") | .metadata.name) = "bex-gpu"
MachineDeployment bex-platform (nodes like bex-platform-abcde-fghij) registers bex.co/disk=ssd~(select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-platform") | .spec.template.spec.joinConfiguration.nodeRegistration.kubeletExtraArgs.node-labels) += ",bex.co/disk=ssd"
KubeadmControlPlane bex-control-plane registers bex.co/pool=platform~(select(.kind == "KubeadmControlPlane") | .spec.kubeadmConfigSpec.joinConfiguration.nodeRegistration.kubeletExtraArgs.node-labels) = "bex.co/pool=platform"
CASES
push=snapshot-push-secret-belongs-to-the-operator
push_binding='select(.kind == "RoleBinding" and .metadata.name == "bex-operator-snapshot-push")'
refuses $push "< ClusterRole/bex-operator-snapshot-pull -> ServiceAccount bex-system/bex-controller-manager" "del($push_binding)" argo-sources
refuses $push "are not the operator's on Secrets and the controller's on Jobs" \
  "($push_binding | .subjects) += [{\"kind\": \"ServiceAccount\", \"name\": \"opensandbox-controller-manager\", \"namespace\": \"opensandbox-system\"}]" argo-sources
refuses $push "covers 'events,jobs,jobs/status,pods,secrets'" \
  '(select(.kind == "Role" and .metadata.name == "opensandbox-snapshot-jobs") | .rules) += [{"apiGroups": [""], "resources": ["secrets"], "verbs": ["get"]}]' argo-sources
refuses $push "does not run with --snapshot-push-secret=bex-snapshot-push" \
  '(select(.kind == "Deployment" and .metadata.name == "opensandbox-controller-manager") | .spec.template.spec.containers[].args[] | select(. == "--snapshot-push-secret=bex-snapshot-push")) = "--snapshot-push-secret=other"' argo-sources
argocd=argocd-install-needs-no-patch
controller='select(.kind == "StatefulSet" and .metadata.name == "argocd-application-controller")'
refuses $argocd "StatefulSet/argocd-application-controller renders without the platform pool's" \
  "del($controller | .spec.template.spec.nodeSelector.\"bex.co/pool\")" argocd-install
refuses $argocd "StatefulSet/argocd-application-controller renders without the platform pool's" \
  "del($controller | .spec.template.spec.tolerations)" argocd-install
# A kind the kustomization does not target yet, as a new Argo CD could add.
refuses $argocd "DaemonSet/argocd-server renders without the platform pool's" \
  '(select(.kind == "Deployment" and .metadata.name == "argocd-server") | .kind) = "DaemonSet" | del(select(.kind == "DaemonSet") | .spec.template.spec.nodeSelector)' argocd-install
refuses $argocd "renders no workload" 'select(.kind != "Deployment" and .kind != "StatefulSet")' argocd-install
rights=kpack-controller-holds-only-build-rights
refuses $rights "> cluster-wide /secrets: get" "$(grant kpack-controller-admin "" secrets get)" argo-sources
refuses $rights "> cluster-wide /pods: create,get,list,watch" "$(grant kpack-controller-admin "" pods create)" argo-sources
refuses $rights "> cluster-wide /persistentvolumeclaims: delete,get,list,watch" \
  "$(grant kpack-controller-admin "" persistentvolumeclaims delete)" argo-sources
refuses $rights "> cluster-wide */*: *" "$(grant kpack-controller-admin "*" "*" "*")" argo-sources
refuses $rights "> bex-system /secrets: get" \
  'del(select(.kind == "Role" and .metadata.name == "kpack-controller-builder-credential") | .rules[0].resourceNames)' argo-sources
refuses $rights "< bex-build-kpack /pods/log: get" \
  'del(select(.kind == "Role" and .metadata.name == "kpack-controller-builds") | .rules[1].resources[0])' argo-sources
# Its builds' Role put in bex-build, where it holds nothing.
for right in "/pods/log: get" "/pods: create,patch" "/secrets: get"; do
  refuses $rights "> bex-build $right" \
    '(select((.kind == "Role" or .kind == "RoleBinding") and .metadata.name == "kpack-controller-builds") | .metadata.namespace) = "bex-build"' argo-sources
done
# Through the upstream ClusterRole that aggregates others by label, and through a group.
refuses $rights "> cluster-wide /secrets: get" \
  "$(grant bex-operator-day-to-day "" secrets get) | (select(.kind == \"ClusterRole\" and .metadata.name == \"bex-operator-day-to-day\") | .metadata.labels) = {\"servicebinding.io/controller\": \"true\"}" prod-apps
refuses $rights "no render holds ClusterRole cluster-admin" \
  '(select(.kind == "ClusterRoleBinding" and .metadata.name == "bex-operator-day-to-day")) |= (.subjects = [{"kind": "Group", "name": "system:serviceaccounts"}] | .roleRef.name = "cluster-admin")' prod-apps
refuses $rights "must bind bex-kpack-build-pods with Deny,Audit, not 'bex-kpack-build-pods Audit'" \
  '(select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "bex-kpack-build-pods") | .spec.validationActions) = ["Audit"]' prod-apps
refuses $rights "must bind bex-kpack-build-pods with Deny,Audit, not ''" \
  'del(select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "bex-kpack-build-pods"))' prod-apps
accounts=platform-accounts-hold-only-reviewed-rights
refuses $accounts "extra:   cluster-wide /*: get" "$(grant opensandbox-manager-role "" "*" get)" argo-sources
refuses $accounts "extra:   cluster-wide /secrets: get" "$(grant opensandbox-server "" secrets get)" argo-sources
refuses $accounts "extra:   cluster-wide /pods: list" "$(grant opensandbox-server "" pods list)" argo-sources
refuses $accounts "extra:   cluster-wide /configmaps: get" "$(grant opensandbox-manager-role "" configmaps get)" argo-sources
# A rule that holds Secrets beside another resource, and the reads Barman needs taken away.
refuses $accounts "extra:   cluster-wide /secrets: create,delete,get,list,watch" \
  '(select(.kind == "ClusterRole" and .metadata.name == "plugin-barman-cloud") | .rules) += [{"apiGroups": [""], "resources": ["configmaps", "secrets"], "verbs": ["create", "delete"]}]' argo-sources
refuses $accounts "missing: cluster-wide /secrets: get,list,watch" \
  'del(select(.kind == "ClusterRole" and .metadata.name == "plugin-barman-cloud") | .rules[0])' argo-sources
refuses $accounts "extra:   cluster-wide /nodes/proxy: get" "$(grant bex-apiserver-handoff "" nodes/proxy get)"
# bind_tenant_role KIND NAME ROLE: the yq edit that points the binding at a workspace ClusterRole.
bind_tenant_role() {
  printf '(select(.kind == "%s" and .metadata.name == "%s") | .roleRef) = {"apiGroup": "rbac.authorization.k8s.io", "kind": "ClusterRole", "name": "%s"}' "$@"
}
refuses $accounts "ClusterRoleBinding bex-log-forwarder-read in every namespace binds bex-tenant-sandbox-controller" \
  "$(bind_tenant_role ClusterRoleBinding bex-log-forwarder-read bex-tenant-sandbox-controller)" prod-apps
refuses $accounts "ClusterRoleBinding bex-api-rolebinding in every namespace binds bex-tenant-api" \
  "$(bind_tenant_role ClusterRoleBinding bex-api-rolebinding bex-tenant-api)"
refuses $accounts "ClusterRoleBinding bex-manager-rolebinding in every namespace binds bex-tenant-operator" \
  "$(bind_tenant_role ClusterRoleBinding bex-manager-rolebinding bex-tenant-operator)"
refuses $accounts "in opensandbox-system binds bex-tenant-sandbox-server" \
  "$(bind_tenant_role RoleBinding opensandbox-leader-election-role bex-tenant-sandbox-server)" argo-sources
# The same rights as a registry chart's render gives them: each of the listed
# ones to an account the list lacks, by name, by wildcard, by a role no render
# holds and through a group, and an account that stops holding its own.
while IFS='~' read -r group resource verb right; do
  refuses $accounts "extra:   monitoring/grafana $right" "$(grant grafana-clusterrole "$group" "$resource" "$verb")" registry-charts
done <<'CASES'
~secrets~list~reads Secrets cluster-wide
*~*~get~reads Secrets cluster-wide
~nodes/proxy~get~reaches nodes/proxy cluster-wide
~*/proxy~get~reaches nodes/proxy cluster-wide
~pods/exec~create~opens pods/exec cluster-wide
~nodes~patch~writes Nodes
~nodes/status~update~writes Nodes
CASES
refuses $accounts "extra:   cert-manager/cert-manager-webhook opens pods/exec in cert-manager" \
  '(select(.kind == "Role" and .metadata.name == "cert-manager-webhook:dynamic-serving") | .rules) += [{"apiGroups": [""], "resources": ["pods/exec"], "verbs": ["create"]}]' registry-charts
refuses $accounts "extra:   monitoring/grafana is bound to ClusterRole cluster-admin" \
  '(select(.kind == "ClusterRoleBinding" and .metadata.name == "grafana-clusterrolebinding") | .roleRef.name) = "cluster-admin"' registry-charts
refuses $accounts "extra:   Group system:authenticated reads Secrets cluster-wide" \
  '(select(.kind == "ClusterRoleBinding" and .metadata.name == "traefik-traefik") | .subjects) += [{"kind": "Group", "name": "system:authenticated"}]' registry-charts
refuses $accounts "missing: traefik/traefik reads Secrets cluster-wide" \
  'del(select(.kind == "ClusterRoleBinding" and .metadata.name == "traefik-traefik"))' registry-charts
# A listed account on every node, or wherever a Pod without a nodeSelector lands.
refuses $accounts "DaemonSet monitoring/log-shipper may run on a tenant, build or sandbox node, so its account must hold none of these rights, but monitoring/prometheus-server reaches nodes/proxy" \
  '(select(.kind == "DaemonSet" and .metadata.name == "log-shipper") | .spec.template.spec.serviceAccountName) = "prometheus-server"' registry-charts
refuses $accounts "Deployment traefik/traefik may run on a tenant, build or sandbox node" \
  'del(select(.kind == "Deployment" and .metadata.name == "traefik") | .spec.template.spec.nodeSelector)' registry-charts
refuses $accounts "extra:   cluster-wide /configmaps: list" "$(grant bex-log-shipper "" configmaps list)" prod-apps
# Another binding gives the same account more, by its name or through a group it is in.
for subject in '{"kind": "ServiceAccount", "name": "log-shipper", "namespace": "monitoring"}' \
  '{"kind": "Group", "name": "system:serviceaccounts:monitoring"}'; do
  refuses $accounts "ServiceAccount monitoring/log-shipper must hold exactly the rights this check lists" \
    "(select(.kind == \"ClusterRoleBinding\" and .metadata.name == \"bex-log-forwarder-read\") | .subjects) += [$subject]" prod-apps
done
refuses $accounts "extra:   cluster-wide /services: list" "$(grant bex-prometheus "" services list)" prod-apps
refuses $accounts "extra:   cluster-wide /configmaps: get" "$(grant loki-clusterrole "" configmaps get)" registry-charts
# etcd's metrics answer 403 without it.
refuses $accounts "missing: cluster-wide //metrics: get" \
  'del(select(.kind == "ClusterRole" and .metadata.name == "bex-prometheus") | .rules[] | select(.nonResourceURLs))' prod-apps
# chart_values NAME EDIT MESSAGE: the check refuses the registry charts rendered
# with NAME's values changed by EDIT.
chart_values() {
  cp "$tmp/good/"*.yaml "$tmp/bad/"
  yq "(select(.kind == \"ArgoChartValues\" and .metadata.name == \"$1\") | .spec.values) |= $2" "$tmp/good/argo-sources.yaml" >"$tmp/bad/argo-sources.yaml"
  bash scripts/lib/gitops-registry-charts.sh "$tmp/bad/argo-sources.yaml" "$tmp/charts" >"$tmp/bad/registry-charts.yaml"
  if GITOPS_RENDERS="$tmp/bad" bash "scripts/gitops-checks/$accounts.sh" >"$tmp/out" 2>&1; then fail "$accounts passes $1 with: $2"; fi
  grep -qF "$3" "$tmp/out" || fail "$accounts did not say '$3': $(cat "$tmp/out")"
}
chart_values log-shipper 'del(.rbac)' "DaemonSet monitoring/log-shipper may run on a tenant, build or sandbox node, so its account must hold none of these rights, but monitoring/log-shipper reads Secrets cluster-wide"
chart_values loki 'del(.sidecar)' "extra:   monitoring/loki reads Secrets cluster-wide"
chart_values prometheus 'del(.rbac)' "extra:   cluster-wide /configmaps: get,list,watch"
chart_values sealed-secrets 'del(.rbac)' "extra:   kube-system /services/proxy[http:sealed-secrets:"
network=platform-network-policies-are-as-reviewed
# A policy (NAMESPACE/NAME where its name is not its own), the render that holds
# it, and a yq edit of its spec that widens it.
while IFS='~' read -r name render edit; do
  where=".metadata.name == \"${name#*/}\""
  [ "$name" = "${name#*/}" ] || where+=" and .metadata.namespace == \"${name%/*}\""
  refuses $network "$name must have exactly the spec this check lists" \
    "(select((.kind | test(\"NetworkPolicy\$\")) and $where) | .spec) |= ($edit)" "$render"
done <<'CASES'
bex-ssh-gateway-ingress~bex-operator-prod~.ingress[1].from += [{"namespaceSelector": {}}]
bex-ssh-gateway-ingress~bex-operator-prod~.ingress[2].ports[0].endPort = 9999
agent-credential-gateway-ingress~prod-apps~.ingressDeny[1].fromEntities = ["world"]
agent-credential-gateway-ingress~prod-apps~(.. | select(. == "NotIn")) = "In"
sandbox-credential-broker-gateway-ingress~prod-apps~.ingressDeny[4].fromEntities = ["world"]
sandbox-credential-broker-gateway-ingress~prod-apps~(.. | select(. == "NotIn")) = "In"
sfs-store-nfs-ingress~bex-operator-prod~.ingress[0].fromEntities += ["cluster"]
sfs-store-ingress~bex-operator-prod~.ingress[0].from += [{"namespaceSelector": {}}]
sandbox-exec-gateway-ingress~prod-apps~.ingressDeny[3].fromEntities = ["world"]
sandbox-exec-gateway-ingress~prod-apps~(.. | select(. == "NotIn")) = "In"
sandbox-ports-resolver-ingress~prod-apps~.ingressDeny[3].fromEntities = ["world"]
sandbox-ports-resolver-ingress~prod-apps~(.. | select(. == "NotIn")) = "In"
bex-system/deny-tenant-ingress~prod-apps~.ingress += [{"from": [{"namespaceSelector": {}}]}]
bex-listener-reader~bex-operator-prod~.ingress[0].from += [{"namespaceSelector": {}}]
bex-registry/deny-tenant-ingress~prod-apps~.ingress += [{"from": [{"namespaceSelector": {}}]}]
monitoring/deny-tenant-ingress~prod-apps~.ingress += [{"from": [{"ipBlock": {"cidr": "0.0.0.0/0"}}]}]
allow-bex-system-loki~prod-apps~.ingress[0].from[0].namespaceSelector = {}
allow-bex-system-prometheus~prod-apps~.ingress[0].from += [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "traefik"}}}]
allow-production-edge-proxies~bex-operator-prod~.ingress[0].ports += [{"port": 9090, "protocol": "TCP"}]
allow-production-edge-proxies~bex-operator-prod~.podSelector.matchExpressions[0].values -= ["kv-sni-proxy"]
allow-dex-public-edge~prod-apps~.ingress[0].ports[0].endPort = 65535
sandbox-egress-default-deny~prod-apps~.egressDeny[0].toPorts = [{"ports": [{"port": "443", "protocol": "TCP"}]}]
sandbox-egress-default-deny~prod-apps~.enableDefaultDeny.egress = false
sandbox-egress-legacy-allowlist~prod-apps~.egress[1].toEndpoints += [{}]
sandbox-egress-allow-all~prod-apps~.egress[0].toEndpoints += [{}]
sandbox-egress-allow-all~prod-apps~.egress[1].toCIDRSet[0].except -= ["10.0.0.0/8"]
sandbox-credential-broker-redirect~prod-apps~.egress[0].toPorts[0].ports[0].endPort = 65535
sandbox-credential-broker-egress~prod-apps~.egress[1].toEndpoints += [{}]
sandbox-agent-driver-ingress~prod-apps~.ingress += [{"fromEndpoints": [{}]}]
sandbox-ports-ingress~prod-apps~.ingress[0].fromEntities = ["world"]
sandbox-ports-execd-free-ingress~prod-apps~.ingress[0].fromEntities = ["world"]
sandbox-ports-edge-egress~prod-apps~.egress[0].toEndpoints = [{}]
admit-only-bex-api~argo-sources~.policyTypes = ["Egress"]
opensandbox-server-ingress~prod-apps~.ingress[0].fromEndpoints += [{}]
opensandbox-server-egress~prod-apps~.egress[1].toEndpoints += [{}]
opensandbox-controller-egress~prod-apps~.egress += [{"toEntities": ["world"]}]
log-forwarder-egress~prod-apps~.egress += [{"toCIDR": ["169.254.0.0/16"]}]
log-forwarder-egress~prod-apps~.egress[6].toCIDRSet += [{"cidr": "10.0.0.0/8"}]
image-pull-proxy-ingress~prod-apps~.ingress[0].fromEntities += ["cluster"]
image-pull-proxy-egress~prod-apps~.egress += [{"toEntities": ["cluster"]}]
default/deny-tenant-node-and-metadata-egress~prod-apps~.egressDeny[0].toEntities = ["host"]
deny-metadata-egress-all-pods~prod-apps~.endpointSelector.matchLabels.other = "label"
deny-free-plan-smtp-egress~prod-apps~.endpointSelector.matchLabels.other = "label"
allow-cnpg-apiserver-egress~prod-apps~.ingress = [{"fromEntities": ["world"]}]
allow-cnpg-apiserver-egress~prod-apps~.enableDefaultDeny.egress = true
static-server-egress~prod-apps~.egress += [{"toPorts": [{"ports": [{"port": "1", "endPort": 65535, "protocol": "TCP"}]}]}]
node-fence-egress~prod-apps~.egress[1].toPorts[0].ports[0].endPort = 65535
bex-build/default-deny~prod-apps~.ingress = [{}]
bex-build-kpack/default-deny~prod-apps~.ingress = [{}]
bex-build-kpack/allow-required-egress~prod-apps~.egress[1].ports = []
deny-build-node-and-metadata-egress~prod-apps~.egressDeny[0].toPorts = [{"ports": [{"port": "443", "protocol": "TCP"}]}]
allow-required-egress~prod-apps~.egress[2].to += [{"ipBlock": {"cidr": "0.0.0.0/0"}}]
allow-cnpg-bex-db-management~prod-apps~.ingress[0].from += [{"namespaceSelector": {}}]
default-deny-auth-ingress~prod-apps~.ingress[0].from += [{"namespaceSelector": {}}]
allow-bex-auth-clients~prod-apps~del(.ingress[3].ports)
allow-auth-public-edge~prod-apps~.ingress[0].ports += [{"port": 4434, "protocol": "TCP"}]
allow-acme-solver-auth~prod-apps~.podSelector = {}
allow-acme-solver-monitoring~prod-apps~del(.ingress[0].ports)
allow-cnpg-auth-db-management~prod-apps~.ingress[0].ports[0].endPort = 65535
allow-monitoring-auth-db-metrics~prod-apps~.ingress[0].ports += [{"port": 5432, "protocol": "TCP"}]
allow-apiserver-to-operator-webhooks~prod-apps~del(.ingress[0].ports)
allow-dashboard-ssr-to-bex-api~prod-apps~.ingress[0].from[0].namespaceSelector = {}
allow-dashboard-consent-to-cp-api~prod-apps~.ingress[0].from[0].namespaceSelector = {}
allow-kratos-settings-guard-to-cp-api~prod-apps~del(.ingress[0].from[0].podSelector)
allow-opensandbox-to-cp-api~prod-apps~del(.ingress[0].from[0].podSelector)
allow-ssh-gateway-to-cp-api~prod-apps~.ingress[0].from[0].namespaceSelector = {}
allow-obs-public-edge~prod-apps~.podSelector = {}
allow-node-image-pulls~prod-apps~.ingress[0].fromEntities += ["cluster"]
cx-return-egress~argo-sources~.egress += [{"toEntities": ["world"]}]
CASES
refuses $network "NetworkPolicy bex-build/allow-required-egress must have exactly the spec" 'select(.metadata.name != "allow-required-egress")' prod-apps
# A policy the check does not list, one it does that is gone, and a second rule
# set on a policy it compares and on one it leaves to another check.
new_policy='{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": {"name": "new", "namespace": "auth"}, "spec": {"podSelector": {}}}'
refuses $network "extra:   NetworkPolicy auth/new" "(select(.kind == \"Namespace\" and .metadata.name == \"monitoring\")) = $new_policy" prod-apps
refuses $network "extra:   NetworkPolicy auth/new" "(select(.kind == \"ServiceAccount\" and .metadata.name == \"cx-return\")) = $new_policy" argo-sources
refuses $network "extra:   CiliumClusterwideNetworkPolicy -/new" "(select(.metadata.name == \"bex-db-ingress\") | .metadata.name) = \"new\"" prod-apps
refuses $network "missing: NetworkPolicy traefik/edge-ingress" 'select(.metadata.name != "edge-ingress")' prod-apps
for name in log-forwarder-egress bex-db-ingress; do
  refuses $network "with no specs beside it" \
    "(select(.metadata.name == \"$name\") | .specs) = [{\"endpointSelector\": {}, \"egress\": [{\"toEntities\": [\"world\"]}]}]" prod-apps
done
databases=gitops-cnpg-cluster-has-unique-barman-cloud
# kratos_db EDIT: the yq edit that changes the Cluster so.
kratos_db() {
  printf '(select(.kind == "Cluster" and .metadata.name == "kratos-db")) |= (%s)' "$1"
}
refuses $databases "auth/kratos-db needs exactly one enabled Barman Cloud plugin block; found 0" \
  "$(kratos_db 'del(.spec.plugins) | .kind line_comment = "a comment"')" argo-sources
refuses $databases "auth/kratos-db needs exactly one enabled Barman Cloud plugin block; found 0" \
  "$(kratos_db '.spec.plugins[0].enabled = false')" argo-sources
refuses $databases "auth/kratos-db must set isWALArchiver: true" "$(kratos_db '.spec.plugins[0].isWALArchiver = false')" argo-sources
refuses $databases "share serverName" \
  '(select(.kind == "Cluster" and .metadata.namespace == "auth") | .spec.plugins[0].parameters.serverName) = "one"' argo-sources
refuses $databases "auth/kratos-db names ObjectStore auth/absent, which no render holds" \
  "$(kratos_db '.spec.plugins[0].parameters.barmanObjectName = "absent"')" argo-sources
refuses $databases "auth/kratos-db needs a serverName" "$(kratos_db 'del(.spec.plugins[0].parameters.serverName)')" argo-sources
refuses $databases "the renders hold no Cluster" 'select(.kind != "Cluster")' argo-sources
seccomp=render-v1-seccomp-profile-keeps-exact-delta
# A yq edit of the profile's rules, and what the check then says.
while IFS='~' read -r edit message; do
  refuses $seccomp "$message" \
    "(select(.kind == \"ConfigMap\" and .data[\"bex-render-v1.json\"] != null) | .data[\"bex-render-v1.json\"]) |= (from_json | .syscalls |= ($edit) | to_json)" prod-apps
done <<'CASES'
. + [{"names": ["bpf"], "action": "SCMP_ACT_ALLOW"}]~must stay blocked: ['bpf']
. + [{"names": ["bpf"], "action": "SCMP_ACT_ALLOW", "args": [{"index": 0, "value": 0, "op": "SCMP_CMP_GE"}]}]~must stay blocked: ['bpf']
. + [{"names": ["bpf"], "action": "SCMP_ACT_LOG"}]~must stay blocked: ['bpf']
. + [{"names": ["clone3"], "action": "SCMP_ACT_ALLOW"}]~clone3 must stay ENOSYS, in one rule
. + [{"names": ["socket"], "action": "SCMP_ACT_ALLOW"}]~must be allowed for the reviewed arguments only: ['socket']
. + [{"names": ["personality"], "action": "SCMP_ACT_LOG"}]~must be allowed for the reviewed arguments only: ['personality']
map(select(.names[0] != "socket")) + [{"names": ["socket"], "action": "SCMP_ACT_ALLOW"}]~argument rules differ from the reviewed ones: lost ['{"action": "SCMP_ACT_ALLOW", "args": [{"index": 0, "op": "SCMP_CMP_EQ", "value": 39}]
. + [{"names": ["socket"], "action": "SCMP_ACT_ALLOW", "args": [{"index": 0, "value": 50, "op": "SCMP_CMP_LT"}]}]~argument rules differ from the reviewed ones: lost [], new
map(.names -= ["io_uring_setup"])~must allow: ['io_uring_setup']
CASES
refuses $seccomp "drifted from its reviewed delta" 'del(.data."bex-render-v1.json")' prod-apps
tenant_pods=tenant-pods-stay-on-tenant-pools
for binding in "bex-tenant-pods Audit" "bex-tenant-pods-shared Deny,Audit" "bex-build-pods Deny,Audit"; do
  tenant_binding="select(.kind == \"ValidatingAdmissionPolicyBinding\" and .metadata.name == \"${binding% *}\")"
  refuses $tenant_pods "< $binding" "del($tenant_binding)" prod-apps
  refuses $tenant_pods "> $binding null" "del($tenant_binding | .spec.matchResources.namespaceSelector)" prod-apps
done
for binding in bex-tenant-pods-shared bex-build-pods; do
  refuses $tenant_pods "> $binding Audit" \
    "(select(.kind == \"ValidatingAdmissionPolicyBinding\" and .metadata.name == \"$binding\") | .spec.validationActions) = [\"Audit\"]" prod-apps
done
platform_hosts=operator-serves-no-platform-host
for policy_name in bex-operator-platform-hosts bex-operator-service-exposure; do
  platform_binding="select(.kind == \"ValidatingAdmissionPolicyBinding\" and .metadata.name == \"$policy_name\")"
  refuses $platform_hosts "missing: $policy_name Deny,Audit" "del($platform_binding)" prod-apps
  refuses $platform_hosts "extra:   $policy_name Audit" "($platform_binding | .spec.validationActions) = [\"Audit\"]" prod-apps
done
platform_host='(select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-operator-platform-hosts") | .spec.variables[] | select(.name == "platformHost").expression)'
refuses $platform_hosts 'objects.onbex.co' "$platform_host |= sub(\"objects\|\", \"\")" prod-apps
refuses $platform_hosts '^pub-[0-9a-v]{20}\.onbex\.co$' "$platform_host |= sub(\"pub-\", \"pab-\")" prod-apps
refuses $platform_hosts 'status.onbex.co' \
  '(select(.kind == "Ingress" and .metadata.name == "bex-platform-host-fallback") | .spec.rules[0].host) = "status.onbex.co"'
refuses $platform_hosts 'has no servedHost' "${platform_host/platformHost/servedHost} = \"\"" prod-apps
refuses $platform_hosts '*.kv.bex.co' "${platform_host/platformHost/servedHost} |= sub(\"kv\|\", \"\")" prod-apps
refusals=admission-refusals-count-every-policy
refuses $refusals "missing: bex-new-policy" \
  '(select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-tenant-pods") | .metadata.name) = "bex-new-policy"' prod-apps
refuses $refusals "extra:   bex-tenant-pods" \
  'del(select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-tenant-pods"))' prod-apps
external_ips=no-service-takes-external-ips
external_ips_binding='select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "bex-service-external-ips")'
external_ips_policy='select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-service-external-ips")'
refuses $external_ips "missing: binding bex-service-external-ips Deny,Audit in every namespace" "del($external_ips_binding)" prod-apps
refuses $external_ips "extra:   binding bex-service-external-ips Audit in every namespace" \
  "($external_ips_binding | .spec.validationActions) = [\"Audit\"]" prod-apps
refuses $external_ips "extra:   binding bex-service-external-ips Deny,Audit in some namespaces" \
  "($external_ips_binding | .spec.matchResources.namespaceSelector.matchLabels) = {\"app.bex.co/regime\": \"hosting\"}" prod-apps
refuses $external_ips "extra:   policy bex-service-external-ips Fail services CREATE for every writer" \
  "($external_ips_policy | .spec.matchConstraints.resourceRules[0].operations) = [\"CREATE\"]" prod-apps
refuses $external_ips "extra:   policy bex-service-external-ips Fail services CREATE,UPDATE for some writers" \
  "($external_ips_policy | .spec.matchConditions) = [{\"name\": \"operator\", \"expression\": \"request.userInfo.username == 'system:serviceaccount:bex-system:bex-controller-manager'\"}]" prod-apps
refuses $platform_hosts 'leaves to the ops workspace; add them to its servedHost' \
  '(select(.kind == "Ingress" and .metadata.name == "bex-api") | .spec.rules[0].host) = "status.bex.co"'
backup_key=platform-backups-share-operator-age-key
for ns in kube-system secrets monitoring; do
  key_map="select(.kind == \"ConfigMap\" and .metadata.name == \"bex-backup-age\" and .metadata.namespace == \"$ns\")"
  refuses $backup_key "< $ns age1" "del($key_map)" prod-apps
  refuses $backup_key "> $ns age1other" "($key_map | .data.AGE_PUBLIC_KEY) = \"age1other\"" prod-apps
done
operator_key='(select(.kind == "Deployment") | .spec.template.spec.containers[].env[] | select(.name == "BEX_BACKUP_AGE_PUBLIC_KEY") | .value)'
refuses $backup_key "> secrets age1" "$operator_key |= sub(\"q\", \"p\")"
refuses $backup_key "BEX_BACKUP_AGE_PUBLIC_KEY is '', not one age public key" "$operator_key = \"\""
refuses $backup_key "< secrets/openbao-backup" \
  'del(select(.kind == "CronJob" and .metadata.name == "openbao-backup") | .spec.jobTemplate.spec.template.spec.initContainers[].envFrom)' argo-sources
# stage JOB STEP: the yq path of a backup CronJob's step.
stage() {
  printf '(select(.kind == "CronJob" and .metadata.name == "%s") | .spec.jobTemplate.spec.template.spec | (.initContainers[], .containers[]) | select(.name == "%s"))' "$@"
}
for job in etcd openbao prometheus; do
  refuses $backup_key "/$job-backup's encrypt step must refuse to run without AGE_PUBLIC_KEY, and it does not set AGE_REQUIRED once" \
    "del($(stage "$job-backup" encrypt).env[] | select(.name == \"AGE_REQUIRED\"))" argo-sources
done
refuses $backup_key "monitoring/loki-backup's encrypt step must refuse to run without AGE_PUBLIC_KEY, and it does not begin with an opening" \
  "$(stage loki-backup encrypt).args[0] |= sub(\"AGE_PUBLIC_KEY:.\"; \"AGE_PUBLIC_KEY:-\")" argo-sources
refuses $backup_key "etcd-backup runs its steps in the order 'encrypt snapshot compress'" \
  '(select(.kind == "CronJob" and .metadata.name == "etcd-backup") | .spec.jobTemplate.spec.template.spec.initContainers) |= [.[2], .[0], .[1]]' argo-sources
refuses $backup_key "secrets/openbao-backup's encrypt step must refuse to run without AGE_PUBLIC_KEY, and it is not one script run by /bin/sh -ceu" \
  "$(stage openbao-backup encrypt).command = [\"/bin/sh\", \"-cu\"]" argo-sources
refuses $backup_key "secrets/openbao-backup's encrypt step must refuse to run without AGE_PUBLIC_KEY, and it sets AGE_PUBLIC_KEY itself" \
  "$(stage openbao-backup encrypt).env += [{\"name\": \"AGE_PUBLIC_KEY\", \"value\": \"age1other\"}]" argo-sources
# What a manifest holds is compared and never run: each of these would leave $ran.
ran="$tmp/ran"
for job in openbao loki; do
  refuses $backup_key "/$job-backup's encrypt step must refuse to run without AGE_PUBLIC_KEY, and it does not begin with an opening" \
    "$(stage "$job-backup" encrypt).args[0] |= \"touch $ran\n\" + ." argo-sources
  [ ! -e "$ran" ] || fail "$backup_key ran a line of $job-backup's encrypt step"
done
# takes_words RENDER EDIT MESSAGE SCRIPT [ARG]: SCRIPT, which reads RENDER,
# refuses it changed by EDIT, says MESSAGE and runs nothing named there.
takes_words() {
  local render="$1" edit="$2" message="$3" script="$4"
  edit_render "$render" "$edit"
  if bash "$script" "$tmp/bad/$render.yaml" "${@:5}" </dev/null >"$tmp/out" 2>&1; then fail "$script renders with: $edit"; fi
  grep -qF "$message" "$tmp/out" || fail "$script did not say '$message': $(cat "$tmp/out")"
  [ ! -e "$ran" ] || fail "$script ran a command with: $edit"
}
printf '#!/bin/sh\ntouch "%s"\nexec cat\n' "$ran" >"$tmp/renderer"
chmod +x "$tmp/renderer"
list="[\"x\", \"touch\", \"$ran\"]" option="\"--post-renderer=$tmp/renderer\"" line="\"x\ntouch $ran\""
application='(select(.kind == "Application" and .metadata.name == "opensandbox-controller") | .spec)'
document='(select(.kind == "ArgoChartValues" and .metadata.name == "zot"))'
for value in "$list" "$option" "$line"; do
  while read -r field name; do
    takes_words prod-apps "$application$field = $value" "FAIL: the $name of Application opensandbox-controller is " scripts/lib/gitops-argo-sources.sh
  done <<'EOF'
.destination.namespace namespace
.source.repoURL repoURL
.source.path path
.source.helm.releaseName releaseName
EOF
  while read -r field name; do
    takes_words argo-sources "$document$field = $value" "FAIL: the $name of ArgoChartValues zot is " scripts/lib/gitops-registry-charts.sh "$tmp/charts"
  done <<'EOF'
.metadata.namespace namespace
.spec.chart chart
.spec.release release
EOF
done
stages=platform-backup-stages-hold-only-what-they-use
backup_pod='(select(.kind == "CronJob" and .metadata.name == "openbao-backup") | .spec.jobTemplate.spec.template.spec)'
refuses $stages "> secrets/openbao-backup compress runs as uid 0" "$(stage openbao-backup compress).securityContext.runAsUser = 0" argo-sources
refuses $stages "> secrets/openbao-backup upload runs as uid 0" "del($backup_pod.securityContext.runAsUser)" argo-sources
refuses $stages "> monitoring/prometheus-backup pack can write its root filesystem" \
  "del($(stage prometheus-backup pack).securityContext.readOnlyRootFilesystem)" argo-sources
refuses $stages "> kube-system/etcd-backup snapshot keeps capabilities" \
  "$(stage etcd-backup snapshot).securityContext.capabilities.add = [\"DAC_READ_SEARCH\"]" argo-sources
refuses $stages "> kube-system/etcd-backup upload keeps capabilities" "del($(stage etcd-backup upload).securityContext.capabilities)" argo-sources
refuses $stages "> monitoring/loki-backup encrypt may gain privileges" \
  "$(stage loki-backup encrypt).securityContext.allowPrivilegeEscalation = true" argo-sources
refuses $stages "> secrets/openbao-backup encrypt has no seccomp profile" "del($backup_pod.securityContext.seccompProfile)" argo-sources
refuses $stages "> secrets/openbao-backup upload gets a ServiceAccount token by default" "del($backup_pod.automountServiceAccountToken)" argo-sources
refuses $stages "> secrets/openbao-backup upload mounts a ServiceAccount token" \
  "$(stage openbao-backup upload).volumeMounts += [{\"name\": \"login-token\", \"mountPath\": \"/token\"}]" argo-sources
refuses $stages "here-string, which needs a writable /tmp: prometheus-backup-scripts-" \
  '(select(.kind == "ConfigMap" and .metadata.name == "prometheus-backup-scripts-*") | .data["s3.sh"]) += "tr a b <<<a"' argo-sources
# refuses_file CHECK VARIABLE FILE MESSAGE SED_EDIT: CHECK, which reads FILE or
# the path in VARIABLE, with FILE changed by SED_EDIT.
refuses_file() {
  local check="scripts/gitops-checks/$1.sh"
  sed "$5" "$3" >"$tmp/file"
  ! cmp -s "$3" "$tmp/file" || fail "the edit for $1 changed nothing: $5"
  if env "$2=$tmp/file" GITOPS_RENDERS="$tmp/good" bash "$check" >"$tmp/out" 2>&1; then fail "$1 passes a $3 with: $5"; fi
  grep -qF "$4" "$tmp/out" || fail "$1 did not say '$4': $(cat "$tmp/out")"
}
# refuses_workflow CHECK MESSAGE SED_EDIT: CHECK with deploy.yml changed by SED_EDIT.
refuses_workflow() {
  refuses_file "$1" DEPLOY_WORKFLOW .github/workflows/deploy.yml "$2" "$3"
}
refuses_workflow $argocd "patches a workload's scheduling after the apply" \
  $'/-f "$argo_manifest"/a\\\n          kubectl -n argocd patch deployment "$d" --type strategic -p "$SCHED"'
refuses_workflow $argocd "patches a workload's scheduling after the apply" \
  $'/-f "$argo_manifest"/a\\\n          kubectl -n argocd patch statefulset argocd-application-controller --type strategic -p "$SCHED"'
refuses_workflow $argocd "no longer applies the render" 's|bash scripts/ops/argocd-manifest.sh >|curl -o |'
delegated=wildcard-domains-use-their-own-dns01-zone
delegated_solver='(select(.kind == "ClusterIssuer" and .metadata.name == "letsencrypt-dns01-delegated") | .spec.acme.solvers[0])'
for edit in \
  "del($delegated_solver.dns01.cnameStrategy)" \
  "$delegated_solver.dns01.cloudflare.apiTokenSecretRef.name = \"onbex-token\"" \
  "$delegated_solver.selector.dnsZones = [\"onbex.co\"]"; do
  refuses $delegated "ClusterIssuer letsencrypt-dns01-delegated solves with" "$edit" argo-sources
done
refuses $delegated "renders no ClusterIssuer letsencrypt-dns01-delegated" \
  'select(.metadata.name != "letsencrypt-dns01-delegated")' argo-sources
refuses $delegated "delegation zone are 'letsencrypt-prod verify.bexdns.com'" \
  '(select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") | .spec.template.spec.containers[0].env[] | select(.name == "BEX_WILDCARD_CLUSTER_ISSUER") | .value) = "letsencrypt-prod"'
refuses $delegated "delegation zone are 'letsencrypt-dns01-delegated onbex.co'" \
  "($api | .spec.template.spec.containers[0].env[] | select(.name == \"BEX_ACME_DELEGATION_ZONE\") | .value) = \"onbex.co\""
for edit in \
  '/acme-delegation-token-secret.sh --validate-only$/d' \
  's/secrets.BEX_ACME_DELEGATION_DNS_TOKEN/secrets.BEX_CLOUDFLARE_DNS_TOKEN/'; do
  refuses_workflow $delegated "must check the ACME delegation token before the write-back and install it after" "$edit"
done
wildcards=datastore-wildcards-stay-in-traefik
wildcard_issuer='(select(.kind == "Issuer" and .metadata.name == "datastore-dns01"))'
wildcard_cert='(select(.kind == "Certificate" and .metadata.name == "db-wildcard"))'
for edit in \
  "del($wildcard_issuer.spec.acme.solvers[0].dns01.cnameStrategy)" \
  "del($wildcard_issuer.spec.acme.solvers[0].selector)" \
  "$wildcard_issuer.metadata.namespace = \"default\""; do
  refuses $wildcards "Issuer traefik/datastore-dns01 is" "$edit" argo-sources
done
for edit in \
  "$wildcard_cert.metadata.namespace = \"default\"" \
  "$wildcard_cert.spec.dnsNames += [\"*.bex.co\"]" \
  "$wildcard_cert.spec.privateKey.rotationPolicy = \"Never\""; do
  refuses $wildcards "the Certificates datastore-dns01 issues are" "$edit" argo-sources
done
refuses $wildcards "copies a datastore wildcard into tenant namespaces" \
  "(select(.kind == \"Deployment\" and .metadata.name == \"bex-controller-manager\") | .spec.template.spec.containers[0].env) += [{\"name\": \"BEX_KV_WILDCARD_TLS_SECRET\", \"value\": \"traefik/kv-wildcard-tls\"}]"
challenges=acme-challenge-alert-follows-the-limit
challenge_limit='(select(.kind == "Application" and .metadata.name == "cert-manager") | .spec.source.helm.values)'
refuses $challenges "75% of the limit of 400 is 'bex:acme_challenges_in_progress > 300'" \
  "$challenge_limit |= sub(\"maxConcurrentChallenges: 200\"; \"maxConcurrentChallenges: 400\")" prod-apps
refuses $challenges "cert-manager Application sets no maxConcurrentChallenges" \
  "$challenge_limit |= sub(\"maxConcurrentChallenges: 200\"; \"\")" prod-apps
streams=log-streams-alert-follows-the-limit
loki_values='(select(.kind == "Application" and .metadata.name == "loki") | .spec.source.helm.values)'
refuses $streams "60% of the limit of 10000 is 'max(loki_ingester_memory_streams{job=\"loki\"}) > 6000'" \
  "$loki_values |= sub(\"max_global_streams_per_user: 5000\"; \"max_global_streams_per_user: 10000\")" prod-apps
refuses $streams "loki Application sets no max_global_streams_per_user" \
  "$loki_values |= sub(\"max_global_streams_per_user: 5000\"; \"\")" prod-apps
egress=cert-manager-controller-egress-is-allow-only
egress_spec='(select(.kind == "CiliumNetworkPolicy" and .metadata.name == "cert-manager-egress") | .spec)'
# A yq edit of the policy's spec, and what the check then says.
while IFS='~' read -r edit message; do
  refuses $egress "$message" "$egress_spec |= ($edit)" prod-apps
done <<'CASES'
del(.endpointSelector.matchLabels."app.kubernetes.io/component")~it covers other pods than the controller, or none
.enableDefaultDeny.egress = false~lacks 'default-denies egress'
.egressDeny = [{"toEntities": ["remote-node"]}]~holds 'egressDeny'
.ingress = [{"fromEntities": ["cluster"]}]~holds 'ingress'
del(.egress[0])~the controller resolves no name
del(.egress[1])~on TCP/443': the controller loses the API server
del(.egress[1].toPorts[0].ports[1])~the controller loses the API server, whose backend Cilium sees on 6443
del(.egress[2])~HTTP-01 checks fail once Cilium balances Services
del(.egress[3])~lacks '0.0.0.0/0': public addresses are closed
.egress[3].toPorts[0].ports |= map(select(.port != "53"))~lacks '0.0.0.0/0 on UDP/53': DNS-01 certificates stop renewing
del(.egress[3].toPorts[0].ports[3])~lacks '0.0.0.0/0 on TCP/53': DNS-01 certificates stop renewing when an answer outgrows UDP
del(.egress[3].toPorts[0].ports[0])~lacks '0.0.0.0/0 on TCP/80': HTTP-01 checks fail
.egress[3].toPorts[0].ports[1].endPort = 65535~holds '0.0.0.0/0 on TCP/443-65535'
del(.egress[3].toPorts)~holds '0.0.0.0/0 on every port'
.egress[3].toPorts += [{}]~holds '0.0.0.0/0 on every port'
.egress[3].toCIDRSet[0].except -= ["169.254.0.0/16"]~lacks '0.0.0.0/0 except 169.254.0.0/16': a range that is not public is open
.egress[3].toCIDRSet[0].except -= ["10.0.0.0/8"]~lacks '0.0.0.0/0 except 10.0.0.0/8'
.egress[3].toCIDRSet[1].except -= ["fc00::/7"]~lacks '::/0 except fc00::/7'
.egress[3].toCIDRSet += [{"cidr": "10.0.0.0/8"}]~holds '10.0.0.0/8 on TCP/80'
.egress += [{"toCIDRSet": [{"cidr": "0.0.0.0/0"}], "toPorts": [{"ports": [{"port": "80", "protocol": "TCP"}]}]}]~holds '0.0.0.0/0 on TCP/80'
.egress[3].toEntities = ["host"]~holds '{"toEntities":["host"]} on TCP/80'
.egress += [{"toCIDR": ["10.0.0.0/8"]}]~holds '{"toCIDR":["10.0.0.0/8"]} on every port'
.egress[1].toEntities += ["host"]~holds '{"toEntities":["kube-apiserver","host"]} on TCP/443'
del(.egress[2].toEndpoints[0].matchLabels."app.kubernetes.io/name")~holds '{"toEndpoints":[{"matchLabels":{"k8s:io.kubernetes.pod.namespace":"traefik"}}]} on TCP/8000'
.egress += [{}]~holds '{} on every port'
CASES
refuses $egress "renders no CiliumNetworkPolicy cert-manager/cert-manager-egress" 'select(.metadata.name != "cert-manager-egress")' prod-apps
if GITOPS_BASE=deploy/gitops/overlays/prod GITOPS_RENDERS="$tmp/good" bash "scripts/gitops-checks/$egress.sh" >"$tmp/out" 2>&1; then
  fail "$egress passes with the policy in base"
fi
grep -qF "it belongs in overlays/prod" "$tmp/out" || fail "$egress did not say where the policy belongs: $(cat "$tmp/out")"
nodes=activator-bex-api-reach-nodes-on-api-ports
node_egress='(select(.kind == "CiliumNetworkPolicy" and .metadata.name == "deny-activator-node-egress") | .spec)'
for edit in \
  'del(.enableDefaultDeny)' \
  '.enableDefaultDeny.egress = true' \
  '.egressDeny[0].toPorts[0].ports[0].endPort = 443' \
  '.egressDeny[0].toPorts[0].ports[1].endPort = 6443' \
  'del(.egressDeny[0].toPorts)' \
  'del(.egressDeny[0].toPorts[0].ports[0])' \
  '.egressDeny[0].toPorts[0].ports[2].port = "9092"' \
  '.egressDeny[0].toPorts[0].ports[2].protocol = "TCP"' \
  '.egressDeny[0].toEntities -= ["host"]' \
  '.egressDeny[0].toEntities -= ["remote-node"]' \
  '.egressDeny[0].toEntities += ["world"]' \
  '.endpointSelector.matchLabels.other = "label"' \
  '.egress = [{"toEntities": ["world"]}]' \
  'del(.egressDeny)'; do
  refuses $nodes "deny-activator-node-egress must deny" "$node_egress |= ($edit)" prod-apps
done
refuses $nodes "deny-bex-api-node-egress must deny" "${node_egress/activator/bex-api} |= (.enableDefaultDeny.egress = true)" prod-apps
for policy_name in deny-activator-node-egress deny-bex-api-node-egress; do
  refuses $nodes "no such policy" "select(.metadata.name != \"$policy_name\")" prod-apps
done
refuses $nodes "bex-api's pods must carry app.kubernetes.io/name: bex-api" \
  "($api | .spec.template.metadata.labels.\"app.kubernetes.io/name\") = \"api\""
refuses $nodes "bex-activator's pods must carry app.bex.co/component: activator" \
  '(select(.kind == "Deployment" and .metadata.name == "bex-activator") | .spec.template.metadata.labels."app.bex.co/component") = "wake"'

listens=egress-meter-listens-where-prometheus-scrapes
meter_spec="($meter | .spec.template.spec)"
meter_env="($meter_spec | .containers[0].env)"
listen_addr="(${meter_env}[] | select(.name == \"BEX_EGRESS_METRICS_ADDR\"))"
for edit in "del($listen_addr)" "($listen_addr | .value) = \":9091\"" "$meter_env |= reverse" \
  "($meter_spec | .containers[0].ports[0].containerPort) = 9092" "del($meter_spec | .hostNetwork)" "del($meter)"; do
  refuses $listens "the egress meter must listen on its node's internal address" "$edit"
done
scrape_values='(select(.kind == "Application" and .metadata.name == "prometheus") | .spec.source.helm.values)'
for edit in 'sub("job_name: bex-egress-meter"; "job_name: egress")' 'sub("replacement: [^\n]*:9091"; "replacement: egress-meter:9091")'; do
  refuses $listens "must scrape the egress meter at its Pod's address" "$scrape_values |= $edit" prod-apps
done

fits=edge-connections-fit-load-balancer
rule_pack='(select(.kind == "ConfigMap" and .metadata.name == "prometheus-alerting-rules") | .data["alerting_rules.yml"])'
refuses $fits "at half of lb11's limit, it is 'bex:edge_open_connections > 5000'" \
  "$rule_pack |= sub(\"edge_open_connections > 5000\"; \"edge_open_connections > 9000\")" prod-apps
refuses $fits "for the Key Value plans with at least lb11's limit" "$rule_pack |= sub(\"pro_plus.pro_max\"; \"pro_max\")" prod-apps
refuses $fits "EdgeConnectionsOverHalf is ''" "$rule_pack |= sub(\"alert: EdgeConnectionsOverHalf\"; \"alert: Renamed\")" prod-apps
exceptions=docs/ADR018/other-datastores-storage.md tiers=lego/types/tiers/tiers.yaml
limits=lego/types/tiers/connlimit/connlimit.go terraform=infra/terraform/main.tf
refuses_file $fits EXCEPTIONS $exceptions \
  "should record 'the edge's \`lb11\` takes 10,000 connections and \`pro_max\` is sold with 20,000', and records 'no exception'" \
  "s/the edge's \`lb11\` takes/the edge takes/"
# A plan back on sale, one sold with more, and a larger type, with the exception as it was.
refuses_file $fits TIERS $tiers "the largest plan on sale is 50g, with 50,000 connections" "/^valkey:/,\$s/paused: true/paused: false/"
refuses_file $fits CONNECTION_LIMITS $limits "takes 10,000 connections and \`pro_max\` is sold with 30,000'" '/"pro_max": /s/20000/30000/'
refuses_file $fits CONNECTION_LIMITS $limits "(<) and $tiers (>) differ" '/"pro_max": /d'
refuses_file $fits TERRAFORM_MAIN $terraform "should record 'no exception'" 's/"lb11"/"lb21"/'
refuses_file $fits TERRAFORM_MAIN $terraform "at half of lb31's limit, it is 'bex:edge_open_connections > 20000'" 's/"lb11"/"lb31"/'
refuses_file $fits TERRAFORM_MAIN $terraform "knows no connection limit for the edge's load_balancer_type 'lb12'" 's/"lb11"/"lb12"/'

ui=openbao-serves-no-web-ui
bao='(select(.kind == "ArgoChartValues" and .metadata.name == "openbao") | .spec.values.server)'
# A yq edit of production's OpenBao server values, and the ui settings the check then names.
while IFS='~' read -r edit settings; do
  refuses $ui "production's values: the config the OpenBao chart takes sets '$settings'" "$bao |= ($edit)" argo-sources
done <<'CASES'
.ha.raft.config |= sub("ui = false"; "ui = true")~ui=true
.ha.raft.config |= sub("ui = false"; "ui = false\nui = true")~ui=false ui=true
.ha.raft.config |= sub("ui = false"; "# ui = false")~no ui
.ha.raft.enabled = false~ui=true
.dev.enabled = "true"~ui=true
CASES
refuses $ui "renders no ArgoChartValues openbao" 'select(.kind != "ArgoChartValues" or .metadata.name != "openbao")' argo-sources
refuses_file $ui OPENBAO_BASE_VALUES deploy/gitops/base/values/openbao.values.yaml \
  "file: the config the OpenBao chart takes sets 'ui=true'" 's/ui = false/ui = true/'

cookie=session-cookie-named-alike-everywhere
kratos='(select(.kind == "ArgoChartValues" and .metadata.name == "kratos") | .spec.values.kratos.config)'
# A yq edit of production's Kratos values, and what the check then says.
while IFS='~' read -r edit message; do
  refuses $cookie "$message" "$kratos |= ($edit)" argo-sources
done <<'CASES'
.session.cookie.name = "ory_kratos_session"~set session.cookie to {"name":"ory_kratos_session"
.session.cookie.domain = "bex.co"~set session.cookie to {"domain":"bex.co"
.session.cookie.path = "/kratos"~"path":"/kratos"
.cookies.domain = "bex.co"~set cookies.domain to bex.co
CASES
refuses $cookie "renders no ArgoChartValues kratos" 'select(.kind != "ArgoChartValues" or .metadata.name != "kratos")' argo-sources
# Each reader, with production's name after another or the local one gone.
refuses_file $cookie API lego/backend/internal/api/auth.go \
  "reads the session cookie as 'ory_kratos_session __Host-ory_kratos_session" \
  's/{"__Host-ory_kratos_session", "ory_kratos_session"}/{"ory_kratos_session", "__Host-ory_kratos_session"}/'
refuses_file $cookie DASHBOARD dashboard/src/common/server-fn/session.ts \
  "does not read ory_kratos_session, the session cookie a local Kratos issues" '/^  "ory_kratos_session",$/d'
refuses_file $cookie QA_LOGIN scripts/qa-login.sh "reads the session cookie as 'ory_kratos_session" \
  's/^SESSION_COOKIES="__Host-ory_kratos_session /SESSION_COOKIES="/'
refuses_file $cookie QA_MCP scripts/qa-mcp.py "reads the session cookie as ''" 's/^SESSION_COOKIES = (/SESSION_COOKIES = [/'
# A local Kratos that issues a name no reader lists.
refuses_file $cookie LOCAL_VALUES scripts/dev-env/values/kratos.values.yaml \
  "does not read bex_local_session, the session cookie a local Kratos issues" 's/name: ory_kratos_session/name: bex_local_session/'

while read -r check; do
  [[ "$tested" == *" $check "* ]] || fail "$check has no manifest it must refuse; add one here"
  if GITOPS_RENDERS="$tmp/empty" bash "$check" >/dev/null 2>&1; then fail "$check passes without its render"; fi
  grep -qxF "independent bash $check" scripts/gitops-validate.sh || fail "gitops-validate.sh does not run $check"
done < <(grep -lxF '. scripts/lib/gitops-check.sh' scripts/gitops-checks/*.sh)

# Alone, a check renders for itself.
env -u GITOPS_RENDERS bash "scripts/gitops-checks/$tls.sh" >/dev/null || fail "$tls does not run on its own"

# The sourced checks that ask grep -q whether yq printed a violation (w22/148)
# see one placed first in its manifest, in 50 runs of 50. Piped straight into
# grep -q under pipefail, yq's next write died of SIGPIPE once grep had
# matched, and the check passed the violation in up to 184 runs of 200.
planted="$tmp/planted"
# plant PATH DOCUMENT: a copy of PATH under $planted with DOCUMENT first.
plant() {
  mkdir -p "$planted/${1%/*}"
  { printf '%s\n---\n' "$2"; cat "$1"; } >"$planted/$1"
}
# planted.sh PLANTED CHECK DIR: CHECK, sourced in a shell set up as
# gitops-validate.sh's, with $tmp DIR (beside good/) and yq reading PLANTED's
# copy of each manifest in place of this tree's. Its output and exit status
# land in DIR.
cat >"$tmp/planted.sh" <<'EOF'
__planted=$1
mkdir "$3" && ln -s "${3%/*}/good/prod-apps.yaml" "$3/"
yq() {
  local arg args=()
  for arg; do
    if [ -f "$__planted/$arg" ]; then args+=("$__planted/$arg"); else args+=("$arg"); fi
  done
  command yq "${args[@]}"
}
(set -euo pipefail; export LC_ALL=C; fail=0 tmp=$3; . "$2"; exit "$fail") >"$3/out" 2>&1
echo "$?" >"$3/status"
EOF
# sourced_refuses CHECK MESSAGE...: CHECK passes this tree, and says every
# MESSAGE in each of 50 runs, four at once, with the manifests planted.
sourced_refuses() {
  local check="scripts/gitops-checks/$1.sh" runs="$tmp/$1" n message
  shift
  bash "$tmp/planted.sh" "$tmp/nothing" "$check" "$runs-clean"
  [ "$(cat "$runs-clean/status")" = 0 ] || fail "$check refuses this tree: $(cat "$runs-clean/out")"
  seq -f "$runs-%g" 50 | xargs -P4 -n1 bash "$tmp/planted.sh" "$planted" "$check"
  for n in $(seq 50); do
    [ "$(cat "$runs-$n/status")" != 0 ] || fail "$check passed the planted manifests in run $n of 50: $(cat "$runs-$n/out")"
    for message; do
      grep -qF -- "$message" "$runs-$n/out" || fail "$check did not say '$message' in run $n of 50: $(cat "$runs-$n/out")"
    done
  done
}
plant deploy/gitops/base/bex-api-apps-rbac.yaml 'apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: planted-exec, namespace: default}
rules: [{apiGroups: [""], resources: [pods/exec, "*/exec", "*"], verbs: [get]}]'
plant deploy/gitops/base/bex-ssh-apps-rbac.yaml 'apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: planted-secrets, namespace: bex-system}
rules: [{apiGroups: [""], resources: [secrets], verbs: [get]}]'
plant lego/operator/config/rbac/role.yaml 'apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: planted-secrets}
rules: [{apiGroups: [""], resources: [secrets], verbs: [get, list, watch]}]'
plant deploy/gitops/base/tenant-node-egress.yaml 'apiVersion: cilium.io/v2
kind: CiliumNetworkPolicy
metadata: {name: planted-transparent-entry, namespace: default}
spec:
  endpointSelector: {}
  egress: [{toEntities: [cluster], toPorts: [{ports: [{port: "8087", protocol: TCP}]}]}]'
sourced_refuses ssh-gateway-pods-exec-isolation \
  "FAIL: bex-api RBAC gained pods/exec through '* */exec pods/exec'" \
  "FAIL: SSH gateway RBAC must never grant Secret access" \
  "FAIL: lego/operator/config/rbac/role.yaml ClusterRole grants cluster-wide secrets read"
sourced_refuses production-prometheus-receives-recorded \
  "FAIL: an egress rule in deploy/gitops/base/tenant-node-egress.yaml admits the broker's transparent entry 8087"
# save_limits MESSAGE FILE SED_EDIT: the sourced check of a Docker save's limits
# passes in a copy of the files it reads, and says MESSAGE once FILE is changed.
save_limits() {
  local check="$PWD/scripts/gitops-checks/docker-save-limits-follow-their-sources.sh" tree file
  tree="$(mktemp -d "$tmp/save.XXXXXX")"
  for file in deploy/opensandbox/image-committer/dockerarchive.go deploy/opensandbox/image-committer/dockerlayer.go \
    lego/backend/internal/store/namespaces.go infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml; do
    mkdir -p "$tree/${file%/*}"
    cp "$file" "$tree/$file"
  done
  # shellcheck source=/dev/null
  run_in_tree() { (cd "$tree" && fail=0 && . "$check" && exit "$fail") >"$tmp/out" 2>&1; }
  run_in_tree || fail "$check refuses this tree: $(cat "$tmp/out")"
  sed "$3" "$2" >"$tree/$2"
  ! cmp -s "$2" "$tree/$2" || fail "the edit for $check changed nothing: $3"
  ! run_in_tree || fail "$check passes $2 with: $3"
  grep -qF -- "$1" "$tmp/out" || fail "$check did not say '$1': $(cat "$tmp/out")"
}
save_limits "sandbox-pool.yaml evicts Pods below '20'%" infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml \
  's/imagefs\.available<[0-9]*%/imagefs.available<20%/'
save_limits "sandbox-pool.yaml evicts Pods below ''%" infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml \
  's/,imagefs\.available<[0-9]*%//'
save_limits "a sandbox may hold '400'" lego/backend/internal/store/namespaces.go 's/^const SandboxEphemeralMax = "[0-9]*Gi"/const SandboxEphemeralMax = "400Gi"/'
# sfs_check BASE: the sourced check of the shared filesystems, with the file BASE
# as the render of deploy/gitops/base and its output in BASE.out.
sfs_check() (
  base="$1" fail=0
  kubectl() { if [ "$*" = "kustomize deploy/gitops/base" ]; then cat "$base"; else command kubectl "$@"; fi; }
  # shellcheck disable=SC2034 # read by the check, which an earlier one sets it for
  opensandbox_controller_render="$(cat "$tmp/good/argo-sources.yaml")"
  . scripts/gitops-checks/sandbox-claim-admission-shared-filesystems.sh >"$base.out" 2>&1
  exit "$fail"
)
# It passes this tree, and names a StorageClass of theirs that mounts without
# nosuid or without nodev.
kubectl kustomize deploy/gitops/base >"$tmp/sfs-base"
sfs_check "$tmp/sfs-base" || fail "the shared filesystems' check refuses this tree: $(cat "$tmp/sfs-base.out")"
for class in bex-sfs bex-sfs-store; do
  for option in nosuid nodev; do
    edited="$tmp/sfs-$class-$option"
    yq "del(select(.kind == \"StorageClass\" and .metadata.name == \"$class\") | .mountOptions[] | select(. == \"$option\"))" \
      "$tmp/sfs-base" >"$edited"
    ! cmp -s <(yq . "$tmp/sfs-base") "$edited" || fail "StorageClass $class has no mount option $option to remove"
    ! sfs_check "$edited" || fail "the shared filesystems' check passes StorageClass $class without $option"
    grep -qF "FAIL: the $class StorageClass is " "$edited.out" || fail "the shared filesystems' check did not name $class without $option: $(cat "$edited.out")"
  done
done
echo "PASS: every independent GitOps check refuses what it guards against, and the sourced ones that grep yq's output see a violation every time, a Docker save's limits follow their sources, and the shared filesystems mount without setuid or device files"
