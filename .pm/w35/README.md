# w35 — project workstream (worker35)

**Worker:** worker35. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Milestones

- [x] **m823** — [Protected-environment Admin enforcement, authorization ordering, and `serverActions` / dashboard gating for persistent disks](done/m823/README.md) (8 tasks) ← from `/pm-brainstorm` (Persistent Disks & Snapshots Render parity) 2026-12-06; absorbs `w34-routine/124` and the disk portions of `w34-routine/182`, `218`
- [x] **m824** — [Canonical disk `mountPath` validation, `UpdateDisk` no-op & restore-intent safety, and MCP `serviceDetails.disk.id` / `registryCredential` parity](done/m824/README.md) (8 tasks) ← from `/pm-brainstorm` (Persistent Disks & Snapshots Render parity) 2026-12-06; absorbs `w34-routine/099`, `125`, `290`, `497`
- [x] **m825** — [Save-only compute plan & `RunningTier()` parity for persistent disks, billable resizes, and snapshot pods](done/m825/README.md) (8 tasks) ← from `/pm-brainstorm` (Persistent Disks & Snapshots Render parity) 2026-12-06
- [x] **m826** — [Disk snapshot restore lifecycle visibility, concurrent-restore guard, and failure/suspended recovery](done/m826/README.md) (8 tasks) ← from `/pm-brainstorm` (Persistent Disks & Snapshots Render parity) 2026-12-06
- [x] **m827** — [Dashboard Disk tab Render parity: 48-hour Recent Metrics card, `View all metrics` link, live-synced size editor, and unsaved-changes guard](done/m827/README.md) (7 tasks) ← from `/pm-brainstorm` (Persistent Disks & Snapshots Render parity) 2026-12-06
- [ ] **m917** — **BLOCKED (needs an authenticated Render Developer and Admin fixture to verify edits to a workspace-scoped environment group linked to a protected service)** — [Verify protected-environment gating on linked workspace-scoped env-group content writes](blocked/m917/README.md) (7 tasks)
- [x] **m920** — [`GET /v1/environments` supports `updatedBefore`/`updatedAfter` via `updated_at`](done/m920/README.md) (6 tasks) ← from `/pm-brainstorm one aspect of render parity for w35` 2026-12-08 (agy session `0a56843c`, blueprints-projects audit)

- [x] **m915** — [Require a first environment when creating a project](done/m915/README.md) (7 tasks) ← from `/pm-brainstorm` and Render parity recheck
- [ ] **m916** — **BLOCKED (Release and verify an iOS and Android build containing t001, then establish when v0.3.1 and earlier can stop using the existing compatibility behavior; t001 is done; `/unblock w35`)** — [Require ownerId on public REST log queries and live tails](blocked/m916/README.md) (7 tasks)
- [x] **m932** — [A cron run whose image can't be pulled fails within minutes with Image Pull Failed](done/m932/README.md) (8 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (cron jobs)
- [x] **m933** — [bex's own node scale-down and drains no longer kill cron runs or blame the customer](done/m933/README.md) (6 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (cron jobs)
- [x] **m934** — [Cron run duration and billing start when the command starts](done/m934/README.md) (8 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (cron jobs)
- [x] **m935** — [Cron dashboard: Render's Command, Docker Command and Schedule fields, and Render's cron Logs](done/m935/README.md) (8 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (cron jobs)
- [x] **m936** — [Cron job ids use Render's `crn-` prefix](done/m936/README.md) (9 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (cron jobs)
- [x] **m1087** — [`deployMode: deploy_only` redeploys the last successful build on any service, as Render's API does](done/m1087/README.md) (7 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks)
- [x] **m1080** — [A rollback runs on the current native runtime, as Render's does](done/m1080/README.md) (8 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks)
- [x] **m1081** — [Changing Root Directory opens Render's Verify Settings dialog and saves its fields together](done/m1081/README.md) (8 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks)
- [x] **m1082** — [Manual Deploy asks "Cancel in-progress deploy?" under Override and offers Render's items per service type](done/m1082/README.md) (8 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks)
- [x] **m1083** — [The service header shows Render's Auto-Deploy disabled banner with its reason](done/m1083/README.md) (7 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks)
- [x] **m1084** — [A service's linked environment groups show read-only variable and file tables with Show secret, Copy value and View secret file, as Render's do](done/m1084/README.md) (8 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (environment variables & secret files)
- [x] **m1085** — [The Environment page edits variables and secret files on their own cards, as Render's does](done/m1085/README.md) (8 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (environment variables & secret files)
- [x] **m1086** — [Environment group pages read and behave as Render's: delete, move and clone dialogs, linked services, list search and Move group](done/m1086/README.md) (9 tasks) ← from `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (environment variables & secret files)
- [ ] **m1117** — [Project Render's default `dockerfilePath` on GraphQL `Service` and restore required Docker fields in Verify Settings](m1117/README.md) (6 tasks) ← from `/recap-fix-by-the-way` 2026-12-14
- [ ] **m1118** — [Speed up backend `ship-gates.sh` via parallel non-dep packages and rebase-resilient caching](m1118/README.md) (5 tasks) ← from `/recap-fix-by-the-way` 2026-12-14
