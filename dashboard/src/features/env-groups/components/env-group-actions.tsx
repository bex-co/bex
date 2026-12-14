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
import { isInvalidLabel } from "@/common/lib/utils/resource-label";
import { useTranslations } from "@/common/hooks/use-translations";
import { ScopeSelect } from "@/features/env-groups/components/scope-select";
import { WORKSPACE_SCOPE } from "@/features/env-groups/lib/scope";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import { useWorkspaceEnvironmentIndex } from "@/features/env-groups/hooks/use-env-group-scope-index";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { isValidEnvGroupName } from "@/features/env-groups/lib/validation";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { EnvGroupView } from "@/features/env-groups/types";
import type {
  EnvGroupDestination,
  EnvGroupTransferContext,
} from "@/features/env-groups/hooks/use-env-groups";
import { useProtectedPlacement } from "@/features/environments/hooks/use-protected-placement";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";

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

export function EnvGroupActions({
  group,
  environments,
  projects,
  renameGroup,
  moveGroup,
  cloneGroup,
  deleteGroup,
  busy,
  onDeleted,
  onCloned,
}: {
  group: EnvGroupView;
  environments: EnvironmentView[];
  projects: ProjectView[];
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
  onDeleted: () => void;
  onCloned: (id: string) => void;
}) {
  const { t } = useTranslations();
  const { workspaces, currentWorkspaceId, setCurrentWorkspaceId } =
    useWorkspace();
  const [dialog, setDialog] = useState<
    "rename" | "move" | "clone" | "delete" | null
  >(null);
  const [name, setName] = useState(group.name);
  const [moveTarget, setMoveTarget] = useState(
    group.environmentId || WORKSPACE_SCOPE,
  );
  const [cloneOwnerId, setCloneOwnerId] = useState(currentWorkspaceId ?? "");
  const [cloneEnvironmentId, setCloneEnvironmentId] = useState(WORKSPACE_SCOPE);
  const [confirmation, setConfirmation] = useState("");
  const remoteCloneScope = useWorkspaceEnvironmentIndex(
    cloneOwnerId && cloneOwnerId !== currentWorkspaceId ? cloneOwnerId : null,
  );
  const cloneEnvironments =
    cloneOwnerId === currentWorkspaceId
      ? environments
      : remoteCloneScope.environments;
  const cloneProjects =
    cloneOwnerId === currentWorkspaceId ? projects : remoteCloneScope.projects;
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

  function open(next: NonNullable<typeof dialog>) {
    setName(next === "clone" ? `${group.name}-copy` : group.name);
    setMoveTarget(group.environmentId || WORKSPACE_SCOPE);
    setCloneOwnerId(currentWorkspaceId ?? group.ownerId ?? "");
    setCloneEnvironmentId(WORKSPACE_SCOPE);
    setConfirmation("");
    setDialog(next);
  }

  async function handleRename() {
    if (!isValidEnvGroupName(name) || busy) return;
    if (await renameGroup(group.id, name.trim())) setDialog(null);
  }

  async function handleMove() {
    if (busy || moveTarget === (group.environmentId || WORKSPACE_SCOPE)) return;
    const ownerId = currentWorkspaceId ?? group.ownerId ?? "";
    const destination = resolveDestination(
      moveTarget,
      ownerId,
      environments,
      projects,
      workspaces,
    );
    if (
      await moveGroup(
        group.id,
        moveTarget === WORKSPACE_SCOPE ? null : moveTarget,
        { groupName: group.name, destination },
      )
    ) {
      setDialog(null);
    }
  }

  async function handleClone() {
    if (!isValidEnvGroupName(name) || !cloneOwnerId || busy) return;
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
      cloneEnvironmentId === WORKSPACE_SCOPE ? null : cloneEnvironmentId,
      { groupName: group.name, destination },
    );
    if (id) {
      setDialog(null);
      if (cloneOwnerId !== currentWorkspaceId) {
        setCurrentWorkspaceId(cloneOwnerId);
      }
      onCloned(id);
    }
  }

  async function handleDelete() {
    if (!deleteConfirmed || busy) return;
    if (await deleteGroup(group.id, group.name)) {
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
            onSelect={() => open("clone")}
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
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("envGroups.renameTitle")}</DialogTitle>
            <DialogDescription>
              {t("envGroups.renameDescription")}
            </DialogDescription>
          </DialogHeader>
          <NameField id="env-group-rename" name={name} setName={setName} />
          <DialogFooter>
            <CancelButton busy={busy} onClick={() => setDialog(null)} />
            <Button
              onClick={() => void handleRename()}
              disabled={!isValidEnvGroupName(name) || busy}
            >
              {busy ? <Loader2 className="animate-spin" /> : null}
              {t("envGroups.renameSubmit")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={dialog === "move"}
        onOpenChange={(isOpen) => !isOpen && setDialog(null)}
      >
        <DialogContent className="grid-cols-[minmax(0,1fr)]">
          <DialogHeader>
            <DialogTitle>{t("envGroups.moveTitle")}</DialogTitle>
            <DialogDescription>
              {t("envGroups.moveDescription")}
            </DialogDescription>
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
            <CancelButton busy={busy} onClick={() => setDialog(null)} />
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
      </Dialog>

      <Dialog
        open={dialog === "clone"}
        onOpenChange={(isOpen) => !isOpen && setDialog(null)}
      >
        <DialogContent className="grid-cols-[minmax(0,1fr)]">
          <DialogHeader>
            <DialogTitle>{t("envGroups.cloneTitle")}</DialogTitle>
            <DialogDescription>
              {t("envGroups.cloneDescription")}
            </DialogDescription>
          </DialogHeader>
          <NameField id="env-group-clone-name" name={name} setName={setName} />
          <div className="space-y-2">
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
            <CancelButton busy={busy} onClick={() => setDialog(null)} />
            <Button
              onClick={() => void handleClone()}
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
        </DialogContent>
      </Dialog>

      {/* AlertDialog via ConfirmDialog (w7/053) — the delete only. The rename,
          move and clone dialogs above stay plain `Dialog`s: they are ordinary
          forms, not destroy-and-leave-no-trace confirmations. */}
      <ConfirmDialog
        open={dialog === "delete"}
        onOpenChange={(isOpen) => !isOpen && setDialog(null)}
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

function NameField({
  id,
  name,
  setName,
}: {
  id: string;
  name: string;
  setName: (name: string) => void;
}) {
  const { t } = useTranslations();
  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{t("envGroups.nameLabel")}</Label>
      <Input
        id={id}
        value={name}
        onChange={(event) => setName(event.target.value)}
        aria-invalid={!isValidEnvGroupName(name)}
        aria-describedby={isInvalidLabel(name) ? `${id}-error` : undefined}
        autoComplete="off"
      />
      <LabelError id={`${id}-error`} value={name} />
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
    <Button variant="outline" onClick={onClick} disabled={busy}>
      {t("envGroups.cancel")}
    </Button>
  );
}
