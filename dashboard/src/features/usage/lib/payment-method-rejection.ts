import { PaymentMethodRejection } from "@/graphql/schema-types";

const REJECTION_KEYS = {
  [PaymentMethodRejection.PrepaidCard]: "usage.paymentMethodRejectedPrepaid",
  [PaymentMethodRejection.UnpaidBalance]:
    "usage.paymentMethodRejectedUnpaidBalance",
} as const;

/** The same refusals while the workspace keeps an older payment method, where
 *  "this card" would read as the one on file. */
const REJECTION_KEPT_KEYS = {
  [PaymentMethodRejection.PrepaidCard]:
    "usage.paymentMethodRejectedPrepaidKept",
  [PaymentMethodRejection.UnpaidBalance]:
    "usage.paymentMethodRejectedUnpaidBalanceKept",
} as const;

/**
 * The copy key for why a card was refused at binding (ADR091 D10.5–D10.6).
 * Takes billing readiness's PaymentMethodRejection enum, or the lower-case
 * `reason` a PAYMENT_METHOD_REJECTED error carries; null for none or a reason
 * this build does not know. `kept` is whether the workspace still has a payment
 * method on file.
 */
export function paymentMethodRejectionKey(
  reason: string | null | undefined,
  kept = false,
):
  | (typeof REJECTION_KEYS | typeof REJECTION_KEPT_KEYS)[PaymentMethodRejection]
  | null {
  const normalized = (reason ?? "").toUpperCase();
  return normalized in REJECTION_KEYS
    ? (kept ? REJECTION_KEPT_KEYS : REJECTION_KEYS)[
        normalized as PaymentMethodRejection
      ]
    : null;
}
