import { useMemo } from "react";
import { useWorkspacePlacement } from "@/features/environments/hooks/use-workspace-placement";
import { environmentScopeName } from "@/features/env-groups/lib/scope";
import type { BulkMoveTarget } from "@/features/projects/hooks/use-bulk-move";

/**
 * Every environment of the workspace as a bulk Move target, labelled
 * `project / environment` because environment names repeat across projects
 * (w4/215). The Overview's ungrouped list moves into any of them, as Render's
 * Move picker offers every project's environments (w4/m550).
 *
 * A Move full-replaces the target's membership from these ids, which the
 * watched placement keeps current, so a second Move never drops the first.
 */
export function useWorkspaceMoveTargets(): BulkMoveTarget[] {
  const { placement } = useWorkspacePlacement();
  return useMemo(
    () =>
      (placement?.environments ?? []).map((environment) => ({
        environment,
        label: environmentScopeName(environment, placement?.projects ?? []),
      })),
    [placement],
  );
}
