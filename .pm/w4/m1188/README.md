# w4 · m1188 — The three Render-source ledgers cannot outlive their owners: a gap or partial row names live work, and a check refuses one that does not

**Worker:** worker4 **Goal:** every `gap` or `partial` row in `docs/render-artifacts/docs-pages.md`, `render-changelog.md` and `dashboard-operations.md` points at an open or parked board item, or at an ADR018 row that records the divergence, and CI fails a change that leaves one pointing only at done or missing work **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | `scripts/lib/parity_ledger_owners.py`: resolve a row's board pointers against `.pm` and judge it | 45m | — |
| [t002](t002.md) | `scripts/render-ledger-owners.py` checks all three ledgers offline, in CI, with fixtures | 30m | t001 |
| [t003](t003.md) | Re-judge docs-pages' 23 rows that point only at done or no work | 1h15m | t002 |
| [t004](t004.md) | Re-judge the changelog's 3 rows and dashboard-operations' 1 row | 30m | t002 |
| [t005](t005.md) | Simplify | 15m | t003, t004 |
| [t006](t006.md) | Test coverage | 30m | t003, t004 |
| [t007](t007.md) | Closeout | 15m | t005, t006 |

7 tasks, 240m (4h).

## Definition of done

1. `python3 scripts/render-ledger-owners.py` exits 0 on `main` and runs in CI on every change to `docs/render-artifacts/` or `.pm/`.
2. It exits 1, naming the ledger, the row and each pointer's state, when a `gap` row has no open or blocked owner, or a `partial` row has neither an open or blocked owner nor a link to an ADR018 row that records the divergence; fixtures pin each case, and the path forms `wN/blocked/…` and `wN/done/…` resolve like `wN/mN` and `wN/NNN`.
3. The 27 rows counted on 2026-12-14 (docs-pages 23, render-changelog 3, dashboard-operations 1) each read `matched` with the owner's evidence, or name a live owner filed with `/pm add`, or link the ADR018 divergence; none is re-labelled without its owner's DoD evidence.
4. `bash scripts/docs-links-validate.sh` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity` 2026-12-14, item 2, verified on `main` at `28c5cfd4b1`; filed to w4 by `/pm them to w4`.
  - Of 132 `gap`/`partial` rows across the three ledgers, 27 had no open or parked owner and no recorded divergence (a census resolving each `wN/mN`, `wN/NNN` and `wN/blocked|done/…` pointer against `.pm`). docs-pages: `platform-features-by-plan`, `web-services`, `troubleshooting-deploys` (w8-routine/282 done), `deploying-an-image` (w4/m669, w4/m671 done), `docker-secrets`, `sandboxes-executing`, `sandboxes-brokered-credentials`, `postgresql-backups` (w7/m453 done), `configure-namecheap-dns` and `configure-other-dns` (w4/740 done), `projects`, `one-off-jobs` (w6/m998, w6/m999 done), `infrastructure-as-code`, `blueprint-spec`, `terraform-provider`, `logging`, `metrics-streams-reference`, five `deploy-*` guides (w6/186 done) and `deploy-yc-qm`. render-changelog: 2024-06-04 (w4/m551), 2024-04-18 (w7/m427), 2024-04-16 (w4/724–726). dashboard-operations: `databaseExtensions` (w21/m585, m586 done).
  - Each ledger's header says "a gap with no owner is filed with `/pm add` before its row lands", but only the shape is checked: `render-docs-drift.sh validate` (`scripts/lib/render_docs_pages.py`) refuses a pointer that names no board item, and the changelog and dashboard scripts check shape only in their online runs. Nothing reads the board item's state.
  - Not a duplicate: w4/m688 (done) built the docs-pages ledger and its weekly job; w6/286 (open) fixes rows that still call reopened features non-goals. This milestone touches the same files as w6/286; rebase on whichever lands first.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). These ledgers are where `/pm-brainstorm`, the QA skills and `/loopx` read what Render has that bex lacks.
- **Expected outcome:** a reader of the ledgers chases no work that already shipped, and a new `gap` row without an owner, or an owner closed under a row still marked `gap`, fails CI with the row named.
- **Why now:** two brainstorms on 2026-12-14 spent their research chasing rows whose owners had shipped; about one row in five is stale, and every closed milestone adds more.
- **Render parity task:** omitted. The milestone changes docs and a CI script, with no REST, GraphQL, MCP or dashboard surface.
