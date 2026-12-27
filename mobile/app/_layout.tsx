import { Stack } from "expo-router";
import { installCrashReports } from "@/common/client-errors";
import { Providers } from "@/common/providers/providers";
import { AppError, ScreenError } from "@/components/error-screen";

installCrashReports();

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
