import type { en } from "@/i18n";
import { diskEligibleType } from "@/features/services/lib/disk";

/**
 * Render's upgrade dialog on a Free service (w1/m693,
 * docs/render-artifacts/shell-page.md § Free plan): its Shell and Disk tabs
 * open "Enable Shell Access" / "Enable Disk Access" instead of their pages,
 * and the sidebar marks both items with an upgrade badge. Presentation only:
 * bex-api refuses a Free service's shell ticket and disk whatever the
 * dashboard shows.
 */

/** What a tab's shape is decided from: the service, null until it loads. */
type UpgradeService =
  { type?: string | null; plan?: string | null } | null | undefined;

/**
 * Whether the service's Shell and Disk tabs open the upgrade dialog: a web
 * service, private service or background worker on the Free plan (Render's
 * `freeTierPlans`). Suspended or not: Render checks the plan before whether
 * the service runs. False while the type or the plan is unknown, so nothing
 * draws a dialog the page may not have.
 */
export function opensUpgradeDialog(service: UpgradeService): boolean {
  // The types a disk and a shell are for, so a static site or a cron job,
  // which no plan gives either, keeps its own explanation.
  return (
    service?.plan === "free" &&
    service.type != null &&
    diskEligibleType(service.type)
  );
}

/** The two tabs the dialog stands in for, with their own words. */
export type UpgradeFeature = "shell" | "disk";

export const UPGRADE_FEATURE_COPY = {
  shell: {
    title: "services.upgradeShellTitle",
    unsupported: "services.upgradeShellUnsupported",
  },
  disk: {
    title: "services.upgradeDiskTitle",
    unsupported: "services.upgradeDiskUnsupported",
  },
} as const satisfies Record<
  UpgradeFeature,
  { title: keyof typeof en; unsupported: keyof typeof en }
>;

/**
 * What upgrading to Starter "also includes", in Render's order, leaving out
 * the lines bex's Starter does not add (shell-page.md § Free plan). Render's
 * "One-off jobs" is left out: one-off jobs are a `.pm/DO_NOT_DO.md` anti-goal,
 * so bex has none to offer on any plan (ADR018 records the divergence).
 */
export const UPGRADE_INCLUDES = [
  "services.upgradeIncludesZeroDowntime",
  "services.upgradeIncludesShell",
  "services.upgradeIncludesDisks",
  "services.upgradeIncludesScaling",
] as const satisfies readonly (keyof typeof en)[];

/** The plan the dialog names, as the plan catalog names it. */
export const UPGRADE_PLAN_NAME = "Starter";
