import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import {
  createFileRoute,
  getRouteApi,
  redirect,
  useParams,
} from "@tanstack/react-router";
import { NonStaticRoute } from "@/features/services/components/non-static-route";
import { ServiceShellPage } from "@/features/services/components/service-shell-page";
import { ServiceShellSkeleton } from "@/common/components/route-skeletons";
import { str } from "@/features/logs/lib/log-search";
import { shellAccess } from "@/features/services/lib/ssh-remedy";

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
  // The child route's, when it is the one open.
  const { instance } = useParams({ strict: false });
  const { mode } = Route.useSearch();
  const navigate = Route.useNavigate();
  // Replaces the URL, on this instance or another, with `mode` as given and
  // the hash and the other search params kept.
  const go = (next: string | undefined, nextMode: "maximize" | undefined) => {
    const keep = {
      search: (prev: { instance?: string; mode?: "maximize" }) => ({
        ...prev,
        mode: nextMode,
      }),
      hash: true,
      replace: true,
      resetScroll: false,
    } as const;
    void (next
      ? navigate({
          to: "/services/$serviceId/shell/$instance",
          params: { serviceId, instance: next },
          ...keep,
        })
      : navigate({
          to: "/services/$serviceId/shell",
          params: { serviceId },
          ...keep,
        }));
  };
  return (
    <NonStaticRoute serviceId={serviceId}>
      {/* Keyed: the instance the Shell is on is one service's. */}
      <ServiceShellPage
        key={serviceId}
        serviceId={serviceId}
        instance={instance}
        onInstanceChange={(next) => go(next, mode)}
        maximized={mode === "maximize"}
        onMaximizedChange={(next) => {
          // Render replaces the URL only when the state changed.
          if (next !== (mode === "maximize"))
            go(instance, next ? "maximize" : undefined);
        }}
      />
    </NonStaticRoute>
  );
}
