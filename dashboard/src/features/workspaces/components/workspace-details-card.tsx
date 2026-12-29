import { Link } from "@tanstack/react-router";
import { isValidLabel } from "@/common/lib/utils/resource-label";
import {
  Card,
  CardHeader,
  CardTitle,
  CardContent,
} from "@/common/components/ui/card";
import { CopyTooltipButton } from "@/common/components/copy-tooltip-button";
import { Button } from "@/common/components/ui/button";
import {
  Alert,
  AlertTitle,
  AlertDescription,
} from "@/common/components/ui/alert";
import { useTranslations } from "@/common/hooks/use-translations";
import { LocalDate } from "@/common/components/local-time";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { useRenameWorkspace } from "@/features/workspaces/hooks/use-rename-workspace";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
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
 *
 * The name is Render's `RowInput` (w22/162): the saved name, read-only until
 * Edit, then Cancel and Save changes. Closed, it always shows the saved name,
 * so a page left open never offers to write an old one back.
 *
 * Name, Email and Avatar are held until the capability check allows them,
 * and say "Only workspace admins…" only once it has refused the role
 * (w22/170): while it checks they say nothing, and when it fails they say so.
 */
export function WorkspaceDetailsCard({ workspace }: WorkspaceDetailsCardProps) {
  const { t } = useTranslations();
  const { rename, busy, error } = useRenameWorkspace();
  const { refetch, workspaces } = useWorkspace();
  const nameGate = useCapabilityGate(
    "canManage",
    "workspaces.nameNoPermission",
  );
  const emailGate = useCapabilityGate(
    "canManage",
    "workspaces.emailNoPermission",
  );
  const avatarGate = useCapabilityGate(
    "canManage",
    "avatars.workspaceNoPermission",
  );
  const planOwner = organizationPlanOwner(workspace, workspaces);
  const planNameKey = workspacePlanNameKey(workspace.plan);

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("workspaces.generalTitle")}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-6">
        {/* Keyed on the workspace (w5/059): the switcher swaps this card's
            workspace without remounting it, and an edit open on the previous
            one must close rather than save its name onto the new one. */}
        <EditableFieldRow
          key={`name:${workspace.id}`}
          label={t("workspaces.fieldName")}
          value={workspace.name}
          editLabel={t("workspaces.nameEdit")}
          busy={busy}
          disabled={nameGate.denied}
          disabledReason={nameGate.reason}
          // Render's freeform name; bex-api applies the same rule (w3/m246).
          validate={(draft) =>
            isValidLabel(draft) ? null : t("workspaces.fieldNameError")
          }
          // The rename's answer updates the cached name, so the row closes on
          // it and the list's refetch lands behind.
          onSave={async (name) => {
            const ok = await rename(workspace.id, name);
            if (ok) void refetch();
            return ok;
          }}
        />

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
          canEdit={!emailGate.denied}
          noPermissionReason={emailGate.reason}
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
            canEdit={!avatarGate.denied}
            noPermissionMessage={avatarGate.reason}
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
