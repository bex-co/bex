import type { BlueprintResource } from "@/features/blueprints/types";
import { isBlueprintServiceType } from "@/features/blueprints/lib/resource-tables";
import type { EnvGroupView } from "@/features/env-groups/types";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import {
  placementIndex,
  protectedEnvironment,
} from "@/features/environments/lib/placement";
import type { ProjectResourceFamily } from "@/features/projects/lib/resource-filter";

/** The member list an environment keeps a Blueprint resource of `type` in;
 *  null for a build source, which belongs to no environment. */
function memberFamily(type: string): ProjectResourceFamily | null {
  if (isBlueprintServiceType(type)) return "services";
  switch (type) {
    case "postgres":
      return "databases";
    case "key_value":
      return "keyvalues";
    case "environment_group":
      return "envgroups";
    default:
      return null;
  }
}

/**
 * Whether one of a Blueprint's resources is in a protected environment, as
 * the workspace's member lists place it. Changing the Blueprint's branch or
 * path, or turning its Auto Sync on, then takes an Admin (bex-api's
 * `requireSourceAdmin`, docs/ADR032-environments.md § Blueprint syncs and
 * protected environments).
 *
 * An environment group counts as bex-api's `GroupProtectedLink` counts it: in
 * its own environment, or when a service it links is in a protected one, since
 * that service runs with its variables. `envGroups` holds the links. A hold
 * that a landing sync places on a group is transient and the server's alone; a
 * save it refuses reads the same reason.
 */
export function managesProtectedResource(
  resources: readonly BlueprintResource[] | null,
  environments: EnvironmentView[],
  envGroups: readonly Pick<EnvGroupView, "id" | "serviceLinks">[],
): boolean {
  const environmentOf = placementIndex(environments);
  const isProtected = (family: ProjectResourceFamily, id: string) =>
    protectedEnvironment(environmentOf(family, id));
  return (resources ?? []).some(({ id, type }) => {
    const family = memberFamily(type);
    if (family === null) return false;
    if (isProtected(family, id)) return true;
    return (
      family === "envgroups" &&
      !!envGroups
        .find((group) => group.id === id)
        ?.serviceLinks.some((serviceId) => isProtected("services", serviceId))
    );
  });
}
