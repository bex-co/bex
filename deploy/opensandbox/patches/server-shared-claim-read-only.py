"""bex's carried patch to the OpenSandbox server's PVC mounts (w8-routine/m986).

A sandbox mounts each of its shared filesystems as one subPath of its
namespace's one claim, `shared-filesystems` (lego/backend/internal/sandbox
sharedFilesystemVolume, up to four per sandbox). Render's mounts are read-only
or read-write one by one ("Whether the sandbox can only read the filesystem.
Writes to a read-only mount fail. Other sandboxes can still mount the same
filesystem read-write.", CLI v2.46.0 SandboxSharedFilesystem.readOnly), so one
sandbox can mount one filesystem read-only and another read-write.

The server (opensandbox_server/services/k8s/volume_helper.py, 0.2.2) refuses
that: `ensure_shared_pvc_read_only_policy` raises for two mounts of one claim
with different `read_only`, because `apply_volumes_to_pod_spec` adds one pod
volume per claim and sets its `persistentVolumeClaim.readOnly` from the first
mount, and a read-only pod volume would make every mount of it read-only.
Kubernetes also honours `readOnly` on each container volumeMount, which the
server already sets from each mount.

This patch keeps the per-mount `readOnly` and sets the pod volume's
`persistentVolumeClaim.readOnly` only when every mount of the claim is
read-only, so mixed mounts no longer contradict each other and the policy
check passes them. A read-only mount stays read-only: its own volumeMount says
so.

server.Dockerfile runs this right after installing the server. It edits the
installed module, then builds the pod spec of mixed, all read-only and all
read-write mounts, failing the build when either the edit or a check fails.
Drop it once upstream allows mixed mounts of one claim.
"""

import importlib.util
import pathlib
import sys

POLICY_ANCHOR = """        pvc_claim_name = vol.pvc.claim_name
        if pvc_claim_name in pvc_to_read_only:
            if pvc_to_read_only[pvc_claim_name] != vol.read_only:
                _raise_mixed_pvc_read_only_policy(pvc_claim_name)
            continue

        pvc_to_read_only[pvc_claim_name] = vol.read_only
"""

POLICY_PATCHED = """        # bex: mixed mounts of one claim are allowed; the pod volume is
        # read-only only when every mount of it is (_bex_claim_read_only).
        pvc_to_read_only[vol.pvc.claim_name] = _bex_claim_read_only(volumes, vol.pvc.claim_name)
"""

VOLUME_ANCHOR = """                pod_volumes.append({
                    "name": vol_name,
                    "persistentVolumeClaim": {
                        "claimName": pvc_claim_name,
                        "readOnly": vol.read_only,
                    },
                })"""

VOLUME_PATCHED = """                pod_volumes.append({
                    "name": vol_name,
                    "persistentVolumeClaim": {
                        "claimName": pvc_claim_name,
                        "readOnly": _bex_claim_read_only(volumes, pvc_claim_name),
                    },
                })"""

HELPERS = '''

def _bex_claim_read_only(volumes, pvc_claim_name):
    """bex: whether every mount of the claim is read-only, which is when its pod
    volume may be: each mount's own volumeMount carries its read_only."""
    return all(
        vol.read_only
        for vol in volumes
        if vol.pvc is not None and vol.pvc.claim_name == pvc_claim_name
    )
'''


def module_path() -> pathlib.Path:
    spec = importlib.util.find_spec("opensandbox_server")
    if spec is None or not spec.submodule_search_locations:
        sys.exit("opensandbox_server is not installed")
    root = pathlib.Path(list(spec.submodule_search_locations)[0])
    return root / "services" / "k8s" / "volume_helper.py"


def patch(path: pathlib.Path) -> None:
    source = path.read_text()
    if source.count(POLICY_ANCHOR) != 1:
        sys.exit(f"{path}: ensure_shared_pvc_read_only_policy changed upstream; re-author this patch")
    if source.count(VOLUME_ANCHOR) != 1:
        sys.exit(f"{path}: apply_volumes_to_pod_spec's PVC volume changed upstream; re-author this patch")
    if "_bex_claim_read_only" in source:
        sys.exit(f"{path}: already patched")
    source = source.replace(POLICY_ANCHOR, POLICY_PATCHED, 1)
    source = source.replace(VOLUME_ANCHOR, VOLUME_PATCHED, 1)
    path.write_text(source.rstrip("\n") + "\n" + HELPERS)


def check() -> None:
    from opensandbox_server.api.schema import Volume
    from opensandbox_server.services.k8s.volume_helper import (
        apply_volumes_to_pod_spec,
        ensure_shared_pvc_read_only_policy,
    )

    def mount(sfs, path, read_only):
        return Volume.model_validate({
            "name": sfs,
            "pvc": {"claimName": "shared-filesystems", "createIfNotExists": True},
            "mountPath": path,
            "readOnly": read_only,
            "subPath": sfs,
        })

    def pod_of(volumes):
        ensure_shared_pvc_read_only_policy(volumes)
        spec = {"containers": [{"name": "sandbox", "volumeMounts": []}], "volumes": []}
        apply_volumes_to_pod_spec(spec, volumes)
        claims = [v for v in spec["volumes"] if "persistentVolumeClaim" in v]
        mounts = {m["mountPath"]: m["readOnly"] for m in spec["containers"][0]["volumeMounts"]}
        return claims, mounts

    cases = [
        ([mount("sfs-a", "/data", True), mount("sfs-b", "/scratch", False)], False, {"/data": True, "/scratch": False}),
        ([mount("sfs-a", "/data", False), mount("sfs-b", "/ro", True)], False, {"/data": False, "/ro": True}),
        ([mount("sfs-a", "/data", True), mount("sfs-b", "/ro", True)], True, {"/data": True, "/ro": True}),
        ([mount("sfs-a", "/data", False)], False, {"/data": False}),
        ([mount("sfs-a", "/data", True)], True, {"/data": True}),
    ]
    for volumes, want_claim, want_mounts in cases:
        claims, mounts = pod_of(volumes)
        if len(claims) != 1 or claims[0]["persistentVolumeClaim"]["readOnly"] != want_claim:
            sys.exit(f"{want_mounts}: pod volumes {claims}, want one claim with readOnly {want_claim}")
        if mounts != want_mounts:
            sys.exit(f"volume mounts {mounts}, want {want_mounts}")


if __name__ == "__main__":
    patch(module_path())
    check()
    print("mixed read-only and read-write mounts of one claim patched")
