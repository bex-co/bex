import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  loadRouteResource,
  routeResourceTitle,
  titleHead,
  titleLoaderFetchPolicy,
  translatedText,
} from "@/common/lib/document-head";
import { ProjectDocument } from "@/graphql/definitions";
import { loadCreateEnvironment } from "@/features/environments/lib/environment-create-loader";
import { ServiceChooserPageSkeleton } from "@/features/environments/components/service-chooser-skeleton";
import { EnvironmentNewServicePage } from "@/features/environments/pages/environment-new-service-page";

/**
 * Render's `/project/<id>/environment/<envId>/new` (w1/m684): the
 * service-type chooser, each type's link opening its create page in this
 * environment. Titled as Render's, `Add new service / <project> / <env>`.
 */
export const Route = createFileRoute(
  "/project/$projectId_/environment/$environmentId/new/",
)({
  staticData: { chrome: true },
  component: EnvironmentNewServicePage,
  pendingComponent: ServiceChooserPageSkeleton,
  beforeLoad: requireAuth(),
  loader: async ({ context, params, cause }) => {
    const [environment, project] = await Promise.all([
      loadCreateEnvironment({ context, params, cause }),
      loadRouteResource(
        () =>
          context.client.query({
            query: ProjectDocument,
            variables: { id: params.projectId },
            fetchPolicy: titleLoaderFetchPolicy(cause),
            errorPolicy: "all",
          }),
        (data) => data?.project,
      ),
    ]);
    return {
      environment,
      projectName:
        project.state === "ready" ? (project.resource.name ?? "") : "",
    };
  },
  head: ({ loaderData, match }) =>
    titleHead(
      routeResourceTitle(loaderData?.environment, (environment) => [
        `${translatedText("environments.chooserPageTitle")} / ${loaderData?.projectName ?? ""} / ${environment.name}`,
      ]),
      match,
    ),
});
