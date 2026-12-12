# w6 · m998 — `POST /v1/services/{id}/jobs` runs the command, as Render's one-off jobs do

**Worker:** worker6 **Goal:** a one-off job runs its `startCommand` on the base service's last successful build with the service's configuration as it was at creation, on the service's plan or the `planId` given. It reports Render's statuses, its logs read by its id, it is billed per second, and the pinned CLI's `jobs create`, `list` and `cancel` work unmodified, as on [render.com/docs/one-off-jobs](https://render.com/docs/one-off-jobs). **Status:** done (production walk 2026-12-12 on pin `a4603109f310`, t006)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record the 2026-12-10 reopening in ADR018, ADR035 and the jobs package](done/t001.md) — **DONE** | 40m | — |
| t002 | [An `AppJob` resource that the operator runs as a Kubernetes Job from the base service's last successful release](done/t002.md) — **DONE** | 2h30m | t001 |
| t003 | [bex-api creates, reads and cancels jobs on REST, GraphQL and MCP instead of answering 410](done/t003.md) — **DONE** | 2h | t002 |
| t004 | [A job's logs read by its id, and appear in the workspace's logs](done/t004.md) — **DONE** | 1h | t002 |
| t005 | [A job's run time is billed per second at its plan's rate](done/t005.md) — **DONE** | 1h30m | t003 |
| t006 | [Walk on dev-6 and production with the pinned CLI, then the ledgers say what shipped](done/t006.md) — **DONE** | 1h30m | t003, t004, t005 |
| t007 | [Render parity](done/t007.md) — **DONE** | 45m | t006 |
| t008 | [Simplify](done/t008.md) — **DONE** | 20m | t007 |
| t009 | [Test coverage](done/t009.md) — **DONE** | 45m | t007 |
| t010 | [Closeout](done/t010.md) — **DONE** | 10m | t008, t009 |

## Definition of done

- On production, in a disposable workspace with a Starter web service, the pinned CLI's `bex jobs create <srv> --start-command 'echo hi'` answers 201 with a `job-…` id. The job goes `pending` → `running` → `succeeded`, and `bex logs --resources <job id>` shows `hi`.
- A command that exits 1 ends `failed`. `sleep 3600` cancelled with `bex jobs cancel` ends `canceled`, and its pod is gone within a minute.
- A job created with another `planId` gets that plan's CPU and memory. An unknown or wrong-type `planId` is refused before anything is written, and so is a plan bex has no nodes for, with the same sentence as a plan change.
- A redeploy and a suspend of the base service while a job runs leave the job running, as Render's page says. A job created after an env-var change sees the new value, and a job created before it keeps the old one.
- A job on a disk-backed service does not see the disk. A job on a cron job (`crn-…`) runs on a cron plan.
- A Free service's create is refused with a named error. The job's run time appears in the workspace's usage at its plan's per-second rate.
- REST, GraphQL and MCP agree on the job's fields and errors. bex-api's RBAC still has no `jobs: create` or `pods: create` in tenant namespaces.
- ADR018's One-off jobs row is ✅ on REST, GraphQL and MCP, with the dashboard column left to [m999](../../m999/README.md). The CLI checklist's `jobs` rows cite the production walk.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, item 1, filed by the user's `/pm them to w6`. Read against `origin/main` at `a2b515b56a`, and rechecked at `7ca5cc5ab6`.
  - **Render:** [render.com/docs/one-off-jobs](https://render.com/docs/one-off-jobs):
    - "A one-off job uses the same build artifact and configuration as one of your existing Render services", taken as a snapshot when the job is created;
    - `startCommand` is required and `planId` is optional;
    - "billed at the per-second rate for its specified compute plan";
    - terminated after 30 days;
    - "If you redeploy or suspend the base service of a running one-off job, the job is _not_ terminated";
    - logs on the service's One-Off Jobs page and in the workspace log stream.

    [render.com/docs/disks](https://render.com/docs/disks): "You can't access a service's disk from a one-off job you run for the service". Render's pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) has `/services/{serviceId}/jobs` (GET, POST), `/jobs/{jobId}` and `/jobs/{jobId}/cancel`, and its logs `resource` filter takes "the id of a server, cronjob, job, …".
  - **bex at `a2b515b56a`:** `lego/backend/internal/jobs/service.go:195` (`Create`) answers `410 ONE_OFF_JOBS_UNSUPPORTED` once the caller is authorized. List, get and cancel serve pre-gate history. Before the gate (w4/m116 t003, 2026-10-02), bex-api submitted Kubernetes Jobs itself and production RBAC refused every one. [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) "One-off jobs (run a command)" is `—`, "off-roadmap (`DO_NOT_DO` §pillar 5)", with no user sign-off.
- **User decision (2026-12-10):** the user chose B on [w1/204](../../../w1/done/204.md) by filing this proposal with `/pm them to w6`, after the proposal named the filing as that choice. The filing amends `.pm/DO_NOT_DO.md` and archives w1/204. t001 amends the design records.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a database migration, an asset build or a check such as Render's `deploy-yc-qm` template's `qm check --live` runs on bex as on Render, from the API, the pinned CLI or MCP. The run is billed and its logs are kept.
- **Why now:** the pinned CLI ships `jobs create`, which answers 410 on bex today. w1/204 waited five days on this choice. [m999](../../m999/README.md), [m1000](../../blocked/m1000/README.md) and [m1001](../../m1001/README.md) all build on t002's `AppJob`.
- **Security:** a job runs a caller's command in the service's image, which a Developer can already do with `bex ssh`. The create keeps the `can_create` gate (`service.go:195-205`, codex round-5 F2). bex-api still never authors a Pod: as with a cron job's Trigger Run (`lego/operator/internal/controller/cron_manual_intent.go`), bex-api records an intent and the operator, constrained by `deploy/gitops/base/operator-workload-admission.yaml`, creates the Job, so the codex round-9 #2 boundary holds. Every second is billed.
- **Related, not folded in:** w34-routine/256 (the Billing role reads job history), 203 and 189 (validation before authorization) and 159 (inverted time ranges) stay with their own queue.
- **Render parity task included (t007):** the change is customer-facing on REST, GraphQL, MCP, the CLI and logs.

## Unblock record (2026-12-12)

- **Source:** verified evidence. `git merge-base --is-ancestor 7eb7a55f7c a4603109f310` holds, and production's `appjobs.app.bex.co` CRD exists with `bex-api` and the controller manager up on the pin.
- **Next:** t006's production walk with the unmodified pinned Render CLI v2.43.0 (a fixture in `bex-canary` if `createWorkspace` still answers `PAYMENT_REQUIRED`, as in m996 t006 and m997 t004), then ADR018's row, the CLI checklist and t010.
