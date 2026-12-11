import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import {
  createFileRoute,
  getRouteApi,
  redirect,
  useLocation,
  useNavigate,
  useParams,
} from "@tanstack/react-router";
import { NonStaticRoute } from "@/features/services/components/non-static-route";
import { ServiceShellPage } from "@/features/services/components/service-shell-page";
import { ServiceShellSkeleton } from "@/common/components/route-skeletons";
import { str } from "@/features/logs/lib/log-search";
import { shellAccess } from "@/features/services/lib/ssh-remedy";
import type { ServiceBase } from "@/features/services/lib/service-base";

/**
 * A service's Shell, at Render's two URLs: `/shell`, and
 * `/shell/{instance}` on one instance (w1/m691), named by its id's last
 * segment. The second is a child route with no page of its own, so this page,
 * and its open session, stay mounted while the URL follows the picker.
 * `?mode=maximize` is Render's maximized terminal (w1/m763): set and removed
 * with a replace, kept by the picker's URLs and by the `?instance=` redirect.
 */
export const Route = createFileRoute("/services/$serviceId/shell")({
  head: serviceTabHead("services.navShell", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceShellPending,
  validateSearch: (
    search: Record<string, unknown>,
  ): { instance?: string; mode?: "maximize" } => ({
    instance: str(search.instance),
    mode: search.mode === "maximize" ? "maximize" : undefined,
  }),
  // `?instance=<instance id>` is what a log line's SSH into instance opened
  // until w1/m691. It names the instance unless the path already does.
  beforeLoad: ({ params, search: { instance, ...search }, matches }) => {
    if (instance === undefined) return;
    const own = `${params.serviceId}-`;
    const named = matches.at(-1)?.params as { instance?: string } | undefined;
    throw redirect({
      to: "/services/$serviceId/shell/$instance",
      params: {
        serviceId: params.serviceId,
        instance:
          named?.instance ??
          (instance.startsWith(own) ? instance.slice(own.length) : instance),
      },
      search,
      hash: true,
      replace: true,
    });
  },
});

// The frame draws what the page will for the service the parent loaded: the
// terminal and SSH command, or the card a service without a shell lands on
// (w3/124), maximized when the URL says so (w1/m763).
function ServiceShellPending() {
  const parent = getRouteApi("/services/$serviceId").useLoaderData();
  const { mode } = Route.useSearch();
  return (
    <ServiceShellSkeleton
      access={parent?.state === "ready" ? shellAccess(parent.resource) : null}
      maximized={mode === "maximize"}
    />
  );
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return (
    <NonStaticRoute serviceId={serviceId}>
      <ServiceShellTab serviceId={serviceId} base="/services" />
    </NonStaticRoute>
  );
}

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
