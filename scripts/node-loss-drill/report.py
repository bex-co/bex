"""Summarize one run of scripts/node-loss-drill.sh from its timeline files.

    python3 report.py <timeline dir> <t0 epoch> <failed node> <last sample s>

node.tsv, pods.tsv and attachments.tsv are the run's samples (seconds from t0
first), prober.log the prober's up/down lines, events.tsv the namespace's
events, receiver.log the WAL receiver of pg-ha's standby (epoch, pid if any).
Prints each kind's time back, what held it, any moment a volume was
attached to two nodes, and each pod's changes.
"""

import collections
import datetime
import sys

KINDS = "web worker disk kv pg pg-ha zot".split()
HOLDS = ("FailedAttachVolume", "FailedMount", "FailedScheduling")


def rows(out, name):
    with open(f"{out}/{name}") as f:
        return [line.rstrip("\n").split("\t") for line in f if line.strip()]


def of_kind(kind, obj):
    return obj.startswith(kind + "-") and not (kind == "pg" and obj.startswith("pg-ha-"))


def main(out, t0, node, end):
    def secs(ts):
        return datetime.datetime.fromisoformat(ts.replace("Z", "+00:00")).timestamp() - t0

    print(f"\nnode {node} failed at t0; every time is seconds from t0 (sampled every ~2 s, the prober every 1 s)")
    last = None
    for r in rows(out, "node.tsv"):
        if r[1:] != last:
            print(f"  node t+{r[0]}s Ready={r[1]} taints={r[2] if len(r) > 2 else ''}")
            last = r[1:]

    back = {}
    for line in open(f"{out}/prober.log"):
        if not line.strip():
            continue
        ts, kind, state = line.split()
        if state == "up" and kind not in back and secs(ts) >= 0:
            back[kind] = round(secs(ts))
    pods = rows(out, "pods.tsv")
    worker = next((int(r[0]) for r in pods
                   if r[1].startswith("worker-") and r[2] != node and r[3] != "terminating" and r[4] == "True"), None)
    if worker is not None:
        back["worker"] = worker

    held = collections.defaultdict(collections.Counter)
    for when, reason, obj, count, _ in rows(out, "events.tsv"):
        if reason in HOLDS and when and secs(when) >= 0:
            for kind in KINDS:
                if of_kind(kind, obj):
                    held[kind][reason] += int(count)
    print(f"\n{'kind':8} {'back':>8}  held by (events after t0)")
    for kind in KINDS:
        reasons = ", ".join(f"{reason}×{n}" for reason, n in sorted(held[kind].items())) or "-"
        when = f"t+{back[kind]}s" if kind in back else "not back"
        print(f"{kind:8} {when:>8}  {reasons}")

    ended = None
    for line in open(f"{out}/receiver.log"):
        at, *pid = line.split() or ["0"]
        if float(at) >= t0:
            ended = None if pid else ended or float(at) - t0
    print(f"pg-ha's standby: WAL receiver {'still there' if ended is None else f'gone at t+{ended:.0f}s'}")

    attached = collections.defaultdict(set)
    for t, pv, on in rows(out, "attachments.tsv"):
        attached[(int(t), pv)].add(on)
    double = sorted((t, pv, sorted(nodes)) for (t, pv), nodes in attached.items() if len(nodes) > 1)
    print()
    for t, pv, nodes in double:
        print(f"DOUBLE ATTACHMENT t+{t}s {pv} on {' and '.join(nodes)}")
    if not double:
        print(f"no volume was attached to two nodes in any sample (t+0 to t+{end}s)")

    print("\npods (each change):")
    seen = {}
    for r in pods:
        if seen.get(r[1]) != r[2:]:
            print(f"  t+{r[0]}s {r[1]} node={r[2]} {r[3]} ready={r[4]} {r[5] if len(r) > 5 else ''}")
            seen[r[1]] = r[2:]


if __name__ == "__main__":
    main(sys.argv[1], int(sys.argv[2]), sys.argv[3], int(sys.argv[4]))
