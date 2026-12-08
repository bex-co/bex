import { Link, useNavigate } from "@tanstack/react-router";
import { ShieldCheck } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { DialogDescription } from "@/common/components/ui/dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  RequirementDialog,
  RequirementTeams,
  type RequirementTeam,
} from "@/features/workspaces/components/requirement-dialog";
import { dismissTwoFactorSetup } from "@/features/workspaces/lib/two-factor-setup-dismissal";

/**
 * Render's "Enable two-factor authentication to access this team" dialog
 * (w1/259, `required-2fa-active-team`), shown when bex-api refuses the
 * selected workspace, or an org's own pages, with `WORKSPACE_2FA_REQUIRED`
 * (docs/ADR012-auth.md 9a, 9c).
 *
 * As on Render: the 2FA icon, the heading, the row naming who refused, why,
 * and one "Go to settings" (account security, where a second factor is set
 * up). Closing it any other way goes there too, and either counts as having
 * dismissed the setup reminder.
 */
export function TwoFactorRequiredDialog({
  owner,
}: {
  owner: RequirementTeam | null;
}) {
  const { t } = useTranslations();
  const navigate = useNavigate();

  return (
    <RequirementDialog
      testId="two-factor-required"
      icon={<ShieldCheck className="size-8" />}
      title={t("workspaces.twoFactorRequiredTitle")}
      onDismiss={() => {
        dismissTwoFactorSetup();
        void navigate({ to: "/settings", hash: "account-security" });
      }}
      footer={
        <Button asChild>
          <Link
            to="/settings"
            hash="account-security"
            onClick={dismissTwoFactorSetup}
          >
            {t("workspaces.requiredDialogSettings")}
          </Link>
        </Button>
      }
    >
      <RequirementTeams teams={[owner]} />
      <DialogDescription className="text-center text-balance">
        {t("workspaces.twoFactorRequiredBody")}
      </DialogDescription>
    </RequirementDialog>
  );
}
