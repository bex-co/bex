# w6 · m720 — Render's webhook templates call the API of the platform they run on: every service gets `RENDER_API_URL`

**Worker:** worker6 **Goal:** every service's environment carries `RENDER_API_URL`, set to bex-api's public origin plus `/v1` (`https://api.bex.co/v1` on production), unless the service sets that key itself. Render's `webhook-receiver`, `webhook-github-action` and `webhook-discord-bot` templates read `process.env.RENDER_API_URL || "https://api.render.com/v1"`, so with this variable they call bex's API with the bex key they are given. **Status:** done (2026-11-29)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record the user's decision and the templates' contract in ADR018](done/t001.md) — **DONE** | 30m | — |
| t002 | [Put `RENDER_API_URL` in every service's environment, with the service's own value winning](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [Production check: `webhook-receiver` logs a bex deploy it was sent](done/t003.md) — **DONE** | 1h | t002, w6/m654/t002 |
| t004 | [Render parity](done/t004.md) — **DONE** | 20m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 45m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 10m | t005, t006 |

## Definition of done

1. On a production pin, a new service and an existing service each read `RENDER_API_URL=https://api.bex.co/v1` wherever bex gives Render's default variables: the build, the runtime, pre-deploy, cron runs and Shell. A service that sets `RENDER_API_URL` itself reads its own value.
2. `render-examples/webhook-receiver`, deployed unchanged with a bex API key and a bex webhook's secret, logs `deploy started for service <name> with commit "<message>"` for a deploy of another service in its workspace.
3. ADR018 [`environment-config.md`](../../../../docs/ADR018/environment-config.md), in the "Default environment variables" row, records `RENDER_API_URL` as an extra variable, with the user's sign-off of 2026-11-26 and the reason. The probe list of [default-env-live.md](../../../../docs/render-artifacts/default-env-live.md) includes it.
4. The new operator setting is in `lego/operator/AGENTS.md`'s inventory and set in the production gitops values. When the setting is unset, as on a dev-N stack that does not set it, no variable is added.

## Source + Goal linkage

- **Source:** item 3 of `/pm-brainstorm one aspect of render parity for w6` (the sixth run on 2026-11-26), re-verified against `origin/main` `68561888fd` before filing.
  - `render-examples/webhook-receiver`'s `app.ts:13` reads `process.env.RENDER_API_URL || "https://api.render.com/v1"`, verifies deliveries with the `standardwebhooks` package, then fetches `${renderAPIURL}/events/{id}` and the service's deploy.
  - The two sibling templates, which are gallery templates 109–111, read the same variable.
  - All three `render.yaml` files ask for `RENDER_WEBHOOK_SECRET` and `RENDER_API_KEY` (`sync: false`) but not for `RENDER_API_URL`.
  - bex signs deliveries with Standard Webhooks (`lego/backend/internal/webhooks/signing.go`). It serves `GET /v1/events/{eventId}` and the deploy and service reads the templates call.
  - Only the base URL is missing. Given a bex key, the templates call api.render.com and get `401`.
- **User decision (2026-11-26):** inject `RENDER_API_URL`. The user chose this while the brainstorm's items were verified for filing, over recording a divergence that leaves users to set the variable themselves. Render does not document this variable: on Render it is unset, and the templates fall back to Render's own API. Setting it on bex keeps the templates' behavior, which is to call the platform they run on. Every other default variable bex sets today (`lego/types/renderenv/renderenv.go`) is one that Render documents, so ADR018 must record this one with the sign-off (t001).
- **Relation to w6/m654:** m654's assumption that a `RENDER_API_KEY` template "may call `api.render.com` by name … files nothing on that alone" holds for the Render SDK, whose `get-base-url.ts` hardcodes `https://api.render.com` with no variable. This milestone covers the templates that read `RENDER_API_URL`. t003 reuses m654 t002's way of passing values.
- **Goal linkage:** ADR008 § Render parity first. The ledger rows are ADR018 [`environment-config.md`](../../../../docs/ADR018/environment-config.md), "Default environment variables", and [`platform-events-integrations.md`](../../../../docs/ADR018/platform-events-integrations.md), "Outbound event webhooks".
- **Expected outcome:** three of Render's webhook templates work on bex unchanged, end to end, from a bex webhook to a bex API read.
- **Why now:**
  - bex's webhooks already match Render's on the API side, so the base URL is the last gap.
  - m654 will deploy templates that ask for `RENDER_API_KEY` (19 files), and these three would only record a `401`.
- **Render parity task included:** a new default variable is visible to tenants. t004 checks that REST, GraphQL, MCP and the dashboard treat it exactly as they treat the other default variables.

## Unblock record (2026-11-29)

- **Affected:** `w6/m720`, `w6/m720/t003`.
- **Source:** verified evidence (`git merge-base --is-ancestor 833f27c228 2b53f15d5bfa` exited 0; production pin commit `48571bdd9c`, `chore(deploy): pin platform images to 2b53f15d5bfa [skip ci]`).
- **Outcome:** production pin gate cleared. Remaining work: run `t003` live checks in `bex-canary`, update `default-env-live.md` and `render-examples-live.md`, clean up all resources to `404`, then close out (`t007`).
