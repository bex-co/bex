import { useCallback, useState, type ReactNode } from "react";
import { useApolloClient } from "@apollo/client/react";
import { useRouter } from "@tanstack/react-router";
import { toast } from "sonner";
import { ProjectsDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { MovedToast } from "@/features/environments/components/moved-toast";
import {
  NewEnvironmentDialog,
  type CreatedEnvironmentDetails,
} from "@/features/environments/components/new-environment-dialog";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { useMoveServices } from "@/features/environments/hooks/use-move-services";
import { protectedEnvironment } from "@/features/environments/lib/placement";
import { readPlacement } from "@/features/environments/lib/workspace-placement";
import { BuildSourceProtectedMoveDialog } from "@/features/projects/components/build-source-protected-move-dialog";
import {
  NewProjectDialog,
  type CreatedProjectDetails,
} from "@/features/projects/components/new-project-dialog";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import { useUngroupResources } from "@/features/projects/hooks/use-ungroup-resources";
import {
  isBuildSourceService,
  resourceSelectionKey,
  type ResourceRow,
} from "@/features/projects/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";

type ProjectRef = Pick<ProjectView, "id" | "name">;

type PendingModal =
  | { kind: "create-project"; rows: ResourceRow[] }
  | { kind: "create-environment"; project: ProjectRef; rows: ResourceRow[] }
  | {
      kind: "confirm-protected-build-source";
      environment: EnvironmentView;
      project: ProjectRef;
      rows: ResourceRow[];
      buildSourceServices: ResourceRow[];
    };

export interface UseResourceMoveControllerOptions {
  /** Called when the panel should close (e.g. close popover or row menu). */
  onClosePanel?: () => void;
  /** Called as a move or an ungroup starts. */
  onStart?: () => void;
  /** Called with the rows that successfully moved or ungrouped (bulk selection deselect). */
  onMoved?: (moved: readonly ResourceRow[]) => void;
}

export interface ResourceMoveController {
  busy: boolean;
  closePanel: () => void;
  moveToEnvironment: (
    environment: EnvironmentView,
    project: ProjectRef,
    rows: readonly ResourceRow[],
  ) => Promise<void>;
  ungroup: (
    project: ProjectRef | undefined,
    rows: readonly ResourceRow[],
  ) => Promise<void>;
  openCreateProject: (rows: readonly ResourceRow[]) => void;
  openCreateEnvironment: (
    project: ProjectRef,
    rows: readonly ResourceRow[],
  ) => void;
  /** Modals (NewProjectDialog, NewEnvironmentDialog, BuildSourceProtectedMoveDialog). */
  modals: ReactNode;
}

/**
 * Shared execution + modal controller for `OverflowMovePanel` (w2/m814):
 * - Coordinates single-row and bulk moves through `useMoveServices` and
 *   `useUngroupResources` with Render's exact `MovedToast` copy.
 * - Gates moving Build-Source-linked services into a protected environment
 *   behind `BuildSourceProtectedMoveDialog`.
 * - Chains inline `Create new project` and `Create new environment` modals so
 *   creation automatically moves the pending resource(s) into the new target
 *   and refreshes workspace placement cache even if the follow-up move refuses.
 */
export function useResourceMoveController({
  onClosePanel,
  onStart,
  onMoved,
}: UseResourceMoveControllerOptions = {}): ResourceMoveController {
  const { t } = useTranslations();
  const client = useApolloClient();
  const router = useRouter({ warn: false });
  const { currentWorkspaceId } = useWorkspace();
  const ownerId = currentWorkspaceId ?? "";
  const moveServices = useMoveServices();
  const { ungroup: ungroupResources, ungrouping } = useUngroupResources();

  const [moving, setMoving] = useState(false);
  const [modal, setModal] = useState<PendingModal | null>(null);

  const busy = moving || ungrouping;

  const closePanel = useCallback(() => {
    onClosePanel?.();
  }, [onClosePanel]);

  const executeMoveInto = useCallback(
    async (
      environment: Pick<EnvironmentView, "id" | "name">,
      project: ProjectRef,
      rows: readonly ResourceRow[],
      created?: "project" | "environment",
    ) => {
      if (rows.length === 0) return;
      setMoving(true);
      onStart?.();
      try {
        const candidates = rows.map((row) => ({
          key: resourceSelectionKey(row),
          row,
        }));
        const outcome = created
          ? await moveServices(environment.id, candidates, "created")
          : await moveServices(environment.id, candidates);
        void router?.invalidate?.().catch(() => undefined);

        const movedRows = outcome.moved.map((candidate) => candidate.row);
        if (movedRows.length > 0) {
          onMoved?.(movedRows);
          if (!outcome.failure) {
            toast.success(
              <MovedToast
                rows={movedRows}
                project={project}
                environment={environment}
                created={created}
              />,
            );
          }
        }
        if (outcome.failure) {
          toast.error(outcome.failure);
        } else {
          for (const reason of new Set(outcome.refused.values())) {
            toast.error(reason);
          }
        }
      } catch (error) {
        toast.error(
          mutationErrorMessage(
            error,
            t("environments.moveFailed", { count: rows.length }),
          ),
        );
      } finally {
        setMoving(false);
      }
    },
    [moveServices, onMoved, onStart, router, t],
  );

  const moveToEnvironment = useCallback(
    async (
      environment: EnvironmentView,
      project: ProjectRef,
      rows: readonly ResourceRow[],
    ) => {
      if (rows.length === 0) return;
      if (protectedEnvironment(environment)) {
        const buildSourceServices = rows.filter(isBuildSourceService);
        if (buildSourceServices.length > 0) {
          onClosePanel?.();
          setModal({
            kind: "confirm-protected-build-source",
            environment,
            project,
            rows: [...rows],
            buildSourceServices,
          });
          return;
        }
      }
      onClosePanel?.();
      await executeMoveInto(environment, project, rows);
    },
    [executeMoveInto, onClosePanel],
  );

  const ungroup = useCallback(
    async (project: ProjectRef | undefined, rows: readonly ResourceRow[]) => {
      if (rows.length === 0 || !project?.id) return;
      onClosePanel?.();
      onStart?.();
      const left = await ungroupResources(project, rows);
      if (left.length > 0) onMoved?.(left);
    },
    [onClosePanel, onMoved, onStart, ungroupResources],
  );

  const openCreateProject = useCallback(
    (rows: readonly ResourceRow[]) => {
      onClosePanel?.();
      setModal({ kind: "create-project", rows: [...rows] });
    },
    [onClosePanel],
  );

  const openCreateEnvironment = useCallback(
    (project: ProjectRef, rows: readonly ResourceRow[]) => {
      onClosePanel?.();
      setModal({ kind: "create-environment", project, rows: [...rows] });
    },
    [onClosePanel],
  );

  const handleProjectCreated = useCallback(
    async (
      details: CreatedProjectDetails,
      pendingRows: readonly ResourceRow[],
    ) => {
      setModal(null);
      setMoving(true);
      onStart?.();
      try {
        // Refresh projects and placement so the new project's first environment
        // is discoverable and stays cached even if the follow-up move refuses.
        const placement = await readPlacement(client, ownerId);
        void client
          .refetchQueries({ include: [ProjectsDocument] })
          .catch(() => undefined);
        const projectEnvs = placement.environments.filter(
          (env) => env.projectId === details.id,
        );
        const firstEnv =
          projectEnvs.find((env) => env.name === details.environmentName) ??
          projectEnvs[0];
        if (!firstEnv) {
          throw new Error("new project has no environment");
        }
        await executeMoveInto(
          firstEnv,
          { id: details.id, name: details.name },
          pendingRows,
          "project",
        );
      } catch (error) {
        toast.error(
          mutationErrorMessage(
            error,
            t("environments.moveFailed", { count: pendingRows.length }),
          ),
        );
      } finally {
        setMoving(false);
      }
    },
    [client, executeMoveInto, onStart, ownerId, t],
  );

  const handleEnvironmentCreated = useCallback(
    async (
      details: CreatedEnvironmentDetails,
      pendingProject: ProjectRef,
      pendingRows: readonly ResourceRow[],
    ) => {
      setModal(null);
      await executeMoveInto(
        { id: details.id, name: details.name },
        pendingProject,
        pendingRows,
        "environment",
      );
    },
    [executeMoveInto],
  );

  const handleConfirmProtectedBuildSource = useCallback(async () => {
    if (modal?.kind !== "confirm-protected-build-source") return;
    const { environment, project, rows } = modal;
    setModal(null);
    await executeMoveInto(environment, project, rows);
  }, [executeMoveInto, modal]);

  const modals = (
    <>
      {modal?.kind === "create-project" ? (
        <NewProjectDialog
          open
          silentSuccessToast
          onOpenChange={(open) => {
            if (!open) setModal(null);
          }}
          onCreatedDetails={(details) =>
            handleProjectCreated(details, modal.rows)
          }
        />
      ) : null}

      {modal?.kind === "create-environment" ? (
        <NewEnvironmentDialog
          projectId={modal.project.id}
          open
          silentSuccessToast
          onOpenChange={(open) => {
            if (!open) setModal(null);
          }}
          onCreatedDetails={(details) =>
            handleEnvironmentCreated(details, modal.project, modal.rows)
          }
        />
      ) : null}

      {modal?.kind === "confirm-protected-build-source" ? (
        <BuildSourceProtectedMoveDialog
          open
          services={modal.buildSourceServices}
          totalCount={modal.rows.length}
          environmentName={modal.environment.name}
          busy={busy}
          onCancel={() => setModal(null)}
          onConfirm={handleConfirmProtectedBuildSource}
        />
      ) : null}
    </>
  );

  return {
    busy,
    closePanel,
    moveToEnvironment,
    ungroup,
    openCreateProject,
    openCreateEnvironment,
    modals,
  };
}
