import { useEffect } from "react";
import type { ErrorBoundaryProps } from "expo-router";
import { useContextKey } from "expo-router/build/Route";
import { reportCrash, routeTemplate } from "@/common/client-errors";
import { LanguageProvider } from "@/common/providers/language-provider";
import { ThemeProvider } from "@/common/providers/theme-provider";
import { FontScaleProvider } from "@/components/text";
import { AuthStateScreen } from "@/features/auth/auth-screen";
import { backToStatus } from "@/features/navigation/open-page";

function CrashMessage({
  retry,
  onBack,
}: Pick<ErrorBoundaryProps, "retry"> & { onBack?: () => void }) {
  return (
    <AuthStateScreen
      titleKey="common.crashTitle"
      bodyKey="common.crashBody"
      actionKey="auth.retry"
      onAction={() => void retry()}
      secondaryActionKey="common.backToStatus"
      onSecondaryAction={onBack}
    />
  );
}

/** Stands in for a page that failed to draw. The tabs around it stay. */
export function ScreenError({ error, retry }: ErrorBoundaryProps) {
  // Its own, which is not the one in front when a page behind that one fails.
  const route = routeTemplate(useContextKey());
  useEffect(() => void reportCrash("route", error, route), [error, route]);
  return (
    <CrashMessage
      retry={retry}
      onBack={route === "/" ? undefined : backToStatus}
    />
  );
}

/** Stands in for the whole app when a layout or a provider fails. */
export function AppError({ error, retry }: ErrorBoundaryProps) {
  useEffect(() => void reportCrash("route", error), [error]);
  return (
    // The app's own providers are gone with it.
    <FontScaleProvider>
      <LanguageProvider>
        <ThemeProvider>
          <CrashMessage retry={retry} />
        </ThemeProvider>
      </LanguageProvider>
    </FontScaleProvider>
  );
}
