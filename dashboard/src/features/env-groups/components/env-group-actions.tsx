import { useState } from "react";
import {
  ChevronDown,
  Copy,
  Loader2,
  MoveRight,
  Pencil,
  Trash2,
} from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogForm,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { LabelError } from "@/common/components/label-error";
import { useTakenName, type TakenName } from "@/common/hooks/use-taken-name";
import { useTranslations } from "@/common/hooks/use-translations";
import { ScopeSelect } from "@/features/env-groups/components/scope-select";
import {
  WORKSPACE_SCOPE,
  shouldCloneViaCreatePage,
} from "@/features/env-groups/lib/scope";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import { useWorkspaceEnvironmentIndex } from "@/features/env-groups/hooks/use-env-group-scope-index";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { isValidEnvGroupName } from "@/features/env-groups/lib/validation";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { EnvGroupView } from "@/features/env-groups/types";
import type {
  EnvGroupDestination,
  EnvGroupTransferContext,
} from "@/features/env-groups/hooks/use-env-group-mutations";
import { useProtectedPlacement } from "@/features/environments/hooks/use-protected-placement";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";

export type EnvGroupActionDialog = "rename" | "move" | "clone" | "delete";

export interface EnvGroupEnvironmentTarget {
  projectId: string;
  environmentId: string;
}

function resolveDestination(
  target: string,
  ownerId: string,
  environments: readonly EnvironmentView[],
  projects: readonly ProjectView[],
  workspaces: readonly { id: string; name: string }[],
): EnvGroupDestination | undefined {
  if (target === WORKSPACE_SCOPE) {
    const workspaceName = workspaces.find((w) => w.id === ownerId)?.name;
    return workspaceName ? { kind: "workspace", workspaceName } : undefined;
  }
  const environment = environments.find((e) => e.id === target);
  if (!environment) return undefined;
  const project = projects.find((p) => p.id === environment.projectId);
  if (!project) return undefined;
  return {
    kind: "environment",
    environmentName: environment.name,
    projectName: project.name,
  };
}

function resolveEnvironmentTarget(
  environmentId: string | null,
  environments: readonly EnvironmentView[],
): EnvGroupEnvironmentTarget | null {
  if (!environmentId) return null;
  const environment = environments.find((e) => e.id === environmentId);
  if (!environment?.projectId) return null;
  return { projectId: environment.projectId, environmentId: environment.id };
}

export function EnvGroupActions({
  group,
  environments,
  projects,
  projectsLoading = false,
  projectsError = false,
  renameGroup,
  moveGroup,
  cloneGroup,
  deleteGroup,
  busy,
  takenName,
  onDeleted,
  onMoved,
  onCloned,
  onCloneToCreatePage,
  cloningToCreatePage = false,
  activeDialog,
  onActiveDialogChange,
}: {
  group: EnvGroupView;
  environments: EnvironmentView[];
  projects: ProjectView[];
  projectsLoading?: boolean;
  projectsError?: boolean;
  renameGroup: (id: string, name: string) => Promise<boolean>;
  moveGroup: (
    id: string,
    environmentId: string | null,
    context?: EnvGroupTransferContext,
  ) => Promise<boolean>;
  cloneGroup: (
    id: string,
    name: string,
    ownerId: string,
    environmentId: string | null,
    context?: EnvGroupTransferContext,
  ) => Promise<string | null>;
  deleteGroup: (id: string, name?: string) => Promise<boolean>;
  busy: boolean;
  /** The name of the last rename or clone, when another group has it. */
  takenName: TakenName | null;
  onDeleted: () => void;
  onMoved?: (target: EnvGroupEnvironmentTarget | null) => void;
  onCloned: (id: string, target?: EnvGroupEnvironmentTarget | null) => void;
  onCloneToCreatePage?: () => Promise<void> | void;
  cloningToCreatePage?: boolean;
  activeDialog?: EnvGroupActionDialog | null;
  onActiveDialogChange?: (next: EnvGroupActionDialog | null) => void;
}) {
  const { t } = useTranslations();
  const [internalDialog, setInternalDialog] =
    useState<EnvGroupActionDialog | null>(null);
  const dialog = activeDialog !== undefined ? activeDialog : internalDialog;
  const setDialog = onActiveDialogChange ?? setInternalDialog;
  const [confirmation, setConfirmation] = useState("");
  const deletePhrase = `sudo delete ${group.name.trim()}`;
  const deleteConfirmed = sudoCommandMatches(confirmation, deletePhrase);
  // Render hides Move group when the workspace has no projects
  // (render.com/docs/configure-environment-variables, w35/m1086); keep it
  // available if an environment-scoped group still needs a way back to
  // workspace scope.
  const showMove = projects.length > 0 || Boolean(group.environmentId);
  // Leaving a protected environment is an Admin's move too (w3/m281), so a
  // non-Admin's Move is disabled with the reason; inside the dialog, protected
  // destinations are.
  const placement = useProtectedPlacement();
  const moveReason = placement.restricts(
    environments.find((environment) => environment.id === group.environmentId),
  )
    ? placement.reason
    : undefined;
  // In a protected environment only an Admin deletes a group or reads its
  // values, which a clone copies (w4/m594).
  const adminOnly = useAdminOnlyActions("envGroup", group.id);
  const cloneReason = adminOnly("view_env_vars");
  const deleteReason = adminOnly("delete");

  function open(next: EnvGroupActionDialog) {
    if (next === "delete") setConfirmation("");
    setDialog(next);
  }

  function handleCloneSelect() {
    if (
      onCloneToCreatePage &&
      shouldCloneViaCreatePage(group, projects, projectsLoading, projectsError)
    ) {
      void onCloneToCreatePage();
      return;
    }
    open("clone");
  }

  async function handleDelete() {
    if (!deleteConfirmed || busy) return;
    if (await deleteGroup(group.id, group.name)) {
      setConfirmation("");
      setDialog(null);
      onDeleted();
    }
  }

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="outline" size="sm">
            {t("envGroups.manageButton")} <ChevronDown />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={() => open("rename")}>
            <Pencil /> {t("envGroups.renameButton")}
          </DropdownMenuItem>
          {showMove ? (
            <PermissionMenuItem
              permissionReason={moveReason}
              onSelect={() => open("move")}
            >
              <MoveRight /> {t("envGroups.moveButton")}
            </PermissionMenuItem>
          ) : null}
          <PermissionMenuItem
            permissionReason={cloneReason}
            disabled={busy || cloningToCreatePage}
            onSelect={handleCloneSelect}
          >
            <Copy /> {t("envGroups.cloneButton")}
          </PermissionMenuItem>
          <DropdownMenuSeparator />
          <PermissionMenuItem
            variant="destructive"
            permissionReason={deleteReason}
            onSelect={() => open("delete")}
          >
            <Trash2 /> {t("envGroups.deleteButton")}
          </PermissionMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <Dialog
        open={dialog === "rename"}
        onOpenChange={(isOpen) => !isOpen && setDialog(null)}
      >
        {dialog === "rename" ? (
          <RenameDialogContent
            group={group}
            busy={busy}
            takenName={takenName}
            renameGroup={renameGroup}
            onClose={() => setDialog(null)}
          />
        ) : null}
      </Dialog>

      <Dialog
        open={dialog === "move"}
        onOpenChange={(isOpen) => !isOpen && setDialog(null)}
      >
        {dialog === "move" ? (
          <MoveDialogContent
            group={group}
            environments={environments}
            projects={projects}
            placement={placement}
            busy={busy}
            moveGroup={moveGroup}
            onMoved={onMoved}
            onClose={() => setDialog(null)}
          />
        ) : null}
      </Dialog>

      <Dialog
        open={dialog === "clone"}
        onOpenChange={(isOpen) => !isOpen && setDialog(null)}
      >
        {dialog === "clone" ? (
          <CloneDialogContent
            group={group}
            environments={environments}
            projects={projects}
            placement={placement}
            busy={busy}
            takenName={takenName}
            cloneGroup={cloneGroup}
            onCloned={onCloned}
            onClose={() => setDialog(null)}
          />
        ) : null}
      </Dialog>

      {/* AlertDialog via ConfirmDialog (w7/053) — the delete only. The rename,
          move and clone dialogs above stay plain `Dialog`s: they are ordinary
          forms, not destroy-and-leave-no-trace confirmations. Keep ConfirmDialog
          mounted while closed so focus returns to whichever control (Manage or
          the footer Delete Env Group button) opened it. */}
      <ConfirmDialog
        open={dialog === "delete"}
        onOpenChange={(isOpen) => {
          if (!isOpen) {
            setConfirmation("");
            setDialog(null);
          }
        }}
        title={t("envGroups.deleteTitle")}
        // Render warns about linked services only when there are some
        // (w4/m740).
        description={t(
          group.serviceLinks.length > 0
            ? "envGroups.deleteDescriptionLinked"
            : "envGroups.deleteDescription",
        )}
        confirmLabel={
          <>
            {busy ? <Loader2 className="animate-spin" /> : null}
            {t("envGroups.deleteConfirm")}
          </>
        }
        confirmDisabled={!deleteConfirmed}
        pending={busy}
        onConfirm={() => void handleDelete()}
      >
        <SudoCommandField
          id="env-group-delete-confirm"
          promptKey="envGroups.deletePrompt"
          phrase={deletePhrase}
          value={confirmation}
          onValueChange={setConfirmation}
        />
      </ConfirmDialog>
    </>
  );
}

/**
 * Render's bottom-of-page Delete Env Group and Clone Env Group buttons below
 * Linked Services (`nt` in `EditableEnvGroup-*.js`, w35/007), gated by the
 * same permissions as the Manage menu.
 */
export function EnvGroupFooterActions({
  groupId,
  busy,
  cloning = false,
  onDelete,
  onClone,
}: {
  groupId: string;
  busy: boolean;
  cloning?: boolean;
  onDelete: () => void;
  onClone: () => void;
}) {
  const { t } = useTranslations();
  const adminOnly = useAdminOnlyActions("envGroup", groupId);
  const deleteReason = adminOnly("delete");
  const cloneReason = adminOnly("view_env_vars");

  return (
    <div className="flex flex-wrap items-center gap-3">
      <PermissionTooltip reason={deleteReason}>
        <Button
          type="button"
          variant="destructive"
          disabled={Boolean(deleteReason) || busy}
          onClick={onDelete}
        >
          <Trash2 />
          {t("envGroups.deleteConfirm")}
        </Button>
      </PermissionTooltip>
      <PermissionTooltip reason={cloneReason}>
        <Button
          type="button"
          variant="outline"
          disabled={Boolean(cloneReason) || busy || cloning}
          onClick={onClone}
        >
          {cloning ? <Loader2 className="animate-spin" /> : <Copy />}
          {t("envGroups.cloneEnvGroupButton")}
        </Button>
      </PermissionTooltip>
    </div>
  );
}

function RenameDialogContent({
  group,
  busy,
  takenName,
  renameGroup,
  onClose,
}: {
  group: EnvGroupView;
  busy: boolean;
  takenName: TakenName | null;
  renameGroup: (id: string, name: string) => Promise<boolean>;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const [name, setName] = useState(group.name);

  async function handleRename() {
    if (!isValidEnvGroupName(name) || busy) return;
    if (await renameGroup(group.id, name.trim())) onClose();
  }

  return (
    <DialogContent>
      <DialogHeader>
        <DialogTitle>{t("envGroups.renameTitle")}</DialogTitle>
        <DialogDescription>
          {t("envGroups.renameDescription")}
        </DialogDescription>
      </DialogHeader>
      <DialogForm onSubmit={() => void handleRename()}>
        <NameField
          id="env-group-rename"
          name={name}
          setName={setName}
          takenName={takenName}
        />
        <DialogFooter>
          <CancelButton busy={busy} onClick={onClose} />
          <Button type="submit" disabled={!isValidEnvGroupName(name) || busy}>
            {busy ? <Loader2 className="animate-spin" /> : null}
            {t("envGroups.renameSubmit")}
          </Button>
        </DialogFooter>
      </DialogForm>
    </DialogContent>
  );
}

function MoveDialogContent({
  group,
  environments,
  projects,
  placement,
  busy,
  moveGroup,
  onMoved,
  onClose,
}: {
  group: EnvGroupView;
  environments: EnvironmentView[];
  projects: ProjectView[];
  placement: ReturnType<typeof useProtectedPlacement>;
  busy: boolean;
  moveGroup: (
    id: string,
    environmentId: string | null,
    context?: EnvGroupTransferContext,
  ) => Promise<boolean>;
  onMoved?: (target: EnvGroupEnvironmentTarget | null) => void;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const { workspaces, currentWorkspaceId } = useWorkspace();
  const [moveTarget, setMoveTarget] = useState(
    group.environmentId || WORKSPACE_SCOPE,
  );

  async function handleMove() {
    if (busy || moveTarget === (group.environmentId || WORKSPACE_SCOPE)) return;
    const ownerId = currentWorkspaceId ?? group.ownerId ?? "";
    const targetEnvironmentId =
      moveTarget === WORKSPACE_SCOPE ? null : moveTarget;
    const destination = resolveDestination(
      moveTarget,
      ownerId,
      environments,
      projects,
      workspaces,
    );
    if (
      await moveGroup(group.id, targetEnvironmentId, {
        groupName: group.name,
        destination,
      })
    ) {
      onClose();
      onMoved?.(resolveEnvironmentTarget(targetEnvironmentId, environments));
    }
  }

  return (
    <DialogContent className="grid-cols-[minmax(0,1fr)]">
      <DialogHeader>
        <DialogTitle>{t("envGroups.moveTitle")}</DialogTitle>
        <DialogDescription>{t("envGroups.moveDescription")}</DialogDescription>
      </DialogHeader>
      <ScopeSelect
        id="env-group-move-target"
        value={moveTarget}
        environments={environments}
        projects={projects}
        restricts={placement.restricts}
        restrictedReason={placement.reason}
        onValueChange={setMoveTarget}
      />
      <DialogFooter>
        <CancelButton busy={busy} onClick={onClose} />
        <Button
          onClick={() => void handleMove()}
          disabled={
            busy || moveTarget === (group.environmentId || WORKSPACE_SCOPE)
          }
        >
          {busy ? <Loader2 className="animate-spin" /> : <MoveRight />}
          {t("envGroups.moveSubmit")}
        </Button>
      </DialogFooter>
    </DialogContent>
  );
}

function CloneDialogContent({
  group,
  environments,
  projects,
  placement,
  busy,
  takenName,
  cloneGroup,
  onCloned,
  onClose,
}: {
  group: EnvGroupView;
  environments: EnvironmentView[];
  projects: ProjectView[];
  placement: ReturnType<typeof useProtectedPlacement>;
  busy: boolean;
  takenName: TakenName | null;
  cloneGroup: (
    id: string,
    name: string,
    ownerId: string,
    environmentId: string | null,
    context?: EnvGroupTransferContext,
  ) => Promise<string | null>;
  onCloned: (id: string, target?: EnvGroupEnvironmentTarget | null) => void;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const { workspaces, currentWorkspaceId } = useWorkspace();
  const [name, setName] = useState(`${group.name}-copy`);
  const [cloneOwnerId, setCloneOwnerId] = useState(
    currentWorkspaceId ?? group.ownerId ?? "",
  );
  const [cloneEnvironmentId, setCloneEnvironmentId] = useState(WORKSPACE_SCOPE);
  const remoteCloneScope = useWorkspaceEnvironmentIndex(
    cloneOwnerId && cloneOwnerId !== currentWorkspaceId ? cloneOwnerId : null,
  );
  const cloneEnvironments =
    cloneOwnerId === currentWorkspaceId
      ? environments
      : remoteCloneScope.environments;
  const cloneProjects =
    cloneOwnerId === currentWorkspaceId ? projects : remoteCloneScope.projects;

  async function handleClone() {
    if (!isValidEnvGroupName(name) || !cloneOwnerId || busy) return;
    const targetEnvironmentId =
      cloneEnvironmentId === WORKSPACE_SCOPE ? null : cloneEnvironmentId;
    const destination = resolveDestination(
      cloneEnvironmentId,
      cloneOwnerId,
      cloneEnvironments,
      cloneProjects,
      workspaces,
    );
    const id = await cloneGroup(
      group.id,
      name.trim(),
      cloneOwnerId,
      targetEnvironmentId,
      { groupName: group.name, destination },
    );
    if (id) {
      onClose();
      // A clone into another workspace selects it on arrival: the page
      // `onCloned` opens adopts its own workspace (useAdoptResourceWorkspace).
      // Selecting it here would take this page, and any unsaved edit on it,
      // away before the router could ask.
      onCloned(
        id,
        resolveEnvironmentTarget(targetEnvironmentId, cloneEnvironments),
      );
    }
  }

  return (
    <DialogContent className="grid-cols-[minmax(0,1fr)]">
      <DialogHeader>
        <DialogTitle>{t("envGroups.cloneTitle")}</DialogTitle>
        <DialogDescription>{t("envGroups.cloneDescription")}</DialogDescription>
      </DialogHeader>
      <DialogForm onSubmit={() => void handleClone()}>
        <NameField
          id="env-group-clone-name"
          name={name}
          setName={setName}
          takenName={takenName}
          ownerId={cloneOwnerId}
        />
        <div className="flex flex-col gap-2">
          <Label htmlFor="env-group-clone-workspace">
            {t("envGroups.workspaceLabel")}
          </Label>
          <Select
            value={cloneOwnerId}
            onValueChange={(ownerId) => {
              setCloneOwnerId(ownerId);
              setCloneEnvironmentId(WORKSPACE_SCOPE);
            }}
          >
            <SelectTrigger id="env-group-clone-workspace">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {workspaces.map((workspace) => (
                <SelectItem key={workspace.id} value={workspace.id}>
                  {workspace.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <ScopeSelect
          id="env-group-clone-environment"
          value={cloneEnvironmentId}
          environments={cloneEnvironments}
          projects={cloneProjects}
          loading={remoteCloneScope.loading}
          // The capability answer is this workspace's; another workspace's
          // protected destinations are left to its server-side refusal.
          restricts={
            cloneOwnerId === currentWorkspaceId
              ? placement.restricts
              : undefined
          }
          restrictedReason={placement.reason}
          onValueChange={setCloneEnvironmentId}
        />
        <DialogFooter>
          <CancelButton busy={busy} onClick={onClose} />
          <Button
            type="submit"
            disabled={
              !isValidEnvGroupName(name) ||
              !cloneOwnerId ||
              busy ||
              remoteCloneScope.loading
            }
          >
            {busy ? <Loader2 className="animate-spin" /> : <Copy />}
            {t("envGroups.cloneSubmit")}
          </Button>
        </DialogFooter>
      </DialogForm>
    </DialogContent>
  );
}

function NameField({
  id,
  name,
  setName,
  takenName,
  ownerId,
}: {
  id: string;
  name: string;
  setName: (name: string) => void;
  takenName: TakenName | null;
  /** The workspace a clone goes to: the name has to be free there. */
  ownerId?: string;
}) {
  const { t } = useTranslations();
  const errorId = `${id}-error`;
  const taken = useTakenName({
    refused: takenName,
    name: name.trim(),
    ownerId,
    errorId,
  });
  const wrong = taken || !isValidEnvGroupName(name);
  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{t("envGroups.nameLabel")}</Label>
      {/* An empty name is marked with no reason under it: the field reads it. */}
      {name.trim() === "" ? (
        <p id={errorId} hidden>
          {t("common.nameRequired")}
        </p>
      ) : null}
      <Input
        id={id}
        value={name}
        onChange={(event) => setName(event.target.value)}
        aria-invalid={wrong}
        aria-describedby={wrong ? errorId : undefined}
        autoComplete="off"
      />
      <LabelError
        id={errorId}
        value={name}
        taken={taken && t("envGroups.nameInUse")}
      />
    </div>
  );
}

function CancelButton({
  busy,
  onClick,
}: {
  busy: boolean;
  onClick: () => void;
}) {
  const { t } = useTranslations();
  return (
    <Button type="button" variant="outline" onClick={onClick} disabled={busy}>
      {t("envGroups.cancel")}
    </Button>
  );
}
