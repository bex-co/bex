import {
  renderCreateSlugLanding,
  renderCreateSlugPage,
} from "@/common/lib/render-alias";
import {
  SERVICE_TYPES,
  SERVICE_TYPE_CREATE_PATHS,
  type ServiceType,
} from "@/features/services/lib/create-context";
import {
  environmentPath,
  splitEnvironmentPath,
  type EnvironmentScope,
} from "@/features/environments/lib/environment-path";

/** Render's service-type segment of each type (`web` in `/web/new`). */
export const SERVICE_TYPE_SLUGS = Object.fromEntries(
  SERVICE_TYPES.map((type) => [
    type,
    SERVICE_TYPE_CREATE_PATHS[type].slice(1, -"/new".length),
  ]),
) as Record<ServiceType, string>;

/**
 * Where `/project/<id>/environment/<envId>/select-repo?type=<slug>` leads
 * (w3/148): Render draws its repository picker there, in the environment, and
 * bex picks the repository on each create form, so the type's create page in
 * the environment (render-alias.ts's table), or the environment's
 * service-type chooser for any other name. A Blueprint has no environment
 * form, so it is Render's `/blueprint/new`.
 */
export function environmentCreatePath(
  slug: string,
  scope: EnvironmentScope,
): string {
  const page = renderCreateSlugPage(slug) ?? "/new";
  return page === "/blueprint/new" ? page : `${environmentPath(scope)}${page}`;
}

const SERVICE_TYPE_SLUG_NAMES = new Set(Object.values(SERVICE_TYPE_SLUGS));

/**
 * Where Render's `/project/<id>/environment/<envId>/<slug>/new` leads
 * (w1/183): the loader Render shares with `/<slug>/new` (`MK` over `jK` in
 * its dashboard bundle, read 2026-12-04) keeps a service type's own slug, in
 * any case, in the environment (`WEB` → `…/web/new`), and sends every other
 * name where the workspace's `/<slug>/new` does, outside the environment:
 * `postgres` to `/new/database`, `background-worker` to `/worker/new`, and an
 * unknown name to the `/new` chooser.
 */
export function environmentSlugCreatePath(
  slug: string,
  scope: EnvironmentScope,
): string {
  const name = slug.toLowerCase();
  return SERVICE_TYPE_SLUG_NAMES.has(name)
    ? `${environmentPath(scope)}/${name}/new`
    : renderCreateSlugLanding(slug);
}

/** The environment create pages bex serves, after the environment's prefix. */
const ENVIRONMENT_CREATE_SUFFIX = /^\/(new(\/[^/]+)?|[^/]+\/new)\/?$/;

/** Whether a pathname is one of an environment's create pages, which keep
 *  the create pages' own chrome rather than the project's (w1/m684). */
export function isEnvironmentCreatePath(pathname: string): boolean {
  const { scope, path } = splitEnvironmentPath(pathname);
  return scope !== null && ENVIRONMENT_CREATE_SUFFIX.test(path);
}
