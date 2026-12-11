# ADR041 — Service addresses: internal and public, for web and private services

**Status:** Accepted — implemented (w9/m57 + w9/m58, 2026-07-26): D1–D3 slug Service + fromService slug resolution + private-service `status.URL`; D4 `internalAddress` on REST/MCP/GraphQL + dashboard Connect Internal / Service Address, with the contract methods (`EffectivePort`/`InternallyAddressable`/`InternalAddress`) hoisted to `types/v1alpha1` so the operator and bex-api derive one address. D6 discovery hostname: w5/m148 (2026-10-20)

The single reference for what a service's **public address** (the HTTPS origin the edge serves) and **internal address** (the private hostname sibling services connect to) look like on bex, what they look like on Render, and the decisions that close the gap. Datastore addresses (Postgres `dpg-…`, Key Value) have their own ADRs ([ADR009](ADR009-postgresql-management.md), [ADR021](ADR021-keyvalue-management.md)) and are out of scope here except where noted.

## Render's model (evidence)

| Axis | Render behavior | Evidence |
| --- | --- | --- |
| Public address | `https://<slug>.onrender.com`; `slug` defaults to the service name, silently gains a short random suffix (`-p9vq`, `-bkxk`) on a **global** collision, including with a slug a deleted service held (never reused, Rule 4) | [duplicate-service-names.md](render-artifacts/duplicate-service-names.md) |
| Internal address | bare `<hostname>:<port>`, optional protocol prefix — `elasticsearch-2j3e:9200`, `http://elastic-qeqj:10000`. No DNS suffix, no namespace segment. The hostname is the **slug** (note the suffixed examples) | [render.com/docs/private-network](https://render.com/docs/private-network) |
| Which types are addressable | Web services and private services both carry an internal address (a private service labels it its **Service Address**); background workers and cron jobs can dial out but are not addressable | same |
| Scope | Same private network ⇔ same **region** and same **workspace**; project-environment network isolation narrows it further | same |
| Discovery | Dashboard **Connect → Internal** tab per service; the deploy-detail header also shows the internal address | same + [deploy-detail-page.md](render-artifacts/deploy-detail-page.md) (line "Render's header shows an internal address, while the current bex dashboard/API contract does not supply one") |
| Blueprint | `fromService: {property: host \| port \| hostport}` env vars resolve to the internal hostname/port | render.yaml docs |
| Default web port | `PORT` is injected; Render's default is `10000` (visible in the doc example `elastic-qeqj:10000`) | private-network doc |
| REST fields | `serviceDetails.url` present for web_service, **absent for private_service/background_worker**; `slug` present on **all** types; **no** internal-address REST field exists — consumers derive `<slug>:<port>` | [service-addresses.md](render-artifacts/service-addresses.md) §3 (captured 2026-07-26) |
| Multi-instance discovery | `[INTERNAL_HOSTNAME]-discovery` hostname resolves to all instance IPs; injected as `RENDER_DISCOVERY_SERVICE` | [service-addresses.md](render-artifacts/service-addresses.md) §5 |

## bex today

All tenant Apps share one namespace (`BEX_CP_APPS_NAMESPACE`, default `default`); isolation is label-scoped NetworkPolicy ([ADR022](ADR022-tenant-isolation.md)), not namespace or DNS scoping.

| Axis | bex behavior | Where |
| --- | --- | --- |
| Public address | `https://<slug>.<BEX_BASE_DOMAIN>`; slug = `spec.subdomain` (minted globally-unique with a random suffix on collision, w4/m19; a deleted service's slug is never minted again, migration `0278_service_slugs`), fallback CR name; precedence `spec.host` → platform host → `spec.hosts[]` | `AppSpec.EffectiveHosts` / `PlatformSubdomain` (`lego/types/v1alpha1/app_types.go:511`), `apps.slug` column |
| Internal DNS identity | the k8s Service named after the **App CR**. Store-managed CRs are named `<tenant>-<name>` (`tea-<xid>-web`), so the resolvable internal hostname carries the tenant prefix | Service create `app_controller.go:1114`; `core.CRName` (`lego/backend/internal/core/base.go:728`) |
| Internal address surfaced | `status.URL` for a private service / worker-shaped App is the k8s FQDN `http://<crName>.<ns>.svc:<port>`; bex-api round-trips it into `serviceDetails.url`. No Connect-style internal-address surface exists | `app_controller.go:1241`; `apps/render.go` ("url" set whenever non-empty) |
| Port | `spec.port`, default **3000**; `PORT` injected, never user-shadowable | `app_controller.go:313`; `appEnv` |
| Blueprint | `fromService` `host`/`hostport` inject the **bare Blueprint name** (`api`, `api:8080`) | `apps/deploy.go:1426,1430`; asserted by `stack_test.go:242` |
| Scope | DNS resolution is cluster-wide; **reachability** is what's workspace-scoped (per-App NetworkPolicy; environment isolation narrows it, w6/m19) | [ADR022](ADR022-tenant-isolation.md) |

## Gaps

1. **`fromService` host literals were broken for store-managed stacks.** The injected hostname was the bare Blueprint name, but since w4/m19 the Service object is named `<tenant>-<name>` — the bare name has nothing to resolve to. (ADR006 §Blueprint claimed "bare `<name>` resolves because every bex Service is named after its App" — true only for legacy/hand-applied CRs whose CR name _is_ the bare name; corrected in w9/m57.) **Repro'd live 2026-07-26** (fresh CAPD mock cluster, host operator, projector-shaped store-managed pair `tea-m57a-web`/`tea-m57a-api` with minted-slug subdomains): from the web pod, `wget http://api:8080/` → `wget: bad address 'api'` (the old injected value — DNS has nothing under the bare name), while `http://tea-m57a-api:8080/` (CR-named Service) and `http://api-x9z2:8080/` (slug Service, post-fix) both answer. Fixed by D2+D3 the same day: the slug Service resolves, the resolver injects the slug (`stack_test.go` `TestDeployStackFromServiceHostResolvesToTheSlug` covers the forward-reference and idempotent re-apply paths; `store_pg_test.go` `assertSlugMinting` covers real-Postgres slug minting). Cross-workspace counter-probe from a `tea-other` pod to `api-x9z2:8080` **timed out (denied)** — the slug Service adds a DNS name, not a policy hole, and the same-workspace control stayed green.
2. **The internal hostname is not Render-shaped.** Render: `<slug>:<port>`. bex: `<tenant>-<name>.default.svc:<port>` (tenant-prefixed CR name, k8s FQDN when surfaced).
3. **No internal-address surface.** Render shows Connect → Internal / Service Address / deploy-header internal address; bex's dashboard and API supply none (recorded in [deploy-detail-page.md](render-artifacts/deploy-detail-page.md) as deliberate scope at the time).
4. **A private service's `serviceDetails.url` leaks a k8s implementation detail** (`http://….svc:3000`) where the 2026-07-26 docs reading had Render **omit the field entirely** ([service-addresses.md](render-artifacts/service-addresses.md) §3). The operator-side value fix is w9/m57 t005; whether bex's REST omits-vs-extends the field is w9/m58 t001's shape decision. **Corrected 2026-11-18 (w9/m473):** Render's recorded responses carry the field as `<slug>:<port>`, so it is a value divergence, and bex now sends that value.
5. **Default port (w8-routine/168, 2026-10-21):** a service created without a port gets Render's `10000`. Services created earlier carry their port explicitly (the CRD default stored 3000 on them), so none moved; a Render-documented command that binds `10000` literally now passes the health check on a new service.

## Decisions

### D1 — The internal hostname is the slug

The canonical internal address becomes **`<slug>:<port>`** — the same globally-unique slug the public host uses, so the two origins of one service differ only in suffix, exactly Render's shape:

```
public    https://<slug>.<BEX_BASE_DOMAIN>
internal  <slug>:<port>            (protocol prefix optional, chosen by the caller)
```

The slug is already globally unique across all workspaces (w4/m19), DNS-safe ([ADR020](ADR020-identifiers.md) hyphen rule), and **immutable** (service rename mutates only `displayName`, never `spec.subdomain` — ADR018 w8-routine/m8 row), so slug-named Services cannot collide in the shared namespace and internal addresses are rename-stable. Legacy CRs without a slug fall back to the CR name via `PlatformSubdomain` — for them the slug-named Service coincides with today's CR-named Service, a no-op.

### D2 — Mechanism: a second slug-named ClusterIP Service

The operator adds a slug-named ClusterIP Service (same selector, same port, App-owned) alongside the existing CR-named Service for every addressable App (web + private). The CR-named Service **stays** — existing in-cluster consumers, `status.URL` readers, and hand-applied CRs keep working; the slug-named Service is the documented, surfaced identity. Bare `<slug>` resolves in-pod via the namespace search path (`default.svc.cluster.local`), giving Render's suffix-less form without touching DNS config. **Amended by w9/m495 (2026-11-19):** a build Job that runs outside its App namespace (`BEX_BUILD_NAMESPACE`) gets that namespace's search domain through `dnsConfig.searches`, so `fromService` `host`/`hostport` resolves in the build too ([ADR022 § Build reach to the owning workspace's services](ADR022-tenant-isolation.md#build-reach-to-the-owning-workspaces-services-w9m495-2026-11-19)). **Amended by w22/068 (2026-12-11):** a slug may start with a digit, as Render's own `9router` template's does (Render's hostnames follow RFC 1123), but a Service name is a DNS-1035 label and must start with a letter. The API server refused the alias `9router`, and the refusal failed the whole release. Such a slug's alias and its D6 discovery Service are now named `slug--<slug>` and `slug--<slug>-discovery` (`serviceNameForHost`, `lego/operator/internal/controller/slug_dns.go`), and the operator never sends a name the API server refuses. The cluster's CoreDNS, whose Corefile GitOps now owns ([`deploy/gitops/base/coredns.yaml`](../deploy/gitops/base/coredns.yaml)), rewrites a query for `<digit-first label>.<namespace>.svc.cluster.local` to that prefix and the answer back. So `9router:<port>` and `RENDER_DISCOVERY_SERVICE=9router-discovery` stay Render-shaped and resolve from a peer. Every name that resolved before resolves the same, because no Service could carry a digit-first name. Only a service whose own slug is `slug--<digit-first slug>`, in the same workspace, could meet that name already taken; its alias is then skipped with a log, as for any name another object owns. Checked on production pin `74e0dd66cd07` (2026-12-11): from the shell of a live `9router-render-template` service, whose slug was `9router-6ahf`, `getent hosts` answered `9router-6ahf` and `9router-6ahf-discovery` under those names, and `http://9router-6ahf:20128/api/health` answered.

Isolation is unaffected: NetworkPolicies select **pods** by label ([ADR022](ADR022-tenant-isolation.md)); a second Service over the same pods changes nothing. As on Render-with-a-twist: cross-workspace names still _resolve_ (shared cluster DNS) but the connection is **denied** by the workspace policy — resolution is not access control; reachability is, and that boundary already holds.

### D3 — `fromService` resolves to the slug

`host` → `<slug>`, `hostport` → `<slug>:<port>` (`port` unchanged). **Amended by w6/m148 (2026-10-19, [ADR089](ADR089-render-container-compatibility.md) § Port slice decisions):** `port` and `hostport` take the target's current serving port (`App.ServicePort()`), never a parse-time 3000. A bex-api loop keeps them current when that port changes, and opens a normal deploy. This fixes gap 1 (the literal finally names a real Service) and lands parity in the same move. Requires create-path plumbing so sibling slugs are known at resolve time (slugs are minted at create). **Amended by w8-routine/306 (2026-11-13):** a Blueprint apply creates a referenced sibling before the service that references it (`referencedFirst`), so a forward reference resolves in the referrer's first write. Until then the referrer was written first and re-applied in a second pass, whose deploy canceled the new service's first one. Only a reference cycle still uses that pass. **Amended by w8-routine/303 (2026-11-13):** a `host` reference to a static site resolves to the site's public hostname, its `RENDER_EXTERNAL_HOSTNAME` (`<slug>.<BEX_BASE_DOMAIN>`), and is left out when the site has no platform host. A static site has no internal address, but Render's own `render-examples/movie-context-provider` template takes its widget site's `host` and builds the site's public URL from it, so refusing the file (w8-routine/081) blocked an official template. `port` and `hostport` to a static site, and all three properties to a worker or cron job, stay refused.

### D4 — Surface the internal address on all surfaces

**Field contract (decided from the [service-addresses.md](render-artifacts/service-addresses.md) capture, w9/m58 t001; amended by w9/m473):** Render's REST has no `internalAddress` key. A private service's address is its `serviceDetails.url`, and a web service's is derived from `slug` + port (the dashboard materializes the string in Connect → Internal). bex surfaces it explicitly as a **documented bex extension** — additive, so Render-compatible clients are unaffected — and a private service's `url` carries the internal address, never the cluster-internal `http://` URL bex used to leak there:

| Surface | Field | web_service | private_service | worker / cron / static | Capture basis |
| --- | --- | --- | --- | --- | --- |
| REST + MCP (`renderService`) | `serviceDetails.internalAddress` — **bex extension** (sibling of `url`/`sshAddress`) | `<slug>:<port>` | `<slug>:<port>` | absent | Render has no REST field (§3); scheme-less string matches Connect → Internal (`elasticsearch-2j3e:9200`) |
| REST + MCP | `serviceDetails.url` | public URL (unchanged) | `<slug>:<port>`, the same string as `internalAddress` (**amended by w9/m473, 2026-11-18**: m58 omitted it on the docs reading; Render's recorded responses carry it, §3) | absent (unchanged) | web: service-fields table; private: Render's recorded responses |
| GraphQL | `internalAddress: String` — bex extension | same value | same value | null | dashboard's data source |
| GraphQL | `url` | unchanged | null: the public URL only (w4/124); the dashboard's pserv display reads `internalAddress` | unchanged | — |
| Dashboard | web keeps its public-URL link; a **private service** shows **Service Address** (`internalAddress`, copyable, never an `<a>` — the old link was a dead cluster-internal href); the deploy-detail header shows the internal address |  |  |  | §2 + [deploy-detail-page.md](render-artifacts/deploy-detail-page.md) |

The value is `PlatformSubdomain(name) + ":" + port` for addressable types — the slug Service answers it when the slug differs from the CR name, the CR-named Service when they coincide (legacy/adopted), so the surfaced string is always resolvable (D2). The `sshAddress` precedent ([ADR035](ADR035-ssh.md)) covers the serviceDetails placement; `get_usage`/`suspend_keyvalue` cover the documented-extension pattern.

### D5 — Conscious divergences (kept)

| Divergence | Rationale |
| --- | --- |
| Default `PORT` is **10000**, as Render (w8-routine/168) | new services only: the CRD default always stored the port on existing Apps, so changing the constant rolls nothing; commands copied from Render's docs (`--port 10000`, `--bind 0.0.0.0:10000`) work |
| ~~One addressable port per service~~ **Superseded by w6/m148 (2026-10-19):** an image-port private service publishes every TCP port its image declares under both stable hostnames, and `internalAddress` names the primary ([ADR089](ADR089-render-container-compatibility.md) D3). Configured-port services and web services keep one addressable port | web services expose one public port, as on Render; a configured private service publishes `spec.port` only |
| ~~No region axis~~ **Struck by w4/m712 (2026-11-27):** the private network is per region, as on Render | Render: "Each region provides a separate private network … services in _different_ regions can't communicate directly over a private network" ([render.com/docs/regions](https://render.com/docs/regions)). bex is one cluster and places every resource in `BEX_REGION`, but a resource's pods carry the region it reads back (`app.bex.co/region`), and bex-api's private-network policies admit traffic only within one region ([ADR043](ADR043-tenant-namespace-isolation.md) § Private network per region). The line this replaces was never signed off and ADR018 recorded no divergence for it |
| A **free** web service accepts no private-network traffic (w8-routine/m130, supersedes w4/252's "reachable while awake") | Render: the Free plan does not support "Receiving private network traffic" ([render.com/docs/free](https://render.com/docs/free)). The slug Service and `internalAddress` stay (Render derives the address from the slug), but the platform policy `deny-send-only-private-ingress` ([ADR022](ADR022-tenant-isolation.md#free-plan-private-network-ingress-w8-routinem130); `deny-free-plan-private-ingress` until w6/m640 t006) drops tenant-to-pod traffic; Blueprint `fromService` `host`/`hostport` to a free target is refused at validate/apply and the Connect → Internal section says to upgrade |
| A **background worker**, a **cron job**'s runs and a **pre-deploy** command accept no private-network traffic (w6/m640) | Render: background workers, cron jobs and workflows "can _send_ private network requests, but they can't _receive_ them" ([render.com/docs/private-network](https://render.com/docs/private-network)). They have no slug Service and no `internalAddress`; the platform policy `deny-send-only-private-ingress` ([ADR022](ADR022-tenant-isolation.md#send-only-pods-w6m640)) also drops tenant traffic to their pods on every port, so a sibling cannot reach a worker by its pod IP or its `<slug>-discovery` name either. A scaled worker keeps that name and `RENDER_DISCOVERY_SERVICE` (w5/m148, D6): Render's private-network page names only web and private services as receivers, and whether Render sets the variable on a worker is open in ADR018. They still send: a worker or a cron run reaches its siblings' internal addresses and its datastores |
| Cross-workspace DNS **resolution** succeeds (connection denied) | shared cluster DNS; the enforced boundary is NetworkPolicy reachability, verified by `make verify-tenant-isolation` |

### D6 — The discovery hostname is a headless `<slug>-discovery` Service (w5/m148, 2026-10-20)

Render: "Each web service and private service has an associated discovery hostname that resolves to all of its active instance IPs", named `[INTERNAL_HOSTNAME]-discovery`, and "Each service exposes its discovery hostname to its own environment via the `RENDER_DISCOVERY_SERVICE` environment variable" ([render.com/docs/private-network](https://render.com/docs/private-network), read 2026-11-25; [service-addresses.md](render-artifacts/service-addresses.md) §5). ADR041's first draft listed it under Rejected options, "deferred until something needs instance-level dialing". [w5/m148](../.pm/w5/done/m148/README.md) shipped it in `3cc1d7bd70` as part of Render's default environment variables, under [ADR008 § Render parity first](ADR008-vision.md#render-parity-first):

- The operator keeps an App-owned headless Service (no ClusterIP, no ports) named `renderenv.DiscoveryServiceName`: `<slug>-discovery`, hashed to fit a DNS label when the slug is long. It selects the App's runtime pods across revisions, so its DNS name answers every running instance's IP (`reconcileDiscoveryService`, `lego/operator/internal/controller/platform_env.go`). A name another object owns is left alone, like the slug alias (D2).
- Every web service, private service and background worker gets it, and the same name in `RENDER_DISCOVERY_SERVICE` (`renderenv.HasDiscoveryService`). Cron jobs and static sites get neither. Production printed the variable on a web, a private and a worker service on 2026-11-17 ([default-env-live.md](render-artifacts/default-env-live.md)).
- The plain `<slug>` (D1) stays the load-balanced address. The discovery name is not an `internalAddress` and is on no surface: a service reads it from its own environment, or a Blueprint copies a sibling's with `fromService.envVarKey` (the [Environment & config](ADR018/environment-config.md#environment--config) row).
- A worker receives no private traffic (D5, w6/m640), so its name resolves and the connection is refused. Render's private-network page gives a discovery hostname to web and private services only; whether Render sets the variable on a worker is the open point in [ADR018](ADR018/services-lifecycle.md)'s private-network row.

## Consequences

- One more Service object per addressable App (slug-named), owned + garbage-collected via the App CR like every sibling resource.
- `status.URL` for private services should migrate to `http://<slug>:<port>` once D2 lands (the FQDN keeps working; the surfaced string becomes Render-shaped). Blueprint docs in [ADR006](ADR006-bex-api.md) §`fromService` need the stale bare-name claim corrected.
- The parity ledger ([ADR018](ADR018-render-parity.md)) gains address rows (internal address surface, Connect UX) once D4 ships.

## Rejected options

- **Rename the workload Service to the slug in place** — breaks every existing consumer of the CR-named Service and churns `status.URL` for all Apps at once; the dual-Service shape is strictly safer and the old name can be retired later if ever.
- **Bare user-name Service** (`web`) — collides across workspaces in the shared namespace; this is exactly why w4/m19 prefixed CR names. The slug solves the same problem with a Render-shaped answer.
- **Namespace-per-workspace DNS scoping** (so bare names resolve per-tenant) — re-litigates ADR022's Option A; rejected there for projector churn and blast radius, unchanged here.

Per-instance DNS records (Render's discovery hostname) used to be listed here as deferred. w5/m148 shipped them, and D6 records the decision.
