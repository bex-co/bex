import { useRouter } from "@tanstack/react-router";
import {
  Check,
  FolderInput,
  FolderKanban,
  FolderOpen,
  Loader2,
  LockKeyhole,
  RotateCw,
  Users,
} from "lucide-react";
import { toast } from "sonner";
import {
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuPortal,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
} from "@/common/components/ui/dropdown-menu";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { MovedToast } from "@/features/environments/components/moved-toast";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { useMoveServices } from "@/features/environments/hooks/use-move-services";
import { useProtectedPlacement } from "@/features/environments/hooks/use-protected-placement";
import { useWorkspacePlacement } from "@/features/environments/hooks/use-workspace-placement";
import { rowEnvironment } from "@/features/environments/lib/move-candidates";
import { protectedEnvironment } from "@/features/environments/lib/placement";
import type { WorkspacePlacement } from "@/features/environments/lib/workspace-placement";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import { useUngroupResources } from "@/features/projects/hooks/use-ungroup-resources";
import { useMoveDisabled } from "@/features/projects/lib/move-disabled";
import {
  resourceSelectionKey,
  type ResourceRow,
} from "@/features/projects/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";

type Project = Pick<ProjectView, "id" | "name">;

export interface MoveResourceMenuProps {
  /** The service, Postgres or Key Value the row shows. */
  row: ResourceRow;
  disabled?: boolean;
  /**
   * Intercepts a move before it writes (w4/m238): the host decides whether
   * the move may proceed at once or must be confirmed first, and calls
   * `proceed` to run it. `destination` is the environment chosen, or null for
   * the workspace. Hosted by the row-actions component because choosing an
   * item unmounts this menu, and a dialog owned here would go with it.
   * Datastore hosts omit it: datastores never link groups.
   */
  onMoveRequested?: (
    destination: EnvironmentView | null,
    proceed: () => void,
  ) => void;
}

/**
 * Render's row menu Move (`OverflowMove`, w1/m764): the workspace when the
 * resource is in a project, then each project with its environments in the
 * project's order. Choosing an environment moves the resource into it with
 * Move Services' write, and the workspace ungroups it, so a project resource
 * is always in one of its environments. Nothing here writes a project's own
 * member list to add one.
 *
 * Shared by the service, Postgres and Key Value row menus. Renders nothing
 * while the workspace has no project, or in a list whose rows are not moved
 * from it (`MoveDisabledContext`, a Blueprint's Resources page).
 */
export function MoveResourceMenu(props: MoveResourceMenuProps) {
  if (useMoveDisabled()) return null;
  return <MoveSubmenu {...props} />;
}

function MoveSubmenu({
  row,
  disabled,
  onMoveRequested,
}: MoveResourceMenuProps) {
  const { t } = useTranslations();
  const { placement, error, refetch } = useWorkspacePlacement("cache-first");
  const capabilities = useCapabilities();
  const protectedPlacement = useProtectedPlacement();
  if (placement?.projects.length === 0) return null;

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

  return (
    <DropdownMenuSub>
      <DropdownMenuSubTrigger disabled={disabled}>
        <FolderInput />
        {t("projects.moveToProject")}
      </DropdownMenuSubTrigger>
      <DropdownMenuPortal>
        <DropdownMenuSubContent className={SUB_CONTENT_CLASS}>
          {placement ? (
            <MoveTargets
              row={row}
              placement={placement}
              current={current}
              protectedPlacement={protectedPlacement}
              onMoveRequested={onMoveRequested}
            />
          ) : error ? (
            <>
              <DropdownMenuItem disabled>
                {t("projects.moveMenuUnavailable")}
              </DropdownMenuItem>
              <DropdownMenuItem
                onSelect={(event) => {
                  // Keep the menu open for the answer.
                  event.preventDefault();
                  void refetch().catch(() => undefined);
                }}
              >
                <RotateCw />
                {t("common.tryAgain")}
              </DropdownMenuItem>
            </>
          ) : (
            <DropdownMenuItem disabled>
              <Loader2 className="animate-spin" />
              {t("projects.moveMenuLoading")}
            </DropdownMenuItem>
          )}
        </DropdownMenuSubContent>
      </DropdownMenuPortal>
    </DropdownMenuSub>
  );
}

/**
 * A long list scrolls inside the space Radix reports, and a submenu is no
 * wider than the room on the side it opens to: on a phone the projects list
 * opens to the left of the row menu, where long names would push it past the
 * screen's edge (w1/m764 t006). Names truncate, with the full name in their
 * title.
 */
const SUB_CONTENT_CLASS =
  "max-h-[min(20rem,var(--radix-dropdown-menu-content-available-height))] max-w-[min(18rem,var(--radix-dropdown-menu-content-available-width))] overflow-y-auto";

const LABEL_CLASS = "text-xs font-normal text-muted-foreground";

function MoveTargets({
  row,
  placement,
  current,
  protectedPlacement,
  onMoveRequested,
}: Pick<MoveResourceMenuProps, "row" | "onMoveRequested"> & {
  placement: WorkspacePlacement;
  /** The environment the resource is in now. */
  current: EnvironmentView | undefined;
  protectedPlacement: ReturnType<typeof useProtectedPlacement>;
}) {
  const { t } = useTranslations();
  const { currentWorkspace } = useWorkspace();
  const moveInto = useMoveInto();
  const { ungroup } = useUngroupResources();
  const currentProject = current
    ? placement.projects.find((project) => project.id === current.projectId)
    : undefined;

  const request = (
    destination: EnvironmentView | null,
    run: () => Promise<unknown>,
  ) => {
    const proceed = () => void run();
    if (onMoveRequested) onMoveRequested(destination, proceed);
    else proceed();
  };

  return (
    <>
      {currentProject ? (
        <>
          {/* Render's workspace item, which ungroups the resource. */}
          <DropdownMenuItem
            onSelect={() => request(null, () => ungroup(currentProject, [row]))}
          >
            <Users />
            <span className="truncate">
              {currentWorkspace?.name ?? t("projects.removeFromProject")}
            </span>
          </DropdownMenuItem>
          <DropdownMenuSeparator />
        </>
      ) : null}
      <DropdownMenuLabel className={LABEL_CLASS}>
        {t("projects.moveMenuProjects")}
      </DropdownMenuLabel>
      {placement.projects.map((project) => {
        const environments = placement.environments.filter(
          (environment) => environment.projectId === project.id,
        );
        return (
          <DropdownMenuSub key={project.id}>
            <DropdownMenuSubTrigger>
              <FolderKanban />
              <span className="truncate" title={project.name}>
                {project.name}
              </span>
            </DropdownMenuSubTrigger>
            <DropdownMenuPortal>
              <DropdownMenuSubContent className={SUB_CONTENT_CLASS}>
                <DropdownMenuLabel className={LABEL_CLASS}>
                  {t("projects.moveMenuEnvironments")}
                </DropdownMenuLabel>
                {environments.length === 0 ? (
                  <DropdownMenuItem disabled>
                    {t("projects.moveMenuNoEnvironments")}
                  </DropdownMenuItem>
                ) : null}
                {environments.map((environment) => {
                  const locked = protectedEnvironment(environment);
                  const label = (
                    <>
                      <FolderOpen />
                      <span className="truncate" title={environment.name}>
                        {environment.name}
                      </span>
                      {locked ? <LockKeyhole className="ml-auto" /> : null}
                    </>
                  );
                  if (environment.id === current?.id) {
                    return (
                      <DropdownMenuItem key={environment.id} disabled>
                        {label}
                        <Check className={locked ? undefined : "ml-auto"} />
                      </DropdownMenuItem>
                    );
                  }
                  if (protectedPlacement.restricts(environment)) {
                    return (
                      <PermissionMenuItem
                        key={environment.id}
                        permissionReason={protectedPlacement.reason}
                      >
                        {label}
                      </PermissionMenuItem>
                    );
                  }
                  return (
                    <DropdownMenuItem
                      key={environment.id}
                      onSelect={() =>
                        request(environment, () =>
                          moveInto(row, environment, project),
                        )
                      }
                    >
                      {label}
                    </DropdownMenuItem>
                  );
                })}
              </DropdownMenuSubContent>
            </DropdownMenuPortal>
          </DropdownMenuSub>
        );
      })}
    </>
  );
}

/**
 * A row's move into an environment. Choosing an item unmounts the menu, so
 * what follows the write goes through the client, the router and the
 * toaster, which outlive it.
 */
function useMoveInto() {
  const { t } = useTranslations();
  const router = useRouter();
  const move = useMoveServices();

  return async (
    row: ResourceRow,
    environment: EnvironmentView,
    project: Project,
  ) => {
    const key = resourceSelectionKey(row);
    let refusal: string | undefined;
    try {
      refusal = (await move(environment.id, [{ key, row }])).refused.get(key);
    } catch (error) {
      // Only the read before the write throws: nothing was written.
      toast.error(
        mutationErrorMessage(error, t("environments.moveFailed", { count: 1 })),
      );
      return;
    }
    // Project Settings counts a project's resources from its loader.
    void router.invalidate().catch(() => undefined);
    if (refusal !== undefined) {
      toast.error(refusal);
      return;
    }
    toast.success(
      <MovedToast rows={[row]} project={project} environment={environment} />,
    );
  };
}
