import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { UpdateServicePlanDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  isFreeInstanceHoursExhausted,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import { usePaymentRequiredGate } from "@/features/usage/context/payment-required-context";
import { isPaymentOnboardingCancelled } from "@/features/usage/context/payment-required-error";

/**
 * Outcome of `updateServicePlan` (w3/132): `ok` with the deploy it opened
 * (`null` when it opened none; a success toast says so), otherwise `error` is
 * the message the plan review shows in place, absent when the user closed the
 * payment-method step themselves.
 */
export type UpdatePlanOutcome =
  | { ok: true; deployId: string | null }
  | { ok: false; error?: string };

export interface UseUpdatePlanResult {
  updatePlan: (
    id: string,
    plan: string,
    displayName: string,
  ) => Promise<UpdatePlanOutcome>;
  busy: boolean;
}

/**
 * Wires the plan picker's confirm action to bex-api's `updateServicePlan`
 * (w1/m8). The mutation itself is synchronous (it patches spec.tier and
 * returns immediately); the pod resize/rollout happens after, same as
 * suspend/restart — the toast says so rather than implying an instant apply.
 */
export function useUpdatePlan(): UseUpdatePlanResult {
  const { t } = useTranslations();
  const [mutate] = useMutation(UpdateServicePlanDocument);
  const [busy, setBusy] = useState(false);
  const paymentGate = usePaymentRequiredGate();

  const updatePlan = useCallback(
    async (
      id: string,
      plan: string,
      displayName: string,
    ): Promise<UpdatePlanOutcome> => {
      setBusy(true);
      try {
        const result = await paymentGate.run(() =>
          mutate({ variables: { id, plan } }),
        );
        toast.success(t("services.planPickerSuccess", { name: displayName }));
        return {
          ok: true,
          deployId: result?.data?.updateServicePlan?.latestDeployId ?? null,
        };
      } catch (error) {
        if (isPaymentOnboardingCancelled(error)) return { ok: false };
        // A move onto Free with the month's Free instance hours spent reads
        // as the create page's refusal, Render's sentence (w4/m725).
        return {
          ok: false,
          error: isFreeInstanceHoursExhausted(error)
            ? t("services.freeInstanceHoursExhausted")
            : mutationErrorMessage(error, t("services.planPickerError")),
        };
      } finally {
        setBusy(false);
      }
    },
    [mutate, paymentGate, t],
  );

  return { updatePlan, busy };
}
