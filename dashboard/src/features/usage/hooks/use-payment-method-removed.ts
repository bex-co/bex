import { useQuery } from "@apollo/client/react";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { BillingReadinessDocument } from "@/graphql/definitions";

/**
 * Whether the workspace's last payment method was removed and none has bound
 * since: Render's `PAYMENT_METHOD_REMOVED`, which dims its paid-only strips
 * (w1/295). False for a workspace that never added one, and whenever the
 * answer is unknown: while it loads, after a failed read, and for a role that
 * cannot view billing, whose read bex-api would refuse.
 *
 * `cache-first`, as Render's strip reads it, on the query PaymentSetupGate and
 * the billing page share, so a page with several strips asks at most once.
 */
export function usePaymentMethodRemoved(): boolean {
  const { currentWorkspaceId } = useWorkspace();
  const { canViewBilling } = useCapabilities();
  const { data } = useQuery(BillingReadinessDocument, {
    variables: { workspaceId: currentWorkspaceId ?? "" },
    skip: currentWorkspaceId == null || !canViewBilling,
    fetchPolicy: "cache-first",
  });
  return data?.workspaceBillingReadiness?.paymentMethodRemoved === true;
}
