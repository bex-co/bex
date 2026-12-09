# w6 · m864 — Render's releases of 2026-12-03 to 12-07 are in bex's ledgers and pins: the changelog, the docs pages, the Key Value price table and the skills pack

**Worker:** worker6 **Goal:** the weekly Render drift jobs `render-changelog`, `render-docs`, `render-pricing` and `render-skills` pass again, because every change they report since 2026-12-03 has its disposition, re-read hash, fixture or pin in bex, and each gap they surface has its own board item. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Disposition Render's two new changelog entries: Blueprints from the CLI or MCP server, and cron jobs that apply environment changes only on deploy — **DONE** | 40m | — |
| [t002](done/t002.md) | Re-read Render's `api-keys` and `oidc` pages and bring their rows and ADR018 cells up to date — **DONE** | 45m | — |
| [t003](done/t003.md) | Re-read `cli-reference`, `sandboxes-snapshots` and `workflows`, and give `how-to-triage-support-tickets` and any other new page a row — **DONE** | 40m | — |
| [t004](done/t004.md) | Re-capture Render's Key Value price table under its new column names — **DONE** | 30m | — |
| [t005](done/t005.md) | Move the skills pack to render-oss/skills `11b5a64` after reviewing `8f74e78` — **DONE** | 45m | — |
| [t006](done/t006.md) | Dispatch `render-schema-drift.yml` and confirm the four jobs pass — **DONE** | 20m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 20m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

## Definition of done

- A `workflow_dispatch` run of `.github/workflows/render-schema-drift.yml` on `main`, after t001–t005 ship, shows `render-changelog`, `render-docs`, `render-pricing` and `render-skills` passing; its run id is recorded here. **Met 2026-12-09:** run [`48276303162`](https://github.com/bex-co/bex/actions/runs/48276303162) on `799f3a916c` passed all four jobs. That run's `render-mcp` failure (Render's MCP server needs Go 1.27.5) and `render-schema` failure (Render CLI v2.42.0) came from Render changes made on 2026-12-09, after this milestone's range; they are w6/251 and w6/252.
- `docs/render-artifacts/render-changelog.md` has a row for each of Render's entries through 2026-12-07, and `docs/render-artifacts/docs-pages.md` a current hash and disposition for every page `llms.txt` lists.
- `lego/backend/internal/pricing/testdata/render-keyvalue-prices.tsv` carries Render's own column names, and `cd lego/backend && go test ./internal/pricing/...` passes with no price, plan or limit changed (or each change has its own item).
- `packgen.UpstreamCommit` is `11b5a64` (or a later reviewed head), the regenerated pack is committed, and `cd lego/cli && go test ./internal/skills/...` passes.
- Every difference these re-reads surface (the cron job environment rule of t001 included) is a board item of its own, named from its ledger row; none is fixed inside this milestone. **Met 2026-12-09:** w10/m866 (the cron rule), w6/244 (OIDC in Docker builds and the `.jwt` file names), w6/245 (shared filesystems, now public alpha), w6/246, w6/247, w6/248 and w6/249.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-12-08, item 1, filed by `/pmx them to w6` at `origin/main` `9a167c1a06`. The scheduled drift run `47904286255` (2026-12-07) failed `render-changelog`, `render-docs`, `render-pricing`, `render-skills` and `render-dashboard-ops`; the first three were also red on 2026-12-03 (`47077981043`) and 2026-12-06 (`47661706917`). Re-run locally at filing: the changelog job names 2026-11-17 "Create Blueprints using the Render CLI or MCP server" and 2026-12-07 "Cron jobs now require a deploy to apply environment variable changes" (the second appeared after the proposal and is in this milestone's range, so t001 takes it); the pricing job says Key Value's columns are now `Compute, Price, RAM, Storage, Connections, Plan ID`, were `Column 1`–`Column 6`; the skills job names upstream `8f74e78` (2026-12-03) after the pin `841f4e3`.
- **Goal linkage:** ADR008 Render parity first. The ledgers ([`docs/render-artifacts/render-changelog.md`](../../../../docs/render-artifacts/render-changelog.md), [`docs/render-artifacts/docs-pages.md`](../../../../docs/render-artifacts/docs-pages.md), the pricing fixtures of [ADR030 § Fixtures](../../../../docs/ADR030-pricing.md), and the skills pin of [ADR018 § surface pins](../../../../docs/ADR018/surface-pins-and-corrections.md)) are bex's evidence of parity, and these jobs are their alarm.
- **Expected outcome:** the weekly drift run is green on these four jobs, so the next red run names only what Render changes after 2026-12-07; any behavior difference found here is on the board with an owner.
- **Why now:** three of the jobs have been red on every run since 2026-12-03 and the pricing job since 2026-12-07; while they stay red, the 2026-12-14 run will hide whatever Render ships next behind the same failures. `render-dashboard-ops` is excluded: w1/276 owns its ten entries ([w1/276](../../../w1/done/276.md)). The docs job's page cache is w3-routine/184's ([w3-routine/184](../../../w3-routine/blocked/184.md)); a dispatch here uploads a newer `render-docs` artifact, which that check still reads.
- **Render parity task omitted:** this milestone changes ledger docs, a test fixture and the skills pack's upstream pin; it changes no REST, GraphQL, MCP or dashboard surface. A behavior difference a re-read finds goes to its own item, which carries its own Render parity task.
