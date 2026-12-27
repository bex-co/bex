import type { EnvGroupView } from "@/features/env-groups/types";

/**
 * Whether bex-api left the group's variable keys and secret-file names out of
 * its answer because the member may not read the group's values, as Render's
 * API does: its lists are then empty without the group being so. Such an
 * answer has an empty revision. So has a group a save holds, which says that
 * in `availability` instead.
 */
export function contentsHidden(
  group: Pick<EnvGroupView, "revision" | "availability">,
): boolean {
  return group.revision === "" && group.availability === null;
}

/**
 * How many variables or secret files a group has; null, which sorts last,
 * where its names are hidden, since 0 would say it has none.
 */
export function envGroupCount(
  group: EnvGroupView,
  of: "envVarKeys" | "secretFileNames",
): number | null {
  return contentsHidden(group) ? null : group[of].length;
}
