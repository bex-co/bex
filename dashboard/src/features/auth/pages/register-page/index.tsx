import { useLoaderData, useSearch } from "@tanstack/react-router";
import { FlowType } from "@ory/client-fetch";
import { Registration } from "@ory/elements-react/theme";
import { useOryFlow, clearStoredOryFlow } from "@/common/hooks/use-ory-flow";
import { useOryConfig } from "@/common/lib/ory/config";
import { oryRegistrationFormOverrides } from "@/common/lib/ory/registration-form-overrides";
import { trackEvent } from "@/common/lib/telemetry";
import { stashAuthNext } from "@/features/auth/lib/auth-next";
import { RegistrationWidgetSkeleton } from "@/common/components/route-skeletons";
import { useRememberSsoProviders } from "@/features/auth/hooks/use-remember-sso-providers";
import { useSignedInMeanwhile } from "@/features/auth/hooks/use-signed-in-meanwhile";
import { useRootContext } from "@/common/hooks/use-root-context";
import { useTranslations } from "@/common/hooks/use-translations";
import { AlreadySignedIn } from "@/features/auth/components/already-signed-in";
import { AuthPageShell } from "@/features/auth/components/auth-page-shell";
import { AuthorizationEnded } from "@/features/auth/components/authorization-ended";
import { AuthorizationUnavailable } from "@/features/auth/components/authorization-unavailable";
import { useAuthFeatures } from "@/features/auth/components/auth-page-shell/auth-features";
import { JoinSentence } from "@/features/invites/join-sentence";
import { useSignedOutInviteName } from "@/features/invites/use-signed-out-invite";
import { sessionTraitEmail } from "@/features/onboarding/lib/email-verification";

export default function RegisterPage() {
  const search = useSearch({ from: "/auth/sign-up" });
  const ssoProviders = useLoaderData({ from: "/auth/sign-up" });
  const flow = useOryFlow("registration", search.flow, {
    loginChallenge: search.login_challenge,
    returnTo: search.next,
  });
  useRememberSsoProviders(flow);
  const { t } = useTranslations();
  const signedInAs = sessionTraitEmail(useRootContext().session);
  const { onValidationError } = useSignedInMeanwhile("registration");
  const authFeatures = useAuthFeatures();
  const oryConfig = useOryConfig();
  // A signed-out invitee's emailed link lands here (w10/m1207); the page
  // names what they were invited to, as Render's sign-up page does.
  const invitedTo = useSignedOutInviteName();

  if (flow === "unavailable") {
    return <AuthorizationUnavailable features={authFeatures} />;
  }
  if (flow === "ended") {
    return <AuthorizationEnded features={authFeatures} />;
  }

  // Kratos takes no step of a sign-up from someone signed in, so this page says
  // so when it is opened for an app as well.
  if (flow && signedInAs) {
    return (
      <AlreadySignedIn
        email={signedInAs}
        why={t("auth.registerSignedInSubtitle", { email: signedInAs })}
        features={authFeatures}
        search={search}
      />
    );
  }

  return (
    <AuthPageShell
      title={t("auth.registerTitle")}
      subtitle={
        invitedTo ? (
          <JoinSentence action="signUp" name={invitedTo} />
        ) : (
          t("auth.registerSubtitle")
        )
      }
      note={invitedTo ? t("invites.useInvitedEmail") : undefined}
      features={authFeatures}
    >
      {flow ? (
        <Registration
          flow={flow}
          config={oryConfig}
          components={oryRegistrationFormOverrides}
          onValidationError={onValidationError}
          onSuccess={(event) => {
            clearStoredOryFlow("registration");
            // ADR075 D3/D8: the sign-up holds a session now, and Elements
            // follows Kratos's continue_with with a full-page redirect. NEVER
            // navigate here: racing that redirect would skip the next step.
            if (
              event.flowType === FlowType.Registration &&
              event.method === "code"
            ) {
              // The emailed code: the email is verified, and the redirect goes
              // to the password step with `next` (sign-up-code.ts).
              trackEvent("email_verified");
              return;
            }
            // A password first, where Kratos still takes one: it routes to
            // /auth/verification by a URL it builds, so the guarded `next`
            // rides the same-tab relay instead of the query string.
            stashAuthNext(search.next);
            // No cache invalidation here: Elements awaits onSuccess BEFORE its
            // continue_with redirect, and that redirect is a full page load
            // that rebuilds the Apollo/session state from scratch — awaited
            // cache work would only delay the signup hot path.
          }}
        />
      ) : (
        <RegistrationWidgetSkeleton ssoProviders={ssoProviders} />
      )}
    </AuthPageShell>
  );
}
