import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { KeyValueCreatePageSkeleton } from "@/common/components/datastore-create-skeletons";
import { prefetchCreatePage } from "@/common/lib/create-page-prefetch";
import { KeyValueInstanceTypesDocument } from "@/graphql/definitions";
import { NewKeyValuePage } from "@/features/keyvalue/pages/new-key-value-page";
import { loadCreateEnvironment } from "@/features/environments/lib/environment-create-loader";
import { canonicalEnvironmentLinkId } from "@/features/environments/lib/link-id";

/** Render's Key Value create URL inside an environment (w1/m684): the
 *  `/new/redis` page with the project and environment chosen. */
export const Route = createFileRoute(
  "/project/$projectId_/environment/$environmentId/new/redis",
)({
  staticData: { chrome: true },
  component: EnvironmentKeyValueCreatePage,
  pendingComponent: EnvironmentKeyValueCreateSkeleton,
  beforeLoad: requireAuth(),
  loader: (args) =>
    Promise.all([
      loadCreateEnvironment(args),
      prefetchCreatePage(args, {
        catalog: KeyValueInstanceTypesDocument,
        framed: true,
        dataCenter: true,
      }),
    ]),
  head: ({ match }) => translatedTitleHead("keyvalue.createTitle", match),
});

function EnvironmentKeyValueCreatePage() {
  const { projectId, environmentId } = Route.useParams();
  return (
    <NewKeyValuePage
      initialProjectId={projectId}
      initialEnvironmentId={canonicalEnvironmentLinkId(environmentId)}
    />
  );
}

function EnvironmentKeyValueCreateSkeleton() {
  return <KeyValueCreatePageSkeleton environmentChosen />;
}
