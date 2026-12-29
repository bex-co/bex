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
  ADMIN_ONLY_PROJECTION,
  type ProjectionField,
} from "@/features/capabilities/api/query-projection";
import {
  readProjection,
  type ProjectionReading,
} from "@/features/capabilities/api/shared-projection";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useCapabilityReceipt } from "@/features/capabilities/hooks/use-capability-receipt";
import { getAccessGeneration } from "@/features/capabilities/lib/access-generation";
import {
  CAPABILITY_FRESHNESS_MS,
  snapshotIsFresh,
} from "@/features/capabilities/lib/capability-policy";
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
 *
 * The shared capability check's receipt asks the projection again too, every
 * 25 s. That re-check withdraws nothing while it runs: the last answer about
 * the same subject stands until the new one arrives or its own 30 s are up, so
 * a check that changes nothing is not seen (w3-routine/285).
 *
 * Every reader of one projection asks in the same moment, so they share one
 * request (`readProjection`, w3-routine/296).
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
  // What an answer is about. A change of any of it makes a new subject, which
  // no earlier answer speaks for.
  const subject = useMemo(
    () => ({ workspaceId, resourceId, state, generation, eligible }),
    [workspaceId, resourceId, state, generation, eligible],
  );
  const lease = useMemo(() => ({ subject, checkedAt }), [subject, checkedAt]);
  // A layout effect, so the request effect below already sees this lease.
  const currentLease = useRef(lease);
  useLayoutEffect(() => {
    currentLease.current = lease;
  }, [lease]);
  const inFlight = useRef<ProjectionReading | null>(null);
  const [result, setResult] = useState<{
    lease: typeof lease;
    value: ProjectionResult;
  } | null>(null);
  const settle = useCallback(
    (value: ProjectionResult) => setResult({ lease, value }),
    [lease],
  );

  // Answers through `onAnswer` only while this request is still the lease's
  // newest. `anew` withdraws the answer shown until then and sends a request of
  // its own; without it the subject's last answer stands, and a new subject,
  // which has none, renders as checking until its first (see below).
  const evaluate = useCallback(
    async (
      onAnswer: (value: ProjectionResult) => void,
      { anew }: { anew: boolean },
    ) => {
      if (
        !workspaceId ||
        !resourceId ||
        !eligible ||
        currentLease.current !== lease
      )
        return;
      inFlight.current?.leave();
      const accessGeneration = getAccessGeneration();
      const reading = readProjection(
        client,
        {
          field,
          resourceId,
          workspaceId,
          checkedAt: lease.checkedAt,
          state: lease.subject.state,
        },
        { anew },
      );
      inFlight.current = reading;
      const current = () =>
        inFlight.current === reading &&
        currentLease.current === lease &&
        getAccessGeneration() === accessGeneration;
      if (anew) onAnswer({ status: "checking" });
      try {
        const rows = await reading.rows;
        if (!current()) return;
        if (!rows) throw new Error("action check unavailable");
        onAnswer({
          status: "ready",
          snapshot: toResourceSnapshot(workspaceId, resourceId, rows),
        });
      } catch {
        if (current()) onAnswer({ status: "unavailable" });
      } finally {
        if (inFlight.current === reading) inFlight.current = null;
      }
    },
    [client, field, workspaceId, resourceId, eligible, lease],
  );
  const refresh = useCallback(
    () => evaluate(settle, { anew: true }),
    [evaluate, settle],
  );

  // The provider's shared focus/reconnect/poll lifecycle renews checkedAt.
  // Its expiry disables these results too, without adding one timer per row.
  useEffect(() => {
    void evaluate(settle, { anew: false });
    return () => inFlight.current?.leave();
  }, [evaluate, settle]);

  const answer = result?.lease.subject === subject ? result.value : null;
  const rechecking = result?.lease !== lease;
  const snapshot = answer?.status === "ready" ? answer.snapshot : null;
  const fresh = snapshot !== null && snapshotIsFresh(snapshot);
  // The answer held through a re-check expires on a timer of its own: nothing
  // else renders until the re-check answers or the next receipt comes.
  const heldSince = rechecking && fresh ? snapshot.receivedAt : null;
  useEffect(() => {
    if (heldSince === null) return;
    const timeout = window.setTimeout(
      () => setResult((current) => (current === result ? null : current)),
      Math.max(0, heldSince + CAPABILITY_FRESHNESS_MS - Date.now()),
    );
    return () => window.clearTimeout(timeout);
  }, [heldSince, result]);

  if (capabilities.unavailable || capabilities.stale)
    return { status: "unavailable", refresh };
  if (!eligible || !answer || (rechecking && !fresh))
    return { status: "checking", refresh };
  if (snapshot && !fresh) return { status: "unavailable", refresh };
  return { ...answer, refresh };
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
  state?: boolean | string,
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
