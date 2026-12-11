# w37 · m980 — A service's deploy budget is spent only by callers who may deploy it, and answers Render's rate-limit headers

**Worker:** worker37 **Goal:** Render's ten-a-minute per-service budget for updates, deploys, suspend, resume and deploy hooks is spent only by requests that may act on that service, keyed by its canonical id, and every answer carries that bucket's `Ratelimit-*` headers. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Charge a service's deploy bucket only after the caller may deploy it, keyed by its `srv-` id](done/t001.md) — **DONE** | 50m | — |
| t002 | [A settled deploy spend answers the bucket's `Ratelimit-*` headers, and a refusal its `Retry-After`](done/t002.md) — **DONE** | 30m | t001 |
| t003 | [Live check on dev-37](done/t003.md) — **DONE** | 30m | t002 |
| t004 | [Render parity](done/t004.md) — **DONE** | 20m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 15m | t006 |

## Definition of done

1. On `dev-37`, ten refused calls (403 or 404) from another workspace, or from a read-only key, to `POST /v1/services/{id}/deploys` on a service leave its owner's next deploy admitted.
2. The owner's eleventh deploy, update, suspend or resume of that service within a minute answers 429 with `Retry-After`, through REST and through MCP, whether the service is named by its `srv-` id, its name, or either padded with whitespace.
3. Each admitted call's `Ratelimit-Limit`, `Ratelimit-Remaining` and `Ratelimit-Reset` are the service bucket's, not a raw spelling's.
4. `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (round 2: the deploy lifecycle), 2026-12-10, item 4, verified against `origin/main@06b29c92cb` the same day. Absorbs what remains of w34-routine/506 (after its 2026-12-08 scope note) and w34-routine/520, each carrying a 2026-12-10 scope note.
- **Verified in code:** REST spends the deploy row's bucket keyed by the raw `serviceId` path parameter in the request limiter, before any handler authorizes (`lego/backend/internal/api/render_ratelimit.go:189-231`). On MCP, `mcpRenderRateLimits` (`:276`) is registered after the workspace middleware (`api/server.go:2738-2741`); go-sdk wraps each later registration outside the earlier ones, so it runs first. Deploy hooks share the bucket (`deploys/deployhook.go:432`). `core.SettleDeployRowSpend` (`core/ratelimit.go:536`) refuses through `SetRateLimitRefusal(nil, …)` and discards the settled bucket's states, so MCP refusals carry no `Retry-After` and REST answers carry the raw spelling's `Ratelimit-Remaining`.
- **Render:** [api-docs.render.com/reference/rate-limiting](https://api-docs.render.com/reference/rate-limiting) (read 2026-12-10): `PATCH` a service, deploy, resume, suspend and Deploy Hooks share "10 / minute / service", and "every request to the Render REST API returns a set of rate limiting response headers" (`Ratelimit-Limit`, `Ratelimit-Remaining`, `Ratelimit-Reset`); too many requests answer 429. The page does not say whether a refused request counts, so keeping other tenants' refused calls out of a service's budget is a recommendation under [ADR022](../../../../docs/ADR022-tenant-isolation.md) (tenant isolation). MCP's `Retry-After` is bex's existing contract (ADR018's Rate limits row), not Render's.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006 § Rate limits](../../../../docs/ADR006-bex-api.md#rate-limits); ADR022.
- **Expected outcome:** Nobody outside a workspace can stop its services from deploying by spending their budget. A client reads the same remaining budget whichever spelling it used.
- **Why now:** Any signed-in caller can block another tenant's deploys, suspends and deploy hooks for a minute at a time with ten refused calls. w22/042 and w8-routine/410 just settled the per-service row, so its spend point is the open part.
- **Render parity:** Included: REST and MCP rate-limited operations and deploy hooks.

## Outcome

- **2026-12-11, `987a877c32`:** A service's deploy row is spent only once the verb has authorized the caller, keyed by the service's `srv-` id (`core.SettleDeployRowSpend`), on REST, MCP and, as before, deploy hooks. Until then the request holds one token of its caller's own general bucket, which the settle gives back. Another workspace's calls, a read-only key's, a viewer's and an unknown id's are refused on that token, open no bucket and leave the owner's ten whole. Every spelling a surface resolves (id, name, MCP suspend and resume's padded ids) shares the bucket, and each settled call answers that bucket's `RateLimit-*` headers, with `Retry-After` and REST's `{"id":"rate_limited",…}` 429 or MCP's `rate_limited` tool error on refusal. Definition of done items 1–3 hold in `lego/backend/internal/api/render_ratelimit_test.go` against the composed server; item 4 holds: `go test ./...` passes in `lego/backend`.
- **Reading of item 2's padded spellings:** REST paths and MCP `trigger_deploy` take the id as given, as Render's API does, so a padded id there is a 404 that spends nothing rather than the service's eleventh call; MCP `suspend_service` and `resume_service`, which trim, spend the service's bucket.
- **Left:** t003's live check (definition of done items 1–3 on a real bex-api). `dev-37` cannot exist: `scripts/dev-env.sh` takes 1 to 10, and this host has no kind, kubectl or helm. It runs on production as the QA user once its pin carries `987a877c32` (t003), then t007 closes out, closing w34-routine/506 and 520.

## Unblock (2026-12-11, verified finding)

- **Affected:** t003, t007. **Source:** verified evidence, `/loopx w37` worker.
- **Finding:** the gate cleared by itself. The newest pin on `origin/main`, `e1dcd4c3be0e` (`609df743a8`), carries `987a877c32` (`git merge-base --is-ancestor 987a877c32 e1dcd4c3be0e` succeeds), and both of production's `bex-api` pods run that pin's image digest (`bex-operator@sha256:e5ded6e4c62f…`).
- **Next:** t003's live check on production as the QA user in `bex-canary`, then t007 closes out and closes w34-routine/506 and 520. Nothing is needed from the user.

## Production check (2026-12-11, t003, pin `e1dcd4c3be0e`)

Both `bex-api` replicas ran `bex-operator@sha256:e5ded6e4c62f…`, the pin's image. Walked 22:06–22:11 UTC as the QA user (`scripts/qa-login.sh`) in `bex-canary`, with three keys `scripts/qa-mcp.py mint-key` minted for the run and revoked after it: an all-permissions `bex-canary` key (the owner), a read-only `bex-canary` key (`services` and `deploys` at `read`) and an all-permissions `tian-personal` key (another workspace). The run's service, created over REST and deleted after it (disposable), was `qa-20261211-m980-web` (`srv-dce77tn82oss738l9m00`, Starter, image `busybox:1.37` serving `m980` with `httpd` on `$PORT`). Its create deploy was live at 22:07:12, and nothing had spent its deploy row before the run. One driver sent every call below back to back over REST and `POST /mcp` (a sessionless `tools/call`), reading each answer's `RateLimit-*` and `Retry-After` headers.

**DoD 1: refused calls leave the owner's budget whole.**

| Calls (22:08:17–22:08:25) | Answer | Headers |
| --- | --- | --- |
| 10 × `POST /v1/services/{id}/deploys`, `tian-personal` key | 403 `{"id":"forbidden","message":"forbidden"}` | `RateLimit-Limit: 500`, `-Remaining: 499` (the caller's general bucket) |
| 10 × the same, read-only key | 403 `forbidden`, "this API key is not granted the permission this request needs: Trigger and cancel deploys" | `500` / `499` |
| Owner, REST deploy on `%20srv-…%20` | 404 `not_found` | `500` / `499` |
| Owner, MCP `trigger_deploy` on `" srv-… "` | `isError: true`, `NOT_FOUND: not found` | `500` / `499` |
| Owner, REST deploy by id (22:08:25.9) | 201, `dep-dce78memd7js73f93320` | `RateLimit-Limit: 10`, `-Remaining: 9`, `-Reset: 6` |

**DoD 2 and 3: the owner's calls share the service's ten, whatever the spelling and surface.** Each line is one call, in order, the first being DoD 1's last:

| # | Call (22:08:25.9–22:08:29.7) | Answer | Remaining / Reset |
| --- | --- | --- | --- |
| 1 | REST `POST /v1/services/{id}/deploys` | 201 | 9 / 6 |
| 2 | REST `PATCH /v1/services/{id}` (`name`, unchanged) | 200 | 8 / 12 |
| 3 | REST `PATCH /v1/services/{name}` (the same) | 200 | 7 / 18 |
| 4 | MCP `trigger_deploy` by name | "The deploy request was accepted, but the deploy has not been created yet." | 6 / 23 |
| 5 | REST `POST /v1/services/{id}/suspend` | 202 | 5 / 29 |
| 6 | MCP `suspend_service`, `" srv-… "` | "already suspended, so nothing was changed" | 4 / 34 |
| 7 | REST `POST /v1/services/{name}/suspend` | 200 | 3 / 40 |
| 8 | MCP `resume_service`, `"srv-… "` | accepted, `service_resumed` deploy | 2 / 46 |
| 9 | REST `POST /v1/services/{name}/resume` | 202 | 1 / 51 |
| 10 | MCP `resume_service` by id | accepted | 0 / 57 |
| 11 | REST `PATCH /v1/services/{name}` (22:08:30.0) | 429 `{"id":"rate_limited","message":"rate limit exceeded; retry in 2 seconds"}`, `Retry-After: 2` | 0 / 56 |

Every admitted call read `RateLimit-Limit: 10`. The bucket refills one token every 6 s, and the ten calls took 3.8 s, so the eleventh's `Retry-After` was 2, not 6. Each surface then refused in turn, every answer reading `RateLimit-Limit: 10` and `-Remaining: 0`: a REST deploy by id was a 429 `rate_limited` with `Retry-After: 2`; MCP `trigger_deploy` by id and `suspend_service` on `" qa-20261211-m980-web "` each gave a `rate_limited: rate limit exceeded; retry in 1 second` tool error (`isError: true`) with `Retry-After: 1`; and a REST suspend by name was a 429 with `Retry-After: 1`.

**Deploys opened:** besides the create deploy, the service's history held only call 1's deploy and call 4's, both canceled by 22:08:31 behind the suspend and the resume, and call 8's `service_resumed` deploy, live at 22:08:41. The refused calls opened none, and the service ended `not_suspended`.

**Definition of done item 4:** `go test ./...` passes in `lego/backend` on `main` at `9fe7351ee7`.

**Cleanup:** the service was deleted (`DELETE` 204, by-id `GET` 404). By 22:11:13 the cluster held no App, Deployment, Pod or Service of it (its pod sat out the 30 s grace period: `httpd` as PID 1 ignores SIGTERM). The three keys were revoked and the QA session logged out. The session jar and the kubeconfig were deleted.
