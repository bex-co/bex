# w37 · m980 — A service's deploy budget is spent only by callers who may deploy it, and answers Render's rate-limit headers

**Worker:** worker37 **Goal:** Render's ten-a-minute per-service budget for updates, deploys, suspend, resume and deploy hooks is spent only by requests that may act on that service, keyed by its canonical id, and every answer carries that bucket's `Ratelimit-*` headers. **Status:** blocked (t001, t002 and t004–t006 done in `987a877c32`; t003 waits for production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Charge a service's deploy bucket only after the caller may deploy it, keyed by its `srv-` id](done/t001.md) — **DONE** | 50m | — |
| t002 | [A settled deploy spend answers the bucket's `Ratelimit-*` headers, and a refusal its `Retry-After`](done/t002.md) — **DONE** | 30m | t001 |
| t003 | [Live check on dev-37](t003.md) | 30m | t002 |
| t004 | [Render parity](done/t004.md) — **DONE** | 20m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](t007.md) | 15m | t006 |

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
