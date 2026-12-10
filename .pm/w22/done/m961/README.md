# w22 · m961 — Render's 16 no-value templates that bex has never deployed go live unchanged, and the ledgers say which guides ran

**Worker:** worker22 **Goal:** every `render-examples` template that asks for no value and that bex accepts has been deployed on bex unchanged, and the ledgers count the corpus the way bex now reads it. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Re-derive the deployable set, correct the ledger's counts, and write checks for the 16 — **DONE** | 45m | — |
| [t002](done/t002.md) | Run the 16 on production in `bex-canary` and triage each failure — **DONE** | 1h45m | t001 |
| [t003](done/t003.md) | Record the results, `registreasy` and the 24 deploy-guide rows that still say "not run on bex" — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 20m | t003, t004 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

## Definition of done

1. On the production pin named in the results, each of the 16 templates has exactly one outcome: live with every check passing; failed on bex, matched to or filed as its own item; or failed on Render too, with the evidence.
2. [render-examples-live.md](../../../../docs/render-artifacts/render-examples-live.md) § How the templates were chosen, and the recount under § Templates that ask for values, give the corpus as read at the run (on 2026-12-10: 187 files, 8 with `type: workflow`, 6 with previews enabled, 173 deployable). They say that a file declaring `previews.generation: off` is deployable, citing [w8-routine/203](../../../w8-routine/done/203.md).
3. `registreasy` has a row and its pass in run `47914568270` (2026-12-07) is recorded.
4. No row in [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) says "not run on bex" for a guide whose template the live ledger ran. `deploy-forem` and `deploy-node-hapi-app` take their run's disposition.
5. After the runs, a listing of `bex-canary` shows no Blueprint, service, database, disk or project the runs created, and the run's API key is revoked.
6. `bash scripts/render-examples-live.test.sh` passes with the new check lines.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (third run), item 1, filed by `/pm them to w22` at `origin/main` `a2b515b56a`.
  - `bash scripts/render-examples-corpus.sh <dir>` fetched 187 `render.yaml` files on 2026-12-10. Read with the rule bex applies (only `type: workflow` and enabled previews are excluded): 8 declare a workflow, 6 enable previews (`logfire-demo`, `preview-environment`, `read-it-for-me-t`, `render-factory-example-target`, `voice-agent-workflow`, `voice-agent-workflow-typescript`), and 173 are deployable. 90 of the 173 have a row in the live ledger (70 that ask for no value, 20 that do); 83 have none (17 and 66).
  - 36 files declare `previews.generation: off` (15 ask for no value, 21 do). The ledger's 2026-11-26 rule excluded any file that declares previews ("excluding the 49 files that declare `type: workflow` or previews leaves 136"), so none of them was run. bex accepts these files since `687a7a45ca` ([w8-routine/203](../../../w8-routine/done/203.md), 2026-10-28), and the weekly runner's `_previews_enabled_in_obj` already reads them correctly.
  - The 17 that ask for no value: `blinko`, `dify-render-template`, `evolution-api`, `flowise-render-template`, `flowise-render-template-postgres`, `fusion`, `imessage-codex-agent-render-template`, `infisical`, `langflow`, `nofx-render-template`, `playwright-mcp-render`, `pocket-id`, `rss-bridge`, `vane`, `web-check-render-template` (the 15 that opt out of previews), `forem` (its only `sync: false` is in an env group, which Render and bex ignore, w8-routine/293), and `registreasy`, which the weekly run deployed as a changed template on 2026-12-07 ("registreasy live - 2 resource(s) up and every check passed") but which has no row.
  - [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) has 31 deploy-guide rows that say "not run on bex". The live ledger ran the templates of 22 of them (w6/m718 on 2026-11-29, and `deploy-goatcounter` and `deploy-openclaw` in w6/m654), and `deploy-node-hapi-app` as `hapi-quick-start` (w6/m718 row 10, live). The page's own rule gives a guide whose template ran the run's disposition.
  - `python3 scripts/pm-search.py` found no open, blocked or done item that runs these templates; [w6/m653](../../../w6/done/m653/README.md), [w6/m654](../../../w6/done/m654/README.md) and [w6/m663](../../../w6/done/m663/README.md) are done.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)): a template Render's Deploy button deploys deploys on bex too. The ledger is the evidence behind ADR018's Blueprint row ([deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md)) and [ADR049](../../../../docs/ADR049-render-yaml-parity.md)'s paragraph "Validation is not deployment".
- **Expected outcome:** every no-value template bex accepts has a run on record. w8-routine/203's fix, which 25 of 87 official templates needed on 2026-10-28, is proven by real deploys for the first time, and the deploy-guide rows say what was run.
- **Why now:** the fix has been live since 2026-10-28 with no deploy behind it, because the selection rule was too broad. w22's code items wait for the shared Docker VM's disk; these runs use production's API and scripts only, so they need no real-DB backend gate. [w22/m958](../../blocked/m958/README.md) is re-hashing `docs-pages.md` now, and the guide rows should be right before the next weekly drift round.
- **Render parity task omitted:** this milestone measures and records: the ledgers, the ADR text and the live script's check table. It changes no REST, GraphQL, MCP or UI surface. Each bex failure it finds is filed as its own item, which carries its own parity check, as w6/m653 and w6/m654 did.
