#!/usr/bin/env python3
"""Check Helm-rendered platform scrapes and independent inventories per environment."""

import io
import json
from pathlib import Path
import re
import subprocess
import sys
import tarfile
import tempfile
import time

from docker_isolated import isolate_docker

isolate_docker()

ROOT = Path(__file__).resolve().parent.parent


def yaml_objects(source, selector="."):
    result = subprocess.check_output(
        ["yq", "-o=json", "-I=0", selector], input=source, text=True, cwd=ROOT
    )
    return [json.loads(line) for line in result.splitlines() if line.strip()]


def render_application(app, chart, temporary):
    helm = (app["spec"].get("source") or app["spec"]["sources"][0])["helm"]
    values_file = temporary / "values.yaml"
    # Argo chooses one inline representation; valuesObject replaces values.
    values_file.write_text(json.dumps(helm["valuesObject"]) if helm.get("valuesObject") is not None
                           else helm.get("values", ""))
    command = ["helm", "template", helm["releaseName"], chart, "-n", app["spec"]["destination"]["namespace"]]
    # A multi-source Application's $values ref is this repository; inline
    # values apply after its files, as Argo layers them.
    for path in helm.get("valueFiles", []):
        command.extend(["-f", str(ROOT / path.removeprefix("$values/"))])
    command.extend(["-f", str(values_file)])
    for parameter in helm.get("parameters", []):
        command.extend(["--set-string" if parameter.get("forceString") else "--set",
                        f'{parameter["name"]}={parameter["value"]}'])
    return subprocess.check_output(command, text=True, cwd=ROOT)


def verify_log_workloads(apps, charts, temporary):
    alloy = next(app for app in apps if app["metadata"]["name"] == "log-shipper")
    objects = yaml_objects(render_application(alloy, charts["alloy"], temporary))
    daemonset = next(obj for obj in objects if obj["kind"] == "DaemonSet")
    pod = daemonset["spec"]["template"]["spec"]
    assert not pod.get("nodeSelector") and not pod.get("affinity"), \
        "Expected log collectors cover every node; update inventory if placement changes"
    assert {"operator": "Exists"} in pod["tolerations"]
    container = next(c for c in pod["containers"] if c["name"] == "alloy")
    assert any(port["name"] == "http-metrics" and port["containerPort"] == 12345
               for port in container["ports"])
    assert daemonset["spec"]["template"]["metadata"]["labels"]["app.kubernetes.io/name"] == "alloy"
    assert daemonset["spec"]["template"]["metadata"]["labels"]["app.kubernetes.io/instance"] == "log-shipper"

    loki = next(app for app in apps if app["metadata"]["name"] == "loki")
    objects = yaml_objects(render_application(loki, charts["loki"], temporary))
    statefulset = next(obj for obj in objects if obj["kind"] == "StatefulSet" and obj["metadata"]["name"] == "loki")
    assert statefulset["spec"]["replicas"] == 1, "A service scrape cannot account for multiple Loki replicas"
    service = next(obj for obj in objects if obj["kind"] == "Service" and obj["metadata"]["name"] == "loki")
    assert service["spec"]["type"] == "ClusterIP"
    assert any(port["port"] == 3100 for port in service["spec"]["ports"])
    config = next(obj["data"]["config.yaml"] for obj in objects
                  if obj["kind"] == "ConfigMap" and "config.yaml" in obj.get("data", {}))
    config = yaml_objects(config)[0]
    assert config["auth_enabled"] is False, "Scrape's fake tenant assumes single-tenant Loki"
    assert not config.get("limits_config", {}).get("policy_stream_mapping"), \
        "Loki scrape selects the default policy; update it when introducing named policies"
    runtime = next(obj["data"]["runtime-config.yaml"] for obj in objects
                   if obj["kind"] == "ConfigMap" and "runtime-config.yaml" in obj.get("data", {}))
    runtime = yaml_objects(runtime)[0] or {}
    assert all(not limits.get("policy_stream_mapping")
               for limits in runtime.get("overrides", {}).values()), \
        "Named runtime policies require updating Loki's scrape scope"


def verify_application_size(app, environment):
    # Argo retains inline source values in history plus comparedTo, operation
    # and syncResult. Last-applied is JSON inside a string, so include escaping.
    # Reserve 64KiB for other status/metadata and leave another 256KiB below
    # etcd's default 1.5MiB request limit; this is a growth budget, not wire size.
    history_limit = app["spec"].get("revisionHistoryLimit", 10)
    assert isinstance(history_limit, int) and history_limit >= 0
    application_json = json.dumps(app, separators=(",", ":"))
    source_bytes = len(json.dumps(app["spec"]["source"], separators=(",", ":")).encode())
    modeled_bytes = (
        len(application_json.encode()) + len(json.dumps(application_json).encode())
        + (history_limit + 3) * source_bytes + 64 * 1024
    )
    budget = 1280 * 1024
    assert modeled_bytes <= budget, (
        f"{environment}: Prometheus Application projects {modeled_bytes:,} bytes with "
        f"{history_limit} history entries, exceeding the {budget:,}-byte budget; "
        "reduce retained history or move inline values out of the Application"
    )
    print(f"PASS: {environment} Prometheus Application size budget ({modeled_bytes:,}/{budget:,} bytes)", flush=True)


def verify_log_metric_filtering(alloy, loki):
    """Exercise rendered keep/drop behavior with native and adversarial labels.

    Only keep and labelkeep are used here. These regexes share Python/RE2
    syntax; unknown relabel actions fail rather than being silently simulated.
    """
    def retained(job, labels):
        labels = dict(labels)
        for rule in job["metric_relabel_configs"]:
            if rule["action"] == "keep":
                value = rule.get("separator", ";").join(labels.get(k, "") for k in rule["source_labels"])
                if re.fullmatch(rule["regex"], value) is None:
                    return None
            elif rule["action"] == "labelkeep":
                labels = {k: v for k, v in labels.items() if re.fullmatch(rule["regex"], k)}
            else:
                raise AssertionError(f"Unexercised metric relabel action: {rule['action']}")
        return labels

    identity = {"job": "alloy", "instance": "pod:12345", "node": "node-a", "pod": "alloy-a"}
    writer = dict(identity, component_id="loki.write.default", component_path="/",
                  host="loki.monitoring.svc:3100", tenant="")
    for name in ("loki_write_sent_entries_total", "loki_write_batch_retries_total",
                 "loki_write_dropped_entries_total", "loki_write_request_duration_seconds_count"):
        labels = dict(writer, __name__=name, reason="ingester_error", status_code="400")
        assert retained(alloy, labels) == dict(identity, __name__=name, reason="ingester_error", status_code="400")
        for key, wrong in (("component_id", "loki.write.other"), ("component_path", "/nested"),
                           ("host", "other:3100"), ("tenant", "customer")):
            assert retained(alloy, dict(labels, **{key: wrong})) is None, (name, key)
    for health in ("healthy", "unhealthy", "unknown"):
        labels = dict(identity, __name__="alloy_component_controller_running_components",
                      controller_id="", controller_path="/", health_type=health)
        assert retained(alloy, labels) == dict(identity, __name__=labels["__name__"], health_type=health)
        assert retained(alloy, dict(labels, controller_id="nested")) is None
        assert retained(alloy, dict(labels, controller_path="/nested")) is None
    marker = dict(identity, __name__="alloy_config_last_load_successful")
    assert retained(alloy, marker) == marker
    for name in ("bex_zot_gc_completed_last_observed_timestamp_seconds", "bex_zot_gc_failure_last_observed_timestamp_seconds",
                 "bex_zot_log_last_observed_timestamp_seconds"):
        # Native stage.metrics identity, verified against the pinned image and
        # deployed endpoint; omitting these labels would miss a scrape regression.
        labels = dict(identity, __name__=name, component_id="loki.process.zot_gc_metrics",
                      component_path="/", service="zot", repository="unbounded")
        assert retained(alloy, labels) == dict(identity, __name__=name, service="zot")
    # The dashboard's asset misses (w35/018), from their own branch alone.
    for name, own in (("bex_dashboard_asset_misses_total", {}),
                      ("bex_dashboard_asset_file_misses_total", {"file_hash": "3f"})):
        labels = dict(identity, __name__=name, component_id="loki.process.dashboard_asset_metrics",
                      component_path="/", service="dashboard", **own)
        assert retained(alloy, labels) == dict(identity, __name__=name, service="dashboard", **own)
        assert retained(alloy, dict(labels, component_id="loki.process.request_logs")) is None
    # The dashboard's own policy refusals (DashboardPolicyRefusals reads them).
    labels = dict(identity, __name__="bex_dashboard_policy_refusals_total",
                  component_id="loki.process.dashboard_policy_metrics", component_path="/", service="dashboard")
    assert retained(alloy, labels) == dict(identity, __name__=labels["__name__"], service="dashboard")
    assert retained(alloy, dict(labels, component_id="loki.process.platform_logs")) is None
    # The crashes browsers and the app report (ClientErrorsReported reads them).
    own = {"service": "dashboard", "kind": "route", "platform": "ios"}
    labels = dict(identity, __name__="bex_dashboard_client_errors_total",
                  component_id="loki.process.dashboard_client_error_metrics", component_path="/", **own)
    assert retained(alloy, labels) == dict(identity, __name__=labels["__name__"], **own)
    assert retained(alloy, dict(labels, component_id="loki.process.platform_logs")) is None
    # What bex's admission policies refused of a controller (AdmissionPolicyRefusals reads it), by policy.
    labels = dict(identity, __name__="bex_admission_refusals_total", component_id="loki.process.admission_refusal_metrics",
                  component_path="/", service="operator", policy="bex-operator-workloads")
    assert retained(alloy, labels) == dict(identity, __name__=labels["__name__"], service="operator",
                                           policy="bex-operator-workloads")
    assert retained(alloy, dict(labels, component_id="loki.process.platform_logs")) is None
    assert retained(alloy, dict(writer, __name__="loki_process_dropped_lines_total", reason="cnpg_instance_manager")) is None
    # Render's per-instance line cap (w3/m506): app_logs' drops are kept, with
    # the capped pod; every other pipeline's intentional filtering is not.
    capped = dict(identity, component_id="loki.process.app_logs", component_path="/")
    labels = dict(capped, __name__="loki_process_dropped_lines_total", reason="ratelimit_drop_stage")
    assert retained(alloy, labels) == dict(identity, __name__=labels["__name__"], reason="ratelimit_drop_stage")
    labels = dict(capped, __name__="loki_process_dropped_lines_by_label_total", label_name="pod",
                  label_value="tea-a-web-7d9f-x2")
    assert retained(alloy, labels) == dict(identity, __name__=labels["__name__"], label_name="pod",
                                           label_value="tea-a-web-7d9f-x2")
    for key, wrong in (("component_id", "loki.process.sandbox_logs"), ("component_id", "loki.process.database_logs"),
                       ("component_path", "/nested")):
        assert retained(alloy, dict(labels, **{key: wrong})) is None, (key, wrong)

    identity = {"job": "loki", "instance": "loki.monitoring.svc:3100"}
    rejection = dict(identity, __name__="loki_discarded_samples_total", tenant="fake", policy="",
                     reason="greater_than_max_sample_age", retention_hours="504", format="loki")
    assert retained(loki, rejection) == {k: v for k, v in rejection.items() if k not in {"tenant", "policy"}}
    assert retained(loki, dict(rejection, tenant="customer")) is None
    assert retained(loki, dict(rejection, policy="new-policy")) is None
    # Distinct native dimensions must not collapse to duplicate sample identities.
    assert retained(loki, dict(rejection, retention_hours="24")) != retained(loki, rejection)
    assert retained(loki, dict(rejection, format="otlp")) != retained(loki, rejection)
    for name in ("process_start_time_seconds", "loki_ingester_wal_disk_full_failures_total"):
        labels = dict(identity, __name__=name)
        assert retained(loki, labels) == labels
    for internal in ("true", "false"):
        labels = dict(identity, __name__="loki_distributor_lines_received_total", tenant="fake",
                      policy="", format="loki", is_internal_stream=internal)
        assert retained(loki, labels) == {k: v for k, v in labels.items() if k not in {"tenant", "policy"}}
    streams = dict(identity, __name__="loki_ingester_memory_streams", tenant="fake")
    assert retained(loki, streams) == {k: v for k, v in streams.items() if k != "tenant"}
    assert retained(loki, dict(streams, __name__="loki_ingester_memory_streams_labels_bytes")) is None
    request = dict(identity, __name__="loki_request_duration_seconds_count", route="loki_api_v1_push",
                   method="POST", status_code="500", ws="false")
    assert retained(loki, request) == dict(identity, __name__=request["__name__"], status_code="500")
    assert retained(loki, dict(request, route="loki_api_v1_query_range")) is None
    assert retained(loki, dict(identity, __name__="loki_ingester_wal_discarded_samples_total", reason="duplicate")) is None


def relabel(rules, labels):
    """Apply metric_relabel_configs as Prometheus does, for the actions the
    datastore scrapes use; returns the stored label set, or None if dropped.
    Their regexes share Python/RE2 syntax and Prometheus anchors them."""
    labels = dict(labels)
    for rule in rules:
        action = rule.get("action", "replace")
        regex = rule.get("regex", "(.*)")
        value = rule.get("separator", ";").join(labels.get(k, "") for k in rule.get("source_labels", []))
        if action == "keep":
            if re.fullmatch(regex, value) is None:
                return None
        elif action == "drop":
            if re.fullmatch(regex, value) is not None:
                return None
        elif action == "replace":
            match = re.fullmatch(regex, value)
            if match is not None:
                labels[rule["target_label"]] = match.expand(
                    re.sub(r"\$\{?(\d+)\}?", r"\\\1", rule.get("replacement", "$1")))
        elif action == "labeldrop":
            labels = {k: v for k, v in labels.items() if re.fullmatch(regex, k) is None}
        else:
            raise AssertionError(f"Unexercised metric relabel action: {action}")
    return labels


def custom_resource_families(resources):
    """The custom resources kube-state-metrics is configured to export."""
    config = next(cm["data"]["config.yaml"] for cm in yaml_objects(resources, 'select(.kind == "ConfigMap")')
                  if cm["metadata"]["name"] == "prometheus-kube-state-metrics-customresourcestate-config")
    return yaml_objects(config)[0]["spec"]["resources"]


def verify_kube_state_metrics_lists(resources):
    """kube-state-metrics exports only the metrics something reads
    (w27/m1135). scripts/obs-scrape-keep-check.sh holds the list to its
    readers; this holds the rendered flags to what the exporter does with them."""
    deployment = next(obj for obj in yaml_objects(resources, 'select(.kind == "Deployment")')
                      if obj["metadata"]["name"] == "prometheus-kube-state-metrics")
    arguments = deployment["spec"]["template"]["spec"]["containers"][0]["args"]
    assert "--metric-labels-allowlist=nodes=[bex.co/pool],pods=[app.bex.co/app]" in arguments, \
        "kube-state-metrics emits kube_pod_labels only for an allowlisted label, and DiskBackupPending reads app.bex.co/app"
    allowed = [arg.split("=", 1)[1].split(",") for arg in arguments if arg.startswith("--metric-allowlist=")]
    assert len(allowed) == 1, "kube-state-metrics must export only an allowlist of metrics"
    # allowdenylist.go matches each entry anywhere in a metric's name.
    loose = [entry for entry in allowed[0] if not re.fullmatch(r"\^[a-z0-9_]+\$", entry)]
    assert not loose, f"Anchor each allowlist entry as ^name$, or it also admits every longer name: {loose}"
    custom = {f'^{family["metricNamePrefix"]}_{metric["name"]}$'
              for family in custom_resource_families(resources) for metric in family["metrics"]}
    assert custom <= set(allowed[0]), \
        f"The allowlist filters custom resource metrics too, and drops {sorted(custom - set(allowed[0]))}"


def verify_info_metrics_have_samples(resources):
    """kube-state-metrics sends no sample for an Info whose own labelsFromPath
    yields nothing (registry_factory.go, compiledInfo.values), so a rule
    joining it never fires (w27/003). One label must come from a field that
    every object has, or, for an Info of a list of names, be the name itself,
    which is an empty path (w1/297)."""
    always = [["metadata", field] for field in ("uid", "name", "namespace", "creationTimestamp")]
    for family in custom_resource_families(resources):
        for metric in family["metrics"]:
            if metric["each"]["type"] != "Info":
                continue
            info = metric["each"]["info"]
            labels = info.get("labelsFromPath") or {}
            assert any(path in always or (path == [] and info.get("path")) for path in labels.values()), \
                f'{family["metricNamePrefix"]}_{metric["name"]} needs a label of its own that every object has, such as ' \
                f"uid: [metadata, uid], or it has no sample; it sets {labels}"


def verify_postgres_primary_signals(resources):
    """PostgresHAWithoutPrimary compares Pod names from three places in a CNPG
    Cluster's status (w1/297); its rule test feeds the labels itself, so a
    renamed or dropped one here would silence it."""
    metrics = {f'{family["metricNamePrefix"]}_{metric["name"]}': metric["each"]["info"]
               for family in custom_resource_families(resources) if family["groupVersionKind"]["kind"] == "Cluster"
               for metric in family["metrics"]}
    want = {
        "instances": ["spec", "instances"],
        "phase": ["status", "phase"],
        "current_primary": ["status", "currentPrimary"],
        "target_primary": ["status", "targetPrimary"],
        "hibernation": ["metadata", "annotations", "cnpg.io/hibernation"],
    }
    labels = metrics["bex_cnpg_cluster_info"]["labelsFromPath"]
    assert {name: labels.get(name) for name in want} == want, labels
    assert metrics["bex_cnpg_cluster_ready_instance"] == {
        "path": ["status", "instancesStatus", "healthy"], "labelsFromPath": {"pod": []}}, metrics


def verify_scale_up_failure_signals(apps, charts, temporary, prometheus, resources):
    """A failed scale-up names its cause (w10/m1183). Prometheus scrapes the
    Service the locked autoscaler chart renders, the autoscaler exports its
    per-pool backoff gauge, and kube-state-metrics reads each HCloudMachine's
    ServerCreateSucceeded condition, of which the scrape keeps only Hetzner's
    error code."""
    app = next(app for app in apps if app["metadata"]["name"] == "cluster-autoscaler")
    namespace = app["spec"]["destination"]["namespace"]
    objects = yaml_objects(render_application(app, charts["cluster-autoscaler"], temporary))
    # The chart passes its flags in the container's command.
    args = next(obj for obj in objects if obj["kind"] == "Deployment")["spec"]["template"]["spec"]["containers"][0]["command"]
    assert "--emit-per-nodegroup-metrics=true" in args, \
        "ClusterAutoscalerScaleUpFailed reads cluster_autoscaler_node_group_backoff_status, a per-pool gauge"
    assert "--v=2" in args, "v=2 keeps scale-up decisions and failures without the main loop's chatter"
    jobs = {job["job_name"]: job for job in prometheus["scrape_configs"]}
    targets = {f'{svc["metadata"]["name"]}.{namespace}.svc:{port["port"]}'
               for svc in objects if svc["kind"] == "Service" for port in svc["spec"]["ports"]}
    autoscaler = jobs["cluster-autoscaler"]
    assert autoscaler["static_configs"] == [{"targets": sorted(targets)}] and len(targets) == 1, \
        f"The cluster-autoscaler scrape must name the chart's Service {targets}"
    assert relabel(autoscaler["metric_relabel_configs"], {"__name__": "cluster_autoscaler_node_group_backoff_status"})
    assert relabel(autoscaler["metric_relabel_configs"], {"__name__": "go_goroutines"}) is None

    ksm_rules = [rule for obj in yaml_objects(resources, 'select(.kind == "ClusterRole")')
                 if obj["metadata"]["name"] == "prometheus-kube-state-metrics" for rule in obj["rules"]]
    assert any("infrastructure.cluster.x-k8s.io" in rule["apiGroups"] and "hcloudmachines" in rule["resources"]
               and {"list", "watch"} <= set(rule["verbs"]) for rule in ksm_rules), \
        "kube-state-metrics must list and watch HCloudMachines"
    hcloud = next(res for res in custom_resource_families(resources)
                  if res["groupVersionKind"]["kind"] == "HCloudMachine")
    assert hcloud["metricNamePrefix"] == "bex_caph_hcloudmachine"
    assert hcloud["labelsFromPath"]["pool"] == ["metadata", "labels", "cluster.x-k8s.io/deployment-name"]
    gauge = hcloud["metrics"][0]["each"]["gauge"]
    assert gauge["path"] == ["status", "conditions", "[type=ServerCreateSucceeded]"] and gauge["valueFrom"] == ["status"]

    # CAPH v1.1.7's messages (pkg/services/hcloud/server/server.go): Hetzner's
    # error ends "(<code>, <correlation id>)", or "(<code>)" without one.
    ksm = jobs["kube-state-metrics"]["metric_relabel_configs"]
    series = {"__name__": "bex_caph_hcloudmachine_server_create_succeeded", "namespace": "bex-capi",
              "name": "bex-tenant-0-k135-cx33-q2x7w", "pool": "bex-tenant-0", "server_type": "cx33"}
    machine = 'failed to create HCloud server "bex-tenant-0-k135-cx33-q2x7w" in "fsn1" (type "cx33")'
    for message, code in [
        (f"Server creation failed with an irrecoverable error: {machine}: error during placement "
         "(resource_unavailable, 6c3f1a2b9d). If the requested resources (server type or location) become "
         "available again, delete the Machine to trigger a new creation attempt.", "resource_unavailable"),
        (f"{machine}: shared core limit exceeded (resource_limit_exceeded, 0a1b2c3d)", "resource_limit_exceeded"),
        (f"{machine}: server type unavailable (invalid_input)", "invalid_input"),
        ('Placement group "tenant-0" does not exist in cluster', None),
        ("", None),
    ]:
        stored = relabel(ksm, dict(series, reason="ServerCreateFailedReason", condition_message=message))
        want = dict(series, reason="ServerCreateFailedReason")
        if code:
            want["error"] = code
        assert stored == want, f"{message!r}: stored {stored}, want {want}"
    other = {"__name__": "kube_pod_info", "namespace": "bex-capi", "pod": "p"}
    assert relabel(ksm, other) == other, "The kube-state-metrics relabel touches only the HCloudMachine series"


def verify_datastore_activity_scrapes(prometheus):
    """The series behind Render's database-activity and disk graphs (w7/m430)
    are stored for tenant datastores: a tenant pod's network row (a service's, for
    the metrics stream, w6/m1003 t004) and its tenant databases' transaction counters."""
    jobs = {job["job_name"]: job for job in prometheus["scrape_configs"]}
    cadvisor = jobs["kubernetes-cadvisor"]["metric_relabel_configs"]
    network = {"namespace": "tea-a", "container": "", "interface": "eth0", "id": "/kubepods/pod1", "name": "abc"}
    for name in ("container_network_receive_bytes_total", "container_network_transmit_bytes_total"):
        row = dict(network, __name__=name, pod="dpg-d9nqg95cavls73fp8m20-1")
        assert relabel(cadvisor, row) == row, "A Postgres pod's network row must be stored unchanged"
        # A service's pod row is kept too: the metrics stream's network.* reads
        # it (w6/m1003 t004).
        assert relabel(cadvisor, dict(row, pod="tea-a-web-6b7f9c-x2k4p")) == dict(row, pod="tea-a-web-6b7f9c-x2k4p"), \
            "A tenant service pod's network row must be stored for the metrics stream"
        for namespace in ("tea-a-sandbox", "bex-system", "monitoring"):
            assert relabel(cadvisor, dict(row, namespace=namespace)) is None, \
                f"A pod-level row outside tenant namespaces ({namespace}) must still drop"
        assert relabel(cadvisor, dict(row, interface="lo")) is None, "Only eth0 is kept"
    for name in ("container_network_receive_packets_total", "container_memory_working_set_bytes", "container_fs_writes_bytes_total"):
        assert relabel(cadvisor, dict(network, __name__=name, pod="dpg-d9nqg95cavls73fp8m20-1")) is None, \
            f"Only the two byte counters of a pod-level row are kept, not {name}"
    for pod in ("tea-a-web-6b7f9c-x2k4p", "dpg-d9nqg95cavls73fp8m20-1"):
        disk = {"__name__": "container_fs_writes_bytes_total", "namespace": "tea-a", "pod": pod,
                "container": "app", "device": "/dev/sdb", "id": "/kubepods/pod1/c1"}
        assert relabel(cadvisor, disk) == disk, "Container rows (disk I/O, cpu, memory) are stored as before"

    cnpg = jobs["cnpg-tenant-db"]["metric_relabel_configs"]
    identity = {"namespace": "tea-a", "pod": "dpg-d9nqg95cavls73fp8m20-1", "cnpg_io_cluster": "dpg-d9nqg95cavls73fp8m20"}
    stats = ("xact_commit", "xact_rollback", "blks_hit", "blks_read", "tup_inserted", "tup_updated", "tup_deleted",
             "tup_fetched", "deadlocks", "conflicts", "temp_files", "temp_bytes")
    for name in tuple(f"cnpg_pg_stat_database_{stat}" for stat in stats):
        row = dict(identity, __name__=name, datname="app")
        assert relabel(cnpg, row) == row, f"{name} for the tenant's database must be stored unchanged"
        for system in ("postgres", "template0", "template1", ""):
            assert relabel(cnpg, dict(row, datname=system)) is None, f"{name} for {system!r} must drop"
        platform = {"namespace": "auth", "pod": "kratos-db-1", "cnpg_io_cluster": "kratos-db"}
        assert relabel(cnpg, dict(platform, __name__=name, datname="kratos")) is None, \
            "The auth namespace's platform clusters keep no transaction series"
        platform_backends = dict(platform, __name__="cnpg_backends_total", datname="kratos")
        assert relabel(cnpg, platform_backends) == platform_backends
    replica = dict(identity, cnpg_io_cluster=identity["cnpg_io_cluster"] + "-r-0123456789")
    replica["pod"] = replica["cnpg_io_cluster"] + "-1"
    for instance in (identity, replica):
        for name in ("cnpg_pg_database_size_bytes", "cnpg_pg_database_xid_age", "cnpg_bex_database_indexes_size_bytes"):
            row = dict(instance, __name__=name, datname="app")
            assert relabel(cnpg, row) == row, f"{name} must reach both Postgres clusters"
            assert relabel(cnpg, dict(row, namespace="auth")) is None
            assert relabel(cnpg, dict(row, pod="kratos-db-1")) is None
        for database in ("postgres", "template0", "template1", ""):
            for name in ("cnpg_pg_database_size_bytes", "cnpg_bex_database_indexes_size_bytes"):
                assert relabel(cnpg, dict(instance, __name__=name, datname=database)) is None
            if not database:
                continue
            system_age = dict(instance, __name__="cnpg_pg_database_xid_age", datname=database)
            assert relabel(cnpg, system_age) == system_age
        freeze = dict(instance, __name__="cnpg_pg_settings_setting", name="autovacuum_freeze_max_age")
        assert relabel(cnpg, freeze) == freeze
        assert relabel(cnpg, dict(freeze, name="max_connections")) is None
        assert relabel(cnpg, dict(freeze, namespace="auth")) is None
    for gauge in ("active", "lag_bytes", "retained_wal_bytes"):
        name = f"cnpg_bex_replication_slots_{gauge}"
        row = dict(identity, __name__=name, slot_name="cdc")
        assert relabel(cnpg, row) == row, f"{name} is kept for a tenant primary cluster"
        assert relabel(cnpg, dict(row, namespace="auth")) is None
        assert relabel(cnpg, dict(row, pod="kratos-db-1")) is None
        assert relabel(cnpg, dict(replica, __name__=name, slot_name="cdc")) is None
    for name in ("cnpg_pg_stat_database_tup_returned", "cnpg_pg_stat_database_blk_read_time"):
        assert relabel(cnpg, dict(identity, __name__=name, datname="dpg_x")) is None, f"{name} is not kept"
    # w6/m1006: the datastore series of the metrics stream.
    for name in ("cnpg_bex_database_activity_index_blks_hit", "cnpg_bex_database_activity_index_blks_read",
                 "cnpg_bex_database_activity_table_seq_scans"):
        for instance in (identity, replica):
            row = dict(instance, __name__=name, datname="app")
            assert relabel(cnpg, row) == row, f"{name} must reach both Postgres clusters"
            assert relabel(cnpg, dict(row, namespace="auth")) is None
            assert relabel(cnpg, dict(row, pod="kratos-db-1")) is None
    for name in ("cnpg_pg_stat_bgwriter_checkpoints_timed", "cnpg_pg_stat_checkpointer_checkpoints_req",
                 "cnpg_pg_stat_archiver_failed_count", "cnpg_bex_checkpoint_age_seconds"):
        for instance in (identity, replica):
            row = dict(instance, __name__=name)
            assert relabel(cnpg, row) == row, f"{name} is kept for a tenant instance"
            assert relabel(cnpg, dict(row, namespace="auth")) is None
            assert relabel(cnpg, dict(row, pod="kratos-db-1")) is None
    for gauge in ("safe_wal_bytes", "confirmed_flush_bytes"):
        row = dict(identity, __name__=f"cnpg_bex_replication_slots_{gauge}", slot_name="cdc")
        assert relabel(cnpg, row) == row, f"{gauge} is kept for a tenant primary cluster"
        assert relabel(cnpg, dict(replica, __name__=row["__name__"], slot_name="cdc")) is None
    backends = dict(identity, __name__="cnpg_backends_total", datname="dpg_x")
    assert relabel(cnpg, backends) == backends, "The existing connection series is unchanged"

    load = jobs["cnpg-tenant-db-load"]
    assert jobs["cnpg-tenant-db"]["scrape_interval"] == "60s" and load["scrape_interval"] == "30s"
    targets = load["relabel_configs"]
    for instance in (identity, replica):
        discovered = {
            "__meta_kubernetes_namespace": instance["namespace"],
            "__meta_kubernetes_pod_name": instance["pod"],
            "__meta_kubernetes_pod_label_cnpg_io_cluster": instance["cnpg_io_cluster"],
            "__meta_kubernetes_pod_container_port_name": "metrics",
            "__meta_kubernetes_pod_phase": "Running",
        }
        selected = relabel(targets, discovered)
        assert {key: selected[key] for key in instance} == instance
        assert relabel(targets, dict(discovered, __meta_kubernetes_namespace="auth")) is None
        assert relabel(targets, dict(discovered, __meta_kubernetes_pod_container_port_name="postgresql")) is None
    load_sample = dict(identity, __name__="cnpg_bex_postgres_load_active_sessions", wait_event="CPU")
    assert relabel(load["metric_relabel_configs"], load_sample) == load_sample
    assert relabel(cnpg, load_sample) is None
    assert relabel(load["metric_relabel_configs"], backends) is None

    # w6/269: PgBouncer's pool series, for a tenant Postgres's and read
    # replica's Pooler pods only.
    pooler = jobs["cnpg-tenant-pooler"]
    assert pooler["scrape_interval"] == "60s"
    for name in ("dpg-d9nqg95cavls73fp8m20-pooler", "dpg-d9nqg95cavls73fp8m20-rp-analytics",
                 "dpg-d9nqg95cavls73fp8m20-rp-0123456789"):
        found = {"__meta_kubernetes_namespace": "tea-a", "__meta_kubernetes_pod_label_cnpg_io_poolerName": name,
                 "__meta_kubernetes_pod_name": name + "-6b7f9c-x2k4p", "__meta_kubernetes_pod_ip": "10.0.0.1",
                 "__meta_kubernetes_pod_container_port_name": "metrics", "__meta_kubernetes_pod_phase": "Running"}
        picked = relabel(pooler["relabel_configs"], found)
        assert picked is not None and picked["pooler"] == name and picked["namespace"] == "tea-a", name
        assert picked["__address__"] == "10.0.0.1:9127"
        for drop in ({"__meta_kubernetes_namespace": "auth"}, {"__meta_kubernetes_namespace": "bex-system"},
                     {"__meta_kubernetes_pod_container_port_name": "pgbouncer"},
                     {"__meta_kubernetes_pod_label_cnpg_io_poolerName": "kratos-db-pooler"}):
            assert relabel(pooler["relabel_configs"], dict(found, **drop)) is None, drop
    for name in ("cnpg_pgbouncer_pools_cl_active", "cnpg_pgbouncer_pools_cl_waiting", "cnpg_pgbouncer_pools_maxwait",
                 "cnpg_pgbouncer_pools_sv_active", "cnpg_pgbouncer_pools_sv_idle", "cnpg_pgbouncer_pools_sv_used",
                 "cnpg_pgbouncer_stats_total_wait_time"):
        row = {"__name__": name, "namespace": "tea-a", "pod": "dpg-x-pooler-1", "pooler": "dpg-x-pooler", "database": "app"}
        assert relabel(pooler["metric_relabel_configs"], row) == row, name
    other = {"__name__": "cnpg_pgbouncer_stats_total_query_time", "namespace": "tea-a"}
    assert relabel(pooler["metric_relabel_configs"], other) is None
    assert relabel(cnpg, dict(identity, __name__="cnpg_pgbouncer_pools_cl_active")) is None


def verify_sandbox_pod_scrape(prometheus):
    """A gVisor sandbox's CPU exists only on its pod-level cAdvisor row, which
    the used-CPU meter bills on (w22/m314). That one row is stored for sandbox
    namespaces under its own name; every query over
    container_cpu_usage_seconds_total reads what it read before. The same row's
    working set is kept the same way (w6/167): it is the only memory reading a
    gVisor sandbox has."""
    jobs = {job["job_name"]: job for job in prometheus["scrape_configs"]}
    cadvisor = jobs["kubernetes-cadvisor"]["metric_relabel_configs"]
    # The label sets cAdvisor reports for a runsc pod on production (2026-11-17).
    slice_id = "/kubepods.slice/kubepods-burstable.slice/kubepods-burstable-pod200cec43_9b48_42f7_8de1_7c38c1b26433.slice"
    pod_row = {"__name__": "container_cpu_usage_seconds_total", "namespace": "tea-d98210cbbpdc73dcrkvg-sandbox",
               "pod": "3f0448fd-4758-4607-8edf-31ceecdfa8bd-0", "container": "", "cpu": "total", "id": slice_id,
               "image": "", "name": ""}
    assert relabel(cadvisor, pod_row) == dict(pod_row, __name__="sandbox_pod_cpu_usage_seconds_total"), \
        "A sandbox pod's pod-level CPU row must be stored, renamed, with its pod and namespace"
    pause = dict(pod_row, id=slice_id + "/cri-containerd-a9b5f64f.scope", name="a9b5f64f", image="registry.k8s.io/pause:3.10")
    assert relabel(cadvisor, pause) is None, "The pause container's row repeats the pod's CPU and must drop"
    for namespace in ("tea-d98210cbbpdc73dcrkvg", "bex-system", "opensandbox-system", "sandbox"):
        assert relabel(cadvisor, dict(pod_row, namespace=namespace)) is None, \
            f"A pod-level CPU row outside a sandbox namespace ({namespace}) must still drop"
    memory_row = dict(pod_row, __name__="container_memory_working_set_bytes")
    del memory_row["cpu"]
    assert relabel(cadvisor, memory_row) == dict(memory_row, __name__="sandbox_pod_memory_working_set_bytes"), \
        "A sandbox pod's pod-level working set must be stored, renamed, with its pod and namespace"
    assert relabel(cadvisor, dict(memory_row, id=pause["id"], name=pause["name"], image=pause["image"])) is None, \
        "The pause container's memory row must drop"
    assert relabel(cadvisor, dict(memory_row, namespace="tea-d98210cbbpdc73dcrkvg")) is None, \
        "A pod-level memory row outside a sandbox namespace must still drop"
    for name in ("container_memory_usage_bytes", "container_memory_max_usage_bytes", "container_memory_rss",
                 "container_cpu_cfs_throttled_seconds_total", "container_cpu_user_seconds_total",
                 "container_network_receive_bytes_total"):
        assert relabel(cadvisor, dict(pod_row, __name__=name)) is None, \
            f"Only the CPU usage counter and the working set are kept, not {name}"
    container = dict(pod_row, container="sandbox", name="c1", id=slice_id + "/cri-containerd-c1.scope")
    assert relabel(cadvisor, container) == container, "A container's own CPU row is stored under its own name, as before"
    container_memory = dict(memory_row, container="sandbox", name="c1", id=container["id"])
    assert relabel(cadvisor, container_memory) == container_memory, "A container's own memory row keeps its name"
    app = {"__name__": "container_cpu_usage_seconds_total", "namespace": "tea-a", "pod": "tea-a-web-6b7f9c-x2k4p",
           "container": "app", "cpu": "total", "id": "/kubepods/pod1/c1", "image": "x", "name": "c1"}
    assert relabel(cadvisor, app) == app, "App CPU rows are unchanged"
    assert not any(rule.get("target_label", "").startswith("__tmp") and rule.get("action", "replace") != "replace"
                   for rule in cadvisor)
    # The temporary labels never reach storage.
    for stored in (relabel(cadvisor, pod_row), relabel(cadvisor, memory_row)):
        assert not any(label.startswith("__tmp") for label in stored), stored


def verify_edge_and_container_names(prometheus):
    """Traefik's and cAdvisor's jobs store only the names something reads
    (w27/009). These are all the names production scraped from them on
    2026-12-23; scripts/obs-scrape-keep-check.sh holds the kept ones to their
    readers."""
    jobs = {job["job_name"]: job["metric_relabel_configs"] for job in prometheus["scrape_configs"]
            if job["job_name"] in ("traefik", "kubernetes-cadvisor")}
    histogram = ("request_duration_seconds_bucket", "request_duration_seconds_sum", "request_duration_seconds_count")
    counters = ("requests_total", "requests_bytes_total", "requests_tls_total", "responses_bytes_total")
    scraped = {
        "traefik": {f"traefik_{scope}_{name}" for scope in ("entrypoint", "router", "service") for name in histogram + counters}
        | {"traefik_config_last_reload_success", "traefik_config_reloads_total", "traefik_open_connections",
           "traefik_tls_certs_not_after", "process_start_time_seconds", "process_cpu_seconds_total",
           "process_resident_memory_bytes", "process_open_fds", "go_goroutines", "go_info", "go_gc_duration_seconds",
           "go_memstats_alloc_bytes"},
        "kubernetes-cadvisor": {f"container_{name}" for name in (
            "blkio_device_usage_total", "cpu_cfs_periods_total", "cpu_cfs_throttled_periods_total",
            "cpu_cfs_throttled_seconds_total", "cpu_load_average_10s", "cpu_load_d_average_10s", "cpu_system_seconds_total",
            "cpu_usage_seconds_total", "cpu_user_seconds_total", "file_descriptors", "fs_reads_bytes_total", "fs_reads_total",
            "fs_writes_bytes_total", "fs_writes_total", "last_seen", "memory_cache", "memory_failcnt",
            "memory_failures_total", "memory_kernel_usage", "memory_mapped_file", "memory_max_usage_bytes", "memory_rss",
            "memory_swap", "memory_total_active_file_bytes", "memory_total_inactive_file_bytes", "memory_usage_bytes",
            "memory_working_set_bytes", "oom_events_total", "pressure_cpu_stalled_seconds_total",
            "pressure_cpu_waiting_seconds_total", "pressure_io_stalled_seconds_total", "pressure_io_waiting_seconds_total",
            "pressure_memory_stalled_seconds_total", "pressure_memory_waiting_seconds_total", "processes", "sockets",
            "spec_cpu_period", "spec_cpu_quota", "spec_cpu_shares", "spec_memory_limit_bytes",
            "spec_memory_reservation_limit_bytes", "spec_memory_swap_limit_bytes", "start_time_seconds", "tasks_state",
            "threads", "threads_max", "ulimits_soft")},
    }
    read = {
        "traefik": {"traefik_router_request_duration_seconds_bucket", "traefik_router_requests_total",
                    "traefik_router_responses_bytes_total", "traefik_service_request_duration_seconds_bucket",
                    "traefik_service_requests_total", "traefik_open_connections",
                    # Dates the counters of the HTTP egress windows (egressquery).
                    "process_start_time_seconds"},
        "kubernetes-cadvisor": {f"container_{name}" for name in (
            "cpu_cfs_periods_total", "cpu_cfs_throttled_periods_total", "cpu_usage_seconds_total", "fs_reads_bytes_total",
            "fs_reads_total", "fs_writes_bytes_total", "fs_writes_total", "memory_cache", "memory_rss",
            "memory_working_set_bytes")},
    }
    for job, names in scraped.items():
        # A container's own row, which cAdvisor's other rules leave alone.
        rows = [{"__name__": name, "namespace": "tea-a", "pod": "p", "container": "app", "name": "c1"} for name in names]
        kept = [row for row in rows if relabel(jobs[job], row) == row]
        assert {row["__name__"] for row in kept} == read[job], f"{job} must store exactly the names something reads"
    # bex:edge_open_connections reads the datastore proxies' sockets, and nothing any other container's (w6/136).
    for namespace, container, stored in (("bex-system", "kv-sni-proxy", True), ("bex-system", "pg-sni-proxy", True),
                                         ("bex-system", "manager", False), ("tea-a", "kv-sni-proxy", False)):
        row = {"__name__": "container_sockets", "namespace": namespace, "pod": "p", "container": container, "name": "c1"}
        assert relabel(jobs["kubernetes-cadvisor"], row) == (row if stored else None), row


def verify_filesystem_collector(resources, prometheus, environment):
    objects = yaml_objects(resources)
    daemonset = next(obj for obj in objects if obj["kind"] == "DaemonSet"
                     and obj["metadata"]["name"] == "prometheus-prometheus-node-exporter")
    pod = daemonset["spec"]["template"]["spec"]
    assert pod["nodeSelector"] == {"kubernetes.io/os": "linux"}
    assert pod["affinity"] == {"nodeAffinity": {"requiredDuringSchedulingIgnoredDuringExecution": {
        "nodeSelectorTerms": [{"matchExpressions": [
            {"key": "bex.co/pool", "operator": "In", "values": ["tenant", "platform"]},
        ]}],
    }}}, "The exporter runs on the pools bex:tenant_node_filesystem_expected names, and no other"
    assert pod["tolerations"] == [{
        "key": "bex.co/platform", "operator": "Equal", "value": "true", "effect": "NoSchedule",
    }, {
        "key": "bex.co/build-only", "operator": "Equal", "value": "true", "effect": "NoSchedule",
    }, {
        "key": "bex.co/serving-pool", "operator": "Exists", "effect": "NoSchedule",
    }, {
        "key": "bex.co/overflow", "operator": "Exists", "effect": "NoSchedule",
    }], "Platform, build, dedicated serving-pool and overflow nodes are in scope; sandbox/control-plane taints must not be tolerated"
    assert not any(pod.get(flag, False) for flag in ("hostNetwork", "hostPID", "hostIPC"))
    assert pod["automountServiceAccountToken"] is False
    assert pod["securityContext"]["runAsNonRoot"] is True
    assert len(pod["containers"]) == 1
    container = pod["containers"][0]
    assert all(not port.get("hostPort") for port in container["ports"])
    security = container["securityContext"]
    assert security["readOnlyRootFilesystem"] and not security["allowPrivilegeEscalation"]
    assert security["capabilities"] == {"drop": ["ALL"]}
    assert container["resources"] == {
        "requests": {"cpu": "10m", "memory": "32Mi"},
        "limits": {"cpu": "100m", "memory": "64Mi"},
    }
    hosts = {volume["name"]: volume["hostPath"]["path"] for volume in pod["volumes"]}
    assert hosts == {"proc": "/proc", "sys": "/sys", "root": "/"}
    mounts = {mount["name"]: mount for mount in container["volumeMounts"]}
    assert all(mount["readOnly"] for mount in mounts.values())
    assert mounts["root"]["mountPropagation"] == "HostToContainer"
    assert mounts["proc"]["mountPath"] == "/host/proc"
    assert mounts["root"]["mountPath"] == "/host/root"
    arguments = container["args"]
    assert "--collector.disable-defaults" in arguments
    assert [arg for arg in arguments if arg.startswith("--collector.") and "=" not in arg] == [
        "--collector.disable-defaults", "--collector.filesystem",
    ], "Do not enable an unrelated host collector suite"
    assert "--web.disable-exporter-metrics" in arguments
    fs_filter = next(arg.split("=", 1)[1] for arg in arguments
                     if arg.startswith("--collector.filesystem.fs-types-exclude="))
    assert bool(re.search(fs_filter, "overlay")) == (environment == "prod")
    services = [obj for obj in objects if obj["kind"] == "Service"
                and obj["metadata"]["name"] == "prometheus-prometheus-node-exporter"]
    assert len(services) == 1 and services[0]["spec"]["type"] == "ClusterIP"
    assert not any(obj["kind"] == "Ingress" and "node-exporter" in str(obj) for obj in objects)

    jobs = [job for job in prometheus["scrape_configs"] if job["job_name"] == "tenant-node-filesystem"]
    assert len(jobs) == 1
    job = jobs[0]
    assert job["scrape_interval"] == "60s"
    assert job["kubernetes_sd_configs"] == [{"role": "pod", "namespaces": {"names": ["monitoring"]}}]
    target_rules = job["relabel_configs"]
    assert any(rule.get("action") == "keep" and rule.get("regex") ==
               "prometheus-node-exporter;prometheus;node-exporter;metrics" for rule in target_rules)
    assert {"source_labels": ["__meta_kubernetes_pod_node_name"], "target_label": "node"} in target_rules
    metric_rules = job["metric_relabel_configs"]
    kept_labels = next(rule["regex"] for rule in metric_rules if rule["action"] == "labelkeep")
    assert set(kept_labels.split("|")) == {
        "__name__", "job", "instance", "node", "mountpoint", "device", "fstype", "collector",
    }, "Filesystem identity must survive without tenant/path/error-message labels"
    # Exercise the rendered regex against independently chosen mount shapes.
    # These RE2 expressions use only syntax shared with Python's fullmatch.
    filters = [rule for rule in metric_rules if rule["action"] == "keep"]
    cases = [
        ("node_filesystem_avail_bytes", "ext4", "/", True),
        ("node_filesystem_files_free", "xfs", "/var/lib/containerd", True),
        ("node_filesystem_size_bytes", "ext4", "/var/lib/kubelet", True),
        ("node_filesystem_readonly", "xfs", "/var", True),
        ("node_filesystem_device_error", "ext4", "/var/lib", True),
        ("node_filesystem_avail_bytes", "overlay", "/", True),
        ("node_scrape_collector_success", "", "", True),
        ("node_filesystem_size_bytes", "tmpfs", "/", False),
        ("node_filesystem_size_bytes", "ext4", "/boot", False),
        ("node_filesystem_size_bytes", "ext4", "/var/lib/kubelet/pods/uid/volumes/pvc", False),
        ("node_filesystem_size_bytes", "overlay", "/var/lib/containerd/snapshots/1/fs", False),
        ("node_cpu_seconds_total", "", "", False),
    ]
    for name, fstype, mountpoint, expected in cases:
        labels = {"__name__": name, "fstype": fstype, "mountpoint": mountpoint}
        kept = all(re.fullmatch(rule["regex"], rule.get("separator", ";").join(
            labels.get(label, "") for label in rule["source_labels"])) for rule in filters)
        assert bool(kept) == expected, f"{environment}: wrong scrape filtering for {labels}"
    return container


def exercise_filesystem_binary(container, environment, temporary):
    """Use fake mount metadata and real statfs, without mounting the host disk.

    The fixed image reads /proc/1/mounts even without hostPID. This fixture
    demonstrates the declared collector filters, inode/byte metrics, deduping,
    and shared/separate/missing backing filesystems; it does not claim a host's
    live topology. Promtool fixtures separately test the required-mount alerts.
    """
    fixture = temporary / "filesystem-fixture"
    (fixture / "proc/1").mkdir(parents=True, exist_ok=True)
    root = fixture / "root"
    for mount in ("var/lib/containerd", "var/lib/kubelet/pods/uid/volumes/pvc",
                  "var/lib/containerd/io.containerd.snapshotter.v1.overlayfs/snapshots/1/fs",
                  "run", "boot"):
        (root / mount).mkdir(parents=True, exist_ok=True)
    fixture.chmod(0o755)
    arguments = [arg.replace("/host/", "/fixture/").replace("[$(HOST_IP)]", "127.0.0.1")
                 for arg in container["args"]]
    noise = [
        "tmpfs /run tmpfs rw 0 0",
        "tmpfs /var tmpfs rw 0 0",
        "/dev/pvc /var/lib/kubelet/pods/uid/volumes/pvc ext4 rw 0 0",
        "overlay /var/lib/containerd/io.containerd.snapshotter.v1.overlayfs/snapshots/1/fs overlay rw 0 0",
    ]
    cases = [
        ("shared root", ["/dev/root / ext4 rw 0 0"] * 2, {"/"}),
        ("separate imagefs", ["/dev/root / ext4 rw 0 0", "/dev/image /var/lib/containerd xfs rw 0 0"],
         {"/", "/var/lib/containerd"}),
        ("required imagefs disappeared", ["/dev/root / ext4 rw 0 0"], {"/"}),
        ("CAPD overlay root", ["overlay / overlay rw 0 0"], {"/"} if environment == "local" else set()),
    ]
    for name, mounts, expected in cases:
        (fixture / "proc/1/mounts").write_text("\n".join(mounts + noise) + "\n")
        archive = io.BytesIO()
        with tarfile.open(fileobj=archive, mode="w") as tar:
            tar.add(fixture, arcname=".")
        identifier = subprocess.check_output([
            "docker", "create", "--network", "none", "--read-only", "--user", "65534:65534",
            "--tmpfs", "/fixture:rw,noexec,nosuid,size=1m,mode=0755,uid=65534,gid=65534",
            "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
            container["image"], *arguments,
        ], text=True).strip()
        try:
            subprocess.run(["docker", "start", identifier], check=True, stdout=subprocess.DEVNULL)
            subprocess.run(["docker", "exec", "-i", identifier, "tar", "xf", "-", "-C", "/fixture"],
                           input=archive.getvalue(), check=True)
            deadline = time.monotonic() + 10
            while True:
                response = subprocess.run([
                    "docker", "exec", identifier, "wget", "-qO-", "http://127.0.0.1:9100/metrics",
                ], capture_output=True, text=True)
                if response.returncode == 0:
                    break
                if time.monotonic() >= deadline:
                    logs = subprocess.check_output(["docker", "logs", identifier], stderr=subprocess.STDOUT, text=True)
                    raise AssertionError(f"{environment}/{name}: exporter failed to start: {logs}")
                time.sleep(0.1)
            metrics = response.stdout
            assert 'node_scrape_collector_success{collector="filesystem"} 1' in metrics
            collectors = re.findall(r'node_scrape_collector_success\{collector="([^"]+)"\}', metrics)
            assert collectors == ["filesystem"], f"Unrelated collectors enabled: {collectors}"
            assert not re.search(r"^(go_|process_|node_cpu_|node_memory_|node_network_)", metrics, re.M)
            for metric in ("size_bytes", "avail_bytes", "files", "files_free"):
                samples = re.findall(rf'^node_filesystem_{metric}\{{[^\n]*mountpoint="([^"]+)"[^\n]*\}} (\S+)$', metrics, re.M)
                assert {mount for mount, _ in samples} == expected, f"{environment}/{name}: {metric}: {samples}"
                assert len(samples) == len(expected), f"Duplicate mount samples: {samples}"
                assert all(float(value) > 0 for _, value in samples), f"statfs did not yield real {metric}"
            print(f"PASS: {environment} locked filesystem collector: {name}", flush=True)
        finally:
            subprocess.run(["docker", "rm", "-f", identifier], check=True, stdout=subprocess.DEVNULL)


def main():
    with tempfile.TemporaryDirectory(prefix="bex-gitops-metrics-") as directory:
        temporary = Path(directory)
        try:
            charts = {name: subprocess.check_output(
                ["bash", "scripts/ops/helm-artifact.sh", "pull", name, directory], text=True, cwd=ROOT,
            ).strip() for name in ("prometheus", "alloy", "loki", "cluster-autoscaler")}
        except subprocess.CalledProcessError as error:
            sys.exit(error.returncode)  # 75: the network failed; it said so on stderr
        for environment in ("prod", "local"):
            rendered = subprocess.check_output(
                ["kubectl", "kustomize", f"deploy/gitops/overlays/{environment}"],
                text=True,
                cwd=ROOT,
            )
            apps = yaml_objects(rendered, 'select(.kind == "Application")')
            bootstrap = yaml_objects(
                (ROOT / f"deploy/gitops/bootstrap/{environment}.yaml").read_text(),
                'select(.kind == "Application")',
            )
            expected = sorted(
                (app["metadata"]["namespace"], app["metadata"]["name"])
                for app in apps + bootstrap
            )
            app = next(app for app in apps if app["metadata"]["name"] == "prometheus")
            verify_application_size(app, environment)
            resources = render_application(app, charts["prometheus"], temporary)
            verify_log_workloads(apps, charts, temporary)
            configmaps = yaml_objects(resources, 'select(.kind == "ConfigMap")')
            config = next(cm["data"] for cm in configmaps if cm["metadata"]["name"] == "prometheus-server")
            prometheus = yaml_objects(config["prometheus.yml"])[0]
            assert prometheus["global"]["evaluation_interval"] == "1m", \
                "Filesystem forecast history guard requires one-minute rule evaluations"
            collector = verify_filesystem_collector(resources, prometheus, environment)
            if "--collector" in sys.argv:
                exercise_filesystem_binary(collector, environment, temporary)
            assert "/etc/config/platform_gitops_expected.yml" in prometheus["rule_files"]
            jobs = [job for job in prometheus["scrape_configs"] if job["job_name"] == "argocd-applications"]
            assert len(jobs) == 1, "Argo needs exactly one private scrape"
            assert jobs[0]["static_configs"] == [{"targets": ["argocd-metrics.argocd.svc:8082"]}]
            assert jobs[0]["metric_relabel_configs"] == [
                {"source_labels": ["__name__"], "regex": "argocd_app_info", "action": "keep"},
                {"regex": "__name__|job|instance|namespace|name|sync_status|health_status", "action": "labelkeep"},
            ], "Keep application state without repository/revision labels"
            alloy_jobs = [job for job in prometheus["scrape_configs"] if job["job_name"] == "alloy"]
            assert len(alloy_jobs) == 1, "Alloy needs one private per-pod scrape"
            alloy = alloy_jobs[0]
            assert alloy["kubernetes_sd_configs"] == [{
                "role": "pod", "namespaces": {"names": ["monitoring"]},
            }], "Alloy discovery must remain scoped to monitoring pods"
            assert alloy["scrape_interval"] == "30s", "Observe short-lived log evidence promptly"
            assert alloy["sample_limit"] > 0, "One collector's metrics must not fill Prometheus"
            # The chart's config-reloader is a second container; keeping the
            # named Alloy port avoids duplicate samples from per-port discovery.
            assert any(rule.get("action") == "keep" and rule.get("regex") == "alloy;log-shipper;alloy;http-metrics"
                       for rule in alloy["relabel_configs"]), "Only scrape the intended collector and port"
            kept_labels = next(rule["regex"] for rule in alloy["metric_relabel_configs"]
                               if rule["action"] == "labelkeep").split("|")
            # label_name/label_value: app_logs' per-pod drop counter names the
            # pod over Render's line cap (w3/m506); the keep above admits it
            # from that pipeline alone, and only a capped pod gets a series.
            # file_hash: two hex digits of a missing dashboard asset's hash,
            # so at most 256 values and never the path (w35/018).
            # kind/platform: of a reported crash, three values each, taken
            # from fixed lists by the shipper, never what a report says.
            # policy: the admission policy that a platform controller's log says
            # refused it, one of the names admission_refusal_metrics lists.
            assert set(kept_labels) == {
                "__name__", "job", "instance", "node", "pod", "service", "reason", "status_code", "health_type",
                "label_name", "label_value", "file_hash", "kind", "platform", "policy",
            }, "No repository, path, tenant or credential labels in Alloy metrics"
            loki_jobs = [job for job in prometheus["scrape_configs"] if job["job_name"] == "loki"]
            assert len(loki_jobs) == 1
            loki = loki_jobs[0]
            assert loki["static_configs"] == [{"targets": ["loki.monitoring.svc:3100"]}]
            assert loki["scrape_interval"] == "30s"
            assert set(next(rule["regex"] for rule in loki["metric_relabel_configs"]
                            if rule["action"] == "labelkeep").split("|")) == {
                "__name__", "job", "instance", "reason", "retention_hours", "format", "is_internal_stream", "status_code",
            }
            verify_log_metric_filtering(alloy, loki)
            verify_datastore_activity_scrapes(prometheus)
            verify_sandbox_pod_scrape(prometheus)
            verify_edge_and_container_names(prometheus)
            verify_kube_state_metrics_lists(resources)
            verify_info_metrics_have_samples(resources)
            verify_postgres_primary_signals(resources)
            verify_scale_up_failure_signals(apps, charts, temporary, prometheus, resources)
            (temporary / "platform_gitops_expected.yml").write_text(config["platform_gitops_expected.yml"])
            fixture = {
                "rule_files": ["platform_gitops_expected.yml"],
                "evaluation_interval": "1m",
                "tests": [{
                    "name": f"{environment}: expected inventory survives total exporter absence",
                    "interval": "1m",
                    "promql_expr_test": [{
                        "expr": "bex:platform_gitops_expected",
                        "eval_time": "0m",
                        "exp_samples": [{
                            "labels": f'bex:platform_gitops_expected{{namespace="{namespace}",name="{name}"}}',
                            "value": 1,
                        } for namespace, name in expected],
                    }],
                }],
            }
            # Database identity comes from the declared Cluster objects, not
            # the observed scrape or the recording rules under test. Local
            # storage/backup differences do not disable pg_stat_archiver.
            databases = []
            for database_app in apps:
                if database_app["metadata"]["name"] not in {"auth-dbs", "bex-postgres"}:
                    continue
                clusters = subprocess.check_output(
                    ["kubectl", "kustomize", database_app["spec"]["source"]["path"]],
                    text=True, cwd=ROOT,
                )
                databases.extend(yaml_objects(clusters, 'select(.kind == "Cluster")'))
            assert databases, "Platform Cluster inventory must not be empty"
            # The rule pack is a mounted ConfigMap, not chart values (w3/m177):
            # Prometheus must load it from /etc/rules and the reloader must
            # watch that directory, or rule edits silently stop applying.
            # The chart always ships an empty default alerting_rules.yml key.
            inline_rules = yaml_objects(config.get("alerting_rules.yml", "{}"))[0] or {}
            assert not inline_rules.get("groups"), "rule pack must not return to the inline values"
            assert "/etc/rules/alerting_rules.yml" in prometheus["rule_files"]
            server = next(d for d in yaml_objects(resources, 'select(.kind == "Deployment")')
                          if d["metadata"]["name"] == "prometheus-server")
            pod = server["spec"]["template"]["spec"]
            rule_volumes = {v["name"] for v in pod["volumes"]
                            if v.get("configMap", {}).get("name") == "prometheus-alerting-rules"}
            assert rule_volumes, "prometheus-alerting-rules ConfigMap is not mounted"
            containers = {c["name"]: c for c in pod["containers"]}
            assert any(m["mountPath"] == "/etc/rules" and m["name"] in rule_volumes
                       for m in containers["prometheus-server"]["volumeMounts"]), "rule pack not mounted at /etc/rules"
            reloader = next(c for name, c in containers.items() if "configmap-reload" in name)
            assert "--watched-dir=/etc/rules" in reloader["args"], "configmap-reload does not watch /etc/rules"
            assert any(m["mountPath"] == "/etc/rules" for m in reloader["volumeMounts"]), "reloader cannot see /etc/rules"
            rendered_base = subprocess.check_output(["kubectl", "kustomize", "deploy/gitops/base"], text=True, cwd=ROOT)
            generated = [cm for cm in yaml_objects(rendered_base, 'select(.kind == "ConfigMap")')
                         if cm["metadata"]["name"] == "prometheus-alerting-rules"]
            assert len(generated) == 1 and generated[0]["metadata"]["namespace"] == "monitoring", \
                "base kustomization must generate monitoring/prometheus-alerting-rules"
            pack = (ROOT / "deploy/gitops/base/rules/alerting_rules.yml").read_text()
            assert generated[0]["data"]["alerting_rules.yml"] == pack, "generated ConfigMap differs from the rule file"
            (temporary / "alerting_rules.yml").write_text(pack)
            fixture["rule_files"].append("alerting_rules.yml")
            fixture["tests"][0]["promql_expr_test"].append({
                "expr": "bex:platform_database_backup_expected",
                "eval_time": "0m",
                "exp_samples": [{
                    "labels": 'bex:platform_database_backup_expected{namespace="%s",cnpg_io_cluster="%s"}'
                    % (cluster["metadata"]["namespace"], cluster["metadata"]["name"]),
                    "value": 1,
                } for cluster in databases],
            })
            (temporary / "inventory_test.yml").write_text(json.dumps(fixture))
            subprocess.run(["promtool", "test", "rules", "inventory_test.yml"], cwd=temporary, check=True)
            print(f"PASS: {environment} private scrape, {len(expected)} Application identities and {len(databases)} database identities", flush=True)


if __name__ == "__main__":
    main()
