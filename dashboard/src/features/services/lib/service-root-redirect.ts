import {
  defaultStringifySearch,
  redirect,
  type ParsedLocation,
} from "@tanstack/react-router";
import { DeploysDocument, ServerDocument } from "@/graphql/definitions";
import type { RouterContext } from "@/common/types/router-context";
import {
  isCronType,
  isStaticSiteType,
} from "@/features/services/lib/service-type";
import { isSuspended } from "@/features/services/lib/status";
import { FAILED_DEPLOY_STATUSES } from "@/features/deploys/lib/deploy-status";
import {
  redirectPreservingSuffix,
  splatParts,
} from "@/common/lib/render-alias";
import {
  serviceBaseForType,
  type ServiceBase,
} from "@/features/services/lib/service-base";
import {
  serviceSubpathLanding,
  STATIC_SUBPATH_PAGES,
} from "@/features/services/lib/service-subpaths";
import {
  COMPUTE_SECTION_ANCHOR,
  redirectToComputePage,
} from "@/features/services/lib/compute-page";

/**
 * Land the bare service URL on its type's primary tab, under its canonical base
 * (Render parity, w5/m57): a static_site lives at `/static/<id>` and lands on
 * Events (it has no Deploys tab — deploy history/detail is reached from the
 * Events feed); a cron job lands on Runs, the page Render shows at `/cron/<id>`
 * (w3/m554); every other type lives at `/services/<id>` and lands on Deploys.
 * `type` is the raw wire serviceType (`static_site`, `web_service`, …); an
 * unknown/absent type falls back to the `/services` Deploys default. `search`
 * is a query the landing carries, none by default.
 */
export function redirectServiceRoot(
  serviceId: string,
  type?: string | null,
  search?: Record<string, string>,
): never {
  throw redirect({
    to: primaryTab(type),
    params: { serviceId },
    ...(search && { search }),
    replace: true,
  });
}

function primaryTab(type?: string | null) {
  if (type === "static_site") return "/static/$serviceId/events" as const;
  if (type && isCronType(type)) return "/services/$serviceId/runs" as const;
  return "/services/$serviceId/deploys" as const;
}

async function serverRead(client: RouterContext["client"], serviceId: string) {
  const result = await client.query({
    query: ServerDocument,
    variables: { id: serviceId },
    fetchPolicy: "cache-first",
    errorPolicy: "all",
  });
  return result.data?.server ?? null;
}

async function serviceType(
  client: RouterContext["client"],
  serviceId: string,
): Promise<string | null> {
  return (await serverRead(client, serviceId))?.type ?? null;
}

/**
 * Runs belong to a cron job (w2/m360): another type's Runs URL lands on its
 * primary tab. An unknown type renders the page asked for.
 */
export async function redirectRunsByType(
  client: RouterContext["client"],
  serviceId: string,
): Promise<void> {
  const type = await serviceType(client, serviceId);
  if (type !== null && !isCronType(type)) redirectServiceRoot(serviceId, type);
}

/**
 * Render's `/cron/<id>/builds` replaces itself with `/cron/<id>/deploys`, and
 * a build's detail is `/cron/<id>/builds/<id>` (w3/m554,
 * docs/render-artifacts/cron-dashboard.md). A cron job's build is its deploy,
 * so its Builds URL lands on its Deploys page with its query (the filters
 * w4/284 keeps in the URL), and a build's on that deploy's detail. A static
 * site's build lands as Render's lands it (redirectStaticBuild). Another type
 * lands on its primary tab; an unknown type takes the cron job's way, since
 * the Deploys page is what Builds became.
 */
export async function redirectBuildsByType(
  client: RouterContext["client"],
  serviceId: string,
  deployId: string | undefined,
): Promise<never> {
  const type = await serviceType(client, serviceId);
  if (type !== null && isStaticSiteType(type) && deployId) {
    return redirectStaticBuild(client, serviceId, deployId);
  }
  if (type !== null && !isCronType(type)) redirectServiceRoot(serviceId, type);
  if (deployId) {
    throw redirect({
      to: "/services/$serviceId/deploys/$deployId",
      params: { serviceId, deployId },
      search: true,
      replace: true,
    });
  }
  throw redirect({
    to: "/services/$serviceId/deploys",
    params: { serviceId },
    search: true,
    replace: true,
  });
}

/**
 * Render's `/static/<id>/builds/<buildId>` (its service route tree's
 * `builds/:buildId`, w4/836): the deploy that ran the build when it is among
 * the site's ten most recent failed deploys, else the site's root with
 * `?et=DeployEnded`, which bex's root, Events, reads as its filter.
 * A static site's build is its deploy: bex names a service's build by its
 * deploy's `dep-` id, and a static site cannot build from a Build Source.
 * Neither landing keeps the link's own query or hash, as Render's do not.
 */
export async function redirectStaticBuild(
  client: RouterContext["client"],
  serviceId: string,
  buildId: string,
): Promise<never> {
  const { data } = await client.query({
    query: DeploysDocument,
    variables: { serviceId, status: [...FAILED_DEPLOY_STATUSES], limit: 10 },
    fetchPolicy: "network-only",
    errorPolicy: "all",
  });
  if (data?.deploys?.some((deploy) => deploy?.id === buildId)) {
    throw redirect({
      to: "/static/$serviceId/deploys/$deployId",
      params: { serviceId, deployId: buildId },
      replace: true,
    });
  }
  redirectServiceRoot(serviceId, "static_site", { et: "DeployEnded" });
}

/**
 * A cron job has no Compute page (w3/m554): its plan is its Settings' Compute
 * section, where Render's plan badge links (`settings#compute`), so its
 * Compute URL lands there with its query. Every other type, and an unknown
 * one, renders the Compute page.
 */
export async function redirectCronCompute(
  client: RouterContext["client"],
  serviceId: string,
): Promise<void> {
  const type = await serviceType(client, serviceId);
  if (type === null || !isCronType(type)) return;
  throw redirect({
    to: "/services/$serviceId/settings",
    params: { serviceId },
    search: (prev) => prev,
    hash: COMPUTE_SECTION_ANCHOR,
    replace: true,
  });
}

/**
 * A cron job has no Confirm Rollback page (w1/157): Render's cron deploy page
 * has no `/rollback` route, so a cron deploy's Rollback URL lands on that
 * deploy's page, where bex sends any deploy it cannot roll back to. Every
 * other type, and an unknown one, renders the page.
 */
export async function redirectCronRollback(
  client: RouterContext["client"],
  serviceId: string,
  deployId: string,
): Promise<void> {
  const type = await serviceType(client, serviceId);
  if (type === null || !isCronType(type)) return;
  throw redirect({
    to: "/services/$serviceId/deploys/$deployId",
    params: { serviceId, deployId },
    replace: true,
  });
}

/**
 * A cron job's Plan URL renders its plan page, Render's `/cron/<id>/plan`
 * (w3/105, docs/render-artifacts/cron-dashboard.md), and a suspended one's
 * lands on Settings with its query, as Render's redirects there. Every other
 * type's lands on its Compute page with its query and hash (w6/m483), and so
 * does an unknown one, whose Compute URL then decides.
 */
export async function redirectPlanByType(
  client: RouterContext["client"],
  serviceId: string,
  location: Pick<ParsedLocation, "hash">,
): Promise<void> {
  const server = await serverRead(client, serviceId);
  if (!server?.type || !isCronType(server.type)) {
    redirectToComputePage(serviceId, location);
  }
  if (isSuspended(server.suspended ?? null)) {
    throw redirect({
      to: "/services/$serviceId/settings",
      params: { serviceId },
      search: (prev) => prev,
      replace: true,
    });
  }
}

/**
 * Shared beforeLoad body for both service sub-path routes (`/services/<id>/$`
 * and `/static/<id>/$`, w3/m707). A service under the other base goes to its
 * own with the sub-path kept, where that tree's pages answer it, so
 * `/static/<web-id>/logs` opens Logs. A static site's build lands as
 * Render's does (redirectStaticBuild). Otherwise a sub-path with no page of
 * its own lands where serviceSubpathLanding sends it, query and hash kept;
 * the root, and a page a static site has not, land on the type's primary
 * tab.
 */
export async function redirectServiceSubpath(
  client: RouterContext["client"],
  serviceId: string,
  splat: string | undefined,
  base: ServiceBase,
  location: ParsedLocation,
): Promise<never> {
  const type = await serviceType(client, serviceId);
  const canonical = type === null ? base : serviceBaseForType(type);
  if (canonical !== base) {
    redirectPreservingSuffix(
      `${canonical}/${encodeURIComponent(serviceId)}/${splat ?? ""}`,
      location,
    );
  }
  const [segment, buildId, ...rest] = splatParts(splat);
  if (
    base === "/static" &&
    segment === "builds" &&
    buildId !== undefined &&
    rest.length === 0
  ) {
    return redirectStaticBuild(client, serviceId, buildId);
  }
  const { page, deployId = "", search } = serviceSubpathLanding(splat);
  if (!page || (base === "/static" && !STATIC_SUBPATH_PAGES.has(page))) {
    redirectServiceRoot(serviceId, type);
  }
  const path = page.replace("$deployId", encodeURIComponent(deployId));
  const query = defaultStringifySearch({ ...location.search, ...search });
  throw redirect({
    href: `${base}/${encodeURIComponent(serviceId)}${path}${query}${
      location.hash ? `#${location.hash}` : ""
    }`,
    replace: true,
  });
}

/**
 * Shared beforeLoad body for both service-root index routes (`/services/<id>`
 * and `/static/<id>`): resolve the service type (cache-first — reuses the
 * layout's ServerDocument fetch, Apollo dedupes) then redirect to the canonical
 * base + primary tab. Keeping one resolver means the two bare URLs can never
 * drift apart.
 *
 * An id the read finds nothing for (dead, refused, or a failed read) keeps its
 * URL: the layout draws Render's state in place, as Render does at
 * `/web/<id>`, and has no tab to land on (w3/m706).
 */
export async function redirectServiceRootByType(
  client: RouterContext["client"],
  serviceId: string,
): Promise<void> {
  const type = await serviceType(client, serviceId);
  if (type !== null) redirectServiceRoot(serviceId, type);
}
