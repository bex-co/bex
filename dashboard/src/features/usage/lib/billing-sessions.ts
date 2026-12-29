import { createDeferredMutation } from "@/common/apollo/deferred-mutation";

/** Stripe's hosted pages: Checkout, which binds a card, and the billing
 *  portal. The shell holds the payment-required dialog that opens them. */
export const createCheckoutSession = createDeferredMutation(() =>
  import("@/graphql/documents/CreateBillingCheckoutSessionDocument").then(
    (m) => m.CreateBillingCheckoutSessionDocument,
  ),
);
export const createPortalSession = createDeferredMutation(() =>
  import("@/graphql/documents/CreateBillingPortalSessionDocument").then(
    (m) => m.CreateBillingPortalSessionDocument,
  ),
);
