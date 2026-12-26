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
import { AccessibilityInfo, AppState } from "react-native";
import { installAccessCheck } from "@/common/apollo/access-link";
import { isForbiddenError } from "@/common/apollo/error-code";
import { recoveryAvailable } from "@/common/hooks/recovery-coordinator";
import { useApolloClient } from "@apollo/client/react";
import { MobileViewerCapabilitiesDocument } from "@/generated-graphql";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  dataBoundary,
  resetWorkspaceBoundary,
} from "@/common/apollo/data-boundary";
import {
  useRecovery,
  useRecoveryEnvironment,
} from "@/common/hooks/use-recovery";
import { backToStatus } from "@/features/navigation/open-page";
import { useWorkspace } from "@/features/workspaces/workspace-provider";
import {
  allowsAction,
  CAPABILITY_ACTIONS,
  CAPABILITY_FRESHNESS_MS,
  checkingCapabilities,
  confirmedDenied,
  downgradeDetected,
  sameGrants,
  snapshotIsFresh,
  toSnapshot,
  unavailableCapabilities,
  type CapabilityAction,
  type CapabilityState,
} from "./capability-policy";

type CapabilitiesContextValue = {
  /** Kept while checks answer the same, so its `receivedAt` can be old. */
  state: CapabilityState;
  /** Protected work requires a fresh affirmative grant. */
  allows: (action: CapabilityAction) => boolean;
  /** Shell visibility only. Never authorizes reads or operations. */
  shows: (action: CapabilityAction) => boolean;
  /**
   * The last confirmed answer, in this workspace and access generation, was a
   * grant. An open screen may stay mounted on it (see useHeldAccess); it never
   * authorizes a read or an operation.
   */
  retains: (action: CapabilityAction) => boolean;
  /** Access is about to be confirmed again: no answer is missing yet. */
  rechecking: boolean;
  /** A check is running and this workspace has never been answered. */
  opening: boolean;
  generation: number;
  offline: boolean;
  retry: () => Promise<unknown>;
  denied: (action: CapabilityAction) => boolean;
};

const CapabilitiesContext = createContext<CapabilitiesContextValue>({
  state: checkingCapabilities,
  allows: () => false,
  shows: () => false,
  retains: () => false,
  rechecking: false,
  opening: false,
  generation: 0,
  offline: false,
  retry: async () => undefined,
  denied: () => false,
});

const nothingResolved: { state: CapabilityState; generation: number } = {
  state: checkingCapabilities,
  generation: -1,
};

export function useCapabilities(): CapabilitiesContextValue {
  return useContext(CapabilitiesContext);
}

export function CapabilitiesProvider({ children }: { children: ReactNode }) {
  const { selected, refreshMembership, takeAccess } = useWorkspace();
  const workspaceId = selected?.id ?? null;
  const { t } = useTranslations();
  const client = useApolloClient();
  const environment = useRecoveryEnvironment();
  const available = recoveryAvailable(environment);
  const generation = useSyncExternalStore(
    dataBoundary.subscribe,
    dataBoundary.getGeneration,
    dataBoundary.getGeneration,
  );
  const [state, setState] = useState<CapabilityState>(checkingCapabilities);
  // When the latest answer arrived; null once it has expired. Apart from the
  // state: an answer that changes nothing renders this provider alone.
  const [receipt, setReceipt] = useState<number | null>(null);
  const lastResolved = useRef(nothingResolved);
  // Access asked for before this does not count: the app was left since, or
  // the server refused the caller.
  const askedSince = useRef(0);
  // Dispatch can occur between a recovery event and React's next commit.
  const eligibility = useRef({ state: checkingCapabilities, generation: -1 });
  const currentWorkspace = useRef(workspaceId);
  currentWorkspace.current = workspaceId;

  const recovery = useRecovery({
    maxAttempts: 1,
    attempt: async ({ signal, reason }) => {
      if (!workspaceId) {
        if (reason !== "poll") await refreshMembership();
        return;
      }
      const previousEligibility = eligibility.current;
      const fresh =
        previousEligibility.generation === dataBoundary.getGeneration() &&
        previousEligibility.state.status === "ready" &&
        snapshotIsFresh(previousEligibility.state.snapshot);
      if (reason !== "poll" || !fresh) {
        eligibility.current = { state: checkingCapabilities, generation: -1 };
        // A check that repeats by itself can take its whole time limit: until
        // it is answered, the last failure and its Try again stay on screen.
        setState((shown) =>
          reason === "poll" && shown.status === "unavailable"
            ? shown
            : checkingCapabilities,
        );
      }
      const lease = dataBoundary.begin();
      const current = () =>
        !signal.aborted &&
        lease.isCurrent() &&
        currentWorkspace.current === workspaceId;
      const close = () => {
        eligibility.current = {
          state: unavailableCapabilities,
          generation: -1,
        };
        setState(unavailableCapabilities);
      };
      /** Null: the workspace is gone, or no longer the one to answer for. */
      const ask = async (membershipFirst: boolean) => {
        if (membershipFirst) {
          const verified = await refreshMembership();
          if (!current() || verified?.id !== workspaceId) return null;
        }
        const firstHand =
          membershipFirst || lastResolved.current.state.status !== "ready";
        // The membership check usually asked already. A running poll asks here.
        const asked = firstHand ? takeAccess(workspaceId) : null;
        if (asked && asked.askedAt >= askedSince.current) return asked;
        const { data } = await client.query({
          query: MobileViewerCapabilitiesDocument,
          variables: { ownerId: workspaceId, fresh: firstHand },
          // A successful response renews receipt time even for identical
          // grants. Apollo's structural sharing must not stand in for
          // response freshness.
          fetchPolicy: "no-cache",
          context: { fetchOptions: { signal } },
        });
        if (!current()) return null;
        return {
          capabilities: data?.viewerCapabilities,
          receivedAt: Date.now(),
        };
      };
      try {
        const answer = await ask(reason !== "poll").catch((error) => {
          if (reason !== "poll" || !current() || !isForbiddenError(error))
            throw error;
          // Refused, not unanswered: the caller may be out of the workspace.
          // WorkspaceProvider finds out, and then clears all that is held.
          close();
          askedSince.current = Date.now();
          return ask(true);
        });
        if (!answer) return;
        const { capabilities, receivedAt } = answer;
        if (!capabilities) throw new Error("capability check unavailable");
        const next: CapabilityState = {
          status: "ready",
          snapshot: toSnapshot(workspaceId, capabilities.grants, receivedAt),
        };
        const previous = lastResolved.current.state;
        const changed =
          previous.status === "ready" &&
          previous.snapshot.workspaceId === workspaceId &&
          CAPABILITY_ACTIONS.some((action) => {
            const before = previous.snapshot.grants[action];
            const after = next.snapshot.grants[action];
            return (
              (before === "allowed" || before === "denied") &&
              (after === "allowed" || after === "denied") &&
              before !== after
            );
          });
        if (changed) {
          if (downgradeDetected(previous, next)) {
            AccessibilityInfo.announceForAccessibility(t("access.changed"));
          }
          const reset = resetWorkspaceBoundary(workspaceId);
          const resetGeneration = dataBoundary.getGeneration();
          await reset;
          if (
            signal.aborted ||
            currentWorkspace.current !== workspaceId ||
            dataBoundary.getGeneration() !== resetGeneration
          )
            return;
          backToStatus();
        }
        const navigationGrants =
          previous.status === "ready" &&
          previous.snapshot.workspaceId === workspaceId
            ? { ...previous.snapshot.grants }
            : {};
        for (const action of CAPABILITY_ACTIONS) {
          const outcome = next.snapshot.grants[action];
          if (outcome === "allowed" || outcome === "denied")
            navigationGrants[action] = outcome;
        }
        const resolvedSnapshot = { ...next.snapshot, grants: navigationGrants };
        lastResolved.current = {
          state:
            previous.status === "ready" &&
            sameGrants(previous.snapshot, resolvedSnapshot)
              ? previous
              : { status: "ready", snapshot: resolvedSnapshot },
          generation: dataBoundary.getGeneration(),
        };
        eligibility.current = {
          state: next,
          generation: dataBoundary.getGeneration(),
        };
        setReceipt(next.snapshot.receivedAt);
        setState((shown) =>
          shown.status === "ready" && sameGrants(shown.snapshot, next.snapshot)
            ? shown
            : next,
        );
      } catch (error) {
        if (current()) close();
        throw error;
      } finally {
        lease.finish();
      }
    },
  });

  useEffect(() => {
    lastResolved.current = nothingResolved;
    eligibility.current = { state: checkingCapabilities, generation: -1 };
    setState(checkingCapabilities);
    recovery.cancel();
    if (workspaceId) void recovery.poll();
    return recovery.cancel;
  }, [workspaceId, recovery.cancel, recovery.poll]);

  const { manualRetry } = recovery;
  const retry = useCallback(() => {
    // It may join a check already running, which shows nothing by itself.
    setState((shown) =>
      shown.status === "unavailable" ? checkingCapabilities : shown,
    );
    return manualRetry();
  }, [manualRetry]);

  const left =
    environment.appState !== "active" || environment.connectivity === "offline";
  useEffect(() => {
    if (left) askedSince.current = Date.now();
  }, [left]);

  useEffect(() => {
    if (!available) {
      eligibility.current = { state: checkingCapabilities, generation: -1 };
      setState(checkingCapabilities);
      return;
    }
    const interval = setInterval(
      () => void recovery.poll(),
      CAPABILITY_FRESHNESS_MS - 5_000,
    );
    return () => clearInterval(interval);
  }, [available, recovery.poll]);

  // The timer alone ends an answer. It may fire early, and the phone's clock
  // may be set back, so nothing is compared with that clock when it fires.
  useEffect(() => {
    if (receipt === null) return;
    const remaining = receipt + CAPABILITY_FRESHNESS_MS - Date.now();
    const timeout = setTimeout(
      () => setReceipt((latest) => (latest === receipt ? null : latest)),
      Math.min(CAPABILITY_FRESHNESS_MS, Math.max(0, remaining)),
    );
    return () => clearTimeout(timeout);
  }, [receipt]);

  const resolved = !available
    ? unavailableCapabilities
    : state.status === "ready" &&
        (state.snapshot.workspaceId !== workspaceId || receipt === null)
      ? checkingCapabilities
      : state;
  const { state: navigation, generation: navigationGeneration } =
    lastResolved.current;
  const rechecking =
    environment.connectivity !== "offline" &&
    (!available || resolved.status === "checking");
  const answered =
    navigation.status === "ready" &&
    navigation.snapshot.workspaceId === workspaceId
      ? navigation.snapshot.grants
      : null;
  const opening = rechecking && workspaceId !== null && answered === null;
  const value = useMemo<CapabilitiesContextValue>(() => {
    const shows = (action: CapabilityAction) =>
      answered?.[action] === "allowed";
    return {
      state: resolved,
      generation,
      rechecking,
      opening,
      offline: environment.connectivity !== "online",
      retry,
      shows,
      retains: (action) =>
        shows(action) && navigationGeneration === dataBoundary.getGeneration(),
      allows: (action) =>
        available &&
        // Expired by the timer, when the clock may not say so yet.
        resolved.status === "ready" &&
        AppState.currentState === "active" &&
        eligibility.current.generation === dataBoundary.getGeneration() &&
        allowsAction(eligibility.current.state, workspaceId, action),
      denied: (action) => confirmedDenied(resolved, workspaceId, action),
    };
  }, [
    resolved,
    answered,
    navigationGeneration,
    workspaceId,
    available,
    rechecking,
    opening,
    generation,
    environment.connectivity,
    retry,
  ]);

  useLayoutEffect(() => installAccessCheck(value.allows), [value]);

  return (
    <CapabilitiesContext.Provider value={value}>
      {children}
    </CapabilitiesContext.Provider>
  );
}
