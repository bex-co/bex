# ADR033 — Workflows: a step journal in Postgres, one Pod per attempt, and Render's own SDK

**Status:** Draft, off-roadmap. Workflows remain an explicit non-goal in [`.pm/DO_NOT_DO.md`](../.pm/DO_NOT_DO.md); this ADR records the design to use if that decision is revisited. It does not authorize implementation.

**Rewritten 2026-12-31.** The first version (2026-07-15) ran runs on a shared Temporal cluster and deferred checkpoint and resume. Render has since added durable flows and made Workflows generally available ([announcement](https://render.com/blog/render-workflows-generally-available), 2026-12-09; [changelog](https://render.com/changelog/render-workflows-now-generally-available), 2026-12-21). Its SDK and CLI sources now show the whole contract between a run and the platform. That contract needs a journal and a scheduler, not a workflow engine, so this version replaces Temporal with Postgres ([Alternatives](#alternatives-considered)).

![ADR033 architecture: a caller starts a run through bex-api, which writes it to the journal, workflows-db; the scheduler in bex-workflows picks the next run fairly by workspace and writes a TaskAttempt; the operator starts one Pod, where Render's SDK in the customer's container talks over a Unix socket to a bex supervisor; the supervisor calls the attempt gateway with a token for that attempt only, and the gateway records each step. Below, one flow runs as three attempts with no Pod in between](assets/ADR033-workflows.svg)

## Context

### What Render ships

A workflow service holds functions of two kinds, written in TypeScript or Python with Render's SDK ([workflows](https://render.com/docs/workflows), [defining](https://render.com/docs/workflows-defining), [limits](https://render.com/docs/workflows-limits), all read 2026-12-31).

|  | Task | Flow |
| --- | --- | --- |
| What it is | one unit of work | a durable function made of steps |
| Where it runs | its own instance | its own instance; its steps run there too |
| On failure | the run retries from the start: 3 retries by default, after 1, 2 and 4 seconds | a failed step retries only if the step asks for it; an uncaught error fails the run |
| On an infrastructure interruption | counts as a failed attempt | replays from the start and reuses the recorded results |
| While it waits for another run | stays active | may be suspended, and is not billed |
| Can also | start tasks | sleep 5 seconds to 30 days, wait for a signal, start tasks and flows |

Runs take no incoming connections. They can reach the workspace's services and datastores over the private network. Every attempt of a run uses the version the run started with, even after a new deploy.

### What the sources show

Render publishes its SDK ([render-oss/sdk](https://github.com/render-oss/sdk), read at `8e9a2f8`) and its CLI ([render-oss/cli](https://github.com/render-oss/cli)) under Apache 2.0. The CLI carries a complete local Workflows server in Go (`pkg/workflows`).

- **The platform starts the service's own start command** with `RENDER_SDK_MODE` (`register` or `run`) and `RENDER_SDK_SOCKET_PATH`. The process does one registration or one attempt.
- **Everything else crosses a Unix socket**, as HTTP with JSON, on 11 routes: `/input`, `/callback`, `/register-tasks`, `/run-subtask`, `/get-subtask-result`, `/step-inline/start`, `/step-inline/attempt`, `/step-inline/complete`, `/step-sleep`, `/step-signal` and `/wait`.
- **Replay is the SDK's work.** `/input` hands it the run's recorded steps. The SDK runs the function from the top, returns recorded results and raises the determinism errors. The platform never runs or interprets the customer's code.
- **Suspending is the platform's work.** The SDK posts what it waits on to `/wait`. The answer is `proceed` with results, or `suspending`. After `suspending` the SDK idles until the platform stops the process.
- **The platform may hold `/wait` open** before it answers. Both SDKs allow 60 seconds.
- **The protocol expects lost and repeated calls.** Steps are keyed by sequence number and the first writer wins. A call can be refused with `run_cancelled`, `missing_start` or `attempt_conflict`.

**What was tried (2026-12-31).** The unmodified Python SDK (`render` 1.17.0) ran against a toy server of about 100 lines that kept the journal in memory and started a new process for every attempt. A flow with a step, a chained task, a 5-second sleep and a second step finished in three attempts, and each function ran once. Killing the first process in the middle of the flow added one attempt and repeated no recorded step. The TypeScript SDK was not tried.

Render does not say what orchestrates its own runs. Its CLI still holds an unused interface named `temporalSignalClient`, so Temporal is a fair guess for Render's side. It is not part of the contract.

## Decision

### D1. The contract is Render's SDK, unmodified

A customer's workflow repository runs on bex with no change but the API address. bex ships no SDK of its own and no extra primitives. The socket API is the compatibility boundary, tested with Render's published packages and with the 26 language-neutral cases in the SDK repository (`fixtures/workflows`).

### D2. The journal is `workflows-db`, a Postgres cluster of its own

Runs, attempts, steps, signals and timers live in `workflows-db`, a CloudNativePG cluster in `bex-system` used for nothing else. Its database and owner are both `workflows`. It has two instances on the platform nodes and continuous backup under its own prefix, `workflows-db/`, like `bex-db` and the three auth databases ([ADR031](ADR031-platform-data-backup.md)).

It is not in `bex-db`, the control-plane database that every API request needs, for three reasons:

1. **A full disk would stop the whole control plane.** `bex-db` has 5 GB and one CPU. At an assumed 10 KB a step, one flow of 10,000 steps writes about 100 MB, so about 50 of them fill it, and Postgres stops when its disk is full.
2. **A restore takes the whole cluster back.** Returning lost workflow data to yesterday would also lose the rows of every workspace and service created since and bring deleted ones back. The services keep running, but an operator has to settle each one by hand ([ADR003](ADR003-control-plane.md), [restore runbook](runbooks/control-plane-restore.md)).
3. **Customers' code sets the load.** Each step is at least two writes, as many as the customer's flow asks for.

A second database inside the `bex-db` cluster would solve none of these, because disk, CPU, connections, WAL and backups belong to the cluster. `workflows-db` is separate from phase 1 on: moving it later would mean moving flows that may sleep for 30 days.

The workflow service itself, with its name, variables and environment, stays in `bex-db` like any other service. No foreign key or transaction spans the two, so deleting a workspace or a workflow service deletes its rows and objects here in a step of its own, which is retried until it succeeds.

| Table | Holds |
| --- | --- |
| `workflow_versions` | image digest, commit, and the tasks and flows it registered. Immutable. |
| `workflow_runs` | one task or flow run: version, state, parent, root, current attempt number, input and result |
| `workflow_attempts` | one Pod's life: start, end, how it ended, and its usage |
| `workflow_steps` | key `(run, seq)`: type, input, output or error, wake time, child run, signal channel |
| `workflow_step_attempts` | failed tries of a step |
| `workflow_signals` | signals received for each run and channel |

- **Small payloads are in the row. Large ones are in object storage**, under the workspace's prefix, and the row holds the reference. Only the gateway and bex-api hold the storage credential. Customers never get an object URL.
- **No payload enters etcd.** None is ever in a custom resource, a Pod spec, a variable, an event or a platform log.
- **State is deleted after 30 days**, as on Render. Metadata goes with the run.

### D3. One new component, `bex-workflows`

It is a Deployment in `bex-system` with two jobs, kept apart from bex-api so that a busy workflow cannot slow the API.

- **The attempt gateway** answers the supervisors. It has no public address.
- **The scheduler** decides what starts next. One replica schedules at a time.

bex-api keeps the public surfaces: it authorizes with OpenFGA, applies rate limits, and writes and reads runs through the same Go package. `bex-workflows` may create and delete `TaskAttempt` resources in workspace namespaces. Like bex-api, it can create no Job or Pod.

### D4. One Pod per attempt, written by the operator

The scheduler writes a `TaskAttempt` resource with ids, the image digest, the plan and the deadline. The operator runs it as one Kubernetes Job with no retries, in the workspace's namespace, as it runs a one-off job's `AppJob` today. It reports how the Pod ended (exit code, out of memory, deadline, lost node) and applies no workflow policy.

The Pod has two containers:

- **The customer's container** runs the version's image with the service's variables, secret files and managed OIDC files.
- **The supervisor** is a small static bex binary. It starts first, as a native sidecar, serves the socket in a memory-backed volume both containers mount, and forwards each call to the gateway.

The Pod carries `app.bex.co/private-network: send-only`, the label background workers and cron runs already carry ([ADR022](ADR022-tenant-isolation.md)). Ending an attempt, for any reason, means deleting its `TaskAttempt`. The operator then deletes the Pod.

A deploy builds the image and runs one `register` Pod of the same shape, because registration runs the customer's code too. A version that registers nothing, or over 500 definitions, fails the deploy.

### D5. A flow is suspended by deleting its Pod

`/wait` is answered in this order:

1. **Something is ready:** answer `proceed` with the results.
2. **Nothing is ready:** hold the call for up to 30 seconds. Most chained tasks end in that time, and the flow goes on in the same Pod.
3. **Still nothing:** record what the run waits on, answer `suspending`, and end the attempt.

Without step 2, a flow that chains ten short tasks in a row would need eleven Pods of its own beside the tasks' ten. A sleep with more than 30 seconds left is suspended at once.

A paused run is rows only. It wakes when a child ends, a signal arrives or its wake time passes, and the next attempt starts with the recorded steps.

### D6. The scheduler is a small state machine with fixed rules

![The states of a run: a pending run starts running when its turn comes; a failed task with retries left and an interrupted flow go back to pending; a suspended flow is paused until a child ends, a signal arrives or its wake time passes, and is then pending again; a running run ends as succeeded, failed or canceled](assets/ADR033-workflows-run-states.svg)

These rules hold in every interleaving. Each is a property test:

1. **One live attempt.** A run has one current attempt number. Every journal write carries its own and is refused (`attempt_conflict`) when it is not the current one, in the same transaction as the write. A late Pod changes nothing.
2. **The first writer wins.** A step's start and its completion are each recorded once.
3. **A child is created with its step**, in one transaction, so a repeated `/run-subtask` returns the same child and starts no second one.
4. **No lost wake.** Pausing reads the waited-on children, signals and timers under the run's row lock. Whatever ends one of them takes the same lock. Postgres notifications only make this faster; a one-second poll finds what they miss.
5. **An ended run stays ended.** Canceling a root run cancels every run under it.
6. **What does not replay.** A flow that runs out of memory, times out, breaks a limit or breaks determinism fails, as on Render. A lost node or an evicted Pod replays, with a growing delay.

A task, or a step with retries left, can still run twice: its work may finish just before the Pod dies, and the result is lost. Render documents the same for steps. Customers must make side effects safe to repeat.

### D7. Tenants are kept apart at every layer

| Layer | Control |
| --- | --- |
| Identity | Each attempt gets a token bound to its workspace, run and attempt number, which expires with the attempt's deadline. It opens only that attempt's journal calls. |
| Delivery | The node driver that writes managed OIDC tokens ([ADR116](ADR116-managed-oidc.md) D9) writes it into a memory volume that only the supervisor mounts. It is never in etcd. |
| Customer's container | It has no platform credential. Ids it sends over the socket are never trusted: the gateway takes the workspace, run and attempt from the token. Taking over the container gains that one attempt's calls, which the SDK could make anyway. |
| Network | The containers of a Pod share a network, so the customer's code can also reach the gateway's address. The gateway therefore trusts no address and refuses every call without a token. Beside DNS, it is the only internal platform address these Pods may reach. |
| Compute | The same isolation as the workspace's services and one-off jobs: its own namespace, the tenant Pod admission policy, quotas, and no Kubernetes token. gVisor is a later option, not a condition. |
| Data | Every row and object carries its workspace, and OpenFGA decides every public read and write. |

The first version required VM-grade isolation. The same customer's services already run the same code without it, and Hetzner Cloud nodes have no `/dev/kvm` ([ADR042](ADR042-sandbox-cluster-substrate.md) D3).

### D8. No workspace can starve another

The scheduler gives turns to workspaces, not to runs. Of the workspaces that have a ready run and room under their caps, the one served longest ago goes next, and its oldest ready run starts. A workspace with 10,000 queued runs gets one turn, like a workspace with one.

- **Caps on each workspace:** compute in use, new Pods a minute, and queued runs. Over a compute cap, runs wait in the queue. Over a rate or queue limit, the API answers 429, as Render does.
- **Work in progress first.** Inside a workspace, chained runs and woken flows go before new root runs.
- **Parents that wait must not block their children.** A task that waits for a task stays active, so parents alone could fill the cap. While a parent waits it gives its share back to the scheduler, up to a second, hard cap on Pods. If every Pod of a workspace is a waiting parent at the hard cap, the newest waiting child fails with an error that says so, instead of hanging until the timeout.
- **A node pool of its own.** Attempts run on a `bex-workflow` pool, so a burst cannot push customers' services off their nodes.

### D9. A run outlives deploys and nodes

- **Images.** A flow can sleep for 30 days, and registry retention keeps images by count. A version's image is kept while any run of it has not ended.
- **Node maintenance.** Draining a node waits for running tasks up to a limit, as it does for cron runs. Flows are interrupted and replay.
- **Logs.** An attempt's Pod carries its run id as a label, so the log shipper attributes lines to the run, as for a one-off job.

### D10. One core for every surface

REST, GraphQL, MCP, the dashboard, Blueprints (`type: workflow`, `node` and `python`) and the unmodified Render CLI share one service package ([ADR006](ADR006-bex-api.md)). The pinned OpenAPI has 27 operations: workflows (5), versions (3), tasks (2), task runs (5), flows (2), flow runs, signals and steps (8), and metrics (2). Ids use Render's prefixes: `wfl`, `wfv`, `tsk`, `flw` and `trn`, none of which bex uses for anything else.

## Limits

Render's per-run limits are copied. Its capacity limits cannot be: `bex-tenant-0`, which also carries customers' services, is eight 8-vCPU nodes ([ADR053](ADR053-node-instance-types.md)). The bex column is a proposal.

| Limit | Render | bex |
| --- | --- | --- |
| Arguments of a run or step; result of a step | 4 MB each | same |
| Steps, chained runs and sleeps in a flow run | 10,000 | same |
| Attempts of a step | 100 | same |
| Attempt timeout | 2 hours, settable from 30 seconds to 24 hours | same |
| Definitions in a service | 500 | same |
| Signal | 250 KB, channel name up to 128 characters | same |
| State retention | 30 days | same |
| Compute in use | 10,000 CPU and 40,000 GB for each workflow service | 8 CPU and 32 GB for each workspace; Hobby 2 CPU and 8 GB |
| Starting runs, Hobby | 50 a minute | same |
| Starting runs, Pro and higher | 150 a second | 10 a second |
| Plans | `flex`, `2c-4g`, `2c-8g`, `4c-8g`, `4c-16g`, `8c-32g` | the first four; the last two are refused by name until a node can run them |

Each lower number is a divergence that needs the user's sign-off in [ADR018](ADR018-render-parity.md).

**Usage.** Fixed plans bill by the second from the container's recorded start and end. `flex` bills the CPU and memory a run really used, which today's 15-second sampling misses for short runs. A node agent reads each attempt's cgroup once a second instead. CPU time there is cumulative, so at most the last second is lost. The supervisor cannot do this, because it sees only its own container, and numbers from the customer's container cannot be trusted. Prices follow [ADR030](ADR030-pricing.md)'s rule, Render × 0.70.

## Phases

Each phase ships to every workspace.

1. **Tasks.** Build, register, run, retry, chain, cancel, logs, REST, CLI and SDKs, with all of D6 to D9 that tasks need. It covers background jobs and batch work, and measures start time and capacity.
2. **Flows.** Step journal, replay, sleep, signals, suspend and wake.
3. **The rest of the product.** Dashboard, MCP, GraphQL, Blueprints and `flex` usage.
4. **Scale, if measurements ask for it.** Images pulled ahead of time, plain Pods instead of Jobs, larger nodes and limits, gVisor.

## What the user decides

1. Whether bex builds Workflows at all.
2. The lower capacity limits above.
3. Whether `flex` runs are free, or billed by duration, until phase 3 measures them.
4. The standing cost: a Postgres cluster and at least one node for the pool.

## Consequences

- Render's SDK, examples and docs work as they are. A change to the socket protocol upstream can break runs, so the SDK version joins the weekly drift checks.
- bex owns the scheduler's correctness, which Temporal would have brought. D6 keeps it small enough to test exhaustively.
- A flow that waits longer than 30 seconds costs a Pod start when it wakes. Customers see that as latency.
- There is one more database, `workflows-db`, to back up, restore and upgrade. Losing it loses every paused run.
- Kubernetes sets the ceiling on starts per second, well below Render's.

## Alternatives considered

| Alternative | Decision |
| --- | --- |
| Temporal as the orchestrator, as in the first version | Rejected. Its main value is replaying workflow code, and here the SDK does that in the customer's container. bex would still need its own journal to answer `/input`, its own fair dispatch to Pods, and storage outside Temporal for 4 MB payloads (it refuses a payload over 2 MB and ends a history at 51,200 events or 50 MB [by default](https://docs.temporal.io/self-hosted-guide/defaults)). What is left for it is timers and a queue, at the price of another stateful system. |
| Hatchet, Trigger.dev or Inngest as the engine | Rejected. Each has an SDK and a run model of its own, so Render's would have to be emulated on top. Two of their ideas are used: [taking turns by tenant in a Postgres queue](https://hatchet.run/blog/multi-tenant-queues) and [a supervisor that starts a container for each run](https://trigger.dev/docs/self-hosting/kubernetes). |
| Freeze and restore the process instead of replaying | Rejected. Render's contract is replay, and the SDK depends on it. |
| A node agent that serves the sockets, as Render appears to do | Rejected for now. It would hold every workspace's access on the node. A supervisor in each Pod holds one attempt's. |
| Long-lived workers that take many runs | Rejected. Render gives each run an instance of its own, and files or memory would leak from one run to the next. |
| `bex-db`, or a second database in its cluster, as the journal | Rejected: D2. |
| A Temporal or Postgres instance for each workspace | Rejected. It costs the most for the smallest customers and isolates nothing the token does not. |

## Verification gates

The status may leave `Draft` only when all of these pass:

1. The unmodified TypeScript and Python SDKs pass their shared cases, and Render's example workflows run on bex with only the API address changed.
2. Property tests of D6 run random interleavings of crashes, repeated calls, signals, cancels and late Pods, and none of the six rules breaks.
3. Killing the gateway, the scheduler, the operator, a node and the journal's primary during a run loses no recorded step and starts no child twice.
4. A hostile task cannot use another attempt's token, read its own, or reach the journal, the control-plane database, the Kubernetes API or node metadata.
5. With one workspace holding 10,000 queued runs, a second workspace's run starts within seconds.
6. A task tree deeper than the cap ends with the error in D8 and never hangs.
7. A flow that slept through a deploy, a node roll and an image cleanup wakes on its own version.
8. The journal is restored from backup in a drill, and paused runs continue.
9. The unmodified Render CLI's workflow commands pass the [compatibility checklist](cli-compatibility-checklist.md), and ADR018 has a row for every surface.
