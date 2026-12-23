import type { ReactNode } from "react";
import {
  CatchBoundary,
  type ErrorComponentProps,
} from "@tanstack/react-router";
import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import { useTranslations } from "@/common/hooks/use-translations";
import { isStaleChunkError } from "@/common/lib/preload-error-reload";
import {
  useDeferredMount,
  type UseDeferredMountOptions,
} from "@/common/hooks/use-deferred-mount";

/** Any other error is the route's to show. */
function DeferredLoadError({ error }: ErrorComponentProps) {
  const { t } = useTranslations();
  if (!isStaleChunkError(error)) throw error;
  return <RefreshErrorNotice message={t("common.loadErrorRetry")} />;
}

/**
 * Wraps children so they only mount once near the viewport (or via hash). A
 * lazy child whose chunk is gone says so in its own place: scrolling to it must
 * not take away the page and what was typed on it (w39/m4).
 */
export function DeferredMount({
  children,
  rootMargin,
  eager,
  hashId,
  className,
  minHeight,
}: UseDeferredMountOptions & {
  children: ReactNode;
  className?: string;
  /** Reserves layout space before mount so scroll position stays stable. */
  minHeight?: number | string;
}) {
  const { ref, mounted } = useDeferredMount({ rootMargin, eager, hashId });
  return (
    <div
      ref={ref}
      className={className}
      style={!mounted && minHeight != null ? { minHeight } : undefined}
    >
      {mounted ? (
        <CatchBoundary
          getResetKey={() => "deferred"}
          errorComponent={DeferredLoadError}
        >
          {children}
        </CatchBoundary>
      ) : null}
    </div>
  );
}
