# w35 · m825 — Save-only compute plan & `RunningTier()` parity for persistent disks, billable resizes, and snapshot pods

**Worker:** worker35 **Goal:** Align persistent-disk attachment eligibility, billable size increases, operator backup/restore pod scheduling, and dashboard disk creation gating with Render's save-only compute plan (`RunningTier()`) and billing rules. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                               | est | depends_on       |
| ---- | ----------------------------------------------------------------------------------------------------------------------------------- | --- | ---------------- |
| t001 | Gate `validateDisk` on `a.RunningTier()` so save-only Free-to-paid services cannot attach disks before deploy — **DONE**            | 35m | —                |
| t002 | Require `RequirePlanBilling` on `UpdateDisk` size increases while keeping non-billable renames/remounts on `RequireBillingMutation` — **DONE** | 35m | —                |
| t003 | Schedule operator disk backup and restore Jobs using `app.RunningTier()` serving pool — **DONE**                                    | 40m | —                |
| t004 | Gate dashboard Disk tab creation on `runningPlan`, `numInstances > 1`, and `autoscaling.enabled` — **DONE**                         | 40m | t001             |
| t005 | Render parity — **DONE**                                                                                                            | 20m | t002, t003, t004 |
| t006 | Simplify — **DONE**                                                                                                                 | 20m | t005             |
| t007 | Test coverage — **DONE**                                                                                                            | 30m | t005             |
| t008 | Closeout — **DONE**                                                                                                                 | 15m | t006, t007       |

## Definition of done

- `validateDisk` uses `a.RunningTier()` so a Free-running service with an undeployed paid `Spec.Tier` refuses `AddDisk` until deployed, while initial service creation (`CreateApp` / Blueprint / `dryRun=true` where `Status.ServedTier == ""`) continues validating against `Spec.Tier`.
- `UpdateDisk` enforces `RequirePlanBilling` (requiring a payment method on file) whenever `sizeGB` increases (`*sizeGB > disk.SizeGB`), while non-billable `name`/`mountPath` updates remain on `RequireBillingMutation`.
- Operator disk backup (`disk_backup.go`) and restore Jobs tolerate and schedule on `tiers.Compute.ServingPool(app.RunningTier())` instead of `app.Spec.Tier`, so a dedicated-pool service with a save-only pool change does not strand nightly backup or restore Jobs `Pending`.
- Dashboard Disk tab (`services.$serviceId.disk.tsx` / `DiskSection`) gates disk creation using `service.runningPlan ?? service.plan`, `numInstances > 1`, and `autoscaling.enabled` with localized guidance across all 8 locales.
- Backend, operator, and dashboard test suites pass with regression tests covering every case.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Persistent Disks & Snapshots Render parity) 2026-12-06; follows `w6/m795` (save-only compute plan / `RunningTier()`).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and billing/scheduling integrity across compute plan transitions.
- **Expected outcome:** Persistent disks behave consistently with save-only compute plans across API, billing enforcement, Kubernetes Job scheduling, and Dashboard UI.
- **Why now:** Save-only plan updates (`w6/m795`) already shipped for compute, leaving persistent disks as a live mismatch where Free-running services can attach disks early, unpaid workspaces can grow disk GB without a payment method, and backup Jobs strand `Pending` on save-only pool changes.
- **Render parity task:** Included (`t005`) because this milestone changes customer-facing API validation, billing enforcement, and Dashboard gating.

## Status 2026-12-07: `t003` landed (`b28853b5c6`); `t001`/`t002`/`t004`–`t007` complete and gated green, parked on `origin/main` push races

- **Landed on `origin/main`:**
  - `b28853b5c6` (`t003`): `lego/operator/internal/controller/disk_backup.go`, `serving_pool_test.go`, `disk_envtest_test.go` — backup CronJobs and restore Jobs now tolerate `tiers.Compute.ServingPool(app.RunningTier())` (`make test lint` passed, 0 lint issues).
- **Verified and preserved in git stash `loopx/w35/m825` in `/home/tp/projects/bex-w35` (16 files):**
  - Backend (`t001`, `t002`): `lego/backend/internal/apps/disks.go`, `disks_test.go` — `validateDisk` gates on both `Spec.Tier` and `App.RunningTier()`, `UpdateDisk` gates size increases (`*sizeGB > disk.SizeGB`) on `RequireBillingFor(ctx, tenantID, true)` while keeping renames/remounts/no-ops on `RequireBillingMutation`. Passed `go test ./internal/apps/... ./internal/api/...`, `make lint` (0 issues), and 9 consecutive `bash scripts/ship-gates.sh origin/main` real-DB runs.
  - Dashboard (`t004`, `t006`): `dashboard/src/features/services/lib/disk.ts`, `disk.test.ts`, `disk-section.tsx`, `disk-section.test.tsx`, `dashboard/src/routes/services.$serviceId.disk.tsx`, `datastore-metrics-range.test.tsx`, and all 8 locale files under `dashboard/src/features/services/locales/`. Passed `yarn lint`, full `yarn test`, and 3 `bash scripts/ship-gates.sh origin/main` runs.
- **Why parked:** 12 consecutive pushes (`fetch first` / non-fast-forward) lost the push race on `origin/main` while the 9m backend real-DB gate or 6m dashboard gate ran (same gate as `w34-routine/026`, `w34-routine/028`, `w3-routine/197`, `w6/238`, and `w2/m813`).
- **To resume and land:**
  1. In `/home/tp/projects/bex-w35`, run `git pull --rebase origin main`, then `git stash pop` the `loopx/w35/m825` stash (16 files).
  2. Close `w35/m825`: mark `t001`, `t002`, `t004`–`t008` `status: done`, move them into `done/`, move `blocked/m825/` to `done/m825/`, check `- [x]` in `.pm/w35/README.md`.
  3. Commit (optionally backend first, then dashboard + board closeout), run `bash scripts/ship-gates.sh origin/main`, and `git push origin main`.

## Unblock 2026-12-13 (`/pm unblock w35/m825`)

- **Affected IDs:** `w35/m825` (`t001`, `t002`, `t004`–`t008`; `t003` already landed in `b28853b5c6`).
- **Source:** Verified evidence — commit `d7d6e81843` (`chore(land): cache heavy ship-gate suites across clean rebases and gate before pull`) is on `main` (checked at `6d5dcc3d08`), so heavy ship-gate suites cache their input-tree verdicts across clean rebases and `/land` gates before pulling.
- **Chosen behavior & scope:** Apply and reconcile the 16 stashed files from `loopx/w35/m825` onto current `main`, settle the `apps.validateDisk` entry in `lego/backend/internal/core/saved_plan_reads_test.go` added by `w5/213`, reconcile `ServiceDiskTab` in `dashboard/src/routes/services.$serviceId.disk.tsx` with `w4/840` and `useServer().autoscaling`, verify backend/operator/dashboard suites and Render parity/simplify/coverage closing tasks, and close out `w35/m825` into `done/m825/`.
- **Remaining gates:** None.

## Closeout 2026-12-13

- **Backend (`t001`, `t002`, landed in `31e8058ab3`):** `validateDisk` (`lego/backend/internal/apps/disks.go`) checks both `!core.PaidPlan(a.Spec.Tier)` and `a.RunningTier()` so Free-running services with a save-only paid upgrade refuse `AddDisk` until deployed, paid services with a save-only Free downgrade cannot attach disks, and initial paid creates (`Status.ServedTier == ""`) keep working across REST, GraphQL, MCP, and Blueprints. `UpdateDisk` enforces `RequireBillingFor(ctx, tenantID, true)` whenever `*sizeGB > disk.SizeGB` while keeping non-billable renames, remounts, and no-ops on `RequireBillingMutation`. Settled `apps.validateDisk` in `lego/backend/internal/core/saved_plan_reads_test.go` (`w5/213`).
- **Operator (`t003`):** Already landed in `b28853b5c6` (`lego/operator/internal/controller/disk_backup.go`), re-verified via `go test ./internal/controller/... -run 'Disk|ServingPool'` and workspace `make lint` (0 issues).
- **Dashboard (`t004`, `t006`, `t007`):** `opensDiskUpgradeDialog` and `diskAttachIneligibleReason` (`dashboard/src/features/services/lib/disk.ts`) gate `DiskSection` and `ServiceDiskPending` on `runningPlan`, `plan`, `numInstances > 1`, and `autoscaling.enabled` across all 8 locales. `ServiceDiskTab` (`dashboard/src/routes/services.$serviceId.disk.tsx`) reads `autoscaling?.enabled` directly from `useServer(serviceId)` without an extra GraphQL query. Added unit, component, and route tests (`disk.test.ts`, `disk-section.test.tsx`, `services.$serviceId.disk.test.tsx`).
- **Verified:** `go test ./internal/core/... ./internal/apps/... ./internal/api/...`, `make lint` (0 issues), `go test ./internal/controller/... -run 'Disk|ServingPool'`, `yarn lint`, targeted Vitest suites (`disk.test.ts`, `disk-section.test.tsx`, `services.$serviceId.disk.test.tsx`, `datastore-metrics-range.test.tsx`, `services.$serviceId.subpaths.test.tsx`, `src/i18n/`), and `scripts/ship-gates.sh origin/main`.
