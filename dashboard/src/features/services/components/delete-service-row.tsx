import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { useDeleteService } from "@/features/services/hooks/use-delete-service";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import {
  publiclyRoutable,
  serviceSudoPhrase,
  sudoServiceTypeWords,
} from "@/features/services/lib/service-type";
import type { ServiceView } from "@/features/services/types";

interface DeleteServiceRowProps {
  service: ServiceView;
}

/**
 * The delete row of Settings' "Delete or suspend" section, before the suspend
 * row as on Render (w1/m1125; once the Danger Zone card, w5/m14, whose
 * `#danger-zone` anchor it carries): its "Delete Service" button opens a
 * type-to-confirm dialog. Typing Render's exact "sudo delete <type words>
 * <name>" phrase arms the confirm button (live capture:
 * docs/render-artifacts/protected-environments.md) — a typo is a no-op, not
 * a destroyed service. On success the deleted App is evicted
 * from the cache (see useDeleteService) and the user lands back on the
 * services list, where the deleted row is already gone. The button follows the
 * service's delete decision, so in a protected environment a Developer reads
 * Render's "This action is limited to admins." before typing the phrase, never
 * a 403 after it (w4/724).
 */
export function DeleteServiceRow({ service }: DeleteServiceRowProps) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { remove, deleting } = useDeleteService();
  const deleteReason = useAdminOnlyActions("service", service.id)("delete");
  const [open, setOpen] = useState(false);
  const [confirmation, setConfirmation] = useState("");
  const [requiredConfirmation, setRequiredConfirmation] = useState<
    string | null
  >(null);
  const expectedConfirmation =
    requiredConfirmation ?? serviceSudoPhrase("delete", service);
  const matches = confirmation === expectedConfirmation;

  async function handleDelete() {
    if (!matches || deleting) return;
    const result = await remove(
      service.id,
      service.name,
      requiredConfirmation ?? undefined,
    );
    if (result.status === "confirmation_required") {
      setRequiredConfirmation(result.confirmation);
      setConfirmation("");
      return;
    }
    if (result.status !== "success") return;
    setOpen(false);
    void navigate({ to: "/", replace: true });
  }

  function handleOpenChange(next: boolean) {
    setOpen(next);
    if (!next) {
      setConfirmation("");
      setRequiredConfirmation(null);
    }
  }

  return (
    <div
      id="danger-zone"
      data-slot="delete-row"
      className={cn("space-y-3", SECTION_NAVIGATION_TARGET_CLASS)}
    >
      <p className="text-muted-foreground text-sm">
        {/* Only a publicly routable type actually has a URL to remove — a
            private service has an internal address and a worker/cron job has
            none at all, so the URL clause would be untrue for them (w6/029). */}
        {t(
          publiclyRoutable(service.type)
            ? "services.dangerZoneDescription"
            : "services.dangerZoneDescriptionNoUrl",
        )}
      </p>
      <div>
        <PermissionTooltip reason={deleteReason}>
          <Button
            variant="destructive"
            disabled={!!deleteReason}
            onClick={() => {
              if (!deleteReason) setOpen(true);
            }}
          >
            {t("services.deleteButton")}
          </Button>
        </PermissionTooltip>
      </div>

      {/* AlertDialog via ConfirmDialog (w7/053). Deleting a service destroys
          data and leaves no second signal that it happened, so it must
          announce as `alertdialog` and refuse outside-click dismissal — a
          stray click should not discard a half-typed sudo phrase. The gate
          stays this card's own SudoCommandField, riding confirmDisabled. */}
      <ConfirmDialog
        open={open}
        onOpenChange={handleOpenChange}
        title={t("services.deleteConfirmTitle", { name: service.name })}
        description={
          requiredConfirmation
            ? t("services.protectedConfirmationBody", { name: service.name })
            : t("services.deleteConfirmBody", {
                type: sudoServiceTypeWords(service),
              })
        }
        cancelLabel={t("services.deleteCancel")}
        confirmLabel={
          <>
            {deleting ? <Loader2 className="animate-spin" /> : null}
            {t("services.deleteConfirm")}
          </>
        }
        confirmDisabled={!matches}
        pending={deleting}
        // A protected environment answers confirmation_required with a phrase
        // the user must type in this same dialog, so it must survive a confirm
        // that did not delete anything. Success navigates away.
        closeOnConfirm={false}
        onConfirm={() => void handleDelete()}
      >
        <SudoCommandField
          id="service-delete-confirm"
          promptKey={
            requiredConfirmation
              ? "services.protectedConfirmationPrompt"
              : "services.deleteConfirmPrompt"
          }
          phrase={expectedConfirmation}
          value={confirmation}
          onValueChange={setConfirmation}
        />
      </ConfirmDialog>
    </div>
  );
}
