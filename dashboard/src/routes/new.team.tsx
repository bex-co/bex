import { createFileRoute } from "@tanstack/react-router";
import { WorkspaceCreatePageSkeleton } from "@/common/components/route-skeletons";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { parseNewWorkspaceSearch } from "@/features/workspaces/lib/new-workspace-search";
import { NewWorkspacePage } from "@/features/workspaces/pages/new-workspace-page";

/**
 * Render's older `/new/team` (w3/m705, w1/244): Render's router draws its
 * NewTeam page here as at `/new/workspace`, with the URL kept, so bex draws
 * its New Workspace page here too.
 */
export const Route = createFileRoute("/new/team")({
  staticData: { chrome: true },
  component: NewTeamRoute,
  pendingComponent: WorkspaceCreatePageSkeleton,
  beforeLoad: requireAuth(),
  validateSearch: parseNewWorkspaceSearch,
  head: ({ match }) => translatedTitleHead("workspaces.newTitle", match),
});

function NewTeamRoute() {
  return <NewWorkspacePage resumeAttemptId={Route.useSearch().attempt} />;
}
