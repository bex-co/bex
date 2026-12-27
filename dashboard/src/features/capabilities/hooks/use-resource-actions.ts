// Resource action results are short-lived evaluations bound to the exact
// workspace, resource and access generation that requested them.

import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useApolloClient } from "@apollo/client/react";
import {
  queryProjection,
  type ProjectionField,
} from "@/features/capabilities/api/query-projection";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useCapabilityReceipt } from "@/features/capabilities/hooks/use-capability-receipt";
import { getAccessGeneration } from "@/features/capabilities/lib/access-generation";
import { snapshotIsFresh } from "@/features/capabilities/lib/capability-policy";
import {
  toResourceSnapshot,
  type ResourceActionSnapshot,
} from "@/features/capabilities/lib/resource-actions";

export type ResourceActionsState =
  | { status: "checking"; refresh: () => Promise<void> }
  | { status: "unavailable"; refresh: () => Promise<void> }
  | {
      status: "ready";
      snapshot: ResourceActionSnapshot;
      refresh: () => Promise<void>;
    };

type ProjectionResult =
  | { status: "checking" | "unavailable" }
  | { status: "ready"; snapshot: ResourceActionSnapshot };

/**
 * `state` is the resource's state as the caller renders it: whether it is
 * suspended, or what its Disk tab shows. A decision's precondition reads that state
 * (w4/132: Resume is `not_suspended` on a running resource), so when it
 * changes the old answer is withdrawn and the projection asked again, rather
 * than offering the new state's action with the old state's reason until the
 * next poll (w4/m578).
 */
function useProjection(
  field: ProjectionField,
  resourceId: string | null,
  state?: boolean | string,
): ResourceActionsState {
  const { currentWorkspaceId: workspaceId } = useWorkspace();
  const capabilities = useCapabilities();
  const client = useApolloClient();
  const { generation } = capabilities;
  const checkedAt = useCapabilityReceipt();
  const eligible =
    capabilities.loaded && !capabilities.stale && !capabilities.unavailable;
  const lease = useMemo(
    () => ({
      workspaceId,
      resourceId,
      state,
      generation,
      checkedAt,
      eligible,
    }),
    [workspaceId, resourceId, state, generation, checkedAt, eligible],
  );
  // A layout effect, so the request effect below already sees this lease.
  const currentLease = useRef(lease);
  useLayoutEffect(() => {
    currentLease.current = lease;
  }, [lease]);
  const inFlight = useRef<AbortController | null>(null);
  const [result, setResult] = useState<{
    lease: typeof lease;
    value: ProjectionResult;
  } | null>(null);
  const settle = useCallback(
    (value: ProjectionResult) => setResult({ lease, value }),
    [lease],
  );

  // Answers through `onAnswer` only while this request is still the lease's
  // newest. `announce` withdraws the answer this same lease already holds; a
  // new lease has none and renders as checking until its first (see below).
  const evaluate = useCallback(
    async (
      onAnswer: (value: ProjectionResult) => void,
      { announce }: { announce: boolean },
    ) => {
      if (
        !workspaceId ||
        !resourceId ||
        !eligible ||
        currentLease.current !== lease
      )
        return;
      inFlight.current?.abort();
      const ac = new AbortController();
      inFlight.current = ac;
      const accessGeneration = getAccessGeneration();
      const current = () =>
        !ac.signal.aborted &&
        currentLease.current === lease &&
        getAccessGeneration() === accessGeneration;
      if (announce) onAnswer({ status: "checking" });
      try {
        const rows = await queryProjection(
          client,
          field,
          resourceId,
          workspaceId,
          ac.signal,
        );
        if (!current()) return;
        if (!rows) throw new Error("action check unavailable");
        onAnswer({
          status: "ready",
          snapshot: toResourceSnapshot(workspaceId, resourceId, rows),
        });
      } catch {
        if (current()) onAnswer({ status: "unavailable" });
      } finally {
        if (inFlight.current === ac) inFlight.current = null;
      }
    },
    [client, field, workspaceId, resourceId, eligible, lease],
  );
  const refresh = useCallback(
    () => evaluate(settle, { announce: true }),
    [evaluate, settle],
  );

  // The provider's shared focus/reconnect/poll lifecycle renews checkedAt.
  // Its expiry disables these results too, without adding one timer per row.
  useEffect(() => {
    void evaluate(settle, { announce: false });
    return () => inFlight.current?.abort();
  }, [evaluate, settle]);

  if (capabilities.unavailable || capabilities.stale)
    return { status: "unavailable", refresh };
  if (!eligible || result?.lease !== lease)
    return { status: "checking", refresh };
  if (
    result.value.status === "ready" &&
    !snapshotIsFresh(result.value.snapshot)
  )
    return { status: "unavailable", refresh };
  return { ...result.value, refresh };
}

/** `suspended` re-asks on a lifecycle change (see useProjection). */
export function useServerActions(
  serviceId: string | null,
  suspended?: boolean,
): ResourceActionsState {
  return useProjection("serverActions", serviceId, suspended);
}

export function useDeployActions(
  serviceId: string | null,
): ResourceActionsState {
  return useProjection("deployActions", serviceId);
}

const ADMIN_ONLY_PROJECTION = {
  service: "serverActions",
  database: "databaseActions",
  keyValue: "keyValueActions",
  envGroup: "envGroupActions",
} as const satisfies Record<string, ProjectionField>;

/**
 * The decisions of the verbs a protected environment keeps to Admins on a
 * datastore or an environment group (w4/m594), and a service's or a
 * datastore's delete (w4/724): `serverActions`, `databaseActions`,
 * `keyValueActions` or `envGroupActions`. A null id asks nothing, and a new
 * `state` asks again (see useProjection).
 */
export function useAdminOnlyProjection(
  kind: keyof typeof ADMIN_ONLY_PROJECTION,
  id: string | null,
  state?: string,
): ResourceActionsState {
  return useProjection(ADMIN_ONLY_PROJECTION[kind], id, state);
}

/**
 * A datastore's lifecycle decisions, `databaseActions` or `keyValueActions`
 * (w4/m578); a null id asks nothing.
 */
export function useDatastoreActions(
  kind: "database" | "keyValue",
  id: string | null,
  suspended: boolean,
): ResourceActionsState {
  return useProjection(
    kind === "database" ? "databaseActions" : "keyValueActions",
    id,
    suspended,
  );
}
