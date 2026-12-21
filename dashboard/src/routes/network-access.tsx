import { createFileRoute } from "@tanstack/react-router";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame } from "@/common/components/page-frame";
import { useTranslations } from "@/common/hooks/use-translations";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  titleLoaderFetchPolicy,
  translatedTitleHead,
} from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import {
  NetworkAccessPageHeader,
  NetworkAccessPageSkeleton,
} from "@/features/workspaces/components/network-access-skeleton";
import { useNetworkAccessSkeletonState } from "@/features/workspaces/hooks/use-network-access-skeleton-state";
import { WorkspaceIPRulesCard } from "@/features/workspaces/components/workspace-ip-rules-card";
import { WorkspaceIPRulesCardSkeleton } from "@/features/workspaces/components/workspace-ip-rules-card-skeleton";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { updatePlanSearch } from "@/features/workspaces/lib/update-plan";

/**
 * Render's Network Access page (`/network-access`, w3/155): reached from the
 * sidebar's Networking group, holding the workspace's Inbound IP Rules card
 * that previously lived on Workspace Settings (`#inbound-ip-rules` redirects
 * here).
 */
export const Route = createFileRoute("/network-access")({
  staticData: { chrome: true },
  component: NetworkAccessPage,
  pendingComponent: NetworkAccessPageSkeleton,
  beforeLoad: requireAuth(),
  loader: ({ context, cause }) => {
    const id = context.workspaceId;
    if (id == null) return;
    return prefetchInParallel([
      () =>
        import("@/graphql/documents/WorkspaceIpAllowListDocument").then(
          ({ WorkspaceIpAllowListDocument }) =>
            context.client.query({
              query: WorkspaceIpAllowListDocument,
              variables: { id },
              fetchPolicy: titleLoaderFetchPolicy(cause),
              errorPolicy: "all",
            }),
        ),
    ]);
  },
  head: ({ match }) =>
    translatedTitleHead("workspaces.networkAccessTitle", match),
});

function NetworkAccessPage() {
  const { t } = useTranslations();
  const { currentWorkspace, loading } = useWorkspace();
  const navigate = Route.useNavigate();
  const pending = !currentWorkspace && loading;
  const skeleton = useNetworkAccessSkeletonState();

  return (
    <DashboardLayout>
      <PageFrame header={<NetworkAccessPageHeader />}>
        {pending ? (
          <div data-skeleton-region="inbound-ip-rules">
            <WorkspaceIPRulesCardSkeleton
              belowScale={skeleton.belowScale}
              canManage={skeleton.canManage}
            />
          </div>
        ) : !currentWorkspace ? (
          <p className="text-muted-foreground text-sm">
            {t("workspaces.settingsEmpty")}
          </p>
        ) : (
          <section id="inbound-ip-rules">
            <WorkspaceIPRulesCard
              workspace={currentWorkspace}
              onChangePlan={() =>
                void navigate({
                  to: "/billing/update-plan",
                  search: updatePlanSearch("scale", "/network-access"),
                })
              }
            />
          </section>
        )}
      </PageFrame>
    </DashboardLayout>
  );
}
