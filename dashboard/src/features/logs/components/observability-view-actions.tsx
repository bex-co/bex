import { useState } from "react";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import type { SavedSearch } from "@/features/projects/hooks/use-saved-searches";
import { useSavedSearchMutations } from "@/features/projects/hooks/use-saved-search-mutations";
import { useOpenView } from "../hooks/use-open-view";
import { EditViewDialog } from "./edit-view-dialog";
import { ViewActionButtons } from "./observability-view-header";

/**
 * A view's header buttons (w3/m507), Render's three, which every view has,
 * the defaults too: **Edit view** opens the modal, **Duplicate** copies the
 * view and opens the copy, and the trash button deletes the view after
 * Render's plain "Delete view" confirmation, with no typed phrase (w2/093).
 * As on Render (w2/098), neither shows a success toast, a failed Duplicate
 * toasts Render's sentence unless bex-api gave a reason, and a delete lands,
 * in place of the current history entry, on the view the sidebar lists below
 * it, else the one above it, else the project's overview. A delete that fails
 * says why inside the confirmation, which stays open, as Render's does
 * (w2/086). A member who may not edit the project sees them disabled with the
 * reason (docs/ADR018/surface-pins-and-corrections.md, Role-aware dashboard
 * controls); bex-api refuses them too.
 */
export function ObservabilityViewActions({
  projectId,
  region,
  view,
  onLeaving,
  onSaved,
}: {
  projectId: string;
  /** The region the view's picker names (w8/427): Edit view's value pickers
   *  read it. */
  region?: string;
  view: SavedSearch;
  /** The view is deleted and about to leave the list: the page holds its
   *  pending state until the next view opens, not the page with no view. */
  onLeaving: (id: string | null) => void;
  /** The view as Edit view's Done saved it. */
  onSaved?: (view: SavedSearch) => void;
}) {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  const reasonKey = capabilities.reasonKey("can_create");
  const { duplicate, remove, busy } = useSavedSearchMutations(projectId);
  const openView = useOpenView(projectId);
  const [editing, setEditing] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  async function duplicateView() {
    try {
      await openView(await duplicate(view.id));
    } catch (err) {
      toast.error(mutationErrorMessage(err, t("logs.duplicateViewFailed")));
    }
  }

  async function deleteView() {
    setDeleteError(null);
    let next: SavedSearch | null;
    try {
      next = await remove(view.id, () => onLeaving(view.id));
    } catch (err) {
      setDeleteError(mutationErrorMessage(err, t("logs.deleteViewFailed")));
      return;
    }
    try {
      await openView(next, { replace: true });
    } finally {
      onLeaving(null);
    }
  }

  return (
    <>
      <ViewActionButtons
        disabled={!capabilities.canCreate || busy !== null}
        reason={capabilities.canCreate || !reasonKey ? undefined : t(reasonKey)}
        onEdit={() => setEditing(true)}
        onDuplicate={() => void duplicateView()}
        onDelete={() => setConfirming(true)}
      />
      <EditViewDialog
        projectId={projectId}
        region={region}
        target={editing ? { kind: "edit", view } : null}
        onOpenChange={setEditing}
        onSaved={onSaved}
      />
      <ConfirmDialog
        open={confirming}
        onOpenChange={(open) => {
          setConfirming(open);
          if (!open) setDeleteError(null);
        }}
        title={t("logs.deleteView")}
        description={t("logs.deleteViewBody", { name: view.name })}
        confirmLabel={
          <>
            {busy === "delete" ? <Loader2 className="animate-spin" /> : null}
            {t("logs.deleteViewConfirm")}
          </>
        }
        pending={busy === "delete"}
        closeOnConfirm={false}
        onConfirm={() => void deleteView()}
      >
        {deleteError ? (
          <p role="alert" className="text-sm text-destructive">
            {deleteError}
          </p>
        ) : null}
      </ConfirmDialog>
    </>
  );
}
