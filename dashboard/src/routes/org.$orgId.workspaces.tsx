import { createFileRoute, redirect } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { loadOrganizationRoute } from "@/features/organizations/lib/organization-route-loader";
import { OrganizationWorkspacesRouteSkeleton } from "@/features/organizations/components/organization-route-skeletons";
import { OrganizationWorkspacesPage } from "@/features/organizations/pages/organization-workspaces-page";

export const Route = createFileRoute("/org/$orgId/workspaces")({
  staticData: { chrome: true },
  component: OrganizationWorkspacesRoute,
  pendingComponent: OrganizationWorkspacesRouteSkeleton,
  // Legacy `?new=workspace` (before w3/157's full page) redirects to Render's
  // `/organization/<id>/new/workspace`.
  validateSearch: (search: Record<string, unknown>): { new?: "workspace" } => ({
    new: search.new === "workspace" ? "workspace" : undefined,
  }),
  beforeLoad: (args) => {
    if (args.search.new === "workspace") {
      throw redirect({
        to: "/organization/$orgId/new/workspace",
        params: { orgId: args.params.orgId },
        replace: true,
      });
    }
    requireAuth()(args);
  },
  loader: (match) => loadOrganizationRoute(match, "workspaces"),
  head: ({ match }) =>
    translatedTitleHead("organizations.workspacesTitle", match),
});

function OrganizationWorkspacesRoute() {
  const { orgId } = Route.useParams();
  return <OrganizationWorkspacesPage organizationId={orgId} />;
}
