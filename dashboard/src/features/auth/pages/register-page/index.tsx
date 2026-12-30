import { useLoaderData, useRouter, useSearch } from "@tanstack/react-router";
import { FlowType } from "@ory/client-fetch";
import { Registration } from "@ory/elements-react/theme";
import { useOryFlow, clearStoredOryFlow } from "@/common/hooks/use-ory-flow";
import { EmailText } from "@/common/components/email-address";
import { useOryConfig } from "@/common/lib/ory/config";
import { oryRegistrationFormOverrides } from "@/common/lib/ory/registration-form-overrides";
import { SIGNED_IN_MEANWHILE_MESSAGE_ID } from "@/common/lib/ory/submit-unanswered";
import { appSignInPath } from "@/common/lib/auth/auth";
import { currentHref, safeNext } from "@/common/lib/safe-next";
import { trackEvent } from "@/common/lib/telemetry";
import { invalidateSessionCache } from "@/common/server-fn/session";
import { stashAuthNext } from "@/features/auth/lib/auth-next";
import { RegistrationWidgetSkeleton } from "@/common/components/route-skeletons";
import { useRememberSsoProviders } from "@/features/auth/hooks/use-remember-sso-providers";
import { useRootContext } from "@/common/hooks/use-root-context";
import { useTranslations } from "@/common/hooks/use-translations";
import { AuthPageShell } from "@/features/auth/components/auth-page-shell";
import { AuthorizationEnded } from "@/features/auth/components/authorization-ended";
import { AuthorizationUnavailable } from "@/features/auth/components/authorization-unavailable";
import { ChooseAccount } from "@/features/auth/components/choose-account";
import { useAuthFeatures } from "@/features/auth/components/auth-page-shell/auth-features";
import { JoinSentence } from "@/features/invites/join-sentence";
import { useSignedOutInviteName } from "@/features/invites/use-signed-out-invite";
import { sessionTraitEmail } from "@/features/onboarding/lib/email-verification";

export default function RegisterPage() {
  const router = useRouter();
  const search = useSearch({ from: "/auth/sign-up" });
  const ssoProviders = useLoaderData({ from: "/auth/sign-up" });
  const flow = useOryFlow("registration", search.flow, {
    loginChallenge: search.login_challenge,
    returnTo: search.next,
  });
  useRememberSsoProviders(flow);
  const { t } = useTranslations();
  const signedInAs = sessionTraitEmail(useRootContext().session);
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

  // Kratos takes no step of a sign-up once another tab signed the browser in,
  // not even the right code. The person decides who goes on, so that an app
  // never gets the other tab's account without a word.
  if (flow && signedInAs) {
    return (
      <ChooseAccount
        title={t("auth.registerSignedInTitle")}
        subtitle={
          <EmailText role="alert" className="break-words">
            {t("auth.registerSignedInSubtitle", { email: signedInAs })}
          </EmailText>
        }
        features={authFeatures}
        email={signedInAs}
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
          onValidationError={async ({ flow: refused }) => {
            if (
              refused.ui.messages?.some(
                ({ id }) => id === SIGNED_IN_MEANWHILE_MESSAGE_ID,
              )
            ) {
              // The sign-up is over, and the root route learns who is signed in.
              clearStoredOryFlow("registration");
              invalidateSessionCache();
              await router.invalidate();
            }
          }}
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
