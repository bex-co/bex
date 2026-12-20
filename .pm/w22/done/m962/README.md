# w22 · m962 — The 21 asked-for-values templates that opt out of previews and 9 older ones deploy on bex with placeholder values, and `openclaw-render` and `pgadmin` are rerun

**Worker:** worker22 **Goal:** 30 more of Render's templates that ask for values have been deployed on bex unchanged, answering only the values Render's Deploy form asks for, and the two ledger rows that still show a fixed bex failure show the rerun. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A committed placeholder values file and checks for each of the 32 templates — **DONE** | 1h | — |
| [t002](done/t002.md) | Run the 32 on production in `bex-canary` and triage each outcome — **DONE** | 3h | t001 |
| [t003](done/t003.md) | Record the results, the two reruns and `deploy-zulip` — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 20m | t003, t004 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

## Definition of done

1. On the production pin named in the results, each of the 32 templates has exactly one outcome: live; failed on bex, matched to or filed as its own item; failed on Render too, with the evidence; or refused the placeholder, quoting the process's own line.
2. At least one template went from plan to live with nothing but its values file.
3. The `openclaw-render` and `pgadmin` rows under § Results for the 20 asked-for-values templates show the rerun's outcome beside the 2026-11-29 one.
4. `scripts/ops/render-examples-live-values/` holds one file per template, with a line for every service-level `sync: false` key the template declared when it ran, and no real credential.
5. `deploy-zulip` and `deploy-openclaw` in [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) take their run's disposition.
6. A final listing of `bex-canary` shows nothing the runs created, and the run's API key is revoked.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (third run), item 2, filed by `/pm them to w22` at `origin/main` `a2b515b56a`.
  - Of the 173 deployable templates on 2026-12-10, 66 ask for values and have no row (w22/m961's Source + Goal linkage). w6/m654 ran 20 of 63 on purpose (its Definition of done, item 1) and excluded every file that declares previews.
  - **The 21 that opt out of previews** (`previews.generation: off`, created 2026-04 to 2026-11): `9router-render-template`, `GitNexus-Render`, `anything-llm-render-template`, `arlo-render-template`, `beszel`, `firecrawl`, `graphiti-render`, `karakeep-render-template`, `litellm-render-template`, `morphic`, `nocodb`, `odysseus-render`, `opencode-on-render`, `openmuse`, `otari-render-template`, `ravendr`, `render-workflows-llamaindex`, `render-workflows-mastra`, `sim-on-render`, `slink`, `typebot`.
  - **The 9 older ones** (created before 2025-12): `zulip` (the template of `deploy-zulip`), `saleor`, `strapiconf2022-workshop-strapi`, `openvscode-with-oauth`, `postgres-s3-backups`, `haproxy-example`, `twingate`, `chatgpt-retrieval-plugin`, `webhook-github-action`. `oauth2-proxy-blog` and `twingate-example` fail validation on Render too (w6/m654) and are left out.
  - **The two reruns:** `openclaw-render` and `pgadmin` still read "failed, bex" for [w6/186](../../../w6/done/186.md) and [w6/193](../../../w6/done/193.md), both done, with no rerun since.
  - Together: 61 services, 11 databases (two free: `render-workflows-llamaindex`, `strapiconf2022-workshop-strapi`), 22 disks, plans up to `pro`, and 108 keys to answer. Five ask for `RENDER_API_KEY`: `opencode-on-render`, `ravendr`, `render-workflows-llamaindex`, `render-workflows-mastra`, `webhook-github-action`.
  - `python3 scripts/pm-search.py` found no item that runs these templates.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). These are the third-party apps a Render user is most likely to deploy from a button, and the value path (`requiredManualEnvVars` → `manualEnvVars`) is bex's answer to Render's Deploy form.
- **Expected outcome:** the asked-for-values templates with a run on record go from 20 of 64 valid to 50, and the ledger no longer shows a bex failure that was fixed.
- **Why now:** w22/m964's weekly run deploys changed asked-for-values templates from the files this milestone commits, and w22/m963 reuses their form. The two stale rows mislead every parity read of the value path.
- **Render parity task omitted:** as w22/m961: ledgers, committed placeholder files and the live script's check table; no REST, GraphQL, MCP or UI change. Each bex failure is its own item.
