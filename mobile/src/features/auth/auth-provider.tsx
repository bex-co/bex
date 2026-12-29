import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import * as WebBrowser from "expo-web-browser";
import { randomUUID } from "expo-crypto";
import { ExpoOAuthTransport } from "./expo-oauth-transport";
import { SecureAuthStorage, secureAccountChoice } from "./secure-storage";
import { SessionManager } from "./session-manager";
import { mobileConfig } from "./config";
import type { AuthState } from "./types";
import { resetIdentityBoundary } from "@/common/apollo/data-boundary";
import { useNetworkState } from "@/common/apollo/network-state";
import { useAppStateStatus, useRecovery } from "@/common/hooks/use-recovery";
import {
  sessionAlerts,
  sessionCleanup,
} from "@/features/notifications/session-cleanup";

WebBrowser.maybeCompleteAuthSession();

export const authManager = new SessionManager(
  new SecureAuthStorage(),
  new ExpoOAuthTransport(),
  mobileConfig,
  Date.now,
  randomUUID,
  resetIdentityBoundary,
  sessionCleanup,
  secureAccountChoice,
);

type AuthContextValue = {
  state: AuthState;
  signIn: () => Promise<void>;
  completeSignIn: (redirectUrl: string) => Promise<void>;
  signOut: () => Promise<void>;
  retryRestore: () => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AuthState>(authManager.getState());
  useEffect(() => {
    const unsubscribe = authManager.subscribe(setState);
    // Android can build the activity again in a process that keeps running.
    // What that process already knows needs no restore, which would abort the
    // reads that this mount has just begun.
    const { status } = authManager.getState();
    if (status === "loading" || status === "expired")
      authManager.restore().catch(() => undefined);
    return unsubscribe;
  }, []);
  const network = useNetworkState();
  useEffect(() => {
    if (network === "online") void authManager.retryPendingRevocations();
  }, [network]);
  // A refresh without an answer left the session closed. In front and online the
  // app asks again: at once when it returns to either, else after growing waits.
  const { poll: reopen, cancel: stopReopening } = useRecovery({
    maxAttempts: Infinity,
    attempt: async ({ reason, attempt }) => {
      const closed = () => authManager.getState().status === "expired";
      if (!closed()) return;
      // A "poll" begins as the refresh has just failed, so it waits first.
      if (reason !== "poll" || attempt > 1) await authManager.restore();
      if (closed()) throw new Error("the session is still closed");
    },
  });
  const closed = state.status === "expired";
  useEffect(() => {
    if (!closed) return;
    void reopen();
    return stopReopening;
  }, [closed, reopen, stopReopening]);
  const appState = useAppStateStatus();
  // Offline too: an iPhone needs no network to stop its alerts, and Android
  // calls a network offline that it could not check.
  useEffect(() => {
    void sessionAlerts.retry();
  }, [network, appState]);
  const signIn = useCallback(() => authManager.signIn(), []);
  const completeSignIn = useCallback(
    (redirectUrl: string) => authManager.completeSignIn(redirectUrl),
    [],
  );
  const signOut = useCallback(() => authManager.signOut(), []);
  const retryRestore = useCallback(() => authManager.restore(), []);
  const value = useMemo(
    () => ({ state, signIn, completeSignIn, signOut, retryRestore }),
    [completeSignIn, retryRestore, signIn, signOut, state],
  );
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) throw new Error("useAuth must be used inside AuthProvider");
  return value;
}
