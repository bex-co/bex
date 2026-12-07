import { useState, type RefObject } from "react";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { MessageWithNodes } from "@/features/registry-credentials/components/registry-help";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";

/**
 * Render's Remove Credential dialog (WorkspaceSettings, w1/222): its question
 * with the name in code, its warning, Cancel and Remove Credential. It stays
 * open while the removal runs and closes once it lands; a refusal (bex-api
 * refuses a credential a service still uses) shows in the dialog, as Render's
 * error does.
 */
export function RemoveRegistryCredentialDialog({
  entry,
  removing,
  onRemove,
  onClose,
  returnFocusRef,
}: {
  entry: RegistryCredentialView;
  removing: boolean;
  /** Where the focus goes when it closes: the row's menu trigger. */
  returnFocusRef: RefObject<HTMLElement | null>;
  /** Resolves null once removed, else the reason. */
  onRemove: (entry: RegistryCredentialView) => Promise<string | null>;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const [error, setError] = useState<string | null>(null);
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => {
        if (!open && !removing) onClose();
      }}
      closeOnConfirm={false}
      returnFocusRef={returnFocusRef}
      title={t("registryCredentials.removeTitle")}
      description={
        <span className="block space-y-4">
          <span className="block">
            <MessageWithNodes
              id="registryCredentials.removeBody"
              nodes={{
                name: (
                  <code className="bg-muted rounded px-1 font-mono text-xs">
                    {entry.name}
                  </code>
                ),
              }}
            />
          </span>
          <span className="block">
            {t("registryCredentials.removeWarning")}
          </span>
        </span>
      }
      cancelLabel={t("registryCredentials.createCancel")}
      confirmLabel={t("registryCredentials.removeConfirm")}
      pending={removing}
      contentClassName="max-h-[85dvh] overflow-y-auto [overflow-wrap:anywhere]"
      onConfirm={() => {
        setError(null);
        void onRemove(entry).then((reason) => {
          if (reason === null) onClose();
          else setError(reason);
        });
      }}
    >
      {error ? (
        <p role="alert" className="text-destructive text-sm">
          {error}
        </p>
      ) : null}
    </ConfirmDialog>
  );
}
