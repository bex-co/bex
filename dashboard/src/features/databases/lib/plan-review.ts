/**
 * The arithmetic behind Render's plan review (w3/m674,
 * docs/render-artifacts/postgres-dashboard.md § Plan review): what a Postgres
 * database bills a month once a compute or storage change applies.
 *
 * Render's `WP`: billed instances are the primary, the high-availability
 * standby and every read replica; the standby and each replica cost the plan's
 * price; storage is the size times the per-GB rate times every billed
 * instance. bex meters the same way (ADR030: an HA standby meters like the
 * primary; ADR009: each replica's instance and volume are metered like the
 * primary's), and its prices come from bex-api's price sheet through the plan
 * catalogue: `monthlyUsd` and `storageMonthlyUsdPerGB`. Amounts are whole
 * cents, so the lines always add up to the total they show.
 */

import { parseUsd, usdToCents } from "@/common/lib/plan-list";
import type { DatabaseInstanceTypeView } from "@/features/databases/types";

export interface DatabaseReviewInput {
  /** The plan's monthly price from the catalogue ("19.00"; "" when unlisted). */
  planMonthlyUsd: string;
  /** One GB of one instance's storage a month on the plan ("0.21"). */
  storageMonthlyUsdPerGB: string;
  /** High availability is on (the spec's intent, as the bill follows it). */
  highAvailability: boolean;
  readReplicas: number;
  /** The storage the change leaves the database with, or null for no line (a Free plan's is included). */
  storageGB: number | null;
}

export interface DatabaseReviewPricing {
  /** The primary, the standby when HA is on, and every read replica. */
  billedInstances: number;
  /** null when the catalogue lists no price for the plan. */
  planCents: number | null;
  /** The standby, priced like the primary; 0 without HA. */
  highAvailabilityCents: number | null;
  /** Every read replica at the plan's price. */
  readReplicasCents: number | null;
  /** null when there is no Storage line or no rate. */
  storageCents: number | null;
  /** The sum of the lines; null when a priced line is unknown. */
  totalCents: number | null;
}

export function databaseReviewPricing({
  planMonthlyUsd,
  storageMonthlyUsdPerGB,
  highAvailability,
  readReplicas,
  storageGB,
}: DatabaseReviewInput): DatabaseReviewPricing {
  const billedInstances = 1 + (highAvailability ? 1 : 0) + readReplicas;
  const planCents = usdToCents(planMonthlyUsd);
  const highAvailabilityCents =
    planCents == null ? null : highAvailability ? planCents : 0;
  const readReplicasCents = planCents == null ? null : planCents * readReplicas;
  // The rate has three significant digits ("0.175" for a disk), so it is
  // carried in thousandths of a cent until the line is rounded once.
  const rate = parseUsd(storageMonthlyUsdPerGB, 100_000);
  const storageCents =
    storageGB == null || rate == null
      ? null
      : Math.round((storageGB * billedInstances * rate) / 1000);
  const storageMissing = storageGB != null && storageCents == null;
  const totalCents =
    planCents == null || storageMissing
      ? null
      : planCents +
        (highAvailabilityCents ?? 0) +
        (readReplicasCents ?? 0) +
        (storageCents ?? 0);
  return {
    billedInstances,
    planCents,
    highAvailabilityCents,
    readReplicasCents,
    storageCents,
    totalCents,
  };
}

/**
 * The storage a review prices on `plan`: the size given, whatever the plan (a
 * plan change never moves it, w3-routine/298), the plan's default when there is
 * none, or null when the plan includes its storage (Free) and so has no Storage
 * line.
 */
export function reviewStorageGB(
  plan: Pick<DatabaseInstanceTypeView, "storageGB" | "storageMonthlyUsdPerGB">,
  diskSizeGB: number | null,
): number | null {
  return usdToCents(plan.storageMonthlyUsdPerGB) === 0
    ? null
    : (diskSizeGB ?? plan.storageGB);
}

/** New Postgres's choices that set its price (w3-routine/286). */
export interface DatabaseCreateChoice {
  plan: DatabaseInstanceTypeView;
  /** The storage field's size, or null while it is empty and takes the plan's. */
  diskSizeGB: number | null;
  /** The plan refuses that size, so what it would cost is unknown. */
  storageInvalid: boolean;
  highAvailability: boolean;
}

export interface DatabaseCreatePricing
  extends DatabaseCreateChoice, DatabaseReviewPricing {
  /** The storage chosen, or null when the plan includes its own (Free). */
  storageGB: number | null;
  /** The storage field's own price: the size on one instance. */
  storageFieldCents: number | null;
  /** The High Availability switch's own price, on or off: the standby's plan.
   *  Undefined on a plan that cannot run one. */
  standbyCents: number | null | undefined;
}

/**
 * What New Postgres's form costs a month as it stands: the review of the
 * database it would create, and the price Render puts beside each control. A
 * control prices itself alone, so with high availability on the storage field
 * still names one instance's storage, and the Storage line bills it twice.
 */
export function databaseCreatePricing(
  choice: DatabaseCreateChoice,
): DatabaseCreatePricing {
  const { plan, diskSizeGB, storageInvalid } = choice;
  const storageGB = storageInvalid
    ? diskSizeGB
    : reviewStorageGB(plan, diskSizeGB);
  const review = (highAvailability: boolean) =>
    databaseReviewPricing({
      planMonthlyUsd: plan.monthlyUsd,
      // Without a rate the Storage line and the total are unknown.
      storageMonthlyUsdPerGB: storageInvalid ? "" : plan.storageMonthlyUsdPerGB,
      highAvailability,
      readReplicas: 0,
      storageGB,
    });
  return {
    ...choice,
    ...review(choice.highAvailability),
    storageGB,
    storageFieldCents: storageGB == null ? 0 : review(false).storageCents,
    standbyCents: plan.supportsHighAvailability
      ? review(true).highAvailabilityCents
      : undefined,
  };
}

/**
 * What turning high availability on adds a month (w6/m1093): the standby at
 * the plan's price and its own copy of the storage, as Render bills it ("Your
 * standby instance always has the same compute plan and storage as your
 * primary instance and is billed accordingly"). It is the review's total with
 * the standby less its total without, so the Enable HA dialog and the plan
 * review never disagree; null when either total is unknown.
 */
export function highAvailabilityAddedCents(
  input: Omit<DatabaseReviewInput, "highAvailability">,
): number | null {
  const on = databaseReviewPricing({ ...input, highAvailability: true });
  const off = databaseReviewPricing({ ...input, highAvailability: false });
  return on.totalCents == null || off.totalCents == null
    ? null
    : on.totalCents - off.totalCents;
}
