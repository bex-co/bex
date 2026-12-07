import { createFileRoute } from "@tanstack/react-router";
import { WorkspaceCreatePageSkeleton } from "@/common/components/route-skeletons";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { parseNewWorkspaceSearch } from "@/features/workspaces/lib/new-workspace-search";
import { NewWorkspacePage } from "@/features/workspaces/pages/new-workspace-page";

export const Route = createFileRoute("/new/workspace")({
  staticData: { chrome: true },
  component: NewWorkspaceRoute,
  pendingComponent: WorkspaceCreatePageSkeleton,
  beforeLoad: requireAuth(),
  validateSearch: parseNewWorkspaceSearch,
  head: ({ match }) => translatedTitleHead("workspaces.newTitle", match),
});

function NewWorkspaceRoute() {
  return <NewWorkspacePage resumeAttemptId={Route.useSearch().attempt} />;
}
