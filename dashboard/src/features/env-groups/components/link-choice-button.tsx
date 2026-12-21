import { useState } from "react";
import { ChevronDown, Link2, Link2Off, Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import type { LinkChoice } from "@/features/env-groups/hooks/use-env-group-mutations";
import {
  LINK_CHOICE_FACE_CLASS,
  LINK_CHOICE_FACE_SIZE_CLASS,
  LINK_CHOICE_LABEL_CLASS,
  LINK_CHOICE_TRIGGER_CLASS,
} from "@/features/env-groups/lib/link-choice-classes";
import { DeployChoiceIcon } from "@/features/services/components/deploy-choice-icon";
import {
  defaultDeployChoice,
  deployChoices,
  type DeployChoice,
  type DeployChoiceTarget,
  type DeployChoiceVerb,
} from "@/features/services/lib/deploy-choices";
import { DeployMode } from "@/graphql/schema-types";
import {
  aroundPlaceholder,
  PLACEHOLDER_SENTINEL,
} from "@/common/lib/i18n-placeholder";

/**
 * Render's Link control and Unlink dialog button (w4/m740): a split button
 * whose face runs the selected choice and whose menu runs any other at once,
 * as Render's does. The face starts on Render's default for the target
 * (Auto-Deploy on: the first choice; off: "Link only"). A suspended service
 * has no choices, so it gets one plain button, which links only.
 */
export function LinkChoiceButton({
  verb,
  target,
  groupName,
  busy,
  disabled,
  variant = "outline",
  size = "sm",
  className,
  onPick,
}: {
  verb: Exclude<DeployChoiceVerb, "save">;
  target: DeployChoiceTarget;
  groupName: string;
  busy: boolean;
  disabled?: boolean;
  variant?: "outline" | "destructive";
  size?: "sm" | "default";
  className?: string;
  onPick: (choice: LinkChoice) => void;
}) {
  const { t } = useTranslations();
  const choices = deployChoices(target, verb);
  // The default follows the service as it loads, until the owner picks.
  const [picked, setPicked] = useState<DeployMode | null>(null);
  const selected = picked ?? defaultDeployChoice(target, choices);
  // Undefined only for a suspended service, which has no choices.
  const current = choices.find((choice) => choice.id === selected);
  const pick = (choice: DeployChoice | undefined) =>
    onPick({
      deployMode: choice?.id ?? DeployMode.NoDeploy,
      groupName,
      target,
      triggers: choice?.triggers ?? null,
    });
  const face = current
    ? t(current.labelKey)
    : t(verb === "link" ? "services.envGroupLink" : "services.envGroupUnlink");
  const faceButton = (
    <Button
      type="button"
      variant={variant}
      size={size}
      disabled={disabled || busy}
      // Each control names its group (w4/537), after the words it shows.
      aria-label={t("services.envGroupLinkChoiceAria", {
        choice: face,
        name: groupName,
      })}
      className={
        choices.length === 0
          ? className
          : cn(LINK_CHOICE_FACE_CLASS, LINK_CHOICE_FACE_SIZE_CLASS[size])
      }
      onClick={() => pick(current)}
    >
      {busy ? (
        <Loader2 className="animate-spin" aria-hidden="true" />
      ) : verb === "link" ? (
        <Link2 aria-hidden="true" />
      ) : (
        <Link2Off aria-hidden="true" />
      )}
      <span className={LINK_CHOICE_LABEL_CLASS}>{face}</span>
    </Button>
  );
  if (choices.length === 0) return faceButton;
  return (
    <DropdownMenu>
      <div className={cn("flex", className)}>
        {faceButton}
        <DropdownMenuTrigger asChild>
          <Button
            type="button"
            variant={variant}
            size={size}
            disabled={disabled || busy}
            aria-label={t(
              verb === "link"
                ? "services.envGroupLinkOptionsAria"
                : "services.envGroupUnlinkOptionsAria",
              { name: groupName },
            )}
            className={cn(
              LINK_CHOICE_TRIGGER_CLASS,
              variant === "outline" ? "border-l-0" : "border-l border-white/30",
            )}
          >
            <ChevronDown aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
      </div>
      {/* A long choice wraps inside the page's gutter on a phone, as the
          Environment save menu's does, rather than run off the screen. */}
      <DropdownMenuContent align="end" className="max-w-[calc(100vw-2rem)]">
        {choices.map((choice) => (
          <DropdownMenuItem
            key={choice.id}
            onSelect={() => {
              setPicked(choice.id);
              pick(choice);
            }}
          >
            <DeployChoiceIcon mode={choice.id} />
            {t(choice.labelKey)}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/**
 * Render's Unlink: a quiet Unlink button that asks first ("Unlink Environment
 * Group", "Are you sure you want to unlink <name>?"), with the unlink's
 * choices on a split button beside Cancel.
 */
export function UnlinkGroupButton({
  target,
  groupName,
  busy,
  disabled,
  onUnlink,
}: {
  target: DeployChoiceTarget;
  groupName: string;
  busy: boolean;
  disabled?: boolean;
  onUnlink: (choice: LinkChoice) => Promise<boolean>;
}) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const [before, after] = aroundPlaceholder(
    t("services.envGroupUnlinkConfirmBody", { name: PLACEHOLDER_SENTINEL }),
  );
  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        disabled={disabled || busy}
        aria-label={t("services.envGroupUnlinkAria", { name: groupName })}
        onClick={() => setOpen(true)}
      >
        {busy ? (
          <Loader2 className="animate-spin" aria-hidden="true" />
        ) : (
          <Link2Off aria-hidden="true" />
        )}
        {t("services.envGroupUnlink")}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !busy && setOpen(next)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {t("services.envGroupUnlinkConfirmTitle")}
            </DialogTitle>
            <DialogDescription>
              {before}
              <strong className="text-foreground font-semibold break-all">
                {groupName}
              </strong>
              {after}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={busy}
              onClick={() => setOpen(false)}
            >
              {t("envGroups.cancel")}
            </Button>
            <LinkChoiceButton
              verb="unlink"
              target={target}
              groupName={groupName}
              busy={busy}
              variant="destructive"
              size="default"
              // Render closes the dialog whatever the unlink's outcome, so
              // its warning is read on the page (`Ope`, w4/777).
              onPick={(choice) =>
                void onUnlink(choice).finally(() => setOpen(false))
              }
            />
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
