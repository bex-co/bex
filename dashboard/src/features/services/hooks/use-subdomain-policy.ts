import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { SetSubdomainPolicyDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { useAskForProtectedConfirmation } from "@/common/providers/protected-retry-context";
import {
  ProtectedConfirmationDismissed,
  withProtectedRetry,
} from "@/features/services/lib/protected-confirmation";

export interface UseSubdomainPolicyResult {
  /** `name` is the service name the success toast reads out. */
  setSubdomainPolicy: (
    id: string,
    policy: string,
    name: string,
  ) => Promise<boolean>;
  busy: boolean;
  /** The reason the last attempt failed (the server's own, else Render's line), else null. */
  error: string | null;
}

/**
 * Wires the Settings Custom Domains platform-subdomain toggle to bex-api's
 * `setSubdomainPolicy` (w7/m31) — Render's renderSubdomainPolicy field
 * (enabled | disabled). As on Render (w4/844) success toasts name the state and
 * the service, and a failure is returned as `error` for an inline message under
 * the switch rather than toasted.
 */
export function useSubdomainPolicy(): UseSubdomainPolicyResult {
  const { t } = useTranslations();
  const [mutate] = useMutation(SetSubdomainPolicyDocument);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const askForConfirmation = useAskForProtectedConfirmation();

  const setSubdomainPolicy = useCallback(
    async (id: string, policy: string, name: string) => {
      const enabling = policy === "enabled";
      setBusy(true);
      setError(null);
      try {
        await withProtectedRetry(askForConfirmation, (confirm) =>
          // `confirm` is the protected-environment phrase, absent from the typed
          // variables the way useFieldMutation also adds it.
          mutate({
            variables: { id, policy, confirm } as {
              id: string;
              policy: string;
            },
          }),
        );
        toast.success(
          t(
            enabling
              ? "services.subdomainPolicyEnabled"
              : "services.subdomainPolicyDisabled",
            { name },
          ),
        );
        return true;
      } catch (err) {
        if (err instanceof ProtectedConfirmationDismissed) return false;
        setError(
          mutationErrorMessage(
            err,
            t(
              enabling
                ? "services.subdomainPolicyEnableError"
                : "services.subdomainPolicyDisableError",
            ),
          ),
        );
        return false;
      } finally {
        setBusy(false);
      }
    },
    [mutate, t, askForConfirmation],
  );

  return { setSubdomainPolicy, busy, error };
}
