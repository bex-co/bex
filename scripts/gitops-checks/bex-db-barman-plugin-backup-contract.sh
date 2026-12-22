# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# bex-db plugin backup contract (w1/m56/t006, w1/m56/t008): Cluster WAL archiving and
# ScheduledBackup use the one declared ObjectStore and preserve the 04:00 UTC
# schedule. The exact plugin-only object shape is asserted below.
echo "==> bex-db Barman plugin backup contract"
bex_db_render="$(kubectl kustomize deploy/gitops/charts/bex-postgres)"
bex_db_plugin="$(yq -N '
  select(.kind == "Cluster" and .metadata.name == "bex-db") |
  [.metadata.namespace,
   (.spec.plugins | length | tostring),
   .spec.plugins[0].name,
   (.spec.plugins[0].isWALArchiver | tostring),
   .spec.plugins[0].parameters.barmanObjectName,
   .spec.plugins[0].parameters.serverName,
   ((.spec.backup // {}) | length | tostring)] | join("|")' \
  - <<<"$bex_db_render" | tr -d '\n')"
# incident rebuild 2026-12-18: the recovered bex-db archives under a new serverName.
if [ "$bex_db_plugin" != "bex-system|1|barman-cloud.cloudnative-pg.io|true|bex-db|bex-db-r20261218|0" ]; then
  echo "FAIL: bex-db Cluster plugin contract is '$bex_db_plugin'" >&2
  fail=1
fi
bex_db_schedule="$(yq -N '
  select(.kind == "ScheduledBackup" and .metadata.name == "bex-db-nightly") |
  [.metadata.namespace,
   .spec.schedule,
   .spec.backupOwnerReference,
   .spec.cluster.name,
   .spec.method,
   .spec.pluginConfiguration.name] | join("|")' \
  - <<<"$bex_db_render" | tr -d '\n')"
if [ "$bex_db_schedule" != "bex-system|0 0 4 * * *|self|bex-db|plugin|barman-cloud.cloudnative-pg.io" ]; then
  echo "FAIL: bex-db ScheduledBackup plugin contract is '$bex_db_schedule'" >&2
  fail=1
fi
# w10/m778: Argo CD must never delete the bex-db Cluster. Re-synced after a
# delete it bootstraps through initdb, empty, and every workspace's
# control-plane state is gone (docs/ADR003-control-plane.md § Deleting only
# what the database deleted).
bex_db_sync_options="$(yq -N '
  select(.kind == "Cluster" and .metadata.name == "bex-db") |
  .metadata.annotations["argocd.argoproj.io/sync-options"]' \
  - <<<"$bex_db_render" | tr -d '\n')"
case ",$bex_db_sync_options," in
*,Delete=false,*) ;;
*)
  echo "FAIL: bex-db Cluster must carry argocd.argoproj.io/sync-options Delete=false (w10/m778); got '$bex_db_sync_options'" >&2
  fail=1
  ;;
esac
local_bex_db_render="$(kubectl kustomize deploy/gitops/charts/bex-postgres-local)"
local_bex_db_shape="$(yq -N '
  select(.kind == "Cluster" and .metadata.name == "bex-db") |
  [((.spec.plugins // []) | length | tostring),
   ((.spec.backup // {}) | length | tostring)] | join("|")' \
  - <<<"$local_bex_db_render" | tr -d '\n')"
local_bex_db_schedules="$(yq -N '
  select(.kind == "ScheduledBackup" and .metadata.name == "bex-db-nightly") |
  .metadata.name' - <<<"$local_bex_db_render" | tr -d '\n')"
local_bex_db_path="$(kubectl kustomize deploy/gitops/overlays/local | yq -N '
  select(.kind == "Application" and .metadata.name == "bex-postgres") |
  .spec.source.path' - | tr -d '\n')"
if [ "$local_bex_db_shape" != "0|0" ] || [ -n "$local_bex_db_schedules" ] \
  || [ "$local_bex_db_path" != "deploy/gitops/charts/bex-postgres-local" ]; then
  echo "FAIL: local bex-db must use the backup-disabled chart overlay; shape='$local_bex_db_shape' schedules='$local_bex_db_schedules' path='$local_bex_db_path'" >&2
  fail=1
fi

# log-shipper node-scope guard (w3/m13): every Alloy replica runs as a DaemonSet
# pod, one per node. Without a node-scoped field selector on the shared
# `discovery.kubernetes "pods"` block, every replica discovers and tails EVERY
# pod cluster-wide, so each log line ships once per node (N×) instead of once —
# the duplication bug this milestone fixed. Guard against it silently coming
# back: the committed Alloy River config must carry the field-selector
# expression, keyed off K8S_NODE_NAME — a downward-API env var the alloy chart
# itself injects into every replica unconditionally (containers/_agent.yaml),
# so there's no extraEnv of our own to check for. Checks the source values
# string directly (same shape as the zot auth guard above) — no chart render
# needed to catch a regression at the source.
LOGSHIP="deploy/gitops/base/log-shipper.yaml"
if [ -f "$LOGSHIP" ]; then
  echo "==> $LOGSHIP node-scoped pod discovery"
  vals="$(yq '.spec.source.helm.values' "$LOGSHIP")"
  grep -qF 'field = "spec.nodeName=" + sys.env("K8S_NODE_NAME")' <<<"$vals" \
    || { echo "FAIL: log-shipper.yaml's discovery.kubernetes \"pods\" block lost its node-scope field selector — every replica would discover every pod cluster-wide again (N× log duplication)" >&2; fail=1; }

  # Tenant pipelines tail CRI files (w4/m174 apps, w5/m122 Postgres and Key
  # Value, agent sandboxes and w1/m757 Render sandboxes; rationale in the
  # log-shipper header). Behavior test: scripts/test_log_shipper.py.
  echo "==> $LOGSHIP tenant pods tail CRI files (w4/m174, w5/m122, w1/m757)"
  for pods in app_pods database_pods keyvalue_pods sandbox_pods render_sandbox_pods; do
    grep -q "loki.source.kubernetes \"$pods\"" <<<"$vals" \
      && { echo "FAIL: log-shipper.yaml tails $pods through loki.source.kubernetes again — it drops out-of-order CRI lines and ships the kubelet's own answers as tenant lines" >&2; fail=1; }
    grep -qF "loki.source.file \"$pods\"" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml lost loki.source.file \"$pods\"" >&2; fail=1; }
  done
  for logs in app_logs database_logs keyvalue_logs sandbox_logs render_sandbox_logs; do
    block="$(awk -v name="$logs" '$0 ~ "loki.process \"" name "\" \\{" {on=1; match($0, /^ */); end=substr($0, 1, RLENGTH) "}"} on{print} on&&$0==end{exit}' <<<"$vals")"
    required_stages=('stage.cri {' 'max_partial_line_size_truncate = true' 'values = ["filename", "stream"]')
    # Agent sandboxes run untrusted code: a per-pod rate limit and the
    # credential-line drop too.
    [ "$logs" = sandbox_logs ] && required_stages+=('stage.limit {' 'by_label_name = "pod"' 'drop_counter_reason = "credential_like"')
    # A Render sandbox's logs are only its commands' marked lines (the exec
    # wrapper's copies), each sandbox capped at Render's per-instance rate
    # (w1/m757). An unmarked line must be dropped before it spends the cap.
    if [ "$logs" = render_sandbox_logs ]; then
      required_stages+=('stage.limit {' 'by_label_name       = "sandbox"' 'drop_counter_reason = "not_command_output"')
      awk '/drop_counter_reason = "not_command_output"/ {drop=NR} /stage\.limit \{/ {limit=NR} END {exit !(drop && limit && drop < limit)}' <<<"$block" \
        || { echo "FAIL: log-shipper.yaml render_sandbox_logs must drop lines the exec wrapper did not mark before its per-sandbox stage.limit (w1/m757)" >&2; fail=1; }
    fi
    # Only Render's per-instance cap counts by the line's own timestamp
    # (w8/m525, w3/m758): the agent sandbox cap keeps upstream's wall-clock
    # limiter.
    [ "$logs" = sandbox_logs ] && grep -qF 'entry_window' <<<"$block" \
      && { echo "FAIL: log-shipper.yaml sandbox_logs must keep upstream's stage.limit (no entry_window); only Render's per-instance cap is a window of the lines' own timestamps" >&2; fail=1; }
    for required in "${required_stages[@]}"; do
      grep -qF "$required" <<<"$block" \
        || { echo "FAIL: log-shipper.yaml $logs lost required stage: $required" >&2; fail=1; }
    done
    # Render's per-instance cap (w3/m506, w3/m758): 6,000 application lines
    # in any rolling 60 seconds per pod, dropped and counted before the
    # severity parse. bex-api's live tail keeps the same window (appLineLimit,
    # appLineWindow and appLineReseed, checked below), and both count each
    # line at its own timestamp (w8/m525). A Render sandbox's command output
    # gets the same cap per sandbox (w1/m757).
    [ "$logs" = app_logs ] || [ "$logs" = render_sandbox_logs ] || continue
    by=pod
    [ "$logs" = render_sandbox_logs ] && by=sandbox
    limit="$(awk '/stage\.limit \{/{on=1} on{gsub(/^[ \t]+|[ \t]+$/, ""); gsub(/[ \t]+/, " "); print} on&&/^\}$/{exit}' <<<"$block" | tr '\n' ';')"
    if [ "$limit" != 'stage.limit {;rate = 100;burst = 6000;by_label_name = "'"$by"'";max_distinct_labels = 10000;drop = true;entry_window = "60s";entry_window_reseed = "5m";};' ]; then
      echo "FAIL: log-shipper.yaml $logs must cap each $by at Render's 6,000 lines in any rolling 60 seconds (stage.limit rate 100, burst 6000, by $by, drop, entry_window 60s re-seeded every 5m) (w3/m758); got '$limit'" >&2
      fail=1
    fi
    [ "$logs" = app_logs ] || continue
    if ! awk '/stage\.limit \{/ {limit=NR} /stage\.json \{/ && !json {json=NR} END {exit !(limit && json && limit < json)}' <<<"$block"; then
      echo "FAIL: log-shipper.yaml app_logs must cap each pod before the severity parse (w3/m506)" >&2
      fail=1
    fi
  done
  for tail_cap in 'appLineLimit  = 6000 ' 'appLineWindow = time.Minute' 'appLineReseed = 5 * time.Minute'; do
    grep -qF "$tail_cap" lego/backend/internal/logs/linecap.go \
      || { echo "FAIL: bex-api's live tail must keep the shipper's per-instance window ($tail_cap in lego/backend/internal/logs/linecap.go), or a tail shows lines history never stored (w3/m506, w3/m758)" >&2; fail=1; }
  done
  [ "$(echo "$vals" | yq '.alloy.storagePath')" = "/var/lib/alloy" ] \
    && [ "$(echo "$vals" | yq '.controller.volumes.extra[] | select(.name == "alloy-storage") | .hostPath.path')" = "/var/lib/bex-log-shipper" ] \
    && [ "$(echo "$vals" | yq '.alloy.mounts.extra[] | select(.name == "alloy-storage") | .mountPath')" = "/var/lib/alloy" ] \
    || { echo "FAIL: log-shipper.yaml file positions must live on the node hostPath /var/lib/bex-log-shipper (w4/m174)" >&2; fail=1; }

  # Managed-Postgres attribution guard (w3/m28): only operator-marked tenant
  # Database pods may enter the pipeline, only PostgreSQL's own container and
  # the major-version upgrade Job's `major-upgrade` container (pg_upgrade's
  # output, w3/m676) are public, and CNPG's immutable cluster id must become
  # the `database` label.
  # Losing any one of these either ingests platform DBs or mixes/unscopes tenant
  # reads, so pin the four River source invariants alongside node scoping.
  echo "==> $LOGSHIP managed-Postgres attribution"
  for required in \
    '__meta_kubernetes_pod_label_app_bex_co_component' \
    'regex         = "database"' \
    '__meta_kubernetes_pod_label_cnpg_io_cluster' \
    'target_label  = "database"' \
    'regex         = "postgres|major-upgrade"' \
    'values = { type = "postgres" }'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml managed-Postgres pipeline lost required attribution rule: $required" >&2; fail=1; }
  done

  # Platform dashboard observability (w4/m88): namespace `dashboard` must ship
  # as type=platform (not a fake App), and Traefik must retain dashboard.bex.co
  # under bounded service=dashboard — never promoting RequestHost to a label.
  echo "==> $LOGSHIP platform dashboard retention (w4/m88)"
  for required in \
    'discovery.relabel "platform_pods"' \
    'regex         = "dashboard"' \
    'type  = "platform"' \
    'eq .host \"dashboard.bex.co\"' \
    'platform_service' \
    'drop_counter_reason = "not_a_tenant_app"'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml platform dashboard retention lost required rule: $required" >&2; fail=1; }
  done

  # Migration clean-window evidence (w2/m93): Zot + static-server must ship as
  # type=platform with closed service=zot|static-server labels so
  # scripts/registry-migration-readiness.sh can prove zero legacy reads. Path
  # and prefix stay line-only (cardinality tripwire below). Unified into the
  # platform_pods keep (namespace;component) rather than separate sources.
  echo "==> $LOGSHIP registry/static migration evidence (w2/m93)"
  for required in \
    'dashboard;.*|bex-registry;.*|bex-system;static-server' \
    'regex         = "bex-registry"' \
    'replacement   = "zot"' \
    'regex         = "bex-system;static-server"' \
    'replacement   = "static-server"' \
    'type  = "platform"'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml migration evidence pipeline lost required rule: $required" >&2; fail=1; }
  done

  # Core-service incident evidence (w7/m157): bex-api, the operator manager,
  # the SSH gateway and OpenSandbox ship as type=platform under closed
  # service=bex-api|operator|ssh-gateway|opensandbox labels.
  echo "==> $LOGSHIP core-service platform retention (w7/m157)"
  for required in \
    'bex-system;;bex-api;.*|bex-system;;[^;]*;controller-manager' \
    'regex         = "bex-system;bex-api"' \
    'replacement   = "bex-api"' \
    'regex         = "bex-system;controller-manager"' \
    'replacement   = "operator"' \
    'bex-system;;bex-ssh-gateway;.*|opensandbox-system;.*' \
    'replacement   = "ssh-gateway"' \
    'replacement   = "opensandbox"'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml core-service platform retention lost required rule: $required" >&2; fail=1; }
  done

  # Node capacity evidence (w10/m1183): the cluster autoscaler, the node fence
  # and CAPH ship as type=platform, so a failed scale-up and Hetzner's refusal
  # can be read days later. Behavior test: scripts/test_log_shipper.py.
  echo "==> $LOGSHIP node capacity platform retention (w10/m1183)"
  for required in \
    '|bex-capi;;clusterapi-cluster-autoscaler;.*|bex-capi;node-fence;.*|caph-system;.*|bex-system;drain-guard;.*"' \
    'replacement   = "cluster-autoscaler"' \
    'replacement   = "node-fence"' \
    'replacement   = "drain-guard"' \
    'replacement   = "caph"' \
    '(?P<klog_level>[IWEF])'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml node capacity platform retention lost required rule: $required" >&2; fail=1; }
  done

  # Platform edge-host retention (w5/053, ADR088 §6): the w4/m88 RequestHost
  # allowlist must also keep api/oauth/auth/obs.bex.co, each under its FIXED
  # bounded namespace/service pair (the '}}<value>{{' literals are the Helm-
  # escaped template branches that stamp those labels), so the obs availability
  # dashboard's 5xx log panel can explain a platform-API outage. The final
  # else→yes branch plus the drop stage above keep every UNLISTED host on the
  # drop-not-guess default. (should_drop / evaluated-template semantics are
  # unit-asserted in lego/backend/internal/logs/shipper_attribution_test.go.)
  echo "==> $LOGSHIP platform edge-host retention (w5/053)"
  for required in \
    'eq .host \"api.bex.co\"' \
    'eq .host \"oauth.bex.co\"' \
    'eq .host \"auth.bex.co\"' \
    'eq .host \"obs.bex.co\"' \
    '}}bex-system{{' \
    '}}bex-api{{' \
    '}}hydra{{' \
    '}}kratos{{' \
    '}}monitoring{{' \
    '}}grafana{{' \
    '}}yes{{' \
    'expression          = "^yes$"'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml platform edge-host retention lost required rule: $required" >&2; fail=1; }
  done
  # Cardinality tripwire: RequestHost may be extracted for the allowlist
  # decision, but must never appear as a stage.labels value (Loki stream key).
  if grep -A30 'stage.labels {' <<<"$vals" | grep -E '^[[:space:]]*host[[:space:]]*=' >/dev/null; then
    echo "FAIL: log-shipper.yaml must not promote request host to a Loki label (cardinality budget, docs/ADR010)" >&2
    fail=1
  fi
fi

# Loki keeps Render's longest log window (w9/m389) on the claim production has
# (w7/067). A StatefulSet's claim template never resizes a claim that already
# exists, so the size production renders must be the live claim's,
# monitoring/storage-loki-0: grow that claim first, then change this value,
# loki.yaml and ADR010 § Durability & retention together.
LOKI_APP="deploy/gitops/base/loki.yaml"
LOKI_LIVE_CLAIM="20Gi"
if [ -f "$LOKI_APP" ]; then
  echo "==> $LOKI_APP keeps Render's longest log window on production's live claim (w9/m389, w7/067)"
  loki_prod="$(yq -N 'select(.kind == "Application" and .metadata.name == "loki")' "$tmp/prod-apps.yaml")"
  loki_vals="$(yq '.spec.source.helm.values' <<<"$loki_prod")"
  grep -qF 'retention_period: 720h' <<<"$loki_vals" \
    || { echo "FAIL: loki.yaml must retain 30d (720h), Render's Scale/Enterprise log window; bex-api floors reads per plan (ADR010)" >&2; fail=1; }
  loki_size="$(yq '.spec.source.helm.parameters[] | select(.name == "singleBinary.persistence.size") | .value' <<<"$loki_prod")"
  [ -n "$loki_size" ] || loki_size="$(yq '.singleBinary.persistence.size' <<<"$loki_vals")"
  [ "$loki_size" = "$LOKI_LIVE_CLAIM" ] \
    || { echo "FAIL: production renders a $loki_size Loki claim, but the live claim monitoring/storage-loki-0 is $LOKI_LIVE_CLAIM; a StatefulSet's claim template never resizes an existing claim, so grow the live claim first and change loki.yaml, this guard and ADR010 § Durability & retention together (w7/067)" >&2; fail=1; }
  # Explicit ingestion limits sized over the measured peak and the shipper's
  # per-instance cap (w3/m506); a chart default must not set them silently.
  loki_limits="$(yq -o=json -I=0 '.loki.limits_config | pick(["ingestion_rate_mb", "ingestion_burst_size_mb", "per_stream_rate_limit", "per_stream_rate_limit_burst", "max_global_streams_per_user", "max_line_size"])' <<<"$loki_vals")"
  [ "$loki_limits" = '{"ingestion_rate_mb":8,"ingestion_burst_size_mb":16,"per_stream_rate_limit":"3MB","per_stream_rate_limit_burst":"15MB","max_global_streams_per_user":5000,"max_line_size":"256KB"}' ] \
    || { echo "FAIL: loki.yaml's explicit ingestion limits changed ($loki_limits); re-measure and update loki.yaml, this guard and ADR010 § Per-instance line cap together (w3/m506)" >&2; fail=1; }
  # Metric reads answer from the in-process results cache, bounded in memory
  # (w22/m1176): bex-api's whole-bucket request reads repeat on every poll.
  loki_cache="$(yq -o=json -I=0 '.loki.query_range | {"cache_results": .cache_results, "embedded": .results_cache.cache.embedded_cache.enabled, "max_size_mb": .results_cache.cache.embedded_cache.max_size_mb}' <<<"$loki_vals")"
  [ "$loki_cache" = '{"cache_results":true,"embedded":true,"max_size_mb":100}' ] \
    || { echo "FAIL: loki.yaml must answer metric reads from its in-process results cache, bounded at 100 MB ($loki_cache); change loki.yaml, its memory limit, this guard and ADR010 § Durability & retention together (w22/m1176)" >&2; fail=1; }
fi
