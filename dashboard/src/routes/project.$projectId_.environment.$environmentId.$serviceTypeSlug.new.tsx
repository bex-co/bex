import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { ServiceCreatePageSkeleton } from "@/common/components/route-skeletons";
import RoutePending from "@/common/root-route/route-pending";
import { translatedTitleHead } from "@/common/lib/document-head";
import { prefetchCreatePage } from "@/common/lib/create-page-prefetch";
import { redirectCreateSlug } from "@/common/lib/render-alias";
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
 * its page (`postgres` on `/new/database`), and an unknown name `/new`, both
 * bare, while another case of a type's own slug keeps the query (w1/244).
 * Those redirects run in the browser, as Render's do, where the hash is.
 */
/** A type's own slug is this page; any other names another one. Judged by
 *  the slug alone: ids are decoded here and escaped in the pathname. */
const isOwnSlug = (slug: string) =>
  serviceTypeFromCreatePath(`/${slug}/new`) !== null;

export const Route = createFileRoute(
  "/project/$projectId_/environment/$environmentId/$serviceTypeSlug/new",
)({
  staticData: { chrome: true },
  component: EnvironmentServiceCreatePage,
  pendingComponent: EnvironmentServiceCreatePending,
  ssr: ({ params }) =>
    params.status === "success" && isOwnSlug(params.value.serviceTypeSlug),
  beforeLoad: (args) => {
    requireAuth()(args);
    const { params, location } = args;
    const slug = params.serviceTypeSlug;
    if (!isOwnSlug(slug)) {
      redirectCreateSlug(
        environmentSlugCreatePath(slug, params),
        slug,
        location,
      );
    }
  },
  loader: (args) =>
    Promise.all([
      loadCreateEnvironment(args),
      prefetchCreatePage(args, {
        catalog: InstanceTypesDocument,
        git: true,
        dataCenter: true,
      }),
    ]),
  head: ({ match }) =>
    translatedTitleHead(
      SERVICE_TYPE_CREATE_COPY[
        serviceTypeFromCreatePath(match.pathname) ?? DEFAULT_SERVICE_TYPE
      ].titleKey,
      match,
    ),
});

/** The page's own frame, or, for a slug the browser is about to send
 *  elsewhere, the router's neutral one rather than another page's. */
function EnvironmentServiceCreatePending() {
  return isOwnSlug(Route.useParams().serviceTypeSlug) ? (
    <ServiceCreatePageSkeleton />
  ) : (
    <RoutePending />
  );
}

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
