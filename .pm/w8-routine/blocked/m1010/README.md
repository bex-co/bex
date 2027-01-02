# w8-routine · m1010 — A service's health checks cost it next to no CPU, as on Render

**Worker:** worker8 **Goal:** a service is checked as often and as strictly as today, and the checks no longer start processes on the customer's CPU. **Status:** blocked on the node image (t001, t003, t005, t006, t008, t009, t010 and t012 done; t002 and t004 abandoned)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The way is chosen on a real kubelet, by what happens when the helper fails — **DONE** | 45m | — |
| [t002](done/t002.md) | The helper stays and answers the kubelet for the app — **ABANDONED** | 30m | t001 |
| [t012](done/t012.md) | The node image's kubelet follows no redirect for bex's checks — **DONE** | 40m | t001 |
| [t003](done/t003.md) | The pod carries it, from the service's next deploy on — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Only the kubelet gets an answer from it, and admission and the quota let it in — **ABANDONED** | 30m | t003 |
| [t005](done/t005.md) | Everything that reads an instance or its checks reads as before — **DONE** | 40m | t003 |
| [t006](done/t006.md) | Old and new checks are timed side by side — **DONE** | 45m | t003, t005, t012 |
| [t007](t007.md) | The nodes get the kubelet, and production is walked on both processors | 1h | t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 15m | t006 |
| [t009](done/t009.md) | Simplify — **DONE** | 10m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 20m | t008 |
| [t011](t011.md) | Closeout | 10m | t007, t009, t010 |

## The way (t001, 2027-01-01)

Once an app has started, the kubelet asks it for its Health Check Path itself, and no process starts. It follows a redirect, which Render does not, so bex's node image gets a kubelet with a small patch for that, beside the log patch it already carries. Nothing new runs beside the app, so nothing new can take it down: a helper container was built, broken on purpose and dropped for that reason. The decision, the failures and the figures are in [ADR004](../../../../docs/ADR004-app-deployment.md#a-running-service-is-asked-by-the-kubelet-w8-routinem1010-2027-01-01).

On `main` and **off**. A service's checks are the helper's until the nodes carry the patch and `BEX_KUBELET_HEALTH_CHECK` is on ([t007](t007.md)).

## Definition of done

- On production, an idle Free image service with the Health Check Path `/`, past its first release, uses at most 5m of CPU over five minutes, on an EPYC Rome node and on a Skylake one. Before: 26m and 43m.
- Every row of [what stays as it is](#what-stays-as-it-is) holds on a real kubelet, measured beside the old checks.
- Nothing new runs beside the app whose failure could restart a healthy service or fail a request to it.
- An operator upgrade restarts no service, and a service with the old probes is still checked, removed and restarted.

## What stays as it is

| What | Today |
| --- | --- |
| Start | 15 minutes, a look every second |
| Out of rotation | 15 s of failures: every 5 s, three in a row |
| Restart | 60 s of failures: every 10 s, six in a row |
| One check | one `GET` to the pod's own address, at most 5 s, `User-Agent: Render/1.0`, the service's `Host` |
| Healthy | 200 to 399, with no redirect followed |
| No answer | a refused, reset or ignored connection is a failed check, and the service's event says which in Render's words |
| The customer's process | PID 1, signals, exit codes, memory and `ps` in a shell show the app alone |
| Ports | nothing new that another workspace, a sibling service or the app itself can reach |

Render's figures and where they are recorded: [ADR004](../../../../docs/ADR004-app-deployment.md#health-checks-answer-3xx-without-following-it-w8-routinem133) and the Health checks row of [ADR018](../../../../docs/ADR018/services-lifecycle.md).

## What the checks cost

Production, pin `88f25c15bf4a`, 2027-01-01, by [w8-routine/m1009](../../done/m1009/README.md): 88 ms of CPU a check on EPYC Rome and 142 ms on Skylake, 18 checks a minute.

What a check is made of, measured for this milestone on the worker's Arm host (runc 1.3.6, the container's own `cpu.stat`, 30 of each, two rounds):

| In the container | CPU |
| --- | --- |
| `/bin/true`, started by the runtime | 8.3 and 9.2 ms |
| the helper, doing nothing | 9.7 and 10.3 ms |
| the helper's check | 11.9 and 12.1 ms |
| the same request from outside, no process started | 0.6 and 0.8 ms |

Three quarters is the runtime starting any process at all. A smaller helper would save at most a quarter; a check that starts nothing saves about 94%.

**More services pay than the note says.** A web service on its image's port keeps the same kind of check for the life of a release that had to find its port, with a path (`healthProbeDiscoveryHandler`) or without one (`healthProbeOpenPortHandler`, a first release). Only the kubelet's own TCP check is free.

## What makes it more than an hour

Read in the kubelet's source (v1.35.0; production runs 1.35.12) and in this repository on 2027-01-01:

- **A helper that is down takes the instance with it.** A pod is Ready only while all its containers run, a restartable init container included (`GenerateContainersReadyCondition`), so one exit takes a healthy instance out of rotation at once. A refused connection to the helper counts as a failed check, and six restart the app. Today a check that cannot be started is an error, which the kubelet throws away.
- **The kubelet passes on a status and nothing else.** Its event for a failed HTTP check is `HTTP probe failed with statuscode: N`, never the body. A refused, reset or timed-out check therefore needs a status of its own, or `failureReason.unhealthy` and the deploy's reason lose Render's words.
- **The app's own status cannot be passed on as it is.** The kubelet follows a 3xx with a `Location` on the same host, which is what the exec check was built to avoid.
- **A working helper can say "no verdict".** An answer whose body ends early is an error, not a failure, and the kubelet keeps the state it had.
- **Same-workspace pods reach each other on every port** (`privateNetworkPolicy`), so a helper's port is open to siblings until something closes it.
- **A paid pod is Guaranteed** only while every container's requests equal its limits. A helper without that makes it Burstable, which the kernel ends sooner when a node runs out of memory.
- **The admission policy** `bex-operator-workloads` admits one container in an App's pod, or `edge-cache` as the second. It has to reach production before the operator that needs it.

## Ways

| Way | For | Against |
| --- | --- | --- |
| **A helper container in the pod**, asked by the kubelet over HTTP | keeps the kubelet's own counting and restarts | the first bullet above: it has to be made unable to take the app down |
| **A checker outside the pod**, which sets a readiness gate | a dead checker changes nothing, and the pod is not touched | [ADR004](../../../../docs/ADR004-app-deployment.md#health-checks-answer-3xx-without-following-it-w8-routinem133) rejected it on 2026-10-23, because bex would have to do the 60 s restart itself |
| **Readiness through a helper, liveness as it is** | the helper can never restart an app | saves two thirds, and a dead helper still takes the instance out of rotation |
| **Liveness every 20 s, three in a row** | a few lines | saves a sixth, and a restart can come after 40 s instead of 50 |
| **A process that stays in the app's container** | no new container | it shows in the customer's `ps` and counts in its memory |

The last two fail [what stays as it is](#what-stays-as-it-is) and are out. t001 was to choose among the first three. Each fails when its helper does, and it chose [another](#the-way-t001-2027-01-01).

## Source + Goal linkage

- **Source:** [w8-routine/639](../../done/639.md), found by [w8-routine/m1009](../../done/m1009/README.md), promoted 2027-01-01.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)): Render checks from outside, so an idle service there uses next to no CPU. Render parity is a task because health checks, CPU metrics and events are customer-facing.
- **Expected outcome:** a Free service gets back a quarter to two fifths of its plan's 0.1 CPU, a Starter one 5 to 9% of its half, and the CPU chart of an idle service reads near zero.
- **Why now:** every web service with a Health Check Path pays this all day, and on Skylake nodes, where a plan already does the least work, it pays the most.
