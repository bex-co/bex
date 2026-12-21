"""Judge one run of scripts/tenant-roll-drill.sh from its records (w9/m1194).

    python3 report.py <run dir>

The run dir holds pods.tsv (each sample's pods: sample time, service or
component, pod, node, created, scheduled, started, Ready, phase), prober.log
("<epoch> <service> up|down" each second), nodes-before.txt (the nodes the roll
replaces), t0 (its start), metrics.txt (drain-guard's), events.tsv (the
DrainHeld and DrainReleased Events: time, reason, Machine, note) and
pod-events.tsv (the kubelet's and the scheduler's: time, pod, reason, message).

Prints the figures and exits 1 when a rolling-update service failed a request
or was handed over more than once, a disk service or the Postgres was not down
exactly once, a pod started on an outgoing node, or a hold has no recorded
release or ended on its timeout.
"""

import collections
import sys

PLACEHOLDER = "headroom"
PULL = "disk-prepull"


def stateful(service):
    """A service the drain takes down: it cannot overlap two instances."""
    return service.startswith("disk-") or service == "pg"


def lines(path):
    with open(path) as f:
        return [line.rstrip("\n") for line in f if line.strip()]


def rows(path):
    return [line.split("\t") for line in lines(path)]


def outages(log):
    """Each run of failed requests per service, as [first, last] epochs."""
    out, down = collections.defaultdict(list), {}
    for line in log:
        parts = line.split()
        if len(parts) != 3 or parts[2] not in ("up", "down"):
            continue
        at, service, up = int(parts[0]), parts[1], parts[2] == "up"
        out.setdefault(service, [])
        if up:
            down[service] = False
        elif down.get(service):
            out[service][-1][1] = at
        else:
            out[service].append([at, at])
            down[service] = True
    return dict(out)


def metrics(path):
    return {name: float(value) for name, value in (line.rsplit(" ", 1) for line in lines(path))}


def shares(events, gone, new, ready):
    """Where a move's downtime went, in seconds, from the old instance's end,
    which serves until then: [(share, seconds)]."""
    def when(pod, reason, pick):
        at = [int(e[0]) for e in events if e[1] == pod and e[2] == reason]
        return pick(at) if at else None

    points = [
        ("detach, attach", when(new, "SuccessfulAttachVolume", max)),
        ("mount, sandbox", when(new, "Pulling", min)),
        ("image pull", when(new, "Pulled", max)),
        ("start", when(new, "Started", max)),
        ("first Ready", ready),
    ]
    at, out = gone, []
    for share, end in points:
        if end is not None:
            out.append((share, end - at))
            at = end
    return out


def judge(run):
    """Returns (figures, failures): printable lines and what the run broke."""
    figures, failures = [], []
    t0 = int(lines(f"{run}/t0")[0])
    outgoing = set(lines(f"{run}/nodes-before.txt"))

    # Each pod's last sample. A StatefulSet's next pod has the old one's name.
    pods = {}
    for row in rows(f"{run}/pods.tsv"):
        pods[row[2], row[4]] = row
    by_service = collections.defaultdict(lambda: ([], []))  # service -> pods before and since t0
    for row in pods.values():
        by_service[row[1]][int(row[4]) >= t0].append(row)
        if int(row[4]) >= t0 and row[3] in outgoing and row[1] != PLACEHOLDER:
            failures.append(f"{row[2]} ({row[1]}) started on the outgoing node {row[3]}")

    events = [row for row in rows(f"{run}/pod-events.tsv") if int(row[0]) >= t0]
    down = outages(lines(f"{run}/prober.log"))
    for service in sorted(s for s in by_service if s not in (PLACEHOLDER, PULL)):
        before, since = by_service[service]
        if service not in down:
            failures.append(f"{service} was never requested")
            continue
        spans = [(a - t0, b - t0) for a, b in down[service]]
        moves = f"{len(before)} instance(s) replaced by {len(since)}"
        if len(since) != len(before):
            failures.append(f"{service}: {moves}, want each moved once")
        if not stateful(service):
            figures.append(f"{service}: {moves}, {len(spans)} outages")
            if spans:
                failures.append(f"{service}: failed requests at " + ", ".join(f"t+{a}..{b} s" for a, b in spans))
            continue
        figures.append(f"{service}: {moves}, down " + (", ".join(f"t+{a}..{b} s" for a, b in spans) or "never"))
        if len(spans) != 1:
            failures.append(f"{service}: down {len(spans)} times, want once")
        if len(before) == len(since) == 1:
            ready = int(since[0][7]) if since[0][7].isdigit() else None
            parts = shares(events, int(before[0][0]), since[0][2], ready)
            figures.append(f"  {sum(s for _, s in parts)} s from the old instance's end to Ready: " + ", ".join(f"{name} {s} s" for name, s in parts))

    counted = metrics(f"{run}/metrics.txt")
    holds = counted.get("bex_drain_guard_holds_total", 0)
    releases = {k.split('"')[1]: v for k, v in counted.items() if k.startswith("bex_drain_guard_releases_total")}
    figures.append(f"drain-guard: {holds:.0f} holds, releases " + ", ".join(f"{k} {v:.0f}" for k, v in sorted(releases.items())))
    if holds != len(outgoing) or sum(releases.values()) != holds:
        failures.append(f"{holds:.0f} holds and {sum(releases.values()):.0f} releases counted for {len(outgoing)} nodes")
    if releases.get("timeout"):
        failures.append("a hold ended on its timeout")
    if counted.get("bex_drain_guard_steering_relaxed_total"):
        failures.append("the outgoing nodes were reopened: a pod fitted on no new node")
    recorded = collections.defaultdict(set)
    for at, reason, machine, note in rows(f"{run}/events.tsv"):
        recorded[reason].add(machine)
        if reason == "DrainReleased":
            figures.append(f"  t+{int(at) - t0} s {machine}: {note}")
    if len(recorded["DrainHeld"]) != len(outgoing) or recorded["DrainHeld"] != recorded["DrainReleased"]:
        failures.append(f"Events record {len(recorded['DrainHeld'])} holds and {len(recorded['DrainReleased'])} releases for {len(outgoing)} nodes")
    return figures, failures


def main():
    figures, failures = judge(sys.argv[1])
    print("\n".join(figures))
    for failure in failures:
        print(f"FAIL: {failure}")
    if failures:
        sys.exit(1)
    print("PASS: the roll disrupted each service at most once")


if __name__ == "__main__":
    main()
