import { Button } from "@/common/components/ui/button";
import { useIsAuthenticated } from "@/common/hooks/use-is-authenticated";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  AuthPageShell,
  type AuthPageShellProps,
} from "@/features/auth/components/auth-page-shell";

/**
 * An app's sign-in that Hydra no longer takes: half an hour has passed since the
 * app asked, or a link names a request Hydra does not know. Only the app can ask
 * again, so the page sends the person there. Someone who entered a new account's
 * code too late has that account, and is told so.
 *
 * There is no link to the app: Hydra answers nothing about such a request, not
 * even which app it was for.
 */
export function AuthorizationEnded({
  features,
}: Pick<AuthPageShellProps, "features">) {
  const { t } = useTranslations();
  const signedIn = useIsAuthenticated();
  return (
    <AuthPageShell
      title={t("auth.consentExpiredTitle")}
      subtitle={t(
        signedIn
          ? "auth.consentExpiredAccountReady"
          : "auth.consentExpiredSubtitle",
      )}
      features={features}
    >
      <div className="flex justify-center">
        <Button asChild variant="outline">
          <a href="/">{t("common.goHome")}</a>
        </Button>
      </div>
    </AuthPageShell>
  );
}
