import type { ReactNode } from "react";
import { Navigate, useLocation } from "@tanstack/react-router";
import { useServer } from "@/features/services/hooks/use-server";
import { isStaticSite } from "@/features/services/lib/service-type";

/**
 * Guards a `/services/<id>/…` tab whose static-site page lives under
 * `/static` (w5/m57): Logs (w4/828), and Shell, Disk and Compute, which
 * Render's service tree draws for a static site as for every type (w4/840).
 * The layout's loader already sends a static site there before render; this
 * covers a type the page learns only once it renders, sending the URL to its
 * twin under `/static` with the sub-path, query and hash kept.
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
  children,
}: {
  serviceId: string;
  holdWhileLoading?: boolean;
  /** Held in place of `children` during the type-resolve phase (w9/m63 t003) —
   *  a content-shaped skeleton so the tab never flashes a blank body. Defaults
   *  to `null` for consumers that don't pass one. */
  loadingFallback?: ReactNode;
  children: ReactNode;
}) {
  const { service, loading } = useServer(serviceId, { poll: false });
  const href = useLocation({ select: (location) => location.href });
  if (service && isStaticSite(service)) {
    return (
      // The router builds the location from `href` when one is given, as
      // the payment setup page's redirect does; `to` only satisfies the type.
      <Navigate
        to="/"
        href={href.replace(/^\/services\//, "/static/")}
        replace
      />
    );
  }
  if (holdWhileLoading && !service && loading) {
    return <>{loadingFallback}</>;
  }
  return <>{children}</>;
}
