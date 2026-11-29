import { renderCreateSlugPage } from "@/common/lib/render-alias";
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
 * Where one of Render's create slugs leads inside an environment (w1/m684):
 * the same page as outside one (render-alias.ts's table), under the
 * environment's URL, and the environment's service-type chooser for any other
 * name. Render drops the environment for an alias (`postgres`); bex keeps it.
 * A Blueprint has no environment form, so it is Render's `/blueprint/new`.
 */
export function environmentCreatePath(
  slug: string,
  scope: EnvironmentScope,
): string {
  const page = renderCreateSlugPage(slug) ?? "/new";
  return page === "/blueprint/new" ? page : `${environmentPath(scope)}${page}`;
}

/** The environment create pages bex serves, after the environment's prefix. */
const ENVIRONMENT_CREATE_SUFFIX = /^\/(new(\/[^/]+)?|[^/]+\/new)\/?$/;

/** Whether a pathname is one of an environment's create pages, which keep
 *  the create pages' own chrome rather than the project's (w1/m684). */
export function isEnvironmentCreatePath(pathname: string): boolean {
  const { scope, path } = splitEnvironmentPath(pathname);
  return scope !== null && ENVIRONMENT_CREATE_SUFFIX.test(path);
}
