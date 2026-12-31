import { useState } from "react";
import { FolderInput } from "lucide-react";
import {
  DropdownMenuPortal,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
} from "@/common/components/ui/dropdown-menu";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useProtectedPlacement } from "@/features/environments/hooks/use-protected-placement";
import { useWorkspacePlacement } from "@/features/environments/hooks/use-workspace-placement";
import { rowEnvironment } from "@/features/environments/lib/move-candidates";
import { OverflowMovePanel } from "@/features/projects/components/overflow-move-panel";
import {
  useRowMove,
  type RowMove,
} from "@/features/projects/hooks/use-row-move";
import { useMoveDisabled } from "@/features/projects/lib/move-disabled";
import type { ResourceRow } from "@/features/projects/types";

export interface MoveResourceMenuProps {
  /** The service, Postgres or Key Value the row shows. */
  row: ResourceRow;
  disabled?: boolean;
  /**
   * Optional parent-owned controller so inline Create Project / Create
   * Environment / Build Source confirmation modals stay mounted outside the
   * row menu after the dropdown closes.
   */
  controller?: RowMove;
}

/**
 * Render's row menu Move (`OverflowMove`, w2/m814): opens the shared two-step
 * `OverflowMovePanel` beside the row menu rather than nested instant-move
 * submenus. Shared by the service, Postgres and Key Value row menus. Omitted
 * in lists whose rows are not moved from it (`MoveDisabledContext`, a
 * Blueprint's Resources page).
 */
export function MoveResourceMenu(props: MoveResourceMenuProps) {
  if (useMoveDisabled()) return null;
  if (props.controller) {
    return <MoveSubmenu {...props} controller={props.controller} />;
  }
  return <MoveSubmenuStandalone {...props} />;
}

function MoveSubmenuStandalone(
  props: Omit<MoveResourceMenuProps, "controller">,
) {
  const controller = useRowMove(props.row);
  return (
    <>
      <MoveSubmenu {...props} controller={controller} />
      {controller.modals}
    </>
  );
}

const SUB_CONTENT_CLASS =
  "max-h-[min(26rem,var(--radix-dropdown-menu-content-available-height))] max-w-[min(18rem,var(--radix-dropdown-menu-content-available-width))] overflow-hidden p-0";

function MoveSubmenu({
  row,
  disabled,
  controller,
}: Omit<MoveResourceMenuProps, "controller"> & {
  controller: RowMove;
}) {
  const { t } = useTranslations();
  const { placement } = useWorkspacePlacement("cache-first");
  const capabilities = useCapabilities();
  const protectedPlacement = useProtectedPlacement();
  const [subOpen, setSubOpen] = useState(false);

  const current = placement
    ? rowEnvironment(placement.environments)(row)
    : undefined;
  // bex-api gates placement on can_create, and Render disables Move without
  // moveEnvironmentResources; a non-Admin may not take a resource out of a
  // protected environment either (w3/m281).
  const createReasonKey = capabilities.reasonKey("can_create");
  const reason = createReasonKey
    ? t(createReasonKey)
    : protectedPlacement.restricts(current)
      ? protectedPlacement.reason
      : undefined;
  if (reason) {
    return (
      <PermissionMenuItem permissionReason={reason}>
        <FolderInput />
        {t("projects.moveToProject")}
      </PermissionMenuItem>
    );
  }

  function closeAll() {
    setSubOpen(false);
    controller.closePanel();
  }

  return (
    <DropdownMenuSub open={subOpen} onOpenChange={setSubOpen}>
      <DropdownMenuSubTrigger
        aria-haspopup="dialog"
        disabled={disabled || controller.busy}
      >
        <FolderInput />
        {t("projects.moveToProject")}
      </DropdownMenuSubTrigger>
      <DropdownMenuPortal>
        {/* A dialog, as the popover of the selection toolbar's Move is: the
            panel's buttons are no menu items (w3-routine/352). */}
        <DropdownMenuSubContent
          role="dialog"
          aria-orientation={undefined}
          className={SUB_CONTENT_CLASS}
          onClickCapture={controller.onPress}
        >
          {subOpen ? (
            <OverflowMovePanel
              rows={[row]}
              currentEnvironmentId={current?.id}
              busy={controller.busy}
              onClose={closeAll}
              onMoveToEnvironment={(environment, project) => {
                setSubOpen(false);
                return controller.moveToEnvironment(environment, project, [
                  row,
                ]);
              }}
              onUngroup={(project) => {
                setSubOpen(false);
                return controller.ungroup(project, [row]);
              }}
              onCreateProject={() => {
                setSubOpen(false);
                controller.openCreateProject([row]);
              }}
              onCreateEnvironment={(project) => {
                setSubOpen(false);
                controller.openCreateEnvironment(project, [row]);
              }}
            />
          ) : null}
        </DropdownMenuSubContent>
      </DropdownMenuPortal>
    </DropdownMenuSub>
  );
}
