import { type ReactNode, useState } from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { sudoCommandMatches } from "@/common/lib/sudo-command";

export interface ProtectedConfirmationDialogProps {
  open: boolean;
  resourceName: string;
  requiredConfirmation: string;
  actionLabel: string;
  busy: boolean;
  onOpenChange: (open: boolean) => void;
  /** Gets `requiredConfirmation`, which bex-api compares exactly. */
  onConfirm: (confirmation: string) => Promise<void>;
  /** Gates confirm on the caller's own condition, as ConfirmDialog does. */
  confirmDisabled?: boolean;
  /** Extra content between the phrase field and the footer. */
  children?: ReactNode;
  /** Replace the protected-environment title/body for another handshake
   *  that shares the typed-phrase contract (a Blueprint takeover). */
  title?: string;
  description?: ReactNode;
}

/** Typed retry dialog driven by the exact phrase returned by bex-api. */
export function ProtectedConfirmationDialog({
  open,
  resourceName,
  requiredConfirmation,
  actionLabel,
  busy,
  onOpenChange,
  onConfirm,
  confirmDisabled = false,
  children,
  title,
  description,
}: ProtectedConfirmationDialogProps) {
  const { t } = useTranslations();
  const [confirmation, setConfirmation] = useState("");
  const matches = sudoCommandMatches(confirmation, requiredConfirmation);

  function handleOpenChange(next: boolean) {
    onOpenChange(next);
    if (!next) setConfirmation("");
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {title ?? t("common.protectedConfirmationTitle")}
          </DialogTitle>
          <DialogDescription>
            {description ??
              t("common.protectedConfirmationBody", { name: resourceName })}
          </DialogDescription>
        </DialogHeader>
        <SudoCommandField
          id="protected-resource-confirmation"
          promptKey="common.protectedConfirmationPrompt"
          phrase={requiredConfirmation}
          value={confirmation}
          onValueChange={setConfirmation}
        />
        {children}
        <DialogFooter>
          <Button
            variant="outline"
            onClick={() => handleOpenChange(false)}
            disabled={busy}
          >
            {t("common.protectedConfirmationCancel")}
          </Button>
          <Button
            variant="destructive"
            onClick={() => void onConfirm(requiredConfirmation)}
            disabled={!matches || busy || confirmDisabled}
          >
            {busy ? <Loader2 className="animate-spin" /> : null}
            {actionLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
