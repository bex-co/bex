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
 * protected environments).
 *
 * An environment group counts as bex-api's `GroupProtectedLink` counts it:
 * in its own environment, or in a protected environment of a service it
 * links (`envGroupServiceLinks`, group id → linked service ids), since the
 * linked service runs with its variables. A sync hold bex-api places on a
 * group while a sync lands is transient and stays server-only; a save it
 * refuses reads the same Admin reason.
 */
export function managesProtectedResource(
  resources: readonly BlueprintResource[] | null,
  environments: EnvironmentView[],
  envGroupServiceLinks?: ReadonlyMap<string, readonly string[]>,
): boolean {
  const environmentOf = placementIndex(environments);
  return (resources ?? []).some((resource) => {
    const family = memberFamily(resource.type);
    if (family === null) return false;
    if (protectedEnvironment(environmentOf(family, resource.id))) {
      return true;
    }
    return (
      family === "envgroups" &&
      (envGroupServiceLinks?.get(resource.id) ?? []).some((serviceId) =>
        protectedEnvironment(environmentOf("services", serviceId)),
      )
    );
  });
}
