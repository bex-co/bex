import { useLayoutEffect, useState, type ReactNode } from "react";
import { router } from "expo-router";
import { isNotFoundError } from "@/common/apollo/error-code";
import { AuthStateScreen } from "@/features/auth/auth-screen";

export type OnMissing = (id: string) => void;

/**
 * Replaces a resource's page with one "not found" screen once the page
 * reports, through `useReportMissing`, that the server says it does not exist.
 */
export function MissingResourceBoundary({
  id,
  titleKey,
  bodyKey,
  children,
}: {
  id: string;
  titleKey: string;
  bodyKey: string;
  children: (onMissing: OnMissing) => ReactNode;
}) {
  const [missingId, setMissingId] = useState<string | null>(null);
  // Unmounting the page ends its polls, so the answer stays on screen.
  if (missingId === id) {
    return (
      <AuthStateScreen
        titleKey={titleKey}
        bodyKey={bodyKey}
        actionKey="common.backToStatus"
        onAction={() => router.replace("/")}
      />
    );
  }
  return children(setMissingId);
}

export function useReportMissing(
  id: string,
  error: unknown,
  onMissing: OnMissing,
) {
  const missing = isNotFoundError(error);
  useLayoutEffect(() => {
    if (missing) onMissing(id);
  }, [missing, onMissing, id]);
}
