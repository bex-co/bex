import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  titleLoaderFetchPolicy,
  translatedTitleHead,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import { InvoiceViewPage } from "@/features/usage/components/invoice-view-page";
import { InvoiceViewPageSkeleton } from "@/features/usage/components/invoice-view-skeleton";
import {
  isFuturePeriod,
  parsePendingInvoicePeriod,
} from "@/features/usage/lib/invoice-view";
import { UsageDocument } from "@/graphql/definitions";

/**
 * Render's upcoming/pending invoice view (`/pending-invoice/<month>/<year>/view`,
 * with `/*` beneath it, w3/149).
 */
export const Route = createFileRoute("/pending-invoice/$month/$year/view/$")({
  staticData: { chrome: true },
  component: PendingInvoiceViewRoute,
  pendingComponent: InvoiceViewPageSkeleton,
  beforeLoad: requireAuth(),
  loader: ({ context, cause, params }) => {
    const ownerId = context.workspaceId;
    const parsed = parsePendingInvoicePeriod(params.month, params.year);
    if (ownerId == null || !parsed || isFuturePeriod(parsed.period)) return;
    return prefetchInParallel([
      () =>
        context.client.query({
          query: UsageDocument,
          variables: { ownerId, period: parsed.period },
          fetchPolicy: titleLoaderFetchPolicy(cause),
          errorPolicy: "all",
        }),
    ]);
  },
  head: ({ match }) =>
    translatedTitleHead("usage.pendingInvoicePageTitle", match),
});

function PendingInvoiceViewRoute() {
  const { month, year } = Route.useParams();
  return <InvoiceViewPage mode="pending" month={month} year={year} />;
}
