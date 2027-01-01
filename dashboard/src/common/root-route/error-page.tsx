import { useEffect, useState } from "react";
import { Link, useRouter } from "@tanstack/react-router";
import { Home, ArrowLeft, AlertTriangle } from "lucide-react";
import { Button } from "@/common/components/ui/button.tsx";
import { useTranslations } from "@/common/hooks/use-translations";
import type { ErrorComponentProps } from "@tanstack/react-router";
import {
  DashboardDocumentTitle,
  translatedTitle,
} from "@/common/lib/document-head";
import { reportRouteError } from "@/common/lib/report-route-error";
import { setDocumentStatus } from "@/common/lib/document-status";
import {
  isStaleChunkError,
  reloadIsLeft,
  reloadWithinBound,
} from "@/common/lib/preload-error-reload";
import { TYPING } from "@/common/lib/shortcut-guards";
import { isUnavailableError } from "@/common/lib/unavailable-error";
import { invalidateSessionCache } from "@/common/server-fn/session";
import RoutePending from "@/common/root-route/route-pending";

/** How long after its wait a reload that has not come is given up: time for the
 * document to arrive. */
const ARRIVAL_MS = 10_000;

/** A route may throw anything, not only an Error. */
function messageOf(error: unknown): string | undefined {
  const message = (error as { message?: unknown } | null)?.message;
  return typeof message === "string" ? message : undefined;
}

/**
 * Global error page component
 * Displays a user-friendly error page when route validation or other errors occur
 */
export default function ErrorPage({ error, reset }: ErrorComponentProps) {
  const { t } = useTranslations();
  const router = useRouter();

  // w4/m88: SSR document failures must reach the pod stream (k9s/Loki). The
  // browser sends a bounded report instead, once per error.
  const unavailable = isUnavailableError(error);
  if (unavailable) setDocumentStatus(503);
  void reportRouteError(error, unavailable ? 503 : 500);

  // A chunk from an older deploy is gone, so retrying in this document
  // re-imports the same dead URL; only a fresh document recovers (w4/269). The
  // page is already lost here, so a few are fetched unasked, and it goes on
  // loading meanwhile. What is typed beside it, in the search dialog say, is not
  // lost: then the reload is left to Try again.
  const staleChunk = isStaleChunkError(error);
  const [gaveUp, setGaveUp] = useState(false);
  const reloading = staleChunk && !gaveUp && reloadIsLeft();
  useEffect(() => {
    if (!reloading) return;
    let shown = true;
    const wait = reloadWithinBound(
      () => shown && !document.activeElement?.matches(TYPING),
    );
    const deadline = setTimeout(() => setGaveUp(true), wait + ARRIVAL_MS);
    return () => {
      shown = false;
      clearTimeout(deadline);
    };
  }, [reloading]);

  const handleGoBack = () => {
    window.history.back();
  };

  // Re-run the route in place, at the same path, query and hash. The session is
  // asked for afresh too: it may be what could not be read.
  const retry = () => {
    invalidateSessionCache();
    void router.invalidate().then(reset);
  };

  if (reloading) return <RoutePending />;

  const titleKey = unavailable
    ? "common.unavailableTitle"
    : "common.errorTitle";
  const errorMessage = unavailable
    ? t("common.unavailableMessage")
    : messageOf(error) || t("common.errorDefaultMessage");

  return (
    <>
      <DashboardDocumentTitle title={translatedTitle(titleKey)} />
      <div
        data-testid="error-page"
        className="min-h-screen flex items-center justify-center bg-background px-4 sm:px-6 lg:px-8"
      >
        <div className="w-full max-w-2xl text-center space-y-8">
          {/* Icon Section */}
          <div className="flex justify-center">
            <div className="rounded-full bg-destructive/10 p-6">
              <AlertTriangle className="h-16 w-16 text-destructive" />
            </div>
          </div>

          {/* Content Section */}
          <div className="space-y-4">
            <h1 className="text-4xl font-bold tracking-tight text-foreground">
              {t(titleKey)}
            </h1>
            <p className="text-lg text-muted-foreground max-w-md mx-auto">
              {errorMessage}
            </p>
          </div>

          {/* Action Buttons */}
          <div className="flex flex-col sm:flex-row items-center justify-center gap-4 pt-4">
            <Button
              asChild
              variant={unavailable ? "outline" : "default"}
              size="lg"
              className="min-w-[140px]"
            >
              <Link to="/">
                <Home />
                {t("common.goHome")}
              </Link>
            </Button>
            <Button
              variant="outline"
              size="lg"
              onClick={handleGoBack}
              className="min-w-[140px]"
            >
              <ArrowLeft />
              {t("common.goBack")}
            </Button>
            <Button
              variant={unavailable ? "default" : "outline"}
              size="lg"
              onClick={() => (staleChunk ? window.location.reload() : retry())}
              className="min-w-[140px]"
            >
              {t("common.tryAgain")}
            </Button>
          </div>
        </div>
      </div>
    </>
  );
}
