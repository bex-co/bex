# Capture — Render's service address surfaces (w9-routine/m57 t001)

**Captured:** 2026-07-26 · **Method:** docs-fallback (render.com/docs/private-network, /docs/private-services, api-docs.render.com/reference/service-fields) — no live Render account was available; anything below not confirmable from public docs is marked open. The design source for ADR041 D4 / w9-routine/m58's field-shape decision.

**Superseded in part (2026-11-18, w9-routine/m473):** §3's REST shape for a private service was a docs reading. Render's own recorded responses show `serviceDetails.url` present on a private service, as its `<slug>:<port>`. See §3.

## 1. Internal address format

> "The private service above has the internal address `elasticsearch-2j3e:9200`." — private-network doc

- Shape: **`<hostname>:<port>`** — bare hostname, no DNS suffix, no namespace segment.
- The hostname is the **slug** (both doc examples — `elasticsearch-2j3e`, `elastic-qeqj` — carry the global-collision suffix; see [duplicate-service-names.md](duplicate-service-names.md)).
- Protocol prefix is caller-supplied: "You might need to specify a service's expected protocol in its internal address string when you connect" — e.g. `http://elastic-qeqj:10000`.
- The `:10000` example is Render's default injected `PORT` for web services (bex default: 3000 — conscious divergence, ADR041 D5).

## 2. Where the dashboard shows it

- Every service's **Connect** menu → **Internal** tab shows the internal address (web + private services, Postgres, Key Value).
- A **private service** additionally displays it as its **Service Address**.
- The **deploy-detail header** shows an internal address ([deploy-detail-page.md](deploy-detail-page.md) recorded this and bex's deliberate scope-out).

## 3. REST shape

| Field | web_service | private_service | background_worker | Evidence |
| --- | --- | --- | --- | --- |
| `serviceDetails.url` | ✅ present (public URL) | ✅ **present: `<slug>:<port>`**, no scheme (e.g. `private-service-tf:10000`) | ❌ absent | web/worker: service-fields table; private: Render's recorded responses (below) |
| `slug` | ✅ | ✅ | ✅ | "Field is present" for slug on all five types |
| `internalAddress` or a similar key | ✖ none | ✖ none (the address is `url`) | ✖ none | service-fields table, recordings |

**Private service `url`, from Render's recorded responses (2026-11-18, w9-routine/m473).** Render's official Terraform provider (`render-oss/terraform-provider-render`, tip `06af456`) replays go-vcr recordings of Render's API in its acceptance tests. All 7 private-service recordings (`internal/provider/privateservice/resource/testdata/*_cassette.yaml`, recorded 2025-05-14 against `api.testing.render.com`) answer `serviceDetails.url` = `<slug>:10000`, with the host equal to the response's `slug` (`private-service-tf:10000`, `env-var-test:10000`, `autoscaling-test:10000`, `some-name:10000`). That holds for image, Docker and Git-built private services, and on the create response itself. The provider stores it as the resource's `url` attribute (`internal/provider/privateservice/models.go`). Render's pinned `privateServiceDetails` has listed `url` as required since 2026-07-20. The docs reading above (the service-fields table had no `url` for a private service) was wrong.

**Implications for bex:**

- bex putting `http://<crName>.<ns>.svc:<port>` into a **pserv's** `serviceDetails.url` was a value divergence. w9-routine/m58 omitted the field on the docs reading. Since w9-routine/m473, REST and MCP send the internal address there: `url` equals `internalAddress`. GraphQL `url` stays the public URL only (null for a private service).
- A web service's internal address has no REST field on Render. Consumers derive `<slug>:<port>` from the `slug` field (present on every type) and their known port. bex returns `slug` on the service object (w4/m19) and adds `internalAddress` as an extension on web and private services. The dashboard-side Connect surface is where Render materializes the string.
- Render's create response for an `nginx` image with no port already answers `<slug>:10000` with `openPorts` `[{"port":10000,"protocol":"TCP"}]`, Render's default `PORT`, before it has run anything; `nginx` listens on 80. Since w9-routine/104 (2026-11-18) bex answers the same before the operator reads an image-port service's image: its own port if it names one, else `<slug>:10000` ([ADR089](../ADR089-render-container-compatibility.md) § Port slice decisions, item 6). Discovery then publishes the image's own ports.

## 4. Scope + addressability

> "Other Render services are on the same private network if they're deployed in the same region _and_ they belong to the same workspace."

- Addressable types: web services, private services, Render Postgres, Key Value. Background workers/cron jobs can dial out but have no internal address ("do not receive an `onrender.com` subdomain"; no address field on any surface).
- bex analog: workspace scope enforced by NetworkPolicy reachability, no region axis (ADR041 D5).

## 5. Multi-instance discovery (new finding, beyond ADR041's first draft)

> "each has a **discovery hostname** that resolves to _all_ of its active instance IPs. By convention, this hostname has the format `[INTERNAL_HOSTNAME]-discovery` (e.g., `myapp-ne5j-discovery`)" "Each service exposes its discovery hostname to its own environment via the `RENDER_DISCOVERY_SERVICE` environment variable."

- The plain internal hostname is the load-balanced address; `<hostname>-discovery` is the all-instances DNS name.
- bex: a **headless Service** named `<slug>-discovery` (per-pod A records) and the same name in `RENDER_DISCOVERY_SERVICE`, for every web service, private service and background worker, shipped by w5/m148 (2026-10-20, `3cc1d7bd70`) and read live on production on 2026-11-17 ([default-env-live.md](default-env-live.md)). ADR041's first draft deferred it under its rejected options; it is now [ADR041 D6](../ADR041-service-addresses.md#d6--the-discovery-hostname-is-a-headless-slug-discovery-service-w5m148-2026-10-20).

## 6. Open questions (need a live account; docs don't answer)

- Whether the Connect → Internal tab prints the protocol prefix or the bare `host:port` string (both appear in docs prose).
- ~~Whether `serviceDetails` for a pserv carries a port field the dashboard uses~~: it carries `url` = `<slug>:<port>` and `openPorts` (§3, recorded responses).
