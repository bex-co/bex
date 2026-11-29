import { cn } from "@/common/lib/utils/utils";

/**
 * Shared layout classes for the Free-plan "Upgrade your instance" link, reused
 * by its pending placeholder so both measure the same box (w3/133).
 */
export const DATASTORE_UPGRADE_LINK_BASE_CLASS =
  "inline-flex shrink-0 items-center gap-1 text-sm font-medium whitespace-nowrap";

/**
 * Highlight link with a forward arrow, matching Render's Free-plan "Upgrade
 * your instance" link beside the datastore plan badge (w3/133). The `::after`
 * extends the hit area to 44 px without growing the 28 px title line.
 */
export const DATASTORE_UPGRADE_LINK_CLASS = cn(
  DATASTORE_UPGRADE_LINK_BASE_CLASS,
  "text-primary relative rounded-sm underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring after:absolute after:-inset-x-1 after:-inset-y-3 after:content-['']",
);

/**
 * Whether a datastore is on a Free plan: matches Render's name test
 * (`freeTierPlans-PE7Ufc9i.js`, w3/133) and bex's stable `"free"` plan id so
 * the header knows before the plan catalogue answers.
 */
export function isFreeDatastorePlan(
  plan: string | null | undefined,
  catalogName?: string | null,
): boolean {
  return (
    plan?.trim().toLowerCase() === "free" ||
    catalogName?.trim().toLowerCase() === "free"
  );
}
