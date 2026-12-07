import { useState, type KeyboardEvent } from "react";
import {
  Check,
  ChevronLeft,
  ChevronRight,
  FolderKanban,
  FolderOpen,
  Loader2,
  LockKeyhole,
  Plus,
  RotateCw,
  Users,
} from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Separator } from "@/common/components/ui/separator";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { useProtectedPlacement } from "@/features/environments/hooks/use-protected-placement";
import {
  useWorkspacePlacement,
  type UseWorkspacePlacementResult,
} from "@/features/environments/hooks/use-workspace-placement";
import { inEnvironment } from "@/features/environments/lib/link-id";
import { rowEnvironment } from "@/features/environments/lib/move-candidates";
import { protectedEnvironment } from "@/features/environments/lib/placement";
import type { WorkspacePlacement } from "@/features/environments/lib/workspace-placement";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import type { ResourceRow } from "@/features/projects/types";
import { UpgradePlanLink } from "@/features/workspaces/components/upgrade-plan-link";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  environmentsPerProjectLimit,
  projectsPerWorkspaceLimit,
} from "@/features/workspaces/types";

type ProjectRef = Pick<ProjectView, "id" | "name">;

type MoveStep =
  | { kind: "projects" }
  | { kind: "environments"; projectId: string };

type MoveSelection =
  | { kind: "workspace" }
  | {
      kind: "environment";
      project: ProjectRef;
      environment: EnvironmentView;
    };

export interface OverflowMovePanelProps {
  /** One row (row menu) or many rows (bulk selection toolbar). */
  rows: readonly ResourceRow[];
  /**
   * When on a project page (or known project for the selection), offers the
   * workspace ungroup row above Projects. Omitted on Overview's ungrouped list.
   */
  ungroupFrom?: ProjectRef;
  /**
   * Explicit environment id to omit from its project's environment list. When
   * omitted, derived automatically if every row in `rows` sits in the same
   * environment.
   */
  currentEnvironmentId?: string | null;
  /** Optional placement override (defaults to `useWorkspacePlacement("cache-and-network")`). */
  placementState?: UseWorkspacePlacementResult;
  /** Optional plan-limit overrides (default to the current workspace's plan limits). */
  projectLimit?: number | null;
  environmentLimit?: number | null;
  /** True while a move write is in flight. */
  busy?: boolean;
  onClose: () => void;
  onMoveToEnvironment: (
    environment: EnvironmentView,
    project: ProjectRef,
  ) => void | Promise<void>;
  onUngroup: (project: ProjectRef | undefined) => void | Promise<void>;
  onCreateProject: () => void;
  onCreateEnvironment: (project: ProjectRef) => void;
}

const ITEM_CLASS =
  "flex w-full cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-left text-sm outline-hidden select-none hover:bg-accent hover:text-accent-foreground focus-visible:bg-accent focus-visible:text-accent-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset [&_svg]:shrink-0";

const DISABLED_ITEM_CLASS =
  "flex w-full cursor-not-allowed items-center gap-2 rounded-sm px-2 py-1.5 text-left text-sm text-muted-foreground opacity-60 outline-hidden select-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset [&_svg]:shrink-0";

/**
 * Render's two-step `OverflowMove` panel (`docs/render-artifacts/project-environments.md#for-w1m764-the-row-menus-move`,
 * w2/m814), shared by row-level `MoveResourceMenu` and the selection toolbar's
 * bulk Move popover:
 * - Step 1 (`Projects`): optional workspace ungroup row (`No project` when
 *   workspace name is unknown) → `Projects` heading → `Create new project`
 *   (or disabled plan-limit upsell) → workspace projects with `›`.
 * - Step 2 (`Environments`): `‹ <project>` back row → `Environments` heading →
 *   `Create new environment` (or disabled plan-limit upsell) → project's
 *   environments in project order, omitting the current environment, with
 *   protected lock icon and non-Admin permission tooltips.
 * - Footer: `Close` and `Move service` / `Move N services`, disabled until a
 *   target is explicitly selected.
 */
export function OverflowMovePanel(props: OverflowMovePanelProps) {
  if (props.placementState) {
    return (
      <OverflowMovePanelBody {...props} placementState={props.placementState} />
    );
  }
  return <OverflowMovePanelWithQuery {...props} />;
}

function OverflowMovePanelWithQuery(
  props: Omit<OverflowMovePanelProps, "placementState">,
) {
  const placementState = useWorkspacePlacement("cache-and-network");
  return <OverflowMovePanelBody {...props} placementState={placementState} />;
}

function OverflowMovePanelBody({
  rows,
  ungroupFrom,
  currentEnvironmentId,
  placementState,
  projectLimit: projectLimitProp,
  environmentLimit: environmentLimitProp,
  busy = false,
  onClose,
  onMoveToEnvironment,
  onUngroup,
  onCreateProject,
  onCreateEnvironment,
}: Omit<OverflowMovePanelProps, "placementState"> & {
  placementState: UseWorkspacePlacementResult;
}) {
  const { t } = useTranslations();
  const { currentWorkspace } = useWorkspace();
  const protectedPlacement = useProtectedPlacement();
  const { placement, error, refetch } = placementState;

  const [step, setStep] = useState<MoveStep>({ kind: "projects" });
  const [selection, setSelection] = useState<MoveSelection | null>(null);

  const resolvedProjectLimit =
    projectLimitProp !== undefined
      ? projectLimitProp
      : projectsPerWorkspaceLimit(currentWorkspace?.plan);
  const resolvedEnvLimit =
    environmentLimitProp !== undefined
      ? environmentLimitProp
      : environmentsPerProjectLimit(currentWorkspace?.plan);

  const activeProject =
    step.kind === "environments" && placement
      ? placement.projects.find((project) => project.id === step.projectId)
      : undefined;

  const omittedEnvId = resolveOmittedEnvironmentId(
    placement,
    rows,
    currentEnvironmentId,
  );
  const effectiveUngroupProject = resolveUngroupProject(
    placement,
    rows,
    ungroupFrom,
  );

  const workspaceLabel =
    currentWorkspace?.name?.trim() || t("projects.moveMenuNoProject");

  async function handleConfirmMove() {
    if (!selection || busy) return;
    if (selection.kind === "workspace") {
      await onUngroup(effectiveUngroupProject);
      return;
    }
    await onMoveToEnvironment(selection.environment, selection.project);
  }

  return (
    <div
      data-slot="overflow-move-panel"
      className="flex w-[min(18rem,calc(100vw-2rem))] max-w-full flex-col overflow-hidden"
    >
      <div className="max-h-64 overflow-y-auto p-1">
        {placement === null ? (
          error ? (
            <div className="space-y-2 p-2 text-sm">
              <p className="text-muted-foreground">
                {t("projects.moveMenuUnavailable")}
              </p>
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="w-full"
                onClick={() => void refetch().catch(() => undefined)}
              >
                <RotateCw />
                {t("common.tryAgain")}
              </Button>
            </div>
          ) : (
            <div
              role="status"
              className="flex items-center justify-center gap-2 px-3 py-6 text-sm text-muted-foreground"
            >
              <Loader2 className="size-4 animate-spin" aria-hidden="true" />
              <span>{t("projects.moveMenuLoading")}</span>
            </div>
          )
        ) : activeProject ? (
          <EnvironmentsStep
            project={activeProject}
            placement={placement}
            omittedEnvId={omittedEnvId}
            environmentLimit={resolvedEnvLimit}
            selection={selection}
            protectedPlacement={protectedPlacement}
            onBack={() => {
              setSelection(null);
              setStep({ kind: "projects" });
            }}
            onSelectEnvironment={(environment) =>
              setSelection({
                kind: "environment",
                project: activeProject,
                environment,
              })
            }
            onCreateEnvironment={() => onCreateEnvironment(activeProject)}
            onClose={onClose}
          />
        ) : (
          <ProjectsStep
            placement={placement}
            showUngroup={effectiveUngroupProject !== undefined}
            workspaceLabel={workspaceLabel}
            projectLimit={resolvedProjectLimit}
            selection={selection}
            onSelectWorkspace={() => setSelection({ kind: "workspace" })}
            onOpenProject={(projectId) => {
              setSelection(null);
              setStep({ kind: "environments", projectId });
            }}
            onCreateProject={onCreateProject}
            onClose={onClose}
          />
        )}
      </div>

      <div className="flex items-center justify-end gap-2 border-t px-2.5 py-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={busy}
          onClick={onClose}
        >
          {t("common.close")}
        </Button>
        <Button
          type="button"
          size="sm"
          disabled={!selection || busy}
          onClick={() => void handleConfirmMove()}
        >
          {busy ? <Loader2 className="animate-spin" /> : null}
          {t("projects.moveService", { count: Math.max(1, rows.length) })}
        </Button>
      </div>
    </div>
  );
}

function ProjectsStep({
  placement,
  showUngroup,
  workspaceLabel,
  projectLimit,
  selection,
  onSelectWorkspace,
  onOpenProject,
  onCreateProject,
  onClose,
}: {
  placement: WorkspacePlacement;
  showUngroup: boolean;
  workspaceLabel: string;
  projectLimit: number | null;
  selection: MoveSelection | null;
  onSelectWorkspace: () => void;
  onOpenProject: (projectId: string) => void;
  onCreateProject: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const projectCapped =
    projectLimit !== null && placement.projects.length >= projectLimit;
  const workspaceSelected = selection?.kind === "workspace";

  return (
    <div className="space-y-0.5">
      {showUngroup ? (
        <>
          <button
            type="button"
            aria-pressed={workspaceSelected}
            className={cn(
              ITEM_CLASS,
              workspaceSelected && "bg-accent text-accent-foreground",
            )}
            onClick={onSelectWorkspace}
          >
            <Users className="size-4 text-muted-foreground" aria-hidden="true" />
            <span className="truncate" title={workspaceLabel}>
              {workspaceLabel}
            </span>
            {workspaceSelected ? (
              <Check className="ml-auto size-4" aria-hidden="true" />
            ) : null}
          </button>
          <Separator className="my-1" />
        </>
      ) : null}

      <p className="px-2 py-1 text-xs font-normal text-muted-foreground">
        {t("projects.moveMenuProjects")}
      </p>

      {projectCapped ? (
        <PlanLimitUpsellRow
          title={t("projects.projectLimitReached")}
          description={t("projects.projectLimitDescription", {
            limit: projectLimit,
          })}
          onUpgradeClick={onClose}
        />
      ) : (
        <button type="button" className={ITEM_CLASS} onClick={onCreateProject}>
          <Plus className="size-4 text-muted-foreground" aria-hidden="true" />
          <span className="truncate">{t("projects.createNewProject")}</span>
        </button>
      )}

      {placement.projects.map((project) => (
        <button
          key={project.id}
          type="button"
          className={ITEM_CLASS}
          onClick={() => onOpenProject(project.id)}
        >
          <FolderKanban
            className="size-4 text-muted-foreground"
            aria-hidden="true"
          />
          <span className="truncate" title={project.name}>
            {project.name}
          </span>
          <ChevronRight
            className="ml-auto size-4 text-muted-foreground"
            aria-hidden="true"
          />
        </button>
      ))}
    </div>
  );
}

function EnvironmentsStep({
  project,
  placement,
  omittedEnvId,
  environmentLimit,
  selection,
  protectedPlacement,
  onBack,
  onSelectEnvironment,
  onCreateEnvironment,
  onClose,
}: {
  project: ProjectRef;
  placement: WorkspacePlacement;
  omittedEnvId: string | undefined;
  environmentLimit: number | null;
  selection: MoveSelection | null;
  protectedPlacement: ReturnType<typeof useProtectedPlacement>;
  onBack: () => void;
  onSelectEnvironment: (environment: EnvironmentView) => void;
  onCreateEnvironment: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const allProjectEnvs = placement.environments.filter(
    (environment) => environment.projectId === project.id,
  );
  const visibleEnvs = omittedEnvId
    ? allProjectEnvs.filter(
        (environment) => !inEnvironment(environment.id, omittedEnvId),
      )
    : allProjectEnvs;
  const environmentCapped =
    environmentLimit !== null && allProjectEnvs.length >= environmentLimit;

  function handleStepBackKeyDown(event: KeyboardEvent<HTMLButtonElement>) {
    if (event.key === "ArrowLeft") {
      event.preventDefault();
      event.stopPropagation();
      onBack();
    }
  }

  return (
    <div className="space-y-0.5">
      <button
        type="button"
        className={ITEM_CLASS}
        onClick={onBack}
        onKeyDown={handleStepBackKeyDown}
      >
        <ChevronLeft
          className="size-4 text-muted-foreground"
          aria-hidden="true"
        />
        <span className="truncate font-medium" title={project.name}>
          {project.name}
        </span>
      </button>
      <Separator className="my-1" />

      <p className="px-2 py-1 text-xs font-normal text-muted-foreground">
        {t("projects.moveMenuEnvironments")}
      </p>

      {environmentCapped ? (
        <PlanLimitUpsellRow
          title={t("projects.environmentLimitReached")}
          description={t("projects.environmentLimitDescription", {
            limit: environmentLimit,
          })}
          onUpgradeClick={onClose}
        />
      ) : (
        <button
          type="button"
          className={ITEM_CLASS}
          onClick={onCreateEnvironment}
          onKeyDown={handleStepBackKeyDown}
        >
          <Plus className="size-4 text-muted-foreground" aria-hidden="true" />
          <span className="truncate">{t("projects.createNewEnvironment")}</span>
        </button>
      )}

      {visibleEnvs.length === 0 ? (
        <p className="px-2 py-1.5 text-sm text-muted-foreground">
          {t("projects.moveMenuNoEnvironments")}
        </p>
      ) : null}

      {visibleEnvs.map((environment) => {
        const locked = protectedEnvironment(environment);
        const restricted = protectedPlacement.restricts(environment);
        const selected =
          selection?.kind === "environment" &&
          selection.environment.id === environment.id;

        const content = (
          <>
            <FolderOpen
              className="size-4 text-muted-foreground"
              aria-hidden="true"
            />
            <span className="truncate" title={environment.name}>
              {environment.name}
            </span>
            {locked ? (
              <LockKeyhole
                className="ml-auto size-4 text-muted-foreground"
                aria-label={t("environments.protectedDescription")}
              />
            ) : null}
            {selected ? (
              <Check
                className={cn("size-4", !locked && "ml-auto")}
                aria-hidden="true"
              />
            ) : null}
          </>
        );

        if (restricted) {
          return (
            <PermissionTooltip
              key={environment.id}
              reason={protectedPlacement.reason}
              triggerAsChild
            >
              <button
                type="button"
                aria-disabled="true"
                className={DISABLED_ITEM_CLASS}
                onClick={(event) => event.preventDefault()}
                onKeyDown={handleStepBackKeyDown}
              >
                {content}
              </button>
            </PermissionTooltip>
          );
        }

        return (
          <button
            key={environment.id}
            type="button"
            aria-pressed={selected}
            className={cn(
              ITEM_CLASS,
              selected && "bg-accent text-accent-foreground",
            )}
            onClick={() => onSelectEnvironment(environment)}
            onKeyDown={handleStepBackKeyDown}
          >
            {content}
          </button>
        );
      })}
    </div>
  );
}

/** Disabled plan-limit row with Render's limit copy and Upgrade link. */
function PlanLimitUpsellRow({
  title,
  description,
  onUpgradeClick,
}: {
  title: string;
  description: string;
  onUpgradeClick: () => void;
}) {
  const { t } = useTranslations();
  return (
    <div className="space-y-1 rounded-sm px-2 py-1.5">
      <button
        type="button"
        disabled
        className="flex w-full cursor-not-allowed items-center gap-2 text-left text-sm text-muted-foreground opacity-60 [&_svg]:shrink-0"
      >
        <Plus className="size-4" aria-hidden="true" />
        <span className="truncate">{title}</span>
      </button>
      <p className="pl-6 text-xs text-muted-foreground">
        {description}{" "}
        <UpgradePlanLink
          plan="pro"
          className="font-medium text-foreground underline underline-offset-4"
          onClick={onUpgradeClick}
        >
          {t("workspaces.paywallUpgrade")}
        </UpgradePlanLink>
      </p>
    </div>
  );
}

/**
 * Omit the environment that already holds every row being moved (single-row
 * move: the row's current environment; bulk move: the shared environment of
 * every selected row).
 */
function resolveOmittedEnvironmentId(
  placement: WorkspacePlacement | null,
  rows: readonly ResourceRow[],
  explicitId: string | null | undefined,
): string | undefined {
  if (explicitId) return explicitId;
  if (!placement || rows.length === 0) return undefined;
  const environmentOf = rowEnvironment(placement.environments);
  const firstId = environmentOf(rows[0])?.id;
  if (!firstId) return undefined;
  return rows.every((row) => inEnvironment(environmentOf(row)?.id, firstId))
    ? firstId
    : undefined;
}

/**
 * Resolve the project the selection can be ungrouped from, or undefined when
 * the resource(s) are already ungrouped.
 */
function resolveUngroupProject(
  placement: WorkspacePlacement | null,
  rows: readonly ResourceRow[],
  ungroupFrom: ProjectRef | undefined,
): ProjectRef | undefined {
  if (ungroupFrom) return ungroupFrom;
  if (!placement || rows.length === 0) return undefined;
  const environmentOf = rowEnvironment(placement.environments);
  const projectIds = new Set<string>();
  for (const row of rows) {
    const env = environmentOf(row);
    if (!env) return undefined;
    projectIds.add(env.projectId);
  }
  if (projectIds.size !== 1) return undefined;
  const [projectId] = projectIds;
  return (
    placement.projects.find((project) => project.id === projectId) ?? {
      id: projectId,
      name: "",
    }
  );
}
