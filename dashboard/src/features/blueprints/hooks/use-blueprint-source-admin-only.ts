import { useMemo } from "react";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import { useWorkspacePlacement } from "@/features/environments/hooks/use-workspace-placement";
import { managesProtectedResource } from "@/features/blueprints/lib/protected-source";
import type { BlueprintView } from "@/features/blueprints/types";

/**
 * Whether the Blueprint's Branch, Blueprint Path and turning its Auto Sync on
 * are an Admin's for this caller: a confirmed non-Admin (not `can_manage`, the
 * fresh relation bex-api checks), and a Blueprint that manages a resource in a
 * protected environment, or an environment group that a service there links.
 * The groups are read only for a non-Admin whose Blueprint manages one. An
 * unread capability, placement or group disables nothing, and bex-api refuses
 * a raced save with the same reason.
 */
export function useBlueprintSourceAdminOnly(blueprint: BlueprintView): boolean {
  const { loaded, canManage } = useCapabilities();
  const restricted = loaded && !canManage;
  const { placement } = useWorkspacePlacement();
  const { groups } = useEnvGroups({
    poll: false,
    refresh: true,
    enabled:
      restricted &&
      !!blueprint.resources?.some(({ type }) => type === "environment_group"),
  });
  return useMemo(
    () =>
      restricted &&
      placement !== null &&
      managesProtectedResource(
        blueprint.resources,
        placement.environments,
        groups,
      ),
    [restricted, placement, groups, blueprint.resources],
  );
}
