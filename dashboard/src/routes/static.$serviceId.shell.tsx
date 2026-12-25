import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { ServiceShellTab } from "@/features/services/components/service-shell-tab";
import { ServiceShellSkeleton } from "@/features/services/components/service-shell-skeleton";
import { shellAccess } from "@/features/services/lib/ssh-remedy";

/**
 * A static site's Shell, at Render's `/static/<id>/shell` and
 * `/shell/<instance>` (w4/840). Render's service route tree draws its
 * `ServiceShellStarter` there for every type, with no static-site check; its
 * sidebar links none for a static site, and neither does bex's. bex-api
 * gives a static site no shell, so the shared page draws its "Shell access
 * isn't available" card and opens no session.
 */
export const Route = createFileRoute("/static/$serviceId/shell")({
  head: serviceTabHead("services.navShell", "/static/$serviceId"),
  component: RouteComponent,
  pendingComponent: StaticShellPending,
  validateSearch: (search: Record<string, unknown>): { mode?: "maximize" } => ({
    mode: search.mode === "maximize" ? "maximize" : undefined,
  }),
});

function StaticShellPending() {
  const parent = getRouteApi("/static/$serviceId").useLoaderData();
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
  return <ServiceShellTab serviceId={serviceId} base="/static" />;
}
