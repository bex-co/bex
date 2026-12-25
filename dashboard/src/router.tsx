import { createRouter as createTanStackRouter } from "@tanstack/react-router";
import { routeTree } from "./routeTree.gen";
import { getClient } from "./common/apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import ErrorPage from "@/common/root-route/error-page";
import NotFoundPage from "@/common/root-route/not-found-page";
import { pendingInvitationDestination } from "@/features/invites/redirect-pending-invitation";
import RoutePending from "@/common/root-route/route-pending";
import { parseSearchWithExactText } from "@/common/lib/search-params/exact-text";
import { installPreloadErrorReload } from "@/common/lib/preload-error-reload";
import { installClientErrorReports } from "@/common/lib/client-errors";
import { installRouterTelemetry } from "@/common/lib/telemetry-router";
import { installPageScrollReset } from "@/common/lib/scroll-reset";
import { preloadAgentPage } from "@/features/agent-sessions/lib/client-chunks";
import { preloadContextualRailForMatches } from "@/common/components/dashboard-layout/contextual-rails";
import { getActiveI18n } from "@/i18n/request-scope";
import { hydrateDocumentLanguage } from "@/i18n/hydrate-language";
import { documentCspNonce } from "@/common/lib/csp-nonce";
import { restoreCloudflareEmails } from "@/common/lib/cloudflare-email";
import { installTabAccountSync } from "@/common/lib/ory/tab-account";

export type { RouterContext } from "@/common/types/router-context";

let preloadErrorReloadInstalled = false;

export function getRouter() {
  const client = getClient();
  const router = createTanStackRouter({
    routeTree,
    scrollRestoration: true,
    // Free-text search keys keep the digits a link carried (w4/289).
    parseSearch: parseSearchWithExactText,
    // "intent" preloads a link's chunk + loader on hover; the (default) 30s
    // preloadStaleTime lets the actual click reuse that result instead of
    // re-running it (the previous explicit `0` discarded every preload, so
    // each detail navigation ran its title query twice). A preload whose chunk
    // is gone changes nothing on the page (`installPreloadErrorReload`).
    defaultPreload: "intent",
    defaultErrorComponent: ErrorPage,
    defaultNotFoundComponent: NotFoundPage,
    defaultPendingComponent: RoutePending,
    // Hold the outgoing page through quick transitions instead of swapping to
    // the pending fallback at 0ms — with the previous 0/0 every navigation
    // that wasn't same-tick unmounted the page into a DOM-less pending
    // component (a blank white document) and mounted the chrome twice. 150ms
    // covers cached chunks / memoized session reads; anything slower shows
    // RoutePending, held ≥150ms so it can't strobe for a single frame.
    defaultPendingMs: 150,
    defaultPendingMinMs: 150,
    // Every script the router renders carries the document's nonce (CSP,
    // `src/start.ts`); on the client the router reads it back from the page.
    ssr: { nonce: documentCspNonce() },
    context: {
      client,
    },
    dehydrate: () => {
      // console.log("dehydrate", client.cache.extract());
      return {
        apolloState: client.cache.extract() as Record<string, string>,
        // The language this document rendered in, which hydration loads
        // before React's first client render (w36/m1147).
        language: getActiveI18n().language,
      };
    },
    hydrate: async (data) => {
      // console.log("hydrate", data.apolloState);
      // The edge may have obfuscated the page's email addresses with a
      // decoder the script policy refuses; React must hydrate its own markup.
      restoreCloudflareEmails();
      client.cache.restore(data.apolloState as Record<string, string>);
      // Initial hydration trusts the server's beforeLoad result and does not
      // rerun it. The server cannot read tab storage: a pending link's invite
      // opens over the dashboard home (w10/m1115), so resolve that intent
      // before mounting an unrelated page. A document redirect keeps the new
      // route's SSR markup consistent; ordinary hydration stays untouched.
      // Later client navigations use the root beforeLoad redirect.
      const matches = router.matchRoutes(
        window.location.pathname,
        parseSearchWithExactText(window.location.search),
      );
      const invitation = pendingInvitationDestination({
        authenticated: true,
        eligible: matches.some((match) => match.staticData?.chrome),
        preload: false,
        pathname: window.location.pathname,
      });
      if (invitation) {
        window.location.replace(invitation);
        // Stop hydration of the old document while the new one loads.
        await new Promise<void>(() => {});
      }
      preloadAgentPage(matches);
      await Promise.all([
        // Every language's catalog is a lazy chunk (the server had the browser
        // preload the document's): load it into the singleton now, so the
        // first client render matches the server's markup instead of
        // replacing it as a whole-tree React #418 (w36/m1147).
        hydrateDocumentLanguage(data.language),
        // Resolve the matched contextual rail before React hydrates so the
        // server-rendered sidebar stays mounted instead of flashing its
        // Suspense fallback while the rail's chunk downloads (w3/170).
        preloadContextualRailForMatches(
          window.location.pathname,
          matches,
        ).catch(() => {}),
      ]);
    },
    Wrap(props) {
      return <ApolloProvider client={client}>{props.children}</ApolloProvider>;
    },
  });

  if (typeof window !== "undefined" && !preloadErrorReloadInstalled) {
    preloadErrorReloadInstalled = true;
    installPreloadErrorReload(router);
    installClientErrorReports(router);
  }
  installRouterTelemetry(router);
  installPageScrollReset(router);
  // A tab showing an account the browser is no longer signed in as reloads as
  // whoever is signed in now. Its unsaved edits belong to the earlier account,
  // so the unsaved-changes prompt does not hold the reload.
  installTabAccountSync((href) => {
    void router.navigate({
      href,
      reloadDocument: true,
      replace: true,
      ignoreBlocker: true,
    });
  });
  return router;
}
declare module "@tanstack/react-router" {
  interface Register {
    router: ReturnType<typeof getRouter>;
  }
  // Per-route opt-in to the dashboard chrome. `RootComponent` mounts the ONE
  // persistent `DashboardLayout` (sidebar + header) when any active match sets
  // `chrome: true`, and renders a bare `<Outlet/>` otherwise (auth, health,
  // redirect shims, 404). Set it on top-level authenticated routes and on each
  // detail *parent* — detail children inherit it through the match tree.
  interface StaticDataRouteOption {
    chrome?: boolean;
  }
}
