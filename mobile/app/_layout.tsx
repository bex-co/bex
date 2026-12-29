import { Stack } from "expo-router";
import { LogBox } from "react-native";
import { installCrashReports } from "@/common/client-errors";
import { Providers } from "@/common/providers/providers";
import { AppError, ScreenError } from "@/components/error-screen";

installCrashReports();

// For a test run (metro.config.js): a development build's notices of console
// warnings and errors lie over the page and take the taps meant for it. Metro's
// log still has the messages.
if (__DEV__ && process.env.EXPO_PUBLIC_BEX_NO_DEVTOOLS === "1")
  LogBox.ignoreAllLogs();

// Without these, an error while drawing closes a release build.
export const unstable_settings = { screenErrorBoundary: ScreenError };
export const ErrorBoundary = AppError;

export default function RootLayout() {
  return (
    <Providers>
      <Stack screenOptions={{ headerShown: false }} />
    </Providers>
  );
}
