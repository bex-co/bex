#!/usr/bin/env python3
"""Replay the fast-exit cron log probe on a throwaway kind cluster (w4/m174).

The Docker harness (scripts/test_log_shipper.py) runs each production
loki.process block against fixed input; it cannot see what pod churn does to
loki.source.file. This replays the real thing: the GitOps-rendered Loki and
log-shipper (Alloy) charts on a single-node kind cluster, then N Jobs labelled
like a tenant App running a probe command (--probe: the m174 DoD's fast exit,
or a321's delayed prefix), then every Job pod's CRI file compared line by line
with what Loki holds for that pod.

--probe crashloop (w32/128) runs N pods labelled like a tenant App instead,
restarted in place as a Deployment's are, whose command prints a marker and
exits 3 twice, then stays up. The kubelet removes run 1's file once run 2
dies, a few seconds after it appeared, which is the crash a failed deploy
shows before `==> Exited with status 3`: Loki must hold all three runs for
every pod, and the replay checks run 1's file really was gone. --jobs is then
the pod count, at most 100 on the one node.

Every run also checks the log shipper's rights
(deploy/gitops/base/log-shipper-rbac.yaml): a platform pod's lines and Traefik's
access lines, the two kinds it reads through the API server instead of from
files, arrive as well, and its own log names no call the API server refused.

On 2026-10-18 it found Alloy v1.11.2 losing 4 of 800 lines and v1.11.3 none
(see deploy/log-shipper/Dockerfile). Run it before pinning a new bex-alloy
build or a chart bump; BEX_ALLOY_IMAGE replaces the pinned image, and a
locally built one is loaded into the cluster:

    BEX_ALLOY_IMAGE=bex-alloy:candidate scripts/log-shipper-kind-replay.py --jobs 160

The cluster has its own kubeconfig (never the caller's) and is deleted at the
end unless --keep. Exit status is non-zero when any line is missing.

Requires: kind, kubectl, helm, yq v4, docker.
"""
import argparse
import collections
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import time
import urllib.parse

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from test_log_shipper import render_chart, run  # noqa: E402

NAMESPACE = "tea-m174-replay"
NODE_IMAGE = "kindest/node:v1.36.1"  # as scripts/verify-egress-meter.sh
# Each probe is a command per run and the lines it writes:
#   fast — the m174 DoD (stdout, stdout, stderr, JSON stdout, stdout), exits at once;
#   delayed — a321's prefix, a 90-second wait, then a suffix.
PROBES = {
    "fast": ('echo ALPHA-{tag} one; echo BETA-{tag} two; echo "error: GAMMA-{tag} three" 1>&2; '
             'echo "{{\\"level\\":\\"warn\\",\\"msg\\":\\"DELTA-{tag}\\"}}"; echo 100%-{tag} under_score-{tag}', 5),
    "delayed": ('printf "begin-{tag}\\n"; sleep 90; printf "end-{tag}\\n"', 2),
    # crashloop — a restarted pod's run count, kept in an emptyDir that outlives
    # each run: runs 1 and 2 exit 3 at once, run 3 stays up.
    "crashloop": ('n=$(($(cat /probe/n 2>/dev/null || echo 0) + 1)); echo $n > /probe/n; '
                  'echo CRASH-{tag} run-$n; [ $n -ge 3 ] && exec sleep 3600; exit 3', 3),
}
CRASHLOOP_MAX_PODS = 100  # kubelet max-pods is 110, and the node runs Loki and Alloy
# Loki's default max_entries_limit_per_query; one query holds every run.
MAX_LOKI_ENTRIES = 5000
# What the shipper reads through the API: by the type Loki files the lines under,
# the pod's namespace and labels, as production's relabel rules select them, and
# the lines it writes.
API_TAILED = {
    "platform": ("dashboard", {}, [f"PLATFORM-{n}" for n in (1, 2, 3)]),
    "request": ("traefik", {"app.kubernetes.io/name": "traefik"},
                [json.dumps({"RequestHost": "api.bex.co", "RequestMethod": "GET", "RequestPath": f"/replay/{n}",
                             "DownstreamStatus": 200}) for n in (1, 2, 3)]),
}


class Cluster:
    def __init__(self, name, kubeconfig):
        self.name, self.kubeconfig, self.node = name, kubeconfig, f"{name}-control-plane"

    def kubectl(self, *args, **kwargs):
        return run("kubectl", "--kubeconfig", self.kubeconfig, *args, **kwargs)


def bring_up(cluster, tmp, image):
    cluster.kubectl("label", "node", cluster.node, "bex.co/pool=platform")  # Loki's pool
    cluster.kubectl("create", "namespace", "monitoring")
    # The shipper's rights: its chart makes none.
    cluster.kubectl("apply", "-f", "deploy/gitops/base/log-shipper-rbac.yaml")
    for rendered in (render_chart(tmp, "loki", "loki.yaml", "loki", "--set", "singleBinary.persistence.size=2Gi"),
                     render_chart(tmp, "alloy", "log-shipper.yaml", "log-shipper")):
        cluster.kubectl("apply", "-n", "monitoring", "-f", str(rendered))
    if image:
        # A locally built candidate has no registry to pull from.
        if subprocess.run(["docker", "image", "inspect", image], capture_output=True).returncode == 0:
            run("kind", "load", "docker-image", image, "--name", cluster.name)
        cluster.kubectl("-n", "monitoring", "set", "image", "ds/log-shipper", f"alloy={image}")
    cluster.kubectl("-n", "monitoring", "rollout", "status", "ds/log-shipper", "--timeout=300s")
    cluster.kubectl("-n", "monitoring", "rollout", "status", "statefulset/loki", "--timeout=300s")
    print(cluster.kubectl("-n", "monitoring", "exec", "ds/log-shipper", "-c", "alloy", "--",
                          "/bin/alloy", "--version").splitlines()[0])
    run("docker", "exec", cluster.node, "crictl", "pull", "docker.io/library/alpine:3")


def start_api_tailed(cluster):
    for kind, (namespace, labels, lines) in API_TAILED.items():
        cluster.kubectl("create", "namespace", namespace)
        cluster.kubectl("apply", "-f", "-", input=json.dumps({
            "apiVersion": "v1", "kind": "Pod",
            "metadata": {"name": f"replay-{kind}", "namespace": namespace, "labels": labels},
            "spec": {"terminationGracePeriodSeconds": 0, "containers": [{
                "name": "app", "image": "alpine:3", "imagePullPolicy": "IfNotPresent",
                "command": ["sh", "-c", "printf '%s\\n' \"$@\"; exec sleep infinity", "sh", *lines]}]}}))


def run_jobs(cluster, command, jobs, spacing):
    cluster.kubectl("create", "namespace", NAMESPACE)
    for i in range(1, jobs + 1):
        tag = f"r{i:04d}"
        job = {"apiVersion": "batch/v1", "kind": "Job",
               "metadata": {"name": f"run-{tag}", "namespace": NAMESPACE, "labels": {"app.bex.co/app": "replay-cron"}},
               "spec": {"backoffLimit": 0, "template": {
                   "metadata": {"labels": {"app.bex.co/app": "replay-cron"}},
                   "spec": {"restartPolicy": "Never", "containers": [{
                       "name": "app", "image": "alpine:3", "imagePullPolicy": "IfNotPresent",
                       "command": ["sh", "-c", command.format(tag=tag)]}]}}}}
        cluster.kubectl("apply", "-f", "-", input=json.dumps(job))
        if i < jobs:
            time.sleep(spacing)
    cluster.kubectl("-n", NAMESPACE, "wait", "--for=condition=complete", "job", "--all", "--timeout=600s")
    return {pod["metadata"]["name"]: [line.split(" ", 3)[3] for line in
                                      run("docker", "exec", cluster.node, "cat", run_file(pod, 0)).splitlines()]
            for pod in probe_pods(cluster)}


def run_crashloops(cluster, command, pods, spacing):
    """Crash-looping pods restarted in place; returns the lines each wrote:
    run 1's file is gone by now, so they are known from the command."""
    cluster.kubectl("create", "namespace", NAMESPACE)
    for i in range(1, pods + 1):
        tag = f"r{i:04d}"
        pod = {"apiVersion": "v1", "kind": "Pod",
               "metadata": {"name": f"crash-{tag}", "namespace": NAMESPACE, "labels": {"app.bex.co/app": "replay-web"}},
               "spec": {"restartPolicy": "Always", "volumes": [{"name": "probe", "emptyDir": {}}], "containers": [{
                   "name": "app", "image": "alpine:3", "imagePullPolicy": "IfNotPresent",
                   "command": ["sh", "-c", command.format(tag=tag)],
                   "volumeMounts": [{"name": "probe", "mountPath": "/probe"}]}]}}
        cluster.kubectl("apply", "-f", "-", input=json.dumps(pod))
        if i < pods:
            time.sleep(spacing)
    # Run 3 starts after the kubelet's first back-off (10 s).
    cluster.kubectl("-n", NAMESPACE, "wait", "--for=jsonpath={.status.containerStatuses[0].restartCount}=2",
                    "pod", "--all", "--timeout=600s")
    cluster.kubectl("-n", NAMESPACE, "wait", "--for=condition=Ready", "pod", "--all", "--timeout=120s")
    written = {}
    for pod in probe_pods(cluster):
        name = pod["metadata"]["name"]
        # The hazard itself: the kubelet already removed run 1's file.
        if subprocess.run(["docker", "exec", cluster.node, "test", "-e", run_file(pod, 0)]).returncode == 0:
            sys.exit(f"{name}: run 1's file is still on the node; the probe did not exercise the crash loop")
        written[name] = [f"CRASH-{name.removeprefix('crash-')} run-{n}" for n in (1, 2, 3)]
    return written


def probe_pods(cluster):
    return json.loads(cluster.kubectl("-n", NAMESPACE, "get", "pods", "-o", "json"))["items"]


def run_file(pod, restart):
    """The kubelet's CRI file for one run of the probe container."""
    return f"/var/log/pods/{NAMESPACE}_{pod['metadata']['name']}_{pod['metadata']['uid']}/app/{restart}.log"


def loki_lines(cluster, since, selector):
    """Every line Loki holds under the selector, by pod, read through the API
    server's service proxy (no port-forward to race)."""
    query = urllib.parse.urlencode({"query": selector, "limit": MAX_LOKI_ENTRIES,
                                    "direction": "forward", "start": int(since * 1e9), "end": int(time.time() * 1e9)})
    data = json.loads(cluster.kubectl(
        "get", "--raw", f"/api/v1/namespaces/monitoring/services/loki:3100/proxy/loki/api/v1/query_range?{query}"))
    by_pod = collections.defaultdict(list)
    for stream in data["data"]["result"]:
        by_pod[stream["stream"].get("pod")].extend(line for _, line in stream["values"])
    return by_pod


def wait_for(written, read, settle=120):
    """The lines read() still lacks of each list in written, and what it holds.
    A file is picked up on the shipper's next discovery pass and pushed in
    one-second batches: wait for every line, then judge what is still missing."""
    deadline = time.time() + settle
    while True:
        stored = read()
        missing = {name: [line for line in lines if line not in stored.get(name, [])] for name, lines in written.items()}
        if not any(missing.values()) or time.time() > deadline:
            return missing, stored
        time.sleep(5)


def compare(cluster, written, lines_per_run, jobs, since):
    missing, stored = wait_for(written, lambda: loki_lines(cluster, since, f'{{namespace="{NAMESPACE}"}}'))
    total = sum(len(lines) for lines in written.values())
    lost = sum(len(lines) for lines in missing.values())
    for name in sorted(written):
        if missing[name] or len(written[name]) != lines_per_run:
            print(f"{name}: wrote {len(written[name])}, Loki holds {len(stored.get(name, []))}, missing {missing[name]}")
    print(f"{len(written)} pods, {total} lines written, {lost} missing from Loki")
    return lost == 0 and len(written) == jobs and total == lines_per_run * jobs


def compare_api_tailed(cluster, since):
    """The API-read kinds arrived, and the API server refused the shipper nothing."""
    missing, _ = wait_for(
        {kind: lines for kind, (_, _, lines) in API_TAILED.items()},
        # A request line's stream has no pod label: take every stream of its type.
        # Alloy's API tailer keeps each line's newline.
        lambda: {kind: [line.rstrip("\n") for lines in loki_lines(cluster, since, f'{{type="{kind}"}}').values() for line in lines]
                 for kind in API_TAILED})
    for kind, lines in missing.items():
        print(f"type={kind}: wrote {len(API_TAILED[kind][2])}, missing {lines}")
    refused = [line for line in cluster.kubectl("-n", "monitoring", "logs", "ds/log-shipper", "-c", "alloy", "--tail=-1").splitlines()
               if "forbidden" in line.lower()]
    print(f"{len(refused)} calls refused by the API server", *refused[:5], sep="\n  ")
    return not any(missing.values()) and not refused


def main():
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--probe", choices=PROBES, default="fast")
    parser.add_argument("--jobs", type=int, default=160)
    parser.add_argument("--spacing", type=float, default=5, help="seconds between Job creations")
    parser.add_argument("--name", default="bex-log-replay")
    parser.add_argument("--keep", action="store_true", help="leave the cluster up afterwards")
    args = parser.parse_args()
    command, lines_per_run = PROBES[args.probe]
    if args.jobs * lines_per_run > MAX_LOKI_ENTRIES:
        parser.error(f"--jobs is at most {MAX_LOKI_ENTRIES // lines_per_run}: one Loki query holds every line")
    if args.probe == "crashloop" and args.jobs > CRASHLOOP_MAX_PODS:
        parser.error(f"--jobs is at most {CRASHLOOP_MAX_PODS} with --probe crashloop: its pods stay up on one node")
    if args.name in run("kind", "get", "clusters").splitlines():
        parser.error(f"kind cluster {args.name} already exists; pick another --name or delete it")
    with tempfile.TemporaryDirectory() as tmp:
        tmp = pathlib.Path(tmp)
        kubeconfig = str(pathlib.Path.cwd() / f".{args.name}.kubeconfig") if args.keep else str(tmp / "kubeconfig")
        cluster = Cluster(args.name, kubeconfig)
        run("kind", "create", "cluster", "--name", args.name, "--image", NODE_IMAGE, "--kubeconfig", kubeconfig, "--wait", "180s")
        try:
            bring_up(cluster, tmp, os.environ.get("BEX_ALLOY_IMAGE"))
            since = time.time() - 60
            start_api_tailed(cluster)
            workload = run_crashloops if args.probe == "crashloop" else run_jobs
            written = workload(cluster, command, args.jobs, args.spacing)
            ok = compare(cluster, written, lines_per_run, args.jobs, since)
            ok = compare_api_tailed(cluster, since) and ok
        finally:
            if args.keep:
                print(f"kept: kubectl --kubeconfig {kubeconfig} …; remove with "
                      f"kind delete cluster --name {args.name} && rm {kubeconfig}")
            else:
                subprocess.run(["kind", "delete", "cluster", "--name", args.name, "--kubeconfig", kubeconfig],
                               capture_output=True)
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
