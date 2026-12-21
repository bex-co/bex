import { createFileRoute } from "@tanstack/react-router";
import { ObservabilityPageSkeleton } from "@/common/components/route-skeletons";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  translatedTitleHead,
  titleLoaderFetchPolicy,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame } from "@/common/components/page-frame";
import { LogStreamsPanel } from "@/features/observability/components/log-streams-panel";
import { MetricsStreamPanel } from "@/features/observability/components/metrics-stream-panel";
import { ObservabilityPageHeader } from "@/features/observability/components/observability-page-header";

/**
 * Integrations › Observability (w6/m1004): Render's `/observability`, where a
 * workspace sets its metrics stream, its default log stream and its
 * per-service overrides (docs/render-artifacts/observability-page.md), in
 * Render's order. `#metrics-stream` and `#log-streams` are the sections'
 * anchors.
 */
export const Route = createFileRoute("/observability")({
  staticData: { chrome: true },
  component: ObservabilityPage,
  pendingComponent: ObservabilityPageSkeleton,
  beforeLoad: requireAuth(),
  loader: ({ context, cause }) => {
    const ownerId = context.workspaceId;
    if (ownerId == null) return;
    const fetchPolicy = titleLoaderFetchPolicy(cause);
    return prefetchInParallel([
      () =>
        import("@/graphql/documents/LogStreamSettingsDocument").then(
          ({ LogStreamSettingsDocument }) =>
            context.client.query({
              query: LogStreamSettingsDocument,
              variables: { ownerId },
              fetchPolicy,
              errorPolicy: "none",
            }),
        ),
      () =>
        import("@/graphql/documents/LogStreamEligibilityDocument").then(
          ({ LogStreamEligibilityDocument }) =>
            context.client.query({
              query: LogStreamEligibilityDocument,
              variables: { ownerId },
              fetchPolicy,
              errorPolicy: "none",
            }),
        ),
      () =>
        import("@/graphql/documents/OtelIntegrationDocument").then(
          ({ OtelIntegrationDocument }) =>
            context.client.query({
              query: OtelIntegrationDocument,
              variables: { ownerId },
              fetchPolicy,
              errorPolicy: "none",
            }),
        ),
    ]);
  },
  head: ({ match }) => translatedTitleHead("observability.pageTitle", match),
});

function ObservabilityPage() {
  return (
    <DashboardLayout>
      <PageFrame header={<ObservabilityPageHeader />}>
        <div className="space-y-6">
          <MetricsStreamPanel />
          <LogStreamsPanel />
        </div>
      </PageFrame>
    </DashboardLayout>
  );
}
