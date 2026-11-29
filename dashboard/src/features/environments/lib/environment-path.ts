/** The project and environment a create page under an environment names. */
export interface EnvironmentScope {
  projectId: string;
  environmentId: string;
}

const ENVIRONMENT_PATH = /^\/project\/([^/]+)\/environment\/([^/]+)(\/.*)?$/;

/** Render's URL of an environment, `/project/<id>/environment/<envId>`,
 *  which prefixes its create pages. */
export function environmentPath({
  projectId,
  environmentId,
}: EnvironmentScope): string {
  return `/project/${projectId}/environment/${environmentId}`;
}

/**
 * A pathname split into the environment it sits under, if any, and the path
 * after it. Render serves every create page both at its own URL and under an
 * environment's (`/web/new` and `/project/<id>/environment/<envId>/web/new`,
 * w1/m684), so a create path is judged on what follows the environment.
 */
export function splitEnvironmentPath(pathname: string): {
  scope: EnvironmentScope | null;
  path: string;
} {
  const match = ENVIRONMENT_PATH.exec(pathname);
  if (!match) return { scope: null, path: pathname };
  return {
    scope: { projectId: match[1], environmentId: match[2] },
    path: match[3] ?? "",
  };
}
