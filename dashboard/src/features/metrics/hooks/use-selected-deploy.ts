import { useQuery } from "@apollo/client/react";
import { DeployDocument, type DeployQuery } from "@/graphql/definitions";

export type SelectedDeployView = NonNullable<DeployQuery["deploy"]>;

export type SelectedDeployState =
  | { state: "idle"; deploy?: undefined }
  | { state: "loading"; deploy?: undefined }
  | { state: "loaded"; deploy: SelectedDeployView }
  | { state: "error"; deploy?: undefined };

/**
 * Non-polling hydration of the deploy behind a selected `deploy_started` or
 * `deploy_ended` timeline event (Render's `ge` in `events-loaded-tracking-*.js`,
 * w37/m1064): supplies live vs `deactivated` status, `buildAvailable`,
 * `imageSha`, `commitId`/`commitMessage`, `triggerDetails`, `canceledBy`, and
 * failure/cancel reason templates without opening a 3s poll loop on Metrics.
 */
export function useSelectedDeploy(
  serviceId: string,
  deployId: string | null | undefined,
): SelectedDeployState {
  const id = deployId?.trim() || "";
  const skip = !serviceId || !id;
  const { data, loading, error } = useQuery(DeployDocument, {
    variables: { serviceId, deployId: id },
    skip,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });

  if (skip) return { state: "idle" };
  if (data?.deploy) return { state: "loaded", deploy: data.deploy };
  if (loading) return { state: "loading" };
  if (error || data) return { state: "error" };
  return { state: "loading" };
}
