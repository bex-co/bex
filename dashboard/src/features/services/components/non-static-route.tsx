import type { ReactNode } from "react";
import { Navigate } from "@tanstack/react-router";
import { useServer } from "@/features/services/hooks/use-server";
import { isStaticSite } from "@/features/services/lib/service-type";

/**
 * Guards a service tab a static_site doesn't have — Shell, Compute, Disk
 * (w5/m48/t001, Render parity): a static site serves from the object store via
 * the shared static-server (docs/ADR029-static-sites.md), so there is no pod to
 * exec into, scale, or size. The sidebar already hides these entries; this
 * guard covers direct URLs, redirecting a static site to its canonical Events
 * landing under /static (w5/m57) instead of rendering runtime UI for instances
 * that don't exist. A tab whose static-site page lives under /static instead
 * names it in `staticPage`: Logs, which Render serves a static site at
 * `/static/<id>/logs` on its application logs (w4/828), keeping the query.
 * Children render for every other type, and
 * while the type is still loading (a legit web service must not flash empty) —
 * except with `holdWhileLoading`, for query-heavy children (the Logs page opens
 * an SSE tail on mount, which counts against BEX_MAX_SSE_CONNS) that shouldn't
 * fire and immediately tear down when a static site's direct URL redirects.
 */
export function NonStaticRoute({
  serviceId,
  holdWhileLoading = false,
  loadingFallback = null,
  staticPage,
  children,
}: {
  serviceId: string;
  holdWhileLoading?: boolean;
  /** The static site's own page for this tab, under /static (w4/828). */
  staticPage?: "logs";
  /** Held in place of `children` during the type-resolve phase (w9/m63 t003) —
   *  a content-shaped skeleton so the tab never flashes a blank body. Defaults
   *  to `null` for consumers that don't pass one. */
  loadingFallback?: ReactNode;
  children: ReactNode;
}) {
  const { service, loading } = useServer(serviceId, { poll: false });
  if (service && isStaticSite(service)) {
    return staticPage === "logs" ? (
      <Navigate
        to="/static/$serviceId/logs"
        params={{ serviceId }}
        search
        replace
      />
    ) : (
      <Navigate to="/static/$serviceId/events" params={{ serviceId }} replace />
    );
  }
  if (holdWhileLoading && !service && loading) {
    return <>{loadingFallback}</>;
  }
  return <>{children}</>;
}
