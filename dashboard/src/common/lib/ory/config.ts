import { useMemo } from "react";
import type {
  OryClientConfiguration,
  OryFlowComponentOverrides,
} from "@ory/elements-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { sanitizedFlowFetch } from "./sanitize-flow-nodes";

/** Ory Kratos public API base URL, reachable from the browser (docs/ADR012-auth.md). */
export const KRATOS_PUBLIC_URL =
  import.meta.env.VITE_KRATOS_PUBLIC_URL || "https://auth.bex.co";

/**
 * Kratos URL for server-side (SSR) calls, e.g. the in-cluster Service DNS
 * name (`http://kratos-public.auth.svc.cluster.local`) — the dashboard's own
 * pod reaches Kratos directly, it doesn't need to go back out through the
 * public ingress. Falls back to KRATOS_PUBLIC_URL (e.g. local dev, where SSR
 * runs on the same laptop as the browser).
 */
export const KRATOS_SSR_URL =
  import.meta.env.VITE_KRATOS_SSR_URL || KRATOS_PUBLIC_URL;

/**
 * Drives both Ory Elements' own internal flow submissions (`sdk.url`) and
 * where each flow's UI is expected to live in this app (`project.*_ui_url`).
 */
export const oryConfig: OryClientConfiguration = {
  sdk: {
    url: KRATOS_PUBLIC_URL,
    options: {
      // Production serves Kratos on this origin under /kratos/; a local run
      // may reach it on another port, which needs the cookies sent as well.
      credentials: "include",
      // Elements' own flow submits (which it re-renders inline) hit the same
      // duplicate-ui-node Kratos quirk — see sanitize-flow-nodes.ts.
      fetchApi: sanitizedFlowFetch,
    },
  },
  project: {
    name: "bex",
    // Ory Elements shows its own badge on the account experience card by
    // default — this is bex's dashboard, not a vendor widget.
    hide_ory_branding: true,
    default_redirect_url: "/",
    error_ui_url: "/auth/error",
    login_ui_url: "/auth/login",
    registration_ui_url: "/auth/sign-up",
    registration_enabled: true,
    recovery_ui_url: "/auth/forgot-password",
    recovery_enabled: true,
    settings_ui_url: "/settings",
    verification_ui_url: "/auth/verification",
    // Matches Kratos (`verification.enabled: true`, kratos.values.yaml) so Ory
    // Elements follows registration's continue_with into the verification step
    // (w1/040; false was a w5/m1 scaffold leftover from before verification
    // existed server-side).
    verification_enabled: true,
  },
};

/**
 * `oryConfig` with `intl.locale` driven by the app's current i18next
 * language, so Ory Elements' own bundled translations (which it doesn't pick
 * up from react-i18next automatically) follow the same language as the rest
 * of the app. `i18n.language` is already correct on the very first render on
 * both the server and the client (t002's beforeLoad sets it before any
 * component renders), so this needs no extra SSR handling of its own.
 */
export function useOryConfig(): OryClientConfiguration {
  const { i18n, t } = useTranslations();

  return useMemo(
    () => ({
      ...oryConfig,
      intl: {
        locale: i18n.language,
        // The identity schema's trait titles ("E-Mail", "Name") stay as
        // Kratos uses them in emails; the forms word them in the
        // dashboard's language (w4/587).
        customTranslations: {
          [i18n.language]: {
            "forms.label.traits.email": t("auth.profileEmailLabel"),
            "forms.input.placeholder.traits.email": t(
              "auth.profileEmailPlaceholder",
            ),
            "forms.label.traits.name": t("auth.profileNameLabel"),
            "forms.input.placeholder.traits.name": t(
              "auth.profileNamePlaceholder",
            ),
            // Every other field's placeholder, the password's among them:
            // Ory's zh catalog says "输入您的 密码" beside the forms' 你.
            "input.placeholder": t("auth.inputPlaceholder", {
              placeholder: "{placeholder}",
            }),
          },
        },
      },
    }),
    [i18n.language, t],
  );
}

/**
 * Every auth page already renders its own hero heading (e.g. "Welcome back")
 * above the Ory card — the card's own text-logo header would just repeat
 * "bex" a second time right below it. Pass to every flow component's
 * `components` prop to drop that redundant inner heading.
 */
export const oryHideCardLogo: OryFlowComponentOverrides = {
  Card: { Logo: () => null },
};

/**
 * `<Settings>` renders its own page-level header (project logo + a user-menu
 * avatar with settings/logout links) above the settings cards — this repeats
 * `DashboardLayout`'s own header/sidebar navigation on a page that's already
 * inside `DashboardLayout`. Drop it in favor of the page's own heading.
 */
export const oryHideSettingsPageHeader: OryFlowComponentOverrides = {
  Page: { Header: () => null },
};
