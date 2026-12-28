#!/usr/bin/env python3
"""Tests for scripts/ops/lib/capi_keep_live.py (w22/m1235): applying the overlay
keeps a pool on the cpx fallback the cluster chose, and nothing else."""

from __future__ import annotations

import copy
import importlib.util
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
LIB = ROOT / "scripts/ops/lib/capi_keep_live.py"
_spec = importlib.util.spec_from_file_location("capi_keep_live", LIB)
keep = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(keep)

CP_CX, CP_FB = "bex-control-plane-k135", "bex-control-plane-cpx32-k135"
SB_CX, SB_FB = "bex-sandbox-k135-cx53-ipv4", "bex-sandbox-k135-cpx42-ipv4"


def template(name, returns_to=None):
    meta = {"name": name}
    if returns_to:
        meta["annotations"] = {keep.RETURNS_TO: returns_to}
    return {"apiVersion": "infrastructure.cluster.x-k8s.io/v1beta1", "kind": "HCloudMachineTemplate",
            "metadata": meta, "spec": {"template": {"spec": {}}}}


def kcp_v1beta1(name):
    return {"apiVersion": "controlplane.cluster.x-k8s.io/v1beta1", "kind": "KubeadmControlPlane",
            "metadata": {"name": "bex-control-plane"},
            "spec": {"machineTemplate": {"infrastructureRef": {"name": name}}}}


def kcp_v1beta2(name):
    return {"apiVersion": "controlplane.cluster.x-k8s.io/v1beta2", "kind": "KubeadmControlPlane",
            "metadata": {"name": "bex-control-plane"},
            "spec": {"machineTemplate": {"spec": {"infrastructureRef": {"name": name}}}}}


def md(pool, name):
    return {"apiVersion": "cluster.x-k8s.io/v1beta1", "kind": "MachineDeployment", "metadata": {"name": pool},
            "spec": {"template": {"spec": {"infrastructureRef": {"name": name}}}}}


def desired():
    return [template(CP_CX), template(CP_FB, CP_CX), template(SB_CX), template(SB_FB, SB_CX),
            template("bex-tenant-lg-k135-cx43"), kcp_v1beta1(CP_CX), md("bex-sandbox", SB_CX),
            md("bex-tenant-lg", "bex-tenant-lg-k135-cx43")]


def refs(objs):
    return {o["metadata"]["name"]: keep.ref(o)["name"] for o in objs if o["kind"] in keep.POOLS}


class KeepLive(unittest.TestCase):
    def test_every_pool_on_git_template_keeps_nothing(self):
        objs = desired()
        live = [kcp_v1beta2(CP_CX), md("bex-sandbox", SB_CX), md("bex-tenant-lg", "bex-tenant-lg-k135-cx43")]
        self.assertEqual(keep.keep_live(objs, live), [])
        self.assertEqual(objs, desired())

    def test_a_pool_on_its_fallback_keeps_it_and_the_rest_follow_git(self):
        objs = desired()
        live = [kcp_v1beta2(CP_FB), md("bex-sandbox", SB_FB), md("bex-tenant-lg", "something-else")]
        kept = keep.keep_live(objs, live)
        self.assertEqual(len(kept), 2)
        self.assertIn(f"KubeadmControlPlane bex-control-plane: keeping its fallback {CP_FB}", kept[0])
        self.assertEqual(refs(objs), {"bex-control-plane": CP_FB, "bex-sandbox": SB_FB,
                                      "bex-tenant-lg": "bex-tenant-lg-k135-cx43"})

    def test_a_template_that_returns_to_another_cx_is_not_kept(self):
        objs = desired() + [template("bex-sandbox-other-cpx", CP_CX)]
        self.assertEqual(keep.keep_live(objs, [md("bex-sandbox", "bex-sandbox-other-cpx")]), [])
        self.assertEqual(refs(objs)["bex-sandbox"], SB_CX)

    def test_a_pool_not_yet_in_the_cluster_follows_git(self):
        objs = desired()
        self.assertEqual(keep.keep_live(objs, []), [])
        self.assertEqual(refs(objs), refs(desired()))

    def test_reads_a_kubectl_stream_and_a_list(self):
        stream = "\n".join(json.dumps(o, indent=2) for o in desired())
        self.assertEqual(list(keep.objects(stream)), desired())
        self.assertEqual(list(keep.objects(json.dumps({"kind": "List", "items": desired()}))), desired())

    def test_the_command_writes_the_overlay_only_when_it_keeps_a_fallback(self):
        with tempfile.TemporaryDirectory() as tmp:
            d, live = Path(tmp, "desired.json"), Path(tmp, "live.json")
            d.write_text("\n".join(json.dumps(o) for o in desired()))
            live.write_text(json.dumps({"kind": "MachineDeploymentList", "items": [md("bex-sandbox", SB_CX)]}))
            done = subprocess.run([sys.executable, str(LIB), str(d), str(live)], capture_output=True, text=True)
            self.assertEqual((done.returncode, done.stdout, done.stderr), (0, "", ""))
            live.write_text(json.dumps({"kind": "List", "items": [md("bex-sandbox", SB_FB)]}))
            done = subprocess.run([sys.executable, str(LIB), str(d), str(live)], capture_output=True, text=True)
            self.assertEqual(done.returncode, 0)
            self.assertIn(f"MachineDeployment bex-sandbox: keeping its fallback {SB_FB}", done.stderr)
            applied = json.loads(done.stdout)
            self.assertEqual(applied["kind"], "List")
            want = copy.deepcopy(desired())
            want[6]["spec"]["template"]["spec"]["infrastructureRef"]["name"] = SB_FB
            self.assertEqual(applied["items"], want)


if __name__ == "__main__":
    unittest.main()
