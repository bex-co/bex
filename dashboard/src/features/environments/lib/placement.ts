import type { Translate } from "@/common/hooks/use-translations";
import {
  graphQLErrorExtensions,
  hasGraphQLErrorCode,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { ProjectResourceFamily } from "@/features/projects/lib/resource-filter";

const MEMBERS: Record<
  ProjectResourceFamily,
  keyof Pick<
    EnvironmentView,
    "serviceIds" | "databaseIds" | "keyValueIds" | "envGroupIds"
  >
> = {
  services: "serviceIds",
  databases: "databaseIds",
  keyvalues: "keyValueIds",
  envgroups: "envGroupIds",
};

/**
 * A lookup of the environment each resource is in now, built once from the
 * workspace's member lists.
 */
export function placementIndex(
  environments: EnvironmentView[],
): (kind: ProjectResourceFamily, id: string) => EnvironmentView | undefined {
  const index = new Map<string, EnvironmentView>();
  for (const e of environments) {
    for (const [kind, members] of Object.entries(MEMBERS)) {
      for (const id of e[members]) index.set(`${kind}:${id}`, e);
    }
  }
  return (kind, id) => index.get(`${kind}:${id}`);
}

/** bex-api's refusal of a non-Admin's protected placement (w3/m281). */
export const PROTECTED_PLACEMENT_CODE = "PROTECTED_ENVIRONMENT_ADMIN_REQUIRED";

/**
 * Whether e is its workspace Admins' to change, as bex-api's
 * `core.EnvironmentAdminManaged` says: protected, and nothing else. A Developer
 * renames and deletes any other, moves resources into and out of it and sets
 * its inbound IP rules, isolated or not, as on Render (w6/m1175). Turning
 * protection or network isolation on or off is an Admin's on every environment.
 */
export function protectedEnvironment(
  e: { protectedStatus?: string | null } | null | undefined,
): boolean {
  return e?.protectedStatus === "protected";
}

/**
 * bex-api's refusals of a move that would part an env group from a service it
 * links in its environment, as Render's server refuses it (w1/191).
 */
export const SERVICE_MOVE_LINKED_ENV_GROUPS_CODE =
  "SERVICE_MOVE_LINKED_ENV_GROUPS";
export const ENV_GROUP_MOVE_LINKED_SERVICES_CODE =
  "ENV_GROUP_MOVE_LINKED_SERVICES";

/** The services a SERVICE_MOVE_LINKED_ENV_GROUPS refusal names: only these
 *  are held, so the others its write named may move without them. */
export function servicesHeldByEnvGroups(err: unknown): ReadonlySet<string> {
  const ids = graphQLErrorExtensions(
    err,
    SERVICE_MOVE_LINKED_ENV_GROUPS_CODE,
  )?.["serviceIds"];
  return new Set(
    Array.isArray(ids)
      ? ids.filter((id): id is string => typeof id === "string")
      : [],
  );
}

/**
 * mutationErrorMessage for a create or move: a raced protected-placement 403
 * reads as the same localized reason the disabled control shows (w3/m281),
 * and a move an env group's link refuses reads as Render's dashboard words it
 * (w1/191); anything else keeps the server's words or the caller's generic
 * copy.
 */
export function placementErrorMessage(
  err: unknown,
  generic: string,
  t: Translate,
): string {
  if (hasGraphQLErrorCode(err, PROTECTED_PLACEMENT_CODE)) {
    return t("environments.protectedPlacementAdminOnly");
  }
  if (hasGraphQLErrorCode(err, SERVICE_MOVE_LINKED_ENV_GROUPS_CODE)) {
    return t("environments.moveLinkedEnvGroups");
  }
  if (hasGraphQLErrorCode(err, ENV_GROUP_MOVE_LINKED_SERVICES_CODE)) {
    return t("environments.envGroupMoveLinkedServices");
  }
  return mutationErrorMessage(err, generic);
}
