#!/usr/bin/env python3
# Copyright 2026.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
"""cx_return.py — move a pool off its cpx fallback once Hetzner creates its cx type again.

  python3 cx_return.py [plan] [--pretend-fallback POOL] [--pairs-from OVERLAY]...   # GETs only
  python3 cx_return.py run                                # what the cx-return CronJob runs daily
  python3 cx_return.py fallback POOL                      # a person, during a cx stock-out
  python3 cx_return.py clear POOL                         # a person, after a hand-off

docs/ADR053 § Fallback. Git names each pool's cx template (scripts/clusterapi-
validate.sh holds it), and a cpx fallback is a template whose bex.co/returns-to
annotation names that cx template. During a stock-out a person moves the pool
onto its fallback in the cluster (`fallback`), and scripts/ops/capi-apply.sh
keeps that choice when the overlay is applied. `run` moves it back, one pool at
a time, workers before the control plane:

  1. Nothing new starts while a pool's Machines run a template other than the
     one it names. The run retries the Machines Hetzner refused a server for, as
     scripts/ops/wait-capi-rollout.sh does, until the pool converges or the run
     ends. A pool rolling onto cx that Hetzner refuses goes back to its
     fallback only when it has no Ready node, or the control plane has fewer
     than three healthy etcd members.
  2. A pool on its fallback is probed with a real create, every 24 hours: one
     server of the cx type in fsn1, IPv6 only, no placement group, not
     started, deleted by id at once and confirmed gone with a 404.
  3. Right after a probe is created, the pool's infrastructureRef moves to the
     cx template; the KubeadmControlPlane replaces one member at a time.
  4. After seven refusals in a row the pool is handed to the user: it is not
     probed again until `clear`, and every run exits 3, so the CronJob's last
     success goes stale and CxReturnNeedsYou fires.

The probe history is the cx-return-history ConfigMap in bex-capi, one JSON
value per pool. Talks to the API server with the pod's service account in the
cluster, and with kubectl (KUBECONFIG) elsewhere; to Hetzner with HCLOUD_TOKEN, or
the file HCLOUD_TOKEN_FILE names.
Exits 0 when done, 1 on an error, 2 on a usage error, 3 when a pool waits for
the user.
"""

from __future__ import annotations

import argparse
import dataclasses
import datetime as dt
import json
import os
import ssl
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from typing import Callable, Dict, List, Optional, Tuple

NAMESPACE = "bex-capi"
CONTROL_PLANE = "bex-control-plane"
RETURNS_TO = "bex.co/returns-to"
CLONED_FROM = "cluster.x-k8s.io/cloned-from-name"
HISTORY = "cx-return-history"
PROBE_LABEL = "bex.co/stock-probe"
PROBE_LOCATION = "fsn1"
PROBE_IMAGE = "ubuntu-24.04"
# The HetznerCluster's SSH key (spec.sshKeys.hcloud): with a key, Hetzner
# generates no root password for the probe server.
PROBE_SSH_KEY = "bex"
PROBE_EVERY = dt.timedelta(hours=24)
# A CronJob starts up to this much later on one day than the next.
EARLY = dt.timedelta(hours=2)
HAND_OFF_AFTER = 7
DELETE_WAIT = 120
ROLL_WAIT = 50 * 60
ROLL_POLL = 60
REFUSED = "ServerCreateFailedIrrecoverableError"

KCPS = f"/apis/controlplane.cluster.x-k8s.io/v1beta2/namespaces/{NAMESPACE}/kubeadmcontrolplanes"
MDS = f"/apis/cluster.x-k8s.io/v1beta2/namespaces/{NAMESPACE}/machinedeployments"
MACHINES = f"/apis/cluster.x-k8s.io/v1beta2/namespaces/{NAMESPACE}/machines"
HCLOUD_MACHINES = f"/apis/infrastructure.cluster.x-k8s.io/v1beta1/namespaces/{NAMESPACE}/hcloudmachines"
TEMPLATES = f"/apis/infrastructure.cluster.x-k8s.io/v1beta1/namespaces/{NAMESPACE}/hcloudmachinetemplates"
CONFIGMAPS = f"/api/v1/namespaces/{NAMESPACE}/configmaps"


class Failure(Exception):
    """An error that ends the run: never a refusal."""


# ── The state the decision reads ────────────────────────────────────────────


@dataclasses.dataclass(frozen=True)
class Template:
    name: str
    type: str
    returns_to: Optional[str] = None


@dataclasses.dataclass(frozen=True)
class Machine:
    name: str
    template: str
    ready: bool = True
    refused: bool = False
    etcd_healthy: bool = False


@dataclasses.dataclass(frozen=True)
class Pool:
    name: str
    template: str
    machines: Tuple[Machine, ...] = ()
    control_plane: bool = False

    def rolling(self) -> bool:
        """A Machine runs another template. One whose HCloudMachine does not
        exist yet is being made from the template the pool names."""
        return any(m.template and m.template != self.template for m in self.machines)

    def short(self) -> bool:
        """No Ready node, or for the control plane fewer than three healthy etcd members."""
        if self.control_plane:
            return sum(m.etcd_healthy for m in self.machines) < 3
        return not any(m.ready for m in self.machines)


@dataclasses.dataclass(frozen=True)
class Cluster:
    pools: Dict[str, Pool]
    templates: Dict[str, Template]

    def fallback_of(self, cx: str) -> Optional[str]:
        names = [t.name for t in self.templates.values() if t.returns_to == cx]
        return names[0] if len(names) == 1 else None

    def target_of(self, pool: Pool) -> Optional[Template]:
        """The cx template a pool on its fallback returns to, or None."""
        template = self.templates.get(pool.template)
        if template is None or template.returns_to is None:
            return None
        return self.templates.get(template.returns_to)

    def ordered(self) -> List[Pool]:
        """Worker pools by name, then the control plane."""
        return sorted(self.pools.values(), key=lambda p: (p.control_plane, p.name))


@dataclasses.dataclass(frozen=True)
class Record:
    refusals: Tuple[dt.datetime, ...] = ()
    handed_off: Optional[dt.datetime] = None


History = Dict[str, Record]


# ── The steps ───────────────────────────────────────────────────────────────


@dataclasses.dataclass(frozen=True)
class Idle:
    held: Tuple[str, ...] = ()

    def describe(self) -> str:
        if self.held:
            return f"nothing to do: {', '.join(self.held)} waits for the user (cx_return.py clear POOL)"
        return "nothing to do: no pool runs a fallback"


@dataclasses.dataclass(frozen=True)
class NotDue:
    pool: str
    at: dt.datetime

    def describe(self) -> str:
        return f"{self.pool}: the next probe is due at {iso(self.at)}"


@dataclasses.dataclass(frozen=True)
class WaitRoll:
    pool: str
    reason: str

    def describe(self) -> str:
        return f"{self.pool}: wait for its roll ({self.reason}); nothing new starts"


@dataclasses.dataclass(frozen=True)
class Probe:
    pool: str
    server_type: str
    fallback: str
    target: str

    def describe(self) -> str:
        return f"{self.pool}: probe {self.server_type} in {PROBE_LOCATION}; if Hetzner creates it, move {self.fallback} -> {self.target}"


@dataclasses.dataclass(frozen=True)
class Move:
    """A pool's infrastructureRef moves from one template to another: back to cx
    after a probe was created, or to the fallback by a person or mid-roll."""

    pool: str
    old: str
    new: str
    reason: str

    def describe(self) -> str:
        return f"{self.pool}: move {self.old} -> {self.new} ({self.reason})"


@dataclasses.dataclass(frozen=True)
class HandOff:
    pool: str
    refusals: Tuple[dt.datetime, ...]

    def describe(self) -> str:
        dates = ", ".join(iso(at) for at in self.refusals)
        return (f"{self.pool}: Hetzner refused its cx type {len(self.refusals)} times in a row ({dates}); "
                "the move back is the user's, and the pool is not probed again until `cx_return.py clear "
                f"{self.pool}` (docs/ADR053 § Fallback)")


# ── The decision (pure) ─────────────────────────────────────────────────────


def decide(cluster: Cluster, history: History, now: dt.datetime):
    """The one next step, from the cluster, the probe history and the time."""
    pools = cluster.ordered()
    for pool in pools:
        if not pool.rolling():
            continue
        fallback = cluster.fallback_of(pool.template)
        if fallback and any(m.refused for m in pool.machines) and pool.short():
            why = "fewer than three healthy etcd members" if pool.control_plane else "no Ready node"
            cx = cluster.templates.get(pool.template)
            return Move(pool.name, pool.template, fallback,
                        f"Hetzner refused {cx.type if cx else pool.template} mid-roll and the pool has {why}")
        return WaitRoll(pool.name, f"its Machines do not all run {pool.template}")
    held, not_due = [], []
    for pool in pools:
        target = cluster.target_of(pool)
        if target is None:
            continue
        record = history.get(pool.name, Record())
        if record.handed_off:
            held.append(pool.name)
            continue
        if record.refusals and now < record.refusals[-1] + PROBE_EVERY - EARLY:
            not_due.append((record.refusals[-1] + PROBE_EVERY, pool.name))
            continue
        return Probe(pool.name, target.type, pool.template, target.name)
    if not_due:
        at, name = min(not_due)
        return NotDue(name, at)
    return Idle(tuple(held))


def after_probe(step: Probe, created: bool, history: History, now: dt.datetime):
    """The step a probe's outcome leads to, and the history it leaves."""
    history = dict(history)
    if created:
        history.pop(step.pool, None)
        return Move(step.pool, step.fallback, step.target, f"a probe {step.server_type} was created"), history
    refusals = history.get(step.pool, Record()).refusals + (now,)
    if len(refusals) >= HAND_OFF_AFTER:
        history[step.pool] = Record(refusals, now)
        return HandOff(step.pool, refusals), history
    history[step.pool] = Record(refusals)
    return NotDue(step.pool, now + PROBE_EVERY), history


def prune(cluster: Cluster, history: History) -> History:
    """Only a pool on its fallback keeps a history: one back on cx, by the
    watcher or by hand, starts afresh at its next stock-out."""
    return {name: record for name, record in history.items()
            if name in cluster.pools and cluster.target_of(cluster.pools[name]) is not None}


def with_pairs(cluster: Cluster, pairs: Dict[str, str]) -> Cluster:
    """The cluster with git's pairs on the templates that carry none yet: an
    overlay's annotation reaches a live template only when the overlay is
    applied (sandbox-pool.yaml by hand). For `plan` alone."""
    templates = {name: dataclasses.replace(t, returns_to=t.returns_to or pairs.get(name))
                 for name, t in cluster.templates.items()}
    return dataclasses.replace(cluster, templates=templates)


def overlay_pairs(path: str) -> Dict[str, str]:
    """fallback -> cx template, from an overlay's HCloudMachineTemplates (PyYAML)."""
    import yaml  # a person's run only: the CronJob reads the pairs from the cluster

    with open(path, encoding="utf-8") as f:
        docs = [d for d in yaml.safe_load_all(f) if isinstance(d, dict)]
    return {d["metadata"]["name"]: d["metadata"]["annotations"][RETURNS_TO] for d in docs
            if d.get("kind") == "HCloudMachineTemplate" and RETURNS_TO in (d["metadata"].get("annotations") or {})}


def pretend_fallback(cluster: Cluster, name: str) -> Cluster:
    """The cluster as if the pool ran its fallback, settled: for `plan` alone."""
    pool = cluster.pools.get(name)
    fallback = cluster.fallback_of(pool.template) if pool else None
    if fallback is None:
        raise Failure(f"{name} names no template whose {RETURNS_TO} names its own")
    machines = tuple(dataclasses.replace(m, template=fallback) for m in pool.machines)
    pools = dict(cluster.pools)
    pools[name] = dataclasses.replace(pool, template=fallback, machines=machines)
    return dataclasses.replace(cluster, pools=pools)


# ── Time ────────────────────────────────────────────────────────────────────


def iso(at: dt.datetime) -> str:
    return at.astimezone(dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def parse_iso(text: str) -> dt.datetime:
    return dt.datetime.strptime(text, "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=dt.timezone.utc)


def utcnow() -> dt.datetime:
    return dt.datetime.now(dt.timezone.utc).replace(microsecond=0)


# ── The cluster ─────────────────────────────────────────────────────────────


class InClusterKube:
    """The API server, as the pod's service account."""

    SA = "/var/run/secrets/kubernetes.io/serviceaccount"

    def __init__(self, timeout: int = 30):
        host, port = os.environ["KUBERNETES_SERVICE_HOST"], os.environ.get("KUBERNETES_SERVICE_PORT", "443")
        self.base = f"https://{host}:{port}"
        self.context = ssl.create_default_context(cafile=f"{self.SA}/ca.crt")
        self.timeout = timeout

    def request(self, method: str, path: str, body: Optional[dict] = None):
        # Read each time: the kubelet rotates the projected token.
        with open(f"{self.SA}/token", encoding="utf-8") as f:
            token = f.read().strip()
        return _https(method, self.base + path, token, body, self.timeout, self.context)


class KubectlKube:
    """The API server through kubectl and its KUBECONFIG, for a person's run."""

    VERBS = {"GET": "get", "PUT": "replace", "POST": "create", "DELETE": "delete"}

    def request(self, method: str, path: str, body: Optional[dict] = None):
        args = ["kubectl", self.VERBS[method], "--raw", path]
        if body is not None:
            args += ["-f", "-"]
        done = subprocess.run(args, input=json.dumps(body) if body is not None else None,
                              capture_output=True, text=True, timeout=120)
        if done.returncode == 0:
            return 200, _json_or_text(done.stdout.encode())
        if "(NotFound)" in done.stderr:
            return 404, done.stderr
        if "(Conflict)" in done.stderr:
            return 409, done.stderr
        raise Failure(f"kubectl {self.VERBS[method]} --raw {path}: {done.stderr.strip()}")


def _https(method: str, url: str, token: str, body: Optional[dict], timeout: int,
           context: Optional[ssl.SSLContext] = None):
    """(status, JSON or text body); a transport error is a Failure, an HTTP error an answer."""
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(url, data=data, method=method, headers={
        "Authorization": f"Bearer {token}", "Accept": "application/json", "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=timeout, context=context) as resp:
            return resp.status, _json_or_text(resp.read())
    except urllib.error.HTTPError as err:
        return err.code, _json_or_text(err.read())
    except (urllib.error.URLError, OSError) as err:
        raise Failure(f"{method} {url.split('?')[0]}: {err}") from err


def _json_or_text(raw: bytes):
    try:
        return json.loads(raw or b"null")
    except ValueError:
        return raw.decode(errors="replace")


def api_get(kube, path: str):
    status, body = kube.request("GET", path)
    if status == 404:
        return None
    if status != 200:
        raise Failure(f"GET {path} answered {status}: {body}")
    return body


def _true(obj: dict, kind: str) -> bool:
    return any(c.get("type") == kind and c.get("status") == "True"
               for c in obj.get("status", {}).get("conditions") or [])


def read_cluster(kube) -> Cluster:
    """The pools, their Machines and the templates, as the API server has them."""
    templates = {}
    for t in api_get(kube, TEMPLATES)["items"]:
        meta = t["metadata"]
        templates[meta["name"]] = Template(meta["name"], t["spec"]["template"]["spec"].get("type", ""),
                                           (meta.get("annotations") or {}).get(RETURNS_TO))
    infra = {}
    for h in api_get(kube, HCLOUD_MACHINES)["items"]:
        refused = any(c.get("reason") == REFUSED for c in h.get("status", {}).get("conditions") or [])
        infra[h["metadata"]["name"]] = ((h["metadata"].get("annotations") or {}).get(CLONED_FROM, ""),
                                        refused and not h["spec"].get("providerID"))
    members: Dict[str, List[Machine]] = {}
    for m in api_get(kube, MACHINES)["items"]:
        labels = m["metadata"].get("labels") or {}
        pool = labels.get("cluster.x-k8s.io/deployment-name") or labels.get("cluster.x-k8s.io/control-plane-name")
        if not pool:
            continue
        template, refused = infra.get(m["spec"]["infrastructureRef"]["name"], ("", False))
        members.setdefault(pool, []).append(Machine(m["metadata"]["name"], template, _true(m, "NodeReady"),
                                                    refused, _true(m, "EtcdMemberHealthy")))
    pools = {}
    for md in api_get(kube, MDS)["items"]:
        name = md["metadata"]["name"]
        pools[name] = Pool(name, md["spec"]["template"]["spec"]["infrastructureRef"]["name"],
                           tuple(members.get(name, ())))
    kcp = api_get(kube, f"{KCPS}/{CONTROL_PLANE}")
    if kcp is not None:
        pools[CONTROL_PLANE] = Pool(CONTROL_PLANE, kcp["spec"]["machineTemplate"]["spec"]["infrastructureRef"]["name"],
                                    tuple(members.get(CONTROL_PLANE, ())), control_plane=True)
    return Cluster(pools, templates)


def _ref(obj: dict, control_plane: bool) -> dict:
    spec = obj["spec"]["machineTemplate"] if control_plane else obj["spec"]["template"]
    return spec["spec"]["infrastructureRef"]


def move(kube, cluster: Cluster, step: Move) -> None:
    """Point the pool at step.new, only if it still names step.old: a replace,
    so a change made since the read conflicts instead of being overwritten."""
    if step.new not in cluster.templates:
        raise Failure(f"{step.pool}: HCloudMachineTemplate {step.new} is not in the cluster")
    control_plane = cluster.pools[step.pool].control_plane
    path = f"{KCPS}/{step.pool}" if control_plane else f"{MDS}/{step.pool}"
    obj = api_get(kube, path)
    if obj is None or _ref(obj, control_plane)["name"] != step.old:
        raise Failure(f"{step.pool} no longer names {step.old}: left as it is")
    _ref(obj, control_plane)["name"] = step.new
    status, body = kube.request("PUT", path, obj)
    if status != 200:
        raise Failure(f"PUT {path} answered {status}: {body}")


def retry_refused(kube, pool: Pool, now: dt.datetime, log: Callable[[str], None]) -> int:
    """Delete the pool's Machines whose server Hetzner refused, so their
    MachineSet or KubeadmControlPlane creates them again: CAPH never retries one
    (scripts/ops/wait-capi-rollout.sh)."""
    retried = 0
    for machine in pool.machines:
        if not machine.refused:
            continue
        obj = api_get(kube, f"{MACHINES}/{machine.name}")
        if obj is None or obj["metadata"].get("deletionTimestamp") or obj["spec"].get("providerID"):
            continue
        owners = {o.get("kind") for o in obj["metadata"].get("ownerReferences") or []}
        created = parse_iso(obj["metadata"]["creationTimestamp"])
        if not owners & {"MachineSet", "KubeadmControlPlane"} or now - created < dt.timedelta(seconds=ROLL_POLL):
            continue
        status, body = kube.request("DELETE", f"{MACHINES}/{machine.name}")
        if status not in (200, 202, 404):
            raise Failure(f"DELETE Machine {machine.name} answered {status}: {body}")
        log(f"{pool.name}: Hetzner refused a server for Machine {machine.name}; deleted it so its owner retries")
        retried += 1
    return retried


def read_history(kube) -> Tuple[History, Optional[dict]]:
    obj = api_get(kube, f"{CONFIGMAPS}/{HISTORY}")
    history = {}
    for pool, text in ((obj or {}).get("data") or {}).items():
        value = json.loads(text)
        history[pool] = Record(tuple(parse_iso(t) for t in value.get("refusals", [])),
                               parse_iso(value["handed_off"]) if value.get("handed_off") else None)
    return history, obj


def write_history(kube, history: History, existing: Optional[dict]) -> Optional[dict]:
    """Replace the ConfigMap's data with history; returns the stored object."""
    data = {pool: json.dumps({"refusals": [iso(t) for t in r.refusals],
                              "handed_off": iso(r.handed_off) if r.handed_off else None}, sort_keys=True)
            for pool, r in sorted(history.items())}
    if existing is None:
        if not data:
            return None
        body = {"apiVersion": "v1", "kind": "ConfigMap",
                "metadata": {"name": HISTORY, "namespace": NAMESPACE}, "data": data}
        status, stored = kube.request("POST", CONFIGMAPS, body)
    else:
        body = dict(existing, data=data)
        status, stored = kube.request("PUT", f"{CONFIGMAPS}/{HISTORY}", body)
    if status not in (200, 201):
        raise Failure(f"writing ConfigMap {HISTORY} answered {status}: {stored}")
    return stored


# ── Hetzner ─────────────────────────────────────────────────────────────────


class Hetzner:
    def __init__(self, token: str, endpoint: str = "https://api.hetzner.cloud/v1", timeout: int = 30):
        self.token, self.endpoint, self.timeout = token, endpoint.rstrip("/"), timeout

    def request(self, method: str, path: str, body: Optional[dict] = None):
        return _https(method, self.endpoint + path, self.token, body, self.timeout)


def probe_request(server_type: str, now: dt.datetime) -> dict:
    """One server of the type in fsn1 that takes no Primary IPv4, joins no
    placement group and never starts (docs/ADR053 § Fallback, Moving back to cx)."""
    return {
        "name": f"bex-stock-probe-{server_type}-{now.strftime('%Y%m%dt%H%M%Sz')}",
        "server_type": server_type,
        "image": PROBE_IMAGE,
        "location": PROBE_LOCATION,
        "start_after_create": False,
        "ssh_keys": [PROBE_SSH_KEY],
        "labels": {PROBE_LABEL: "true"},
        "public_net": {"enable_ipv4": False, "enable_ipv6": True},
    }


@dataclasses.dataclass(frozen=True)
class ProbeResult:
    created: bool
    name: str
    at: dt.datetime
    server_id: Optional[int] = None
    gone_at: Optional[dt.datetime] = None
    message: str = ""


def _error(body) -> Tuple[str, str]:
    error = body.get("error", {}) if isinstance(body, dict) else {}
    return error.get("code", ""), error.get("message", str(body)[:200])


def delete_server(api, server_id: int, clock, sleep, wait: int = DELETE_WAIT) -> dt.datetime:
    """Delete a probe server by id and return when GET answers 404."""
    status, body = api.request("DELETE", f"/servers/{server_id}")
    if status not in (200, 201, 204, 404):
        raise Failure(f"DELETE /servers/{server_id} answered {status} {_error(body)}: delete it by hand")
    deadline = clock() + dt.timedelta(seconds=wait)
    while True:
        status, body = api.request("GET", f"/servers/{server_id}")
        if status == 404:
            return clock()
        if status != 200:
            raise Failure(f"GET /servers/{server_id} answered {status} {_error(body)}")
        if clock() >= deadline:
            raise Failure(f"probe server {server_id} still exists {wait} s after its delete: delete it by hand")
        sleep(2)


def leftover_probes(api) -> List[dict]:
    selector = urllib.parse.quote(f"{PROBE_LABEL}=true")
    status, body = api.request("GET", f"/servers?label_selector={selector}&per_page=50")
    if status != 200:
        raise Failure(f"GET /servers?label_selector={PROBE_LABEL}=true answered {status} {_error(body)}")
    return body.get("servers", [])


def probe(api, server_type: str, clock, sleep) -> ProbeResult:
    """A real create: created (and deleted, 404 confirmed), refused with
    412 resource_unavailable, or a Failure for anything else."""
    now = clock()
    body = probe_request(server_type, now)
    status, answer = api.request("POST", "/servers", body)
    if status == 201:
        server_id = answer["server"]["id"]
        return ProbeResult(True, body["name"], now, server_id, delete_server(api, server_id, clock, sleep))
    code, message = _error(answer)
    if status == 412 and code == "resource_unavailable":
        return ProbeResult(False, body["name"], now, message=message)
    raise Failure(f"POST /servers for a {server_type} probe answered {status} {code}: {message} (not a refusal)")


# ── The commands ────────────────────────────────────────────────────────────


class Runner:
    def __init__(self, kube, hetzner=None, clock=utcnow, sleep=time.sleep, out=print):
        self.kube, self.hetzner, self.clock, self.sleep, self.out = kube, hetzner, clock, sleep, out

    def _summary(self, cluster: Cluster) -> None:
        for pool in cluster.ordered():
            template = cluster.templates.get(pool.template)
            target = cluster.target_of(pool)
            if target:
                where = f"on its fallback, returns to {target.name} ({target.type})"
            else:
                where = "on cx" if template and template.type.startswith("cx") else "off cx by design"
            ready = sum(m.ready for m in pool.machines)
            self.out(f"  {pool.name}: {pool.template} ({template.type if template else '?'}), {where}; "
                     f"{ready}/{len(pool.machines)} Machines Ready")

    def plan(self, pretend: Optional[str] = None, pairs: Optional[Dict[str, str]] = None) -> int:
        cluster = read_cluster(self.kube)
        if pairs:
            cluster = with_pairs(cluster, pairs)
        history, _ = read_history(self.kube)
        if pretend:
            cluster = pretend_fallback(cluster, pretend)
            self.out(f"pretending {pretend} runs {cluster.pools[pretend].template}, settled (plan only)")
        history = prune(cluster, history)
        self._summary(cluster)
        if self.hetzner is not None:
            names = [s.get("name") for s in leftover_probes(self.hetzner)]
            self.out(f"leftover probe servers: {', '.join(names) if names else 'none'}")
        step = decide(cluster, history, self.clock())
        self.out(f"next: {step.describe()}")
        if isinstance(step, Probe):
            request = probe_request(step.server_type, self.clock())
            self.out(f"would send: POST /servers {json.dumps(request, sort_keys=True)}")
            control_plane = cluster.pools[step.pool].control_plane
            field = "spec.machineTemplate.spec.infrastructureRef.name" if control_plane \
                else "spec.template.spec.infrastructureRef.name"
            kind = "KubeadmControlPlane" if control_plane else "MachineDeployment"
            self.out(f"if created: would set {kind} {step.pool} {field}: {step.fallback} -> {step.target}")
            refusals = len(history.get(step.pool, Record()).refusals) + 1
            self.out(f"if refused: refusal {refusals} of {HAND_OFF_AFTER}"
                     + (", and the pool goes to the user" if refusals >= HAND_OFF_AFTER
                        else f", next probe at {iso(self.clock() + PROBE_EVERY)}"))
        elif isinstance(step, Move):
            self.out(f"would set {step.pool}'s infrastructureRef: {step.old} -> {step.new}")
        return 0

    def run(self) -> int:
        if self.hetzner is None:
            raise Failure("HCLOUD_TOKEN is unset")
        for server in leftover_probes(self.hetzner):
            self.out(f"deleting leftover probe server {server.get('name')} ({server['id']})")
            delete_server(self.hetzner, server["id"], self.clock, self.sleep)
        cluster = read_cluster(self.kube)
        stored_history, stored = read_history(self.kube)
        history = prune(cluster, stored_history)
        if history != stored_history:
            stored = write_history(self.kube, history, stored)
        while True:
            step = decide(cluster, history, self.clock())
            self.out(f"next: {step.describe()}")
            if isinstance(step, Probe):
                result = probe(self.hetzner, step.server_type, self.clock, self.sleep)
                if result.created:
                    self.out(f"probe {result.name} (server {result.server_id}) created at {iso(result.at)}, "
                             f"gone (404) at {iso(result.gone_at)}")
                else:
                    self.out(f"probe {result.name} refused at {iso(result.at)}: {result.message}")
                step, history = after_probe(step, result.created, history, result.at)
                stored = write_history(self.kube, history, stored)
                self.out(f"then: {step.describe()}")
                if not isinstance(step, Move):
                    continue  # a refused probe starts no move: the next pool may be due
            if isinstance(step, Move):
                move(self.kube, cluster, step)
                self.out(f"{step.pool} now names {step.new}")
                self.wait_roll(step.pool)
            elif isinstance(step, WaitRoll):
                self.wait_roll(step.pool)
            break
        held = sorted(name for name, record in history.items() if record.handed_off)
        if held:
            self.out(f"waiting for the user: {', '.join(held)}")
            return 3
        return 0

    def wait_roll(self, name: str) -> None:
        """Retry refused Machines until the pool converges or ROLL_WAIT passes;
        the next run waits again (docs/ADR053 § Fallback step 3)."""
        deadline = self.clock() + dt.timedelta(seconds=ROLL_WAIT)
        while True:
            pool = read_cluster(self.kube).pools[name]
            if not pool.rolling():
                self.out(f"{name}: every Machine runs {pool.template}")
                return
            retry_refused(self.kube, pool, self.clock(), self.out)
            if self.clock() >= deadline:
                self.out(f"{name}: still rolling after {ROLL_WAIT // 60} minutes; the next run waits again")
                return
            self.sleep(ROLL_POLL)

    def fallback(self, name: str) -> int:
        cluster = read_cluster(self.kube)
        pool = cluster.pools.get(name)
        if pool is None:
            raise Failure(f"no pool named {name}")
        target = cluster.fallback_of(pool.template)
        if target is None:
            raise Failure(f"{name} runs {pool.template}, which no template's {RETURNS_TO} names in the cluster: "
                          "add its fallback to the overlay and apply it first (docs/ADR053 § Fallback step 1)")
        step = Move(name, pool.template, target, "a person moved it during a stock-out")
        move(self.kube, cluster, step)
        history, stored = read_history(self.kube)
        if name in history:
            write_history(self.kube, {k: v for k, v in history.items() if k != name}, stored)
        self.out(f"{step.describe()}; the cx-return CronJob probes for {cluster.templates[pool.template].type} daily")
        return 0

    def clear(self, name: str) -> int:
        history, stored = read_history(self.kube)
        if name not in history:
            self.out(f"{name} has no probe history")
            return 0
        write_history(self.kube, {k: v for k, v in history.items() if k != name}, stored)
        self.out(f"{name}: history cleared; the next run probes it")
        return 0


def main(argv: List[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = parser.add_subparsers(dest="command")
    plan = sub.add_parser("plan", help="print the next step; send and write nothing")
    plan.add_argument("--pretend-fallback", metavar="POOL",
                      help="treat POOL as settled on its fallback, to show the probe and the move")
    plan.add_argument("--pairs-from", metavar="OVERLAY", action="append", default=[],
                      help="also read the fallback pairs from this overlay file, before it is applied")
    sub.add_parser("run", help="probe, move and record, as the CronJob does")
    for name in ("fallback", "clear"):
        sub.add_parser(name).add_argument("pool")
    args = parser.parse_args(argv)
    in_cluster = os.environ.get("KUBERNETES_SERVICE_HOST") and os.path.exists(f"{InClusterKube.SA}/token")
    kube = InClusterKube() if in_cluster else KubectlKube()
    token = os.environ.get("HCLOUD_TOKEN", "")
    if not token and os.environ.get("HCLOUD_TOKEN_FILE"):
        with open(os.environ["HCLOUD_TOKEN_FILE"], encoding="utf-8") as f:
            token = f.read().strip()
    runner = Runner(kube, Hetzner(token) if token else None)
    try:
        if args.command == "run":
            return runner.run()
        if args.command == "fallback":
            return runner.fallback(args.pool)
        if args.command == "clear":
            return runner.clear(args.pool)
        pairs: Dict[str, str] = {}
        for path in getattr(args, "pairs_from", []):
            pairs.update(overlay_pairs(path))
        return runner.plan(getattr(args, "pretend_fallback", None), pairs)
    except Failure as err:
        print(f"cx-return: {err}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
