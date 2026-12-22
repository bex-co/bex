import { Redirect } from "expo-router";
import { OpeningScreen } from "@/features/auth/auth-screen";
import { useAuth } from "@/features/auth/auth-provider";

export default function Index() {
  const { state } = useAuth();
  if (state.status === "loading") {
    return <OpeningScreen />;
  }
  return (
    <Redirect href={state.status === "signedIn" ? "/(app)" : "/sign-in"} />
  );
}
