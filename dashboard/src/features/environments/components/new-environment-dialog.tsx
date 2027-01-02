import { useState } from "react";
import { Loader2, Plus } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogForm,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/common/components/ui/dialog";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { LabelError } from "@/common/components/label-error";
import {
  isInvalidLabel,
  isValidLabel,
} from "@/common/lib/utils/resource-label";
import { useTakenName } from "@/common/hooks/use-taken-name";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCreateEnvironment } from "@/features/environments/hooks/use-create-environment";

export interface CreatedEnvironmentDetails {
  id: string;
  name: string;
}

export interface NewEnvironmentDialogProps {
  /** The project the environment is created under (docs/ADR032-environments.md). */
  projectId: string;
  /**
   * Controlled variant: when both are provided, the dialog's open state is
   * driven externally (the project page's Add environment button and card)
   * and it renders no trigger of its own. Omitted, it manages its own state
   * behind its default trigger button — mirrors NewProjectDialog's shape.
   */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** The new environment's id, once it is listed (the page outlines it). */
  onCreated?: (id: string) => void;
  /** Full created details (used by OverflowMove inline creation, w2/m814). */
  onCreatedDetails?: (
    details: CreatedEnvironmentDetails,
  ) => void | Promise<void>;
  /** Skip the standalone create toast when chaining a move toast. */
  silentSuccessToast?: boolean;
}

/**
 * "New Environment" on a Project's page (docs/ADR032-environments.md, w1/m32).
 * An environment groups a subset of the project's services under a name
 * (staging/production), so this dialog just collects a name — services are
 * created in it or moved into it afterward, from its section.
 */
export function NewEnvironmentDialog({
  projectId,
  open: openProp,
  onOpenChange: onOpenChangeProp,
  onCreated,
  onCreatedDetails,
  silentSuccessToast = false,
}: NewEnvironmentDialogProps) {
  const { t } = useTranslations();
  const { create, busy, takenName } = useCreateEnvironment(projectId, {
    silentSuccessToast,
  });
  const controlled = openProp !== undefined;
  const [openState, setOpenState] = useState(false);
  const open = controlled ? openProp : openState;
  const [name, setName] = useState("");
  const nameTaken = useTakenName({
    refused: takenName,
    name: name.trim(),
    errorId: "environment-name-error",
  });
  const nameWrong = nameTaken || isInvalidLabel(name);

  const canSubmit = isValidLabel(name) && !busy;

  function handleOpenChange(next: boolean) {
    if (controlled) onOpenChangeProp?.(next);
    else setOpenState(next);
    if (!next) setName("");
  }

  async function handleSubmit() {
    if (!canSubmit) return;
    const trimmedName = name.trim();
    // The create hook resolves only after a post-save Environments read, so
    // the new environment is listed once this closes — no callback needed.
    const id = await create(trimmedName);
    if (!id) return;
    handleOpenChange(false);
    onCreated?.(id);
    await onCreatedDetails?.({ id, name: trimmedName });
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      {controlled ? null : (
        <DialogTrigger asChild>
          <Button variant="outline">
            <Plus />
            {t("environments.newButton")}
          </Button>
        </DialogTrigger>
      )}
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("environments.createTitle")}</DialogTitle>
          <DialogDescription>
            {t("environments.createDescription")}
          </DialogDescription>
        </DialogHeader>
        <DialogForm onSubmit={() => void handleSubmit()}>
          <div className="space-y-2">
            <Label htmlFor="environment-name">
              {t("environments.fieldName")}
            </Label>
            <Input
              id="environment-name"
              aria-invalid={nameWrong}
              aria-describedby={
                nameWrong ? "environment-name-error" : undefined
              }
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t("environments.fieldNamePlaceholder")}
              autoComplete="off"
            />
            <LabelError
              id="environment-name-error"
              value={name}
              taken={nameTaken && t("environments.nameInUse")}
            />
          </div>

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => handleOpenChange(false)}
              disabled={busy}
            >
              {t("environments.cancel")}
            </Button>
            <Button type="submit" disabled={!canSubmit}>
              {busy ? <Loader2 className="animate-spin" /> : null}
              {t("environments.createSubmit")}
            </Button>
          </DialogFooter>
        </DialogForm>
      </DialogContent>
    </Dialog>
  );
}
