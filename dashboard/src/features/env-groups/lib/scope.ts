import type { EnvGroupView } from "@/features/env-groups/types";

/** The fields environmentScopeName reads. */
type NamedEnvironment = { name: string; projectId: string };
type NamedProject = { id: string; name: string };

/**
 * "Project / Environment" for an Environment scope. Environment names are
 * unique within a project only, so a workspace with two "Production"s showed
 * two identical choices and an ambiguous saved scope (w4/215). Falls back to
 * the bare name when the project is not in the authorized index.
 */
export function environmentScopeName(
  environment: NamedEnvironment,
  projects: ReadonlyArray<NamedProject>,
): string {
  const project = projects.find((item) => item.id === environment.projectId);
  return project ? `${project.name} / ${environment.name}` : environment.name;
}

/**
 * The Select value standing in for "no Environment". A `Select` cannot hold an
 * empty-string item value, so the workspace scope needs a sentinel, which
 * each caller turns back into `null` on the wire.
 */
export const WORKSPACE_SCOPE = "__workspace__";

/** environmentScopeName for a saved scope id, or undefined when the index
 *  does not hold it. */
export function environmentNameIn(
  index: {
    byId: ReadonlyMap<string, NamedEnvironment>;
    projects: ReadonlyArray<NamedProject>;
  },
  environmentId: string,
): string | undefined {
  const environment = index.byId.get(environmentId);
  return environment
    ? environmentScopeName(environment, index.projects)
    : undefined;
}

/**
 * Why an index holds no name for a saved id: still loading (including before
 * the workspace resolves), a failed read with no prior success ("error"), or
 * `undefined` when a successful lookup simply lacks it — the only case where
 * "Unknown Environment" is true (w4/304).
 */
export function environmentLookupStatus(index: {
  ready: boolean;
  loading: boolean;
  error?: Error;
}): "loading" | "error" | undefined {
  if (index.loading) return "loading";
  if (index.ready) return undefined;
  return index.error ? "error" : "loading";
}

/**
 * Whether a service may be linked to a group in `environmentId`. Render's
 * rule, which bex-api enforces (`ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`): a
 * workspace-scoped group (`null`) links to any service, an environment-scoped
 * one only to that environment's services. Every surface that offers a link
 * filters on exactly this rule. A service in no environment is
 * workspace-scoped, which is `null`.
 */
export function serviceMatchesScope(
  serviceEnvironmentById: ReadonlyMap<string, string>,
  serviceId: string,
  environmentId: string | null,
): boolean {
  return scopeAdmits(
    environmentId,
    serviceEnvironmentById.get(serviceId) ?? null,
  );
}

/**
 * `serviceMatchesScope` for a service known by its Environment alone, as on
 * the create form, where the service does not exist yet (w4/731).
 */
export function scopeAdmits(
  groupEnvironmentId: string | null,
  serviceEnvironmentId: string | null,
): boolean {
  return (
    groupEnvironmentId === null || serviceEnvironmentId === groupEnvironmentId
  );
}

/** `serviceMatchesScope` bound to a group's own scope. */
export function serviceMatchesGroupScope(
  serviceEnvironmentById: ReadonlyMap<string, string>,
  serviceId: string,
  group: Pick<EnvGroupView, "environmentId">,
): boolean {
  return serviceMatchesScope(
    serviceEnvironmentById,
    serviceId,
    group.environmentId,
  );
}

/**
 * Whether clicking Clone opens New Environment Group pre-filled with the
 * group's variables and secret files instead of the Clone dialog: Render's
 * `E` in `EditableEnvGroup-*.js` takes that path when the workspace has no
 * projects (`projects.length === 0`, w35/007). Keep the dialog while the
 * project list is still loading, after a lookup error, or when the group is
 * already scoped to an environment.
 */
export function shouldCloneViaCreatePage(
  group: Pick<EnvGroupView, "environmentId">,
  projects: readonly unknown[],
  projectsLoading = false,
  projectsError = false,
): boolean {
  return (
    !projectsLoading &&
    !projectsError &&
    projects.length === 0 &&
    !group.environmentId
  );
}
