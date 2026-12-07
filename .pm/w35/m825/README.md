# w35 · m825 — Save-only compute plan & `RunningTier()` parity for persistent disks, billable resizes, and snapshot pods

**Worker:** worker35 **Goal:** Align persistent-disk attachment eligibility, billable size increases, operator backup/restore pod scheduling, and dashboard disk creation gating with Render's save-only compute plan (`RunningTier()`) and billing rules. **Status:** todo

## Tasks (in order)

| id   | title                                                                                                           | est | depends_on       |
| ---- | --------------------------------------------------------------------------------------------------------------- | --- | ---------------- |
| t001 | Gate `validateDisk` on `a.RunningTier()` so save-only Free-to-paid services cannot attach disks before deploy   | 35m | —                |
| t002 | Require `RequirePlanBilling` on `UpdateDisk` size increases while keeping non-billable renames/remounts on `RequireBillingMutation` | 35m | —                |
| t003 | Schedule operator disk backup and restore Jobs using `app.RunningTier()` serving pool                           | 40m | —                |
| t004 | Gate dashboard Disk tab creation on `runningPlan`, `numInstances > 1`, and `autoscaling.enabled`                | 40m | t001             |
| t005 | Render parity                                                                                                   | 20m | t002, t003, t004 |
| t006 | Simplify                                                                                                        | 20m | t005             |
| t007 | Test coverage                                                                                                   | 30m | t005             |
| t008 | Closeout                                                                                                        | 15m | t006, t007       |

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
