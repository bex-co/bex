import { createFileRoute } from "@tanstack/react-router";
import { translatedTitleHead } from "@/common/lib/document-head";
import { oryThemeLink } from "@/common/lib/ory/theme-styles";
import ForgotPasswordPage from "@/features/auth/pages/forgot-password-page";
import { RecoveryRouteSkeleton } from "@/common/components/route-skeletons";

export const Route = createFileRoute("/auth/forgot-password")({
  component: ForgotPasswordPage,
  pendingComponent: RecoveryRouteSkeleton,
  validateSearch: (search: Record<string, unknown>) => ({
    flow: typeof search.flow === "string" ? search.flow : undefined,
    // The app's sign-in that the reset began in, and goes on to.
    login_challenge:
      typeof search.login_challenge === "string"
        ? search.login_challenge
        : undefined,
  }),
  head: ({ match }) => ({
    ...translatedTitleHead("auth.forgotPasswordTitle", match),
    links: [oryThemeLink],
  }),
});
