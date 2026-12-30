import { useSearch } from "@tanstack/react-router";
import { Recovery } from "@ory/elements-react/theme";
import { useOryFlow } from "@/common/hooks/use-ory-flow";
import { appSignInPath } from "@/common/lib/auth/auth";
import { useOryConfig } from "@/common/lib/ory/config";
import { oryRecoveryFormOverrides } from "@/common/lib/ory/auth-form-overrides";
import { AuthWidgetSkeleton } from "@/common/components/auth-route-skeletons";
import { useTranslations } from "@/common/hooks/use-translations";
import { AlreadySignedIn } from "@/features/auth/components/already-signed-in";
import { AuthPageShell } from "@/features/auth/components/auth-page-shell";

/**
 * Forgot-password page — Kratos's recovery flow. Submitting an email sends a
 * recovery code; entering the code establishes a privileged session and
 * redirects to the settings flow (see reset-password-page) to set a new
 * password.
 *
 * A reset goes on to what the sign-in was for after the password: Kratos hands
 * the flow's `return_to` on to that settings flow. That is the page in `next`, or
 * an app's sign-in, whose address asks someone signed in for nothing but the
 * approval. The app goes first, as it does at a sign-in.
 *
 * Kratos resets no password in a browser that is signed in, not even that
 * account's own. The page then says so, and signing out leads back to it.
 */
export default function ForgotPasswordPage() {
  const search = useSearch({ from: "/auth/forgot-password" });
  const flow = useOryFlow("recovery", search.flow, {
    returnTo: search.login_challenge
      ? appSignInPath(search.login_challenge)
      : search.next,
  });
  const { t } = useTranslations();
  const oryConfig = useOryConfig();

  if (flow && "signedInAs" in flow) {
    return (
      <AlreadySignedIn
        email={flow.signedInAs}
        why={t("auth.forgotPasswordSignedInSubtitle", {
          email: flow.signedInAs,
        })}
        switchAccountLabel={t("auth.forgotPasswordSignOut")}
        search={search}
      />
    );
  }

  return (
    <AuthPageShell
      title={t("auth.forgotPasswordTitle")}
      subtitle={t("auth.forgotPasswordSubtitle")}
    >
      {flow ? (
        <Recovery
          flow={flow}
          config={oryConfig}
          components={oryRecoveryFormOverrides}
        />
      ) : (
        <AuthWidgetSkeleton flow="recovery" />
      )}
    </AuthPageShell>
  );
}
