import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { SetRuntimeDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { useAskForProtectedConfirmation } from "@/common/providers/protected-retry-context";
import {
  ProtectedConfirmationDismissed,
  withProtectedRetry,
} from "@/features/services/lib/protected-confirmation";

/** The build and start commands a native runtime is saved with. */
export interface RuntimeCommands {
  buildCommand: string;
  startCommand: string;
}

export interface UseRuntimeResult {
  setRuntime: (
    id: string,
    runtime: string,
    commands?: RuntimeCommands,
  ) => Promise<boolean>;
  saving: boolean;
}

/**
 * Wires the Settings Runtime section to bex-api's `setRuntime` (Render's
 * runtime change), which rebuilds and redeploys the service. The mutation
 * returns the Service's `runtime` and `builder`, which Apollo merges into the
 * cached `server` document, so the page re-reads both on success. A native
 * runtime's build and start commands, which Render's runtime change asks for,
 * go in the same write (w33/028). A refusal (a native runtime without a start
 * command, an image-backed service) toasts the server's message.
 */
export function useRuntime(): UseRuntimeResult {
  const { t } = useTranslations();
  const [mutate] = useMutation(SetRuntimeDocument);
  const [saving, setSaving] = useState(false);
  const askForConfirmation = useAskForProtectedConfirmation();

  const setRuntime = useCallback(
    async (id: string, runtime: string, commands?: RuntimeCommands) => {
      setSaving(true);
      try {
        await withProtectedRetry(askForConfirmation, (confirm) =>
          mutate({ variables: { id, runtime, ...commands, confirm } }),
        );
        toast.success(t("services.runtimeSaved"));
        return true;
      } catch (err) {
        if (err instanceof ProtectedConfirmationDismissed) return false;
        toast.error(mutationErrorMessage(err, t("services.runtimeError")));
        return false;
      } finally {
        setSaving(false);
      }
    },
    [mutate, t, askForConfirmation],
  );

  return { setRuntime, saving };
}
