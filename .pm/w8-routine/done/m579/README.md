# w8-routine · m579 — Share bex-api rate-limit buckets and log-subscription caps across replicas

**Worker:** worker8 **Goal:** every Render-compatible REST operation, Render MCP tool, deploy hook, general/sandbox API bucket, and log-subscription cap (`BEX_MAX_SSE_CONNS`, per-subject, per-workspace) is enforced across all `bex-api` replicas through one shared control-plane Postgres store, so a caller's effective budget matches Render's documented numbers and `RateLimit-Remaining` decreases consistently whichever replica answers. **Status:** done (2026-12-04: every task done; t008's live read at pin `5eeb1d06dec8` read `RateLimit-Remaining` 399 then 398 on pairs split across both `bex-api` replicas, with no 429)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Control-plane Postgres schema and atomic store operations for shared token buckets and log-subscription leases — **DONE** | 45m | — |
| [t002](done/t002.md) | Shared rate-limit backend in `core`, `api`, `sandbox`, `deploys` and `cmd/api` with fail-open fallback — **DONE** | 50m | t001 |
| [t003](done/t003.md) | Shared log-subscription caps across replicas with lease heartbeats in `internal/logs` — **DONE** | 40m | t001 |
| [t004](done/t004.md) | Docs: update ADR006, ADR018, ADR104 and rate-limit references — **DONE** | 25m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 25m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005, t006 |
| [t008](done/t008.md) | Live check on production in `bex-canary` — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 4h35m**.

## Definition of done

1. **Shared token buckets across replicas.** With two `bex-api` limiter instances sharing the same control-plane Postgres store, 400 Render `GET` requests across both within a minute succeed with consistent, monotonically decreasing `RateLimit-Remaining` (399, 398, …), and the 401st is refused with HTTP 429, `Retry-After`, and `RateLimit-Remaining: 0` whichever instance handles it. The same holds for every Render row (including per-service deploy/hook and hourly service-create rows), the general limiter, and the sandbox rate classes.
2. **All-or-nothing multi-bucket charges and clean refunds.** When a request checks more than one bucket (caller/row + workspace) and a later bucket refuses, no earlier bucket loses a token. When an MCP tool or GraphQL sandbox field takes its own row/class, its general token is refunded cleanly in the shared store.
3. **Shared log-subscription caps across replicas.** With two `logs.Service` instances sharing the same Postgres store, global (`BEX_MAX_SSE_CONNS`), per-subject (`BEX_MAX_SSE_CONNS_PER_SUBJECT`), and per-workspace (`BEX_MAX_SSE_CONNS_PER_WORKSPACE`) limits are enforced across both instances. Closing a stream releases its lease immediately; a crashed replica's lease expires automatically after its TTL while active streams renew on a heartbeat.
4. **Fail-open fallback and internal exemptions.** When Postgres is unavailable or unconfigured (unit tests, DB-free local mode, or transient DB error), both the rate limiter and the subscription limiter fall back to their in-process implementations without returning 500s, and the choice is documented in ADR006. Internal callers (`:8091`, `/healthz`, `/readyz`, in-process reconcilers) stay unthrottled, and `BEX_RATE_LIMIT=0` still disables rate limiting.
5. **Docs and parity.** ADR006 § Rate limits / Request caps, ADR018's Rate limits row, ADR104 D7 (where sandbox buckets share the backend), and `docs/render-artifacts/rate-limit-headers.md` drop the single-replica caveat, record the outage behavior, and cite only actual user decisions as user decisions.
6. **Live check on production.** In `bex-canary` once production's pin carries the fix, two `GET /v1/services?ownerId=<bex-canary>&limit=1` requests within 150 ms read `RateLimit-Limit: 400` and `RateLimit-Remaining: 399` then `398`, whichever replica each reaches, without provoking a 429.

## Source + Goal linkage

- **Source:** inbox note [w8-routine/417](../../done/417.md), filed 2026-11-23 as a follow-up from [w8-routine/410](../../done/410.md) and promoted by `/loopx w8-routine` the same day.
- **Triage evidence (2026-11-23, `1b540b4d96`):**
  - **The premise holds.** Production runs `bex-api` with 2 replicas (`lego/operator/config/prod/kustomization.yaml:185`), its Ingress (`lego/operator/config/api/ingress.yaml`) and Service (`service.yaml`) do not pin callers to one replica, every rate limiter (`lego/backend/internal/core/ratelimit.go:56`, `internal/api/ratelimit.go`, `internal/api/render_ratelimit.go`, `internal/sandbox/ratelimit.go`) keeps per-key buckets in process memory, and `logs.Service.acquireSlot` (`lego/backend/internal/logs/rest.go:450`) tracks `MaxSSEConns`, `MaxSSEConnsPerSubject`, and `MaxSSEConnsPerWorkspace` in process memory.
  - **Store choice:** there is no platform Valkey/Redis in `deploy/gitops/base/` (only tenant-managed KeyValue instances; the SSH gateway's `NonceGuard` uses control-plane Postgres `shell_ticket_nonces` at `lego/backend/internal/store/sshsessions.go:96`). Control-plane Postgres (`store.PGStore`) is the shared store `bex-api` already depends on in production (`deploy/gitops/base/bex-postgres.yaml`).
  - **Why not consistent-hash routing or dividing by replicas:** consistent hashing at Traefik cannot key by resolved API-key creator (`core.RateLimitUser`, shared across a user's keys), by `{serviceId}` (deploy row + hooks), or by workspace, nor can it enforce global/workspace log-subscription caps across replicas. Dividing each budget by replica count changes `RateLimit-Limit` (e.g. 200 instead of 400) and still leaves `RateLimit-Remaining` jumping between replicas.
  - **Sibling note:** `.pm/w22/021.md` tracks the same replica split for sandbox rate limits (`internal/sandbox/ratelimit.go`); sharing the token-bucket backend at `core` covers sandbox classes alongside the REST/Render rows (this milestone does not mutate `w22/021.md`).
  - **Sizing:** the fix spans a Postgres migration and atomic store methods, the shared limiter backend across `core`/`api`/`sandbox`/`deploys`/`cmd/api`, lease-backed log-subscription caps with heartbeats in `internal/logs`, ADR updates, Render parity review, multi-instance real-Postgres tests, and a live `bex-canary` check (~4h35m across 9 tasks).
- **Goal linkage:** ADR008 § Render parity first ([ADR006](../../../../docs/ADR006-bex-api.md) § Rate limits, [ADR018](../../../../docs/ADR018-render-parity.md) Rate limits row). Render's rate limits apply per user (and per service for deploys), not per backend replica.
- **Expected outcome:** a script or client pacing itself from `RateLimit-Remaining` sees consistent counts across consecutive requests, and a caller's effective rate budget and concurrent log-tail caps match the documented limits regardless of replica count.
- **Why now:** w8-routine/410 (`696783e94e`) just adopted Render's per-endpoint REST/MCP rate limits on production, and its live read showed consecutive GETs reading 399 twice across the two replicas; ADR018 records no user sign-off for a per-replica divergence, so under AGENTS.md it is open parity work.
- **Render parity included:** yes (`t005`) — the rate-limit headers, refusal bodies, and log-subscription caps are tenant-facing across REST, GraphQL, MCP, deploy hooks, and SSE/WS log tails.

## Render parity check (t005, 2026-11-23)

- **REST (Render contract):** GET/HEAD (400/m), writes (30/m), log reads (30/m), service create (20/h), custom domain (50/h), jobs (100/m), and per-service deploy (10/m) all share Postgres buckets under `render:<row>:*` + `render:workspace:*` and emit `RateLimit-Limit`, `RateLimit-Remaining`, `RateLimit-Reset`, and 429 + `Retry-After` + `RateLimit-Remaining: 0` (`{"id":"rate_limited","message":"…"}`).
- **MCP:** Render MCP tools (`mcpRenderRateLimits`) refund their general token in Postgres and spend their mapped REST row (`rate_limited` tool error on refusal); sandbox MCP tools (`sandbox.addTool`) refund their general token and spend their sandbox class in Postgres.
- **GraphQL:** queries/mutations keep `BEX_RATE_LIMIT` in Postgres (`general:caller:*` + `general:workspace:*`), batch admission charges `len(bodies)-1` extra tokens atomically across replicas, and sandbox-only GraphQL documents refund their general token in Postgres.
- **Deploy hooks & dashboard sessions:** deploy hooks share `deployhook:token:<sha256>` and `render:deploy:<srv-id>` with REST/MCP deploys across replicas; dashboard Kratos sessions (`MethodSession`) on REST keep `BEX_RATE_LIMIT`.
- **Log subscriptions:** SSE, WebSocket, NDJSON, and project tails all enter `logs.Service.acquireSlot`, sharing global/subject/workspace TTL leases in `log_subscription_slots` (60 s TTL, 20 s heartbeat) and answering `429 too many active log subscriptions` past any cap.
- **Internal callers & off switch:** `:8091`, `/healthz`, `/readyz`, and in-process reconcilers stay unthrottled; `BEX_RATE_LIMIT=0` disables general, Render, and sandbox limiters. No silent Render drift uncovered.

## Unblock record (2026-12-04, `/loopx w8-routine`)

- **Affected:** w8-routine/m579 t008, t009.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `02f7425490` (pin `5eeb1d06dec8`), and `git merge-base --is-ancestor 6e3a65cdbf 5eeb1d06dec8` and `git merge-base --is-ancestor d97f31e39f 5eeb1d06dec8` both succeed, so production's pin carries t001–t007.
- **Remaining gates:** none. Next: t008's paired 399→398 read in `bex-canary` as the QA user's device-login bearer, then t009's closeout.

## DoD → test map (t007, 2026-11-23)

| DoD | Tests |
| --- | --- |
| 1. Shared token buckets across replicas | `store.TestPGRateLimitBucketsTakeRefillRefundAndPrune`, `api.TestSharedRenderGetBudgetAcrossTwoReplicasPG`, `api.TestSharedDeployRowAndServiceCreateAcrossTwoReplicasPG`, `api.TestSharedSandboxRateClassesAcrossTwoReplicasPG` |
| 2. All-or-nothing multi-bucket charges and clean refunds | `store.TestPGRateLimitMultiBucketAllOrNothingAndConcurrentNoDeadlock`, `api.TestSharedMultiBucketRefusalMCPAndGraphQLBatchPG`, `core.TestReserveEachTakesFromAllOrNone`, `core.TestRateLimitScopeRefundsOnceAndNeverPastTheBurst` |
| 3. Shared log-subscription caps with lease heartbeats and expiry | `store.TestPGLogSubscriptionSlotsCapsRenewalReleaseAndExpiry`, `logs.TestSharedLogSubscriptionCapsAcrossTwoReplicasPG`, `logs.TestSharedLogSubscriptionLeaseRenewalAndExpiryPG` |
| 4. Fail-open fallback and internal exemptions | `core.TestTakeRateLimitBucketsFallsBackToLocalOnStoreError`, `api.TestRateLimiterFailsOpenToLocalOnStoreError`, `logs.TestSharedLogSubscriptionFailsOpenToLocalOnStoreError`, `api.TestRenderRateLimitsAreOffWithTheGeneralLimiter` |
| 5. Docs and parity | `docs/ADR006-bex-api.md`, `docs/ADR018-render-parity.md`, `docs/ADR104-sandbox-render-parity.md`, `docs/render-artifacts/rate-limit-headers.md` (`docs-links-validate.sh` + Prettier green) |
| 6. Live check on production (`bex-canary`) | t008 production read, 2026-12-04 (below) |

Mutation spot-check verified: disconnecting `KeyedRateLimiter.SetSharedStore` failed `api.TestSharedRenderGetBudgetAcrossTwoReplicasPG` at request 2 (`Remaining="399", want 398`), and disabling `logs.Service.SubscriptionStore` failed `logs.TestSharedLogSubscriptionCapsAcrossTwoReplicasPG` on the 3rd cross-replica subscription (`<nil>, want errSubscriptionLimit`). Migration `0336_shared_rate_limits.{down,up}.sql` applied, rolled back, and re-applied cleanly against real Postgres.

## Production read (t008, 2026-12-04)

Production pin `5eeb1d06dec8` (pinned by `02f7425490`, deployed by `deploy.yml` run 47295840636) carries `d97f31e39f` and `6e3a65cdbf`. Both `bex-api` pods ran the pinned operator image (`sha256:9caa106a…`) on two different nodes, 88 minutes old, and no roll happened during the read. The QA user signed in with an isolated `bex` v0.9.0 device login, so the Render rows applied (a Kratos session keeps the general budget). Every request was `GET /v1/services?ownerId=tea-daif693dqjvc73e7as3g&limit=1` in `bex-canary`, 10:12–10:22 UTC: 62 requests in all, with pairs 3–4 s apart. No 429.

- **Method.** Each pair opened two TLS connections first, then sent request A and, 30 ms later, request B, without waiting for A's answer. A sequential pair cannot test this: one round trip from the client is about 250 ms, longer than the 150 ms in which the 400-a-minute row refills one token.
- **Pairs split across replicas (the DoD read).** For six pairs, each replica's `bex_api_http_requests_total{route="GET /v1/services"}` counter was read on `:8091/metrics` before and after the pair. Five pairs put one request on each replica, and every one of the five read `RateLimit-Limit: 400` with Remaining `399` then `398`. The sixth pair landed both requests on one replica and read `398` and `399`, two different values in swapped order. Before w8-routine/m579, a pair split across the replicas read `399` twice (w8-routine/410's production read).
- **Unattributed pairs.** 17 more pairs read two different values (399 then 398, or in swapped order) in 15 of 17. The other two read `399` twice. In both, one request was 340–420 ms slower than its partner: Traefik's access log put the extra time behind Traefik for one (414 ms against its partner's 76 ms) and between the edge and Traefik for the other (112 ms in Traefik, 651 ms at the client). Two 4-request bursts read `399 398 397 396` in some order. A third burst, after 45 s idle, read `399 399 398 398`: each of its requests took about 560 ms at the client and at most 118 ms in Traefik. With the store answering (next point), two equal values mean the second take came at least 150 ms after the first, once the row had refilled a token.
- **No fallback.** Neither pod logged `shared rate-limit store … failed` while the read ran. The warning prints at most every 30 s, so any fallback during the read would have logged at least one line. The only such line, at 10:10:52, came before the first request and reads `context canceled`: a client gave up on a request.
- **Control.** GraphQL `{ __typename }` read `RateLimit-Limit: 500` and Remaining `499` three times.
- **Cleanup.** The isolated CLI was logged out (`Successfully logged out of Bex.`), its config deleted, and both Kratos jars logged out and deleted. The production kubeconfig used for the pod counters and logs was deleted. Nothing secret is recorded here.
