import { shownName } from "@/common/lib/utils/shown-name";
import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { UpdateServicePlanDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  isFreeInstanceHoursExhausted,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import { deployToOpen } from "@/features/services/hooks/use-open-started-deploy";
import { usePaymentRequiredGate } from "@/features/usage/context/payment-required-context";
import { isPaymentOnboardingCancelled } from "@/features/usage/context/payment-required-error";

/**
 * Outcome of `updateServicePlan` (w3/132): `ok` with the deploy to open
 * (`null` when it started none, or one that waits; a toast says so), otherwise `error` is
 * the message the plan review shows in place, absent when the user closed the
 * payment-method step themselves.
 */
export type UpdatePlanOutcome =
  { ok: true; deployId: string | null } | { ok: false; error?: string };

export interface UseUpdatePlanResult {
  updatePlan: (
    id: string,
    plan: string,
    displayName: string,
    /**
     * Open the service's Events. With it, a change whose deploy waits for the
     * one in progress shows Render's info toast "Deploy will start after the
     * current deploy completes." with this as its link (w7/m1098).
     */
    onViewEvents?: () => void,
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
      onViewEvents?: () => void,
    ): Promise<UpdatePlanOutcome> => {
      setBusy(true);
      try {
        const result = await paymentGate.run(() =>
          mutate({ variables: { id, plan } }),
        );
        const saved = result?.data?.updateServicePlan;
        if (saved?.latestDeployWaits && onViewEvents) {
          toast.info(t("services.deployQueuedToast"), {
            action: {
              label: t("services.deployQueuedViewEvents"),
              onClick: onViewEvents,
            },
          });
        } else {
          toast.success(
            t("services.planPickerSuccess", {
              name: shownName(displayName, id),
            }),
          );
        }
        return { ok: true, deployId: deployToOpen(saved) };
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
