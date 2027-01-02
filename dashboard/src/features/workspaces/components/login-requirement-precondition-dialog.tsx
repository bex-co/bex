import type { RefObject } from "react";
import { Link } from "@tanstack/react-router";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import type { WorkspaceLoginRequirement } from "@/common/apollo/auth-error-link";
import { useTranslations } from "@/common/hooks/use-translations";
import { useGoogleSignIn } from "@/features/auth/hooks/use-google-sign-in";
import { ACCOUNT_TWO_FACTOR_HASH } from "@/features/auth/lib/account-security";
import { WarningNoticeDialog } from "@/features/workspaces/components/warning-notice-dialog";
import { LOGIN_REQUIREMENT_SETTINGS } from "@/features/workspaces/lib/login-requirements";

/**
 * Render's precondition dialog (w1/m755,
 * docs/render-artifacts/workspace-2fa-reminders.md): an admin who turns a
 * login requirement on without meeting it themselves reads why they cannot,
 * instead of a confirmation they could not complete. Close, and the way to
 * meet it: "Go to settings" opens account security, where they enable 2FA;
 * "Sign in with Google" signs this session in with Google and comes back to
 * the page (bex's action, w7/m465, where Render's signs out).
 */
export function LoginRequirementPreconditionDialog({
  requirement,
  open,
  onOpenChange,
  title,
  description,
  closeButtonLabel,
  returnFocusRef,
}: {
  requirement: WorkspaceLoginRequirement;
  open: boolean;
  onOpenChange: (next: boolean) => void;
  /** The org Security section's words (w1/m792), in place of the
   *  workspace's. */
  title?: string;
  description?: string;
  closeButtonLabel?: string;
  returnFocusRef?: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslations();
  const setting = LOGIN_REQUIREMENT_SETTINGS[requirement];
  const google = useGoogleSignIn();
  return (
    <WarningNoticeDialog
      open={open}
      onOpenChange={onOpenChange}
      title={title ?? t(setting.preconditionTitleKey)}
      description={description ?? t(setting.preconditionBodyKey)}
      closeButtonLabel={closeButtonLabel}
      returnFocusRef={returnFocusRef}
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
          >
            {t("common.close")}
          </Button>
          {requirement === "googleLogin" ? (
            <Button
              type="button"
              disabled={google.busy}
              onClick={() => void google.start()}
            >
              {google.busy ? <Loader2 className="animate-spin" /> : null}
              {t("workspaces.googleLoginSignIn")}
            </Button>
          ) : (
            <Button asChild>
              <Link to="/settings" hash={ACCOUNT_TWO_FACTOR_HASH}>
                {t("workspaces.loginPreconditionActionTwoFactor")}
              </Link>
            </Button>
          )}
        </>
      }
    >
      {requirement === "googleLogin" && google.failed ? (
        <p role="alert" className="text-destructive text-center text-sm">
          {t("workspaces.googleLoginSignInError")}
        </p>
      ) : null}
    </WarningNoticeDialog>
  );
}
