import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { prefetchCreatePage } from "@/common/lib/create-page-prefetch";
import { translatedTitleHead } from "@/common/lib/document-head";
import { parseProjectCreateSearch } from "@/common/lib/render-alias";
import { NewSandboxGroupPageSkeleton } from "@/features/sandbox-groups/components/sandbox-group-skeletons";
import { NewSandboxGroupPage } from "@/features/sandbox-groups/pages/new-sandbox-group-page";

/**
 * Render's New Sandbox Group create page (`/sandbox-group/new`, w3/156):
 * accepts optional `?projectId=` from `/project/<id>/sandbox-group/new`
 * (w3/148).
 */
export const Route = createFileRoute("/sandbox-group/new")({
  staticData: { chrome: true },
  component: NewSandboxGroupRoutePage,
  pendingComponent: NewSandboxGroupPageSkeleton,
  validateSearch: parseProjectCreateSearch,
  beforeLoad: requireAuth(),
  loader: (args) => prefetchCreatePage(args, { sandboxGroups: true }),
  head: ({ match }) => translatedTitleHead("sandboxGroups.createTitle", match),
});

function NewSandboxGroupRoutePage() {
  const { projectId } = Route.useSearch();
  return <NewSandboxGroupPage initialProjectId={projectId ?? null} />;
}
