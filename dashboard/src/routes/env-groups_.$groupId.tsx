import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { EnvGroupDocument } from "@/graphql/definitions";
import {
  loadRouteResource,
  RESOURCE_STATE_TITLE_OPTIONS,
  routeResourceTitle,
  titleHead,
  titleLoaderErrorPolicy,
  titleLoaderFetchPolicy,
  translatedText,
} from "@/common/lib/document-head";
import { EnvGroupDetailPage } from "@/features/env-groups/pages/env-group-detail-page";

// The trailing underscore in this file route deliberately escapes the
// /env-groups list route's component hierarchy while preserving the public URL.
// The list is a page, not a layout, so nesting the detail beneath it would leave
// the list mounted because it has no <Outlet />.
export const Route = createFileRoute("/env-groups_/$groupId")({
  staticData: { chrome: true },
  component: EnvGroupDetailPage,
  // The page doubles as its own pending state at 0ms: it renders full
  // chrome + its skeleton stack while its Apollo read loads (tolerating the
  // absent loaderData), so the title-loader wait shows the real frame
  // instead of the router-level blank that used to flash white.
  pendingComponent: EnvGroupDetailPage,
  pendingMs: 0,
  // The pending frame is (or renders) the page itself: keep it in the page's
  // chunk instead of the default reference-file placement (vite.config.ts).
  codeSplitGroupings: [
    ["component", "pendingComponent"],
    ["errorComponent"],
    ["notFoundComponent"],
  ],
  beforeLoad: requireAuth(),
  loader: ({ context, params, cause }) =>
    loadRouteResource(
      () =>
        context.client.query({
          query: EnvGroupDocument,
          variables: { id: params.groupId },
          fetchPolicy: titleLoaderFetchPolicy(cause),
          errorPolicy: titleLoaderErrorPolicy(cause),
        }),
      (data) => (data?.envGroup?.name?.trim() ? data.envGroup : null),
    ),
  head: ({ loaderData, match }) =>
    titleHead(
      routeResourceTitle(
        loaderData,
        (group) => [group.name, translatedText("envGroups.resourceType")],
        RESOURCE_STATE_TITLE_OPTIONS,
      ),
      match,
    ),
});
