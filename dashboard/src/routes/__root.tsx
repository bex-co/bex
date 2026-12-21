import { createRootRouteWithContext, redirect } from "@tanstack/react-router";
import type { RouterContext } from "@/router";
import NotFoundPage from "@/common/root-route/not-found-page";
import ErrorPage from "@/common/root-route/error-page";
import { ShellComponent } from "@/common/root-route/shell-component";
import { RootComponent } from "@/common/root-route/root-component";
import { fetchSession } from "@/common/server-fn/session";
import { detectLanguage } from "@/i18n/detect-language";
import { ensureLanguageOn } from "@/i18n/init";
import { getActiveI18n } from "@/i18n/request-scope";
import { getDashboardOrigin, globalMetadata } from "@/common/lib/document-head";
import { pendingInvitationDestination } from "@/features/invites/redirect-pending-invitation";
import {
  getPersistedWorkspaceId,
  getPersistedWorkspaceShape,
} from "@/features/workspaces/lib/selection";
import { hasVerifiedSession } from "@/features/onboarding/lib/email-verification";
import { preloadContextualRailForMatches } from "@/common/components/dashboard-layout/contextual-rails";

import appCssHref from "../style.css?url";

export const Route = createRootRouteWithContext<RouterContext>()({
  notFoundComponent: NotFoundPage,
  errorComponent: ErrorPage,
  shellComponent: ShellComponent,
  component: RootComponent,
  beforeLoad: async ({ matches, location, preload }) => {
    const language = detectLanguage();
    const sessionPromise = fetchSession();
    // Resolve the target contextual rail before a child route's pendingMs: 0
    // switches matches onto the destination params, so the outgoing sidebar
    // holds until the destination rail can render synchronously (w3/170).
    const railPromise = preloadContextualRailForMatches(
      location.pathname,
      matches,
    ).catch(() => {});
    const dashboardOrigin = getDashboardOrigin();
    // Applied before this route's component renders (both on the server and
    // on the client's initial hydration pass) so the first render on each
    // side uses the same language — no hydration mismatch. Skipped when
    // unchanged (the common case past the first navigation) to avoid paying
    // i18next's resource-swap/subscriber-notify cost on every route change;
    // run alongside the (independent) session fetch rather than after it.
    // `getActiveI18n()` is this request's own instance on the server (never the
    // shared singleton — that is what let a concurrent request clobber the
    // rendered language, w6/m103 Bug B) and the singleton on the client.
    const activeI18n = getActiveI18n();
    if (activeI18n.language !== language) {
      // Lazy-loaded non-default catalog must be registered before the switch,
      // or SSR/first render would show raw keys (w9/m60 t003).
      await ensureLanguageOn(activeI18n, language);
      await activeI18n.changeLanguage(language);
    }
    // `aal2Required` rides along with the session: it is the same whoami call's
    // other answer (a live session that owes a second factor), and `requireAuth`
    // needs it to redirect to the step-up (w4/m17).
    const { session, aal2Required } = await sessionPromise;
    await railPromise;
    const verified = hasVerifiedSession(session);
    const invitation = pendingInvitationDestination({
      // A pending invitation is reviewed after verification (ADR075
      // § Invitation precedence): an unverified session meets the
      // verification wall first, whose success continues to the dashboard
      // home, where the link's invite dialog opens (w10/m1115).
      authenticated: verified,
      eligible: matches.some((match) => match.staticData?.chrome),
      preload,
      pathname: location.pathname,
    });
    if (invitation) throw redirect({ to: invitation, replace: true });
    const workspaceId = verified ? getPersistedWorkspaceId() : null;
    const workspaceShape = verified
      ? getPersistedWorkspaceShape(workspaceId)
      : null;
    return {
      session,
      aal2Required,
      language,
      dashboardOrigin,
      // Route loaders scope their reads to this workspace. bex-api refuses an
      // unverified session's every request, so there is no workspace until
      // verification; its success navigation re-runs this (w6/079).
      workspaceId,
      // Capture the persisted workspace shape alongside the selection id once
      // per load so SSR and client hydration render the exact same pending
      // frame even if a background effect writes or updates the shape cookie in
      // flight (w3-routine/229).
      workspaceShape,
    };
  },
  loader: ({ context }) => {
    return {
      session: context.session,
      language: context.language,
      dashboardOrigin: context.dashboardOrigin,
      workspaceId: context.workspaceId,
      workspaceShape: context.workspaceShape,
    };
  },
  head: ({ loaderData }) => ({
    ...globalMetadata(
      loaderData?.dashboardOrigin,
      loaderData?.language ?? "en",
    ),
    links: [
      // appCssHref must stay the first head stylesheet: both it and Ory's theme
      // sheet declare @layer, and layer precedence is set by declaration order.
      // The Ory sheet itself no longer ships on every page — only the routes
      // that render Ory flow components add it via `oryThemeLink`
      // (common/lib/ory/theme-styles.ts), and the router emits route head links
      // after the root's, so its `ory-elements` layer is still declared after
      // Tailwind's `base` there (or our preflight would outrank Ory's component
      // styles and unstyle its forms). style.css's token bridge still wins from
      // first position because it's unlayered (see the bridge block there).
      // Serving via `?url` keeps ~204 KiB raw of CSS out of both the JS entry
      // chunk and every uncacheable SSR HTML response (w36/m1146 t004).
      {
        rel: "stylesheet",
        href: appCssHref,
      },
      {
        rel: "icon",
        href: "/favicon.ico",
      },
      {
        rel: "apple-touch-icon",
        href: "/logo.png",
      },
    ],
  }),
});
