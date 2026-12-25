import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { DatabaseCreatePageSkeleton } from "@/common/components/datastore-create-skeletons";
import { prefetchCreatePage } from "@/common/lib/create-page-prefetch";
import { DatabaseInstanceTypesDocument } from "@/graphql/definitions";
import { NewDatabasePage } from "@/features/databases/pages/new-database-page";
import { loadCreateEnvironment } from "@/features/environments/lib/environment-create-loader";
import { canonicalEnvironmentLinkId } from "@/features/environments/lib/link-id";

/** Render's Postgres create URL inside an environment (w1/m684): the
 *  `/new/database` page with the project and environment chosen. */
export const Route = createFileRoute(
  "/project/$projectId_/environment/$environmentId/new/database",
)({
  staticData: { chrome: true },
  component: EnvironmentDatabaseCreatePage,
  pendingComponent: EnvironmentDatabaseCreateSkeleton,
  beforeLoad: requireAuth(),
  loader: (args) =>
    Promise.all([
      loadCreateEnvironment(args),
      prefetchCreatePage(args, {
        catalog: DatabaseInstanceTypesDocument,
        framed: true,
        dataCenter: true,
      }),
    ]),
  head: ({ match }) => translatedTitleHead("databases.createTitle", match),
});

function EnvironmentDatabaseCreatePage() {
  const { projectId, environmentId } = Route.useParams();
  return (
    <NewDatabasePage
      initialProjectId={projectId}
      initialEnvironmentId={canonicalEnvironmentLinkId(environmentId)}
    />
  );
}

function EnvironmentDatabaseCreateSkeleton() {
  return <DatabaseCreatePageSkeleton environmentChosen />;
}
