import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  AuthPageShell,
  type AuthPageShellProps,
} from "@/features/auth/components/auth-page-shell";

/**
 * Nobody answers for an app's sign-in right now. Its request may still be open,
 * so the same address can go on with it: the login, sign-up and consent pages
 * each carry the challenge in theirs.
 */
export function AuthorizationUnavailable({
  features,
}: Pick<AuthPageShellProps, "features">) {
  const { t } = useTranslations();
  return (
    <AuthPageShell
      title={t("auth.consentUnavailableTitle")}
      subtitle={t("auth.consentUnavailableSubtitle")}
      features={features}
    >
      <div className="flex flex-wrap justify-center gap-3">
        <Button asChild variant="outline">
          <a href="/">{t("common.goHome")}</a>
        </Button>
        <Button onClick={() => window.location.reload()}>
          {t("common.tryAgain")}
        </Button>
      </div>
    </AuthPageShell>
  );
}
