import type { ComponentProps } from "react";
import { Loader2 } from "lucide-react";
import { EmailText } from "@/common/components/email-address";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  AuthPageShell,
  type AuthPageShellProps,
} from "@/features/auth/components/auth-page-shell";
import { useSwitchAccount } from "@/features/auth/hooks/use-switch-account";

export function UseAnotherAccountButton({
  signOut,
  signingOut,
  disabled,
  variant,
  children,
}: ReturnType<typeof useSwitchAccount> &
  Pick<ComponentProps<typeof Button>, "variant" | "children">) {
  const { t } = useTranslations();
  return (
    <Button
      type="button"
      variant={variant}
      className="h-auto min-h-9 whitespace-normal"
      aria-busy={signingOut}
      disabled={disabled}
      onClick={signOut}
    >
      {signingOut && <Loader2 className="animate-spin" />}
      {children ?? t("auth.consentUseAnotherAccount")}
    </Button>
  );
}

/**
 * Which account goes on: the one this browser is signed in with, or another
 * one, for which it is signed out before it goes to `switchAccountUrl`.
 */
export function ChooseAccount({
  email,
  switchAccountUrl,
  switchAccountLabel,
  onContinue,
  ...page
}: Pick<AuthPageShellProps, "title" | "subtitle" | "features"> & {
  email: string;
  switchAccountUrl: string | undefined;
  switchAccountLabel?: string;
  onContinue: () => void;
}) {
  const { t } = useTranslations();
  const switchAccount = useSwitchAccount(switchAccountUrl);
  return (
    <AuthPageShell {...page}>
      <div className="grid gap-3">
        <Button
          type="button"
          className="h-auto min-h-9 whitespace-normal break-all"
          disabled={switchAccount.disabled}
          onClick={onContinue}
        >
          <EmailText>{t("auth.consentContinueAs", { email })}</EmailText>
        </Button>
        <UseAnotherAccountButton {...switchAccount} variant="outline">
          {switchAccountLabel}
        </UseAnotherAccountButton>
      </div>
    </AuthPageShell>
  );
}
