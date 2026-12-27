import type { BlueprintResource } from "@/features/blueprints/types";
import { isBlueprintServiceType } from "@/features/blueprints/lib/resource-tables";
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
 * protected environments). bex-api also counts an environment group that a
 * protected service links; a save it refuses for that reads the same reason.
 */
export function managesProtectedResource(
  resources: readonly BlueprintResource[] | null,
  environments: EnvironmentView[],
): boolean {
  const environmentOf = placementIndex(environments);
  return (resources ?? []).some((resource) => {
    const family = memberFamily(resource.type);
    return (
      family !== null &&
      protectedEnvironment(environmentOf(family, resource.id))
    );
  });
}
