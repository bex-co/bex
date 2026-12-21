import { useLocation, useNavigate, useParams } from "@tanstack/react-router";
import { ServiceShellPage } from "@/features/services/components/service-shell-page";
import type { ServiceBase } from "@/features/services/lib/service-base";

/**
 * The Shell bound to its URL: a service's under `/services` and a static
 * site's under `/static` (w4/840), where the page explains that its type has
 * no shell. The URL names the instance and `?mode=maximize`.
 */
export function ServiceShellTab({
  serviceId,
  base,
}: {
  serviceId: string;
  base: ServiceBase;
}) {
  // The child route's, when it is the one open.
  const { instance } = useParams({ strict: false });
  // Read from the location the router has already moved to, not from this
  // route's match: the match follows a navigation only once the root's
  // `beforeLoad` answers, a Kratos session read whenever its one-minute memo
  // has lapsed (250 to 640 ms on production). Render's toggle is a state
  // change, so the box moves at once (w1/m763 t005).
  const maximized = useLocation({
    select: (location) => location.search.mode === "maximize",
  });
  const navigate = useNavigate();
  // Replaces the URL, on this instance or another, maximized or not, with
  // the hash and the other search params kept.
  const go = (next: string | undefined, nextMaximized: boolean) => {
    const keep = {
      search: (prev: { instance?: string; mode?: "maximize" }) => ({
        ...prev,
        mode: nextMaximized ? ("maximize" as const) : undefined,
      }),
      hash: true,
      replace: true,
      resetScroll: false,
    } as const;
    void (next
      ? navigate({
          to: `${base}/$serviceId/shell/$instance`,
          params: { serviceId, instance: next },
          ...keep,
        })
      : navigate({
          to: `${base}/$serviceId/shell`,
          params: { serviceId },
          ...keep,
        }));
  };
  return (
    // Keyed: the instance the Shell is on is one service's.
    <ServiceShellPage
      key={serviceId}
      serviceId={serviceId}
      instance={instance}
      onInstanceChange={(next) => go(next, maximized)}
      maximized={maximized}
      onMaximizedChange={(next) => {
        // Render replaces the URL only when the state changed.
        if (next !== maximized) go(instance, next);
      }}
    />
  );
}
