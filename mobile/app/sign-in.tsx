import { useState } from "react";
import { Redirect } from "expo-router";
import { AuthStateScreen, OpeningScreen } from "@/features/auth/auth-screen";
import { useAuth } from "@/features/auth/auth-provider";
import { SessionClosedScreen } from "@/features/auth/session-cover";
import { authFailureCode } from "@/features/auth/errors";

export default function SignInScreen() {
  const { state, signIn } = useAuth();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  if (state.status === "signedIn") return <Redirect href="/(app)" />;
  if (state.status === "loading") {
    return <OpeningScreen />;
  }
  if (state.status === "expired") return <SessionClosedScreen />;
  return (
    <AuthStateScreen
      titleKey="auth.signInTitle"
      bodyKey={failed ? "auth.signInError" : "auth.signInBody"}
      noticeKey={state.unrevoked ? "auth.signOutUnconfirmed" : undefined}
      actionKey="auth.signInAction"
      busy={busy}
      onAction={() => {
        setBusy(true);
        setFailed(false);
        signIn()
          .catch((error) => setFailed(authFailureCode(error) !== "cancelled"))
          .finally(() => setBusy(false));
      }}
    />
  );
}
