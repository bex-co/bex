import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { useApolloClient } from "@apollo/client/react";
import { ViewerCapabilitiesDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import {
  getAccessGeneration,
  bumpAccessGeneration,
  subscribeAccessGeneration,
} from "@/features/capabilities/lib/access-generation";
import {
  CAPABILITY_ACTIONS,
  CAPABILITY_FRESHNESS_MS,
  allowsAction,
  checkingCapabilities,
  confirmedDenied,
  downgradeDetected,
  grantReasonKey,
  snapshotIsFresh,
  toSnapshot,
  unavailableCapabilities,
  type CapabilityAction,
  type CapabilityState,
  type CapabilityBoolean,
  actionForBoolean,
} from "@/features/capabilities/lib/capability-policy";

export interface Capabilities {
  /** The caller's UPPERCASE workspace role, or null when unresolved. */
  role: string | null;
  /** Fail-closed: true only on affirmative allowed + fresh for this workspace. */
  canView: boolean;
  canViewLogs: boolean;
  canOperate: boolean;
  canCreate: boolean;
  canViewSensitive: boolean;
  canManageKeys: boolean;
  canManage: boolean;
  canManageBilling: boolean;
  /** Render's "View billing details" (w9/m620): Admin, Developer, Billing. */
  canViewBilling: boolean;
  /**
   * Render's "View service events" and "View service metrics" (w9/m621):
   * Admin, Developer, Contributor, Viewer — never Billing. Gates events,
   * deploy history and every metric read.
   */
  canViewActivity: boolean;
  /** A fresh check is in flight (or no workspace yet). */
  loading: boolean;
  /**
   * A definitive ready+fresh answer for the current workspace. Use with
   * `!canX` for confirmed role-denial copy; never treat unavailable/stale as
   * loaded.
   */
  loaded: boolean;
  /** Receipt older than the freshness bound — actions must not stay enabled. */
  stale: boolean;
  /** Transport / authz-service failure — not a confirmed role downgrade. */
  unavailable: boolean;
  /** Identity/workspace/access generation; obsolete responses must ignore. */
  generation: number;
  allows: (action: CapabilityAction) => boolean;
  denied: (action: CapabilityAction) => boolean;
  /** Locale key for disable-with-reason / recovery copy, or undefined. */
  reasonKey: (action: CapabilityAction) => string | undefined;
  /** Re-run a fresh evaluation (focus/reconnect/manual recovery). */
  refresh: () => Promise<void>;
}

type RefreshReason = "poll" | "focus" | "reconnect" | "manual" | "workspace";

type Eligibility = { state: CapabilityState; generation: number };

type InFlightCheck = {
  controller: AbortController;
  reason: RefreshReason;
  /** Still the newest check for the current workspace and access generation. */
  current: () => boolean;
};

const NO_ELIGIBILITY: Eligibility = {
  state: checkingCapabilities,
  generation: -1,
};

const CapabilitiesContext = createContext<Capabilities | null>(null);
// Every successful check renews the receipt, an unchanged answer too, so it
// lives in its own context: a 25s poll that confirms the same role and grants
// re-renders only its readers (useCapabilityReceipt), not every gated control
// (w36/m1148).
const CapabilityReceiptContext = createContext<number | null>(null);

/** The same decision: one workspace, role and outcome for every action. */
function sameAnswer(a: CapabilityState, b: CapabilityState): boolean {
  if (a === b) return true;
  if (a.status !== "ready" || b.status !== "ready") return false;
  return (
    a.snapshot.workspaceId === b.snapshot.workspaceId &&
    a.snapshot.role === b.snapshot.role &&
    CAPABILITY_ACTIONS.every(
      (action) => a.snapshot.grants[action] === b.snapshot.grants[action],
    )
  );
}

/**
 * When a shown state is judged. The provider shows a ready state only while
 * its receipt is fresh, and an unchanged answer keeps the snapshot it first
 * arrived with, so its grants are judged at their own receipt rather than at
 * a later clock.
 */
function judgedAt(state: CapabilityState): number {
  return state.status === "ready" ? state.snapshot.receivedAt : 0;
}

function booleansFrom(
  state: CapabilityState,
  workspaceId: string | null,
): Pick<
  Capabilities,
  | "canView"
  | "canViewLogs"
  | "canOperate"
  | "canCreate"
  | "canViewSensitive"
  | "canManageKeys"
  | "canManage"
  | "canManageBilling"
  | "canViewBilling"
  | "canViewActivity"
> {
  const flag = (key: CapabilityBoolean) =>
    allowsAction(state, workspaceId, actionForBoolean(key), judgedAt(state));
  return {
    canView: flag("canView"),
    canViewLogs: flag("canViewLogs"),
    canOperate: flag("canOperate"),
    canCreate: flag("canCreate"),
    canViewSensitive: flag("canViewSensitive"),
    canManageKeys: flag("canManageKeys"),
    canManage: flag("canManage"),
    canManageBilling: flag("canManageBilling"),
    canViewBilling: flag("canViewBilling"),
    canViewActivity: flag("canViewActivity"),
  };
}

/**
 * One coordinated capability refresh lifecycle for the dashboard (w6/m144).
 * Polls while visible, refreshes on focus/reconnect with fresh=true, and
 * expires action/sensitive eligibility after 30s even if the next read fails.
 */
export function CapabilitiesProvider({ children }: { children: ReactNode }) {
  const { currentWorkspaceId } = useWorkspace();
  const client = useApolloClient();
  const generation = useSyncExternalStore(
    subscribeAccessGeneration,
    getAccessGeneration,
    getAccessGeneration,
  );

  // `state` and `renderedEligibility` keep their identity through a check that
  // confirms the same answer; `receipt` alone moves then. `receipt` is when the
  // newest successful answer arrived, null once 30s pass without a newer one.
  const [state, setState] = useState<CapabilityState>(checkingCapabilities);
  const [receipt, setReceipt] = useState<number | null>(null);
  const lastResolved = useRef<CapabilityState>(checkingCapabilities);
  // The access generation `lastResolved` was decided under, so a denial never
  // outlives the identity or role change that bumped it.
  const lastResolvedGeneration = useRef(-1);
  // refresh() and allows() read the ref, so a check that has begun withdraws
  // eligibility before any rerender; render reads the state copy.
  const eligibility = useRef<Eligibility>(NO_ELIGIBILITY);
  const [renderedEligibility, setRenderedEligibility] =
    useState<Eligibility>(NO_ELIGIBILITY);
  const setEligibility = useCallback((next: Eligibility) => {
    eligibility.current = next;
    setRenderedEligibility((previous) =>
      previous.generation === next.generation &&
      sameAnswer(previous.state, next.state)
        ? previous
        : next,
    );
  }, []);
  const workspaceRef = useRef(currentWorkspaceId);
  const inFlight = useRef<InFlightCheck | null>(null);
  const refreshRef = useRef<(reason: RefreshReason) => Promise<void>>(
    async () => undefined,
  );

  // A workspace or generation change voids the previous answer in the same
  // render, before anything commits with it.
  const [scope, setScope] = useState({
    workspaceId: currentWorkspaceId,
    generation,
  });
  if (
    scope.workspaceId !== currentWorkspaceId ||
    scope.generation !== generation
  ) {
    setScope({ workspaceId: currentWorkspaceId, generation });
    setState(checkingCapabilities);
    setRenderedEligibility(NO_ELIGIBILITY);
    setReceipt(null);
  }

  const refresh = useCallback(
    async (reason: RefreshReason) => {
      const workspaceId = workspaceRef.current;
      if (!workspaceId) {
        lastResolved.current = checkingCapabilities;
        setEligibility(NO_ELIGIBILITY);
        setState(checkingCapabilities);
        return;
      }

      // A tab's return fires visibilitychange and focus back to back. The
      // second joins the check the first began, which has already withdrawn
      // eligibility, rather than aborting it and asking again (w36/m1148).
      // A poll joins any check still running: one that gets no answer then ends
      // at the client's time limit as unavailable, where a new check each poll
      // kept the page checking without end. The last answer expires by itself.
      const running = inFlight.current;
      if (
        running?.current() &&
        (reason === "poll" || (reason === "focus" && running.reason !== "poll"))
      ) {
        return;
      }

      const previousEligibility = eligibility.current;
      const stillFresh =
        previousEligibility.generation === getAccessGeneration() &&
        previousEligibility.state.status === "ready" &&
        snapshotIsFresh(previousEligibility.state.snapshot);

      if (reason !== "poll" || !stillFresh) {
        setEligibility(NO_ELIGIBILITY);
        if (reason !== "poll") setState(checkingCapabilities);
      }

      inFlight.current?.controller.abort();
      const ac = new AbortController();
      const leaseGeneration = getAccessGeneration();
      const current = () =>
        !ac.signal.aborted &&
        leaseGeneration === getAccessGeneration() &&
        workspaceRef.current === workspaceId;
      const check: InFlightCheck = { controller: ac, reason, current };
      inFlight.current = check;

      const wantFresh =
        reason !== "poll" || lastResolved.current.status !== "ready";

      try {
        const result = await client.query({
          query: ViewerCapabilitiesDocument,
          variables: { ownerId: workspaceId, fresh: wantFresh },
          fetchPolicy: "no-cache",
          errorPolicy: "none",
          context: {
            fetchOptions: { signal: ac.signal },
            // A generation refresh can repeat the same query while its old
            // lease is still aborting. It needs its own transport request.
            queryDeduplication: false,
          },
        });
        if (!current()) return;
        const payload = result.data?.viewerCapabilities;
        if (!payload) throw new Error("capability check unavailable");

        const next: CapabilityState = {
          status: "ready",
          snapshot: toSnapshot(
            workspaceId,
            payload.grants ?? [],
            payload.role ?? null,
          ),
        };

        const previous = lastResolved.current;
        if (downgradeDetected(previous, next)) {
          bumpAccessGeneration();
          if (
            ac.signal.aborted ||
            workspaceRef.current !== workspaceId ||
            getAccessGeneration() !== leaseGeneration + 1
          ) {
            // Generation bumped; the workspace effect will re-fetch.
            return;
          }
        }

        const navigationGrants =
          previous.status === "ready" &&
          previous.snapshot.workspaceId === workspaceId
            ? { ...previous.snapshot.grants }
            : {};
        for (const action of CAPABILITY_ACTIONS) {
          const outcome = next.snapshot.grants[action];
          if (outcome === "allowed" || outcome === "denied") {
            navigationGrants[action] = outcome;
          }
        }
        lastResolved.current = {
          status: "ready",
          snapshot: {
            ...next.snapshot,
            grants: navigationGrants,
          },
        };
        lastResolvedGeneration.current = getAccessGeneration();
        setEligibility({
          state: next,
          generation: getAccessGeneration(),
        });
        setState((previous) => (sameAnswer(previous, next) ? previous : next));
        setReceipt(next.snapshot.receivedAt);
      } catch {
        if (ac.signal.aborted || !current()) return;
        setEligibility({
          state: unavailableCapabilities,
          generation: -1,
        });
        setState(unavailableCapabilities);
      } finally {
        if (inFlight.current === check) inFlight.current = null;
      }
    },
    [client, setEligibility],
  );
  // A layout effect, so every passive effect (below, and children's) already
  // sees this commit's workspace and refresh.
  useLayoutEffect(() => {
    workspaceRef.current = currentWorkspaceId;
    refreshRef.current = refresh;
  }, [currentWorkspaceId, refresh]);

  useEffect(() => {
    lastResolved.current = checkingCapabilities;
    void refreshRef.current("workspace");
    return () => inFlight.current?.controller.abort();
  }, [currentWorkspaceId, generation]);

  useEffect(() => {
    if (!currentWorkspaceId) return;
    const id = window.setInterval(() => {
      if (skipPollWhenHidden()) return;
      void refreshRef.current("poll");
    }, RESOURCE_POLL_INTERVAL_MS);
    return () => window.clearInterval(id);
  }, [currentWorkspaceId]);

  useEffect(() => {
    if (!currentWorkspaceId) return;
    const onFocus = () => {
      if (document.visibilityState === "visible") {
        void refreshRef.current("focus");
      }
    };
    const onOnline = () => void refreshRef.current("reconnect");
    window.addEventListener("focus", onFocus);
    document.addEventListener("visibilitychange", onFocus);
    window.addEventListener("online", onOnline);
    return () => {
      window.removeEventListener("focus", onFocus);
      document.removeEventListener("visibilitychange", onFocus);
      window.removeEventListener("online", onOnline);
    };
  }, [currentWorkspaceId]);

  // Each receipt rearms the expiry, so an answer every poll confirms stays
  // fresh, and one that is not confirmed within 30s expires.
  useEffect(() => {
    if (receipt === null) return;
    const timeout = window.setTimeout(
      () => setReceipt((current) => (current === receipt ? null : current)),
      Math.max(0, receipt + CAPABILITY_FRESHNESS_MS - Date.now()),
    );
    return () => window.clearTimeout(timeout);
  }, [receipt]);

  const workspaceId = currentWorkspaceId;
  const fresh = receipt !== null;
  // Presentation follows `state` (including unavailable). Action eligibility is
  // gated separately via eligibility so a failed refresh expires allows()
  // without pretending the role changed.
  const resolved: CapabilityState = !workspaceId
    ? checkingCapabilities
    : state.status === "ready" &&
        (state.snapshot.workspaceId !== workspaceId || !fresh)
      ? checkingCapabilities
      : state;

  const presented =
    renderedEligibility.generation === generation
      ? renderedEligibility.state
      : checkingCapabilities;
  const flags = useMemo(
    () => booleansFrom(fresh ? presented : checkingCapabilities, workspaceId),
    [fresh, presented, workspaceId],
  );
  const loaded =
    resolved.status === "ready" &&
    workspaceId !== null &&
    resolved.snapshot.workspaceId === workspaceId &&
    renderedEligibility.generation === generation;
  const stale =
    state.status === "ready" &&
    workspaceId !== null &&
    state.snapshot.workspaceId === workspaceId &&
    !fresh;
  const unavailable = resolved.status === "unavailable";
  const loading = resolved.status === "checking" || !workspaceId;
  const checkedAt = loaded ? receipt : null;

  const value = useMemo<Capabilities>(() => {
    return {
      role: resolved.status === "ready" ? resolved.snapshot.role : null,
      ...flags,
      loading,
      loaded,
      stale,
      unavailable,
      generation,
      allows: (action) =>
        eligibility.current.generation === getAccessGeneration() &&
        allowsAction(eligibility.current.state, workspaceId, action),
      // A confirmed denial holds through the re-check a focus, a reconnect
      // or an expired answer starts (w9/m621): while it is checking, the last
      // decided outcome for this workspace and access generation answers, so
      // a page gated on it never mounts its content for one round trip and
      // fires reads bex-api only refuses (each refusal audited). Presentation
      // only: allows() stays fail-closed on the fresh answer.
      denied: (action) =>
        confirmedDenied(resolved, workspaceId, action) ||
        (resolved.status === "checking" &&
          lastResolvedGeneration.current === generation &&
          confirmedDenied(lastResolved.current, workspaceId, action)),
      reasonKey: (action) => {
        if (stale) return "capabilities.grantStale";
        return grantReasonKey(
          resolved,
          workspaceId,
          action,
          judgedAt(resolved),
        );
      },
      refresh: () => refreshRef.current("manual"),
    };
  }, [
    resolved,
    flags,
    loading,
    loaded,
    stale,
    unavailable,
    generation,
    workspaceId,
  ]);

  return (
    <CapabilitiesContext.Provider value={value}>
      <CapabilityReceiptContext.Provider value={checkedAt}>
        {children}
      </CapabilityReceiptContext.Provider>
    </CapabilitiesContext.Provider>
  );
}

const FALLBACK: Capabilities = {
  role: null,
  canView: false,
  canViewLogs: false,
  canOperate: false,
  canCreate: false,
  canViewSensitive: false,
  canManageKeys: false,
  canManage: false,
  canManageBilling: false,
  canViewBilling: false,
  canViewActivity: false,
  loading: true,
  loaded: false,
  stale: false,
  unavailable: false,
  generation: 0,
  allows: () => false,
  denied: () => false,
  reasonKey: () => undefined,
  refresh: async () => undefined,
};

/* eslint-disable-next-line react-refresh/only-export-components */
export function useCapabilitiesContext(): Capabilities {
  return useContext(CapabilitiesContext) ?? FALLBACK;
}

/* eslint-disable-next-line react-refresh/only-export-components */
export function useCapabilityReceiptContext(): number | null {
  return useContext(CapabilityReceiptContext);
}
