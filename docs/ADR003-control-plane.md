# bex control plane (source of truth) vs. operator (mechanism)

> **Status: built, and the production path since w1/m9.** The Postgres source of truth lives in `lego/backend/internal/store/` — schema migrations (`tenants`/`apps`/`domains`), a reconciler that projects `apps` rows into `App` CRs, and an internal tenant API on `:8091` — running inside the bex-api binary when `BEX_CP_DB_URI` is set ([ADR006-bex-api.md](ADR006-bex-api.md)). Production sets it from the CNPG `bex-db` Cluster (`lego/operator/config/api/deployment.yaml`). Without it (local dev, e2e) the path is direct: you `kubectl apply` an `App` CR (or call bex-api's verbs), the **operator** reconciles it, and the store is the app cluster's **etcd**. Auth is real (Hydra API keys + Kratos sessions + OpenFGA — [ADR012-auth.md](ADR012-auth.md)).

> **"control plane" is overloaded — three distinct things.** (1) The **bex operator** — a pod that _executes_ deploys (reconciles `App` CRs → Deployment/Service/Ingress); a **client** of the apiserver, runs in-cluster, never on your laptop. (2) The **control-plane node** (apiserver/etcd/scheduler) — the _cluster's_ own master. (3) The **bex control plane** — the subject of this doc: a Postgres-backed service that _decides_ intent (tenants/apps/domains + business logic) and writes the `App` CRs the operator executes. (3) is built into [bex-api](ADR006-bex-api.md) and switched on by `BEX_CP_DB_URI` (set in production); with it off — local dev and e2e — you `kubectl apply` App CRs directly or call bex-api's lifecycle verbs.

bex's Go layer splits into **two collaborating components** — keep them distinct:

|  | **bex control plane** (built, on in production) | **bex operator** (exists) |
| --- | --- | --- |
| role | **policy / intent** — business logic + the source of truth | **mechanism** — make reality match intent |
| owns | tenants, apps, domains, plans/billing, quotas, auth | `App` CR → `Deployment` + `Service` + `Ingress` (+TLS) |
| store | **Postgres** (durable, queryable, backed up) | **none** — it's a k8s controller; its "store" is the API/etcd |
| interface | an API / web UI for users | watches `App` CRs; writes their `status` |
| decides | _what should exist & who's allowed_ | _how to run it_ (rollout, health-gate, idle-hibernate) |
| code | `lego/backend/internal/store` (in the bex-api binary) | `lego/operator/internal/controller` (kubebuilder) |

**Rule of thumb:** business/product logic lives in the **control plane**; the operator stays a thin, idempotent, **CR-driven** reconciler with **no DB** and no policy.

## Request flow: a tenant hosts a new service

Users call the **control plane**, never the operator — the operator has no user-facing API; it's an internal k8s controller at the **tail** of the pipeline.

![Request flow: (1) a tenant calls POST /apps on the bex control plane synchronously; (2) it writes a Postgres row and (3) projects an App CR into etcd; (4) the CR is watched by the bex operator, which (5) reconciles Deployment, Service and Ingress with TLS into a running HTTPS service](assets/ADR003-control-plane.svg)

What the pipeline gets right — and the mistakes to avoid:

- **Users never call the operator; the control plane is the front door.** Don't route `tenant → operator` (it has no API) or `operator → control plane` (the operator is _downstream_ of CRs, not upstream). The operator is always at the tail.
- **Only the first hop is a synchronous "call".** `tenant → control plane` is request/response (returns once the row is written). Everything after — `control plane → App CR → operator → runtime` — is **declarative and eventually consistent**: the control plane writes _desired state_ (a CR), the operator _reconciles_ it asynchronously (level-triggered, not RPC). The App's `status.url` appears once reconcile finishes.
- **The `App` CR is the contract.** The control plane writes intent; the operator executes it. Either side can be built/tested against that contract independently.

## Why a Postgres source of truth (the durability + product case)

- **Durability.** Business data (who owns which app/domain) belongs in a real DB, backed up off-node. Today everything lives only in **etcd** (and the App is **not in git** — Apps are imperative by design). The cluster runs a **single etcd member** for now (interim, while Hetzner quota is being raised — back to a 3-member quorum is a two-number revert); on prod its PV rides the `hcloud-volumes` default StorageClass, so a node _reboot_ or _rebuild_ keeps the volume, but with only one member there is no etcd HA — losing that member's data still loses the unquorumed state. With Postgres as the truth, **etcd becomes a rebuildable projection**: lose the cluster, re-`project` from Postgres.
- **Multi-tenant / BYOD.** Tenants, custom domains, plans, quotas are **relational business data** with queries/joins/an API — not a fit for etcd (size-capped ~8 GB, no queries, no watch-as-a-database). A domain a tenant adds becomes a row → the control plane projects an `App`/Ingress → the operator + cert-manager issue TLS (Traefik routes new hosts with no reload — see [`docs/ADR002-architecture.md`](ADR002-architecture.md)).
- **API/UI.** Users interact with rows through a product API, not `kubectl`.

## Multi-tenancy: isolation units ≠ worker pools

A tenant maps to an **isolation unit** (namespace / vcluster / sandbox), **not** to a worker pool — the two are orthogonal. A **worker pool** (`worker-0`, `worker-1`, …) is a group of identical **machines** that exists for _infrastructure_ reasons (CPU vs GPU vs ARM, region, spot vs on-demand); there are few of them and **all tenants share them**. A **tenant** is _who_ + isolation/billing, and there can be thousands.

So **one pool per tenant is wrong**: each pool needs ≥1 machine, so it would mean ≥1 dedicated machine per tenant — cost blows up and it defeats bex's whole model (bin-pack many tenants' pods onto shared nodes, idle-evict, autoscale machines by _aggregate_ demand). `worker-1`/`worker-2` are added by machine _shape_, never per tenant.

How a tenant is actually isolated (weak → strong; **all share the same worker pools**):

| unit | strength | machines | use |
| --- | --- | --- | --- |
| **namespace / tenant** | soft (shared kernel) + RBAC/Quota/NetworkPolicy | shared | default; cheapest, densest |
| **vcluster / tenant** | stronger API isolation (own apiserver view) | shared | the planned per-tenant vcluster |
| **sandbox/microVM / workload** (OpenSandbox·Kata·Firecracker) | hard (own kernel) | **still shared** | bex's `sleep=free` runtime |
| **dedicated nodes/pool / tenant** | physical | **dedicated** | **exception**: paid/compliance only |

Only the last row ties a tenant to dedicated machines — and even then it's "pin tenant X's pods to a dedicated pool" via node **taints** + pod **nodeSelector/affinity**, a premium opt-in, not `worker-N = tenant N`.

**In the control plane:** a tenant row → an isolation unit (namespace/vcluster/sandbox); its Apps deploy there and **bin-pack onto the shared worker pools**. An App that needs special hardware (GPU) lands on the matching pool via a _scheduling constraint_, not because the pool belongs to it.

## Tiers (plans) → pod resources → machine provisioning

A **tier/plan** (Free, Starter, Standard, Pro, …) is just a fixed **resource allocation** per pod — RAM + CPU, nothing more. The operator expresses it as the pod's `requests` = `limits` (that's k8s's only knob for "give this pod exactly X"); same mechanism for every tier, only the numbers differ.

**The ladders live in one place:** [`lego/types/tiers/tiers.yaml`](../lego/types/tiers/tiers.yaml), one family per product surface — `compute` (App instance types, mirrors render.com/docs/compute-plans) and `postgres` (Database instance types, Render's family-size naming: `basic-256mb`, `basic-1gb`, …). The operator (pod resources + CNPG cluster sizing), the control-plane store (tier/plan validation), and the public API (Render's `plan` field, `serviceDetails.plan` in REST / `plan` in GraphQL) all read this one catalog rather than keeping their own copies. It carries no pricing: backend-only `internal/pricing/pricing.yaml` drives the advisory estimate and the Stripe Billing catalog (ADR030/ADR040), keeping money out of the operator.

**Provisioning = bin-pack the sum, autoscale by the sum.** Pods of all tiers **bin-pack onto the shared worker pools** (scheduler `MostAllocated`, for density). The machine capacity you must run ≈ **Σ(running pods' tiers)**; as that sum grows the autoscaler/CAPI **adds a machine**, as it shrinks (after idle-evict) it **removes** one. There are **no per-tier pools** — a tier only sets how big the pod is.

**Node size is bounded by the largest tier offered.** A `Pro Ultra` pod (32 GB/8 CPU) needs a node ≥ that — so either the pool uses big enough machines (on Hetzner a `ccx`/`cpx` with ≥32 GB) or the offered tiers are capped to what the node catalog holds.

**Free web tier = sleep-when-idle (decided).** Idle free web services **hibernate** (`sleep = free`) and **wake on the next public request** via the gateway **activator** (Knative-style); a sleeping pod occupies nothing, so the cluster **overcommits well beyond Σ** and Free approaches \$0. So the `Σ(running pods)` above is really `Σ(paid pods + currently-awake free web pods + private/worker pods)` — sleeping free web services don't count. **Private services and background workers stay running even on Free:** neither has a public Ingress wake path, and private in-cluster traffic does not traverse the activator that records activity. Sleeping either would make ordinary traffic invisible and could park it permanently. This deliberately spends the pod until an internal traffic observer and wake path exist. **Paid tiers stay reserved** (always-on, `request=limit`). The price of web auto-sleep is a **cold-start** on wake (hold/queue the first request while the pod resumes) and an **idle-detector + activator in the request path**. This is the same `sleep = free` loop bex already runs for the OpenSandbox runtime (idle → pause, request → resume) — see [`ADR002-architecture.md`](ADR002-architecture.md). **The default makes this real (w6/m116):** `spec.idleTTLSeconds: 0` (the value a free service is created with) means **the platform default idle window — 15 minutes**, not "never"; the operator resolves 0 to that window, so a free web service sleeps by default with no per-service configuration. Before w6/m116 the operator read 0 as "disabled", so no free service created the normal way ever hibernated and this overcommit assumption did not hold in practice. A free user can neither switch auto-sleep off nor pick another window: since w1/m1124 every surface accepts only `0`, matching Render's fixed 15-minute free spin-down ([ADR018 § Services & lifecycle](ADR018/services-lifecycle.md), Free web service spin-down window). **Idle means no inbound traffic (w1/m151):** an awake service's requests go straight to its own Service, never through the activator, so the `last-active` stamp alone could not see them and a service under steady traffic slept 15 minutes after every wake. Before hibernating, the operator now reads the traffic Prometheus already scrapes — Traefik's request counter for the App's Service and the `websocketegress` frame counter — and advances the stamp to the latest of them, so the window runs from the last request served. A metrics read error keeps the service awake (re-asked each minute); with no `BEX_PROM_URL` the stamp alone decides. **First and freshly scraped traffic count (w4/m164):** a counter series is created by the request it counts, so the read also treats a series first appearing already positive as traffic (a fresh service's first request, a new Traefik pod, method or status), alongside reset-safe increases of established series, and it asks at the decision instant as well as on its 15-second steps, so a scrape landing after the last step is not dropped. A flat counter never counts, so a quiet service still sleeps, at most about a minute plus a scrape after its window; traffic newer than the latest 15-second scrape cannot be seen. **A request counts when it arrives (w4/m164, a664):** Traefik counts a request only once its response ends, so a first response still streaming (SSE, a long download) was no traffic and the service slept under it. The `websocketegress` plugin, already on every App router, also counts each inbound request on arrival, before forwarding (`bex_http_request_starts_total{app_id}`), and the read treats it like the other counters. A service therefore stays awake its full window after a request arrives; a stream that outlasts the window is not renewed by its own outgoing bytes. Because Traefik loads the plugin only at startup, the plugin ConfigMap's name carries a hash of its files and Traefik mounts it by that name, so a code change rolls the edge. Superseded ConfigMaps are not pruned, so the two Argo Applications can converge in either order. Render documents only the 15-minute inbound HTTP/WebSocket rule; the custom positive window is the existing bex extension, and API/dashboard phase reporting is unchanged.

**Where it lives in bex:** `App.spec.tier` (set from the row's plan in Postgres for store-managed Apps, or via the public API's plan-change verb for bare-CR Apps) → the operator translates it to the pod's `requests/limits` from the shared tier catalog; the **auto-allocator** bin-packs + idle-evicts; CAPI / Cluster Autoscaler turns the aggregate into machines. _(Planned: the autoscaler wiring — today machine count is manual.)_

## One Postgres, owned by the control plane

- **One instance**, not two — two Postgres for one product is wasted ops at this scale.
- **Only the control plane connects to it.** The operator does **not** share it (it has no DB). If the operator ever needs its own state, isolate at the logical level — separate **database/schema + role** in the same instance — not a second server.
- **Don't** put business logic in the operator (keep it mechanical) **or** in Postgres itself (triggers/stored procedures) — logic lives in the control plane's Go code; Postgres is storage.
- **Don't** have the operator read Postgres directly instead of CRs — that throws away k8s watch/RBAC/GC and forces you to rebuild change-notification.

## Schema sketch (illustrative)

```sql
tenants        (id, name, plan, created_at, …)          -- plan = WORKSPACE plan: hobby|pro|scale|enterprise
tenant_members (tenant_id→tenants, subject, role, …)    -- who belongs to a workspace + role; PK (tenant_id, subject)
apps           (id, tenant_id→tenants, name, repo|image, port, replicas, idle_ttl, …)
domains        (id, app_id→apps, host, verified_at, cert_status, …)   -- BYOD custom domains
-- + accounts/auth, usage/billing, audit
```

The control plane reconciles these rows into `App` CRs (e.g. an `apps` row + its primary `domains` row → an `App` with `spec.host`); the operator does the rest.

**Workspaces (a tenant's product lifecycle, w6/m1).** A tenant _is_ a Render "workspace". `tenants.plan` carries Render's post-2026-04-23 flat-rate **workspace** plan (`hobby`/`pro`/`scale`/`enterprise`) — distinct from `apps.tier`, the per-service compute ladder (`lego/types/tiers`); a workspace on any plan runs services of any instance size. `tenant_members` records membership + role, and is the OpenFGA `workspace:<tenant-id>` tuples' relational mirror (`subject` is the Kratos identity / Hydra client granted the matching relation). The **workspaces feature** (`lego/backend/internal/workspaces/`) is the one place a workspace's row, its `tenant_members`, and its OpenFGA tuples move together — create (atomic tenant + owner-admin, then the FGA grant, compensating-delete on grant failure), rename, and delete (FK cascade drops apps/domains/members, the projector prunes the orphaned `App` CRs, the FGA tuples are revoked, and injected purgers tear down out-of-cascade resources). Plan limits are enforced server-side: five Hobby workspaces per user, 25 services per Hobby workspace (counting suspended, in the create path), one member on Hobby (`store.CanAddMember`). The lifecycle is GraphQL-only (`workspaces` query + `createWorkspace`/`renameWorkspace`/`deleteWorkspace`) because Render exposes **no** REST workspace-mutation API — its `/v1/owners` surface is read-only (the read `owners` endpoints + MCP workspace tools are w6/m2).

## What's built vs. planned

- **Built:** the `App` CRD + operator (reconcile → Deployment/Service/Ingress/TLS), GitOps platform (Traefik, cert-manager, Zot, Argo), the local CAPD mock → Hetzner CAPH, the product API (bex-api: REST/GraphQL/MCP, auth, logs/metrics, env vars, managed Postgres), the dashboard, and the Postgres control plane itself (`lego/backend/internal/store/`: schema + tenant/domain rows + projection to CRs, opt-in via `BEX_CP_DB_URI`).
- **On in production since w1/m9:** `BEX_CP_DB_URI` points bex-api at the CNPG `bex-db` Cluster, so Postgres is the effective store and etcd its projection. etcd snapshots stay as the cluster's own recovery path ([ADR011-etcd-backup-restore.md](ADR011-etcd-backup-restore.md)); `bex-db` is backed up and restored per [ADR031](ADR031-platform-data-backup.md#bex-db-restore), and a restore cutover follows [the control-plane restore runbook](runbooks/control-plane-restore.md).

## Deleting only what the database deleted (w10/m778)

Two passes delete cluster objects by reading the database: the App projector (`Reconciler.ReconcileOnce`) deletes an owned `App` CR whose `apps` row is gone, and the namespace reconciler (`pruneOrphans`) deletes an owned `<ws>` and `<ws>-sandbox` namespace whose `tenants` row is gone. Deleting a namespace takes every App, Secret, datastore and volume inside it. Until w10/m778 both read a **missing row** as a **delete**, and ownership ([ADR043 D9](ADR043-tenant-namespace-isolation.md#d9--the-orphan-prune-is-scoped-to-one-control-plane-identity)) is the `BEX_CP_IDENTITY` label alone. So bex-api pointed at an empty database deleted every service and workspace in the cluster, and so did one restored to an earlier time (everything created after the restore point), or a foreign one under the same identity. An empty database needs no operator mistake: `bex-db` bootstraps with `initdb`, so a deleted and re-synced Cluster comes back empty and migrated.

**An absent row is not evidence of a delete.** A prune deletes an object only on positive evidence that the database deleted it:

- **Tombstones.** Migration 0364 adds `projection_tombstones (kind, id, deleted_at)` and an `AFTER DELETE` row trigger on `apps` (kind `app`) and on `tenants` (kind `workspace`). A row trigger sees every delete, FK cascades included, so no Go path can forget to write one. The tombstone holds the id and the time only, no personal data. A trigger here records a fact every delete path must leave, as `apps_retire_usage` (migration 0151) does; the rule that reads it lives in Go. A delete committed before migration 0364 left no tombstone, so an object still standing from one is kept like any other orphan; the prunes ran every 30 to 60 seconds before it, so none is expected.
- **The rule.** Both prunes keep their guards (ownership, the UID precondition, the fresh `GetApp`/`GetTenant` read that answers `ErrNotFound`) and add one: the id has a tombstone (`AppDeletionRecorded`, `TenantDeletionRecorded`). A namespace is checked against its workspace label, so a workspace's tombstone covers both its namespaces.
- **A kept orphan** is an owned object whose row is absent and which has no tombstone. It is never deleted by bex-api. Every pass counts it in `bex_controlplane_prune_refused_total{kind,reason="no_tombstone"}` (`kind` = `app` or `namespace`), the first refusal per process logs its name, and `BexControlPlanePruneRefused` fires while the count rises. An operator decides each one with [the control-plane restore runbook](runbooks/control-plane-restore.md): re-insert its row, or delete it by hand.
- **The breaker.** A bug that deletes rows in bulk would write tombstones in bulk. A pass whose deletions span more than **max(3, 10% of the owned workspaces)** workspaces deletes none of them and counts each as `reason="breaker"`. It counts workspaces, not objects, because one workspace delete removes all of its Apps and both of its namespaces at once, and is ordinary traffic. Owned workspaces are the distinct namespaces of the owned App CRs (projector) or the distinct workspace labels of the owned namespaces (pruner). Below four owned workspaces the breaker never trips; there the tombstone rule is the guard.
- **The pause.** `BEX_CP_PRUNE_PAUSED=true` makes both prunes delete nothing while creates and updates continue. Each object they would have deleted counts as `reason="paused"`, so the alert keeps firing until the switch is turned off. It is the first step of a restore cutover.
- **Retention.** The daily retention sweep (`audit.Service`) drops tombstones older than 30 days. That is far longer than any delete can wait for its prune (a pause during a restore, a projector outage). A tombstone dropped while its object still exists turns a delete into a kept orphan, which is the safe direction.

What a restore brings back is out of the projector's reach: a service or workspace deleted after the restore point has its row again and is projected again. The runbook lists those for the operator.

Every path that deletes an `apps` or `tenants` row, and the tombstone it leaves:

| path | deletes | tombstones |
| --- | --- | --- |
| Service and build-source delete, REST/GraphQL/MCP (`apps.Service.Delete` → `PGStore.DeleteApp`) | the `apps` row | `app` |
| Project delete (`projects.Service.deleteProject` → `Services.Delete` for each service) | each service's `apps` row | `app` for each |
| Internal tenant API `DELETE /v1/apps/{id}` (`store.API.deleteApp` → `DeleteApp`) | the `apps` row | `app` |
| A create that failed (`apps.Service` → `RollbackAppCreation`) | the provisional `apps` row | `app` (kept: the rollback removes the usage record, not the tombstone) |
| Workspace delete (`workspaces.Service.Delete` → `PGStore.DeleteTenant`) | the `tenants` row, and its `apps` rows by the `apps.tenant_id` cascade | `workspace`, and `app` for each cascaded service |
| Account deletion (`accounts.Service` → `Workspaces.Delete` for each workspace it deletes) | as workspace delete | as workspace delete |
| A workspace create whose admin grant failed (`DeleteTenant` compensation) | the new `tenants` row | `workspace` |
| Blueprint disconnect (`PGStore.DisconnectBlueprint`) | nothing: resources remain, as on Render | none |

`TRUNCATE` fires no row trigger and leaves no tombstone. No code path truncates either table, and if one did, the prunes would keep the objects.

## Account deletion tombstone (ADR086)

The control-plane database owns the durable account-deletion tombstone. It is committed before cleanup and onboarding consults it before cached workspace resolution or tenant minting. Kratos remains the identity store, but its identity is deleted only after the control plane converges workspace and credential cleanup.
