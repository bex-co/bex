"""bex's carried patch to the OpenSandbox server's resume.

A resumed sandbox runs in a new Pod, which the controller builds from the
BatchSandbox's `spec.template` (`GetPodFromTemplate` copies the template's
labels; `continueResume` rewrites only its container images). The server's
`PATCH /sandboxes/{id}/metadata` merges into the BatchSandbox's own
`metadata.labels` and nothing else, so a label bex-api stamps ahead of a resume
never reaches the resumed Pod.

bex-api stamps `bex.co/sandbox-https` ahead of every resume
(lego/backend/internal/sandbox/lifetime.go beforeResume, w8-routine/m989):
whether an allow-all group sandbox's TCP 443 reaches the credential broker,
read from its group's credentials as it starts again, which is when Render's
sandbox "reloads its credential configuration"
(render.com/docs/sandboxes-brokered-credentials, FAQ). This patch carries that
one label from the BatchSandbox's `metadata.labels` into
`spec.template.metadata.labels` in the same merge patch that sets
`spec.pause=false`, or `spec.pause=nil` ahead of a retried resume's bridge, so
the controller sees a single spec change and starts the Pod with the label. A
BatchSandbox without the label drops it from the template. No other label is
carried, and a spec write while the sandbox stays paused is never made.

server.Dockerfile runs this right after installing the server. It edits the
installed module, then resumes stand-in BatchSandboxes, failing the build when
either the edit or a check fails. Drop it once upstream resumes a sandbox with
its BatchSandbox's labels.
"""

import importlib.util
import pathlib
import sys

RESUME_ANCHOR = """        if resume_failed:
            self._patch_pause_with_retry_bridge(sandbox_id, namespace, False)
            logger.info("Patched BatchSandbox %s retry bridge spec.pause=nil->false", sandbox_id)
        else:
            self.patch_workload(sandbox_id, namespace, {"spec": {"pause": False}})
            logger.info("Patched BatchSandbox %s spec.pause=false", sandbox_id)
"""

RESUME_PATCHED = """        if resume_failed:
            # bex: the template's labels change with the bridge's pause=nil.
            self.patch_workload(sandbox_id, namespace, _bex_resume_spec(batchsandbox, None))
            self._patch_pause_with_retry_bridge(sandbox_id, namespace, False)
            logger.info("Patched BatchSandbox %s retry bridge spec.pause=nil->false", sandbox_id)
        else:
            self.patch_workload(sandbox_id, namespace, _bex_resume_spec(batchsandbox, False))
            logger.info("Patched BatchSandbox %s spec.pause=false", sandbox_id)
"""

HELPERS = '''

# bex: the labels bex-api stamps on a BatchSandbox ahead of a resume, which the
# resumed Pod must carry (w8-routine/m989).
_BEX_RESUME_TEMPLATE_LABELS = ("bex.co/sandbox-https",)


def _bex_resume_spec(batchsandbox, pause):
    """bex: a resume's spec merge patch: spec.pause, and each of
    _BEX_RESUME_TEMPLATE_LABELS carried from the BatchSandbox's metadata.labels
    into the Pod template the controller starts the resumed Pod from (None
    removes one the BatchSandbox lacks)."""
    labels = (batchsandbox.get("metadata") or {}).get("labels") or {}
    carried = {key: labels.get(key) for key in _BEX_RESUME_TEMPLATE_LABELS}
    return {"spec": {"pause": pause, "template": {"metadata": {"labels": carried}}}}
'''


def module_path() -> pathlib.Path:
    spec = importlib.util.find_spec("opensandbox_server")
    if spec is None or not spec.submodule_search_locations:
        sys.exit("opensandbox_server is not installed")
    root = pathlib.Path(list(spec.submodule_search_locations)[0])
    return root / "services" / "k8s" / "batchsandbox_provider.py"


def patch(path: pathlib.Path) -> None:
    source = path.read_text()
    if source.count(RESUME_ANCHOR) != 1:
        sys.exit(f"{path}: BatchSandboxProvider.resume_sandbox's spec.pause patch changed upstream; re-author this patch")
    if "_bex_resume_spec" in source:
        sys.exit(f"{path}: already patched")
    source = source.replace(RESUME_ANCHOR, RESUME_PATCHED, 1)
    path.write_text(source.rstrip("\n") + "\n" + HELPERS)


def check() -> None:
    from opensandbox_server.services.k8s.batchsandbox_provider import BatchSandboxProvider

    key = "bex.co/sandbox-https"

    def resume(labels, phase="Paused", conditions=()):
        workload = {
            "metadata": {"name": "sbx", "labels": labels},
            "spec": {"pause": True},
            "status": {"phase": phase, "conditions": list(conditions)},
        }
        patches = []
        provider = BatchSandboxProvider.__new__(BatchSandboxProvider)
        provider.get_workload = lambda sandbox_id, namespace: workload

        def patch_workload(sandbox_id, namespace, body):
            patches.append(body)
            workload["spec"]["pause"] = body["spec"]["pause"]
            return workload

        provider.patch_workload = patch_workload
        try:
            provider.resume_sandbox("sbx", "tea-sandbox")
        except ValueError:
            return None
        return patches

    def carried(value, pause):
        return {"spec": {"pause": pause, "template": {"metadata": {"labels": {key: value}}}}}

    for value in ("direct", "brokered", None):
        labels = {"bex.co/sandbox-id": "sbx-1"} if value is None else {"bex.co/sandbox-id": "sbx-1", key: value}
        got = resume(labels)
        if got != [carried(value, False)]:
            sys.exit(f"resume with {key}={value!r}: patches {got}, want {[carried(value, False)]}")
        retried = resume(labels, conditions=[{"type": "ResumeFailed", "status": "True"}])
        want = [carried(value, None), {"spec": {"pause": None}}, {"spec": {"pause": False}}]
        if retried != want:
            sys.exit(f"retried resume with {key}={value!r}: patches {retried}, want {want}")
    if resume({key: "direct"}, phase="Succeed") is not None:
        sys.exit("a running sandbox's resume was not refused")


if __name__ == "__main__":
    patch(module_path())
    check()
    print("resume carries bex.co/sandbox-https into the Pod template patched")
