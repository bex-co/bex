/**
 * The receipt time of the capability answer behind a loaded `useCapabilities()`,
 * else null (w36/m1148). Every successful check renews it, a 25s poll that
 * confirms the same answer too, so a reader that must re-ask on each check
 * (a resource's action projection) subscribes here, and the many controls
 * that read only the answer re-render only when it changes.
 */
export { useCapabilityReceiptContext as useCapabilityReceipt } from "@/features/capabilities/context/capabilities-provider";
