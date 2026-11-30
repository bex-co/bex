import { ExternalLink } from "lucide-react";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { useTranslations } from "@/common/hooks/use-translations";
import { WorkspaceIPRulesCardSkeleton } from "@/features/workspaces/components/workspace-ip-rules-card-skeleton";
import {
  INBOUND_IP_RULES_DOCS_URL,
  useNetworkAccessSkeletonState,
} from "@/features/workspaces/hooks/use-network-access-skeleton-state";

/**
 * Shared header for `/network-access` and its pending skeleton (w3/155):
 * Render's "Network Access" title, description, and "Read the docs" link.
 */
export function NetworkAccessPageHeader() {
  const { t } = useTranslations();
  return (
    <PageHeader
      title={t("workspaces.networkAccessTitle")}
      description={
        <>
          {t("workspaces.networkAccessDescription")}{" "}
          <a
            href={INBOUND_IP_RULES_DOCS_URL}
            target="_blank"
            rel="noreferrer"
            className="text-foreground inline-flex items-center gap-1 rounded-sm font-medium underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring [&_svg]:size-3.5 [&_svg]:shrink-0"
          >
            {t("workspaces.networkAccessReadDocs")}
            <ExternalLink aria-hidden="true" />
          </a>
        </>
      }
    />
  );
}

/**
 * Pending frame for `/network-access` (w3/155). Kept in a skeleton-only module
 * so TanStack Router's code splitter keeps `pendingComponent` out of the
 * page's lazy chunk (w3/066).
 */
export function NetworkAccessPageSkeleton() {
  const { belowScale, canManage } = useNetworkAccessSkeletonState();
  return (
    <PageFrame pending="network-access" header={<NetworkAccessPageHeader />}>
      <div data-skeleton-region="inbound-ip-rules">
        <WorkspaceIPRulesCardSkeleton
          belowScale={belowScale}
          canManage={canManage}
        />
      </div>
    </PageFrame>
  );
}
