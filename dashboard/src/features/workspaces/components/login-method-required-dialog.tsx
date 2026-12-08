import { Link, useNavigate } from "@tanstack/react-router";
import { KeyRound, LogIn } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { DialogDescription } from "@/common/components/ui/dialog";
import { SsoProviderLogo } from "@/common/components/sso-provider-logos";
import { useSignOut } from "@/common/hooks/use-sign-out";
import { useTranslations } from "@/common/hooks/use-translations";
import { disjunctionList } from "@/common/lib/format/language";
import {
  RequirementDialog,
  RequirementTeams,
  type RequirementTeam,
} from "@/features/workspaces/components/requirement-dialog";
import {
  METHOD_NAME_KEYS,
  type LoginMethod,
} from "@/features/workspaces/lib/required-login-methods";

/** One method's own mark; a choice of methods is Render's sign-in arrow. */
function MethodIcon({ methods }: { methods: readonly LoginMethod[] }) {
  const only = methods.length === 1 ? methods[0] : null;
  return only === "google" ? (
    <SsoProviderLogo provider="google" label="Google" size={32} />
  ) : only === "pwd" ? (
    <KeyRound className="size-8" />
  ) : (
    <LogIn className="size-8" />
  );
}

/**
 * Render's "Sign in with … to access this team" dialog (w1/219,
 * `required-login-method-active-team`), shown when bex-api refuses the
 * selected workspace, or an org's own pages, because this sign-in is not one
 * the login requirement allows (`WORKSPACE_GOOGLE_LOGIN_REQUIRED`,
 * `WORKSPACE_LOGIN_METHOD_REQUIRED`; docs/ADR012-auth.md 9b, 9c).
 *
 * As on Render: the methods' icon, "Sign in with {methods} to access this
 * team", the row naming who refused, "This team requires {methods}. …", then
 * "Go to settings" (account security) and "Sign out and sign in again".
 * Closing it any other way goes to account security too, where nothing is
 * walled.
 */
export function LoginMethodRequiredDialog({
  loginMethods,
  owner,
}: {
  loginMethods: readonly LoginMethod[];
  owner: RequirementTeam | null;
}) {
  const { t, i18n } = useTranslations();
  const navigate = useNavigate();
  const { signOut, signingOut } = useSignOut();
  const methods = disjunctionList(i18n.language).format(
    loginMethods.map((method) => t(METHOD_NAME_KEYS[method])),
  );

  return (
    <RequirementDialog
      testId="login-method-required"
      icon={<MethodIcon methods={loginMethods} />}
      title={t("workspaces.loginMethodRequiredTitle", { methods })}
      onDismiss={() =>
        void navigate({ to: "/settings", hash: "account-security" })
      }
      footer={
        <>
          <Button asChild variant="outline">
            <Link to="/settings" hash="account-security">
              {t("workspaces.requiredDialogSettings")}
            </Link>
          </Button>
          <Button loading={signingOut} onClick={signOut}>
            {t("workspaces.loginMethodRequiredSignOut")}
          </Button>
        </>
      }
    >
      <RequirementTeams teams={[owner]} />
      <DialogDescription className="text-center text-balance">
        {t("workspaces.loginMethodRequiredBody", { methods })}
      </DialogDescription>
    </RequirementDialog>
  );
}
