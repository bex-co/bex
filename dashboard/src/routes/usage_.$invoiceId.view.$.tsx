import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  titleLoaderFetchPolicy,
  translatedTitleHead,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import { InvoiceViewPage } from "@/features/usage/components/invoice-view-page";
import { InvoiceViewPageSkeleton } from "@/features/usage/components/invoice-view-skeleton";
import { UsageDocument } from "@/graphql/definitions";

/**
 * Render's finalized month usage view (`/usage/<id>/view`, with `/*` beneath
 * it, w3/149). The pathless `usage_` prefix keeps this route separate from
 * `routes/usage.tsx`, which still redirects bare `/usage` bookmarks to
 * `/billing`.
 */
export const Route = createFileRoute("/usage_/$invoiceId/view/$")({
  staticData: { chrome: true },
  component: UsageViewRoute,
  pendingComponent: InvoiceViewPageSkeleton,
  beforeLoad: requireAuth(),
  loader: ({ context, cause }) => {
    const ownerId = context.workspaceId;
    if (ownerId == null) return;
    return prefetchInParallel([
      () =>
        context.client.query({
          query: UsageDocument,
          variables: { ownerId },
          fetchPolicy: titleLoaderFetchPolicy(cause),
          errorPolicy: "all",
        }),
    ]);
  },
  head: ({ match }) => translatedTitleHead("usage.usagePageTitle", match),
});

function UsageViewRoute() {
  const { invoiceId } = Route.useParams();
  return <InvoiceViewPage mode="usage" invoiceId={invoiceId} />;
}
