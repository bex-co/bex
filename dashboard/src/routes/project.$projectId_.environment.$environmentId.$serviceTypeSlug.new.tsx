import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { ServiceCreatePageSkeleton } from "@/common/components/route-skeletons";
import { translatedTitleHead } from "@/common/lib/document-head";
import { prefetchCreatePage } from "@/common/lib/create-page-prefetch";
import { redirectPreservingSuffix } from "@/common/lib/render-alias";
import { InstanceTypesDocument } from "@/graphql/definitions";
import { NewServicePage } from "@/features/services/pages/new-service-page";
import {
  DEFAULT_SERVICE_TYPE,
  SERVICE_TYPE_CREATE_COPY,
  serviceTypeFromCreatePath,
} from "@/features/services/lib/create-context";
import { environmentSlugCreatePath } from "@/features/environments/lib/environment-create-paths";
import { loadCreateEnvironment } from "@/features/environments/lib/environment-create-loader";
import { canonicalEnvironmentLinkId } from "@/features/environments/lib/link-id";

/**
 * Render's service create URL inside an environment,
 * `/project/<id>/environment/<envId>/<type>/new` (w1/m684): the same page as
 * `/web/new` …, with the project and environment chosen. A type switch
 * changes only the slug, so the page stays mounted and keeps its draft. Any
 * other slug leaves the environment, as on Render (w1/183): an alias opens
 * its page (`postgres` on `/new/database`), and an unknown name `/new`.
 */
export const Route = createFileRoute(
  "/project/$projectId_/environment/$environmentId/$serviceTypeSlug/new",
)({
  staticData: { chrome: true },
  component: EnvironmentServiceCreatePage,
  pendingComponent: ServiceCreatePageSkeleton,
  beforeLoad: (args) => {
    requireAuth()(args);
    const { params, location } = args;
    const slug = params.serviceTypeSlug;
    // A type's own slug is this page; any other names another one. Judged by
    // the slug alone: ids are decoded here and escaped in the pathname.
    if (!serviceTypeFromCreatePath(`/${slug}/new`)) {
      redirectPreservingSuffix(
        environmentSlugCreatePath(slug, params),
        location,
      );
    }
  },
  loader: (args) =>
    Promise.all([
      loadCreateEnvironment(args),
      prefetchCreatePage(args, { catalog: InstanceTypesDocument, git: true }),
    ]),
  head: ({ match }) =>
    translatedTitleHead(
      SERVICE_TYPE_CREATE_COPY[
        serviceTypeFromCreatePath(match.pathname) ?? DEFAULT_SERVICE_TYPE
      ].titleKey,
      match,
    ),
});

function EnvironmentServiceCreatePage() {
  const { projectId, environmentId } = Route.useParams();
  const serviceType =
    serviceTypeFromCreatePath(Route.useMatch().pathname) ??
    DEFAULT_SERVICE_TYPE;
  return (
    <NewServicePage
      serviceType={serviceType}
      search={{
        projectId,
        environmentId: canonicalEnvironmentLinkId(environmentId),
      }}
    />
  );
}
