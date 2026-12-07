# w2 · m814 — Dashboard Resource Move panel parity (`OverflowMove`)

**Worker:** worker2 **Goal:** replace instant-move nested submenus and the project-only bulk picker with Render's two-step `OverflowMove` panel (Projects → Environments → Move button) with inline Create new project / Create new environment, plan-limit upsells, and Build Source protected-environment confirmation across all 8 dashboard locales. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Build shared two-step `OverflowMovePanel` (`Projects` with workspace/`No project` ungroup + `Create new project` → `‹ <project>` + `Environments` omitting current environment + `Create new environment` → `Close` / `Move service` footer) — **DONE** | 1h 30m | — |
| [t002](done/t002.md) | Wire inline `Create new project` and `Create new environment` modals from `OverflowMovePanel` so creation moves the selected resource(s) into the new target with Render's toasts and plan-limit upsells — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Add Render's Build Source protected-environment confirmation dialog before moving a Build-Source-linked service into a protected environment — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Replace `MoveResourceMenu` submenus and the selection toolbar's bulk Move picker with `OverflowMovePanel`, complete all 8 dashboard locales, and verify 1440 px and 390 px layout parity — **DONE** | 1h 30m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 25m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, about 6h10m**.

## Definition of done

- Both row-level **Move** (services, Postgres, Key Value on Overview, project sections, and resource lists) and the selection toolbar's bulk **Move** open Render's two-step `OverflowMove` panel rather than nested instant-move submenus.
- Nothing moves until **Move service** / **Move N services** is clicked; the current environment is omitted from the target list; **Create new project** and **Create new environment** work inline (disabled with Render's plan-limit upsell when at cap) and move the resource(s) upon creation; Build-Source-linked services show Render's confirmation warning before moving into a protected environment; and unknown workspace names fall back to `"No project"`.
- All 8 locales (`en`, `zh`, `de`, `es`, `ja`, `ko`, `pt`, `ru`) are complete with zero missing keys, `cd dashboard && yarn lint && yarn test` passes with component tests covering both single-row and bulk flows, and 1440 px / 390 px layouts have no overflow or frame jump.
- [docs/render-artifacts/project-environments.md](../../../../docs/render-artifacts/project-environments.md) and [docs/ADR018/deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md) reflect the closed dashboard differences.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-06), verified at `HEAD` `d446abdd13`; promotes and absorbs [w1/241](../../../w1/done/241.md) (filed by `w1/m764` t007) from Render bundle capture [docs/render-artifacts/project-environments.md § For w1/m764: the row menu's Move](../../../../docs/render-artifacts/project-environments.md#for-w1m764-the-row-menus-move).
- **Goal linkage:** ADR008 § Render parity first ([docs/ADR018/deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md) § Projects & environments).
- **Expected outcome:** Single-resource and bulk resource moves in the dashboard match Render's exact two-step `OverflowMove` interaction, eliminating accidental single-click moves and supporting inline project/environment creation.
- **Why now:** `w1/m764` shipped strict environment-backed placement and explicitly left Render's `OverflowMove` panel as `w1/241`; completing it alongside `w2/m810`–`m813` finishes the dashboard half of Projects & Environments parity.
- **Render parity:** included — directly matches Render's captured dashboard `OverflowMove` panel across all 8 locales.
