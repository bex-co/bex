// The verbs a protected environment keeps to Admins on a service, a datastore
// or an environment group (render.com/docs/projects): revealing a Postgres's
// or Key Value's connection info, changing its inbound IP rules, and viewing,
// changing or deleting an environment group's variables and secret files
// (w4/m594), and deleting a service, a Postgres or a Key Value (w4/724). A
// Developer reads Render's "This action is limited to admins." on each control
// before the click, decided by bex-api's own rule (core.RestrictedDecision)
// through the resource's action projection.

import { useCallback } from "react";
import { useApolloClient } from "@apollo/client/react";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { cachedProjection } from "@/features/capabilities/api/query-projection";
import { useAdminOnlyProjection } from "@/features/capabilities/hooks/use-resource-actions";
import {
  projectionReason,
  refusalReason,
  type ResourceActionId,
} from "@/features/capabilities/lib/resource-actions";

export type AdminOnlyResource =
  "service" | "database" | "keyValue" | "envGroup";

/**
 * Why `action` on resource `id` cannot run now (still checking, refused with
 * its reason, or the check unavailable), or undefined when it may. A null id
 * asks nothing and blocks nothing. `state` is what the caller knows of the
 * resource that a refusal reads, and a change of it asks again.
 */
export function useAdminOnlyActions(
  kind: AdminOnlyResource,
  id: string | null,
  state?: string,
): (action: ResourceActionId) => string | undefined {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const projection = useAdminOnlyProjection(kind, id, state);
  return useCallback(
    (action: ResourceActionId) =>
      id === null
        ? undefined
        : projectionReason(projection, currentWorkspaceId, id, action, t),
    [projection, currentWorkspaceId, id, t],
  );
}

export interface AdminOnlyGate {
  /** Why the action cannot run now, or undefined when it may. */
  reason: string | undefined;
  /** The reason is a settled refusal, not a check still running or failed. */
  refused: boolean;
}

/**
 * `useAdminOnlyActions` for one Postgres `action` that Render's no-permission
 * card stands in for once it is refused (w6/448). While the decision is
 * checked, the last answer in the Apollo cache stands in, so a refused member
 * reads the same card on the first paint and through each re-check. A check
 * that failed holds the controls and refuses nothing.
 */
export function useDatabaseAdminOnlyGate(
  id: string,
  action: ResourceActionId,
): AdminOnlyGate {
  const { t } = useTranslations();
  const client = useApolloClient();
  const { currentWorkspaceId } = useWorkspace();
  const projection = useAdminOnlyProjection("database", id);

  function snapshot() {
    if (projection.status === "ready") return projection.snapshot;
    if (projection.status === "unavailable" || !currentWorkspaceId) return null;
    return cachedProjection(client, "databaseActions", id, currentWorkspaceId);
  }
  const refusal = refusalReason(snapshot(), currentWorkspaceId, id, action, t);
  if (refusal !== undefined) return { reason: refusal, refused: true };
  return {
    reason: projectionReason(projection, currentWorkspaceId, id, action, t),
    refused: false,
  };
}
