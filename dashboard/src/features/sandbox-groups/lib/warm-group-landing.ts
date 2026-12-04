import type { useRouter } from "@tanstack/react-router";
import { CONTEXTUAL_RAILS } from "@/common/components/dashboard-layout/contextual-rails";

/**
 * Loads the code a new group's page draws when Create Sandbox Group lands on
 * it (w1/170): the group layout, whose chunk carries its pending frame (the
 * header and the Sandboxes skeleton), the Sandboxes index, and the group's
 * sidebar rail, which the root route waits for before it switches pages. The
 * create page calls this on mount, so the landing goes straight from the form
 * to that frame while the group is read, instead of holding the form and then
 * RoutePending's spinner while the chunks download, and awaits it again before
 * it navigates, for a create submitted before these loads finished (the router
 * and the rail cache them, so the second call starts nothing new). It never
 * rejects: a failure is left to the navigation, which loads the same chunks
 * again.
 */
export function warmSandboxGroupLanding(
  router: Pick<ReturnType<typeof useRouter>, "loadRouteChunk" | "routesById">,
): Promise<void> {
  return Promise.all([
    router.loadRouteChunk(
      router.routesById["/sandbox-groups_/$sandboxGroupId"],
    ),
    router.loadRouteChunk(
      router.routesById["/sandbox-groups_/$sandboxGroupId/"],
    ),
    CONTEXTUAL_RAILS.sandboxGroup.preload(),
  ]).then(
    () => undefined,
    () => undefined,
  );
}
