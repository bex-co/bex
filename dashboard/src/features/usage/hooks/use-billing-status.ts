import { useEffect, useState } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { skipPollWhenHidden } from "@/common/lib/polling";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { BillingReadinessDocument } from "@/graphql/definitions";
import { BillingStatus } from "@/graphql/schema-types";
import {
  BILLING_CONFIRM_POLL_MS,
  useBillingConfirmPoll,
} from "./use-billing-confirm-poll";
import { useBillingOnboarding } from "./use-billing-onboarding";
import { useCardWait } from "./use-card-wait";
import { createCheckoutSession } from "../lib/billing-sessions";

export interface UseBillingStatusResult {
  /**
   * Render's `owner.billingStatus` as a paid plan change's own billing gate
   * answers it (bex-api readiness `billingStatus`, w37/068): anything but
   * ACTIVE refuses the upgrade. Null while it is unknown: loading, a failed
   * read, a role that cannot view billing, or UNKNOWN, a check bex-api could
   * not answer, which is no reason to ask for a card.
   */
  status: BillingStatus | null;
  /** Add card: the hosted Checkout the payment-required dialog opens, in a
   *  new tab, after which the status is read every 2 s until the card binds. */
  addCard: () => void;
  addingCard: boolean;
  /** Why Add card is held (the role, or the wait after a removed card);
   *  undefined when the user can add one now. */
  addCardReason: string | undefined;
}

/**
 * The workspace's billing status and the way to add a card, for a page that
 * asks for one before an upgrade, as Render's database Plan page does.
 */
export function useBillingStatus(): UseBillingStatusResult {
  const { currentWorkspaceId } = useWorkspace();
  const { canViewBilling } = useCapabilities();
  const { reason: roleReason } = useCapabilityGate("canManageBilling");
  const confirm = useBillingConfirmPoll();
  // The last answer was ACTIVE: the card is bound, so the read stops.
  const [bound, setBound] = useState(false);
  const { data } = useKeptAnswer(
    useQuery(BillingReadinessDocument, {
      variables: { workspaceId: currentWorkspaceId ?? "" },
      skip: currentWorkspaceId == null || !canViewBilling,
      fetchPolicy: "cache-and-network",
      // Read again only while a card is binding (useBillingConfirmPoll's
      // window after Add card, until it binds), never at the baseline: each
      // read waits on Stripe (w22/101).
      pollInterval:
        confirm.pollInterval === BILLING_CONFIRM_POLL_MS && !bound
          ? BILLING_CONFIRM_POLL_MS
          : 0,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );
  const checkout = useBillingOnboarding({
    active: false,
    checkoutTarget: "new-tab",
  });
  const readiness = data?.workspaceBillingReadiness;
  const cardWait = useCardWait({
    paymentMethodLockedUntil: readiness?.paymentMethodLockedUntil ?? "",
  });
  const answer = readiness?.billingStatus ?? null;
  const active = answer === BillingStatus.Active;
  if (bound !== active) setBound(active);
  const status = answer === BillingStatus.Unknown ? null : answer;
  // Add card comes with a status that refuses the upgrade.
  const offersCard = status !== null && status !== BillingStatus.Active;
  useEffect(() => {
    if (offersCard) createCheckoutSession.preload();
  }, [offersCard]);
  return {
    status,
    addCard: () => {
      confirm.startConfirming();
      void checkout.openCheckout();
    },
    addingCard: checkout.checkoutBusy,
    addCardReason: roleReason ?? cardWait,
  };
}
