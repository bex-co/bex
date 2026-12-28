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
"""Tests for the cx-return CronJob's watcher (deploy/gitops/charts/cx-return/cx_return.py,
w22/m1235): its decision, its Hetzner probe and its reads and writes of the
cluster, against a fake API server and a fake Hetzner."""

from __future__ import annotations

import copy
import datetime as dt
import importlib.util
import json
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

ROOT = Path(__file__).resolve().parent.parent
_spec = importlib.util.spec_from_file_location("cx_return", ROOT / "deploy/gitops/charts/cx-return/cx_return.py")
cx = importlib.util.module_from_spec(_spec)
sys.modules["cx_return"] = cx
_spec.loader.exec_module(cx)

T0 = dt.datetime(2026, 12, 28, 3, 0, tzinfo=dt.timezone.utc)
HOUR = dt.timedelta(hours=1)

SANDBOX_CX, SANDBOX_FB = "bex-sandbox-k135-cx53-ipv4", "bex-sandbox-k135-cpx42-ipv4"
CP_CX, CP_FB = "bex-control-plane-k135", "bex-control-plane-cpx32-k135"
LG_CX, LG_FB = "bex-tenant-lg-k135-cx43", "bex-tenant-lg-k135-cpx42"
TEMPLATES = {
    SANDBOX_CX: cx.Template(SANDBOX_CX, "cx53"), SANDBOX_FB: cx.Template(SANDBOX_FB, "cpx42", SANDBOX_CX),
    CP_CX: cx.Template(CP_CX, "cx33"), CP_FB: cx.Template(CP_FB, "cpx32", CP_CX),
    LG_CX: cx.Template(LG_CX, "cx43"), LG_FB: cx.Template(LG_FB, "cpx42", LG_CX),
}


def pool(name, template, n=1, control_plane=False, **machine):
    machines = tuple(cx.Machine(f"{name}-{i}", machine.pop("on", template), etcd_healthy=control_plane, **machine)
                     for i in range(n))
    return cx.Pool(name, template, machines, control_plane)


def cluster(*pools):
    return cx.Cluster({p.name: p for p in pools}, TEMPLATES)


def settled(sandbox=SANDBOX_CX, cp=CP_CX, lg=LG_CX):
    return cluster(pool("bex-sandbox", sandbox), pool("bex-control-plane", cp, 3, control_plane=True),
                   pool("bex-tenant-lg", lg))


class Decision(unittest.TestCase):
    def test_every_pool_on_cx_is_idle(self):
        self.assertEqual(cx.decide(settled(), {}, T0), cx.Idle())

    def test_a_pool_on_its_fallback_is_probed_for_its_cx_type(self):
        step = cx.decide(settled(sandbox=SANDBOX_FB), {}, T0)
        self.assertEqual(step, cx.Probe("bex-sandbox", "cx53", SANDBOX_FB, SANDBOX_CX))

    def test_a_refused_probe_records_one_refusal_and_waits_24_hours(self):
        state = settled(sandbox=SANDBOX_FB)
        probe = cx.decide(state, {}, T0)
        step, history = cx.after_probe(probe, False, {}, T0)
        self.assertEqual(step, cx.NotDue("bex-sandbox", T0 + 24 * HOUR))
        self.assertEqual(history, {"bex-sandbox": cx.Record((T0,))})
        self.assertIsInstance(cx.decide(state, history, T0 + 21 * HOUR), cx.NotDue)
        # A CronJob that starts up to two hours early on the next day still probes.
        self.assertIsInstance(cx.decide(state, history, T0 + 22 * HOUR), cx.Probe)

    def test_a_created_probe_moves_the_pool_to_its_cx_template_and_clears_its_refusals(self):
        state = settled(sandbox=SANDBOX_FB)
        history = {"bex-sandbox": cx.Record((T0, T0 + 24 * HOUR))}
        probe = cx.decide(state, history, T0 + 48 * HOUR)
        step, history = cx.after_probe(probe, True, history, T0 + 48 * HOUR)
        self.assertEqual(step, cx.Move("bex-sandbox", SANDBOX_FB, SANDBOX_CX, "a probe cx53 was created"))
        self.assertEqual(history, {})

    def test_the_seventh_refusal_hands_the_pool_over_and_no_eighth_probe_follows(self):
        state = settled(sandbox=SANDBOX_FB)
        history, now = {}, T0
        for day in range(7):
            probe = cx.decide(state, history, now)
            self.assertIsInstance(probe, cx.Probe, f"day {day + 1}")
            step, history = cx.after_probe(probe, False, history, now)
            now += 24 * HOUR
        self.assertEqual(step, cx.HandOff("bex-sandbox", tuple(T0 + d * 24 * HOUR for d in range(7))))
        self.assertIn("2026-12-28T03:00:00Z", step.describe())
        self.assertIn("2027-01-03T03:00:00Z", step.describe())
        self.assertEqual(cx.decide(state, history, now + 30 * 24 * HOUR), cx.Idle(("bex-sandbox",)))

    def test_a_stock_out_mid_roll_keeps_the_new_template_while_the_old_nodes_serve(self):
        rolling = pool("bex-sandbox", SANDBOX_CX, 2)
        rolling = cx.Pool("bex-sandbox", SANDBOX_CX, (cx.Machine("old", SANDBOX_FB, ready=True),
                                                       cx.Machine("surge", SANDBOX_CX, ready=False, refused=True)))
        step = cx.decide(cluster(rolling), {}, T0)
        self.assertEqual(step, cx.WaitRoll("bex-sandbox", f"its Machines do not all run {SANDBOX_CX}"))

    def test_a_stock_out_mid_roll_with_no_ready_node_goes_back_to_the_fallback(self):
        rolling = cx.Pool("bex-sandbox", SANDBOX_CX, (cx.Machine("old", SANDBOX_FB, ready=False),
                                                       cx.Machine("surge", SANDBOX_CX, ready=False, refused=True)))
        step = cx.decide(cluster(rolling), {}, T0)
        self.assertEqual((step.pool, step.old, step.new), ("bex-sandbox", SANDBOX_CX, SANDBOX_FB))
        self.assertIn("no Ready node", step.reason)

    def test_a_roll_without_a_refusal_is_waited_for_even_with_no_ready_node(self):
        rolling = cx.Pool("bex-sandbox", SANDBOX_CX, (cx.Machine("old", SANDBOX_FB, ready=False),
                                                       cx.Machine("surge", SANDBOX_CX, ready=False)))
        self.assertIsInstance(cx.decide(cluster(rolling), {}, T0), cx.WaitRoll)

    def test_the_control_plane_goes_back_only_below_three_healthy_etcd_members(self):
        members = [cx.Machine(f"old-{i}", CP_FB, etcd_healthy=True) for i in range(2)]
        members += [cx.Machine("new-0", CP_CX, etcd_healthy=True), cx.Machine("surge", CP_CX, refused=True)]
        healthy = cx.Pool("bex-control-plane", CP_CX, tuple(members), True)
        self.assertIsInstance(cx.decide(cluster(healthy), {}, T0), cx.WaitRoll)
        members[0] = cx.Machine("old-0", CP_FB, etcd_healthy=False)
        short = cx.Pool("bex-control-plane", CP_CX, tuple(members), True)
        step = cx.decide(cluster(short), {}, T0)
        self.assertEqual((step.old, step.new), (CP_CX, CP_FB))
        self.assertIn("fewer than three healthy etcd members", step.reason)

    def test_two_pools_on_fallbacks_move_one_at_a_time(self):
        state = settled(sandbox=SANDBOX_FB, lg=LG_FB)
        first = cx.decide(state, {}, T0)
        self.assertEqual(first.pool, "bex-sandbox")
        # Once the sandbox pool is moved, its roll holds every other pool back.
        moving = cx.Pool("bex-sandbox", SANDBOX_CX, (cx.Machine("old", SANDBOX_FB),))
        state = cluster(moving, pool("bex-control-plane", CP_CX, 3, control_plane=True), pool("bex-tenant-lg", LG_FB))
        self.assertEqual(cx.decide(state, {}, T0), cx.WaitRoll("bex-sandbox", f"its Machines do not all run {SANDBOX_CX}"))
        state = settled(lg=LG_FB)
        self.assertEqual(cx.decide(state, {}, T0).pool, "bex-tenant-lg")

    def test_workers_move_before_the_control_plane(self):
        state = settled(sandbox=SANDBOX_FB, cp=CP_FB)
        self.assertEqual(cx.decide(state, {}, T0).pool, "bex-sandbox")
        rolling_cp = cx.Pool("bex-control-plane", CP_CX, (cx.Machine("old", CP_FB, etcd_healthy=True),), True)
        state = cluster(pool("bex-sandbox", SANDBOX_FB), rolling_cp, pool("bex-tenant-lg", LG_CX))
        self.assertEqual(cx.decide(state, {}, T0).pool, "bex-control-plane", "a control-plane roll holds workers back")

    def test_a_worker_whose_probe_was_refused_does_not_hold_the_control_plane_back(self):
        state = settled(sandbox=SANDBOX_FB, cp=CP_FB)
        _, history = cx.after_probe(cx.decide(state, {}, T0), False, {}, T0)
        self.assertEqual(cx.decide(state, history, T0), cx.Probe("bex-control-plane", "cx33", CP_FB, CP_CX))

    def test_a_handed_off_worker_does_not_hold_the_control_plane_back(self):
        state = settled(sandbox=SANDBOX_FB, cp=CP_FB)
        history = {"bex-sandbox": cx.Record((T0,) * 7, T0)}
        self.assertEqual(cx.decide(state, history, T0).pool, "bex-control-plane")

    def test_a_machine_not_yet_given_its_server_is_no_roll(self):
        state = cluster(cx.Pool("bex-tenant-lg", LG_FB, (cx.Machine("new", ""),)))
        self.assertIsInstance(cx.decide(state, {}, T0), cx.Probe)

    def test_a_pool_back_on_cx_drops_its_history(self):
        history = {"bex-sandbox": cx.Record((T0,)), "bex-tenant-lg": cx.Record((T0,)), "gone": cx.Record((T0,))}
        self.assertEqual(cx.prune(settled(lg=LG_FB), history), {"bex-tenant-lg": cx.Record((T0,))})

    def test_pretend_fallback_is_settled_on_the_fallback(self):
        state = cx.pretend_fallback(settled(), "bex-control-plane")
        self.assertEqual(cx.decide(state, {}, T0), cx.Probe("bex-control-plane", "cx33", CP_FB, CP_CX))
        with self.assertRaises(cx.Failure):
            cx.pretend_fallback(settled(), "bex-tenant-xxl")


class FakeClock:
    def __init__(self, now=T0):
        self.now = now

    def __call__(self):
        return self.now

    def sleep(self, seconds):
        self.now += dt.timedelta(seconds=seconds)


class FakeHetzner:
    """POST /servers answers `create`; a server answers GET 200 `alive` times
    after its delete, then 404."""

    def __init__(self, create=(201, None), alive=1, leftovers=()):
        self.create, self.alive, self.calls = create, alive, []
        self.servers = {s["id"]: dict(s, checks=alive) for s in leftovers}

    def request(self, method, path, body=None):
        self.calls.append((method, path, body))
        if method == "GET" and path.startswith("/servers?"):
            return 200, {"servers": [{"id": i, "name": s["name"]} for i, s in self.servers.items()]}
        if method == "POST":
            status, answer = self.create
            if status == 201:
                self.servers[4242] = {"name": body["name"], "checks": self.alive}
                answer = {"server": {"id": 4242, "name": body["name"]}, "root_password": None}
            return status, answer
        server_id = int(path.rsplit("/", 1)[1])
        if method == "DELETE":
            return (200, {"action": {}}) if server_id in self.servers else (404, {})
        server = self.servers.get(server_id)
        if server is None or server["checks"] <= 0:
            self.servers.pop(server_id, None)
            return 404, {"error": {"code": "not_found"}}
        server["checks"] -= 1
        return 200, {"server": {"id": server_id}}


REFUSED = (412, {"error": {"code": "resource_unavailable", "message": "error during placement"}})


class ProbeAdapter(unittest.TestCase):
    def test_the_probe_server_takes_no_ipv4_no_placement_group_and_never_starts(self):
        body = cx.probe_request("cx53", T0)
        self.assertEqual(body["name"], "bex-stock-probe-cx53-20261228t030000z")
        self.assertEqual(body["public_net"], {"enable_ipv4": False, "enable_ipv6": True})
        self.assertFalse(body["start_after_create"])
        self.assertNotIn("placement_group", body)
        self.assertEqual((body["location"], body["labels"]), ("fsn1", {"bex.co/stock-probe": "true"}))

    def test_a_created_probe_is_deleted_by_id_and_confirmed_gone(self):
        api, clock = FakeHetzner(alive=2), FakeClock()
        result = cx.probe(api, "cx53", clock, clock.sleep)
        self.assertTrue(result.created)
        self.assertEqual(result.server_id, 4242)
        self.assertEqual([c[:2] for c in api.calls], [("POST", "/servers"), ("DELETE", "/servers/4242"),
                                                      ("GET", "/servers/4242"), ("GET", "/servers/4242"),
                                                      ("GET", "/servers/4242")])
        self.assertEqual(result.gone_at, T0 + dt.timedelta(seconds=4))

    def test_a_refusal_is_a_refusal(self):
        result = cx.probe(FakeHetzner(create=REFUSED), "cx53", FakeClock(), FakeClock().sleep)
        self.assertFalse(result.created)
        self.assertEqual(result.message, "error during placement")

    def test_anything_else_is_an_error_not_a_refusal(self):
        for answer in [(403, {"error": {"code": "resource_limit_exceeded", "message": "limit"}}),
                       (401, {"error": {"code": "unauthorized", "message": "token"}}),
                       (412, {"error": {"code": "placement_group_member_limit_reached", "message": "full"}}),
                       (503, "upstream")]:
            with self.subTest(answer=answer[0]), self.assertRaises(cx.Failure) as caught:
                cx.probe(FakeHetzner(create=answer), "cx53", FakeClock(), FakeClock().sleep)
            self.assertIn("not a refusal", str(caught.exception))

    def test_a_delete_that_never_reaches_404_fails_loudly(self):
        clock = FakeClock()
        with self.assertRaises(cx.Failure) as caught:
            cx.probe(FakeHetzner(alive=10_000), "cx53", clock, clock.sleep)
        self.assertIn("delete it by hand", str(caught.exception))


class FakeKube:
    """An API server holding the objects by path; records every request."""

    def __init__(self, objects):
        self.objects = {path: copy.deepcopy(obj) for path, obj in objects.items()}
        self.calls = []

    def request(self, method, path, body=None):
        self.calls.append((method, path))
        if method == "GET":
            if path in self.objects:
                return 200, copy.deepcopy(self.objects[path])
            items = [copy.deepcopy(o) for p, o in self.objects.items() if p.rsplit("/", 1)[0] == path]
            if path in COLLECTIONS:
                return 200, {"items": items}
            return 404, "NotFound"
        if method == "PUT":
            stored = self.objects.get(path)
            if stored is None:
                return 404, "NotFound"
            if body["metadata"].get("resourceVersion") != stored["metadata"].get("resourceVersion"):
                return 409, "Conflict"
            body = dict(body, metadata=dict(body["metadata"], resourceVersion=str(int(stored["metadata"]["resourceVersion"]) + 1)))
            self.objects[path] = body
            return 200, copy.deepcopy(body)
        if method == "POST":
            body = dict(body, metadata=dict(body["metadata"], resourceVersion="1"))
            self.objects[f"{path}/{body['metadata']['name']}"] = body
            return 201, copy.deepcopy(body)
        if method == "DELETE":
            return (200, {}) if self.objects.pop(path, None) is not None else (404, "NotFound")
        raise AssertionError(method)

    def writes(self):
        return [c for c in self.calls if c[0] != "GET"]


COLLECTIONS = {cx.KCPS, cx.MDS, cx.MACHINES, cx.HCLOUD_MACHINES, cx.TEMPLATES, cx.CONFIGMAPS}


def k8s_template(name, server_type, returns_to=None):
    meta = {"name": name, "resourceVersion": "1"}
    if returns_to:
        meta["annotations"] = {cx.RETURNS_TO: returns_to}
    return {"metadata": meta, "spec": {"template": {"spec": {"type": server_type}}}}


def k8s_machine(name, pool, template, ready=True, control_plane=False, refused=False, created="2026-12-28T00:00:00Z",
                owner="MachineSet"):
    label = "cluster.x-k8s.io/control-plane-name" if control_plane else "cluster.x-k8s.io/deployment-name"
    conditions = [{"type": "NodeReady", "status": "True" if ready else "False"},
                  {"type": "EtcdMemberHealthy", "status": "True" if control_plane else "False"}]
    machine = {"metadata": {"name": name, "labels": {label: pool}, "resourceVersion": "1",
                            "creationTimestamp": created, "ownerReferences": [{"kind": owner, "name": pool}]},
               "spec": {"infrastructureRef": {"name": name}, "providerID": "" if refused else f"hcloud://{name}"},
               "status": {"conditions": conditions}}
    hcm_conditions = [{"type": "ServerCreateSucceeded", "status": "False", "reason": cx.REFUSED}] if refused else []
    hcm = {"metadata": {"name": name, "annotations": {cx.CLONED_FROM: template}},
           "spec": {"providerID": None if refused else f"hcloud://{name}"}, "status": {"conditions": hcm_conditions}}
    return {f"{cx.MACHINES}/{name}": machine, f"{cx.HCLOUD_MACHINES}/{name}": hcm}


def k8s_md(name, template):
    return {"metadata": {"name": name, "resourceVersion": "7"},
            "spec": {"replicas": 1, "template": {"spec": {"infrastructureRef": {"name": template}}}}}


def k8s_kcp(template):
    return {"metadata": {"name": cx.CONTROL_PLANE, "resourceVersion": "3"},
            "spec": {"replicas": 3, "machineTemplate": {"spec": {"infrastructureRef": {"name": template}}}}}


def production(sandbox=SANDBOX_CX, sandbox_machines=None, history=None):
    """bex-sandbox and the control plane, as production runs them on 2026-12-28."""
    objects = {
        f"{cx.TEMPLATES}/{SANDBOX_CX}": k8s_template(SANDBOX_CX, "cx53"),
        f"{cx.TEMPLATES}/{SANDBOX_FB}": k8s_template(SANDBOX_FB, "cpx42", SANDBOX_CX),
        f"{cx.TEMPLATES}/{CP_CX}": k8s_template(CP_CX, "cx33"),
        f"{cx.TEMPLATES}/{CP_FB}": k8s_template(CP_FB, "cpx32", CP_CX),
        f"{cx.MDS}/bex-sandbox": k8s_md("bex-sandbox", sandbox),
        f"{cx.KCPS}/{cx.CONTROL_PLANE}": k8s_kcp(CP_CX),
    }
    for i in range(3):
        objects.update(k8s_machine(f"bex-control-plane-{i}", cx.CONTROL_PLANE, CP_CX, control_plane=True,
                                   owner="KubeadmControlPlane"))
    for args in sandbox_machines or [("bex-sandbox-a", sandbox)]:
        objects.update(k8s_machine(args[0], "bex-sandbox", *args[1:]))
    if history is not None:
        objects[f"{cx.CONFIGMAPS}/{cx.HISTORY}"] = {
            "metadata": {"name": cx.HISTORY, "resourceVersion": "5"},
            "data": {pool: json.dumps({"refusals": [cx.iso(t) for t in r.refusals],
                                       "handed_off": cx.iso(r.handed_off) if r.handed_off else None})
                     for pool, r in history.items()}}
    return FakeKube(objects)


def runner(kube, api=None, clock=None):
    clock = clock or FakeClock()
    lines = []
    return cx.Runner(kube, api, clock, clock.sleep, lines.append), lines


class Commands(unittest.TestCase):
    def test_read_cluster_reads_production_shapes(self):
        state = cx.read_cluster(production(sandbox=SANDBOX_FB, sandbox_machines=[
            ("old", SANDBOX_FB), ("surge", SANDBOX_CX, False, False, True)]))
        sandbox = state.pools["bex-sandbox"]
        self.assertEqual(sandbox.template, SANDBOX_FB)
        self.assertEqual([(m.template, m.ready, m.refused) for m in sandbox.machines],
                         [(SANDBOX_FB, True, False), (SANDBOX_CX, False, True)])
        control_plane = state.pools[cx.CONTROL_PLANE]
        self.assertTrue(control_plane.control_plane)
        self.assertEqual(sum(m.etcd_healthy for m in control_plane.machines), 3)
        self.assertEqual(state.target_of(sandbox).name, SANDBOX_CX)

    def test_plan_only_reads(self):
        kube, api = production(sandbox=SANDBOX_FB), FakeHetzner()
        r, lines = runner(kube, api)
        self.assertEqual(r.plan(), 0)
        self.assertEqual(kube.writes(), [])
        self.assertEqual({c[0] for c in api.calls}, {"GET"})
        self.assertIn("would send: POST /servers", "\n".join(lines))
        self.assertIn(f"if created: would set MachineDeployment bex-sandbox spec.template.spec.infrastructureRef.name: "
                      f"{SANDBOX_FB} -> {SANDBOX_CX}", lines)

    def test_plan_pretends_with_git_pairs_the_cluster_does_not_carry_yet(self):
        kube = production()
        kube.objects[f"{cx.TEMPLATES}/{CP_FB}"]["metadata"].pop("annotations")
        r, lines = runner(kube)
        self.assertEqual(r.plan("bex-control-plane", {CP_FB: CP_CX}), 0)
        self.assertIn("next: bex-control-plane: probe cx33 in fsn1; if Hetzner creates it, move "
                      f"{CP_FB} -> {CP_CX}", lines)
        self.assertIn(f"if created: would set KubeadmControlPlane bex-control-plane "
                      f"spec.machineTemplate.spec.infrastructureRef.name: {CP_FB} -> {CP_CX}", lines)
        self.assertEqual(kube.writes(), [])

    def test_a_run_with_every_pool_on_cx_writes_nothing(self):
        kube, api = production(), FakeHetzner()
        r, lines = runner(kube, api)
        self.assertEqual(r.run(), 0)
        self.assertEqual(kube.writes(), [])
        self.assertEqual([c[:2] for c in api.calls], [("GET", "/servers?label_selector=bex.co/stock-probe%3Dtrue&per_page=50")])
        self.assertIn("next: nothing to do: no pool runs a fallback", lines)

    def test_a_run_moves_a_pool_back_right_after_its_probe_is_created(self):
        kube, api = production(sandbox=SANDBOX_FB, history={"bex-sandbox": cx.Record((T0 - 30 * HOUR,))}), FakeHetzner()
        r, lines = runner(kube, api)
        self.assertEqual(r.run(), 0)
        md = kube.objects[f"{cx.MDS}/bex-sandbox"]
        self.assertEqual(md["spec"]["template"]["spec"]["infrastructureRef"]["name"], SANDBOX_CX)
        self.assertEqual(kube.objects[f"{cx.CONFIGMAPS}/{cx.HISTORY}"]["data"], {})
        self.assertEqual(api.servers, {}, "the probe server is gone")
        self.assertTrue(any("probe bex-stock-probe-cx53-" in line and "(server 4242) created" in line for line in lines))

    def test_a_refused_run_records_the_refusal_and_moves_nothing(self):
        kube, api = production(sandbox=SANDBOX_FB), FakeHetzner(create=REFUSED)
        r, _ = runner(kube, api)
        self.assertEqual(r.run(), 0)
        self.assertEqual(kube.objects[f"{cx.MDS}/bex-sandbox"], production(sandbox=SANDBOX_FB).objects[f"{cx.MDS}/bex-sandbox"])
        stored = json.loads(kube.objects[f"{cx.CONFIGMAPS}/{cx.HISTORY}"]["data"]["bex-sandbox"])
        self.assertEqual(stored, {"refusals": ["2026-12-28T03:00:00Z"], "handed_off": None})

    def test_an_error_that_is_not_a_refusal_fails_the_run_and_records_nothing(self):
        kube = production(sandbox=SANDBOX_FB)
        api = FakeHetzner(create=(403, {"error": {"code": "resource_limit_exceeded", "message": "limit"}}))
        r, _ = runner(kube, api)
        with self.assertRaises(cx.Failure):
            r.run()
        self.assertEqual(kube.writes(), [])

    def test_a_run_deletes_a_probe_an_earlier_run_left(self):
        kube, api = production(), FakeHetzner(leftovers=[{"id": 77, "name": "bex-stock-probe-cx33-20261227t030000z"}])
        r, lines = runner(kube, api)
        self.assertEqual(r.run(), 0)
        self.assertIn(("DELETE", "/servers/77", None), api.calls)
        self.assertEqual(api.servers, {})

    def test_the_seventh_refusal_exits_3_and_later_runs_do_not_probe(self):
        six = cx.Record(tuple(T0 - (7 - d) * 24 * HOUR for d in range(6)))
        kube, api = production(sandbox=SANDBOX_FB, history={"bex-sandbox": six}), FakeHetzner(create=REFUSED)
        r, lines = runner(kube, api)
        self.assertEqual(r.run(), 3)
        stored = json.loads(kube.objects[f"{cx.CONFIGMAPS}/{cx.HISTORY}"]["data"]["bex-sandbox"])
        self.assertEqual(len(stored["refusals"]), 7)
        self.assertEqual(stored["handed_off"], "2026-12-28T03:00:00Z")
        api.calls.clear()
        r, _ = runner(kube, api, FakeClock(T0 + 24 * HOUR))
        self.assertEqual(r.run(), 3)
        self.assertNotIn("POST", {c[0] for c in api.calls})
        r, _ = runner(kube, api)
        self.assertEqual(r.clear("bex-sandbox"), 0)
        self.assertEqual(kube.objects[f"{cx.CONFIGMAPS}/{cx.HISTORY}"]["data"], {})

    def test_a_run_moves_a_short_pool_back_to_its_fallback_mid_roll(self):
        kube = production(sandbox=SANDBOX_CX, sandbox_machines=[
            ("old", SANDBOX_FB, False), ("surge", SANDBOX_CX, False, False, True)])
        r, lines = runner(kube, FakeHetzner())
        self.assertEqual(r.run(), 0)
        md = kube.objects[f"{cx.MDS}/bex-sandbox"]
        self.assertEqual(md["spec"]["template"]["spec"]["infrastructureRef"]["name"], SANDBOX_FB)
        self.assertTrue(any("Hetzner refused cx53 mid-roll and the pool has no Ready node" in line for line in lines))

    def test_a_run_drops_the_history_of_a_pool_back_on_cx(self):
        kube = production(history={"bex-sandbox": cx.Record((T0 - 30 * HOUR,))})
        r, _ = runner(kube, FakeHetzner())
        self.assertEqual(r.run(), 0)
        self.assertEqual(kube.objects[f"{cx.CONFIGMAPS}/{cx.HISTORY}"]["data"], {})

    def test_the_token_comes_from_its_file_and_never_from_argv(self):
        with tempfile.TemporaryDirectory() as tmp:
            token = Path(tmp, "token")
            token.write_text("not-a-real-token\n")
            seen = {}

            class Spy(cx.Runner):
                def plan(self, pretend=None, pairs=None):
                    seen["token"] = self.hetzner.token
                    return 0

            with mock.patch.dict(cx.os.environ, {"HCLOUD_TOKEN": "", "HCLOUD_TOKEN_FILE": str(token)}), \
                    mock.patch.object(cx, "Runner", Spy), mock.patch.object(cx, "KubectlKube", lambda: None), \
                    mock.patch.object(cx.os.path, "exists", lambda path: False):
                self.assertEqual(cx.main(["plan"]), 0)
        self.assertEqual(seen["token"], "not-a-real-token")

    def test_a_move_leaves_a_pool_someone_changed_since_the_read(self):
        kube = production(sandbox=SANDBOX_FB)
        state = cx.read_cluster(kube)
        kube.objects[f"{cx.MDS}/bex-sandbox"]["spec"]["template"]["spec"]["infrastructureRef"]["name"] = "other"
        with self.assertRaises(cx.Failure):
            cx.move(kube, state, cx.Move("bex-sandbox", SANDBOX_FB, SANDBOX_CX, "test"))
        self.assertEqual(kube.writes(), [])

    def test_a_person_moves_the_control_plane_onto_its_fallback(self):
        kube = production()
        r, lines = runner(kube)
        self.assertEqual(r.fallback(cx.CONTROL_PLANE), 0)
        kcp = kube.objects[f"{cx.KCPS}/{cx.CONTROL_PLANE}"]
        self.assertEqual(kcp["spec"]["machineTemplate"]["spec"]["infrastructureRef"]["name"], CP_FB)
        with self.assertRaises(cx.Failure):
            runner(production())[0].fallback("bex-tenant-xxl")

    def test_the_roll_retries_only_refused_server_less_machines_its_owner_recreates(self):
        kube = production(sandbox=SANDBOX_CX, sandbox_machines=[
            ("old", SANDBOX_FB), ("surge", SANDBOX_CX, False, False, True, "2026-12-28T02:58:00Z"),
            ("young", SANDBOX_CX, False, False, True, "2026-12-28T02:59:30Z"),
            ("orphan", SANDBOX_CX, False, False, True, "2026-12-28T02:00:00Z", "Cluster")])
        lines = []
        sandbox = cx.read_cluster(kube).pools["bex-sandbox"]
        self.assertEqual(cx.retry_refused(kube, sandbox, T0, lines.append), 1)
        self.assertEqual(kube.writes(), [("DELETE", f"{cx.MACHINES}/surge")])

    def test_a_run_waits_for_its_roll_and_retries_refusals_until_it_ends(self):
        kube = production(sandbox=SANDBOX_CX, sandbox_machines=[
            ("old", SANDBOX_FB), ("surge", SANDBOX_CX, False, False, True)])
        clock = FakeClock()
        r, lines = runner(kube, FakeHetzner(), clock)
        self.assertEqual(r.run(), 0)
        self.assertIn(("DELETE", f"{cx.MACHINES}/surge"), kube.writes())
        self.assertIn("bex-sandbox: still rolling after 50 minutes; the next run waits again", lines)
        self.assertEqual(kube.objects[f"{cx.MDS}/bex-sandbox"]["spec"]["template"]["spec"]["infrastructureRef"]["name"],
                         SANDBOX_CX, "the new template stays")


if __name__ == "__main__":
    unittest.main()
