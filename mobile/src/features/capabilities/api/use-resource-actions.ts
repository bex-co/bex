// ADR087 (w6/m141): hooks binding the per-resource action projections to the
// exact workspace + target on screen. A snapshot answers only for the
// workspace selected when it was fetched and the resource it was asked about —
// consumers read through resourceDecision/isExecutable, which fail closed on
// any mismatch. Snapshots refresh on the m139 access generation: a new
// identity/workspace/access generation must never gate on stale decisions.
//
// Freshness (the grants' 30s window, capability-policy): a snapshot is
// stamped when its answer lands and read only while fresh. The hook re-asks
// 5s BEFORE expiry and keeps returning the last fresh snapshot while that
// same-binding re-ask is in flight, so a healthy answer never flickers; a
// failed re-ask goes unavailable only once the window has passed. A
// generation, workspace, or resource change rebinds at once — the previous
// snapshot never gates the new target, not even briefly.

import { useEffect, useRef, useState } from "react";
import { useQuery } from "@apollo/client/react";
import type { DocumentNode } from "graphql";
import {
  MobileDatabaseActionsDocument,
  MobileDeployActionsDocument,
  MobileKeyValueActionsDocument,
  MobileServerActionsDocument,
} from "@/generated-graphql";
import { useCapabilities } from "../capabilities-provider";
import { useWorkspace } from "../../workspaces/workspace-provider";
import { CAPABILITY_FRESHNESS_MS } from "../capability-policy";
import {
  resourceSnapshotIsFresh,
  toResourceSnapshot,
  type ResourceActionSnapshot,
} from "../resource-actions";

export type ResourceActionsState =
  | { status: "checking"; refresh: () => Promise<void> }
  | { status: "unavailable"; refresh: () => Promise<void> }
  | {
      status: "ready";
      snapshot: ResourceActionSnapshot;
      refresh: () => Promise<void>;
    };

type RawRow = {
  action?: string | null;
  outcome?: string | null;
  reason?: string | null;
  precondition?: string | null;
};

// Re-ask this long before the freshness window lapses (the grants provider
// polls at FRESHNESS-5s the same way), leaving a round-trip of slack.
const RENEW_BEFORE_EXPIRY_MS = 5_000;
const RETRY_AFTER_FAILURE_MS = 5_000;

function rowsToSnapshot(
  workspaceId: string,
  resourceId: string,
  rows: readonly RawRow[],
  receivedAt: number,
): ResourceActionSnapshot {
  return toResourceSnapshot(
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
    receivedAt,
  );
}

type BoundSnapshot = { key: string; snapshot: ResourceActionSnapshot };

function useProjection(
  document: DocumentNode,
  variables: Record<string, string>,
  select: (data: unknown) => readonly RawRow[] | null | undefined,
  resourceId: string | null,
): ResourceActionsState {
  const { selected } = useWorkspace();
  const capabilities = useCapabilities();
  const workspaceId = selected?.id ?? null;
  const query = useQuery(document, {
    variables,
    skip: workspaceId === null || resourceId === null,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
  });

  // The binding this screen's decisions answer for: access generation,
  // workspace, and resource. Any change invalidates the bound snapshot.
  const generation = capabilities.generation;
  const key = `${generation}|${workspaceId ?? ""}|${resourceId ?? ""}`;
  const [bound, setBound] = useState<BoundSnapshot | null>(null);
  const [clock, setClock] = useState(Date.now);
  const boundRef = useRef<BoundSnapshot | null>(null);
  boundRef.current = bound;
  const variablesRef = useRef(variables);
  variablesRef.current = variables;
  const [renewals, setRenewals] = useState(0);

  // m139 dispatch gate: access/identity/workspace transitions invalidate
  // every projected decision. Refetch for the new generation; the snapshot
  // below stays bound to the previous workspace until the fresh answer lands.
  useEffect(() => {
    if (workspaceId !== null && resourceId !== null) {
      void query.refetch(variables).catch(() => undefined);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [generation]);

  const refresh = async () => {
    try {
      await query.refetch(variables);
    } catch {
      // Fail closed: a failed recheck leaves the previous snapshot in place
      // for display until its freshness window lapses, then unavailable.
    }
  };

  // Stamp the bound snapshot when an answer lands: not loading, rows present,
  // and not a failed re-ask against an existing bound snapshot (that would
  // repaint the old answer as fresh). A first partial answer (errorPolicy
  // "all" rows beside an error) stamps, as the render below readies it.
  const rows = select(query.data);
  const stampReady = !query.loading && rows !== undefined && rows !== null;
  useEffect(() => {
    if (!stampReady || workspaceId === null || resourceId === null) return;
    if (query.error && boundRef.current?.key === key) return;
    const receivedAt = Date.now();
    boundRef.current = {
      key,
      snapshot: rowsToSnapshot(workspaceId, resourceId, rows, receivedAt),
    };
    setBound(boundRef.current);
    setClock(receivedAt);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [stampReady, query.loading, query.error, query.data, key]);

  // Renew before expiry, on the bound snapshot's own clock. A failed re-ask
  // retries after a pause; the freshness gate goes unavailable only when the
  // window itself has passed without a successful answer.
  const live = bound?.key === key ? bound.snapshot : null;
  useEffect(() => {
    if (!live || workspaceId === null || resourceId === null) return;
    const delay = Math.max(
      RETRY_AFTER_FAILURE_MS,
      live.receivedAt +
        (CAPABILITY_FRESHNESS_MS - RENEW_BEFORE_EXPIRY_MS) -
        Date.now(),
    );
    const timer = setTimeout(() => {
      void query
        .refetch(variablesRef.current)
        .catch(() => undefined)
        .finally(() => setRenewals((n) => n + 1));
    }, delay);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [live, key, renewals]);

  // Flip to the expiry render even when nothing else re-renders (the grants
  // provider's clock, same shape): at receivedAt+FRESHNESS the bound answer
  // stops gating and the stale branch below answers unavailable.
  useEffect(() => {
    if (!live) return;
    const timeout = setTimeout(
      () => setClock(Date.now()),
      Math.max(0, live.receivedAt + CAPABILITY_FRESHNESS_MS - Date.now()),
    );
    return () => clearTimeout(timeout);
  }, [live]);

  if (workspaceId === null || resourceId === null)
    return { status: "checking", refresh };
  // A fresh bound snapshot answers even while a same-binding re-ask is in
  // flight (query.loading): the last confirmed answer stays on screen, as
  // the grants provider keeps its poll answer. Only a binding change (new
  // generation/workspace/resource) drops to checking below.
  if (live && resourceSnapshotIsFresh(live, clock))
    return { status: "ready", refresh, snapshot: live };
  // Only a completed response for the CURRENT variables binds. Cached rows
  // from a previous target (or a previous workspace) in flight must never
  // gate this target's controls — fail closed until the fresh answer lands.
  if (query.loading) return { status: "checking", refresh };
  if (query.error && rows === undefined)
    return { status: "unavailable", refresh };
  // The bound answer went stale and the re-ask did not renew it: past the
  // window a failed recheck is unavailable, never the old snapshot.
  if (live) return { status: "unavailable", refresh };
  // A completed answer with no bound snapshot yet stamps in the effect above
  // on this same commit and reads ready next render; checking until then is
  // the same first-load frame loading just showed.
  if (rows) return { status: "checking", refresh };
  if (query.error) return { status: "unavailable", refresh };
  return { status: "checking", refresh };
}

function selectField(field: string) {
  return (data: unknown): readonly RawRow[] | null | undefined => {
    if (!data || typeof data !== "object") return undefined;
    const rows = (data as Record<string, unknown>)[field];
    return Array.isArray(rows) ? (rows as RawRow[]) : undefined;
  };
}

/** Lifecycle + cron decisions for one service (serverActions). */
export function useServerActions(
  serviceId: string | null,
): ResourceActionsState {
  return useProjection(
    MobileServerActionsDocument,
    { id: serviceId ?? "" },
    selectField("serverActions"),
    serviceId,
  );
}

/** Deploy trigger/cancel/rollback decisions for one service. */
export function useDeployActions(
  serviceId: string | null,
): ResourceActionsState {
  return useProjection(
    MobileDeployActionsDocument,
    { serviceId: serviceId ?? "" },
    selectField("deployActions"),
    serviceId,
  );
}

/** Lifecycle decisions for one Postgres database. */
export function useDatabaseActions(
  databaseId: string | null,
): ResourceActionsState {
  return useProjection(
    MobileDatabaseActionsDocument,
    { id: databaseId ?? "" },
    selectField("databaseActions"),
    databaseId,
  );
}

/** Lifecycle decisions for one Key Value store. */
export function useKeyValueActions(
  storeId: string | null,
): ResourceActionsState {
  return useProjection(
    MobileKeyValueActionsDocument,
    { id: storeId ?? "" },
    selectField("keyValueActions"),
    storeId,
  );
}
