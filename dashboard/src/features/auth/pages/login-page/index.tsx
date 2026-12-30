import { useEffect } from "react";
import {
  useLoaderData,
  useNavigate,
  useRouter,
  useSearch,
} from "@tanstack/react-router";
import { Login } from "@ory/elements-react/theme";
import { useOryFlow, clearStoredOryFlow } from "@/common/hooks/use-ory-flow";
import { useOryConfig } from "@/common/lib/ory/config";
import { oryLoginFormOverrides } from "@/common/lib/ory/login-form-overrides";
import { appSignInPath } from "@/common/lib/auth/auth";
import { safeNext } from "@/common/lib/safe-next";
import { stashAuthNext, clearAuthNext } from "@/features/auth/lib/auth-next";
import { LoginWidgetSkeleton } from "@/common/components/route-skeletons";
import { useRememberSsoProviders } from "@/features/auth/hooks/use-remember-sso-providers";
import { useSignedInMeanwhile } from "@/features/auth/hooks/use-signed-in-meanwhile";
import { useRootContext } from "@/common/hooks/use-root-context";
import { useTranslations } from "@/common/hooks/use-translations";
import { invalidateSessionCache } from "@/common/server-fn/session";
import { getClient } from "@/common/apollo/client";
import { forgetTabAccount } from "@/common/lib/ory/tab-account";
import { AlreadySignedIn } from "@/features/auth/components/already-signed-in";
import { AuthPageShell } from "@/features/auth/components/auth-page-shell";
import { AuthorizationEnded } from "@/features/auth/components/authorization-ended";
import { AuthorizationUnavailable } from "@/features/auth/components/authorization-unavailable";
import { useAuthFeatures } from "@/features/auth/components/auth-page-shell/auth-features";
import { JoinSentence } from "@/features/invites/join-sentence";
import { useSignedOutInviteName } from "@/features/invites/use-signed-out-invite";
import { sessionTraitEmail } from "@/features/onboarding/lib/email-verification";

export default function LoginPage() {
  const navigate = useNavigate();
  const router = useRouter();
  const search = useSearch({ from: "/auth/login" });
  const ssoProviders = useLoaderData({ from: "/auth/login" });
  // `next` is attacker-controllable (it's in the URL). Normalize it to a
  // same-origin relative path before it becomes a navigate href, as useOryFlow
  // does before it becomes the Ory return_to — otherwise it's an open redirect
  // (safe-next.ts).
  const nextTarget = safeNext(search.next);
  const flow = useOryFlow("login", search.flow, {
    returnTo: search.next,
    loginChallenge: search.login_challenge,
    aal: search.aal,
  });
  useRememberSsoProviders(flow);
  const { t } = useTranslations();
  const signedInAs = sessionTraitEmail(useRootContext().session);
  const { signedInMeanwhile, onValidationError } =
    useSignedInMeanwhile("login");
  const authFeatures = useAuthFeatures();
  const oryConfig = useOryConfig();
  // With an invite pending in the tab, the page names it, as Render's
  // sign-in page does (w10/m1207).
  const invitedTo = useSignedOutInviteName();

  // ADR075 D8 (w6/m42): an unverified identity's login attempt is refused by
  // Kratos's require_verified_address hook, and Ory Elements full-page-redirects
  // to /auth/verification?flow=… — a URL Kratos builds, which drops `?next=`.
  // Stash the guarded target so the verification page can carry it back to
  // login; a successful login clears the relay below (any stash is stale then).
  // A sign-in a client began (the CLI, an agent) comes back to this page with
  // its challenge.
  const comeBackTo = search.login_challenge
    ? appSignInPath(search.login_challenge)
    : search.next;
  useEffect(() => {
    stashAuthNext(comeBackTo);
  }, [comeBackTo]);

  if (flow === "unavailable") {
    return <AuthorizationUnavailable features={authFeatures} />;
  }
  if (flow === "ended") {
    return <AuthorizationEnded features={authFeatures} />;
  }
  // Not for everyone signed in: an app can ask them for the password again.
  if (signedInMeanwhile && signedInAs) {
    return (
      <AlreadySignedIn
        email={signedInAs}
        why={t("auth.loginSignedInSubtitle", { email: signedInAs })}
        features={authFeatures}
        search={signedInMeanwhile}
      />
    );
  }

  return (
    <AuthPageShell
      title={t("auth.loginTitle")}
      subtitle={
        invitedTo ? (
          <JoinSentence action="signIn" name={invitedTo} />
        ) : (
          t("auth.loginSubtitle")
        )
      }
      features={authFeatures}
    >
      {flow ? (
        <Login
          flow={flow}
          config={oryConfig}
          components={oryLoginFormOverrides}
          onValidationError={onValidationError}
          onSuccess={async () => {
            clearStoredOryFlow("login");
            clearAuthNext();
            // Drop any data cached for a prior account before the new session
            // begins — the CSR Apollo client is a module singleton that survives
            // logout/login, so without this the next account could read the
            // previous one's cached workspaces/resources (codex-security #24).
            await getClient().clearStore();
            // The tab holds nothing now, so the account signing in here becomes
            // its own instead of reloading it (tab-account.ts).
            forgetTabAccount();
            // See register-page: root's beforeLoad cached the (unauthenticated)
            // session on first load — refetch it before navigating.
            invalidateSessionCache();
            await router.invalidate();
            // `next` goes in `href`, not `to`: it is an arbitrary href and may
            // carry a query string (the OAuth consent bounce sends
            // `/auth/consent?consent_challenge=…`), which `to` would swallow
            // into the pathname. `href` wins over `to` when set, so `to` is
            // just the fallback. `nextTarget` is already same-origin-normalized.
            void navigate({ to: "/", href: nextTarget });
          }}
        />
      ) : (
        <LoginWidgetSkeleton ssoProviders={ssoProviders} />
      )}
    </AuthPageShell>
  );
}
