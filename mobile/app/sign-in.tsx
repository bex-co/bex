import { useState } from "react";
import { Redirect } from "expo-router";
import { AuthStateScreen, OpeningScreen } from "@/features/auth/auth-screen";
import { useAuth } from "@/features/auth/auth-provider";
import { SessionClosedScreen } from "@/features/auth/session-cover";
import { signInFailureKey } from "@/features/auth/errors";

export default function SignInScreen() {
  const { state, signIn } = useAuth();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  if (state.status === "signedIn") return <Redirect href="/(app)" />;
  if (state.status === "loading") {
    return <OpeningScreen />;
  }
  if (state.status === "expired") return <SessionClosedScreen />;
  return (
    <AuthStateScreen
      titleKey="auth.signInTitle"
      bodyKey={
        failure ?? (state.unsaved ? "auth.signInUnsaved" : "auth.signInBody")
      }
      noticeKey={state.unrevoked ? "auth.signOutUnconfirmed" : undefined}
      actionKey="auth.signInAction"
      busy={busy}
      onAction={() => {
        setBusy(true);
        setFailure(null);
        signIn()
          .catch((error) => setFailure(signInFailureKey(error)))
          .finally(() => setBusy(false));
      }}
    />
  );
}
