# w8-routine · m1009 — A plan's CPU does the work Render's does: an app that starts in 31 s on Render's Free plan takes 91 to 214 s on bex's

**Worker:** worker8 **Goal:** a service that moves from Render to bex on the same plan starts, wakes and answers in about the same time. **Status:** done (2027-01-02)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) — **DONE** | What a plan's CPU is worth on each tenant node, and the rule that evens it out | 1h | — |
| [t002](done/t002.md) — **DONE** | The operator gives a service its CPU limit by that rule | 1h30m | t001 |
| [t003](done/t003.md) — **DONE** | Metrics, autoscaling and every plan figure still read the plan's CPU | 1h | t002 |
| [t004](done/t004.md) — **DONE** | A busy neighbor on a higher limit takes nothing from a paid service | 45m | t002 |
| [t005](done/t005.md) — **DONE** | Production is walked with the same app | 45m | t003, t004 |
| [t006](done/t006.md) — **DONE** | Render parity | 20m | t005 |
| [t007](done/t007.md) — **DONE** | Simplify | 15m | t006 |
| [t008](done/t008.md) — **DONE** | Test coverage | 45m | t006 |
| [t009](done/t009.md) — **DONE** | Closeout | 10m | t007, t008 |

## Definition of done

- On production, the [app below](#repro) on the Free plan logs `process running for` at most 45 s on an EPYC Rome node and at most 60 s on a Skylake node, in three starts on each. Render's log reads 30.9 s.
- Every surface still shows the plan's own figure: 0.1 CPU for Free in the plan pickers, `RENDER_CPU_COUNT` and the CPU limit metric, and a CPU percentage a customer can read against it.
- A paid service beside Free services that use all they can get keeps the CPU its plan names.

## Repro

Released `bex` v0.12.0, production pin `88f25c15bf4a`, workspace `bex-canary`, human device login, 2027-01-01 19:09–19:49 UTC, Free plan, $0.

The app is a public Spring Boot 4.0.8 service on Java 25, `KaueNCarneiro/Mente_Fria`, whose Dockerfile already keeps the JVM small (`-XX:+UseSerialGC -XX:TieredStopAtLevel=1`). Its authors kept the log of their first deploy on Render's Free plan, 2026-11-11, at commit `99fa337`:

```text
Started BackendApplication in 26.407 seconds (process running for 30.883)
```

bex ran `387007c` (five files of the backend differ), built from the same Dockerfile, as a Free Docker web service with a private Free Postgres:

| Where it started | Node's processor | `process running for` | CPU time used |
| --- | --- | --- | --- |
| Render, Free | not known | **30.9 s** | — |
| bex, first deploy, with a wrong database host in its variables, so its health checks failed and logged errors | not read | 124.9 s | — |
| bex, second deploy, with the right host; it went live | not read | 196.0 s | — |
| bex, started by hand in an otherwise idle container, six instances | AMD EPYC Rome | **91.1 to 97.1 s** | 9.1 to 9.7 s |
| bex, the same, one instance | Intel Xeon Skylake | **214.4 s** | 21.3 s |
| the worker's own host, `docker run --cpus=0.1` | Arm Neoverse | 23.7 and 25.1 s | 2.4 and 2.5 s |

Nine tenths of that CPU time is the app's own work in user mode, not the disk or the kernel. Both clouds grant 0.1 CPU, and bex enforces it exactly (`cpu.max` `10000 100000`). What differs is how much a tenth of a CPU does.

A second public app says the same about Render from the other side. It is a larger Spring Boot service with a database schema to create, and its first deploy on Render Free (2026-11-09) logs `process running for 136.023`. The worker's host starts it in 80.1 s at 0.1 CPU, with the database beside it where Render's reached one over the internet. So Render's tenth is 1.2 to 1.7 times slower than that host's, EPYC Rome's 3.9 and Skylake's 8.8. That app was not run on bex. At those ratios it would need 5 min on EPYC Rome and over 11 on Skylake, where a deploy fails after 15 without a healthy answer.

## Cause

- A plan's CPU is a share of whatever processor the node has: `resourcesForTier` (`lego/operator/internal/controller/app_controller.go:2801`) sets requests and limits to the catalog's figure (`lego/types/tiers/tiers.yaml`), and the kernel stops the service for the rest of each 100 ms.
- The general tenant pool is eight shared-vCPU `cx43` servers ([ADR053](../../../../docs/ADR053-node-instance-types.md)). Hetzner puts that type on more than one processor. ADR053 knows it for the platform's pool, where a pod on Skylake spends about twice the CPU of its twin on EPYC Rome, and the user accepted that there on 2026-12-28 ([w22/134](../../../w22/done/134.md)). Nothing records what it means for a customer's service.
- **The CPU is there.** Since they booted 5.4 days earlier, the two nodes this sweep read had been busy 5% (EPYC Rome) and 15% (Skylake) of the time. Requests fill the pool, not work.

## What was built

`0b06725ad2`, 2027-01-01, in [ADR053](../../../../docs/ADR053-node-instance-types.md#what-a-plans-cpu-is-worth-2027-01-01-w8-routinem1009):

- A Free service may use 0.4 CPU, keeps its request and every figure at 0.1, and falls back to 0.1 on a node with less than one CPU unrequested.
- The repro's second cause was the health check. Started once a second in the customer's container, it took 88 ms of CPU on EPYC Rome and 142 ms on Skylake a time. That is probably why the second deploy took 196 s where the same app, started by hand, took 91 to 97 on Rome. It now starts one process in ten seconds.

## The walk

2027-01-02, 03:39 to 04:17 UTC, pin `c711b4595f5b`, `bex-canary`, released `bex` v0.12.0 and REST, Free plan, $0, one build and no wait for Docker Hub. **Unblocked** for it because the pin carries `0b06725ad2` (`git merge-base --is-ancestor`, and the newest `chore(deploy): pin` on `main`).

| The same app at 0.4 CPU, `387007c` | `process running for` | Limit of the definition | At 0.1 CPU, before |
| --- | --- | --- | --- |
| Render, Free | **30.9 s** | — | — |
| bex, EPYC Rome, 28 starts | **13.2 to 14.7 s** | 45 s | 91 to 97 s |
| bex, Xeon Skylake, four starts | **20.4 to 23.4 s** | 60 s | 214 s |

Against the [definition of done](#definition-of-done):

1. **Starts: met.** Every one began under `cpu.max` `40000 100000`. A deploy without a build took 17 to 30 s from the request to live, and 53 s on a sleeping service, which starts its live release first.
2. **What every surface shows: met, one reading after a fix ([read again](#the-last-reading)).** The limit reads 0.1 by REST, GraphQL and MCP and 0.100 on the Metrics page, the Scaling page says 0.1 CPU, and the container has `RENDER_CPU_COUNT=0.1`. CPU usage passed the plan: 15 of the first 22 deploys charted 0.13 to 0.21 CPU and up to 205% in their first two minutes, and an instance that burned CPU for five minutes read 109%. The operator had taken the limit down to the plan's within 30 s of the start, and usage under the higher limit was set against the lower one. `153590559f` bounds it. Customers could read it by API and MCP only: the Metrics page of a Free service has no CPU chart, as Render's has none.
3. **A paid service beside busy Free ones:** measured on a local cluster (t004), not on production, where the walk was Free only. On a node with every CPU requested and in use, paid services got 95 to 99% of their plan, and 94 to 100% before the change.

Also read:

- **An ordinary Free service,** image-backed with no health check path, went live in 8 s, slept after its 15 idle minutes, and answered the request that woke it in 5.7 s. The app, asleep, answered in 18.6 s.
- **The roll restarted nothing.** None of the 14 running services that `bex-canary` and `bex` had before the walk got an instance after the roll at 02:15 UTC without a deploy of its own, and the oldest instances are from 2026-12-27. All 14 are paid: the two Free services there were asleep.
- **After its start every instance runs at 0.1 CPU again.** All thirteen that were watched, on three nodes: those nodes are requested in full. [w8-routine/m1011](../../blocked/m1011/README.md) has it.

The fixtures were `srv-dcs73700jo1c739706jg` (Python image), `srv-dcs74ntoh93c73aupm6g` (the app) and `dpg-dcs739loh93c73aupm1g` (private Postgres 16), all (disposable), Free, deleted and checked `404`.

## The last reading

2027-01-02, 10:49 to 11:03 UTC, pin `5bdc3d9e3cbb`, which carries `153590559f` (`git merge-base --is-ancestor`), so the milestone was **unblocked**. One Free image service in `bex-canary`, no build, $0, that computed without a pause from its start. It was started four times on two EPYC Rome nodes, and its log printed `cpu.max` every ten seconds.

- **Every start's limit went down while it computed,** which is what failed before: `40000 100000` at first, `11000 100000` 10 to 20 s later, and no change after that.
- **No point passed the plan.** REST, GraphQL and MCP read at most 0.1 CPU and 100% in every start's first two minutes, and in the first one's first six. The limit read 0.1. At `c711b4595f5b`, 15 of 22 deploys had passed it and read up to 205%.
- **Single points read low,** 69 to 95%, in a container whose own counter used 0.110 CPU without a break. The three surfaces agree on them, and another read of the same minutes with other steps gives 100%. [w8-routine/645](../../645.md) has it.

The fixture was `srv-dcsdch5jnh0c73cnfpog` (disposable), deleted after 13 minutes and checked `404`.

## Not covered

- Any plan but Free. Starter's half CPU runs on the same nodes, so the same factor is likely. A plan of one CPU or more cannot be evened out by a limit for a program that uses one thread.
- How Render's Free plan compares on another day or in another region. The two logs are all that was found with the plan stated.

## Source + Goal linkage

- **Source:** routine `cli-qa` sweep `c4d8`, 2027-01-01, settling the lead sweep `b5e2` left: a Spring Boot service with no port open after 97 s.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)): the same plan gives the same experience. Render parity is a task because deploy times, wakes and CPU metrics are customer-facing.
- **Expected outcome:** a JVM or other CPU-heavy service deploys and wakes on bex Free in about the time it does on Render, on whichever node it lands.
- **Why now:** every deploy, restart and wake of a Free service pays for this, and Free is where a customer first compares bex with Render.
