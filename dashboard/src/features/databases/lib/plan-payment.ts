import { BillingStatus } from "@/graphql/schema-types";
import { freeExpiryState } from "@/features/databases/lib/expiry";
import { isSuspended } from "@/features/databases/lib/status";
import type { DatabaseDetailView } from "@/features/databases/types";

/** Render's payment-method warning on a database's Plan page. */
export interface PlanPaymentNotice {
  /** The workspace's card is not valid (Render's SUSPENDED billing, bex's
   *  dunning hold): Update, where a workspace without a card reads Add. */
  update: boolean;
  /** Billing alone holds the database's suspension, so it stays suspended
   *  until the card is valid; otherwise an upgrade is what the card is for. */
  heldByBilling: boolean;
}

/**
 * Render's payment-method warning in the Free note's place on a database's
 * Plan page (`eT` in its dashboard bundle, read 2026-12-28 for w37/068). It is
 * shown to a user who may change the plan while the workspace's billing
 * refuses a paid upgrade (`billingStatus` known and not ACTIVE: bex-api's own
 * plan gate, so never while it would accept one), and only when the database
 * is suspended or the workspace's card is not valid.
 *
 * A suspension an upgrade does not lift (its owner's, the operator's) locks
 * Render's plan list and shows no warning, unless billing alone holds it. bex
 * reports one `billing` suspender for two holds: billing enforcement, which
 * the card ends, and an expired free database, which an upgrade resumes, as
 * Render's free-tier suspenders are.
 */
export function planPaymentNotice({
  database,
  billingStatus,
  mayEdit,
  now,
}: {
  database: DatabaseDetailView;
  billingStatus: BillingStatus | null;
  mayEdit: boolean;
  now: number;
}): PlanPaymentNotice | null {
  if (!mayEdit || billingStatus == null) return null;
  if (billingStatus === BillingStatus.Active) return null;
  const update = billingStatus === BillingStatus.Suspended;
  if (!isSuspended(database))
    return update ? { update, heldByBilling: false } : null;
  if (!database.billingSuspended) return null;
  const expired = freeExpiryState(database.expiresAt, now) === "expired";
  return { update, heldByBilling: !expired };
}
