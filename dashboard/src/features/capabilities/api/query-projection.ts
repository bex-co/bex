// One read of a per-resource action projection (ADR087 / w6/m143), shared by
// the projection hooks and the dispatch recheck so both ask the same question
// the same way. Datastores joined in w4/m578, environment groups in w4/m594.

import type { ApolloClient } from "@apollo/client";
import type { DocumentNode } from "graphql";
import {
  DatabaseActionsDocument,
  DeployActionsDocument,
  EnvGroupActionsDocument,
  KeyValueActionsDocument,
  ServerActionsDocument,
} from "@/graphql/definitions";
import type { ResourceActionInput } from "@/features/capabilities/lib/resource-actions";

export type ProjectionField =
  | "serverActions"
  | "deployActions"
  | "databaseActions"
  | "keyValueActions"
  | "envGroupActions";

const DOCUMENTS: Record<ProjectionField, DocumentNode> = {
  serverActions: ServerActionsDocument,
  deployActions: DeployActionsDocument,
  databaseActions: DatabaseActionsDocument,
  keyValueActions: KeyValueActionsDocument,
  envGroupActions: EnvGroupActionsDocument,
};

/**
 * A read of `field`'s decisions for `resourceId` in the selected workspace,
 * always from the server, or undefined when the response carries no decision
 * list. Every failure rejects: callers read both as "couldn't check". A
 * service's answer is also left in the Apollo cache, where its Settings page
 * and loading frame learn which sections to draw as Render's no-permission
 * card before their own read answers (w1/302); nothing is enabled from there.
 */
export async function queryProjection(
  client: Pick<ApolloClient, "query">,
  field: ProjectionField,
  resourceId: string,
  workspaceId: string,
  signal: AbortSignal,
): Promise<ResourceActionInput[] | undefined> {
  const response = await client.query({
    query: DOCUMENTS[field],
    variables:
      field === "deployActions"
        ? { serviceId: resourceId, ownerId: workspaceId }
        : { id: resourceId, ownerId: workspaceId },
    fetchPolicy: field === "serverActions" ? "network-only" : "no-cache",
    errorPolicy: "none",
    context: { fetchOptions: { signal }, queryDeduplication: false },
  });
  const rows = (
    response.data as Record<string, ResourceActionInput[]> | undefined
  )?.[field];
  return Array.isArray(rows) ? rows : undefined;
}
