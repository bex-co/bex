# w22 · m958 — Render's docs, price and dashboard changes of 2026-12-09 and 12-10 have rows in bex's ledgers: the Workflows pages, credential brokering's general availability, the OIDC page and two dashboard queries

**Worker:** worker22 **Goal:** the weekly `render-docs` and `render-pricing` drift jobs pass again, and `render-dashboard-ops` reports only what w6/255 owns. Every page, table and dashboard entry Render changed on 2026-12-09 and 12-10, outside w22/063, w6/255 and w2/m910, has its re-read hash, disposition or fixture in bex, and each difference found has its own board item. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Workflows' merged and added pages: re-hash 14 Workflows-only changes, add five rows, delete three — **DONE** | 35m | — |
| [t002](done/t002.md) | Re-capture Render's Workflows price table, whose Flex memory price now has its own column — **DONE** | 25m | — |
| [t003](done/t003.md) | Credential brokering is generally available on Render: a row for `sandboxes-brokered-credentials`; re-read `sandboxes`, `sandboxes-limits` and the three agent-template pages; correct ADR104 — **DONE** | 40m | — |
| [t004](done/t004.md) | Re-read the SDK reference pages and `cli-reference` for brokered credentials and per-method API key permissions — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Re-read Render's `oidc` page: several AWS roles from one service, and OpenAI's optional service account — **DONE** | 25m | — |
| [t006](done/t006.md) | Give the dashboard's `SandboxBuild` and `validateAddress` queries their rows — **DONE** | 25m | — |
| [t007](done/t007.md) | Run the three checks, dispatch `render-schema-drift.yml`, and record which jobs pass — **DONE** | 20m | t001, t002, t003, t004, t005, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 20m | t007, t008 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t009 |

## Definition of done

1. `bash scripts/render-docs-drift.sh` reports no new, gone or changed page except w22/063's three Node rows (`language-support`, `node-version`, `deploy-astro`), and none of those once w22/063 has landed. A page Render changes after 2026-12-10 belongs to the next round and is named here.
2. `bash scripts/render-pricing-drift.sh` exits 0, and `cd lego/backend && go test ./internal/pricing/...` passes. `render-workflow-prices.tsv` carries Render's Workflows table as displayed, and no bex price changed (Workflows stays a non-goal).
3. `bash scripts/render-dashboard-ops.sh` lists only w6/255's entries: the recommended-services queries, subscription and URLs, the `repo_detection_ui` flag, and the gone `scoped_access_tokens`.
4. ADR104's account of Render's labels (§ Out of scope, "Where Render's own labels stand", ~lines 757–760 and ~802) and the ADR018 sandbox rows say that credential brokering is generally available on Render, as read on 2026-12-10. Each limit, CLI command and API key permission the new pages state is either matched by [ADR122](../../../../docs/ADR122-sandbox-credential-brokering.md), with a pointer, or has its own board item.
5. A `workflow_dispatch` run of `.github/workflows/render-schema-drift.yml` on `main`, after t001–t006 ship, shows `render-docs` and `render-pricing` passing and `render-dashboard-ops` failing only on w6/255's entries. Its run id is recorded here: [49128145925](https://github.com/bex-co/bex/actions/runs/49128145925) (§ Closed 2026-12-13). The OpenAPI check's `passwordEncryption` drift is w2/m910's, and the Node rows are w22/063's.
6. Every behavior difference these re-reads surface is a board item of its own, named from its ledger row; none is fixed inside this milestone.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (second run), item 4. Filed by `/pm them to w22` at `origin/main` `73d26dd1f8`.
  - The proposal sized this as a ~1h note. By filing, Render had made credential brokering generally available (a new page, three new limits, the SDK's `sandboxes.credentials` and the CLI's `sandbox-groups credentials`) and rewritten part of its `oidc` page, so it is now a milestone.
  - Evidence, every check run at filing:
    - **`bash scripts/render-docs-drift.sh`** reports 6 new, 3 gone and 26 changed; the three Node rows of the 26 are w22/063's.
      - New: `sandboxes-brokered-credentials` (`7b065c3570a1`), `workflows-defining`, and three Workflows how-to guides plus a Claude Agent SDK variant of `how-to-triage-support-tickets`.
      - Gone: `workflows-defining-tasks`, its `/v0`, and `workflows-defining-flows`, all merged into `workflows-defining`.
      - Changed, Workflows wording and links only (as quoted): nine Workflows pages, plus `compute-plans`, `service-types`, `projects`, `blueprint-spec` and `how-to-triage-support-tickets`.
      - Changed, credential brokering: `sandboxes`, whose Beta limitations drop "Credential brokering is not yet generally available"; `sandboxes-limits`, with 25 credentials per group, 5 KB per secret and 4 retained configurations; the three agent-template pages, which drop their "not yet generally available" callout; the TypeScript and Python SDK pages, with a credentials section and per-method API key permission tables; and `cli-reference`, with `sandbox-groups credentials`.
      - Changed, other: `oidc` (several AWS roles from one service; OpenAI's service account ID can be omitted).
    - **`bash scripts/render-pricing-drift.sh`:** "Workflows's columns are now ['Compute', 'Price', 'RAM', 'Column 4', 'Plan ID']". The `flex` row's memory price ("$0.05 / active GB hour"), which bex's fixture keeps inside its price cell, moved to the fourth column. The fixed plans read "Included in hourly price" there.
    - **`bash scripts/render-dashboard-ops.sh`:** 12 entries without a row and 1 gone, in 731 operations (entry `index-Bmy-Ne7g.js`). w6/255 owns ten of the twelve and the gone flag. `query SandboxBuild` (root field `sandboxBuild`, chunk `index`) and `query validateAddress` (root field `validateAddress`, chunk `hooks`) have no owner.
    - **`bash scripts/render-changelog-drift.sh`:** passes. Render's changelog does not announce the brokering change yet.
  - **Board at filing:**
    - `python3 scripts/pm-search.py` finds no owner for `sandboxes-brokered-credentials`, `validateAddress`, the new Workflows guides or the `oidc` change.
    - [w22/058](../058.md) re-hashed the sandbox rows earlier on 2026-12-10, and Render changed those pages again afterwards.
    - The OpenAPI's new `passwordEncryption` on Postgres (Render's spec of 2026-12-10T14:23:38Z) is [w2/m910](../../../w2/done/m910/README.md)'s, as [w22/055](../../blocked/055.md) records.
    - The Node rows are [w22/063](../063.md)'s, and the recommended-services entries are [w6/255](../../../w6/done/255.md)'s.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). bex knows what Render ships through these records:
  - the ledgers [`docs/render-artifacts/docs-pages.md`](../../../../docs/render-artifacts/docs-pages.md) and [`dashboard-operations.md`](../../../../docs/render-artifacts/dashboard-operations.md);
  - the price fixtures of [ADR030](../../../../docs/ADR030-pricing.md) § Fixtures;
  - the ADR018 sandbox rows ([render-operation-omissions.md](../../../../docs/ADR018/render-operation-omissions.md));
  - [ADR104](../../../../docs/ADR104-sandbox-render-parity.md)'s account of Render's labels.
- **Expected outcome:**
  - Monday's drift run on 2026-12-14 fails only where another item owns the failure, so a new Render change shows up as its own red job.
  - bex's records say that Render's credential brokering is generally available, and whether ADR122's implementation matches what Render now documents.
- **Why now:**
  - The jobs run on Mondays (`17 6 * * 1`).
  - The brokering change makes ADR104's "Credential brokering is still not generally available on Render" a stale claim that the parity ledger relies on.
  - Rows left stale now get the next round's changes piled on top of them.
- **Render parity task omitted:** this milestone changes ledgers, ADR text, a price fixture and its parser, with no REST, GraphQL, MCP or UI change. Each behavior difference it finds is filed as its own item, which carries its own parity check.

## Parked 2026-12-10 (`/loopx w22`)

- **Done:** t001, t003–t006, shipped together. `bash scripts/render-docs-drift.sh` now reports only w22/063's three Node rows (DoD 1). `bash scripts/render-dashboard-ops.sh` reports w6/255's entries and the gone `signup_survey_oct_2026` flag, a change Render made after the filing read, filed as [w22/067](../067.md) (DoD 3). ADR104, ADR018's sandbox row and ADR122 say brokering is generally available on Render as read on 2026-12-10, and each new limit, command and permission matches ADR122 (DoD 4). The differences found are items of their own: [w22/065](../../blocked/065.md) (overlap order), [w22/066](../066.md) (an image version's view and the create-sandbox dialog) and [w22/067](../067.md) (DoD 6).
- **t002 is implemented in the stash `loopx/w22/m958`.** With the parser reading the Workflows table again, `render-pricing-drift.sh` showed three changes hidden behind it. The stash re-captures them too: Key Value's `256mb`/`1g` connections now 250/1,000, compute-plans' figures, which bex already enforces; two renamed Workflows plan rows and a new "Run state retention" row (non-goals); and a sandbox sentence in the FAQ. With the stash applied, `bash scripts/render-pricing-drift.sh` passes (all 203 rows) and so do its test and `go test ./internal/pricing/...` ([t002](done/t002.md)).
- **Gate:** t002 changes `lego/backend`, so its ship runs `/land`'s real-DB backend suite, which needs at least 6 GiB free on the shared colima Docker VM's `/var/lib/docker` (1.6 GiB on 2026-12-10). The user frees other worktrees' images or volumes, or grows the VM disk; no worker prunes another worktree's images.
- **Next:** `git stash pop` the named stash (or re-capture from `bash scripts/render-pricing-drift.sh parse <dir>` if Render moved again), land it, then t007's dispatch of `render-schema-drift.yml` with its run id recorded under DoD 5, then t008–t010.

## Unblocked 2026-12-13 (`/loopx w22`)

- **Affected:** t002 and t007 to t010. **Source:** verified evidence. The gate cleared by itself: `colima ssh -- df -m /var/lib/docker` showed 29,258 MiB free on 2026-12-13, above the 6,144 MiB `scripts/backend-test-deps.sh` requires for `/land`'s real-DB backend suite.
- **Stash re-checked on resuming:** `loopx/w22/m958` applied cleanly on `origin/main` `6d652c2b00`. Render's pricing pages have not moved since 2026-12-10: `bash scripts/render-pricing-drift.sh` reports all 203 rows matching, and its test and `go test ./internal/pricing/...` pass.
- **Next:** land t002, then t007's local checks and the dispatch of `render-schema-drift.yml`, then t008–t010.

## Closed 2026-12-13 (`/loopx w22`)

- **DoD 1:** `bash scripts/render-docs-drift.sh` names no page of the 2026-12-09 and 12-10 round, and no Node row: [w22/063](../063.md) shipped. What it still names changed after 2026-12-10 and belongs to the next round: 13 new Workflows guides ([w22/084](../../084.md)). `metrics-streams-reference`, also changed since, has its new hash, and its one difference is [w22/085](../../085.md) ([t007](done/t007.md)).
- **DoD 2:** `bash scripts/render-pricing-drift.sh` matches all 203 rows, `go test ./internal/pricing/...` passes, `render-workflow-prices.tsv` holds the five-column table as displayed, and no bex price changed ([t002](done/t002.md), `aa8af718db`).
- **DoD 3:** `bash scripts/render-dashboard-ops.sh` passes with nothing to list: w6/255 shipped its entries' rows.
- **DoD 4:** t003 and t004 ([t003](done/t003.md), [t004](done/t004.md)).
- **DoD 5:** run [49128145925](https://github.com/bex-co/bex/actions/runs/49128145925) at `08e1a4cba8`: `render-pricing` and `render-dashboard-ops` pass, and `render-docs` fails only on w22/084's pages. `render-schema` passes, so w2/m910's `passwordEncryption` no longer fails it. `render-mcp` and `render-changelog` fail on Render changes made after the filing, owned by [w22/086](../../086.md) and [w22/087](../../087.md).
- **DoD 6:** the differences found are [w22/065](../../blocked/065.md), [w22/066](../066.md), [w22/067](../067.md) and [w22/085](../../085.md); none was fixed here.
