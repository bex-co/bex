import { useState } from "react";
import { FolderInput, Layers, Loader2, Pause, Play } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/common/components/ui/popover";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { BulkLifecycleDialog } from "@/features/projects/components/bulk-lifecycle-dialog";
import { OverflowMovePanel } from "@/features/projects/components/overflow-move-panel";
import { useOpenGenerateBlueprint } from "@/features/blueprints/hooks/use-open-generate-blueprint";
import { exportableResources } from "@/features/blueprints/lib/blueprint-export";
import { useBulkMove } from "@/features/projects/hooks/use-bulk-move";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import type { ResourceSelection } from "@/features/projects/hooks/use-resource-selection";
import { useMoveDisabled } from "@/features/projects/lib/move-disabled";
import {
  bulkLifecycleReason,
  lifecycleTargets,
  targetsFor,
  type BulkLifecycleAction,
  type LifecycleTarget,
} from "@/features/projects/lib/bulk-lifecycle";

export interface BulkResourceToolbarProps {
  selection: ResourceSelection;
  /** On a project's page, the project: Move to the workspace takes the
   *  selection out of it. */
  ungroupFrom?: Pick<ProjectView, "id" | "name">;
  /** Current environment id on an environment section (omitted from Move targets). */
  currentEnvironmentId?: string;
  /** Why Move is unavailable for this list as a whole, or undefined. */
  moveReason?: string;
  /** The list is a protected environment's: lifecycle actions are Admins'. */
  protectedEnvironment?: boolean;
}

/**
 * The selection toolbar of a resource list (w4/m550, updated for Render's
 * `OverflowMove` in w2/m814): the selection count, Move (opening the shared
 * two-step `OverflowMovePanel` across all workspace projects/environments with
 * inline Create new project / Create new environment), Generate Blueprint
 * (w3/m681), and Render's Resume and Suspend. A Blueprint's Resources page
 * has no Move, as Render's `disableMove` (w3/m680).
 */
export function BulkResourceToolbar({
  selection,
  ungroupFrom,
  currentEnvironmentId,
  moveReason,
  protectedEnvironment = false,
}: BulkResourceToolbarProps) {
  const { t } = useTranslations();
  const moveDisabled = useMoveDisabled();
  const capabilities = useCapabilities();
  const [lifecycle, setLifecycle] = useState<{
    action: BulkLifecycleAction;
    targets: LifecycleTarget[];
  } | null>(null);
  const count = selection.selected.size;
  // bex-api gates placement on can_create, and Render disables Move without
  // moveResource: a Viewer reads the role's reason, never a 403 after a click.
  const createReasonKey = capabilities.reasonKey("can_create");
  const moveBlocked =
    (createReasonKey ? t(createReasonKey) : undefined) ?? moveReason;

  const generate = useOpenGenerateBlueprint();
  const toExport = exportableResources(selection.selectedRows);

  const lifecycleSelection = lifecycleTargets(selection.selectedRows);
  const toResume = targetsFor("resume", lifecycleSelection);
  const toSuspend = targetsFor("suspend", lifecycleSelection);
  const lifecycleReason = bulkLifecycleReason(
    capabilities,
    protectedEnvironment,
    t,
  );

  function lifecycleButton(action: BulkLifecycleAction) {
    const targets = action === "suspend" ? toSuspend : toResume;
    if (targets.length === 0) return null;
    const Icon = action === "suspend" ? Pause : Play;
    return (
      <PermissionTooltip reason={lifecycleReason}>
        <Button
          variant="ghost"
          size="sm"
          className={action === "suspend" ? "text-destructive" : undefined}
          disabled={lifecycleReason !== undefined || lifecycle !== null}
          onClick={() => setLifecycle({ action, targets })}
        >
          <Icon />
          {t(
            action === "suspend"
              ? "projects.bulkSuspend"
              : "projects.bulkResume",
          )}
        </Button>
      </PermissionTooltip>
    );
  }

  return (
    <>
      {/* As tall as Resume and Suspend, so where no Move button holds the
          row open their appearing does not push the table down. */}
      <div
        className="flex min-h-8 flex-wrap items-center gap-2"
        aria-live="polite"
      >
        <span className="text-sm text-muted-foreground">
          {t("projects.selectedCount", { count })}
        </span>
        {moveDisabled ? null : (
          <BulkMoveControl
            selection={selection}
            ungroupFrom={ungroupFrom}
            currentEnvironmentId={currentEnvironmentId}
            moveBlocked={moveBlocked}
          />
        )}
        {toExport.length > 0 ? (
          <PermissionTooltip reason={generate.reason}>
            <Button
              variant="ghost"
              size="sm"
              disabled={generate.reason !== undefined || lifecycle !== null}
              onClick={() =>
                generate.open({ resources: toExport, source: "action bar" })
              }
            >
              <Layers />
              {t("blueprints.generateButton")}
            </Button>
          </PermissionTooltip>
        ) : null}
        {lifecycleButton("resume")}
        {lifecycleButton("suspend")}
      </div>

      {lifecycle ? (
        <BulkLifecycleDialog
          action={lifecycle.action}
          targets={lifecycle.targets}
          protectedEnvironment={protectedEnvironment}
          onClose={(succeeded) => {
            // Render clears a selection that all changed; a row that failed
            // stays selected, so its retry is one click (w4/m550 DoD).
            selection.deselect(succeeded);
            setLifecycle(null);
          }}
        />
      ) : null}
    </>
  );
}

function BulkMoveControl({
  selection,
  ungroupFrom,
  currentEnvironmentId,
  moveBlocked,
}: {
  selection: ResourceSelection;
  ungroupFrom?: Pick<ProjectView, "id" | "name">;
  currentEnvironmentId?: string;
  moveBlocked?: string;
}) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const bulkMove = useBulkMove(selection, {
    onClosePanel: () => setOpen(false),
  });
  const count = selection.selected.size;
  const rows = selection.selectedRows;

  if (moveBlocked !== undefined) {
    return (
      <PermissionTooltip reason={moveBlocked}>
        <Button variant="outline" size="sm" disabled>
          <FolderInput />
          {t("projects.moveSelected")}
        </Button>
      </PermissionTooltip>
    );
  }

  return (
    <>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <Button
            variant="outline"
            size="sm"
            disabled={count === 0 || bulkMove.busy}
          >
            {bulkMove.busy ? (
              <Loader2 className="animate-spin" />
            ) : (
              <FolderInput />
            )}
            {t("projects.moveSelected")}
          </Button>
        </PopoverTrigger>
        <PopoverContent
          align="start"
          aria-label={t("projects.moveToProject")}
          className="w-auto max-w-[min(18rem,var(--radix-popover-content-available-width))] overflow-hidden p-0"
          // Radix would focus Close while the projects are read. The panel
          // hands the focus on to its first row once they are.
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            (event.currentTarget as HTMLElement).focus();
          }}
        >
          {open ? (
            <OverflowMovePanel
              rows={rows}
              ungroupFrom={ungroupFrom}
              currentEnvironmentId={currentEnvironmentId}
              busy={bulkMove.busy}
              onClose={() => setOpen(false)}
              onMoveToEnvironment={(environment, project) =>
                bulkMove.moveToEnvironment(environment, project, rows)
              }
              onUngroup={(project) => bulkMove.ungroup(project, rows)}
              onCreateProject={() => bulkMove.openCreateProject(rows)}
              onCreateEnvironment={(project) =>
                bulkMove.openCreateEnvironment(project, rows)
              }
            />
          ) : null}
        </PopoverContent>
      </Popover>
      {bulkMove.modals}
    </>
  );
}
