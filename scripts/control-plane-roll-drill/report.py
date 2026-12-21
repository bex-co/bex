"""Judge one run of scripts/control-plane-roll-drill.sh from its samples (w9/m1192).

    python3 report.py <run dir> [max lease gap seconds, default 20]

The run dir holds leases.tsv (sample time, worker, lease renewTime, Ready,
unreachable taint), endpoints.tsv (sample time, ready endpoints of the web
workload), prober.log ("<epoch> <http code>" each second), missed.tsv (samples
the API did not answer), t0 (the roll's start), rolled_at (its end) and
workers-before.txt / workers-after.txt (the worker Machines). Prints the
figures and exits 1 when a worker's lease gap passed the limit, a worker left
Ready or was tainted unreachable, the workload lost its endpoint, a request
failed, or a worker Machine was replaced.

A lease gap is the oldest a worker's lease was seen: the longest time from its
last renewal to a sample. It needs no sample to catch every renewal, so an API
read that fails while a roll moves the load balancer's targets costs resolution
(one sample interval), never a false gap. The kubelet's renewTime and the
sample time come from two clocks; on the CAPD mock they share the Docker VM's,
tens of milliseconds apart.
"""

import datetime
import os
import sys


def epoch(ts):
    return datetime.datetime.fromisoformat(ts.replace("Z", "+00:00")).timestamp()


def rows(path):
    if not os.path.exists(path):
        return []
    with open(path) as f:
        return [line.rstrip("\n").split("\t") for line in f if line.strip()]


def lines(path):
    if not os.path.exists(path):
        return []
    with open(path) as f:
        return [line.strip() for line in f if line.strip()]


def judge(run, max_gap):
    """Returns (figures, failures): printable lines and the limits broken."""
    figures, failures = [], []
    started = lines(f"{run}/t0")
    t0 = float(started[0]) if started else None

    # The workers are the nodes sampled before the roll: a control-plane node
    # the roll adds is listed once or twice before kubeadm labels it.
    lease_rows = rows(f"{run}/leases.tsv")
    workers = {r[1] for r in lease_rows if t0 is None or float(r[0]) < t0}
    oldest, samples, not_ready, tainted = {}, {}, {}, set()
    for sampled, node, renew, ready, taint in lease_rows:
        if node not in workers:
            continue
        sampled = float(sampled)
        samples[node] = samples.get(node, 0) + 1
        # A lease never read has no age to give: it counts as a gap.
        age = max(0.0, sampled - epoch(renew)) if renew != "-" else float("inf")
        oldest[node] = max(oldest.get(node, 0.0), age)
        if ready != "True":
            not_ready.setdefault(node, []).append((sampled, ready))
        if taint == "1":
            tainted.add(node)

    for node in sorted(oldest):
        gap = oldest[node]
        figures.append(f"worker {node}: longest lease gap {gap:.0f} s over {samples[node]} samples")
        if gap > max_gap:
            failures.append(f"worker {node}'s lease went {gap:.0f} s without a renewal (limit {max_gap:g} s)")
        left = not_ready.get(node, [])
        if left:
            first, last = (f"t+{t - t0:.0f} s" if t0 else f"{t:.0f}" for t in (left[0][0], left[-1][0]))
            states = "/".join(sorted({ready for _, ready in left}))
            failures.append(f"worker {node} was Ready={states} in {len(left)} samples, from {first} to {last}")
        if node in tainted:
            failures.append(f"worker {node} was tainted node.kubernetes.io/unreachable")
    if not oldest:
        failures.append("no worker lease was sampled")

    # The web workload runs one pod per worker: every endpoint the first
    # sample saw must stay ready.
    eps = rows(f"{run}/endpoints.tsv")
    want = int(eps[0][1]) if eps else 0
    lost = [float(t) for t, n in eps if int(n) < want]
    figures.append(f"web endpoints: {len(eps)} samples, {len(lost)} with fewer than its {want} ready endpoints")
    if lost:
        failures.append(f"the web workload lost a ready endpoint in {len(lost)} samples")

    probes = [line.split() for line in lines(f"{run}/prober.log")]
    if t0 is not None:
        probes = [p for p in probes if float(p[0]) >= t0]
    failed = [p for p in probes if len(p) < 2 or p[1] != "200"]
    figures.append(f"requests: {len(probes)} during the roll, {len(failed)} failed")
    if failed:
        failures.append(f"{len(failed)} requests failed, the first at {failed[0][0]} ({failed[0][1] if len(failed[0]) > 1 else 'no answer'})")

    missed = lines(f"{run}/missed.tsv")
    figures.append(f"samples the API did not answer: {len(missed)}")

    before, after = set(lines(f"{run}/workers-before.txt")), set(lines(f"{run}/workers-after.txt"))
    if before != after:
        failures.append(f"worker Machines changed during the roll: {sorted(before - after)} replaced by {sorted(after - before)}")
    rolled = lines(f"{run}/rolled_at")
    if t0 is not None and rolled and rolled[0]:
        figures.append(f"the roll took {float(rolled[0]) - t0:.0f} s")
    return figures, failures


def main(argv):
    run = argv[1]
    max_gap = float(argv[2]) if len(argv) > 2 else 20.0
    figures, failures = judge(run, max_gap)
    print(f"\ncontrol-plane roll drill: {run}")
    for line in figures:
        print(f"  {line}")
    if failures:
        print("FAIL:")
        for line in failures:
            print(f"  {line}")
        return 1
    print("PASS: every worker stayed Ready, no lease gap passed the limit, and the workload kept serving")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
