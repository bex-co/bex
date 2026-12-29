import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import type { TypedDocumentNode } from "@graphql-typed-document-node/core";
import { toast } from "sonner";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import {
  deployToOpen,
  savedKey,
  useOpenStartedDeploy,
  type SavedKeys,
  type StartedDeploy,
} from "@/features/services/hooks/use-open-started-deploy";
import { useAskForProtectedConfirmation } from "@/common/providers/protected-retry-context";
import {
  ProtectedConfirmationDismissed,
  withProtectedRetry,
} from "@/features/services/lib/protected-confirmation";

/**
 * The shape every single-field service setting shares: fire one mutation, toast
 * the outcome either way, expose a `busy` flag while it is in flight, and
 * resolve true only on success.
 *
 * Each setting still gets its own named hook — the name and its doc comment are
 * what a reader looks for — but the body lives here once instead of being
 * retyped per field, which is how the toast keys and the `finally { setBusy }`
 * discipline stay identical across the Settings surface.
 *
 * Settings whose messaging is conditional (auto-deploy's on/off wording,
 * maintenance mode, a cleared-vs-set credential) deliberately keep their own
 * bodies: forcing them through here would mean passing a key-picking callback,
 * which is longer than the code it replaces.
 *
 * `keys.error` is the fallback, not the message: when the server refused with a
 * reason of its own ("healthCheckPath must start with /") that reason is what
 * the user sees, since it is the only thing that says what to fix (w6/037; see
 * `mutationErrorMessage` for when the generic copy applies).
 */
export function useFieldMutation<
  TData,
  TVariables extends Record<string, unknown>,
  TArgs extends unknown[],
>(
  document: TypedDocumentNode<TData, TVariables>,
  toVariables: (...args: TArgs) => TVariables,
  keys: SavedKeys & { error: string },
  /**
   * The service the save answers, for a setting whose save opens the deploy it
   * started, as on Render. Left out, the page stays where it is.
   */
  opensDeployOf?: (
    data: TData,
  ) => (StartedDeploy & { id?: string | null }) | null | undefined,
  /** Open that deploy even after the owner left the page (useOpenStartedDeploy). */
  opensFromAnyPage = false,
): {
  run: (...args: TArgs) => Promise<boolean>;
  busy: boolean;
  /** The server's own refusal from the last failed run (w4/406), else null. */
  lastError: string | null;
} {
  const { t } = useTranslations();
  const [mutate] = useMutation(document);
  const [busy, setBusy] = useState(false);
  const [lastError, setLastError] = useState<string | null>(null);
  const askForConfirmation = useAskForProtectedConfirmation();
  const deployOpener = useOpenStartedDeploy();

  const run = useCallback(
    async (...args: TArgs) => {
      const variables = toVariables(...args);
      setBusy(true);
      setLastError(null);
      const openDeploy = deployOpener(opensFromAnyPage);
      try {
        // w4/m126: a protected environment now guards the settings that
        // repoint a service or redefine how it is built and started, and it
        // answers with the phrase that clears the refusal. withProtectedRetry
        // asks for that exact phrase and retries once; the dashboard never
        // rebuilds it (ADR032), so a verb-word change in bex-api cannot
        // desynchronize the dialog.
        const result = await withProtectedRetry(askForConfirmation, (confirm) =>
          mutate({ variables: { ...variables, confirm } }),
        );
        const saved = result?.data && opensDeployOf?.(result.data);
        toast.success(t(savedKey(keys, saved)));
        if (saved?.id) openDeploy(saved.id, deployToOpen(saved));
        return true;
      } catch (err) {
        if (err instanceof ProtectedConfirmationDismissed) return false;
        const message = mutationErrorMessage(err, t(keys.error));
        setLastError(message);
        toast.error(message);
        return false;
      } finally {
        setBusy(false);
      }
    },
    // toVariables, keys, opensDeployOf and opensFromAnyPage must stay stable
    // for the life of the mount: they are call-site literals, or (the Deploy
    // card's command) fixed by a command kind that cannot change while the
    // card is mounted.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [mutate, t, askForConfirmation, deployOpener],
  );

  return { run, busy, lastError };
}
