import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type MutableRefObject,
} from "react";
import { AppState, type AppStateStatus } from "react-native";
import { useIsFocused } from "expo-router";
import { useNetworkState } from "@/common/apollo/network-state";
import {
  RecoveryCoordinator,
  recoveryAvailable,
  type RecoveryCoordinatorOptions,
  type RecoveryEnvironment,
  type RecoveryReason,
  type RecoveryResult,
  type RecoverySnapshot,
} from "./recovery-coordinator";

export function useAppStateStatus(): AppStateStatus {
  const [status, setStatus] = useState<AppStateStatus>(AppState.currentState);
  useEffect(() => {
    const subscription = AppState.addEventListener("change", setStatus);
    return () => subscription.remove();
  }, []);
  return status;
}

/**
 * Holds every poll, stream and recovery below it, as if the app were in the
 * background. Releasing the hold recovers them like a return to the app.
 */
export const RecoveryHoldContext = createContext(false);

export function useRecoveryEnvironment(): RecoveryEnvironment {
  const connectivity = useNetworkState();
  const current = useAppStateStatus();
  const appState = useContext(RecoveryHoldContext) ? "inactive" : current;
  return useMemo(() => ({ connectivity, appState }), [connectivity, appState]);
}

/** The app's environment, and whether this screen is the one in view. */
function useScreenEnvironment(): RecoveryEnvironment {
  const environment = useRecoveryEnvironment();
  const focused = useIsFocused();
  return useMemo(() => ({ ...environment, focused }), [environment, focused]);
}

const POLL_MS = 30_000;

/**
 * The `pollInterval` of every screen's query: `everyMs` while the app is online
 * and in front with this screen in view, else 0. The drawer, dialogs and
 * pickers are not routes, so polls go on under them. Pair it with
 * useScreenRecovery, which catches up on return.
 */
export function useForegroundPollInterval(everyMs = POLL_MS): number {
  return recoveryAvailable(useScreenEnvironment()) ? everyMs : 0;
}

export type UseRecoveryOptions = Omit<
  RecoveryCoordinatorOptions,
  "initialEnvironment" | "due"
>;

export interface UseRecoveryResult extends RecoverySnapshot {
  recover: (reason: RecoveryReason) => Promise<RecoveryResult>;
  /** Convenience for pull/polling consumers. */
  poll: () => Promise<RecoveryResult>;
  /** Convenience for EventSource/WebSocket reconnect consumers. */
  reconnectStream: () => Promise<RecoveryResult>;
  manualRetry: () => Promise<RecoveryResult>;
  cancel: () => void;
  /** A pull to refresh is running, not a recovery that started by itself. */
  pulling: boolean;
}

function latest<T>(ref: MutableRefObject<T>, value: T): MutableRefObject<T> {
  ref.current = value;
  return ref;
}

/** Recovery for work the whole app needs, whichever screen is in view. */
export function useRecovery(options: UseRecoveryOptions): UseRecoveryResult {
  return useCoordinator(options, useRecoveryEnvironment());
}

/**
 * For a state that the app cannot go on in: while `failed`, `again` runs after
 * waits that grow, and at once when the app is in front or online again. It
 * rejects as long as it fails, and may be called when nothing has failed.
 */
export function useAskAgain(failed: boolean, again: () => Promise<void>): void {
  const { poll, cancel } = useRecovery({
    maxAttempts: Infinity,
    attempt: async ({ reason, attempt }) => {
      // A "poll" begins as the last try has just failed, so it waits first.
      if (reason === "poll" && attempt === 1) throw new Error("not yet");
      await again();
    },
  });
  useEffect(() => {
    if (!failed) return;
    void poll();
    return cancel;
  }, [failed, poll, cancel]);
}

/**
 * Recovery for what one screen shows. Covered, it asks for nothing. In view
 * again, it refreshes once if `query` was last answered more than `everyMs`
 * ago, or if the app returned meanwhile. Pass the interval `query` polls at;
 * 0 (a finished session) never refreshes on return.
 */
export function useScreenRecovery({
  query,
  everyMs = POLL_MS,
  ...options
}: UseRecoveryOptions & {
  query: { loading: boolean };
  everyMs?: number;
}): UseRecoveryResult {
  const answeredAt = useRef(0);
  const { loading } = query;
  useEffect(() => {
    if (!loading) answeredAt.current = Date.now();
  }, [loading]);
  return useCoordinator(
    {
      ...options,
      due: (owed) =>
        everyMs > 0 &&
        !loading &&
        (owed || Date.now() - answeredAt.current >= everyMs),
    },
    useScreenEnvironment(),
  );
}

/** React binding around RecoveryCoordinator; transport behavior stays testable. */
function useCoordinator(
  options: Omit<RecoveryCoordinatorOptions, "initialEnvironment">,
  environment: RecoveryEnvironment,
): UseRecoveryResult {
  const optionsRef = latest(useRef(options), options);
  const coordinatorRef = useRef<RecoveryCoordinator | null>(null);
  if (coordinatorRef.current == null) {
    coordinatorRef.current = new RecoveryCoordinator({
      ...options,
      initialEnvironment: environment,
      attempt: (context) => optionsRef.current.attempt(context),
      refreshAuth: options.refreshAuth
        ? (signal) =>
            optionsRef.current.refreshAuth?.(signal) ?? Promise.resolve()
        : undefined,
      isAuthError: (error) => optionsRef.current.isAuthError?.(error) ?? false,
      isRetryable: (error) => optionsRef.current.isRetryable?.(error) ?? true,
      due: (owed) => optionsRef.current.due?.(owed) ?? false,
    });
  }
  const coordinator = coordinatorRef.current;
  const [snapshot, setSnapshot] = useState(coordinator.getSnapshot());

  useEffect(() => coordinator.subscribe(setSnapshot), [coordinator]);
  useEffect(
    () => coordinator.setEnvironment(environment),
    [coordinator, environment],
  );
  useEffect(() => () => coordinator.dispose(), [coordinator]);

  const recover = useCallback(
    (reason: RecoveryReason) => coordinator.request(reason),
    [coordinator],
  );
  const poll = useCallback(() => coordinator.request("poll"), [coordinator]);
  const reconnectStream = useCallback(
    () => coordinator.request("stream"),
    [coordinator],
  );
  const manualRetry = useCallback(
    () => coordinator.manualRetry(),
    [coordinator],
  );
  const cancel = useCallback(() => coordinator.cancel(), [coordinator]);

  return {
    ...snapshot,
    recover,
    poll,
    reconnectStream,
    manualRetry,
    cancel,
    pulling: snapshot.phase === "running" && snapshot.reason === "manual",
  };
}
