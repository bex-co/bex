import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { prefetchCreatePage } from "@/common/lib/create-page-prefetch";
import { translatedTitleHead } from "@/common/lib/document-head";
import { loadCreateEnvironment } from "@/features/environments/lib/environment-create-loader";
import { canonicalEnvironmentLinkId } from "@/features/environments/lib/link-id";
import { NewSandboxGroupPageSkeleton } from "@/features/sandbox-groups/components/sandbox-group-skeletons";
import { NewSandboxGroupPage } from "@/features/sandbox-groups/pages/new-sandbox-group-page";

/**
 * Render's sandbox group create URL inside an environment (w1/m684, w3/156):
 * the `/sandbox-group/new` page with the project and environment chosen.
 */
export const Route = createFileRoute(
  "/project/$projectId_/environment/$environmentId/sandbox-group/new",
)({
  staticData: { chrome: true },
  component: EnvironmentSandboxGroupCreatePage,
  pendingComponent: NewSandboxGroupPageSkeleton,
  beforeLoad: requireAuth(),
  loader: (args) =>
    Promise.all([
      loadCreateEnvironment(args),
      prefetchCreatePage(args, { sandboxGroups: true }),
    ]),
  head: ({ match }) => translatedTitleHead("sandboxGroups.createTitle", match),
});

function EnvironmentSandboxGroupCreatePage() {
  const { projectId, environmentId } = Route.useParams();
  return (
    <NewSandboxGroupPage
      initialProjectId={projectId}
      initialEnvironmentId={canonicalEnvironmentLinkId(environmentId)}
    />
  );
}
