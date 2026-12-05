import { useState } from "react";
import { Layers, Loader2, Pause, Play, Users } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useProtectedPlacement } from "@/features/environments/hooks/use-protected-placement";
import { StrandedGroupsConfirmDialog } from "@/features/environments/components/stranded-groups-confirm-dialog";
import { BulkLifecycleDialog } from "@/features/projects/components/bulk-lifecycle-dialog";
import { useOpenGenerateBlueprint } from "@/features/blueprints/hooks/use-open-generate-blueprint";
import { exportableResources } from "@/features/blueprints/lib/blueprint-export";
import { WORKSPACE_SCOPE } from "@/features/env-groups/lib/scope";
import {
  useBulkMove,
  type BulkMoveTarget,
} from "@/features/projects/hooks/use-bulk-move";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import type { ResourceSelection } from "@/features/projects/hooks/use-resource-selection";
import { useMoveDisabled } from "@/features/projects/lib/move-disabled";
import { useWorkspace } from "@/features/workspaces/context";
import {
  bulkLifecycleReason,
  lifecycleTargets,
  targetsFor,
  type BulkLifecycleAction,
  type LifecycleTarget,
} from "@/features/projects/lib/bulk-lifecycle";

export interface BulkResourceToolbarProps {
  selection: ResourceSelection;
  /** The environments the selection may move into; none in a list whose
   *  rows are not moved from it (`MoveDisabledContext`). */
  moveTargets?: BulkMoveTarget[];
  /** On a project's page, the project: Move to the workspace takes the
   *  selection out of it. */
  ungroupFrom?: Pick<ProjectView, "id" | "name">;
  /** Why Move is unavailable for this list as a whole, or undefined. */
  moveReason?: string;
  /** The list is a protected environment's: lifecycle actions are Admins'. */
  protectedEnvironment?: boolean;
}

/**
 * The selection toolbar of a resource list (w4/m550), shared by a project
 * environment's card and the Overview's ungrouped list: the selection count,
 * Move, Generate Blueprint (w3/m681), and Render's Resume and Suspend. On a
 * project's page, Move also offers the workspace, as Render's does, which
 * takes the selection out of the project (w1/m685). Resume
 * shows while a selected resource is suspended by a user (w5/m776) and
 * Suspend while one is running, both in a mixed selection, as on Render; a
 * refusal disables the
 * action with its reason rather than dropping rows
 * (docs/render-artifacts/service-list-bulk-actions.md). Generate Blueprint
 * shows while a resource it can export is selected and opens the Create
 * Blueprint page with those. A Blueprint's Resources page has no Move, as
 * Render's `disableMove` (w3/m680).
 */
export function BulkResourceToolbar({
  selection,
  moveTargets = NO_MOVE_TARGETS,
  ungroupFrom,
  moveReason,
  protectedEnvironment = false,
}: BulkResourceToolbarProps) {
  const { t } = useTranslations();
  const moveDisabled = useMoveDisabled();
  const { currentWorkspace } = useWorkspace();
  const capabilities = useCapabilities();
  const placement = useProtectedPlacement();
  const bulkMove = useBulkMove(
    selection,
    moveTargets.map((target) => target.environment),
    ungroupFrom,
  );
  const [moveTargetId, setMoveTargetId] = useState("");
  const [lifecycle, setLifecycle] = useState<{
    action: BulkLifecycleAction;
    targets: LifecycleTarget[];
  } | null>(null);
  const moving = bulkMove.movingTo(moveTargetId);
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
      {/* As tall as Resume and Suspend, so where no Move picker holds the
          row open their appearing does not push the table down. */}
      <div
        className="flex min-h-8 flex-wrap items-center gap-2"
        aria-live="polite"
      >
        <span className="text-sm text-muted-foreground">
          {t("projects.selectedCount", { count })}
        </span>
        {moveDisabled ? null : (
          <>
            <Select value={moveTargetId} onValueChange={setMoveTargetId}>
              <SelectTrigger
                className="w-48"
                aria-label={t("projects.moveTargetLabel")}
                disabled={
                  (moveTargets.length === 0 && !ungroupFrom) ||
                  moving ||
                  moveBlocked !== undefined
                }
              >
                <SelectValue
                  placeholder={t("projects.moveTargetPlaceholder")}
                />
              </SelectTrigger>
              <SelectContent>
                {ungroupFrom ? (
                  <>
                    <SelectItem value={WORKSPACE_SCOPE}>
                      <Users aria-hidden />
                      {currentWorkspace?.name}
                    </SelectItem>
                    {moveTargets.length > 0 ? <SelectSeparator /> : null}
                  </>
                ) : null}
                {moveTargets.map(({ environment, label }) =>
                  placement.restricts(environment) ? (
                    <SelectItem
                      key={environment.id}
                      value={environment.id}
                      disabled
                    >
                      {t("environments.protectedOptionAdminOnly", {
                        environment: label,
                      })}
                    </SelectItem>
                  ) : (
                    <SelectItem key={environment.id} value={environment.id}>
                      {label}
                    </SelectItem>
                  ),
                )}
              </SelectContent>
            </Select>
            <PermissionTooltip reason={moveBlocked}>
              <Button
                variant="outline"
                size="sm"
                disabled={
                  count === 0 ||
                  !moveTargetId ||
                  moving ||
                  moveBlocked !== undefined
                }
                onClick={() => void bulkMove.move(moveTargetId)}
              >
                {moving ? <Loader2 className="animate-spin" /> : null}
                {t("projects.moveSelected")}
              </Button>
            </PermissionTooltip>
          </>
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

      <StrandedGroupsConfirmDialog
        open={bulkMove.strandedPrompt != null}
        onOpenChange={(next) => {
          if (!next) bulkMove.dismissStranded();
        }}
        items={bulkMove.strandedPrompt?.items ?? []}
        onConfirm={bulkMove.confirmStranded}
      />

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

const NO_MOVE_TARGETS: BulkMoveTarget[] = [];
