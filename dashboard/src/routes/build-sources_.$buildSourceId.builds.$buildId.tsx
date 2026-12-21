import { createFileRoute } from "@tanstack/react-router";
import { useLoaderErrorRetry } from "@/common/hooks/use-loader-error-retry";
import {
  childResourceStateHead,
  loadRouteResource,
  titleLoaderFetchPolicy,
} from "@/common/lib/document-head";
import { routeJoinHint } from "@/common/lib/resource-read-state";
import { BuildDetailPage } from "@/features/build-sources/components/build-detail-page";
import { BuildDetailRouteSkeleton } from "@/features/build-sources/components/build-source-skeletons";

export const Route = createFileRoute(
  "/build-sources_/$buildSourceId/builds/$buildId",
)({
  component: BuildDetailRouteComponent,
  pendingComponent: BuildDetailRouteSkeleton,
  loader: ({ context, params, cause }) =>
    loadRouteResource(
      () =>
        import("@/graphql/documents/BuildSourceBuildDocument").then(
          ({ BuildSourceBuildDocument }) =>
            context.client.query({
              query: BuildSourceBuildDocument,
              variables: {
                buildSourceId: params.buildSourceId,
                id: params.buildId,
              },
              fetchPolicy: titleLoaderFetchPolicy(cause),
              errorPolicy: "all",
            }),
        ),
      (data) => (data?.build?.id ? { id: data.build.id } : null),
    ),
  head: childResourceStateHead("/build-sources_/$buildSourceId", {
    notFoundKey: "common.buildNotFoundTitle",
  }),
});

function BuildDetailRouteComponent() {
  const { buildSourceId, buildId } = Route.useParams();
  const loaderData = Route.useLoaderData();
  useLoaderErrorRetry(loaderData, buildId);
  return (
    <BuildDetailPage
      buildSourceId={buildSourceId}
      buildId={buildId}
      routeState={loaderData?.state}
      routeJoinHintWorkspaceId={routeJoinHint(loaderData)}
    />
  );
}
