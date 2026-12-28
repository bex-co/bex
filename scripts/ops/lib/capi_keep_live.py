#!/usr/bin/env python3
"""Keep a pool on the fallback the cluster chose when the overlay is applied (w22/m1235).

  kubectl create --dry-run=client -o json -f OVERLAY > desired.json
  kubectl -n bex-capi get machinedeployments,kubeadmcontrolplanes -o json > live.json
  python3 scripts/ops/lib/capi_keep_live.py desired.json live.json > keep.json

Git names each pool's cx template. During a cx stock-out the pool runs a cpx
fallback, chosen in the cluster: a template whose bex.co/returns-to names the
cx template git names (docs/ADR053 § Fallback). Applied as it is, the overlay
would point that pool back at cx while Hetzner still refuses the type. So for
each MachineDeployment and KubeadmControlPlane whose live template is the
overlay's fallback for the template git names, this writes the overlay with
the live template kept, as a List for `kubectl apply -f`, and says so on
stderr. It writes nothing when no pool is on a fallback: the overlay then
applies as it is. Any other difference from git is applied over, as before.

scripts/ops/capi-apply.sh runs it; scripts/ops/test_capi_keep_live.py tests it.
"""

from __future__ import annotations

import json
import sys
from typing import Dict, Iterator, List, Optional

RETURNS_TO = "bex.co/returns-to"
POOLS = {"MachineDeployment", "KubeadmControlPlane"}


def objects(text: str) -> Iterator[dict]:
    """The objects of a kubectl JSON stream, or of a List."""
    decoder, at = json.JSONDecoder(), 0
    while True:
        while at < len(text) and text[at].isspace():
            at += 1
        if at == len(text):
            return
        obj, at = decoder.raw_decode(text, at)
        if obj.get("kind", "").endswith("List") and "items" in obj:
            yield from obj["items"]
        else:
            yield obj


def ref(obj: dict) -> Optional[dict]:
    """The infrastructureRef a pool's Machines are made from, in v1beta1 or v1beta2."""
    spec = obj.get("spec", {})
    holder = spec.get("machineTemplate") if obj.get("kind") == "KubeadmControlPlane" else spec.get("template")
    if not holder:
        return None
    return holder.get("infrastructureRef") or holder.get("spec", {}).get("infrastructureRef")


def keep_live(desired: List[dict], live: List[dict]) -> List[str]:
    """Point each pool on its fallback at the fallback, in place; one line per pool kept."""
    returns_to = {o["metadata"]["name"]: (o["metadata"].get("annotations") or {}).get(RETURNS_TO)
                  for o in desired if o.get("kind") == "HCloudMachineTemplate"}
    running: Dict[tuple, str] = {}
    for obj in live:
        live_ref = ref(obj)
        if obj.get("kind") in POOLS and live_ref:
            running[(obj["kind"], obj["metadata"]["name"])] = live_ref.get("name", "")
    kept = []
    for obj in desired:
        if obj.get("kind") not in POOLS:
            continue
        name, git_ref = obj["metadata"]["name"], ref(obj)
        live_name = running.get((obj["kind"], name))
        if git_ref and live_name and returns_to.get(live_name) == git_ref["name"]:
            kept.append(f"{obj['kind']} {name}: keeping its fallback {live_name}, which the cluster runs while "
                        f"Hetzner is out of the type of {git_ref['name']}; the cx-return CronJob moves it back")
            git_ref["name"] = live_name
    return kept


def main(argv: List[str]) -> int:
    if len(argv) != 2:
        print(__doc__.strip().splitlines()[2].strip(), file=sys.stderr)
        return 2
    with open(argv[0], encoding="utf-8") as f:
        desired = list(objects(f.read()))
    with open(argv[1], encoding="utf-8") as f:
        live = list(objects(f.read()))
    kept = keep_live(desired, live)
    for line in kept:
        print(line, file=sys.stderr)
    if kept:
        json.dump({"apiVersion": "v1", "kind": "List", "items": desired}, sys.stdout)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
