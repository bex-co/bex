import { Redirect } from "expo-router";
import { OpeningScreen } from "@/features/auth/auth-screen";
import { useAuth } from "@/features/auth/auth-provider";
import { SignInRedirect } from "@/features/auth/sign-in-redirect";

export default function Index() {
  const { state } = useAuth();
  if (state.status === "loading") {
    return <OpeningScreen />;
  }
  if (state.status !== "signedIn") return <SignInRedirect />;
  return <Redirect href="/(app)" />;
}
