# w22 · m849 — Cron job dashboard parity for Settings build fields, Build-Source deploys/Auto-Deploy, and `/cron/new` native-command creation

**Worker:** worker22 **Goal:** repo-backed cron jobs expose editable Build Command (native) or Dockerfile Path and Docker Build Context Directory (Docker) in Settings → Build; Build-Source-linked cron jobs expose Auto-Deploy in Settings and Build-Source deploy controls on Deploys; and `/cron/new` creates native repo-backed cron jobs without a redundant `command` override. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Expose editable Build Command (native repo-backed) and Dockerfile Path + Docker Build Context Directory (Docker repo-backed) in cron Settings → Build — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Enable Auto-Deploy settings and a Build-Source deploy action on the cron Deploys page for Build-Source-linked cron jobs while keeping the cron header's single Trigger Run action — **DONE** | 2h30m | t001 |
| [t003](done/t003.md) | Omit redundant `command` on native repo-backed cron job creation in `buildCreateServiceInput` (`/cron/new`) and add dashboard unit tests — **DONE** | 1h30m | — |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, ~7h15m**.

## Definition of done

1. A repo-backed native cron job's Settings → Build card renders and saves **Build Command**; a repo-backed Docker cron job's Settings → Build card renders and saves **Dockerfile Path** and **Docker Build Context Directory**.
2. A Build-Source-linked cron job exposes an editable **Auto-Deploy** control in Settings and a Build-Source deploy control on its Deploys page (deploy latest build or a specific `bld-…` build), while keeping the cron header's single **Trigger Run** button intact.
3. Creating a native repo-backed cron job via `/cron/new` submits `startCommand` with `command: undefined`, and opening its Settings → Deploy card shows a clean (non-dirty) Command row.
4. `yarn lint && yarn test` in `dashboard/` passes, and `docs/render-artifacts/cron-dashboard.md` reflects the updated cron dashboard behavior.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-07, item 5), filed by `/pmx them to w22`; code audit of `dashboard/src/routes/services.$serviceId.settings.tsx:308-312`, `dashboard/src/features/services/lib/settings-sections.ts:61-69`, `dashboard/src/features/deploys/components/deploys-list-page.tsx:151`, `dashboard/src/features/services/lib/create-service-input.ts:506-536`, and `docs/render-artifacts/cron-dashboard.md:39`.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) across the dashboard hosting surface (completing Build Sources `w36/m838` and cron dashboard `w3-routine/m554`–`m556` follow-through).
- **Expected outcome:** Users can manage every build and deploy setting on repo-backed and Build-Source-linked cron jobs in the dashboard without falling back to the API, and newly created native crons carry clean spec state.
- **Why now:** `w36/m838` just shipped Build Source linking in the dashboard (`1614153748`), making Build-Source-linked cron jobs directly reachable from the UI while leaving them unable to deploy or toggle Auto-Deploy.
- **Render parity task:** included (`t004`). Touches Dashboard Cron Settings, Deploys, and `/cron/new` creation flows against Render's cron dashboard.
