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
 */
export const Route = createFileRoute("/services/$serviceId/shell")({
  head: serviceTabHead("services.navShell", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceShellPending,
  validateSearch: (search: Record<string, unknown>): { instance?: string } => ({
    instance: str(search.instance),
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
// (w3/124).
function ServiceShellPending() {
  const parent = getRouteApi("/services/$serviceId").useLoaderData();
  return (
    <ServiceShellSkeleton
      access={parent?.state === "ready" ? shellAccess(parent.resource) : null}
    />
  );
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  // The child route's, when it is the one open.
  const { instance } = useParams({ strict: false });
  const navigate = Route.useNavigate();
  return (
    <NonStaticRoute serviceId={serviceId}>
      {/* Keyed: the instance the Shell is on is one service's. */}
      <ServiceShellPage
        key={serviceId}
        serviceId={serviceId}
        instance={instance}
        onInstanceChange={(next) => {
          const keep = {
            search: true,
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
        }}
      />
    </NonStaticRoute>
  );
}
