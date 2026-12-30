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
"""hcloud_volumes.py against a fake Hetzner API (a local HTTP server) and a fake kubectl on PATH.

Every run of the script here goes through run(), which also holds that it sent Hetzner nothing but GETs
of the volume list and ran nothing but `kubectl get`, and that the token and the customer's names never
reach its output.
"""
import contextlib
import http.client
import http.server
import importlib.util
import io
import json
import os
import pathlib
import re
import tempfile
import threading
import unittest
from unittest import mock

spec = importlib.util.spec_from_file_location("hcloud_volumes", pathlib.Path(__file__).with_name("hcloud_volumes.py"))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)

TOKEN = "dummyhcloudtokenfortheselftest"
WORKSPACE = "tea-c0ffee00000000000001"
KUBECTL = """#!/usr/bin/env bash
printf '%s\\n' "$*" >> "$FAKE/kubectl.log"
[ ! -e "$FAKE/refuse-$2" ] || { echo "Error from server (Forbidden): $2 is forbidden" >&2; exit 1; }
cat "$FAKE/$2.json"
"""


def volume(volume_id, namespace="monitoring", claim="storage-loki-0", server=7, labels=None, protected=False):
    if labels is None:
        labels = {"managed-by": "csi-driver", "pvc-namespace": namespace, "pvc-name": claim, "pv-name": f"pvc-{volume_id}"}
    return {"id": volume_id, "size": 10, "created": "2026-12-01T00:00:00Z", "server": server, "labels": labels,
            "protection": {"delete": protected}}


def pv(handle, namespace="monitoring", claim="storage-loki-0", phase="Bound", driver=module.DRIVER):
    return {"metadata": {"name": "pvc-" + handle.rsplit(":", 1)[-1]}, "status": {"phase": phase},
            "spec": {"csi": {"driver": driver, "volumeHandle": handle}, "persistentVolumeReclaimPolicy": "Retain",
                     "claimRef": {"namespace": namespace, "name": claim}}}


class Hetzner(http.server.BaseHTTPRequestHandler):
    """GET /v1/volumes, `size` volumes a page; the server's `answers` maps a page to a status or a body instead."""

    def do_GET(self):
        fake = self.server
        fake.requests.append(self.command + " " + self.path)
        fake.when_asked()
        page = int(re.search(r"[?&]page=(\d+)", self.path)[1])
        answer = fake.answers.get(page)
        if answer is None:
            last = max(1, -(-len(fake.volumes) // fake.size))
            answer = {"volumes": fake.volumes[(page - 1) * fake.size:page * fake.size],
                      "meta": {"pagination": {"next_page": page + 1 if page < last else None,
                                              "total_entries": len(fake.volumes)}}}
        if self.headers["Authorization"] != "Bearer " + TOKEN:
            answer = 401
        self.send_response(answer if isinstance(answer, int) else 200)
        self.end_headers()
        self.wfile.write(b"{}" if isinstance(answer, int) else json.dumps(answer).encode())

    do_POST = do_PUT = do_PATCH = do_DELETE = do_GET

    def log_message(self, *args):
        pass


class HcloudVolumes(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.fake = pathlib.Path(directory.name)
        (self.fake / "kubectl").write_text(KUBECTL)
        (self.fake / "kubectl").chmod(0o755)
        (self.fake / "kubeconfig").write_text("fake\n")
        self.hetzner = http.server.HTTPServer(("127.0.0.1", 0), Hetzner)
        self.hetzner.requests, self.hetzner.answers, self.hetzner.size = [], {}, 50
        self.hetzner.when_asked = lambda: None
        threading.Thread(target=self.hetzner.serve_forever, args=(0.01,), daemon=True).start()
        self.addCleanup(self.hetzner.server_close)
        self.addCleanup(self.hetzner.shutdown)
        # One volume in use on each side, so that the two belong together.
        self.volumes = [volume(100)]
        self.pvs = [pv("100")]
        self.claims = [("monitoring", "storage-loki-0")]

    def publish(self):
        self.hetzner.volumes = self.volumes
        for name, items in (("persistentvolumes", self.pvs),
                            ("persistentvolumeclaims", [{"metadata": {"namespace": n, "name": c}} for n, c in self.claims])):
            (self.fake / f"{name}.json").write_text(json.dumps({"items": items}))

    def run_script(self, *arguments, between=lambda: None, **env):
        """(exit code, stdout, stderr); `between` changes the fakes before the script's second look."""
        def second_look(_seconds):
            between()
            self.publish()
        self.publish()
        out, err = io.StringIO(), io.StringIO()
        environ = {"PATH": f"{self.fake}:{os.environ['PATH']}", "FAKE": str(self.fake), "HCLOUD_TOKEN": TOKEN,
                   "KUBECONFIG": str(self.fake / "kubeconfig"), **env}
        port = self.hetzner.server_address[1]
        with mock.patch.dict(os.environ, environ, clear=True), \
                mock.patch.object(module, "connect", lambda: http.client.HTTPConnection("127.0.0.1", port, timeout=10)), \
                mock.patch.object(module, "time", mock.Mock(sleep=second_look)), \
                contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = module.main(list(arguments))
        for request in self.hetzner.requests:
            self.assertRegex(request, r"^GET /v1/volumes\?per_page=50&sort=id:asc&page=\d+$")
        log = self.fake / "kubectl.log"
        for call in log.read_text().splitlines() if log.exists() else []:
            self.assertRegex(call, r"^get persistentvolume(s|claims --all-namespaces) -o json ")
        for private in (TOKEN, WORKSPACE, "photo-app"):
            self.assertNotIn(private, out.getvalue() + err.getvalue())
        return code, out.getvalue(), err.getvalue()

    def rows(self, output):
        """{volume id: [state, attached, protected, size and unit, age, what it holds]}"""
        found = {}
        for line in output.splitlines():
            row = re.match(r"(\w+) +HC_Volume_(\d+) +(yes|no) +(yes|no) +(\d+ GB) +(\d+d) +(.*)", line)
            if row:
                found[int(row[2])] = [row[1], *row.groups()[2:]]
        return found

    def assert_no_list(self, result, why):
        code, out, err = result
        self.assertEqual((code, out), (2, ""), err)
        self.assertIn(why, err)

    def test_both_handle_forms_and_a_suspended_services_detached_disk_are_used(self):
        self.volumes += [volume(101, WORKSPACE, "disk-photo-app", protected=True),
                         volume(102, WORKSPACE, "disk-photo-app-2", server=None)]
        self.pvs += [pv("101", WORKSPACE, "disk-photo-app"), pv("bounded-ext4-v1:102", WORKSPACE, "disk-photo-app-2"),
                     pv("store##share#keep", driver="nfs.csi.k8s.io")]
        code, out, _ = self.run_script()
        self.assertEqual(code, 0)
        self.assertIn("3 volumes: 3 used (1 detached), 0 released, 0 unsure, 0 unused\n3 PersistentVolumes: 0 without", out)
        rows = self.rows(out)
        self.assertEqual(rows[100][:4] + rows[100][5:], ["used", "yes", "no", "10 GB", "monitoring/storage-loki-0"])
        self.assertEqual(rows[101][:3] + rows[101][5:], ["used", "yes", "yes", "customer data (pvc-101)"])
        self.assertEqual(rows[102][:3] + rows[102][5:], ["used", "no", "no", "customer data (pvc-102)"])

    def test_a_volume_whose_claim_is_gone_is_released_not_unused(self):
        self.volumes += [volume(101, "bex-registry", "zot-old", server=None)]
        self.pvs += [pv("101", "bex-registry", "zot-old", phase="Released")]
        code, out, _ = self.run_script()
        self.assertEqual((code, self.rows(out)[101][0]), (0, "released"))
        self.assertIn("bex-registry/zot-old: the claim is gone, the PersistentVolume is kept (Retain)", out)

    def test_only_a_leftover_that_nothing_points_at_is_unused_and_it_comes_first(self):
        self.volumes += [
            volume(101, "bex-registry", "zot-old", server=None),
            volume(102, labels={}, server=None),
            # The old cluster's volume of a claim that the new cluster has too.
            volume(103, server=None),
            # A customer's volume whose claim this cluster does not have.
            volume(104, WORKSPACE, "disk-photo-app", server=None),
            volume(105, labels={"pvc-name": "disk-photo-app"}, server=None),
            volume(106, labels={}),
            # A customer's volume that was made a moment ago: its claim is there, its PersistentVolume is not yet.
            volume(107, WORKSPACE, "disk-photo-app-2", server=None),
        ]
        self.claims += [(WORKSPACE, "disk-photo-app-2")]
        code, out, _ = self.run_script()
        self.assertEqual(code, 0)
        rows = self.rows(out)
        self.assertEqual({volume_id: row[0] for volume_id, row in rows.items()},
                         {100: "used", 101: "unused", 102: "unused", 103: "unsure", 104: "unsure", 105: "unsure",
                          106: "unsure", 107: "unsure"})
        self.assertEqual(list(rows)[:2], [101, 102])
        self.assertIn("git grep <number> -- .pm", out)

    def test_a_volume_made_while_the_script_reads_is_not_a_leftover(self):
        def make():
            self.volumes.append(volume(101, "monitoring", "new-claim", server=None))
            self.pvs.append(pv("101", "monitoring", "new-claim"))
            self.publish()
        self.hetzner.when_asked = make
        code, out, _ = self.run_script()
        self.assertEqual((code, self.rows(out)[101][0]), (0, "used"))

    def test_every_page_is_read_and_one_that_fails_leaves_no_list(self):
        self.hetzner.size = 1
        self.volumes += [volume(101, "bex-registry", "zot-old", server=None)]
        code, out, _ = self.run_script()
        self.assertEqual((code, set(self.rows(out))), (0, {100, 101}))
        self.assertEqual(len(self.hetzner.requests), 2)
        self.hetzner.answers = {2: 503}
        self.assert_no_list(self.run_script(), "Hetzner answered HTTP 503 to page 2 of the volumes")

    def test_a_volume_list_that_is_not_whole_leaves_no_list(self):
        def page(next_page, total):
            return {"volumes": self.volumes, "meta": {"pagination": {"next_page": next_page, "total_entries": total}}}
        for answer, why in ((page(None, 2), "Hetzner listed 1 of 2 volumes"),
                            (page(1, 1), "page 1 of the volumes points back to page 1"),
                            ({"volumes": self.volumes}, "KeyError: 'meta'")):
            with self.subTest(why=why):
                self.hetzner.answers = {1: answer}
                self.assert_no_list(self.run_script(), why)

    def test_a_cluster_that_does_not_answer_in_full_leaves_no_list(self):
        for resource in ("persistentvolumes", "persistentvolumeclaims"):
            with self.subTest(resource=resource):
                refusal = self.fake / f"refuse-{resource}"
                refusal.write_text("")
                self.assert_no_list(self.run_script(), f"kubectl could not list the {resource}: Error from server")
                refusal.unlink()

    def test_a_handle_in_an_unknown_form_leaves_no_list(self):
        self.volumes += [volume(101, WORKSPACE, "disk-photo-app", server=None)]
        self.pvs += [pv("bounded-ext4-v2:101", WORKSPACE, "disk-photo-app")]
        self.assert_no_list(self.run_script(), "PersistentVolume pvc-101 names its volume in a form")

    def test_a_cluster_and_a_project_that_do_not_belong_together_leave_no_list(self):
        for volumes, pvs in (([volume(200)], self.pvs), (self.volumes, []), ([], self.pvs)):
            with self.subTest(volumes=len(volumes), pvs=len(pvs)):
                self.volumes, self.pvs = volumes, pvs
                self.assert_no_list(self.run_script(), "the token and the kubeconfig belong to different clusters")

    def test_without_a_kubeconfig_or_a_usable_token_nothing_is_asked(self):
        for env, why in (({"KUBECONFIG": ""}, "KUBECONFIG names no file"),
                         ({"HCLOUD_TOKEN": TOKEN + "\n"}, "HCLOUD_TOKEN is not a Hetzner API token")):
            with self.subTest(why=why):
                self.assert_no_list(self.run_script(**env), why)
                self.assertEqual(self.hetzner.requests, [])

    def test_an_unset_token_is_read_from_the_env_file(self):
        checkout = self.fake / "checkout"
        (checkout / "scripts/ops/lib").mkdir(parents=True)
        (checkout / "scripts/ops/lib/env-file.sh").write_text(
            (module.ROOT / "scripts/ops/lib/env-file.sh").read_text())
        (checkout / ".env").touch(0o600)
        with mock.patch.object(module, "ROOT", checkout):
            self.assert_no_list(self.run_script(HCLOUD_TOKEN=""), "HCLOUD_TOKEN is not a Hetzner API token")
            (checkout / ".env").write_text(f"HCLOUD_TOKEN={TOKEN}\nKUBECONFIG=/another/cluster\n")
            self.assertEqual(self.run_script(HCLOUD_TOKEN="")[0], 0)

    def test_a_missing_volume_fails_and_names_no_customer(self):
        self.pvs += [pv("bounded-ext4-v1:101", WORKSPACE, "disk-photo-app")]
        code, out, _ = self.run_script()
        self.assertEqual(code, 1)
        self.assertIn("2 PersistentVolumes: 1 without their volume", out)
        self.assertIn("MISSING: PersistentVolume pvc-101 (Bound), customer data (pvc-101): Hetzner has no HC_Volume_101", out)
        self.assertEqual(len(self.hetzner.requests), 2, "one more look before it says so")

    def test_a_volume_or_persistentvolume_that_was_only_coming_or_going_is_not_missing(self):
        late, gone = pv("101", WORKSPACE, "disk-photo-app"), pv("102", WORKSPACE, "disk-photo-app-2", phase="Released")
        self.pvs += [late, gone]

        def settle():
            self.volumes.append(volume(101, WORKSPACE, "disk-photo-app"))
            self.pvs.remove(gone)
            # Another one on its way out was not missing in the first look.
            self.pvs.append(pv("103", WORKSPACE, "disk-photo-app-3", phase="Released"))
        code, out, err = self.run_script(between=settle)
        self.assertEqual(code, 0, out + err)
        self.assertNotIn("MISSING", out)

    def test_the_public_log_has_the_counts_and_the_missing_volumes_alone(self):
        self.volumes += [volume(101, WORKSPACE, "disk-photo-app"), volume(102, labels={}, server=None)]
        self.pvs += [pv("101", WORKSPACE, "disk-photo-app"), pv("103")]
        code, out, _ = self.run_script("--public-log")
        self.assertEqual(code, 1)
        self.assertEqual(out.splitlines(), [
            "3 volumes: 2 used (0 detached), 0 released, 0 unsure, 1 unused",
            "3 PersistentVolumes: 1 without their volume",
            "MISSING: PersistentVolume pvc-103 (Bound), monitoring/storage-loki-0: Hetzner has no HC_Volume_103",
        ])


if __name__ == "__main__":
    unittest.main()
