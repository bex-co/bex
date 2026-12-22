# w1 · m150 — A service's inbound IP allowlist matches the load balancer's private address, not the client

**Worker:** worker1 **Goal:** an inbound IP allowlist on a web service or static site admits exactly the public clients whose address falls in a listed CIDR, and nobody else. The address Traefik matches is the client's, carried through the Hetzner load balancer by PROXY protocol and trusted only from that load balancer, the way `w2/done/m57` t010 already does for Postgres and Key Value. No header a client sends can influence the match. **Status:** done (2026-10-02). t002 was applied to production in `fce2159cd`. Every DoD bullet, the static site and the environment layer were re-probed live from outside the cluster and pass; see § Live verification.

## Triage (2026-09-15)

Triaged on `main` at `5523f684e`: the bug is still real and nothing has fixed it.

- `database_controller.go:515` emits `ipAllowList.sourceRange` with no `ipStrategy`.
- `infra/terraform/main.tf:208,226` keep `proxyprotocol = false` on `http` and `https`.
- `traefik.values.yaml` has no `proxyProtocol`.

## Decisions (2026-09-15)

Both questions were answered by the user ("act as you recommended"), so this milestone is unblocked and proceeds in task order.

1. **The production edge changes in two ships, and the Terraform apply is yours.** Traefik first (t001): `web`/`websecure` accept PROXY protocol only from `10.10.0.7/32`, rolled out and confirmed by a live probe before anything else moves. Only then the listener flip (t002). This worker has no Terraform credentials and no cluster access, so **t002 ends with a prepared and reviewed change plus the exact apply command and the probe that must pass first — not an applied one.** Flipping the listeners before Traefik expects PROXY headers is a full HTTP(S) outage, so the order is not negotiable.
2. **Allowlists behind Cloudflare: (c) with (a) documented.** An allowlist set on a Cloudflare-proxied host is refused, or warned about where refusing would break a config that already exists, and the documented rule is that an allowlist matches the real client only on DNS-only (grey-cloud) hosts. Trusting `CF-Connecting-IP` inside Cloudflare's published ranges (option b) is **not** taken now: it adds a second trusted-proxy list somebody has to keep current. It can be a follow-up milestone if it is ever wanted.

## Blast radius (t003, 2026-09-16)

Every consumer of the client address on `:80`/`:443`, and what changes when it becomes the real client.

| Consumer | Today | After PROXY protocol |
| --- | --- | --- |
| **App IP allow-list** — `cidrMiddlewareSpec` (`database_controller.go:521-526`) emits `ipAllowList.sourceRange` with **no `ipStrategy`**; wired for the service list and the environment list by `reconcileIPAllowListMiddleware` (`app_controller.go:2862-2884`) | Matches the TCP peer, i.e. the load balancer: a real client CIDR blocks everyone, and `10.10.0.7/32` admits the whole internet | Matches the real client on DNS-only hosts. **This is the fix.** |
| **Request logs** — Traefik `accessLog` JSON (`traefik.values.yaml:92-103`) → log-shipper (`log-shipper.yaml:545-691`) → `LogEntry.Message` → dashboard `map.ts` | `ClientHost` is `10.10.0.7` in all 50 sampled records; the shipper never extracts it as a label, the dashboard renders the line as opaque text | Shows the real client automatically. **No code change anywhere in the pipeline.** |
| **Rate limiting / auth admission** — `core.TrustedProxies.ClientIP` (`clientip.go:89-115`) used by `api/ratelimit.go:137`, `cliauth/ratelimit.go:73`, `api/authadmission.go:138,170,204` | Every anonymous caller collapses into one `ip:10.10.0.7` bucket, so per-IP limiting is effectively a no-op | Buckets by the address Traefik reports. On Cloudflare-fronted hosts (`api.bex.co`) that is the CF edge, so callers behind one PoP still share a bucket — improved, not solved, which is the accepted consequence of Decision 2 |
| **Web-shell audit** — `webshell/websocket.go:208-212,252` → `ssh_sessions.remote_address` | Records `10.10.0.7` for every session | Records the real browser IP (`ssh.bex.co` is DNS-only). **A fix.** |
| **Metrics** — Traefik Prometheus labels (`traefik.values.yaml:111-116`), the `bexWebsocketEgress` plugin | Service/router/app-id labels only; no client-IP label exists | Unchanged |
| **Activator, static server** | Never read the client address (`cmd/activator`, `internal/staticserver`: no `RemoteAddr`/`X-Forwarded-For`/`ClientIP` references) | Unchanged |
| **Datastore allow-lists** — enforced in the SNI proxies at L4 (`cmd/pg-sni-proxy/main.go:152,229,248`, `internal/sniproxy/allowlist.go:34-65`) with `BEX_PROXY_PROTOCOL_TRUSTED_CIDRS=10.10.0.7/32` | Already correct (`w2/done/m57` t010); these daemonsets bind hostPorts and bypass Traefik | Unchanged — out of scope |

**Nothing in the sweep breaks.** Every consumer either improves or is untouched; no component gates admission on "the connection came _from_ `10.10.0.7`", only on "do I trust `10.10.0.7`'s assertion", which is the correct shape.

**Filed, not fixed here:** `w1/107` — `agentattach.go:413` writes `RemoteAddress: r.RemoteAddr` directly instead of going through `TrustedProxies.ClientIP` like its sibling handler, so that audit field records Traefik's pod IP. It is wrong today for an unrelated reason and stays wrong after this milestone.

**The precedent for the parser**, if it is ever needed on this path: `lego/types/proxyproto` is the shared v1/v2 reader (`ReadProxySource` honors a header only from a trusted immediate peer and passes a headerless connection through unchanged), re-exported by `backend/internal/proxyproto` and `operator/internal/sniproxy`. t001 needs none of it — Traefik's entrypoints take a Helm value, not Go code.

## The gate on t001, and how it was cleared (2026-09-16)

The Hetzner load balancer health-checks the entrypoints with **plain TCP and no PROXY header** (`infra/terraform/main.tf`, `health_check { protocol = "tcp" }`), and `traefik.values.yaml` has no `proxyProtocol` key today. So enabling `proxyProtocol.trustedIPs: ["10.10.0.7/32"]` is only the safe first step **if that Traefik version accepts a headerless connection from a trusted peer**. If it instead requires the header, the health checks fail the moment Argo rolls Traefik and the edge goes down before the listener flip ever happens — the exact outage the two-step order exists to prevent.

**Answered locally, 2026-09-16 (user decision: verify first, then ship).** Run against **Traefik v3.7.5** — the exact build the pinned chart 41.0.0 ships — in a container configured with nothing but the entrypoint this milestone changes (`proxyProtocol.trustedIPs`, set to `0.0.0.0/0` so every peer counts as trusted, since the question is not _which_ peer is trusted but whether a trusted peer's headerless connection is served):

```text
A  plain HTTP, no PROXY header   → HTTP/1.1 503, served; access log client 192.168.215.1 (the real TCP peer)
B  PROXY v1 header, then HTTP    → HTTP/1.1 503, served; access log client 203.0.113.7 (the asserted address)
```

`503` is the configured no-backend service answering — what matters is that both connections were accepted and routed, and that B's client address came from the PROXY header.

- **`trustedIPs` is trust, not a requirement.** A trusted peer that sends no header is served exactly as before, so enabling the trust cannot break the load balancer's headerless TCP health checks.
- **The asserted address is honored**, which is the half the allow-list fix depends on.
- **The gate is therefore cleared** and t001 is safe to roll on its own, before any listener change — which is what makes the two-step order work.

The whole-cluster kind/CAPD harness was deliberately not used: the behavior in question belongs to Traefik's entrypoint, not to bex, and that harness has OOM-ed this machine in past sessions.

**t002 must never be committed by this worker (found 2026-09-16).** `.github/workflows/infra.yml` runs on `push: branches: [main]`, and its credentialed Terraform job applies with `terraform apply -auto-approve` gated on `if: github.event_name == 'push'`. So committing the listener change _is_ applying it, immediately, to the real Hetzner load balancer — before t001's Traefik trust has rolled. That is precisely the inverted order the two-step plan exists to prevent, and it would drop every tenant's HTTP(S) at the moment of the push.

t002 therefore ships as a **patch that is deliberately not committed**, handed over with its apply steps, to be run only after t001 has rolled and a live probe confirms the edge still serves. The earlier wording in § Decisions — "a prepared and reviewed change" — is corrected by this: prepared means _uncommitted_, because in this repo a commit to `infra/` is an apply.

**A constraint t002 must carry (found 2026-09-16).** `scripts/gitops-validate.sh:171-176` asserts that every Terraform edge listener sets `proxyprotocol = false`, with `postgres` and `valkey` as the only exceptions — it fails with `Terraform edge listener <name> must set proxyprotocol=<expected>`. Flipping the `http`/`https` listeners without updating that expectation in the same change fails the repo's own gate. So t002 ships three things together: the Terraform listener change, the validator's expected value for those two listeners, and the live probe that confirms the edge still serves.

## t002 handover (2026-09-16): the exact change, and when to apply it

The change is two lines of Terraform plus the validator expectation that guards them:

| File | Now | After |
| --- | --- | --- |
| `infra/terraform/main.tf`, `hcloud_load_balancer_service "http"` (:80 → NodePort 31218) | `proxyprotocol = false` | `proxyprotocol = true` |
| `infra/terraform/main.tf`, `hcloud_load_balancer_service "https"` (:443 → NodePort 31976) | `proxyprotocol = false` | `proxyprotocol = true` |
| `scripts/gitops-validate.sh:171-174` | `postgres \| valkey) expected_proxyprotocol=true` | add `http \| https` to that case |

**Order, and why it is not negotiable.** Both listeners health-check with plain TCP on their NodePorts and send no PROXY header. Traefik v3.7.5 serves a headerless connection from a trusted peer (verified, § The gate on t001), so t001 can roll on its own safely. The reverse is not true: flipping the listeners while Traefik does not yet expect PROXY makes every tenant request malformed. `scripts/gitops-validate.sh` already states this rule for the datastore front doors — "Enabling PROXY protocol before header-capable proxy pods are Ready breaks both datastore front doors."

**Apply procedure** (yours to run, after t001 has rolled and the edge is confirmed serving):

1. Confirm t001 is live: Traefik's pods carry `proxyProtocol.trustedIPs: ["10.10.0.7/32"]` on `web` and `websecure`, and a plain request to any tenant URL still returns normally.
2. Apply the patch in `scratchpad/m150-t002.patch` (or re-make the two edits above).
3. Push — in this repo that _is_ the apply: `infra.yml` runs on push to `main` and its credentialed job runs `terraform apply -auto-approve`.
4. Immediately probe from outside the cluster: a tenant URL returns `200`, and `GET /v1/logs?resource=<srv>&type=request` starts showing the caller's real address instead of `10.10.0.7`.
5. If the edge misbehaves, revert the two `proxyprotocol` lines and push again — the same automation applies the revert.

The patch is deliberately **not committed**: this worker cannot push it without applying it.

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | Traefik `web`/`websecure` accept PROXY protocol only from the load balancer (`10.10.0.7/32`), rolled out before the listener change — **DONE** | 45m | — |
| t002 | Enable PROXY protocol on the Terraform `http`/`https` listeners and prove the allowlist sees the client — **DONE** | 45m | t001 |
| t003 | Blast radius: every consumer of Traefik's client address on :80/:443 — **DONE** | 45m | t001 |
| t004 | Render parity — **DONE** | 20m | t002, t003 |
| t005 | Simplify — **DONE** | 15m | t004 |
| t006 | Test coverage — **DONE** | 40m | t004 |
| t007 | Closeout — **DONE** | 10m | t006 |

## Definition of done

Each bullet can be repeated on a throwaway free web service (`bex-co/bex` `examples/hello-go`, docker) that is live and returning `200`. Run it from a machine outside the cluster whose public IPv4 is `<me>` (`curl -4 -sS https://dashboard.bex.co/cdn-cgi/trace | grep ^ip=`). Set entries with `setServiceIpAllowList` (or Settings → **Networking**), then poll `curl -4 -sS -o /dev/null -w '%{http_code}' https://<svc>.onbex.co/` for about 30s. Only states observed at filing time are listed:

- **Your own address is admitted.** Entries `[<me>/32]` → `200`. At filing time the response was **`403 Forbidden`** from 23s after the save until the entry was changed.
- **The load balancer's address admits nobody outside.** Entries `[10.10.0.7/32]` → `403` from `<me>`. At filing time the response was **`200`**.
- **An empty list stays open.** Entries `[]` → `200`. That passed at filing time, and this milestone must keep it.
- **The request log records the client.** `GET /v1/logs?resource=<srv>&type=request&limit=50&direction=backward` returns records whose `ClientHost` is `<me>` for the probe requests. At filing time all 50 of 50 records read `ClientHost: 10.10.0.7`.

## Evidence (probes run 2026-09-14, production, workspace `bex` / `tea-d98210cbbpdc73dcrkvg`)

Fixture: free web service `qa-20260914-ip` (`srv-dajukjggsm7s73f64d60`). It was live and its URL returned `200` at 12:39:18Z. It was deleted inside the run: `DELETE /v1/services/…` returned `204`, then `GET` returned `404`, and the URL returned `404` at 12:47:00Z.

1. **Before any allowlist.** `GET /v1/logs?resource=srv-dajukjggsm7s73f64d60&type=request&limit=50&direction=backward` returned 50 Traefik access-log records with a single distinct `ClientHost`, `10.10.0.7` (sample `ClientAddr` `10.10.0.7:54626`). The records carry no request headers: the keys are `ClientAddr`, `ClientHost`, `ClientPort`, `Downstream*`, `Request*`, `Router*`, `Service*` and similar.
2. **Caller.** `curl -4 https://dashboard.bex.co/cdn-cgi/trace` gave `ip=162.224.81.143`. The fixture host resolves to A `49.12.20.236` only (no AAAA), and `curl` connected via `49.12.20.236`.
3. **Allowlist probes** (GraphQL `setServiceIpAllowList(id, entries)` from the signed-in dashboard page; `curl -4` from `162.224.81.143`):

   ```text
   12:43:28 entries=[{cidrBlock:"162.224.81.143/32"}] → 200, ipAllowListEntries echoes the entry
   12:43:51 curl → 403 body "Forbidden" (0.51s); still 403 at 12:44:08
   12:44:42 entries=[{cidrBlock:"10.10.0.7/32"}]      → 200
   12:45:03 curl → 200 (first sample after the save); still 200 at 12:45:14
   12:45:39 entries=[]                                → 200, ipAllowListEntries: []
   12:46:03 curl → 200
   ```

4. **Traefik's contract** (`doc.traefik.io/traefik/reference/routing-configuration/http/middlewares/ipallowlist/`, fetched 2026-09-14): with no `ipStrategy`, the middleware matches `sourceRange` against "the Remote address found in the request". `ipStrategy.depth` and `excludedIPs` read `X-Forwarded-For` instead. The default reject status is `403`.
5. **Render's contract** (`render.com/docs/inbound-ip-rules`, fetched 2026-09-14): "Disallowed IPs are automatically blocked with a `403 Forbidden` response." Rules are available for web services, static sites, environments and workspaces on Scale/Enterprise, and the default is `0.0.0.0/0`. The page does not say which address is evaluated.
6. **The dashboard's promise.** Settings → Networking card: "Restrict inbound HTTP traffic to these source CIDRs." (`dashboard/src/features/services/locales/en.ts:3945-3947`).

No screenshots were taken; the transcripts above are the evidence.

## Root cause

- **The middleware matches the TCP peer.** `cidrMiddlewareSpec` (`lego/operator/internal/controller/database_controller.go:510-516`) emits `{"ipAllowList": {"sourceRange": …}}` with no `ipStrategy`, so Traefik matches the request's remote address (Evidence 4).
- **That peer is the load balancer.**

  - The Hetzner `http` and `https` listeners set `proxyprotocol = false` (`infra/terraform/main.tf:201-235`).
  - The Traefik Service's `externalTrafficPolicy: Local` (`deploy/gitops/overlays/prod/values/traefik.values.yaml:66`) preserves only the load balancer→node source.
  - The `web` and `websecure` ports (`:43-48`) configure no `proxyProtocol`.
  - `scripts/gitops-validate.sh:168-173` pins `proxyprotocol=false` on every edge listener except `postgres` and `valkey`.

  Traefik therefore sees every Internet client as `10.10.0.7` (Evidence 1). A real client CIDR never matches, and an entry covering `10.10.0.7` matches everyone (Evidence 3).

- **Why it shipped green.**
  - `w2/done/m57/done/t010.md` recorded this mechanism: "Hetzner TCP load balancers do not preserve an application-visible client address unless PROXY protocol is enabled". It fixed it for the two datastore listeners and put "enabling PROXY protocol on SSH or HTTP listeners" out of scope.
  - `w7/done/m32`'s DoD was "Verified live against the mock cluster from two source IPs". The kind/CAPD mock has no Hetzner load balancer in the path.
- **`ipStrategy` is not the fix.** The load balancer is layer 4 and adds no `X-Forwarded-For`. Trusting a forwarded header here would let any client name its own address.

## Blast radius

- **Allowlist producers.**
  - `cidrMiddlewareSpec` has one caller (`app_controller.go:2816`), inside `reconcileIPAllowListMiddleware`. That function emits both layers: the service's `-ip-allow` and the environment's `-env-ip-allow` (`w4/m28`).
  - It has two callers: `reconcileIngressWithMiddlewares` (`:2354`, services with a host, including the activator-fronted path) and the static-site path (`:3166`).
  - `sourceRange` is produced only at `database_controller.go:515`.
  - No platform middleware under `deploy/` or `infra/` uses `ipAllowList` (0 hits), so no platform allowlist changes meaning.
- **The fix is global, not allowlisted.** PROXY protocol on :80/:443 changes the client address for **every** HTTP host, not only allowlisted ones:
  - the access-log `ClientHost` (request logs);
  - the `X-Forwarded-For` Traefik appends for every backend: tenant apps, the activator, static-server, bex-api;
  - bex-api's IP-keyed rate limiters (`BEX_TRUSTED_PROXY_CIDRS=10.244.0.0/16`, `lego/operator/config/api/deployment.yaml:594`; `lego/backend/internal/core/clientip.go:90-117`).
- **Outage risk.** A load balancer that sends PROXY headers to an entrypoint that does not expect them breaks all production HTTP(S). t001 must be live before t002 applies, the same compatibility-first order `w2/m57` t010 used. Hetzner's TCP health checks on `31218` and `31976` must stay green.

## Adjacent classes

- **Denied** stays `403` (Traefik's default, matching Render's documented response).
- **Empty list** stays open. An explicitly empty environment rule keeps projecting `DenyAllCIDR` `255.255.255.255/32` (`lego/backend/internal/core/cidr.go:188-193`) and keeps denying everyone.
- **Spoofing.** A client-sent `X-Forwarded-For` or PROXY header from any peer other than `10.10.0.7/32` must never influence the match.
- **Postgres and Key Value** are already correct via `w2/m57` t010 and stay unchanged.
- **SSH** keeps its own PROXY chain (`w4/m82`, `w6/m132`) and stays unchanged; its listener remains `proxyprotocol = false`.
- **Cloudflare-fronted hosts** (`api.bex.co`, `dashboard.bex.co`, and any tenant custom domain proxied by Cloudflare): after the fix, Traefik's peer is a Cloudflare edge address, not the end user. t003 decides whether that is accepted or needs `forwardedHeaders.trustedIPs` for Cloudflare's ranges, and records the decision.

## Unverified (reasoned, not probed this run)

- **One vantage point.** Only one outside address (`162.224.81.143`) was probed. That every external client appears as `10.10.0.7` rests on 50 of 50 log records; whether the load balancer ever uses another private address was not checked.
- **Wider private entries.** A tenant entry such as `10.0.0.0/8` admitting the whole Internet is inferred from the `10.10.0.7/32` probe, not probed.
- **Other surfaces.** Static sites, environment-layer rules and custom domains were not probed. They share the middleware and Ingress (code-read only).
- **bex-api's rate-limit keys.** Whether bex-api's rate limiters today key every anonymous client as `10.10.0.7` (through Traefik's `X-Forwarded-For`) was not probed. If true, that is a separate finding; t003 checks it.
- **Traefik without a header.** Traefik's handling of a trusted peer that sends **no** PROXY header was not checked against the pinned image, and the compatibility-first order depends on it (t001).
- **Render.** Which address Render evaluates is not documented.

## Dedupe

- `w7/done/m32` shipped the feature and `w9-routine/done/m56` the structured entries. Both were verified without a Hetzner load balancer in the path. The allowlist never worked on production, so this is filed as a new defect, not a regression.
- `w2/done/m57` t010 fixed the datastore listeners and explicitly excluded HTTP. `w6/done/m132` covers the SSH PROXY-protocol mismatch, a different listener.
- No open item mentions PROXY protocol, the client address, `externalTrafficPolicy` or `10.10.0.7`. The only grep hit outside `done/` is the closed `w4/m82` line in `.pm/w4/README.md`.
- `.pm/DO_NOT_DO.md`: no conflict. Line 19 forbids a static source-IP firewall on `:22`/`:6443`; tenant HTTP allowlists are unrelated.
- Not fixed on `main` as of `f0dcab94a`: `git log -S"ipStrategy"` and `-S"forwardedHeaders"` show no fix, and `main.tf` still sets `proxyprotocol = false` on `http` and `https`.

## Source + Goal linkage

- **Source:** live `/qa-find-bugs` hunt of `https://dashboard.bex.co`, 2026-09-14 pass 11: web service Settings → Networking inbound IP allowlist (`docs/ADR018-render-parity.md` row 125, `w7/done/m32`, `w9-routine/done/m56`).
- **Goal linkage:** pillar 1, Render-compatible hosting (`docs/ADR018-render-parity.md` row 125 marks it ✅ on every surface), and network access control that does what it says.
- **Expected outcome:** the Networking card's "Restrict inbound HTTP traffic to these source CIDRs" becomes true. Listing your office IP admits your office and nobody else, and request logs show real client addresses.
- **Why now:** the feature fails silently in both directions:

  - A tenant who restricts a staging service to their own IP locks themselves out with a bare `403` and no hint why.
  - A tenant who lists a private range, or the one entry that "works", believes the service is restricted while it is open to the Internet.

  Fixing it changes the edge for all HTTP traffic, so it needs a planned, ordered rollout rather than an incidental change.

- **Render parity:** included. No REST, GraphQL, MCP or dashboard shape changes, but the user-visible behavior of a ✅ Render-parity row changes. t004 records the address semantics and the Cloudflare caveat on row 125.

## Independent corroboration — `w4/m117` merged in (2026-09-21)

`w4/m117` was filed from the `/qa-find-bugs-cli` loop, sweep 3, 2026-09-17, against a different fixture and a different surface, and reached the same wall. Its own README instructed "merge with any dashboard-loop filing of the same enforcement gap instead of fixing twice", so it is closed into this milestone rather than worked twice; nothing in it needs code this one is not already going to write. Its evidence, which this milestone did not have:

- **The CLI write path is not at fault.** `bex services update <srv> --ip-allow-list cidr=…/32,description=qa-cli-probe --confirm` exits 0 and the entry round-trips on read-back. The gap is enforcement only — the same producer/consumer split t001 names.
- **The denial is Traefik's, not the app's.** The body is a bare 9-byte `Forbidden` with no server headers — `ipAllowList`'s own refusal shape. The same service served its marker on `200` before the allow-list existed.
- **IPv6 is denied identically, and that is new.** Pass 11's repro was IPv4 only. Sweep 3 listed the caller's exact v6 `/128` (egress confirmed via `ifconfig.me`, stable across the sweep) alongside the v4 `/32`; after 2+ minutes both `curl -4` and `curl -6` answered `403`. This **rules v6 handling out as a separate cause** — one address family cannot explain a symmetric denial — and confirms the single mechanism this milestone already named: the match runs against the load balancer's private address, so every listed client CIDR of either family is wrong by construction. t006's regression should cover both families; the PROXY-protocol fix covers both with no extra work.
- **Datastore allow-lists were re-confirmed working in the same sweep** (a Postgres was probed through its own allow-list), which is the control that isolates this to the `:80`/`:443` listeners — exactly the split `w2/done/m57` t010 left behind.

Fixture: `srv-dalpa0b00vpc73coftmg` (`qa-20260917-a735c9-web3`, free Docker web service, deleted after the sweep), workspace `bex-canary`, `bex v0.2.1`.

One scope note carried over: services have no `--clear-ip-allow-list` flag, which matches render.com and is not a defect — the live re-verify in t007 must plan around it (clear through the dashboard or GraphQL).

## Environment-layer live re-probe (2026-09-26, `/qa-find-bugs` pass 205)

The environment allow-list (`spec.environmentIPAllowList` → the `<app>-env-ip-allow` middleware, `app_controller.go:2945`) fails the same way as the service layer. That confirms this milestone's blast-radius row on the second layer, which neither earlier hunt probed. Production, workspace `bex`, deployed `726042a28`. The fixture was a free Docker web service `srv-das30uhsmc7s73cq5ltg` in environment `env-das30ugd0qnc73d7a1t0` of project `prj-das30uhsmc7s73cq5lsg`; all three were deleted afterwards and all return `404`. Each allow-list was set with `PATCH /v1/environments/{id} {"ipAllowList":[…]}` (`200`, echoed back). Then `curl -s -o /dev/null -w '%{http_code}' https://qa-20260926-acl-web.onbex.co/` ran six times over ~60s:

| Environment `ipAllowList` | Expected | Actual |
| --- | --- | --- |
| seeded default (`0.0.0.0/0`, `::/0`) | `200` | `200`. The app sees `X-Forwarded-For: 10.10.0.7`, `X-Real-Ip: 10.10.0.7` |
| `10.0.0.0/8` only | `403` (the caller is a public IPv4) | **`200` ×6**: the whole internet is admitted |
| `203.0.113.0/24` only (TEST-NET control) | `403` | `403` ×6 within ~20s, so enforcement is live and propagation is not the cause |
| the caller's own public `/32` | `200` | **`403` ×6**: the owner is locked out |

State of the rollout as seen from outside: t001's `proxyProtocol.trustedIPs: [10.10.0.7/32]` is on `main` (`deploy/gitops/overlays/prod/values/traefik.values.yaml:53-55,66-68`), and `infra/terraform/main.tf:208,226` still have `proxyprotocol = false`. That matches the upstream seeing `10.10.0.7`: t002's listener flip is the remaining step, and the environment layer needs no code beyond it. t007's live re-verify should repeat the four rows above on an environment as well as on a service.

## t001 confirmed live, and t002 applied (2026-10-01, user-authorized)

**User decision 2026-10-01:** "continue to prod" — apply t002 now.

**t001 is live**, proved from outside the cluster against the edge `49.12.20.236:80` with an unrouted Host:

```text
plain request                         → HTTP/1.1 404 (routed)
PROXY TCP4 203.0.113.9 … + request    → HTTP/1.1 404 (routed — header parsed, not a 400)
```

A Traefik that did not expect PROXY protocol answers the second with `400 Bad Request`. It routed it, so `web` trusts PROXY headers from `10.10.0.7`.

**That also exposed a live spoofing hole in the half-rolled state.** The load balancer is a byte-transparent TCP proxy, so a header the _client_ writes arrives from the trusted peer `10.10.0.7` and is believed: until t002, any Internet client could assert any source address, i.e. pass a tenant IP allow-list by prefixing one line. t002 closes it — once the load balancer sends its own header, a client-supplied `PROXY` line is the first line of the HTTP stream and is rejected. t006's regression should pin this (a client-sent PROXY line after the flip → `400`).

**Pre-flip baseline:** `https://hello-go.onbex.co/` → `200` (caller `162.224.81.143`).

## Live verification (2026-10-02, production, workspace `tea-d98210cbbpdc73dcrkvg`)

t002 was applied in `fce2159cd`. infra.yml run 36969990700 succeeded on every step, including apply and "verify canonical edge target shape". All probes ran from `162.224.81.143`, outside the cluster, using `curl -4 -o /dev/null -w '%{http_code}'`. Each allow-list was set through REST and echoed back with `200`. Each row is six samples, 5s apart, starting 20s after the save. Every fixture was a native Go or static runtime, not `runtime: docker`, which currently fails admission in this workspace for an unrelated reason.

**Service layer, every DoD bullet.** Fixture: the free Go web service `qa-20261002-m150` (`srv-davkq5htf7js73907lt0`), `PATCH /v1/services/{id} {"serviceDetails":{"ipAllowList":[…]}}`:

```text
06:20:07Z create 201 srv-davkq5htf7js73907lt0 https://qa-20261002-m150.onbex.co caller 162.224.81.143
06:22:46Z live 200
06:23:40Z own /32: PATCH 200 ["162.224.81.143/32"] -> 200 200 200 200 200 200
06:24:34Z lb 10.10.0.7/32: PATCH 200 ["10.10.0.7/32"] -> 403 403 403 403 403 403
06:25:29Z 10.0.0.0/8: PATCH 200 ["10.0.0.0/8"] -> 403 403 403 403 403 403
06:26:23Z TEST-NET 203.0.113.0/24: PATCH 200 ["203.0.113.0/24"] -> 403 403 403 403 403 403
06:26:23Z spoof PROXY 203.0.113.9 under TEST-NET-only list: HTTP/1.1 400 Bad Request
06:27:18Z empty: PATCH 200 [] -> 200 200 200 200 200 200
06:27:42Z logs 200 ClientHost counts: {"162.224.81.143":14,"178.104.181.30":1,"130.12.182.254":3}
06:27:46Z delete 204 then GET 404
```

All four DoD bullets pass. The own `/32` is admitted. `10.10.0.7/32` and `10.0.0.0/8` now admit nobody from outside, where both used to admit everyone. The empty list stays open. The request log's `ClientHost` is the real caller: 0 of 18 records read `10.10.0.7`, against 50 of 50 at filing time. The other two addresses are unrelated Internet scanners. The PROXY line the client wrote itself is now rejected with `400`. Before t002 it was routed (§ t001 confirmed live), which closes the spoofing hole that state left open.

**Static site and environment layer.** Fixtures: the static site `qa-20261002-m150-static` (`srv-davkui9tf7js73907lvg`, `examples/static-site`), set with `PATCH /v1/services/{id}`. Project `prj-davkuihtf7js73907m10`, environment `env-davkuihtf7js73907m1g`, and in it the free Go web service `qa-20261002-m150-envweb` (`srv-davkuj1tf7js73907m2g`), set with `PATCH /v1/environments/{id} {"ipAllowList":[…]}`. The service itself has no allow-list:

```text
06:29:27Z caller 162.224.81.143
06:29:30Z [static] create 201 srv-davkui9tf7js73907lvg https://qa-20261002-m150-static.onbex.co
06:29:30Z [env] project 201 prj-davkuihtf7js73907m10 env env-davkuihtf7js73907m1g
06:29:32Z [env] web create 201 srv-davkuj1tf7js73907m2g https://qa-20261002-m150-envweb.onbex.co environmentId env-davkuihtf7js73907m1g
          [static] live 200
06:30:04Z [static] own /32: PATCH 200 ["162.224.81.143/32"] -> 200 200 200 200 200 200
06:30:58Z [static] TEST-NET 203.0.113.0/24: PATCH 200 ["203.0.113.0/24"] -> 403 403 403 403 403 403
06:31:52Z [static] 10.10.0.7/32: PATCH 200 ["10.10.0.7/32"] -> 403 403 403 403 403 403
06:32:46Z [static] empty: PATCH 200 [] -> 200 200 200 200 200 200
06:33:39Z [env] live 200
06:33:41Z [env] seeded default: ["0.0.0.0/0","::/0"] -> 200 200 200 200 200 200
06:34:36Z [env] 10.0.0.0/8: PATCH 200 ["10.0.0.0/8"] -> 403 403 403 403 403 403
06:35:31Z [env] TEST-NET 203.0.113.0/24: PATCH 200 ["203.0.113.0/24"] -> 403 403 403 403 403 403
06:36:26Z [env] own /32: PATCH 200 ["162.224.81.143/32"] -> 200 200 200 200 200 200
06:37:21Z [env] 10.10.0.7/32: PATCH 200 ["10.10.0.7/32"] -> 403 403 403 403 403 403
06:38:18Z delete service srv-davkuj1tf7js73907m2g 204 then GET 404
06:38:25Z delete environment env-davkuihtf7js73907m1g 204 then GET 404
06:38:28Z delete service srv-davkui9tf7js73907lvg 204 then GET 404
06:38:32Z delete project prj-davkuihtf7js73907m10 204 then GET 404
```

The 2026-09-26 environment-layer table, re-run:

| Environment `ipAllowList` | Expected | 2026-09-26 | 2026-10-02 |
| --- | --- | --- | --- |
| seeded default (`0.0.0.0/0`, `::/0`) | `200` | `200` | `200` ×6 |
| `10.0.0.0/8` only | `403` | **`200` ×6** | `403` ×6 |
| `203.0.113.0/24` only | `403` | `403` ×6 | `403` ×6 |
| the caller's own `/32` | `200` | **`403` ×6** | `200` ×6 |

The static site behaves exactly like the web service. Every fixture was deleted and returns `404`. The QA session was revoked (`qa-login.sh --logout`) and its state file deleted.

**Edge shape.** `infra/terraform/main.tf` keeps `ssh` at `proxyprotocol = false`, and `http`, `https`, `postgres` and `valkey` at `true`. The run's "verify canonical edge target shape" step passed, and every probe above was served through the flipped listeners. `scripts/edge-proxyprotocol-validate.sh` (t005) now pins both the listener table and Traefik's `trustedIPs: [10.10.0.7/32]` on `web` and `websecure`.

**Not probed:** IPv6. This machine has no v6 egress, and `<slug>.onbex.co` has no AAAA record (§ Evidence 2). The fix does not depend on the address family.
