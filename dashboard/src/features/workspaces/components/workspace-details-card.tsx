import { useState } from "react";
import { Link } from "@tanstack/react-router";
import {
  MAX_LABEL_LENGTH,
  isValidLabel,
} from "@/common/lib/utils/resource-label";
import { Loader2 } from "lucide-react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardContent,
} from "@/common/components/ui/card";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { CopyTooltipButton } from "@/common/components/copy-tooltip-button";
import { Button } from "@/common/components/ui/button";
import {
  Alert,
  AlertTitle,
  AlertDescription,
} from "@/common/components/ui/alert";
import { useTranslations } from "@/common/hooks/use-translations";
import { useUnsavedFieldWarning } from "@/common/providers/unsaved-changes-context";
import { LocalDate } from "@/common/components/local-time";
import { useRenameWorkspace } from "@/features/workspaces/hooks/use-rename-workspace";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { WorkspaceAvatar } from "@/features/avatars/components/avatar";
import { AvatarEditor } from "@/features/avatars/components/avatar-row";
import { AvatarType } from "@/features/avatars/hooks/use-avatar-actions";
import { workspaceMonogram } from "@/features/avatars/lib/avatar-utils";
import { WorkspaceEmailField } from "@/features/workspaces/components/workspace-email-field";
import { OrganizationPlanNote } from "@/features/workspaces/components/organization-plan-note";
import { AFTER_PLAN_UPDATE_BILLING } from "@/features/workspaces/lib/update-plan";
import {
  organizationPlanOwner,
  workspacePlanNameKey,
  type WorkspaceView,
} from "@/features/workspaces/types";
import { failureTitle } from "@/common/lib/graphql-error";

export interface WorkspaceDetailsCardProps {
  workspace: WorkspaceView;
}

/**
 * Workspace settings' primary card (w6/m3/t003, plan section w6/m12/t005):
 * rename, the plan with Render's link to change it, and the id/created-at
 * metadata Render's own settings page shows alongside the name. Change plan
 * opens Render's plan page, `/billing/update-plan` (w3/m708), which returns to
 * Billing as Render's Update Plan link does.
 *
 * A secondary workspace of an organization (w7/m464) has no plan of its own to
 * change: its plan is the org's, managed on the primary, so it shows that with
 * a link there instead of the change-plan link, as on Render.
 */
export function WorkspaceDetailsCard({ workspace }: WorkspaceDetailsCardProps) {
  const { t } = useTranslations();
  const { rename, busy, error } = useRenameWorkspace();
  const { refetch, workspaces } = useWorkspace();
  const capabilities = useCapabilities();
  const planOwner = organizationPlanOwner(workspace, workspaces);

  // Re-seed the draft when the card is pointed at a DIFFERENT workspace
  // (w5/059). The switcher swaps the prop without remounting this component, so
  // a useState initializer alone kept the previous workspace's name in the
  // input while Plan/ID/Created updated around it — and Save sits right next to
  // it, so pressing it would have renamed the newly selected workspace to the
  // previous one's name. Keyed on the id, not the name, so an in-flight edit of
  // the SAME workspace is never clobbered (including by the refetch that
  // follows a successful rename).
  const [name, setName] = useState(workspace.name);
  const [seededFor, setSeededFor] = useState(workspace.id);
  if (seededFor !== workspace.id) {
    setSeededFor(workspace.id);
    setName(workspace.name);
  }

  // Render's freeform name; bex-api applies the same rule (w3/m246).
  const nameValid = isValidLabel(name);
  const showNameError = name.length > 0 && !nameValid;
  const nameChanged = name.trim() !== workspace.name;
  const canSave = nameValid && nameChanged && !busy;
  useUnsavedFieldWarning(
    nameChanged && !busy,
    t("workspaces.fieldName"),
    "workspace-settings-name",
  );

  async function handleSave() {
    if (!canSave) return;
    const ok = await rename(workspace.id, name.trim());
    if (ok) await refetch();
  }

  const planNameKey = workspacePlanNameKey(workspace.plan);

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("workspaces.generalTitle")}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-6">
        <div className="space-y-2">
          <Label htmlFor="workspace-settings-name">
            {t("workspaces.fieldName")}
          </Label>
          <div className="flex gap-2">
            <Input
              id="workspace-settings-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={MAX_LABEL_LENGTH}
              autoComplete="off"
              aria-invalid={showNameError}
              aria-describedby={
                showNameError ? "workspace-settings-name-error" : undefined
              }
              className="max-w-sm"
            />
            <Button onClick={() => void handleSave()} disabled={!canSave}>
              {busy ? <Loader2 className="animate-spin" /> : null}
              {t("workspaces.renameSubmit")}
            </Button>
          </div>
          {showNameError ? (
            <p
              id="workspace-settings-name-error"
              role="alert"
              className="text-sm text-destructive"
            >
              {t("workspaces.fieldNameError")}
            </p>
          ) : null}
        </div>

        {error ? (
          <Alert variant="destructive">
            <AlertTitle>
              {failureTitle(t("workspaces.renameErrorTitle"), error)}
            </AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        ) : null}

        {/* Render's Email, between the name and the avatar (w39/m6). */}
        <WorkspaceEmailField
          key={workspace.id}
          workspaceId={workspace.id}
          canEdit={capabilities.canManage}
        />

        {/* Render's Avatar, after the email (w1/m648): Admins change it; every
            other member sees it with Edit disabled and the reason. */}
        <div className="space-y-2">
          <p className="text-sm leading-none font-medium">
            {t("avatars.rowLabel")}
          </p>
          <AvatarEditor
            ownerId={workspace.id}
            avatarType={AvatarType.Workspace}
            avatar={
              <WorkspaceAvatar
                id={workspace.id}
                name={workspace.name}
                imageURL={workspace.avatarURL}
                size="xlarge"
              />
            }
            isUpload={Boolean(workspace.avatarURL)}
            defaultMonogram={workspaceMonogram(workspace.id, workspace.name)}
            canEdit={capabilities.canManage}
            noPermissionMessage={t("avatars.workspaceNoPermission")}
          />
        </div>

        <dl className="grid grid-cols-1 gap-4 border-t pt-4 text-sm @md:grid-cols-2 @3xl:grid-cols-4">
          <div className="space-y-1">
            <dt className="text-muted-foreground">
              {t("workspaces.fieldPlan")}
            </dt>
            <dd className="flex items-center gap-2">
              <span className="font-medium">
                {planNameKey ? t(planNameKey) : workspace.plan}
              </span>
              {planOwner ? null : (
                <Button variant="link" className="h-auto p-0" asChild>
                  <Link
                    to="/billing/update-plan"
                    state={AFTER_PLAN_UPDATE_BILLING}
                  >
                    {t("workspaces.changePlanTrigger")}
                  </Link>
                </Button>
              )}
            </dd>
          </div>
          <div className="space-y-1">
            <dt className="text-muted-foreground">{t("workspaces.fieldId")}</dt>
            <dd className="flex min-w-0 items-center gap-1">
              {/* An ID is one token: never broken across lines, truncated
                  with the whole value on hover and one click to copy. */}
              <span className="truncate font-mono text-xs" title={workspace.id}>
                {workspace.id}
              </span>
              <CopyTooltipButton
                value={workspace.id}
                label={t("common.copyField", {
                  field: t("workspaces.fieldId"),
                })}
                layout="standalone"
                side="bottom"
                errorText={t("workspaces.idCopyFailed")}
              />
            </dd>
          </div>
          <div className="space-y-1">
            <dt className="text-muted-foreground">
              {t("workspaces.fieldSlug")}
            </dt>
            <dd className="truncate font-mono text-xs" title={workspace.slug}>
              {workspace.slug || (
                <span className="text-muted-foreground font-sans">—</span>
              )}
            </dd>
          </div>
          <div className="space-y-1">
            <dt className="text-muted-foreground">
              {t("workspaces.fieldCreatedAt")}
            </dt>
            <dd>
              <LocalDate value={workspace.createdAt} />
            </dd>
          </div>
        </dl>
        {planOwner ? <OrganizationPlanNote owner={planOwner} /> : null}
      </CardContent>
    </Card>
  );
}
