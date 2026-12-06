import { useRef } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { KeyRound, LogIn } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Skeleton } from "@/common/components/ui/skeleton";
import { SsoProviderLogo } from "@/common/components/sso-provider-logos";
import { useSignOut } from "@/common/hooks/use-sign-out";
import { useTranslations } from "@/common/hooks/use-translations";
import { disjunctionList } from "@/common/lib/format/language";
import { WorkspaceAvatar } from "@/features/avatars/components/avatar";
import {
  METHOD_NAME_KEYS,
  type LoginMethod,
} from "@/features/workspaces/lib/required-login-methods";

/** One method's own mark; a choice of methods is Render's sign-in arrow. */
function MethodIcon({ methods }: { methods: readonly LoginMethod[] }) {
  const only = methods.length === 1 ? methods[0] : null;
  return (
    <div
      aria-hidden="true"
      data-slot="login-method-icon"
      className="mt-2 flex size-8 items-center justify-center text-primary"
    >
      {only === "google" ? (
        <SsoProviderLogo provider="google" label="Google" size={32} />
      ) : only === "pwd" ? (
        <KeyRound className="size-8" />
      ) : (
        <LogIn className="size-8" />
      )}
    </div>
  );
}

/** What the dialog's one row names: the refused workspace, or on an org's
 *  own pages the org. */
interface LoginMethodRequiredOwner {
  id: string;
  name: string;
  avatarURL?: string | null;
}

/**
 * Render's "Sign in with … to access this team" dialog (w1/219, Render's
 * `index` chunk, `required-login-method-active-team`), shown when bex-api
 * refuses the selected workspace, or an org's own pages, because this sign-in
 * is not one the login requirement allows (`WORKSPACE_GOOGLE_LOGIN_REQUIRED`,
 * `WORKSPACE_LOGIN_METHOD_REQUIRED`; docs/ADR012-auth.md 9b, 9c).
 *
 * As on Render: the methods' icon, "Sign in with {methods} to access this
 * team", the row naming who refused (avatar and name), "This team requires
 * {methods}. …", then "Go to settings" (account security) and "Sign out and
 * sign in again". It has no corner close: closing it any other way (Escape,
 * the backdrop) goes to account security too, where nothing is walled. An
 * `owner` still loading holds its row's place with a placeholder.
 */
export function LoginMethodRequiredDialog({
  loginMethods,
  owner,
}: {
  loginMethods: readonly LoginMethod[];
  owner: LoginMethodRequiredOwner | null;
}) {
  const { t, i18n } = useTranslations();
  const navigate = useNavigate();
  const { signOut, signingOut } = useSignOut();
  const methods = disjunctionList(i18n.language).format(
    loginMethods.map((method) => t(METHOD_NAME_KEYS[method])),
  );

  // Render's modal focuses its first control, "Go to settings"; Radix would
  // skip the link and land on signing out, which Enter would then press.
  const settingsLink = useRef<HTMLAnchorElement>(null);

  function goToSettings(open: boolean) {
    if (open) return;
    void navigate({ to: "/settings", hash: "account-security" });
  }

  return (
    <Dialog open onOpenChange={goToSettings}>
      <DialogContent
        data-testid="login-method-required"
        className="sm:max-w-xl"
        showCloseButton={false}
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          settingsLink.current?.focus();
        }}
      >
        <DialogHeader className="items-center text-center text-balance sm:text-center">
          <MethodIcon methods={loginMethods} />
          <DialogTitle className="mt-2 leading-snug">
            {t("workspaces.loginMethodRequiredTitle", { methods })}
          </DialogTitle>
        </DialogHeader>
        <ul className="min-w-0 rounded-lg border">
          <li className="flex min-w-0 items-center gap-2 p-3">
            {owner ? (
              <>
                <WorkspaceAvatar
                  id={owner.id}
                  name={owner.name}
                  imageURL={owner.avatarURL}
                />
                <span className="min-w-0 truncate text-sm">{owner.name}</span>
              </>
            ) : (
              <>
                <Skeleton className="size-6 shrink-0 rounded-full" />
                <Skeleton className="h-4 w-32 max-w-full" />
              </>
            )}
          </li>
        </ul>
        <DialogDescription className="text-center text-balance">
          {t("workspaces.loginMethodRequiredBody", { methods })}
        </DialogDescription>
        <DialogFooter className="sm:[&>:first-child:not(:only-child)]:mr-auto">
          <Button asChild variant="outline">
            <Link ref={settingsLink} to="/settings" hash="account-security">
              {t("workspaces.loginMethodRequiredSettings")}
            </Link>
          </Button>
          <Button loading={signingOut} onClick={signOut}>
            {t("workspaces.loginMethodRequiredSignOut")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
