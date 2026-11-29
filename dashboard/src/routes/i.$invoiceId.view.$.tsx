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
 * Render's finalized invoice view (`/i/<id>/view`, with `/*` beneath it,
 * w3/149). Matches Render's `Invoice` route (`UsageWrapper` with
 * `isInvoice: true`).
 */
export const Route = createFileRoute("/i/$invoiceId/view/$")({
  staticData: { chrome: true },
  component: InvoiceViewRoute,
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
  head: ({ match }) => translatedTitleHead("usage.invoicePageTitle", match),
});

function InvoiceViewRoute() {
  const { invoiceId } = Route.useParams();
  return <InvoiceViewPage mode="invoice" invoiceId={invoiceId} />;
}
