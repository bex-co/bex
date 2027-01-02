#!/usr/bin/env bash
# Validate the GitOps tree renders — pure client-side, no cluster:
#   1. kustomize build of base and every kustomize dir under overlays/ and
#      charts/ (globbed, so new components are covered automatically).
#   2. helm template of checksum-locked charts against the vendored values files
#      (catches values that drift from the chart's schema), for both the base
#      values and the base+local layering the local overlay declares.
#   3. promtool check + unit-test of the platform alerting rules embedded in
#      prometheus.yaml (w3/m6), against deploy/gitops/base/rules/*_test.yml,
#      one file per promtool side by side (scripts/gitops-alert-rules.sh, which
#      GITOPS_RULES_JOB=1 leaves to gitops.yml's rules job).
# Run locally before pushing gitops changes; CI runs it via .github/workflows/gitops.yml.
# scripts/gitops_gate.py runs it before a push (ship-gates.sh, gate 34).
# Requires: kubectl (built-in kustomize), helm, yq v4, ssh-keygen. fga, promtool,
# amtool and PyYAML may be missing outside CI: their steps are skipped with a WARN.
# A dev host's ~/.local/toolchains/bin copies are used when PATH lacks them (w37/040).
# Exit 0 clean, 1 a check failed, 75 the network failed: outside CI a chart or
# Argo CD's manifest that cannot be downloaded stops the run with a WARN, when
# nothing failed before it.
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=lib/toolchains-path.sh
. scripts/lib/toolchains-path.sh
toolchains_path kubectl helm yq promtool fga amtool
# 5: promtool-test-rules.sh, below, times each file with $EPOCHREALTIME.
. scripts/ops/lib/require-bash.sh
require_bash 5
# Checks below compare sort, comm and join output with text spelled out here,
# so they collate as C, as CI's C.UTF-8 does, in every caller's locale and in
# every script this one runs. Under zh_CN.UTF-8 or en_US.UTF-8, `aliases:`
# sorts before `aliases-default:` (w5/231).
export LC_ALL=C

fail=0

# Feed captured text to early-exiting checks with here-strings. Under pipefail,
# piping a large value through grep -q or awk ... exit can fail with SIGPIPE.

# scalar NAME VALUE — a yq capture compared as a scalar must BE one, or the
# comparison it feeds is meaningless.
#
# This file reads multi-document manifests, and several yq operators
# re-materialize for the documents `select` already filtered out — the
# alternative operator `//` and bracket collectors used outside `ea` both do.
# The capture then holds one line PER DOCUMENT ("0\n0"), which compares equal to
# nothing, so the invariant it guards fails permanently regardless of the
# manifest. That is not hypothetical: the tenant-headroom build-only check
# shipped that way in d82cc98cd and failed on every single push from 2026-09-12
# onward without ever having passed once. A permanently-red check is worse than
# no check — it guards nothing and it trains people to ignore the workflow.
#
# Wrap any capture whose value is compared with = or -lt. The failure names the
# variable and shows what came back, so the next person debugs the expression
# instead of the manifest.
scalar() {
  local name="$1" value="$2"
  if [ "$(printf '%s' "$value" | wc -l | tr -d ' ')" != 0 ]; then
    printf 'FAIL: %s captured %s lines, not a scalar — the yq expression re-materializes across documents (use `ea` with the collector outside `select`); got: %s\n' \
      "$name" "$(printf '%s\n' "$value" | wc -l | tr -d ' ')" "$(printf '%s' "$value" | tr '\n' '|')" >&2
    return 1
  fi
  return 0
}

# pull_chart CHART DIR: download CHART's locked archive into DIR and name it in
# $chart_archive. Most checks after the first pull read a chart's render, so
# without the network the run ends there.
pull_chart() {
  local rc=0 checker="${BASH_SOURCE[1]:-$0}"
  chart_archive=$(bash scripts/ops/helm-artifact.sh pull "$1" "$2") || rc=$?
  if [ "$rc" = 75 ] && ! in_ci; then
    network_failed "the $1 chart" "${checker##*/} and every check after it"
  fi
  return "$rc"
}

# network_failed WHAT UNCHECKED: end a run outside CI whose download of WHAT failed.
network_failed() {
  echo "WARN: the network failed for $1, so not checked: $2" >&2
  [ "$fail" = 0 ] || { echo "FAIL: see errors above" >&2; exit 1; }
  exit 75
}

# One file per check. Those sourced here share this shell and run in this order:
# one may read what an earlier one set ($tmp, renders, helpers). A new check is
# an independent one instead: see the end of this file.
. scripts/gitops-checks/privileged-manifests-charts-have-immutable.sh
. scripts/gitops-checks/retired-platform-source-config-paths-remain.sh
. scripts/gitops-checks/terraform-owned-traefik-load-balancer-has.sh
. scripts/gitops-checks/terraform-sole-owner-all-production-edge.sh
. scripts/gitops-checks/production-edge-workflow-validation-after.sh
. scripts/gitops-checks/edge-listeners-traefik-entrypoints-agree.sh
. scripts/gitops-checks/kratos-self-service-submits-budgeted-per.sh
. scripts/gitops-checks/kratos-return-urls-allow-only-accepted-localhost.sh
. scripts/gitops-checks/datastore-proxy-protocol-rollout-ordering.sh
. scripts/gitops-checks/dex-bitbucket-oidc-bridge-off-git-pinned.sh
. scripts/gitops-checks/production-onbex-co-wildcard-default-tls.sh
. scripts/gitops-checks/metrics-server-verifies-kubelet-tls.sh
. scripts/gitops-checks/local-kubelet-csr-approver-differs-prod-capd.sh
. scripts/gitops-checks/vendored-kpack-v0-18-0-integrity.sh
. scripts/gitops-checks/vendored-barman-cloud-plugin-v0-13-0.sh
. scripts/gitops-checks/local-clusterissuers-sign-own-certificates.sh
. scripts/gitops-checks/tenant-backup-transport-is-production-only.sh
. scripts/gitops-checks/production-builds-hold-workspace-cache-keys.sh
. scripts/gitops-checks/persistent-disk-luks-class-contract.sh
. scripts/gitops-checks/datastore-luks-class-contract.sh
. scripts/gitops-checks/bex-base-domain-agrees-across-operator-bex.sh
. scripts/gitops-checks/prod-render-declares-non-empty-bex-base.sh
. scripts/gitops-checks/bex-api-public-url-prod-agreement-local.sh
. scripts/gitops-checks/prod-bex-api-declares-committed-edge-address.sh
. scripts/gitops-checks/egress-meter-has-production-bpffs-bpf.sh
. scripts/gitops-checks/apiserver-handoff-has-static-pod-directory.sh
. scripts/gitops-checks/listener-reader-has-hostpid-privilege.sh
. scripts/gitops-checks/platform-cnpg-clusters-have-ha-required-pod.sh
. scripts/gitops-checks/ssh-gateway-pods-exec-isolation.sh
. scripts/gitops-checks/cnpg-operator-image-place-instance-manager.sh
. scripts/gitops-checks/production-auth-control-plane-request-path.sh
. scripts/gitops-checks/hydra-runs-bex-build.sh
. scripts/gitops-checks/hydra-clients-are-operator-managed.sh
. scripts/gitops-checks/oauth-bex-co-sends-cli-dashboard-links.sh
. scripts/gitops-checks/traefik-mounts-current-configmap-local.sh
. scripts/gitops-checks/traefik-entrypoints-sanitize-client-identity.sh
. scripts/gitops-checks/traefik-websecure-listens-cloudflare-https-port.sh
. scripts/gitops-checks/traefik-update-strategy-recreate-hostnetwork.sh
. scripts/gitops-checks/traefik-roll-drains-native-ssh-hour-without.sh
. scripts/gitops-checks/production-edge-services-expose-fixed-local.sh
. scripts/gitops-checks/sni-proxy-daemonset-static-server-take-own.sh
. scripts/gitops-checks/agent-image-pre-pull-takes-bex-api-agent.sh
. scripts/gitops-checks/coredns-runs-two-nodes-keeps-replica-through.sh
. scripts/gitops-checks/platform-cnpg-wal-scrape-stamps-namespace.sh
. scripts/gitops-checks/rule-panel-matches-histogram-bucket-integer.sh
. scripts/gitops-checks/platform-alert-backing-series-has-grafana.sh
. scripts/gitops-checks/bex-series-alert-reads-kube-state-metrics.sh
. scripts/gitops-checks/obs-bex-co-signs-through-oauth-basic-auth.sh
. scripts/gitops-checks/cli-analytics-uses-restricted-reader.sh
. scripts/gitops-checks/alerted-bex-api-series-survive-scrape-keep.sh
. scripts/gitops-checks/platform-model-credit-alerts-read-balance.sh
. scripts/gitops-checks/product-analytics-uses-restricted-reader.sh
. scripts/gitops-checks/analytics-reader-secrets-carry-pinned-bex-db.sh
. scripts/gitops-checks/etcd-backup-cronjob-image-version-3-6.sh
. scripts/gitops-checks/etcd-backup-cronjob-mounts-health-check.sh
. scripts/gitops-checks/platform-backup-cronjobs-digest-pinned.sh
. scripts/gitops-checks/bex-db-barman-plugin-backup-contract.sh
. scripts/gitops-checks/production-prometheus-keeps-render-longest.sh
. scripts/gitops-checks/production-prometheus-receives-recorded.sh
. scripts/gitops-checks/hardened-opensandbox-lifecycle-server-gitops.sh
. scripts/gitops-checks/docker-save-limits-follow-their-sources.sh
. scripts/gitops-checks/sandbox-claim-admission-shared-filesystems.sh
. scripts/gitops-checks/m59-dedicated-untrusted-execution-boundary.sh
. scripts/gitops-checks/bex-ssh-host-declared-config-prod-read-bex.sh
. scripts/gitops-checks/m59-webhook-selects-tenant-images-fails.sh
. scripts/gitops-checks/m59-execution-placement-production-user.sh
. scripts/gitops-checks/static-site-alias-admission-split-s3.sh
. scripts/gitops-checks/static-server-singular-config-complete.sh
. scripts/gitops-checks/tenant-frontends-probe-readiness-over-tcp.sh
. scripts/gitops-checks/objectgw-credentials-contract-api-access-pub.sh
. scripts/gitops-checks/sandbox-ports-secretless-edge-api-access-sbx.sh
. scripts/gitops-checks/bex-s3-kill-switch-prod-overlay-patches-bex.sh
. scripts/gitops-checks/static-publish-pull-secret-custody.sh
. scripts/gitops-checks/prod-openbao-raft-config-carries-base.sh
. scripts/gitops-checks/bex-api-reads-openbao-through-active-node.sh
. scripts/gitops-checks/tenant-rollout-headroom-stays-preemptible.sh
. scripts/gitops-checks/datastore-priorityclass-changes-nothing-but.sh
. scripts/gitops-checks/background-priorityclass-yields-to-every-pod.sh
. scripts/gitops-checks/namespace-config-prod-renders-bex-platform.sh
. scripts/gitops-checks/egress-routed-image-pull-proxy-hardening.sh
. scripts/gitops-checks/node-fence-runs-production-behind-allow.sh
. scripts/gitops-checks/log-forwarder-reaches-four-sources-public.sh
. scripts/gitops-checks/log-forwarder-scrape-keeps-metrics-stream.sh
. scripts/gitops-checks/static-server-reaches-dns-api-server-peers.sh

# Independent checks: each is its own process, reads the renders above and runs
# alone too (scripts/lib/gitops-check.sh). They run at once and report in this
# order. Add a check as a new file and a line here, and a manifest it must
# refuse to scripts/gitops-checks.test.sh.
bash scripts/lib/gitops-argo-sources.sh "$tmp/prod-apps.yaml" >"$tmp/argo-sources.yaml"
# The charts pull_chart already put in $tmp are not pulled again.
charts_rc=0
bash scripts/lib/gitops-registry-charts.sh "$tmp/argo-sources.yaml" "$tmp" >"$tmp/registry-charts.yaml" || charts_rc=$?
[ "$charts_rc" != 75 ] || in_ci || network_failed "a registry chart" "the independent checks"
argocd_rc=0
bash scripts/ops/argocd-manifest.sh >"$tmp/argocd-install.yaml" || argocd_rc=$?
[ "$argocd_rc" != 75 ] || in_ci || network_failed "Argo CD's manifest" "the independent checks"
independent_pids=()
independent() {
  GITOPS_RENDERS="$tmp" "$@" >"$tmp/independent-${#independent_pids[@]}" 2>&1 &
  independent_pids+=("$!")
}
independent bash scripts/gitops-checks/datastore-proxies-trust-fixed-terraform-load.sh
independent bash scripts/gitops-checks/sni-proxy-daemonsets-surge-drain-within.sh
independent bash scripts/gitops-checks/key-value-regional-multi-san-tls-certificate.sh
independent bash scripts/gitops-checks/agent-session-hibernation-stays-retired.sh
independent bash scripts/gitops-checks/daemonsets-sync-in-last-wave.sh
independent bash scripts/gitops-checks/bex-db-readers-roll-beside-bex-api.sh
independent bash scripts/gitops-checks/operator-credentials-keep-sessions-apart.sh
independent bash scripts/gitops-checks/host-privileged-pods-stay-out-operator-sessions.sh
independent bash scripts/gitops-checks/gitops-pods-are-hardened.sh
independent bash scripts/gitops-checks/prod-applications-use-reviewed-sources.sh
independent bash scripts/gitops-checks/edge-cache-tier-boundary.sh
independent bash scripts/gitops-checks/edge-pods-memory-is-bounded.sh
independent bash scripts/gitops-checks/client-side-applied-objects-fit-annotation.sh
independent bash scripts/gitops-checks/control-plane-ports-refuse-edge-monitoring.sh
independent bash scripts/gitops-checks/monitoring-admits-its-callers.sh
independent bash scripts/gitops-checks/hosting-namespaces-admit-platform-callers.sh
independent bash scripts/gitops-checks/openbao-admits-its-callers.sh
independent bash scripts/gitops-checks/openbao-serves-no-web-ui.sh
independent bash scripts/gitops-checks/edge-admits-its-callers.sh
independent bash scripts/gitops-checks/sandbox-images-admission-knows-every-image.sh
independent bash scripts/gitops-checks/sandbox-snapshot-jobs-admission-knows-its-nodes.sh
independent bash scripts/gitops-checks/node-pool-labels-know-every-pool.sh
independent bash scripts/gitops-checks/snapshot-push-secret-belongs-to-the-operator.sh
independent bash scripts/gitops-checks/argocd-install-needs-no-patch.sh
independent bash scripts/gitops-checks/kpack-controller-holds-only-build-rights.sh
independent bash scripts/gitops-checks/tenant-pods-stay-on-tenant-pools.sh
independent bash scripts/gitops-checks/operator-serves-no-platform-host.sh
independent bash scripts/gitops-checks/no-service-takes-external-ips.sh
independent bash scripts/gitops-checks/admission-refusals-count-every-policy.sh
independent bash scripts/gitops-checks/workspace-pods-reach-no-node-or-metadata.sh
independent bash scripts/gitops-checks/platform-backups-share-operator-age-key.sh
independent bash scripts/gitops-checks/platform-backup-stages-hold-only-what-they-use.sh
independent bash scripts/gitops-checks/wildcard-domains-use-their-own-dns01-zone.sh
independent bash scripts/gitops-checks/datastore-wildcards-stay-in-traefik.sh
independent bash scripts/gitops-checks/acme-challenge-alert-follows-the-limit.sh
independent bash scripts/gitops-checks/log-streams-alert-follows-the-limit.sh
independent bash scripts/gitops-checks/cert-manager-controller-egress-is-allow-only.sh
independent bash scripts/gitops-checks/edge-connections-fit-load-balancer.sh
independent bash scripts/gitops-checks/activator-bex-api-reach-nodes-on-api-ports.sh
independent bash scripts/gitops-checks/egress-meter-listens-where-prometheus-scrapes.sh
independent bash scripts/gitops-checks/platform-accounts-hold-only-reviewed-rights.sh
independent bash scripts/gitops-checks/platform-network-policies-are-as-reviewed.sh
independent bash scripts/gitops-checks/gitops-cnpg-cluster-has-unique-barman-cloud.sh
independent bash scripts/gitops-checks/render-v1-seccomp-profile-keeps-exact-delta.sh
independent bash scripts/gitops-checks/prod-bex-api-declares-billing-settings.sh
independent bash scripts/gitops-checks/disk-snapshot-location-agrees-across-operator-bex-api.sh
independent bash scripts/gitops-checks/session-cookie-named-alike-everywhere.sh
for i in "${!independent_pids[@]}"; do
  rc=0
  wait "${independent_pids[$i]}" || rc=$?
  if [ "$rc" -eq 0 ]; then
    cat "$tmp/independent-$i"
  else
    cat "$tmp/independent-$i" >&2
    echo "FAIL: independent check $((i + 1)) exited $rc" >&2
    fail=1
  fi
done

[ "$fail" -eq 0 ] && echo "PASS: gitops tree renders" || { echo "FAIL: see errors above" >&2; exit 1; }
