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
"""Which Hetzner volumes does nobody use, and does any PersistentVolume lack its volume? Read-only.

  KUBECONFIG=<path> python3 scripts/ops/hcloud_volumes.py [--public-log]

It reads every volume of the Hetzner project and every PersistentVolume and claim of the cluster, and
prints one line per volume, those to look at first:

  unused    no PersistentVolume has it, it is on no server, and its labels name no claim of this cluster
            and no customer's claim
  unsure    no PersistentVolume has it, but it may still be wanted: the line says why
  released  a PersistentVolume has it, whose claim is gone
  used      a PersistentVolume has it. Detached is normal: a suspended service's disk waits like that

A volume's id alone does not say this. A bounded disk's PersistentVolume names its volume
`bounded-ext4-v1:<id>` (deploy/hcloud-csi/bounded-ext4.patch), so a comparison with bare ids calls
customers' disks unused. A handle in a form this script does not know stops it.

It prints no customer's name: their volumes read "customer data" with the PersistentVolume's name.
--public-log prints the counts and the missing volumes alone, for a log that anyone can read; pipe it
through scripts/ops/lib/public_log.py as well, which hashes the ids.

It sends Hetzner GET requests and runs `kubectl get`, nothing else: it cannot delete or change a volume.

Env: KUBECONFIG    the cluster's kubeconfig (scripts/ops/fetch-app-kubeconfig.sh writes one). Required:
                   against another cluster, every volume would read unused
     HCLOUD_TOKEN  Hetzner Cloud API token; unset, it is read from the repository's .env
Exit: 0 every PersistentVolume has its volume; 1 one has not, which is lost data; 2 either side could not
be read in full, and no list is printed.
"""
import argparse
import datetime
import http.client
import json
import os
import pathlib
import re
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts/ops/lib"))
from public_log import COMPONENT_NAMESPACES  # noqa: E402

DRIVER = "csi.hetzner.cloud"
HANDLE = re.compile(r"(?:bounded-ext4-v1:)?([1-9][0-9]*)")
STATES = ("unused", "unsure", "released", "used")
# A PersistentVolume and its volume come and go a moment apart, so one that looks lost gets a second look.
SECOND_LOOK_SECONDS = 15
LOAD_TOKEN = '. scripts/ops/lib/env-file.sh && bex_load_env ./.env >/dev/null && printf %s "${HCLOUD_TOKEN:-}"'


class Unreadable(Exception):
    """One side could not be read in full, so there is nothing safe to say about any volume."""


def connect():
    return http.client.HTTPSConnection("api.hetzner.cloud", timeout=30)


def hetzner_token():
    token = os.environ.get("HCLOUD_TOKEN") or subprocess.run(
        ["bash", "-c", LOAD_TOKEN], cwd=ROOT, stdout=subprocess.PIPE, text=True, check=False).stdout
    # http.client quotes a header it refuses, so a malformed token must not reach it.
    if not re.fullmatch(r"[A-Za-z0-9]+", token):
        raise Unreadable("HCLOUD_TOKEN is not a Hetzner API token (unset, empty or malformed)")
    return token


def hetzner_volumes(token):
    """Every volume of the project by id, from every page."""
    volumes, page = {}, 1
    while page:
        connection = connect()
        try:
            connection.request("GET", f"/v1/volumes?per_page=50&sort=id:asc&page={page}",
                               headers={"Authorization": "Bearer " + token})
            response = connection.getresponse()
            body = response.read()
        finally:
            connection.close()
        if response.status != 200:
            raise Unreadable(f"Hetzner answered HTTP {response.status} to page {page} of the volumes")
        body = json.loads(body)
        volumes.update((volume["id"], volume) for volume in body["volumes"])
        pagination = body["meta"]["pagination"]
        if pagination["next_page"] is not None and pagination["next_page"] <= page:
            raise Unreadable(f"page {page} of the volumes points back to page {pagination['next_page']}")
        page = pagination["next_page"]
    if len(volumes) != pagination["total_entries"]:
        raise Unreadable(f"Hetzner listed {len(volumes)} of {pagination['total_entries']} volumes")
    return volumes


def kubectl_list(*resource):
    try:
        done = subprocess.run(["kubectl", "get", *resource, "-o", "json", "--request-timeout=60s"],
                              capture_output=True, text=True, timeout=180, check=False)
    except FileNotFoundError:
        raise Unreadable("kubectl is not on your PATH") from None
    if done.returncode != 0:
        raise Unreadable(f"kubectl could not list the {resource[0]}: {done.stderr.strip()}")
    return json.loads(done.stdout)["items"]


def look(token):
    """(volumes by id, [(volume id, PersistentVolume)], {(namespace, claim)}).

    Hetzner is read first. A volume is made for a claim that exists already, so one made at any moment
    of this has its claim in the later read, and is never taken for a leftover.
    """
    volumes = hetzner_volumes(token)
    holders = []
    for pv in kubectl_list("persistentvolumes"):
        csi = pv["spec"].get("csi") or {}
        if csi.get("driver") != DRIVER:
            continue
        handle = HANDLE.fullmatch(csi["volumeHandle"])
        if not handle:
            raise Unreadable(f"PersistentVolume {pv['metadata']['name']} names its volume in a form this script "
                             "does not know: teach HANDLE to read it")
        holders.append((int(handle[1]), pv))
    claims = {(claim["metadata"]["namespace"], claim["metadata"]["name"])
              for claim in kubectl_list("persistentvolumeclaims", "--all-namespaces")}
    if (volumes or holders) and not volumes.keys() & {volume_id for volume_id, _ in holders}:
        raise Unreadable(f"none of the project's {len(volumes)} volumes is on one of the cluster's {len(holders)} "
                         "PersistentVolumes: the token and the kubeconfig belong to different clusters, or every "
                         "volume is lost")
    return volumes, holders, claims


def lost(volumes, holders):
    return {(volume_id, pv["metadata"]["name"]) for volume_id, pv in holders if volume_id not in volumes}


def contents(namespace, claim, pv_name):
    """What a volume holds: a platform claim by name, anything else without one."""
    return f"{namespace}/{claim}" if namespace in COMPONENT_NAMESPACES else f"customer data ({pv_name})"


def pv_contents(pv):
    claim = pv["spec"].get("claimRef") or {}
    return contents(claim.get("namespace"), claim.get("name"), pv["metadata"]["name"])


def judge(volume, pvs, claims):
    """(state, what it holds and why) of one volume, given the PersistentVolumes that have it."""
    for pv in pvs:
        if pv["status"]["phase"] not in ("Released", "Failed"):
            return "used", pv_contents(pv)
    if pvs:
        return "released", f"{pv_contents(pvs[0])}: the claim is gone, the PersistentVolume is kept " \
                           f"({pvs[0]['spec']['persistentVolumeReclaimPolicy']})"
    # The CSI driver labels a volume with the claim it was made for.
    namespace, claim = (volume["labels"].get(label) for label in ("pvc-namespace", "pvc-name"))
    labelled = namespace is not None or claim is not None
    holds = contents(namespace, claim, volume["labels"].get("pv-name", "no name")) if labelled else "no claim label"
    if volume["server"] is not None:
        return "unsure", f"{holds}: a server has it attached"
    if (namespace, claim) in claims:
        return "unsure", f"{holds}: the claim exists but is not on this volume, which may hold its older data"
    if labelled and namespace not in COMPONENT_NAMESPACES:
        return "unsure", f"{holds}: this cluster has no such claim. Was the service deleted, or its claim lost?"
    return "unused", holds


def table(volumes, holders, claims, now):
    """One row per volume, in the order of STATES."""
    rows = []
    for volume_id, volume in sorted(volumes.items()):
        state, holds = judge(volume, [pv for held, pv in holders if held == volume_id], claims)
        created = datetime.datetime.fromisoformat(volume["created"].replace("Z", "+00:00"))
        rows.append((state, f"HC_Volume_{volume_id}", "no" if volume["server"] is None else "yes",
                     "yes" if volume["protection"]["delete"] else "no", f"{volume['size']} GB",
                     f"{(now - created).days}d", holds))
    return sorted(rows, key=lambda row: STATES.index(row[0]))


def report(rows, holders, missing, public):
    count = {state: sum(row[0] == state for row in rows) for state in STATES}
    detached = sum(row[0] == "used" and row[2] == "no" for row in rows)
    lines = [f"{len(rows)} volumes: {count['used']} used ({detached} detached), {count['released']} released, "
             f"{count['unsure']} unsure, {count['unused']} unused",
             f"{len(holders)} PersistentVolumes: {len(missing)} without their volume"]
    if not public:
        shown = [("STATE", "VOLUME", "ATTACHED", "PROTECTED", "SIZE", "AGE", "HOLDS"), *rows]
        widths = [max(len(row[column]) for row in shown) for column in range(6)]
        lines += ["", *("  ".join([*(cell.ljust(width) for cell, width in zip(row, widths)), row[6]]) for row in shown)]
        if count["unused"]:
            lines += ["", "Before you delete an unused volume, look for its number on the board: git grep <number> -- .pm"]
    for volume_id, pv in holders:
        if (volume_id, pv["metadata"]["name"]) in missing:
            lines.append(f"MISSING: PersistentVolume {pv['metadata']['name']} ({pv['status']['phase']}), "
                         f"{pv_contents(pv)}: Hetzner has no HC_Volume_{volume_id}")
    return "\n".join(lines)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--public-log", action="store_true", help="print the counts and the missing volumes alone")
    public = parser.parse_args(argv).public_log
    try:
        if not os.path.isfile(os.environ.get("KUBECONFIG", "")):
            raise Unreadable("KUBECONFIG names no file: run scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>")
        token = hetzner_token()
        volumes, holders, claims = look(token)
        missing = lost(volumes, holders)
        if missing:
            time.sleep(SECOND_LOOK_SECONDS)
            volumes, holders, claims = look(token)
            missing &= lost(volumes, holders)
        text = report(table(volumes, holders, claims, datetime.datetime.now(datetime.timezone.utc)),
                      holders, missing, public)
    except Exception as error:  # exit 1 says lost data, so no other failure may end in it
        why = str(error) if isinstance(error, Unreadable) else f"{type(error).__name__}: {error}"
        print(f"hcloud-volumes: no list: {why}", file=sys.stderr)
        return 2
    print(text)
    return 1 if missing else 0


if __name__ == "__main__":
    sys.exit(main())
