import { createFileRoute, redirect } from "@tanstack/react-router";
import { PasswordSetupRouteSkeleton } from "@/common/components/auth-route-skeletons";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import {
  passwordSetupRequired,
  signUpNextStep,
} from "@/features/onboarding/lib/password-setup";
import PasswordSetupPage from "@/features/onboarding/pages/password-setup-page";

/**
 * The last step of an email sign-up (ADR075 D8), in the auth-page shell like
 * the payment step after it. A session that does not owe the step, one signed
 * in with a password or a provider, goes straight on.
 */
export const Route = createFileRoute("/setup/password")({
  component: PasswordSetupPage,
  pendingComponent: PasswordSetupRouteSkeleton,
  validateSearch: (search: Record<string, unknown>) => ({
    // The guarded deep link to continue to (safeNext at read).
    next: typeof search.next === "string" ? search.next : undefined,
  }),
  beforeLoad: (ctx) => {
    requireAuth()(ctx);
    if (!passwordSetupRequired(ctx.context.session)) {
      throw redirect({ href: signUpNextStep(ctx.search.next) });
    }
  },
  head: ({ match }) =>
    translatedTitleHead("onboarding.passwordSetupTitle", match),
});
