import { EmailText } from "@/common/components/email-address";
import { useTranslations } from "@/common/hooks/use-translations";
import { appSignInPath } from "@/common/lib/auth/auth";
import { currentHref, safeNext } from "@/common/lib/safe-next";
import type { AuthPageShellProps } from "@/features/auth/components/auth-page-shell";
import { ChooseAccount } from "@/features/auth/components/choose-account";

/**
 * In place of a sign-in or sign-up form that Kratos takes nothing from any
 * more, since another tab signed the browser in. The person decides who goes
 * on, so that an app never gets the other tab's account without a word.
 */
export function AlreadySignedIn({
  email,
  why,
  search,
  features,
}: Pick<AuthPageShellProps, "features"> & {
  email: string;
  /** What `email` being signed in means for the form. */
  why: string;
  /** What the form was for, from the page's address. */
  search: { login_challenge?: string; next?: string };
}) {
  const { t } = useTranslations();
  return (
    <ChooseAccount
      title={t("auth.alreadySignedInTitle")}
      subtitle={
        <EmailText role="alert" className="break-words">
          {why}
        </EmailText>
      }
      features={features}
      email={email}
      switchAccountUrl={currentHref()}
      onContinue={() =>
        window.location.assign(
          search.login_challenge
            ? appSignInPath(search.login_challenge)
            : safeNext(search.next),
        )
      }
    />
  );
}
