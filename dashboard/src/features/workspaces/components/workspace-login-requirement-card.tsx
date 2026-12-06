import { useState } from "react";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import type { WorkspaceLoginRequirement } from "@/common/apollo/auth-error-link";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  PLACEHOLDER_SENTINEL,
  aroundPlaceholder,
} from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  LoginRequirementRow,
  OrganizationLoginMethodsNote,
  OrganizationRequirementNote,
} from "@/features/workspaces/components/login-requirement-row";
import { LoginRequirementCompliance } from "@/features/workspaces/components/login-requirement-compliance";
import { LoginRequirementImpactList } from "@/features/workspaces/components/login-requirement-impact-list";
import { LoginRequirementPreconditionDialog } from "@/features/workspaces/components/login-requirement-precondition-dialog";
import { useWorkspaceLoginRequirementImpact } from "@/features/workspaces/hooks/use-login-requirement-impact";
import { useOwnLoginRequirement } from "@/features/workspaces/hooks/use-own-login-requirement";
import { useSetWorkspaceLoginRequirement } from "@/features/workspaces/hooks/use-set-workspace-login-requirement";
import {
  LOGIN_REQUIREMENT_SETTINGS,
  requiringOrganization,
  workspaceRequires,
} from "@/features/workspaces/lib/login-requirements";
import {
  proFeaturesPlan,
  type WorkspaceView,
} from "@/features/workspaces/types";

/**
 * Workspace Settings -> Two-factor authentication (w22/m402) and Google login
 * (w7/m465): Render's "Enforce 2FA & Google login" login settings. While a
 * requirement is on, a member who does not meet it (no second factor; a
 * sign-in that was not Google with the Google account of their email) cannot
 * use the workspace's resources or settings, and their API keys and SSH keys
 * are blocked (docs/ADR012-auth.md 9a, 9b). Admins get the switch; every
 * other member sees the state without a control. The state badge is wider
 * than the switch, so at phone width it can wrap under the label where the
 * switch does not; the skeleton holds whichever box the card will draw once
 * the role is known (`WorkspaceLoginRequirementCardSkeleton`, w7/089).
 *
 * The enforcement itself is server-side: this switch only writes the setting.
 *
 * Who is an admin comes from the capability check (`can_manage`), as on the
 * sibling settings cards. `workspace.role` cannot decide it: the workspace
 * list reports "admin" for every membership, so a developer was shown a live
 * switch that could only answer 403 (found by the w22/m402 live check). While
 * the capability check is in flight the control is the skeleton's placeholder.
 *
 * Enforcing either needs the Pro plan or higher, as in Render's plan table
 * (w7/070). Below Pro every member reads why, and an admin's switch cannot
 * turn it on; a workspace that already enforces it keeps it, and its admin
 * can turn it off.
 *
 * An org that requires it in all of its workspaces (w7/m466) holds the switch
 * on and locked, whatever the workspace's own setting, and the card says
 * which org, with the way to its Settings page for the org's Owners. Turning
 * the org's setting off brings the workspace's own back as it was.
 *
 * Turning it on checks the admin first, as Render's switch does (w1/m755):
 * one who does not meet the requirement themselves gets Render's
 * precondition dialog, with the way to meet it; so does the server's lock-out
 * refusal (409) from Confirm, its guard being the one the read asks. Anyone
 * else gets Render's confirmation, in Render's words, open until the setting
 * is written, with a refusal inside it. Below Render's count heading it lists
 * each member who would lose access and each API key and SSH key that would
 * stop working, from bex-api's read of the enforcement gate's own checks, as
 * Render's SSO enforcement lists them (w7/m471). Turning it off writes at
 * once, and a failure is Render's error toast, up until dismissed. Neither
 * way toasts the change once it is written, as on Render (w1/216).
 *
 * While it is enforced, an admin reads Render's notice under the switch
 * (w1/m647): how many members do not meet it, with the list and, for 2FA,
 * the email reminders turning it on already sent once that day
 * (`LoginRequirementCompliance`); or that all of them do. Turning 2FA on
 * says so in the confirmation. Other members see no notice, as on Render,
 * whose section is the admins'. While the role is still being checked the
 * notice's box is held, as the Admin's frame is.
 */
export function WorkspaceLoginRequirementCard({
  requirement,
  workspace,
  onChangePlan,
}: {
  requirement: WorkspaceLoginRequirement;
  workspace: WorkspaceView;
  /** Opens Render's plan page on the plan that allows the setting (w3/m708). */
  onChangePlan: () => void;
}) {
  const { t } = useTranslations();
  const setting = LOGIN_REQUIREMENT_SETTINGS[requirement];
  const { setRequired, busy } = useSetWorkspaceLoginRequirement(
    requirement,
    workspace,
  );
  const { canManage: isAdmin, loading: roleLoading } = useCapabilities();
  const lockedBy = requiringOrganization(requirement, workspace.organization);
  const belowPro = !proFeaturesPlan(workspace.plan);
  const required = workspaceRequires(requirement, workspace);
  const canTurnOn = isAdmin && !required && !lockedBy && !belowPro;
  const meets = useOwnLoginRequirement(requirement, canTurnOn);
  const [confirming, setConfirming] = useState(false);
  const [confirmFailure, setConfirmFailure] = useState<string | null>(null);
  const [precondition, setPrecondition] = useState(false);

  // Confirm: written, it closes; the lock-out opens the precondition dialog
  // instead; any other refusal stays in the confirmation, in Render's apology
  // unless its code says why (no lookup to enforce it, or the plan).
  const enforce = async () => {
    setConfirmFailure(null);
    const refusal = await setRequired(true);
    if (!refusal) {
      setConfirming(false);
    } else if (refusal.accountFix) {
      setConfirming(false);
      setPrecondition(true);
    } else {
      setConfirmFailure(
        refusal.coded ? refusal.text : t(setting.enforceErrorKey),
      );
    }
  };

  // Off: written at once; a refusal is Render's error toast, which stays
  // until it is dismissed (`autoDismiss: false`).
  const unenforce = async () => {
    const refusal = await setRequired(false);
    if (refusal) {
      toast.error(refusal.text, { duration: Infinity, closeButton: true });
    }
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t(setting.titleKey)}</CardTitle>
        <CardDescription>
          {`${t(setting.descriptionKey)} ${t("workspaces.loginRequirementAdminOnly")}`}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <LoginRequirementRow
          id={`workspace-${setting.section}`}
          region={setting.section}
          label={t(setting.switchLabelKey)}
          control={isAdmin ? "switch" : roleLoading ? "pending" : "status"}
          required={required}
          disabled={busy || lockedBy !== null || (belowPro && !required)}
          onCheckedChange={(next) => {
            if (!next) {
              void unenforce();
            } else if (meets === false) {
              setPrecondition(true);
            } else {
              setConfirmFailure(null);
              setConfirming(true);
            }
          }}
        />
        {lockedBy ? (
          <OrganizationRequirementNote organization={lockedBy} />
        ) : requirement === "googleLogin" ? (
          <OrganizationLoginMethodsNote
            workspaceId={workspace.id}
            organization={workspace.organization}
          />
        ) : null}
        {required && (isAdmin || roleLoading) ? (
          <LoginRequirementCompliance
            requirement={requirement}
            workspaceId={workspace.id}
            pending={!isAdmin}
          />
        ) : null}
        {belowPro ? (
          <p className="text-muted-foreground text-xs">
            {t(setting.proPlanOnlyKey)}
            {isAdmin ? (
              <>
                {" "}
                <Button
                  type="button"
                  variant="link"
                  className="h-auto p-0 text-xs"
                  onClick={onChangePlan}
                >
                  {t("workspaces.changePlanTrigger")}
                </Button>
              </>
            ) : null}
          </p>
        ) : null}
        {isAdmin ? (
          <>
            <WorkspaceLoginRequirementConfirm
              requirement={requirement}
              workspace={workspace}
              open={confirming}
              onOpenChange={setConfirming}
              pending={busy}
              failure={confirmFailure}
              onConfirm={() => void enforce()}
            />
            <LoginRequirementPreconditionDialog
              requirement={requirement}
              open={precondition}
              onOpenChange={setPrecondition}
            />
          </>
        ) : null}
      </CardContent>
    </Card>
  );
}

/**
 * Render's confirmation before an admin turns `requirement` on, with who it
 * would block, read while it is open. Confirm stays disabled and spinning
 * while the setting is written (`pending`); Cancel stays available, as on
 * Render. `failure` is a refusal that kept it open.
 */
function WorkspaceLoginRequirementConfirm({
  requirement,
  workspace,
  open,
  onOpenChange,
  pending,
  failure,
  onConfirm,
}: {
  requirement: WorkspaceLoginRequirement;
  workspace: WorkspaceView;
  open: boolean;
  onOpenChange: (next: boolean) => void;
  pending: boolean;
  failure: string | null;
  onConfirm: () => void;
}) {
  const { t } = useTranslations();
  const setting = LOGIN_REQUIREMENT_SETTINGS[requirement];
  const impact = useWorkspaceLoginRequirementImpact(
    workspace.id,
    requirement,
    open,
  );
  const losing =
    impact.status === "ready"
      ? impact.members.filter((member) => member.losesAccess).length
      : 0;
  // Turning 2FA on emails each member who loses access a reminder, as
  // Render's confirmation says (w1/m647).
  const reminders =
    requirement === "twoFactor" && losing > 0
      ? t("workspaces.twoFactorConfirmReminder", { count: losing })
      : null;

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t(setting.enforceTitleKey)}
      description={
        <EnforceDescription
          requirement={requirement}
          // Render's "going forward" form once the list has answered with
          // nobody losing access; until then, and when it could not answer,
          // "lose access".
          nobodyLoses={impact.status === "ready" && losing === 0}
        />
      }
      confirmLabel={
        <>
          {pending ? <Loader2 className="animate-spin" /> : null}
          {t("workspaces.loginEnforceAction")}
        </>
      }
      confirmDisabled={pending}
      closeOnConfirm={false}
      destructive={false}
      onConfirm={onConfirm}
    >
      <LoginRequirementImpactList
        requirement={requirement}
        state={impact}
        membersHeading={
          losing > 0
            ? t("workspaces.loginEnforceLosing", { count: losing })
            : null
        }
        membersNote={reminders}
      />
      {failure ? (
        <Alert variant="destructive">
          <AlertDescription>{failure}</AlertDescription>
        </Alert>
      ) : null}
    </ConfirmDialog>
  );
}

/**
 * Render's two descriptions, stacked in one cell with the other invisible, so
 * the dialog keeps its height when the list answers: members without the
 * requirement will **lose access**, or, once nobody would, members will need
 * it going forward.
 */
function EnforceDescription({
  requirement,
  nobodyLoses,
}: {
  requirement: WorkspaceLoginRequirement;
  nobodyLoses: boolean;
}) {
  const { t } = useTranslations();
  const setting = LOGIN_REQUIREMENT_SETTINGS[requirement];
  const [before, after] = aroundPlaceholder(
    t(setting.enforceLoseKey, { loseAccess: PLACEHOLDER_SENTINEL }),
  );
  return (
    <span className="grid">
      <span
        aria-hidden={nobodyLoses || undefined}
        className={cn("col-start-1 row-start-1", nobodyLoses && "invisible")}
      >
        {before}
        <strong className="inline-block font-semibold">
          {t("workspaces.loginEnforceLoseAccess")}
        </strong>
        {after}
      </span>
      <span
        aria-hidden={!nobodyLoses || undefined}
        className={cn("col-start-1 row-start-1", !nobodyLoses && "invisible")}
      >
        {t(setting.enforceForwardKey)}
      </span>
    </span>
  );
}
