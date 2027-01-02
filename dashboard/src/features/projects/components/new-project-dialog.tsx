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
import { useCreateProject } from "@/features/projects/hooks/use-create-project";

export interface CreatedProjectDetails {
  id: string;
  name: string;
  environmentName: string;
}

export interface NewProjectDialogProps {
  /** Called once the project has been created (refetch the projects list). */
  onCreated?: (id: string) => void | Promise<void>;
  /** Called with full created details (used by OverflowMove inline creation, w2/m814). */
  onCreatedDetails?: (details: CreatedProjectDetails) => void | Promise<void>;
  /** Skip the standalone create toast when the caller shows a chained move toast. */
  silentSuccessToast?: boolean;
  /**
   * Controlled variant: when both are provided, the dialog's open state is
   * driven externally (the unified Projects page's single segmented "+ New"
   * menu, matching render.com) and it renders no trigger of its own. Omitted,
   * it manages its own state behind its default trigger button.
   */
  open?: boolean;
  onOpenChange?: (open: boolean) => void | Promise<void>;
}

/** Render's own default for a new project's first environment. */
const DEFAULT_ENVIRONMENT = "Production";

/**
 * "New Project" on the unified Projects page (Render parity — w1/m31). A
 * project only groups existing resources (assigned from their own row's
 * "Move to project" menu), so this dialog collects a name and the first environment's name, as Render does. Self-contained
 * by default (owns its trigger button and resets on close); pass
 * `open`/`onOpenChange` to drive it externally instead (the overview's
 * URL-owned `?new=project`).
 */
export function NewProjectDialog({
  onCreated,
  onCreatedDetails,
  silentSuccessToast = false,
  open: openProp,
  onOpenChange: onOpenChangeProp,
}: NewProjectDialogProps) {
  const { t } = useTranslations();
  const { create, busy, takenName } = useCreateProject({ silentSuccessToast });
  const controlled = openProp !== undefined;
  const [openState, setOpenState] = useState(false);
  const open = controlled ? openProp : openState;
  const [name, setName] = useState("");
  const [environmentName, setEnvironmentName] = useState(DEFAULT_ENVIRONMENT);
  const nameTaken = useTakenName({
    refused: takenName,
    name: name.trim(),
    errorId: "project-name-error",
  });
  const nameWrong = nameTaken || isInvalidLabel(name);

  const canSubmit =
    isValidLabel(name) && isValidLabel(environmentName) && !busy;

  async function handleOpenChange(next: boolean) {
    if (controlled) await onOpenChangeProp?.(next);
    else setOpenState(next);
    if (!next) {
      setName("");
      setEnvironmentName(DEFAULT_ENVIRONMENT);
    }
  }

  async function handleSubmit() {
    if (!canSubmit) return;
    const trimmedName = name.trim();
    const trimmedEnvironment = environmentName.trim();
    const id = await create(trimmedName, trimmedEnvironment);
    if (id) {
      // The controlled overview dialog closes by replacing its URL search.
      // Await that replace before the project-detail navigation to prevent the
      // close from winning the race and returning the user to the overview.
      await handleOpenChange(false);
      await onCreated?.(id);
      await onCreatedDetails?.({
        id,
        name: trimmedName,
        environmentName: trimmedEnvironment,
      });
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => void handleOpenChange(next)}>
      {controlled ? null : (
        <DialogTrigger asChild>
          <Button variant="outline">
            <Plus />
            {t("projects.newProjectButton")}
          </Button>
        </DialogTrigger>
      )}
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("projects.createTitle")}</DialogTitle>
          <DialogDescription>
            {t("projects.createDescription")}
          </DialogDescription>
        </DialogHeader>
        <DialogForm onSubmit={() => void handleSubmit()}>
          <div className="space-y-2">
            <Label htmlFor="project-name">{t("projects.fieldName")}</Label>
            <Input
              id="project-name"
              aria-invalid={nameWrong}
              aria-describedby={nameWrong ? "project-name-error" : undefined}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t("projects.fieldNamePlaceholder")}
              autoComplete="off"
            />
            <LabelError
              id="project-name-error"
              value={name}
              taken={nameTaken && t("projects.nameInUse")}
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="project-environment-name">
              {t("projects.fieldFirstEnvironment")}
            </Label>
            <Input
              id="project-environment-name"
              aria-invalid={isInvalidLabel(environmentName)}
              aria-describedby={
                isInvalidLabel(environmentName)
                  ? "project-environment-name-error"
                  : undefined
              }
              value={environmentName}
              onChange={(e) => setEnvironmentName(e.target.value)}
              placeholder={DEFAULT_ENVIRONMENT}
              autoComplete="off"
            />
            <LabelError
              id="project-environment-name-error"
              value={environmentName}
            />
          </div>

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => void handleOpenChange(false)}
              disabled={busy}
            >
              {t("projects.createCancel")}
            </Button>
            <Button type="submit" disabled={!canSubmit}>
              {busy ? <Loader2 className="animate-spin" /> : null}
              {t("projects.createSubmit")}
            </Button>
          </DialogFooter>
        </DialogForm>
      </DialogContent>
    </Dialog>
  );
}
