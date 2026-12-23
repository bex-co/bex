import { useState } from "react";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { useTranslations } from "@/common/hooks/use-translations";
import { isValidEmail } from "@/common/lib/utils/email";
import { useUnsavedFieldWarning } from "@/common/providers/unsaved-changes-context";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useWorkspaceEmail } from "@/features/workspaces/hooks/use-workspace-email";
import { WorkspaceEmailFieldSkeleton } from "./workspace-details-card-skeleton";

/**
 * Render's Workspace Settings → Email (w39/m6): Admins change it on every
 * plan; every other member sees it disabled with the reason. The help says
 * what bex adds: it mails an address only once an account has verified it.
 */
export function WorkspaceEmailField({
  workspaceId,
  canEdit,
}: {
  workspaceId: string;
  canEdit: boolean;
}) {
  const { t } = useTranslations();
  const { email, loading, busy, error, save } = useWorkspaceEmail(workspaceId);
  // null shows the stored address, which the server lower-cases.
  const [draft, setDraft] = useState<string | null>(null);
  const value = draft ?? email ?? "";
  const changed = value.trim() !== (email ?? "");
  useUnsavedFieldWarning(
    changed && !busy,
    t("workspaces.fieldEmail"),
    "workspace-settings-email",
  );

  if (loading) return <WorkspaceEmailFieldSkeleton />;

  const canSave = canEdit && changed && isValidEmail(value) && !busy;

  async function handleSave() {
    if (await save(value.trim())) setDraft(null);
  }

  return (
    <div className="space-y-2">
      <Label htmlFor="workspace-settings-email">
        {t("workspaces.fieldEmail")}
      </Label>
      <form
        noValidate
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (canSave) void handleSave();
        }}
      >
        <Input
          id="workspace-settings-email"
          type="email"
          autoComplete="off"
          value={value}
          onChange={(e) => setDraft(e.target.value)}
          disabled={!canEdit || email === null}
          aria-invalid={changed && !isValidEmail(value)}
          aria-describedby="workspace-settings-email-help"
          className="max-w-sm"
        />
        <PermissionTooltip
          reason={canEdit ? undefined : t("workspaces.emailNoPermission")}
        >
          <Button type="submit" disabled={!canSave} loading={busy}>
            {t("workspaces.renameSubmit")}
          </Button>
        </PermissionTooltip>
      </form>
      <p
        id="workspace-settings-email-help"
        className="text-sm text-muted-foreground"
      >
        {t("workspaces.fieldEmailHelp")} {t("workspaces.fieldEmailVerified")}
      </p>
      {error || email === null ? (
        <p role="alert" className="text-sm text-destructive">
          {error ?? t("workspaces.emailUnreadable")}
        </p>
      ) : null}
    </div>
  );
}
