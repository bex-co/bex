import { OrganizationPageShell } from "@/features/organizations/components/organization-page-shell";
import { OrganizationMembersCard } from "@/features/organizations/components/organization-members-card";
import { OrganizationMembersCardSkeleton } from "@/features/organizations/components/organization-route-skeletons";
import { viewerWorkspaceCount } from "@/features/organizations/types";

/**
 * `/org/$orgId/members` (w7/m464): the org's people, the Owner's invites and
 * member controls, under Render's Members and Pending invites tabs
 * (w10/m1108). A Guest is told the list is for Owners and
 * Members.
 */
export function OrganizationMembersPage({
  organizationId,
}: {
  organizationId: string;
}) {
  return (
    <OrganizationPageShell
      organizationId={organizationId}
      section="members"
      skeleton={
        <OrganizationMembersCardSkeleton organizationId={organizationId} />
      }
    >
      {({ organization, role, workspaceName }) => (
        <OrganizationMembersCard
          organizationId={organizationId}
          organizationName={organization.name}
          role={role}
          allowedLoginMethods={organization.allowedLoginMethods}
          workspaceName={workspaceName}
          workspace={(id) => organization.workspaces.find((w) => w.id === id)}
          viewerWorkspaces={viewerWorkspaceCount(organization.workspaces)}
        />
      )}
    </OrganizationPageShell>
  );
}
