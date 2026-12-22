// ADR087 (w6/m141): hooks binding the per-resource action projections to the
// exact workspace + target on screen. A snapshot answers only for the
// workspace selected when it was fetched and the resource it was asked about —
// consumers read through resourceDecision/isExecutable, which fail closed on
// any mismatch. Snapshots refresh on the m139 access generation: a new
// identity/workspace/access generation must never gate on stale decisions.
//
// The hook is a thin shell over the pure reducer in resource-actions.ts: it
// issues Apollo fetches and dispatches their landings. A fetch's answer is
// stamped only if the binding it was issued under is still current when it
// lands, so cached rows can never be stamped fresh under a new binding. The
// shared poll renews 5 s before the freshness window ends, so an open screen
// keeps its last fresh answer while the renewal is in flight; a failed
// renewal fails closed only once that answer is past the window. An
// invalidating re-read (evidence change, post-action refresh, generation
// bump) instead keeps the last answer on screen but blocked — visible,
// never executable — until the re-read lands; a workspace/resource change
// drops it at once.

import { useEffect, useMemo, useReducer, useRef, useState } from "react";
import { useQuery } from "@apollo/client/react";
import type { DocumentNode } from "graphql";
import { useForegroundPollInterval } from "@/common/hooks/use-recovery";
import {
  MobileDatabaseActionsDocument,
  MobileDeployActionsDocument,
  MobileKeyValueActionsDocument,
  MobileServerActionsDocument,
} from "@/generated-graphql";
import { CAPABILITY_FRESHNESS_MS } from "../capability-policy";
import { useCapabilities } from "../capabilities-provider";
import { useHeldAccess } from "../use-held-access";
import { useWorkspace } from "../../workspaces/workspace-provider";
import {
  initialResourceSnapshotState,
  projectResourceSnapshot,
  resourceSnapshotIsFresh,
  resourceSnapshotReducer,
  sameBinding,
  toResourceSnapshot,
  type ResourceActionSnapshot,
  type ResourceSnapshotBinding,
} from "../resource-actions";

export type ResourceActionsState =
  | { status: "checking"; refresh: () => Promise<void> }
  | { status: "unavailable"; refresh: () => Promise<void> }
  | {
      status: "ready";
      snapshot: ResourceActionSnapshot;
      /**
       * A same-binding re-read is in flight. A still-fresh snapshot stays on
       * screen and executable, so nothing flickers on a renewal.
       */
      refreshing: boolean;
      /**
       * An invalidating re-read is in flight: the snapshot stays on screen
       * (buttons and action results do not vanish) but nothing may run on it.
       */
      blocked: boolean;
      /** Access to the workspace itself is being re-read: visible, never executable. */
      accessRechecking: boolean;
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

const RENEW_MS = CAPABILITY_FRESHNESS_MS - 5_000;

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
  // Renew 5 s before the freshness window ends (the grants provider's shared
  // poll does the same), so a landing renews the stamp instead of racing expiry
  // on an open screen.
  const pollInterval = useForegroundPollInterval(RENEW_MS);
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

  const binding: ResourceSnapshotBinding | null = useMemo(
    () =>
      workspaceId === null || resourceId === null
        ? null
        : { workspaceId, resourceId, generation },
    [workspaceId, resourceId, generation],
  );
  const [snapshotState, dispatch] = useReducer(
    resourceSnapshotReducer,
    initialResourceSnapshotState,
  );
  const [now, setNow] = useState(() => Date.now());
  const bindingRef = useRef(binding);
  bindingRef.current = binding;
  const issuedRef = useRef<ResourceSnapshotBinding | null>(null);
  const wasLoadingRef = useRef(false);

  // A workspace/resource binding change drops the previous answer at once; a
  // generation-only bump keeps it on screen, blocked. A fetch still in
  // flight was issued under the old binding: its landing is stamped only
  // when the variables themselves changed (Apollo's in-flight fetch is then
  // the new variables'), never for a generation-only change, whose re-read
  // the evidence effect below issues afresh.
  const boundRef = useRef<ResourceSnapshotBinding | null>(null);
  useEffect(() => {
    if (sameBinding(boundRef.current, binding)) return;
    const previous = boundRef.current;
    boundRef.current = binding;
    dispatch({ type: "rebind", binding });
    if (wasLoadingRef.current) {
      issuedRef.current =
        previous !== null &&
        binding !== null &&
        (previous.workspaceId !== binding.workspaceId ||
          previous.resourceId !== binding.resourceId)
          ? binding
          : null;
    }
  }, [binding]);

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
    if (changed && !skip && operate.active) {
      const current = bindingRef.current;
      if (current) {
        dispatch({ type: "invalidate", binding: current });
        // The re-read's landing stamps under this binding even if another
        // fetch was already in flight when it was issued.
        issuedRef.current = current;
        wasLoadingRef.current = true;
      }
      void query.refetch().catch(() => undefined);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [generation, ...evidence]);

  // Stamp at landing, under the binding the fetch was issued under: capture
  // it when loading starts, and answer/fail only if it is still current when
  // loading ends. Cached rows served without a fetch never stamp.
  useEffect(() => {
    if (query.loading) {
      if (!wasLoadingRef.current) {
        wasLoadingRef.current = true;
        issuedRef.current = bindingRef.current;
        if (issuedRef.current)
          dispatch({ type: "begin", binding: issuedRef.current });
      }
      return;
    }
    if (!wasLoadingRef.current) return;
    wasLoadingRef.current = false;
    const issued = issuedRef.current;
    issuedRef.current = null;
    if (!issued || !sameBinding(issued, bindingRef.current)) return;
    const rows = selectRows(query.data, field);
    if (rows && !query.error) {
      dispatch({
        type: "answer",
        binding: issued,
        snapshot: toResourceSnapshot(
          issued.workspaceId,
          issued.resourceId,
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
          Date.now(),
        ),
      });
      setNow(Date.now());
    } else if (query.error) {
      dispatch({ type: "fail", binding: issued });
    }
  }, [query.loading, query.data, query.error, field]);

  // Re-render at the kept answer's expiry if no renewal has landed by then,
  // so the screen fails closed on time instead of at the next poll.
  // Nobody renews a covered screen's answer: it stays in place, blocked, for
  // the re-read of the return.
  const kept = snapshotState.snapshot;
  const polling = operate.active && pollInterval !== 0;
  const latest = useRef({ kept, polling });
  latest.current = { kept, polling };
  useEffect(() => {
    if (kept === null) return;
    const timer = setTimeout(
      () => {
        if (latest.current.polling) dispatch({ type: "tick" });
        else if (bindingRef.current)
          dispatch({ type: "invalidate", binding: bindingRef.current });
        setNow(Date.now());
      },
      Math.max(0, kept.receivedAt + CAPABILITY_FRESHNESS_MS - Date.now()),
    );
    return () => clearTimeout(timer);
  }, [kept]);

  const refresh = async () => {
    const current = bindingRef.current;
    if (skip || !operate.active || !current) return;
    dispatch({ type: "invalidate", binding: current });
    issuedRef.current = current;
    wasLoadingRef.current = true;
    try {
      await query.refetch();
    } catch {
      // Fail closed: the landing's error dispatches `fail`, which drops the
      // blocked answer at once (read as unavailable).
    }
  };
  // The poll counts a full interval from the return, which can outlast the
  // answer kept from before: renew that one on its own time.
  const refreshRef = useRef(refresh);
  refreshRef.current = refresh;
  useEffect(() => {
    if (!polling) return;
    const age = () =>
      Date.now() - (latest.current.kept?.receivedAt ?? Date.now());
    const timer = setTimeout(
      () => {
        // The page's own refresh may have been first.
        if (age() < RENEW_MS || wasLoadingRef.current) return;
        if (age() >= CAPABILITY_FRESHNESS_MS) void refreshRef.current();
        else void query.refetch().catch(() => undefined);
      },
      Math.max(0, RENEW_MS - age()),
    );
    return () => clearTimeout(timer);
  }, [polling, query.refetch]);

  if (skip) return { status: "checking", refresh };
  const projected = projectResourceSnapshot(snapshotState, binding, now);
  if (projected.status === "ready") {
    return {
      status: "ready",
      snapshot: projected.snapshot,
      refreshing: projected.refreshing || query.loading,
      blocked: projected.blocked,
      // Access to the workspace itself may be the thing being re-read.
      accessRechecking: !operate.active,
      refresh,
    };
  }
  if (projected.status === "unavailable")
    return { status: "unavailable", refresh };
  return { status: "checking", refresh };
}

function selectRows(data: unknown, field: string): RawRow[] | undefined {
  if (!data || typeof data !== "object") return undefined;
  const rows = (data as Record<string, unknown>)[field];
  return Array.isArray(rows) ? (rows as RawRow[]) : undefined;
}

/**
 * The decisions an action may run on: a ready snapshot that is still fresh.
 * A same-binding poll renewal in flight (`refreshing` without `blocked`)
 * does not withdraw it; an invalidating re-read (`blocked`), an access
 * recheck, and a stale answer (however the caller still holds them) always do.
 */
export function executableSnapshot(
  state: ResourceActionsState,
  now = Date.now(),
): ResourceActionSnapshot | null {
  return state.status === "ready" &&
    !state.blocked &&
    !state.accessRechecking &&
    resourceSnapshotIsFresh(state.snapshot, now)
    ? state.snapshot
    : null;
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
