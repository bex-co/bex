# w3 · m746 — Render's releases of 2026-11-25 to 12-02 are in bex's pins and ledgers: OpenAPI round 10, the Blueprint schema, the MCP tools, the changelog, dashboard operations and docs pages

**Worker:** worker3 **Goal:** every Render drift check but the CLI release check passes again, bex's `list_projects` MCP tool is the one Render's server now has, and each thing Render shipped that week has a row that says matched, declined or which board item owns it. **Status:** todo (t001–t006 done 2026-12-03; t007 waits for the dispatched workflow run on `main`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | OpenAPI drift round 10: re-pin, refuse the new Workflows operation by name, and give the sandbox exec stop operation and the idle-timeout wording an owner — **DONE** | 45m | — |
| [t002](done/t002.md) | Blueprint schema re-pin: the Postgres `19` enum value and the rootDir-relative path wording — **DONE** | 40m | — |
| [t003](done/t003.md) | MCP pin to `e67b4a07`: upstream's new `list_projects`, the narrowed `create_workflow.runtime`, and the commits in between — **DONE** | 60m | — |
| [t004](done/t004.md) | Changelog ledger: rows for PostgreSQL 19 (2026-12-02) and custom sandbox base images (2026-11-25) — **DONE** | 20m | — |
| [t005](done/t005.md) | Dashboard operations ledger: rows for 9 new operations, and the 2 operations and 2 flags that left Render's bundle — **DONE** | 60m | — |
| [t006](done/t006.md) | Docs pages ledger: re-read the 11 pages Render rewrote and refresh their rows and hashes — **DONE** | 60m | — |
| [t007](t007.md) | Every drift check but the CLI release check passes, locally and in the scheduled workflow | 20m | t001, t002, t003, t004, t005, t006 |
| [t008](t008.md) | Render parity — `list_projects` on MCP against Render's server, REST and GraphQL | 30m | t007 |
| [t009](t009.md) | Simplify | 20m | t008 |
| [t010](t010.md) | Test coverage | 30m | t008 |
| [t011](t011.md) | Closeout | 15m | t009, t010 |

## Definition of done

1. `scripts/render-changelog-drift.sh`, `render-mcp-drift.sh`, `render-dashboard-ops.sh`, `render-docs-drift.sh`, `render-pricing-drift.sh`, `render-version-drift.sh` and `render-skills-drift.sh` exit 0, and `render-schema-drift.sh` reports only the Render CLI release line, which names `w3/m747`.
2. A dispatched run of `render-schema-drift.yml` on `main` shows the same, with its run id recorded here.
3. Every `gap` or `partial` row this round added names an open or parked board item, and every new Render REST operation is mounted, refused by name or listed in `renderOperationOmissions` with its owner.
4. MCP `list_projects` takes Render's arguments and returns Render's fields; `TestMCPParity*`, `TestRenderMCP*` and `TestRenderConformance` pass.
5. `docs/render-artifacts/openapi-rebaseline-round10.md` records the round, and `docs/ADR018/surface-pins-and-corrections.md` names the three new pins.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3`, 2026-12-02, item 1, filed by `/pmx 1,2,3,4 to w3` after a claim-by-claim check the same day. Evidence: the eight drift scripts run on `03e7b9f5e1`, and GitHub Actions run 46495338796 (2026-11-30, failed).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). The ledgers under `docs/render-artifacts/` are how bex learns that Render moved, and each one's rule is that a gap has an owner before its row lands ([ADR018](../../../docs/ADR018-render-parity.md)).
- **Expected outcome:** the scheduled drift job reports only what is new, the week's four real gaps have owners (`w3/m747`, `w3/m748`, `w3/m749`, and the notes this round files), and an agent using Render's `list_projects` gets Render's answer from bex.
- **Why now:** the job has been red for a week, which hides each new failure behind the old ones: between the 2026-11-30 run and 2026-12-02 Render added PostgreSQL 19, an MCP tool, a REST operation, nine dashboard operations and rewrote eleven docs pages, and the board had no item for any of them. AGENTS.md: a red main is fixed first.
- **Render parity task included:** narrowly. t003 changes the MCP `list_projects` tool's arguments and result; every other task changes pins, tests and ledgers.

## Notes / risks

- **Recorded as the proposal's recommendation, not a user decision:** bex keeps its 300-second floor on a sandbox's positive `idleTimeoutSeconds`. Only the OpenAPI description says 60; Render's docs page, its two SDK reference pages and its CLI's own check say 300 (all read 2026-12-02). t001 records the disagreement in ADR018 so the next round re-checks it.
- **Not filed, and why:** sandbox ports at a public URL (Render CLI v2.40.0, SDK v1.12.0). Render's SDK changelog labels the API "Alpha … can change in a minor release", render.com/docs/sandboxes still lists public URLs as a beta limitation, and the public OpenAPI has no ports operation, so by [ADR104](../../../docs/ADR104-sandbox-render-parity.md) ("File them as parity work only when Render ships them") it is not parity work yet. `w3/m747` records the watch row. Shared filesystems are alpha too.
- Render can move again while this round is open. t007 re-runs every script and takes anything new into the same round.
- `.env` holds no Render API key, so no claim here was checked against Render's live API with credentials; an unauthenticated request to any `/v1/sandboxes/…` path answers 401 whether or not the route exists.
