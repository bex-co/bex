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
import {
  toResourceSnapshot,
  type ResourceActionInput,
  type ResourceActionSnapshot,
} from "@/features/capabilities/lib/resource-actions";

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

/** The projections whose last answer `cachedProjection` reads. */
export type CachedProjectionField = Exclude<ProjectionField, "deployActions">;

/**
 * A read of `field`'s decisions for `resourceId` in the selected workspace,
 * always from the server, or undefined when the response carries no decision
 * list. Every failure rejects: callers read both as "couldn't check". Every
 * answer but a deploy's is also left in the Apollo cache, where a page learns
 * what is refused before its own read answers (w1/302, w6/448,
 * w3-routine/285); nothing is enabled from there.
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
    fetchPolicy: field === "deployActions" ? "no-cache" : "network-only",
    errorPolicy: "none",
    context: { fetchOptions: { signal }, queryDeduplication: false },
  });
  const rows = (
    response.data as Record<string, ResourceActionInput[]> | undefined
  )?.[field];
  return Array.isArray(rows) ? rows : undefined;
}

/** The projection that decides each resource's admin-only actions. */
export const ADMIN_ONLY_PROJECTION = {
  service: "serverActions",
  database: "databaseActions",
  keyValue: "keyValueActions",
  envGroup: "envGroupActions",
} as const satisfies Record<string, CachedProjectionField>;

/** The last answer `queryProjection` left in the cache, or null without one. */
export function cachedProjection(
  client: Pick<ApolloClient, "cache">,
  field: CachedProjectionField,
  resourceId: string,
  workspaceId: string,
): ResourceActionSnapshot | null {
  const rows = client.cache.readQuery<Record<string, ResourceActionInput[]>>({
    query: DOCUMENTS[field],
    variables: { id: resourceId, ownerId: workspaceId },
  })?.[field];
  return rows ? toResourceSnapshot(workspaceId, resourceId, rows) : null;
}
