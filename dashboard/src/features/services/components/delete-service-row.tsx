import { shownName } from "@/common/lib/utils/shown-name";
import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Loader2, Trash2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { PLACEHOLDER_SENTINEL } from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import { BlueprintManagedWarning } from "@/features/blueprints/components/blueprint-managed-warning";
import { useDeleteService } from "@/features/services/hooks/use-delete-service";
import { NamedToast } from "@/features/services/components/named-toast";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import {
  deriveServiceType,
  SERVICE_TYPE_LABEL,
  serviceSudoPhrase,
  sudoServiceTypeWords,
} from "@/features/services/lib/service-type";
import type { ServiceView } from "@/features/services/types";

interface DeleteServiceRowProps {
  service: ServiceView;
}

/**
 * Render's Delete <Type>, the first button of Settings' "Delete or suspend"
 * group (docs/render-artifacts/service-settings-page.md, w1/m1200): a
 * destructive button with the delete icon, carrying the `#danger-zone` anchor
 * of the card it once was (w5/m14). It opens Render's "Delete <Type>" dialog:
 * a warning when a Blueprint manages the service (w1/294),
 * "All resources for <name> will stop working immediately. This action cannot
 * be undone." and "Are you sure you want to delete this <type>?", over
 * Render's "sudo delete <type words> <name>" phrase, which arms the
 * confirm (a typo is a no-op, not a destroyed service). A failure reads in the
 * dialog, as Render's "Unable to fully delete the service. Try again?" does.
 * On success the deleted App is evicted from the cache (see useDeleteService)
 * and the user lands on the service's project, or on the services list when it
 * is in none, as Render opens the project or `/`. The button follows the
 * service's delete decision, so in a protected environment a Developer reads
 * Render's "This action is limited to admins." before typing the phrase,
 * never a 403 after it (w4/724).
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
  const [failure, setFailure] = useState<string | null>(null);
  const expectedConfirmation =
    requiredConfirmation ?? serviceSudoPhrase("delete", service);
  const matches = sudoCommandMatches(confirmation, expectedConfirmation);
  const label = t("services.deleteServiceType", {
    type: t(SERVICE_TYPE_LABEL[deriveServiceType(service.type)]),
  });

  async function handleDelete() {
    if (!matches || deleting) return;
    setFailure(null);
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
    if (result.status === "error") {
      setFailure(result.message);
      return;
    }
    setOpen(false);
    // An edit to a service that is gone has nothing left to keep.
    void navigate(
      service.projectId
        ? {
            to: "/project/$projectId",
            params: { projectId: service.projectId },
            replace: true,
            ignoreBlocker: true,
          }
        : { to: "/", replace: true, ignoreBlocker: true },
    );
  }

  function handleOpenChange(next: boolean) {
    setOpen(next);
    if (!next) {
      setConfirmation("");
      setRequiredConfirmation(null);
      setFailure(null);
    }
  }

  return (
    <span
      id="danger-zone"
      data-slot="delete-row"
      className={cn("inline-flex", SECTION_NAVIGATION_TARGET_CLASS)}
    >
      <PermissionTooltip reason={deleteReason}>
        <Button
          variant="destructive"
          disabled={!!deleteReason}
          onClick={() => {
            if (!deleteReason) setOpen(true);
          }}
        >
          <Trash2 aria-hidden="true" />
          {label}
        </Button>
      </PermissionTooltip>

      {/* AlertDialog via ConfirmDialog (w7/053). Deleting a service destroys
          data and leaves no second signal that it happened, so it must
          announce as `alertdialog` and refuse outside-click dismissal — a
          stray click should not discard a half-typed sudo phrase. The gate
          stays this dialog's own SudoCommandField, riding confirmDisabled. */}
      <ConfirmDialog
        open={open}
        onOpenChange={handleOpenChange}
        title={label}
        notice={<BlueprintManagedWarning blueprintId={service.blueprintId} />}
        description={
          requiredConfirmation ? (
            t("services.protectedConfirmationBody", {
              name: shownName(service.name, service.id),
            })
          ) : (
            <>
              <span className="block">
                <NamedToast
                  text={t("services.deleteConfirmResources", {
                    name: PLACEHOLDER_SENTINEL,
                  })}
                  name={shownName(service.name, service.id)}
                />
              </span>
              <span className="mt-2 block">
                {t("services.deleteConfirmQuestion", {
                  type: sudoServiceTypeWords(service),
                })}
              </span>
            </>
          )
        }
        cancelLabel={t("services.deleteCancel")}
        confirmLabel={
          <>
            {deleting ? <Loader2 className="animate-spin" /> : null}
            {label}
          </>
        }
        confirmDisabled={!matches}
        pending={deleting}
        // A protected environment answers confirmation_required with a phrase
        // the user must type in this same dialog, and a failure reads here,
        // so neither may close it. Success navigates away.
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
          hideLabel
          autoFocus
        />
        {failure ? (
          <p role="alert" className="text-destructive text-sm">
            {failure}
          </p>
        ) : null}
      </ConfirmDialog>
    </span>
  );
}
