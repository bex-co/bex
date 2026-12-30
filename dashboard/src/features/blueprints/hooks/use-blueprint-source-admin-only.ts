import { useMemo } from "react";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useWorkspacePlacement } from "@/features/environments/hooks/use-workspace-placement";
import { managesProtectedResource } from "@/features/blueprints/lib/protected-source";
import type { BlueprintView } from "@/features/blueprints/types";

/**
 * Whether the Blueprint's Branch, Blueprint Path and turning its Auto Sync on
 * are an Admin's for this caller: a confirmed non-Admin (not `can_manage`, the
 * fresh relation bex-api checks), and a Blueprint that manages a resource in a
 * protected environment. An unread capability or placement disables nothing,
 * and bex-api refuses a raced save with the same reason.
 */
export function useBlueprintSourceAdminOnly(blueprint: BlueprintView): boolean {
  const { loaded, canManage } = useCapabilities();
  const restricted = loaded && !canManage;
  const { placement } = useWorkspacePlacement();
  return useMemo(
    () =>
      restricted &&
      placement !== null &&
      managesProtectedResource(
        blueprint.resources,
        placement.environments,
        placement.envGroupServiceLinks,
      ),
    [restricted, placement, blueprint.resources],
  );
}
