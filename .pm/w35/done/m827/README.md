# w35 · m827 — Dashboard Disk tab Render parity: 48-hour Recent Metrics card, `View all metrics` link, live-synced size editor, and unsaved-changes guard

**Worker:** worker35 **Goal:** Bring the Dashboard Disk tab into full visual and behavioral parity with Render's Disk page (`docs/render-artifacts/disks.md`): 48-hour Recent Metrics default with `View all metrics` link and single capacity label, live-synced disk size editor with unsaved-changes navigation guard, and Render's snapshot warning + 24-hour cadence banner across all 8 locales. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                      | est | depends_on       |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------ | --- | ---------------- |
| t001 | Align Disk tab metrics card with Render: 48-hour (`2d`) default preset, `Recent Metrics` title, `View all metrics` link, and deduplicated capacity/provisioned label — **DONE** | 45m | —                |
| t002 | Live-sync `AttachedDisk` size state with polled `disk.sizeGB` and wire `useUnsavedChanges` guard — **DONE**                                | 35m | —                |
| t003 | Align `SnapshotsCard` copy with Render's post-snapshot data-loss warning and 24-hour cadence banner across all 8 locales — **DONE**        | 45m | —                |
| t004 | Render parity — **DONE**                                                                                                                   | 20m | t001, t002, t003 |
| t005 | Simplify — **DONE**                                                                                                                        | 20m | t004             |
| t006 | Test coverage — **DONE**                                                                                                                   | 30m | t004             |
| t007 | Closeout — **DONE**                                                                                                                        | 15m | t005, t006       |

## Definition of done

- The Disk tab metrics card defaults to a 48-hour (`2d`) window (matching Render's captured **Recent Metrics** disk panel in `docs/render-artifacts/disks.md:28`), uses the **Recent Metrics** heading, includes a **View all metrics** link navigating to `/services/$serviceId/metrics`, and renders the provisioned capacity label once rather than printing duplicate `Capacity N GB` + `Provisioned N GB` labels side by side.
- `AttachedDisk` syncs its displayed `sizeGB` when `disk.sizeGB` changes out-of-band during polling (while preserving an actively edited dirty value) and registers dirty form state with `useUnsavedChanges` so navigating away warns the user before discarding edits.
- `SnapshotsCard` includes Render's bold post-snapshot data-loss clause and 24-hour automatic snapshot cadence info banner (`docs/render-artifacts/disks.md:30`) localized across all 8 locales under `dashboard/src/features/services/locales/`.
- `cd dashboard && yarn lint && yarn test` passes with Vitest coverage for every change.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Persistent Disks & Snapshots Render parity) 2026-12-06; Render reference capture [`docs/render-artifacts/disks.md`](../../../../docs/render-artifacts/disks.md).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) for the Dashboard Disk tab UX and copy.
- **Expected outcome:** Users inspecting a service's Disk tab get Render's exact 48-hour Recent Metrics overview with one-click jump to full Metrics, never see stale disk sizes or lose unsaved edits silently, and receive Render's clear 24-hour snapshot cadence and post-snapshot loss warning.
- **Why now:** Four concrete UI/UX divergences from `docs/render-artifacts/disks.md` plus two real state bugs (stale polled `sizeGB` and missing `useUnsavedChanges`) are present on `main` and cleanly isolated to the Disk tab.
- **Render parity task:** Included (`t004`) because this milestone updates customer-facing Dashboard Disk tab layout, links, behavior, and localized copy.
