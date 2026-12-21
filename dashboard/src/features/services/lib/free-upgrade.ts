import type { en } from "@/i18n";
import { diskEligibleType } from "@/features/services/lib/disk";
import { runningPlanOf } from "@/features/services/lib/instance-type";

/**
 * Render's upgrade dialog on a Free service (w1/m693,
 * docs/render-artifacts/shell-page.md § Free plan): its Shell and Disk tabs
 * open "Enable Shell Access" / "Enable Disk Access" instead of their pages,
 * and its One-Off Jobs tab (w6/m999) opens "Enable One-Off Jobs" over its
 * list. The sidebar marks all three items with an upgrade badge. Presentation only:
 * bex-api refuses a Free service's shell ticket and disk whatever the
 * dashboard shows.
 */

/** What a tab's shape is decided from: the service, null until it loads. */
type UpgradeService =
  | { type?: string | null; plan?: string | null }
  | null
  | undefined;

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

/**
 * Whether the Shell tab opens the upgrade dialog, and the sidebar marks Shell:
 * opensUpgradeDialog on the plan the instances run (`runningPlanOf`), as
 * bex-api's shell and SSH gates judge it (w5/m928). A Free service with a
 * paid plan saved for its next deploy still runs Free, so it still opens the
 * dialog; a paid service with Free saved keeps its shell until that deploy.
 */
export function opensShellUpgradeDialog(
  service:
    | (NonNullable<UpgradeService> & { runningPlan?: string | null })
    | null
    | undefined,
): boolean {
  return opensUpgradeDialog(
    service && { type: service.type, plan: runningPlanOf(service) },
  );
}

/** The three tabs the dialog stands in for, with their own words. */
export type UpgradeFeature = "shell" | "disk" | "jobs";

export const UPGRADE_FEATURE_COPY = {
  shell: {
    title: "services.upgradeShellTitle",
    unsupported: "services.upgradeShellUnsupported",
  },
  disk: {
    title: "services.upgradeDiskTitle",
    unsupported: "services.upgradeDiskUnsupported",
  },
  jobs: {
    title: "services.upgradeJobsTitle",
    unsupported: "services.upgradeJobsUnsupported",
  },
} as const satisfies Record<
  UpgradeFeature,
  { title: keyof typeof en; unsupported: keyof typeof en }
>;

/**
 * What upgrading to Starter "also includes", in Render's order (shell-page.md
 * § Free plan). One-off jobs came with w6/m999, so the list is Render's whole.
 */
export const UPGRADE_INCLUDES = [
  "services.upgradeIncludesZeroDowntime",
  "services.upgradeIncludesShell",
  "services.upgradeIncludesDisks",
  "services.upgradeIncludesJobs",
  "services.upgradeIncludesScaling",
] as const satisfies readonly (keyof typeof en)[];

/** The plan the dialog names, as the plan catalog names it. */
export const UPGRADE_PLAN_NAME = "Starter";
