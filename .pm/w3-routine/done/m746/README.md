# w3-routine · m746 — Render's releases of 2026-11-25 to 12-02 are in bex's pins and ledgers: OpenAPI round 10, the Blueprint schema, the MCP tools, the changelog, dashboard operations and docs pages

**Worker:** worker3 **Goal:** every Render drift check but the CLI release check passes again, bex's `list_projects` MCP tool is the one Render's server now has, and each thing Render shipped that week has a row that says matched, declined or which board item owns it. **Status:** done (2026-12-03: the round shipped in `5591cd461c`, and run 47077981043 of `render-schema-drift.yml` on `main` shows every job green but `render-schema`, whose one line is the Render CLI release, `w3-routine/m747`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | OpenAPI drift round 10: re-pin, refuse the new Workflows operation by name, and give the sandbox exec stop operation and the idle-timeout wording an owner — **DONE** | 45m | — |
| [t002](done/t002.md) | Blueprint schema re-pin: the Postgres `19` enum value and the rootDir-relative path wording — **DONE** | 40m | — |
| [t003](done/t003.md) | MCP pin to `e67b4a07`: upstream's new `list_projects`, the narrowed `create_workflow.runtime`, and the commits in between — **DONE** | 60m | — |
| [t004](done/t004.md) | Changelog ledger: rows for PostgreSQL 19 (2026-12-02) and custom sandbox base images (2026-11-25) — **DONE** | 20m | — |
| [t005](done/t005.md) | Dashboard operations ledger: rows for 9 new operations, and the 2 operations and 2 flags that left Render's bundle — **DONE** | 60m | — |
| [t006](done/t006.md) | Docs pages ledger: re-read the 11 pages Render rewrote and refresh their rows and hashes — **DONE** | 60m | — |
| [t007](done/t007.md) | Every drift check but the CLI release check passes, locally and in the scheduled workflow — **DONE** | 20m | t001, t002, t003, t004, t005, t006 |
| [t008](done/t008.md) | Render parity — `list_projects` on MCP against Render's server, REST and GraphQL — **DONE** | 30m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 20m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 15m | t009, t010 |

## Definition of done

1. `scripts/render-changelog-drift.sh`, `render-mcp-drift.sh`, `render-dashboard-ops.sh`, `render-docs-drift.sh`, `render-pricing-drift.sh`, `render-version-drift.sh` and `render-skills-drift.sh` exit 0, and `render-schema-drift.sh` reports only the Render CLI release line, which names `w3-routine/m747`.
2. A dispatched run of `render-schema-drift.yml` on `main` shows the same, with its run id recorded here.
3. Every `gap` or `partial` row this round added names an open or parked board item, and every new Render REST operation is mounted, refused by name or listed in `renderOperationOmissions` with its owner.
4. MCP `list_projects` takes Render's arguments and returns Render's fields; `TestMCPParity*`, `TestRenderMCP*` and `TestRenderConformance` pass.
5. `docs/render-artifacts/openapi-rebaseline-round10.md` records the round, and `docs/ADR018/surface-pins-and-corrections.md` names the three new pins.

## Outcome (2026-12-03)

The definition of done, item by item:

1. **The drift scripts.** On `5591cd461c`, `render-changelog-drift.sh`, `render-mcp-drift.sh`, `render-dashboard-ops.sh`, `render-docs-drift.sh`, `render-pricing-drift.sh`, `render-version-drift.sh` and `render-skills-drift.sh` exit 0. `render-schema-drift.sh` reports one line, "render-oss/cli v2.40.0 is newer than bex's pin v2.38.0"; the script names no board item, and ADR018's round 10 entry names `w3-routine/m747` as that line's owner.
2. **The workflow.** [Run 47077981043](https://github.com/bex-co/bex/actions/runs/47077981043), dispatched on `main` at `5591cd461c`:
   - `render-changelog`, `render-dashboard-ops`, `render-docs`, `render-examples`, `render-mcp`, `render-pricing` and `render-skills`: success.
   - `render-schema`: failure, on one line: "render-oss/cli v2.40.0 is newer than bex's pin v2.38.0". Before it the job printed "Render Blueprint schema matches pinned cd87c5fb…", "Render REST operations match the pinned 267-operation contract" and "Render REST operation schemas match the pinned contract for the 220 operations bex serves".
3. **Owners.** Every `gap` or `partial` row this round added names an open item: `w3-routine/m748` (PostgreSQL 19: the changelog row and three docs pages), `w3-routine/m749` (the dashboard's Suspend and the exec stop operation), `w3-routine/m747` (the CLI's `sandboxes suspend`), `w22/032` (import failure codes), and the notes this round filed, `w3-routine/177` and `w3-routine/179`–`w3-routine/183`. Of the two new REST operations, `deliverFlowRunSignal` is a Workflows omission and `stop-sandbox-execution` is in `renderOperationOmissions` under `w3-routine/m749`.
4. **MCP `list_projects`.** It takes Render's `cursor` and returns Render's fields in Render's text ([done/t003](done/t003.md), [done/t008](done/t008.md)). `TestMCPParity*`, `TestRenderMCP*` and `TestRenderConformance` pass, in the ship gate's real-dependency run too.
5. **The record.** [openapi-rebaseline-round10.md](../../../../docs/render-artifacts/openapi-rebaseline-round10.md) records the round, and [surface-pins-and-corrections.md](../../../../docs/ADR018/surface-pins-and-corrections.md) § round 10 names the three pins: OpenAPI `8965bb50…`, Blueprint schema `cd87c5fb…` and MCP `main@e67b4a07`.

What the round found beyond its task files:

- The OpenAPI diff also touched four Workflows operations, the Blueprint capability registry needed an entry for `"19"`, and a fifth upstream MCP commit (#233) sat between the pins.
- A shared MCP tool needs its result shape and its rate-limit row as well as its arguments, so `render-mcp-results.json` gained an `arrayMore` form and `list_projects` spends Render's read row.
- Eight notes: `w3-routine/177`–`w3-routine/183` own claims with no owner, and `w3-routine/184` records that the `render-docs` job's cache was empty, which is why the eleven pages were compared with Wayback Machine copies.

Not verified: anything against Render's live API or MCP server (no Render API key), and no walk of `list_projects` on dev-3 or production; its three-surface agreement is a test on real Postgres.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3-routine`, 2026-12-02, item 1, filed by `/pmx 1,2,3,4 to w3-routine` after a claim-by-claim check the same day. Evidence: the eight drift scripts run on `03e7b9f5e1`, and GitHub Actions run 46495338796 (2026-11-30, failed).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). The ledgers under `docs/render-artifacts/` are how bex learns that Render moved, and each one's rule is that a gap has an owner before its row lands ([ADR018](../../../../docs/ADR018-render-parity.md)).
- **Expected outcome:** the scheduled drift job reports only what is new, the week's four real gaps have owners (`w3-routine/m747`, `w3-routine/m748`, `w3-routine/m749`, and the notes this round files), and an agent using Render's `list_projects` gets Render's answer from bex.
- **Why now:** the job has been red for a week, which hides each new failure behind the old ones: between the 2026-11-30 run and 2026-12-02 Render added PostgreSQL 19, an MCP tool, a REST operation, nine dashboard operations and rewrote eleven docs pages, and the board had no item for any of them. AGENTS.md: a red main is fixed first.
- **Render parity task included:** narrowly. t003 changes the MCP `list_projects` tool's arguments and result; every other task changes pins, tests and ledgers.

## Notes / risks

- **Recorded as the proposal's recommendation, not a user decision:** bex keeps its 300-second floor on a sandbox's positive `idleTimeoutSeconds`. Only the OpenAPI description says 60; Render's docs page, its two SDK reference pages and its CLI's own check say 300 (all read 2026-12-02). t001 records the disagreement in ADR018 so the next round re-checks it.
- **Not filed, and why:** sandbox ports at a public URL (Render CLI v2.40.0, SDK v1.12.0). Render's SDK changelog labels the API "Alpha … can change in a minor release", render.com/docs/sandboxes still lists public URLs as a beta limitation, and the public OpenAPI has no ports operation, so by [ADR104](../../../../docs/ADR104-sandbox-render-parity.md) ("File them as parity work only when Render ships them") it is not parity work yet. `w3-routine/m747` records the watch row. Shared filesystems are alpha too.
- Render can move again while this round is open. t007 re-runs every script and takes anything new into the same round.
- `.env` holds no Render API key, so no claim here was checked against Render's live API with credentials; an unauthenticated request to any `/v1/sandboxes/…` path answers 401 whether or not the route exists.
