import { createFileRoute, useChildMatches } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  createSlugCasePath,
  redirectPreservingSuffix,
} from "@/common/lib/render-alias";
import { ServiceCreatePageSkeleton } from "@/common/components/route-skeletons";
import { NewServicePage } from "@/features/services/pages/new-service-page";
import { prefetchCreatePage } from "@/common/lib/create-page-prefetch";
import { InstanceTypesDocument } from "@/graphql/definitions";
import {
  DEFAULT_SERVICE_TYPE,
  parseNewServiceSearch,
  serviceTypeFromCreatePath,
} from "@/features/services/lib/create-context";

/**
 * The service create page at Render's own URLs — `/web/new`, `/pserv/new`,
 * `/worker/new`, `/cron/new`, `/static/new` (live capture 2026-11-21) — one
 * pathless layout over the five, so the breadcrumb's type switch moves
 * between them without remounting the form (the draft survives, w6/045).
 * Each child route only names its path and its tab title; this layout renders
 * the page for the type its path names. Another case of the type (`/WEB/new`)
 * matches here too and moves to the lower-case URL with the query, as Render's
 * loader moves it: in the browser, since a server redirect cannot see the
 * hash and the browser would carry it along (w1/244).
 */
export const Route = createFileRoute("/_serviceCreate")({
  staticData: { chrome: true },
  component: ServiceCreateLayout,
  pendingComponent: ServiceCreatePageSkeleton,
  ssr: ({ location }) => !createSlugCasePath(location.pathname),
  beforeLoad: (args) => {
    const lowerCase = createSlugCasePath(args.location.pathname);
    if (lowerCase) redirectPreservingSuffix(lowerCase, args.location, "query");
    requireAuth()(args);
  },
  loader: (args) =>
    prefetchCreatePage(args, {
      catalog: InstanceTypesDocument,
      git: true,
      firstResource: true,
      dataCenter: true,
    }),
  validateSearch: parseNewServiceSearch,
});

function ServiceCreateLayout() {
  // The committed child's path, not `location`: the location moves as soon as
  // a navigation away starts, while this page is still on screen.
  const serviceType = useChildMatches({
    select: (matches) =>
      serviceTypeFromCreatePath(matches[0]?.pathname ?? "") ??
      DEFAULT_SERVICE_TYPE,
  });
  return (
    <NewServicePage serviceType={serviceType} search={Route.useSearch()} />
  );
}
