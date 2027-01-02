# w8-routine · m1011 — A Free service keeps its 0.4 CPU while its node is quiet, and a paid one goes short of nothing when the node turns busy

**Worker:** worker8 **Goal:** the requests a Free service answers are served on 0.4 CPU on a quiet node, as its start is, and not on 0.1. **Status:** todo (t004 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The signal that a node is busy is chosen under load, by how late it is | 30m | — |
| [t002](t002.md) | The operator goes by the node's idle CPU, and by its requests when there is no answer | 25m | t001 |
| [t003](t003.md) | The rule under load: a sudden burst, a signal that is late, wrong or gone, and no flapping | 45m | t002 |
| [t004](done/t004.md) — **DONE** | The metrics stream counts a held instance's CPU as every other surface does | 15m | — |
| [t005](t005.md) | Production is walked on both processors | 25m | t003, t004 |
| [t006](t006.md) | Render parity | 10m | t005 |
| [t007](t007.md) | Simplify | 10m | t006 |
| [t008](t008.md) | Test coverage | 15m | t006 |
| [t009](t009.md) | Closeout | 5m | t007, t008 |

The estimates are a worker's own time. The load runs of t001 and t003 are most of it, and they cannot run beside other work.

## Definition of done

- On production, a started Free instance on a node that is mostly idle reads `cpu.max` `40000 100000` five minutes after its start, on an EPYC Rome node and on a Skylake one.
- The full-node rows of [ADR053's table](../../../docs/ADR053-node-instance-types.md#what-a-plans-cpu-is-worth-2027-01-01-w8-routinem1009) hold when they are measured again.
- ADR053 says how many seconds a paid service goes short, and by how much, when a quiet node turns busy at once, and the same with the signal late, wrong and gone.
- An instance whose node has no usable answer is under today's rule.
- The metrics stream's CPU seconds of a Free instance that uses all it may rise by 0.1 a second, under either limit, and the sum never falls or jumps.

## Lines to hold

- No service restarts for it. The limit moves in the running pod, as now.
- A paid service keeps its plan's CPU while its Free neighbors burn all they can.
- No limit goes back and forth.
- No cost, and no change of node pools.
- A Free workspace can burn at most the 300 CPU hours a month that w8-routine/m1009 recorded (750 instance hours at 0.4 CPU). That bound does not move. What moves is how near a workspace gets to it: an instance held at its plan runs on 0.11 CPU, about 82 hours in a whole month, and on quiet nodes it would reach the 300. ADR053 § What a Free service can burn has to say so.

## What makes it more than an hour

Read in this repository on 2027-01-02, at `0fedad0c24`.

**The signal is not there.** The note took Prometheus to have each node's idle CPU. It does not:

| Signal | Today | What it needs or gets wrong |
| --- | --- | --- |
| cAdvisor's row for the whole node, scraped every 15 s | dropped, as every row without a container is (`kubernetes-cadvisor` in `deploy/gitops/base/prometheus.yaml`) | a kept row under a name of its own, as `sandbox_pod_cpu_usage_seconds_total` is; a rate needs two scrapes |
| the sum of the containers' CPU on a node | there | leaves out the kubelet, the container runtime and the kernel, and a pod that is not scraped makes the node look quieter than it is |
| metrics-server's usage of each node | running | the operator may read its pods and not its nodes (`app_controller.go:681`); how old an answer is was not read |
| node-exporter's CPU collector | off: only the filesystem collector runs, scraped every 60 s | a flag and a faster scrape on every node |

**A dead signal reads as a quiet node.** `promInstantQuery` (`lego/operator/internal/controller/autoscale.go`) throws a sample's time away, and an instant query still answers with a series' last value for up to five minutes after its last scrape.

**Free load is load.** Eight Free instances that compute take 2.4 CPU more at 0.4 than at 0.1. A rule that takes the limit back when the node is busy and returns it when the node is quiet would follow its own effect back and forth.

**The fallback may be too strict.** Each `tenant-headroom` placeholder requests a whole CPU and never computes, and today's rule counts it.

**The stream's sum is wrong as the note reads it.** `TestFreeCPUReadsAgainstThePlanOnPrometheus` (`lego/backend/internal/metrics/plan_cpu_test.go`) holds the figure: 60 CPU seconds at ten minutes and 76.5 at twenty, for an instance that used all of its 0.11 CPU in between. That is 0.0275 CPU, where every other surface reads 0.1. The factor is one for a pod's whole life so that the sum never jumps, and this milestone makes a limit that moves more common.

## w8-routine/m1009's last reading

[w8-routine/m1009/t005](../blocked/m1009/t005.md) needs a burning Free instance whose limit is taken down. Once production carries t002 that happens on busy nodes only, so the reading is best made before, and t005 there says so.

## Source + Goal linkage

- **Source:** [w8-routine/643](../done/643.md), from w8-routine/m1009's production walk, 2027-01-02, pin `c711b4595f5b`: thirteen Free instances on three nodes, each back at its plan's CPU within 30 s of its start.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)): the same plan gives the same experience. Render parity is a task because response times and the metrics stream are customer-facing.
- **Expected outcome:** a request to a Free service costs about a quarter of the time it does now when its work is CPU, on every node that is quiet. What is left beside Render is stated in [services-lifecycle](../../../docs/ADR018/services-lifecycle.md).
- **Why now:** w8-routine/m1009 built the higher limit, and on every production node seen a service has it for less than a minute.
