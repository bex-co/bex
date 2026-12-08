import { Link, useLocation, useMatches } from "@tanstack/react-router";
import { ShieldCheck } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { DialogDescription } from "@/common/components/ui/dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  RequirementDialog,
  RequirementTeams,
} from "@/features/workspaces/components/requirement-dialog";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useOwnLoginRequirement } from "@/features/workspaces/hooks/use-own-login-requirement";
import {
  useOrganizationLoginBlock,
  useWorkspaceLoginBlock,
} from "@/features/workspaces/hooks/use-workspace-login-block";
import {
  requiringOrganization,
  workspaceRequires,
} from "@/features/workspaces/lib/login-requirements";
import {
  dismissTwoFactorSetup,
  useTwoFactorSetupDismissed,
} from "@/features/workspaces/lib/two-factor-setup-dismissal";
import { isAccountSettingsPath } from "@/features/workspaces/lib/workspace-login-block";

/**
 * Render's "It's time to set up two-factor authentication for your account"
 * (w1/259, `required-2fa`): another of the member's workspaces requires 2FA
 * and they have none. It lists those workspaces, offers Close and "Go to
 * settings", and once dismissed stays dismissed (`two-factor-setup-dismissal`).
 *
 * One requirement dialog at a time, in Render's order: never on account
 * settings, never while the workspace in use requires 2FA itself or is walled
 * (its own dialog says so: the sign-in one first), and never over an org page
 * the org's setting refuses.
 */
export function TwoFactorSetupDialog() {
  const { t } = useTranslations();
  const { workspaces, currentWorkspace, currentWorkspaceId } = useWorkspace();
  const dismissed = useTwoFactorSetupDismissed();
  const onAccountSettings = useLocation({
    select: (location) => isAccountSettingsPath(location.pathname),
  });
  // The org whose pages these are, if any.
  const orgId = useMatches({
    select: (matches) =>
      (matches.at(-1)?.params as { orgId?: string } | undefined)?.orgId ?? "",
  });
  const workspaceBlock = useWorkspaceLoginBlock(currentWorkspaceId);
  const orgBlock = useOrganizationLoginBlock(orgId);
  const teams = workspaces.filter((w) => workspaceRequires("twoFactor", w));

  const wanted =
    !dismissed &&
    !onAccountSettings &&
    teams.length > 0 &&
    currentWorkspace !== null &&
    !workspaceRequires("twoFactor", currentWorkspace) &&
    workspaceBlock === null &&
    orgBlock === null &&
    !teams.some(
      (w) => requiringOrganization("twoFactor", w.organization)?.id === orgId,
    );
  const enrolled = useOwnLoginRequirement("twoFactor", wanted);
  // A sign-in refusal comes first, and may not have arrived yet: where the
  // workspace in use requires Google, wait until this sign-in is known to meet
  // it.
  const needsGoogle =
    currentWorkspace !== null &&
    workspaceRequires("googleLogin", currentWorkspace);
  const hasGoogle = useOwnLoginRequirement(
    "googleLogin",
    wanted && needsGoogle,
  );

  return (
    <RequirementDialog
      testId="two-factor-setup"
      open={
        wanted && enrolled === false && (!needsGoogle || hasGoogle === true)
      }
      icon={<ShieldCheck className="size-8" />}
      title={t("workspaces.twoFactorSetupTitle")}
      onDismiss={dismissTwoFactorSetup}
      footer={
        <>
          <Button variant="outline" onClick={dismissTwoFactorSetup}>
            {t("common.close")}
          </Button>
          <Button asChild>
            <Link
              to="/settings"
              hash="account-security"
              onClick={dismissTwoFactorSetup}
            >
              {t("workspaces.requiredDialogSettings")}
            </Link>
          </Button>
        </>
      }
    >
      <DialogDescription className="text-center text-balance">
        {t(
          teams.length > 1
            ? "workspaces.twoFactorSetupBodyMany"
            : "workspaces.twoFactorSetupBodyOne",
        )}
      </DialogDescription>
      <RequirementTeams teams={teams} />
    </RequirementDialog>
  );
}
