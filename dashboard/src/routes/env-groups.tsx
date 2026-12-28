import { createFileRoute, redirect } from "@tanstack/react-router";
import { EnvGroupsListPageSkeleton } from "@/common/components/route-skeletons";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  translatedTitleHead,
  titleLoaderFetchPolicy,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import {
  EnvGroupsDocument,
  EnvGroupScopeIndexDocument,
} from "@/graphql/definitions";
import { EnvGroupsPage } from "@/features/env-groups/pages/env-groups-page";

export const Route = createFileRoute("/env-groups")({
  staticData: { chrome: true },
  component: EnvGroupsPage,
  pendingComponent: EnvGroupsListPageSkeleton,
  beforeLoad: (ctx) => {
    // The dialog this query opened is Render's page now (w1/m684); the page
    // signs in the same way.
    if (ctx.search.new) throw redirect({ to: "/new/env-group", replace: true });
    requireAuth()(ctx);
  },
  // Warm the list + the scope index (the Environment column) so hover-intent
  // navigation skips the post-click skeleton waterfall.
  loader: ({ context, cause }) => {
    const ownerId = context.workspaceId;
    if (ownerId == null) return;
    const fetchPolicy = titleLoaderFetchPolicy(cause);
    return prefetchInParallel([
      () =>
        context.client.query({
          query: EnvGroupsDocument,
          variables: { ownerId },
          fetchPolicy,
          errorPolicy: "none",
        }),
      () =>
        context.client.query({
          query: EnvGroupScopeIndexDocument,
          variables: { ownerId },
          fetchPolicy,
          errorPolicy: "none",
        }),
    ]);
  },
  // `?new=env-group` opened the create dialog (w3/m705); it is read only to
  // redirect a saved link to the page (above).
  validateSearch: (search: Record<string, unknown>): { new?: "env-group" } => ({
    new: search.new === "env-group" ? "env-group" : undefined,
  }),
  head: ({ match }) => translatedTitleHead("envGroups.pageTitle", match),
});
