# w8-routine · m1009 — A plan's CPU does the work Render's does: an app that starts in 31 s on Render's Free plan takes 91 to 214 s on bex's

**Worker:** worker8 **Goal:** a service that moves from Render to bex on the same plan starts, wakes and answers in about the same time. **Status:** blocked on production's pin (t001 to t004, t007 and t008 done; t006's records wait for the walk's times)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) — **DONE** | What a plan's CPU is worth on each tenant node, and the rule that evens it out | 1h | — |
| [t002](done/t002.md) — **DONE** | The operator gives a service its CPU limit by that rule | 1h30m | t001 |
| [t003](done/t003.md) — **DONE** | Metrics, autoscaling and every plan figure still read the plan's CPU | 1h | t002 |
| [t004](done/t004.md) — **DONE** | A busy neighbor on a higher limit takes nothing from a paid service | 45m | t002 |
| [t005](t005.md) | Production is walked with the same app | 45m | t003, t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](done/t007.md) — **DONE** | Simplify | 15m | t006 |
| [t008](done/t008.md) — **DONE** | Test coverage | 45m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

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

## Not covered

- Any plan but Free. Starter's half CPU runs on the same nodes, so the same factor is likely. A plan of one CPU or more cannot be evened out by a limit for a program that uses one thread.
- How Render's Free plan compares on another day or in another region. The two logs are all that was found with the plan stated.
- The wake of a sleeping Free service, which runs the same start.

## Source + Goal linkage

- **Source:** routine `cli-qa` sweep `c4d8`, 2027-01-01, settling the lead sweep `b5e2` left: a Spring Boot service with no port open after 97 s.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)): the same plan gives the same experience. Render parity is a task because deploy times, wakes and CPU metrics are customer-facing.
- **Expected outcome:** a JVM or other CPU-heavy service deploys and wakes on bex Free in about the time it does on Render, on whichever node it lands.
- **Why now:** every deploy, restart and wake of a Free service pays for this, and Free is where a customer first compares bex with Render.
