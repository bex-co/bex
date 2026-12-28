import { createFileRoute } from "@tanstack/react-router";
import { BlueprintsListPageSkeleton } from "@/common/components/route-skeletons";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  translatedTitleHead,
  titleLoaderFetchPolicy,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import { BlueprintsDocument } from "@/graphql/definitions";
import { BlueprintsPage } from "@/features/blueprints/pages/blueprints-page";

export const Route = createFileRoute("/blueprints")({
  staticData: { chrome: true },
  component: BlueprintsPage,
  pendingComponent: BlueprintsListPageSkeleton,
  beforeLoad: requireAuth(),
  // Prefetch the list on hover-intent so it renders warm on mount (w9/m68);
  // `useBlueprints` is cache-first, so it reads this loader's result. The loader
  // fetches fresh on every entry (network-only), so cache-first carries no
  // staleness.
  loader: ({ context, cause }) => {
    const ownerId = context.workspaceId;
    if (ownerId == null) return;
    return prefetchInParallel([
      () =>
        context.client.query({
          query: BlueprintsDocument,
          variables: { ownerId },
          fetchPolicy: titleLoaderFetchPolicy(cause),
          errorPolicy: "none",
        }),
    ]);
  },
  head: ({ match }) => translatedTitleHead("blueprints.pageTitle", match),
});
