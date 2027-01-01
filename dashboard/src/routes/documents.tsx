import { createFileRoute } from "@tanstack/react-router";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame } from "@/common/components/page-frame";
import { DocumentsPageSkeleton } from "@/common/components/route-skeletons";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  titleLoaderFetchPolicy,
  translatedTitleHead,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import { DocumentsPageHeader } from "@/features/documents/components/documents-page-header";
import { DocumentsSection } from "@/features/documents/components/documents-section";

/**
 * Render's `/documents`, Compliance and Documents (w4/m1211): what bex gives
 * every workspace to keep. The Help menu and the search lead here only while
 * there is a document.
 */
export const Route = createFileRoute("/documents")({
  staticData: { chrome: true },
  component: DocumentsPage,
  pendingComponent: DocumentsPageSkeleton,
  beforeLoad: requireAuth(),
  loader: ({ context, cause }) => {
    const ownerId = context.workspaceId;
    if (ownerId == null) return;
    return prefetchInParallel([
      () =>
        import("@/graphql/documents/DocumentsDocument").then(
          ({ DocumentsDocument }) =>
            context.client.query({
              query: DocumentsDocument,
              variables: { ownerId },
              fetchPolicy: titleLoaderFetchPolicy(cause),
              errorPolicy: "none",
            }),
        ),
    ]);
  },
  head: ({ match }) => translatedTitleHead("documents.pageTitle", match),
});

function DocumentsPage() {
  return (
    <DashboardLayout>
      <PageFrame header={<DocumentsPageHeader />}>
        <DocumentsSection />
      </PageFrame>
    </DashboardLayout>
  );
}
