// ADR087 (w6/m141): hooks binding the per-resource action projections to the
// exact workspace + target on screen. A snapshot answers only for the
// workspace selected when it was fetched and the resource it was asked about —
// consumers read through resourceDecision/isExecutable, which fail closed on
// any mismatch. Snapshots refresh on the m139 access generation: a new
// identity/workspace/access generation must never gate on stale decisions.

import { useEffect, useRef } from "react";
import { useQuery } from "@apollo/client/react";
import type { DocumentNode } from "graphql";
import { useForegroundPollInterval } from "@/common/hooks/use-recovery";
import {
  MobileDatabaseActionsDocument,
  MobileDeployActionsDocument,
  MobileKeyValueActionsDocument,
  MobileServerActionsDocument,
} from "@/generated-graphql";
import { useCapabilities } from "../capabilities-provider";
import { useHeldAccess } from "../use-held-access";
import { useWorkspace } from "../../workspaces/workspace-provider";
import {
  toResourceSnapshot,
  type ResourceActionSnapshot,
} from "../resource-actions";

export type ResourceActionsState =
  | { status: "checking"; refresh: () => Promise<void> }
  | { status: "unavailable"; refresh: () => Promise<void> }
  | {
      status: "ready";
      snapshot: ResourceActionSnapshot;
      /**
       * These decisions are being re-read. They stay on screen, so a button
       * and an action's result do not vanish, but nothing may run on them.
       */
      refreshing: boolean;
      refresh: () => Promise<void>;
    };

/** What the page shows of the resource's state: see useProjection. */
type Evidence = readonly (string | boolean | null | undefined)[];

type RawRow = {
  action?: string | null;
  outcome?: string | null;
  reason?: string | null;
  precondition?: string | null;
};

// A re-read asked for because the state just changed must not join a request
// that left before the change and would answer from the old state.
const REREAD_CONTEXT = { queryDeduplication: false };

function useProjection(
  document: DocumentNode,
  field: string,
  idVariable: "id" | "serviceId",
  resourceId: string | null,
  evidence: Evidence,
): ResourceActionsState {
  const { selected } = useWorkspace();
  const { generation } = useCapabilities();
  const operate = useHeldAccess("can_operate");
  const pollInterval = useForegroundPollInterval();
  const workspaceId = selected?.id ?? null;
  // Asked only once access to this workspace is confirmed: an earlier request
  // is refused on the device, and would read as "unavailable" until the next
  // poll. Every action needs can_operate, so nobody else needs the answer.
  const skip = workspaceId === null || resourceId === null || !operate.open;
  // The workspace is part of the variables, so rows read in one workspace are
  // never the answer for another.
  const query = useQuery(document, {
    variables: { [idVariable]: resourceId ?? "", ownerId: workspaceId ?? "" },
    skip,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
    pollInterval: operate.active ? pollInterval : 0,
    context: REREAD_CONTEXT,
  });

  // m139 dispatch gate: access/identity/workspace transitions invalidate
  // every projected decision, and so does a change in the state the page
  // shows (evidence): a service seen suspended must not still offer Restart.
  // A value that only just loaded is not a change.
  const seen = useRef({ generation, evidence });
  useEffect(() => {
    const previous = seen.current;
    seen.current = { generation, evidence };
    const changed =
      previous.generation !== generation ||
      previous.evidence.some(
        (value, index) => value != null && value !== evidence[index],
      );
    if (changed && !skip && operate.active)
      void query.refetch().catch(() => undefined);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [generation, ...evidence]);

  const refresh = async () => {
    if (skip || !operate.active) return;
    try {
      await query.refetch();
    } catch {
      // Fail closed: the query's own error below reads as unavailable.
    }
  };
  if (skip) return { status: "checking", refresh };
  const rows = selectRows(query.data, field);
  if (rows) {
    return {
      status: "ready",
      // Access to the workspace itself may be the thing being re-read.
      refreshing: query.loading || !operate.active,
      refresh,
      snapshot: toResourceSnapshot(
        workspaceId,
        resourceId,
        rows.flatMap((row) =>
          row.action && row.outcome
            ? [
                {
                  action: row.action,
                  outcome: row.outcome,
                  reason: row.reason ?? null,
                  precondition: row.precondition ?? null,
                },
              ]
            : [],
        ),
      ),
    };
  }
  if (query.error && !query.loading) return { status: "unavailable", refresh };
  return { status: "checking", refresh };
}

function selectRows(data: unknown, field: string): RawRow[] | undefined {
  if (!data || typeof data !== "object") return undefined;
  const rows = (data as Record<string, unknown>)[field];
  return Array.isArray(rows) ? (rows as RawRow[]) : undefined;
}

/** The decisions an action may run on: null while they are being re-read. */
export function executableSnapshot(
  state: ResourceActionsState,
): ResourceActionSnapshot | null {
  return state.status === "ready" && !state.refreshing ? state.snapshot : null;
}

/** Lifecycle + cron decisions for one service (serverActions). */
export function useServerActions(
  serviceId: string | null,
  ...evidence: Evidence
): ResourceActionsState {
  return useProjection(
    MobileServerActionsDocument,
    "serverActions",
    "id",
    serviceId,
    evidence,
  );
}

/** Deploy trigger/cancel/rollback decisions for one service. */
export function useDeployActions(
  serviceId: string | null,
  ...evidence: Evidence
): ResourceActionsState {
  return useProjection(
    MobileDeployActionsDocument,
    "deployActions",
    "serviceId",
    serviceId,
    evidence,
  );
}

/** Lifecycle decisions for one Postgres database. */
export function useDatabaseActions(
  databaseId: string | null,
  ...evidence: Evidence
): ResourceActionsState {
  return useProjection(
    MobileDatabaseActionsDocument,
    "databaseActions",
    "id",
    databaseId,
    evidence,
  );
}

/** Lifecycle decisions for one Key Value store. */
export function useKeyValueActions(
  storeId: string | null,
  ...evidence: Evidence
): ResourceActionsState {
  return useProjection(
    MobileKeyValueActionsDocument,
    "keyValueActions",
    "id",
    storeId,
    evidence,
  );
}
