import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { loadOrganizationRoute } from "@/features/organizations/lib/organization-route-loader";
import { OrganizationNewWorkspaceRouteSkeleton } from "@/features/organizations/components/organization-route-skeletons";
import { OrganizationNewWorkspacePage } from "@/features/organizations/pages/organization-new-workspace-page";

export const Route = createFileRoute("/organization/$orgId/new/workspace")({
  staticData: { chrome: true },
  component: OrganizationNewWorkspaceRoute,
  pendingComponent: OrganizationNewWorkspaceRouteSkeleton,
  beforeLoad: requireAuth(),
  loader: (match) => loadOrganizationRoute(match, "workspaces"),
  head: ({ match }) => translatedTitleHead("workspaces.newTitle", match),
});

function OrganizationNewWorkspaceRoute() {
  const { orgId } = Route.useParams();
  return <OrganizationNewWorkspacePage organizationId={orgId} />;
}
