# w7 · m1091 — Kratos's sign-in, sign-up, recovery and verification answer "Too many attempts" after a burst from one client, as Render's do

**Worker:** worker7 **Goal:** a client that submits sign-in, sign-up, account recovery or verification on `auth.bex.co` too often gets `429` from Traefik's own RateLimit middleware, and the dashboard shows Render's "Too many attempts. Please try again in a few minutes."; every other client, and an ordinary sign-in, is unaffected. **Status:** blocked (t001–t004 and t006–t008 done; t005's production walk waits for a production pin carrying `bfafda5663d9`, then t009 closes it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's throttling message and choose a budget per flow](done/t001.md) — **DONE** | 30m | — |
| t002 | [A Traefik RateLimit middleware in front of Kratos's four self-service submit paths, keyed by the real client](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [Burst proof on the mock cluster's Traefik](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [The auth pages show Render's "Too many attempts" message on a 429](done/t004.md) — **DONE** | 1h | t001 |
| t005 | [Production walk](t005.md) | 30m | t003, t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 30m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](t009.md) | 10m | t007, t008 |

Total: **9 tasks, ~5h30m**.

## Definition of done

1. On production, repeated sign-in, sign-up, recovery or verification submits from one client past t001's budget answer `429` with `Retry-After`, from Traefik, before Kratos sees them; recovery and verification send no mail for a refused submit.
2. A second client signs in normally during that burst, and an ordinary sign-in, sign-up and recovery stay under every budget.
3. The limit is keyed by the real client (`True-Client-IP`, which the entrypoint's `bex-client-ip-headers` middleware sets), so a forged `X-Forwarded-For` or `True-Client-IP` neither escapes it nor locks out someone else.
4. The login, register, forgot-password and verification pages show "Too many attempts. Please try again in a few minutes." on a 429, in every dashboard language.
5. No bex-side limiter, lockout or counter is added: Traefik's stock middleware is the whole mechanism (`.pm/DO_NOT_DO.md` `#AUTH-UPSTREAM`).

## State (2026-12-13)

Every task but the production walk is done, in `bfafda5663d9`. The chart `deploy/gitops/charts/kratos-submit-limits` puts Traefik's stock RateLimit in front of the four submits, keyed by `True-Client-IP`, on both entrypoints. The dashboard shows Render's words on all four forms in eight languages. On the mock cluster's Traefik, the budgets held per client, forged headers changed nothing, and refused recovery and verification submits sent no mail ([t003](done/t003.md)). Open: [t005](t005.md) repeats that burst against `auth.bex.co` once production's pin carries `bfafda5663d9`, then t009 closes the milestone.

- **Deviation:** the routes are POST-only exact paths, not the path prefixes t002 proposed, so page loads and flow reads are never counted ([t002](done/t002.md)).
- **Premise correction:** production runs 2 Traefik replicas, not 1. Each keeps its own buckets, as does each entrypoint, and every reload empties them. ADR012 §8h gives the ceiling one address reaches. Shared buckets were follow-up w7/106, dropped 2026-12-13 because Traefik's Redis backend fails every submit while Redis is down (ADR012 §8h).
- **Follow-ups:** w7/106 (dropped, above). The per-account lockout Kratos cannot give goes with [w7/104](../../done/104.md).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w7`, 2026-12-12 (account sign-in and security), item 1, kept by the owner call of 2026-12-13 that declined items 2–4 (`.pm/DO_NOT_DO.md` `#AUTH-DECLINED`), filed by `/pmx`.
- **Gap:** self-hosted Kratos v26.2.0 has no time-based rate limiting: its only cap is `code.config.max_submissions` (default 5) within one flow. Its public ingress (`deploy/gitops/base/values/kratos.values.yaml`, `ingress.public`, host `auth.bex.co`) carries no middleware. Every other credential entry point is already limited: the CLI device endpoints (`lego/backend/internal/cliauth/service.go`, `rateLimited`) and API keys and tokens (`lego/backend/internal/api/authadmission.go`).
- **Render** (its dashboard bundle, entry `index-C1TLYQNg.js`, read 2026-12-12): sign-in and resend-verification show "Too many attempts. Please try again in a few minutes." t001 records this in `docs/render-artifacts/`. Render's sign-up also runs an invisible hCaptcha, which is out of scope here (it needs a site key).
- **Upstream only:** `#AUTH-UPSTREAM` counts Traefik's stock RateLimit middleware as configuration. Traefik is v3.7.17 with one replica (`deploy/gitops/base/values/traefik.values.yaml`), so its in-memory buckets are the whole edge's.
- **Goal linkage:** ADR008 § Render parity first, and the security of every account: today a password can be guessed without limit, and recovery and verification can mail any address on demand, which harms the sending domain's reputation.
- **Expected outcome:** guessing a password or bombing an inbox through `auth.bex.co` stops at the budget, and the member sees Render's words.
- **Why now:** it is the one remaining unthrottled credential surface, and the fix is configuration plus one dashboard message.
- **Risk:** members behind one NAT share a budget; t001 sets budgets well above one person's use.
- **Render parity included:** the auth pages change.
