import { redirect } from "@tanstack/react-router";
import {
  loadRouteResource,
  titleLoaderFetchPolicy,
  type RouteResource,
} from "@/common/lib/document-head";
import type { RouterContext } from "@/common/types/router-context";
import { EnvironmentsDocument } from "@/graphql/definitions";
import {
  mapEnvironments,
  type EnvironmentView,
} from "@/features/environments/hooks/use-environments";
import { inEnvironment } from "@/features/environments/lib/link-id";

export interface EnvironmentCreateLoaderArgs {
  context: RouterContext;
  params: { projectId: string; environmentId: string };
  cause: "preload" | "enter" | "stay";
}

/**
 * The environment a create page opens in (Render's
 * `/project/<id>/environment/<envId>/…/new`, w1/m684). One the project does
 * not have lands on the project's page, which draws Render's Page not found
 * in place for a dead project (w3/m706), so a stale link never opens a form
 * that cannot create where it says.
 */
export async function loadCreateEnvironment({
  context,
  params,
  cause,
}: EnvironmentCreateLoaderArgs): Promise<RouteResource<EnvironmentView>> {
  const environment = await loadRouteResource(
    () =>
      context.client.query({
        query: EnvironmentsDocument,
        variables: { projectId: params.projectId },
        fetchPolicy: titleLoaderFetchPolicy(cause),
        errorPolicy: "all",
      }),
    (data) =>
      mapEnvironments(data?.environments).find((candidate) =>
        inEnvironment(params.environmentId, candidate.id),
      ),
  );
  if (environment.state === "not-found") {
    throw redirect({
      to: "/project/$projectId",
      params: { projectId: params.projectId },
      replace: true,
    });
  }
  return environment;
}
