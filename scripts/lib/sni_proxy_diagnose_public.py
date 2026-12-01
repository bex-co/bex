#!/usr/bin/env python3
"""The SNI proxy DaemonSets' state for a public log (w1/195), printed by
`scripts/operator-pins.sh wait` after it failed:

  sni_proxy_diagnose_public.py <daemonset>=<pinned image> ...

For each DaemonSet: its counts, whether its template carries the pinned image,
its events, and, for each node without a Ready pod of the current template,
whether an old pod there is Ready, every pod's conditions and container states,
each new pod's events and its current and previous logs, and the node. It reads
once, never waits, and stops reading after BUDGET_SECONDS
($SNI_PROXY_DIAGNOSE_SECONDS, default 60).

This repository's run logs are public (docs/ADR019-infra-credentials.md
§Decision 5), and the proxies log what their clients send: client addresses,
SNI hostnames, `<namespace>/<database>/<host label>` routes, Key Value ids, and
a datastore's own allowlist entries in an error. An event about pulling an
image can quote a signed download URL. So text from a log or an event prints
only as
  - a message of LOG_MESSAGES, compared as a whole, without its fields,
  - a label of ERROR_CLASSES, for an error it contains,
  - numbers read out of an event (a pull's duration and size, an HTTP status),
    or a Go source file and line out of a stack trace, and
  - the scheduler's and autoscaler's verdicts (VERDICT_REASONS).
Every other line is only counted. Node names become keyed hashes, and each line
passes through the redactor once more.
"""
from __future__ import annotations

import json
import os
import re
import sys
import time
from datetime import datetime, timezone
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import cluster_diagnose_public as cluster  # noqa: E402
from public_log import Redactor, cluster_key  # noqa: E402

NAMESPACE = "bex-system"
BUDGET_SECONDS = int(os.environ.get("SNI_PROXY_DIAGNOSE_SECONDS") or 60)
READ_SECONDS = 15
LOG_LINES = 2000
TEMPLATE_ANNOTATION = "deprecated.daemonset.template.generation"

# Start, failure and stop messages: literals in the proxies' own source
# (scripts/operator-pins.test.sh checks that), then in the libraries they run
# on. A message about one client is never listed.
PROXY_MESSAGES = frozenset({
    # cmd/pg-sni-proxy
    "BEX_DB_DOMAIN is unset — proxy will refuse all connections (no routing table)",
    "unable to create manager", "unable to set up Database watcher",
    "failed to generate no-SNI self-signed certificate",
    "failed to sync Database cache", "cache synced, starting TCP listener",
    "failed to listen", "accept error",
    # cmd/kv-sni-proxy
    "BEX_KV_DOMAIN is unset; proxy has no public routes",
    "create manager", "set up KeyValue watcher", "sync KeyValue cache", "listen", "accept",
    # both, and internal/sniproxy
    "invalid BEX_PROXY_PROTOCOL_TRUSTED_CIDRS", "invalid drain bound",
    "invalid integer env var; using default", "invalid duration env var; using default",
    "metrics listener failed", "manager exited", "drained",
})
LOG_MESSAGES = PROXY_MESSAGES | {
    # controller-runtime and client-go
    "unable to get kubeconfig", "Starting EventSource", "Starting Controller", "Starting workers",
    "failed to get informer from cache", "Failed to watch", "Could not wait for Cache to sync",
    "Reconciler error", "Observed a panic", "error received after stop sequence was engaged",
    "Wait completed, proceeding to shutdown the manager",
}
# The only events whose message prints. The kubelet's are the runtime's own text.
VERDICT_REASONS = frozenset({"FailedScheduling", "NotTriggerScaleUp", "TriggeredScaleUp"})
LOG_LEVELS = frozenset({"debug", "info", "warn", "error", "dpanic", "panic", "fatal"})
LOG_TIME_RE = re.compile(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:?\d\d)")
GO_CRASH_RE = re.compile(r"(panic|fatal error): ")
GO_FRAME_RE = re.compile(r"\t\S*?([A-Za-z0-9_]+\.go):(\d+)(?: |$)")
GO_FRAMES = 8

# What an error's text contains, lower case, and the label that stands for it.
ERROR_CLASSES = (
    ("connection refused", "connection refused"),
    ("connection reset", "connection reset"),
    ("i/o timeout", "i/o timeout"),
    ("deadline exceeded", "deadline exceeded"),
    ("tls handshake timeout", "TLS handshake timeout"),
    ("no route to host", "no route to host"),
    ("network is unreachable", "network unreachable"),
    ("no such host", "DNS name not found"),
    ("x509", "certificate error"),
    ("forbidden", "forbidden"),
    ("unauthorized", "unauthorized"),
    ("too many requests", "too many requests"),
    ("toomanyrequests", "too many requests"),
    ("could not find the requested resource", "API resource not found"),
    ("timed out waiting for cache", "cache sync timed out"),
    ("informer to sync", "cache sync timed out"),
    ("address already in use", "address already in use"),
    ("permission denied", "permission denied"),
    ("no space left on device", "no space left on device"),
    ("too many open files", "too many open files"),
    ("cannot allocate memory", "cannot allocate memory"),
    ("out of memory", "out of memory"),
    ("unexpected eof", "unexpected EOF"),
    ("manifest unknown", "image not found"),
    ("back-off pulling image", "image pull back-off"),
    ("back-off restarting", "restart back-off"),
    ("already present on machine", "image already on the node"),
    ("nil pointer dereference", "nil pointer dereference"),
    ("index out of range", "index out of range"),
    ("concurrent map", "concurrent map access"),
    ("all goroutines are asleep", "deadlock"),
    ("failed to setup network", "pod network setup failed"),
    ("failed to set up network", "pod network setup failed"),
    ("cilium", "Cilium error"),
    ("mountvolume", "volume mount failed"),
    ("(notfound)", "not found"),
    ("timeoutexpired", "kubectl timed out"),
)
DURATION = r"((?:\d+h)?(?:\d+m)?\d+(?:\.\d+)?m?s)"
PULL_TIME_RE = re.compile(rf" in {DURATION} \({DURATION} including waiting\)")
PULL_SIZE_RE = re.compile(r"Image size: (\d+) bytes")
HTTP_STATUS_RE = re.compile(r"statuscode: (\d{3})\b")

deadline = time.monotonic() + BUDGET_SECONDS


def classes(text: str) -> str:
    """The ERROR_CLASSES labels for `text`; nothing of the text itself."""
    text = text.lower()
    return ", ".join(dict.fromkeys(label for needle, label in ERROR_CLASSES if needle in text))


def read(*args: str, json_out: bool = True):
    """cluster.kubectl within what is left of the budget. An error is only its
    labels: kubectl's own text names the API server or kubelet it called."""
    left = int(deadline - time.monotonic())
    if left < 1:
        return None, f"not read: the {BUDGET_SECONDS} s for these diagnostics are used up"
    out, err = cluster.kubectl(*args, json_out=json_out, seconds=min(READ_SECONDS, left))
    return out, err and f"not read ({classes(err) or 'error text not shown'})"


def event_detail(ev: dict) -> str:
    """What an event's message says, in this file's own words and numbers."""
    if ev.get("reason") in VERDICT_REASONS:
        return ""  # event_line prints the message
    message = ev.get("message") or ""
    out = []
    if m := PULL_TIME_RE.search(message):
        out.append(f"pulled in {m.group(1)}, {m.group(2)} including waiting")
    if m := PULL_SIZE_RE.search(message):
        out.append(f"{m.group(1)} bytes")
    if m := HTTP_STATUS_RE.search(message):
        out.append(f"HTTP {m.group(1)}")
    if found := classes(message):
        out.append(found)
    return ": " + ", ".join(out) if out else ""


def log_entry(line: str) -> tuple[str, str] | None:
    """(what the line says, when) if it may be shown, else None."""
    try:
        entry = json.loads(line)
    except ValueError:
        entry = None
    if isinstance(entry, dict):
        msg = entry.get("msg")
        if not isinstance(msg, str) or msg not in LOG_MESSAGES:
            return None
        level = entry.get("level")
        shown = f'{level if isinstance(level, str) and level in LOG_LEVELS else "-"} "{msg}"'
        if entry.get("error"):
            shown += f" ({classes(str(entry['error'])) or 'error text not shown'})"
        when = str(entry.get("ts"))
        return shown, when if LOG_TIME_RE.fullmatch(when) else "-"
    if m := GO_CRASH_RE.match(line):
        return f"Go {m.group(1)} ({classes(line) or 'text not shown'})", "-"
    return None


def log_lines(text: str) -> list[str]:
    """A container log as its known messages, each once with its count and
    times, the first Go stack frames after a crash, and how many lines are left out."""
    seen: dict[str, list] = {}
    frames: list[str] = []
    crashed = False
    hidden = 0
    for line in text.splitlines():
        if crashed and (m := GO_FRAME_RE.match(line)):
            frames.append(f"{m.group(1)}:{m.group(2)}")
            continue
        entry = log_entry(line)
        if entry is None:
            hidden += bool(line.strip())
            continue
        shown, when = entry
        crashed = crashed or shown.startswith("Go ")
        stats = seen.setdefault(shown, [0, when, when])
        stats[0] += 1
        stats[2] = when
    out = [
        f"{shown} x{count}" + (f" at {start}" if start == end else f" from {start} to {end}")
        for shown, (count, start, end) in seen.items()
    ]
    if frames:
        out.append("Go frames: " + " ".join(frames[:GO_FRAMES]))
    out.append(f"{hidden} other lines not shown")
    return out


def is_ready(pod: dict) -> bool:
    conditions = (pod.get("status") or {}).get("conditions") or []
    return any(c.get("type") == "Ready" and c.get("status") == "True" for c in conditions)


def is_terminating(pod: dict) -> bool:
    return bool(pod["metadata"].get("deletionTimestamp"))


def pod_generation(pod: dict) -> str | None:
    return (pod["metadata"].get("labels") or {}).get("pod-template-generation")


def old_pod_verdict(old: list[dict]) -> str:
    if any(is_ready(p) and not is_terminating(p) for p in old):
        return "its old pod is Ready and not terminating, so the node still has a Ready pod"
    if any(is_ready(p) for p in old):
        return "its old pod is Ready but terminating"
    return "its old pod is not Ready" if old else "it has no old pod"


def emit_events(rep: cluster.Report, kind: str, name: str) -> None:
    events, err = read("get", "events", "-n", NAMESPACE, "--field-selector",
                       f"involvedObject.kind={kind},involvedObject.name={name}")
    if err:
        rep.emit(f"  {err}")
        return
    items = sorted(events.get("items") or [], key=cluster.event_time)
    if not items:
        rep.emit(f"  no events are left for this {kind}")
    for ev in items[-15:]:
        rep.emit(f"  {cluster.event_line(rep, ev, VERDICT_REASONS)}{event_detail(ev)}")


def emit_logs(rep: cluster.Report, pod: dict) -> None:
    name = pod["metadata"]["name"]
    statuses = (pod.get("status") or {}).get("containerStatuses") or []
    restarts = sum(cs.get("restartCount") or 0 for cs in statuses)
    started = restarts > 0 or any({"running", "terminated"} & set(cs.get("state") or {}) for cs in statuses)
    for title, flag, exists, absent in (
        ("current", (), started, "the container has not started"),
        ("previous", ("--previous",), restarts > 0, "no restarts"),
    ):
        if not exists:
            rep.emit(f"  {title} log: none, {absent}")
            continue
        text, err = read("logs", "-n", NAMESPACE, name, f"--tail={LOG_LINES}", *flag, json_out=False)
        rep.emit(f"  {title} log (last {LOG_LINES} lines):")
        for line in [err] if err else log_lines(text or ""):
            rep.emit(f"    {line}")


def emit_pod(rep: cluster.Report, pod: dict, template: str) -> None:
    meta, status = pod["metadata"], pod.get("status") or {}
    current = pod_generation(pod) == template
    rep.emit(
        f"{NAMESPACE}/{meta['name']}  {'new' if current else 'old'} (template generation {pod_generation(pod) or 'none'})"
        f"  phase={status.get('phase', 'Unknown')}  Ready={'yes' if is_ready(pod) else 'no'}"
        f"{'  terminating' if is_terminating(pod) else ''}  age={cluster.age(meta.get('creationTimestamp'), rep.now)}"
    )
    for cond in status.get("conditions") or []:
        if cond.get("status") != "True":
            rep.emit(f"  condition {cond.get('type')}={cond.get('status')} reason={cond.get('reason', '-')}"
                     f" for {cluster.age(cond.get('lastTransitionTime'), rep.now)}")
    for line in cluster.container_lines(pod):
        rep.emit(line)
    if current:
        emit_events(rep, "Pod", meta["name"])
        emit_logs(rep, pod)


def emit_daemonset(rep: cluster.Report, name: str, image: str, nodes: dict[str, dict]) -> None:
    rep.section(name)
    ds, err = read("get", "daemonset", name, "-n", NAMESPACE)
    if err:
        rep.emit(err)
        return
    meta, spec, status = ds["metadata"], ds.get("spec") or {}, ds.get("status") or {}
    template = (meta.get("annotations") or {}).get(TEMPLATE_ANNOTATION) or ""
    containers = ((spec.get("template") or {}).get("spec") or {}).get("containers") or []
    desired = status.get("desiredNumberScheduled") or 0
    rep.emit(
        f"template generation {template or 'unknown'}"
        f"  carries the pinned image={'yes' if image and any(c.get('image') == image for c in containers) else 'no'}"
        f"  generation={meta.get('generation')} observed={status.get('observedGeneration')}  desired={desired}"
        f" ready={status.get('numberReady', 0)} updated={status.get('updatedNumberScheduled', 0)}"
        f" available={status.get('numberAvailable', 0)} unavailable={status.get('numberUnavailable', 0)}"
    )
    emit_events(rep, "DaemonSet", name)
    labels = (spec.get("selector") or {}).get("matchLabels") or {}
    pods, err = read("get", "pods", "-n", NAMESPACE, "-l", ",".join(f"{k}={v}" for k, v in labels.items()))
    if err:
        rep.emit(err)
        return
    # The same rule as operator-pins.sh's new_pods_verdict.
    by_node: dict[str, list[dict]] = {}
    for pod in pods.get("items") or []:
        owners = pod["metadata"].get("ownerReferences") or []
        if any(o.get("controller") and o.get("uid") == meta.get("uid") for o in owners):
            by_node.setdefault((pod.get("spec") or {}).get("nodeName") or "", []).append(pod)
    missing = {
        node: owned for node, owned in by_node.items()
        if not any(is_ready(p) and not is_terminating(p) and pod_generation(p) == template for p in owned)
    }
    rep.emit(f"{len(by_node) - len(missing)} of {desired} nodes run a Ready pod of this template generation")
    if (absent := desired - len([node for node in by_node if node])) > 0:
        rep.emit(f"{absent} nodes that should run a pod have none")
    for node, owned in sorted(missing.items()):
        new = [p for p in owned if pod_generation(p) == template]
        old = [p for p in owned if pod_generation(p) != template]
        rep.emit()
        if node:
            rep.emit(f"{rep.node(node)}: {'its new pod is not Ready or is terminating' if new else 'no new pod'}; {old_pod_verdict(old)}")
            rep.emit(f"  {cluster.node_line(rep, nodes[node])}" if node in nodes else "  the node could not be read")
        else:
            rep.emit("pods no node runs yet:")
        for pod in new + old:
            emit_pod(rep, pod, template)


def main(argv: list[str]) -> int:
    pins = dict(arg.split("=", 1) for arg in argv if "=" in arg)
    if not pins or len(pins) != len(argv):
        print("usage: sni_proxy_diagnose_public.py <daemonset>=<pinned image> ...")
        return 2
    _, err = read("get", "--raw=/readyz", json_out=False)
    if err:
        print(f"the API server did not answer: {err}")
        return 1
    key, _ = cluster_key()
    node_list, _ = read("get", "nodes")
    nodes = {n["metadata"]["name"]: n for n in (node_list or {}).get("items") or []}
    rep = cluster.Report(Redactor(key, list(nodes)), datetime.now(timezone.utc))
    rep.emit(f"SNI proxy state, read once after the wait failed, at {rep.now:%Y-%m-%dT%H:%M:%SZ}. This log is public:"
             " node names and addresses are keyed hashes, and log and event text is left out unless it is on a fixed list.")
    rep.emit("Full detail: bash scripts/fetch-app-kubeconfig.sh <path outside the repo>, then kubectl -n bex-system describe and logs.")
    for name, image in pins.items():
        emit_daemonset(rep, name, image, nodes)
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv[1:]))
    except Exception as exc:  # A traceback could quote what was read.
        print(f"the diagnostics stopped: {type(exc).__name__}")
        sys.exit(1)
