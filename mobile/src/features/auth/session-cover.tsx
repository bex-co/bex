import { useContext, useEffect, useState, type ReactNode } from "react";
import { BackHandler, Keyboard } from "react-native";
import { useNetworkState } from "@/common/apollo/network-state";
import { RecoveryHoldContext } from "@/common/hooks/use-recovery";
import { Covered } from "@/components/covered";
import { useAuth } from "@/features/auth/auth-provider";
import { AuthStateScreen } from "@/features/auth/auth-screen";

/** A session whose pages are open waits for a refresh. */
export function useSessionClosed(): boolean {
  const { state } = useAuth();
  return state.status === "expired" && state.open !== null;
}

/**
 * Keeps what is below it, with everything typed and scrolled, while the session
 * is closed, and covers it: nothing of it is on the screen or read out, and it
 * runs no poll or stream (ADR012 §8b). It lies around the whole app, and in each
 * modal too, because a modal has a window of its own over the app's.
 */
export function SessionCover({ children }: { children: ReactNode }) {
  const closed = useSessionClosed();
  const held = useContext(RecoveryHoldContext);
  useEffect(() => {
    if (!closed) return;
    // It would type into the covered field, and suggest words from it.
    Keyboard.dismiss();
    // Back leaves the app: it must not close a page that nobody sees.
    const back = BackHandler.addEventListener("hardwareBackPress", () => {
      BackHandler.exitApp();
      return true;
    });
    return () => back.remove();
  }, [closed]);
  return (
    <RecoveryHoldContext.Provider value={held || closed}>
      <Covered by={closed && <SessionClosedScreen />}>{children}</Covered>
    </RecoveryHoldContext.Provider>
  );
}

/** Why the session is closed. The app also asks again by itself. */
export function SessionClosedScreen() {
  const { retryRestore } = useAuth();
  const offline = useNetworkState() === "offline";
  const [busy, setBusy] = useState(false);
  return (
    <AuthStateScreen
      titleKey={offline ? "auth.expiredTitle" : "auth.unansweredTitle"}
      bodyKey={offline ? "auth.expiredBody" : "auth.unansweredBody"}
      actionKey="auth.retry"
      busy={busy}
      onAction={() => {
        setBusy(true);
        retryRestore()
          .catch(() => undefined)
          .finally(() => setBusy(false));
      }}
    />
  );
}
