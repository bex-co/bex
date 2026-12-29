import { useTranslations } from "@/common/hooks/use-translations";
import { isValidEmail } from "@/common/lib/utils/email";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { useWorkspaceEmail } from "@/features/workspaces/hooks/use-workspace-email";
import { WorkspaceEmailFieldSkeleton } from "./workspace-details-card-skeleton";

/**
 * Render's Workspace Settings → Email (w39/m6): Admins change it on every
 * plan; every other member sees it disabled with the reason. The help says
 * what bex adds: it mails an address only once an account has verified it.
 *
 * Render's `RowInput` (w22/162): the stored address, which the server
 * lower-cases, read-only until Edit, then Cancel and Save changes. An email
 * input, so a phone opens its email keyboard (w22/170).
 */
export function WorkspaceEmailField({
  workspaceId,
  canEdit,
  noPermissionReason,
}: {
  workspaceId: string;
  canEdit: boolean;
  /** Shown while `canEdit` is false: the role's sentence once the role is
   *  known, the capability check's own copy when it failed, else nothing. */
  noPermissionReason?: string;
}) {
  const { t } = useTranslations();
  const { email, loading, busy, error, clearError, save } =
    useWorkspaceEmail(workspaceId);

  if (loading) return <WorkspaceEmailFieldSkeleton />;

  return (
    <div className="space-y-2">
      <EditableFieldRow
        label={t("workspaces.fieldEmail")}
        hint={`${t("workspaces.fieldEmailHelp")} ${t("workspaces.fieldEmailVerified")}`}
        value={email ?? ""}
        type="email"
        editLabel={t("workspaces.emailEdit")}
        busy={busy}
        disabled={!canEdit || email === null}
        disabledReason={canEdit ? undefined : noPermissionReason}
        validate={(draft) =>
          isValidEmail(draft) ? null : t("workspaces.fieldEmailInvalid")
        }
        saveError={error}
        // A refusal belongs to the edit that drew it, not to the next one.
        onDraftChange={(draft) => {
          if (draft === null) clearError();
        }}
        onSave={save}
      />
      {email === null ? (
        <p role="alert" className="text-sm text-destructive">
          {t("workspaces.emailUnreadable")}
        </p>
      ) : null}
    </div>
  );
}
