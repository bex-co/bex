"""bex's carried patch to the OpenSandbox server's BatchSandbox status.

`BatchSandboxProvider.get_status`
(opensandbox_server/services/k8s/batchsandbox_provider.py) answers every
sandbox's `status.lastTransitionAt` with the BatchSandbox's
`metadata.creationTimestamp`, whatever transition it last made. The controller
does record when each one completed: `applyBatchSandboxPhaseConditions` sets the
phase's condition (Ready once running, Paused once paused, Progressing while
pausing or resuming, a *Failed condition on failure) with its own
`lastTransitionTime`.

This patch answers that condition's `lastTransitionTime`, and the creation time
only where no condition dates the state (Pending, or no condition yet). bex's
sandbox timeline then dates a suspend's or a resume's completion when the
controller made it, not when bex next polled
(lego/backend/internal/sandbox/events.go settleLifecycle).

A sandbox whose Pod was lost while a pause was being saved (phase Failed with a
true PauseFailed or ResumeFailed condition of reason PodNotFound) answers reason
PAUSE_FAILED too: what it held unsaved is gone, and bex says so.

A running sandbox whose last pause could not be saved (phase Succeed with a true
PauseFailed condition, controller-save-failure.patch) also answers reason
PAUSE_FAILED, the controller's message, and that condition's time: upstream's
answer is the same as for one that never paused, and bex must put back what it
changed ahead of the pause (lego/backend/internal/sandbox/save_failure.go).

server.Dockerfile runs this right after installing the server. It edits the
installed module, then derives the status of BatchSandboxes in each phase,
failing the build when either the edit or a check fails. Drop it once upstream
dates transitions itself.
"""

import importlib.util
import pathlib
import sys

PHASE_ANCHOR = """        if phase in phase_map:
            state, reason, message = phase_map[phase]
            return {
                "state": state,
                "reason": reason,
                "message": message,
                "last_transition_at": creation_timestamp,
            }"""

PHASE_PATCHED = """        if phase in phase_map:
            state, reason, message = phase_map[phase]
            conditions = status.get("conditions", [])
            if state == "Running" and self._has_true_condition(conditions, "PauseFailed"):
                return {
                    "state": state,
                    "reason": "PAUSE_FAILED",
                    "message": self._first_true_condition_message(conditions, ["PauseFailed"]) or message,
                    "last_transition_at": _bex_transition_at(status, ("PauseFailed",), creation_timestamp),
                }
            if state == "Failed" and _bex_lost_in_pause(conditions):
                reason = "PAUSE_FAILED"
            return {
                "state": state,
                "reason": reason,
                "message": message,
                "last_transition_at": _bex_transition_at(
                    status, _BEX_PHASE_CONDITIONS.get(phase, ()), creation_timestamp
                ),
            }"""

FALLBACK_ANCHOR = """        return {
            "state": state,
            "reason": reason,
            "message": message,
            "last_transition_at": creation_timestamp,
        }
"""

FALLBACK_PATCHED = """        return {
            "state": state,
            "reason": reason,
            "message": message,
            "last_transition_at": _bex_transition_at(
                status, ("Ready",) if state == "Running" else (), creation_timestamp
            ),
        }
"""

HELPERS = '''

# bex: the condition whose lastTransitionTime dates each BatchSandbox phase, as
# the controller's applyBatchSandboxPhaseConditions sets them.
_BEX_PHASE_CONDITIONS = {
    "Succeed": ("Ready",),
    "Running": ("Ready",),
    "Pausing": ("Progressing",),
    "Paused": ("Paused",),
    "Resuming": ("Progressing",),
    "Failed": ("PodFailed", "ResumeFailed", "PauseFailed"),
}


def _bex_lost_in_pause(conditions):
    """Whether the Pod went while a pause was being saved (the controller's
    recoverFailedPause)."""
    return any(
        cond.get("type") in ("PauseFailed", "ResumeFailed")
        and cond.get("status") == "True"
        and cond.get("reason") == "PodNotFound"
        for cond in conditions
    )


def _bex_transition_at(status, condition_types, fallback):
    """The lastTransitionTime of the first true condition of condition_types."""
    conditions = status.get("conditions") or []
    for condition_type in condition_types:
        for cond in conditions:
            if (
                cond.get("type") == condition_type
                and cond.get("status") == "True"
                and cond.get("lastTransitionTime")
            ):
                return cond["lastTransitionTime"]
    return fallback
'''


def module_path() -> pathlib.Path:
    spec = importlib.util.find_spec("opensandbox_server")
    if spec is None or not spec.submodule_search_locations:
        sys.exit("opensandbox_server is not installed")
    root = pathlib.Path(list(spec.submodule_search_locations)[0])
    return root / "services" / "k8s" / "batchsandbox_provider.py"


def patch(path: pathlib.Path) -> None:
    source = path.read_text()
    if source.count(PHASE_ANCHOR) != 1:
        sys.exit(f"{path}: get_status's phase branch changed upstream; re-author this patch")
    if source.count(FALLBACK_ANCHOR) != 1:
        sys.exit(f"{path}: get_status's pod fallback changed upstream; re-author this patch")
    if "_bex_transition_at" in source:
        sys.exit(f"{path}: already patched")
    source = source.replace(PHASE_ANCHOR, PHASE_PATCHED, 1)
    source = source.replace(FALLBACK_ANCHOR, FALLBACK_PATCHED, 1)
    path.write_text(source.rstrip("\n") + "\n" + HELPERS)


def check() -> None:
    from opensandbox_server.services.k8s.batchsandbox_provider import BatchSandboxProvider

    # get_status reads no provider state on these paths; skip the k8s client.
    provider = object.__new__(BatchSandboxProvider)
    created = "2026-12-10T08:00:00Z"

    def status_of(phase, conditions, annotations=None):
        workload = {
            "metadata": {"creationTimestamp": created, "annotations": annotations or {}},
            "status": {"phase": phase, "conditions": conditions, "ready": 1, "replicas": 1},
        }
        return provider.get_status(workload)

    def cond(kind, at, status="True"):
        return {"type": kind, "status": status, "lastTransitionTime": at}

    cases = [
        ("Paused", [cond("Paused", "2026-12-10T08:05:01Z")], "Paused", "2026-12-10T08:05:01Z"),
        ("Succeed", [cond("Ready", "2026-12-10T08:09:07Z")], "Running", "2026-12-10T08:09:07Z"),
        ("Resuming", [cond("Progressing", "2026-12-10T08:09:00Z")], "Resuming", "2026-12-10T08:09:00Z"),
        ("Failed", [cond("ResumeFailed", "2026-12-10T08:10:00Z")], "Failed", "2026-12-10T08:10:00Z"),
        # No true condition of the phase's kind dates it: the creation time.
        ("Pending", [cond("Progressing", "2026-12-10T08:00:01Z")], "Pending", created),
        ("Paused", [cond("Paused", "2026-12-10T08:05:01Z", "False")], "Paused", created),
        ("Succeed", [], "Running", created),
    ]
    for phase, conditions, want_state, want_at in cases:
        got = status_of(phase, conditions)
        if got["state"] != want_state or got["last_transition_at"] != want_at:
            sys.exit(f"phase {phase} {conditions}: got {got}, want {want_state} at {want_at}")

    save_failed = dict(cond("PauseFailed", "2026-12-10T08:15:03Z"), message="Job was active longer than specified deadline")
    ready = cond("Ready", "2026-12-10T08:15:02Z")
    got = status_of("Succeed", [ready, save_failed])
    want = {
        "state": "Running",
        "reason": "PAUSE_FAILED",
        "message": "Job was active longer than specified deadline",
        "last_transition_at": "2026-12-10T08:15:03Z",
    }
    if got != want:
        sys.exit(f"running after a failed pause: got {got}, want {want}")
    if status_of("Succeed", [ready])["reason"] != "RUNNING":
        sys.exit("a running sandbox with no failed pause no longer answers RUNNING")
    lost = dict(cond("PauseFailed", "2026-12-10T08:16:00Z"), reason="PodNotFound", message="lost")
    if status_of("Failed", [lost])["reason"] != "PAUSE_FAILED":
        sys.exit("a sandbox lost while its pause was saved does not say so")
    if status_of("Failed", [cond("PodFailed", "2026-12-10T08:16:00Z")])["reason"] != "FAILED":
        sys.exit("a failed sandbox no longer answers FAILED")
    if status_of("Paused", [save_failed])["reason"] != "PAUSED":
        sys.exit("a paused sandbox no longer answers PAUSED")

    endpoints = {"sandbox.opensandbox.io/endpoints": '["10.0.0.7"]'}
    got = status_of("", [cond("Ready", "2026-12-10T08:02:00Z")], endpoints)
    if got["state"] != "Running" or got["last_transition_at"] != "2026-12-10T08:02:00Z":
        sys.exit(f"phaseless ready pod: got {got}, want Running at its Ready condition")


if __name__ == "__main__":
    patch(module_path())
    check()
    print("BatchSandbox lastTransitionAt patched to the phase condition's time")
