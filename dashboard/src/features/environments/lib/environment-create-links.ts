import type { CreateTypeItem } from "@/common/components/dashboard-layout/create-type-items";
import type { EnvironmentScope } from "@/features/environments/lib/environment-path";
import { SERVICE_TYPE_SLUGS } from "@/features/environments/lib/environment-create-paths";

/** Everything an environment's New menu and chooser create (w1/m684). */
export type EnvironmentCreateKind =
  CreateTypeItem["id"] | "sandbox-group" | "env-group";

/**
 * The link to a create page inside an environment, at Render's URL
 * (`/project/<id>/environment/<envId>/web/new`, `…/new/database`,
 * `…/new/redis`, `…/new/env-group`, `…/sandbox-group/new`), which opens the
 * page with the project and environment chosen.
 */
export function environmentCreateLink(
  kind: EnvironmentCreateKind,
  { projectId, environmentId }: EnvironmentScope,
) {
  const params = { projectId, environmentId };
  switch (kind) {
    case "postgres":
      return {
        to: "/project/$projectId/environment/$environmentId/new/database" as const,
        params,
      };
    case "keyvalue":
      return {
        to: "/project/$projectId/environment/$environmentId/new/redis" as const,
        params,
      };
    case "env-group":
      return {
        to: "/project/$projectId/environment/$environmentId/new/env-group" as const,
        params,
      };
    case "sandbox-group":
      return {
        to: "/project/$projectId/environment/$environmentId/sandbox-group/new" as const,
        params,
      };
    default:
      return {
        to: "/project/$projectId/environment/$environmentId/$serviceTypeSlug/new" as const,
        params: { ...params, serviceTypeSlug: SERVICE_TYPE_SLUGS[kind] },
      };
  }
}
