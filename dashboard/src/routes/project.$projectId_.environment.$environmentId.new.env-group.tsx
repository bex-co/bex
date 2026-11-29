import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { NewEnvGroupPageSkeleton } from "@/features/env-groups/components/new-env-group-skeleton";
import { NewEnvGroupPage } from "@/features/env-groups/pages/new-env-group-page";
import { loadCreateEnvironment } from "@/features/environments/lib/environment-create-loader";
import { canonicalEnvironmentLinkId } from "@/features/environments/lib/link-id";

/** Render's New Environment Group page inside an environment (w1/m684): the
 *  group is created in it, from the section's New menu, its env groups
 *  view and the environment's settings page. */
export const Route = createFileRoute(
  "/project/$projectId_/environment/$environmentId/new/env-group",
)({
  staticData: { chrome: true },
  component: EnvironmentEnvGroupCreatePage,
  pendingComponent: NewEnvGroupPageSkeleton,
  beforeLoad: requireAuth(),
  loader: loadCreateEnvironment,
  head: ({ match }) => translatedTitleHead("envGroups.newButton", match),
});

function EnvironmentEnvGroupCreatePage() {
  const { projectId, environmentId } = Route.useParams();
  return (
    <NewEnvGroupPage
      scope={{
        projectId,
        environmentId: canonicalEnvironmentLinkId(environmentId),
      }}
    />
  );
}
