"""bex's carried patch to the OpenSandbox server's create (w6/536).

A Kubernetes create waits for its sandbox: `_wait_for_sandbox_ready`
(opensandbox_server/services/k8s/kubernetes_service.py, 0.2.2) reads the
BatchSandbox once a second and answers once it reads `Running` or `Allocated`.
A sandbox can run and be suspended between two of those reads: bex-api reads
each sandbox itself, so a client that polls a new one (`render sandboxes create
--wait` does, from every 250 ms) sees it running first and may suspend it at
once. The create then read `Pausing` and `Paused` until
`sandbox_create_timeout_seconds` was over, deleted the sandbox with its disk
and answered 504.

This patch answers the create on `Pausing`, `Paused` and `Resuming` too, with
that state: only a sandbox that has run can be paused (`pause_sandbox` refuses
one that is not in phase Succeed). A sandbox that failed, that is still
starting or that is gone is waited for as before.

server.Dockerfile runs this right after installing the server. It edits the
installed module, then runs the wait over scripted reads, failing the build
when either the edit or a check fails. Drop it once upstream's create answers
for a paused sandbox.
"""

import asyncio
import importlib.util
import pathlib
import sys

ANCHOR = """                if current_state in ("Running", "Allocated"):
                    return workload
"""

PATCHED = """                # bex: a sandbox suspended since the last read has run.
                if current_state in ("Running", "Allocated", "Pausing", "Paused", "Resuming"):
                    return workload
"""


def module_path() -> pathlib.Path:
    spec = importlib.util.find_spec("opensandbox_server")
    if spec is None or not spec.submodule_search_locations:
        sys.exit("opensandbox_server is not installed")
    root = pathlib.Path(list(spec.submodule_search_locations)[0])
    return root / "services" / "k8s" / "kubernetes_service.py"


def patch(path: pathlib.Path) -> None:
    source = path.read_text()
    if PATCHED in source:
        sys.exit(f"{path}: already patched")
    if source.count(ANCHOR) != 1:
        sys.exit(f"{path}: _wait_for_sandbox_ready changed upstream; re-author this patch")
    path.write_text(source.replace(ANCHOR, PATCHED, 1))


def check() -> None:
    from fastapi import HTTPException
    from opensandbox_server.services.k8s.batchsandbox_provider import BatchSandboxProvider
    from opensandbox_server.services.k8s.kubernetes_service import KubernetesSandboxService

    class Provider(BatchSandboxProvider):
        """The real get_status over scripted reads; the last one repeats."""

        def __init__(self, phases):
            self.phases = list(phases)

        def get_workload(self, sandbox_id, namespace):
            phase = self.phases.pop(0) if len(self.phases) > 1 else self.phases[0]
            if phase is None:
                return None
            return {
                "metadata": {"creationTimestamp": "2026-12-30T08:00:00Z"},
                "status": {"phase": phase, "replicas": 1, "ready": 0, "allocated": 1},
            }

    def wait(phases):
        # The wait reads no other service state; skip the k8s client.
        service = object.__new__(KubernetesSandboxService)
        service.workload_provider = Provider(phases)
        service._resolve_namespace = lambda: "tenant"
        try:
            workload = asyncio.run(
                service._wait_for_sandbox_ready("sandbox", timeout_seconds=0.2, poll_interval_seconds=0.01)
            )
        except HTTPException as err:
            return err.status_code
        return service.workload_provider.get_status(workload)["state"]

    cases = [
        (["Pending", "Succeed"], "Running"),
        (["Pending", "Pausing"], "Pausing"),
        (["Pending", "Paused"], "Paused"),
        (["Pending", "Resuming"], "Resuming"),
        # Still starting, failed, or terminated since: not a sandbox to answer.
        (["Pending"], 504),
        (["Pending", "Failed"], 504),
        (["Pending", None], 504),
    ]
    for phases, want in cases:
        got = wait(phases)
        if got != want:
            sys.exit(f"create over phases {phases}: got {got}, want {want}")


if __name__ == "__main__":
    patch(module_path())
    check()
    print("a create answers for a sandbox suspended since it started")
