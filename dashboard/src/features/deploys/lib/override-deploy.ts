import type { ApolloClient } from "@apollo/client";
import {
  DeploysDocument,
  WorkspaceOverlappingDeployPolicyDocument,
} from "@/graphql/definitions";
import { inProgressDeploysVariables } from "@/features/deploys/lib/deploy-notices";

/**
 * Under the workspace's Override Overlapping Deploy Policy with a deploy in
 * progress on `serviceId`, returns the id of the deploy that a new deploy
 * would cancel (Render's `confirmThenDeploy` guard, w4/m993, w35/m1082).
 *
 * Returns null under Wait, when no deploy is in progress, when `workspaceId`
 * is unset, or when either lookup fails — a failed check never holds back a
 * deploy the user asked for.
 */
export async function findInProgressDeployForOverride(
  client: Pick<ApolloClient, "query">,
  workspaceId: string | null | undefined,
  serviceId: string,
): Promise<string | null> {
  if (!workspaceId) return null;
  try {
    const { data: policy } = await client.query({
      query: WorkspaceOverlappingDeployPolicyDocument,
      variables: { id: workspaceId },
      fetchPolicy: "network-only",
    });
    if (policy?.workspace?.overlappingDeployPolicy !== "override") {
      return null;
    }
    const { data } = await client.query({
      query: DeploysDocument,
      variables: inProgressDeploysVariables(serviceId),
      fetchPolicy: "network-only",
    });
    return data?.deploys?.find((d) => !!d?.id)?.id ?? null;
  } catch {
    return null;
  }
}
