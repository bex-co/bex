import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { useEffect, useRef, useState } from "react";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { shownName } from "@/common/lib/utils/shown-name";
import { ProjectBlueprintWarnings } from "@/features/blueprints/components/blueprint-managed-warning";
import {
  doomedBlueprintIds,
  doomedResourceNames,
  type DoomedResourceIds,
} from "@/features/projects/lib/doomed-resources";
import { useServices } from "@/features/services/hooks/use-services";
import { useDatabases } from "@/features/databases/hooks/use-databases";
import { useKeyValues } from "@/features/keyvalue/hooks/use-key-values";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { Check, Loader2, Pencil, X } from "lucide-react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
} from "@/common/components/ui/card.tsx";
import { Button } from "@/common/components/ui/button.tsx";
import { Input } from "@/common/components/ui/input.tsx";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { LabelError } from "@/common/components/label-error";
import {
  isInvalidLabel,
  isValidLabel,
} from "@/common/lib/utils/resource-label";
import { useFocusNext } from "@/common/hooks/use-focus-next";
import { useTakenName } from "@/common/hooks/use-taken-name";
import { useTranslations } from "@/common/hooks/use-translations";
import { useRenameProject } from "@/features/projects/hooks/use-rename-project";
import { projectResourceCount } from "@/features/projects/lib/resource-count";
import { useDeleteProject } from "@/features/projects/hooks/use-delete-project";

const projectRoute = getRouteApi("/project/$projectId");
const projectSettingsRoute = getRouteApi("/project/$projectId/settings");

/**
 * Render parity: a project's Settings sub-page, reached from the contextual
 * project sidebar's "Settings" item — a "Project Name" card (inline
 * pencil-edit, same idiom as `HealthCheckPathRow`) and the "Delete Project"
 * danger zone (Render's own split: Delete lives only here, not on Overview).
 */
export function ProjectSettingsPage() {
  const { projectId } = projectSettingsRoute.useParams();
  const { edit } = projectSettingsRoute.useSearch();
  const navigate = useNavigate();
  const { t } = useTranslations();
  const projectResult = projectRoute.useLoaderData();
  const project =
    projectResult.state === "ready" ? projectResult.resource : undefined;

  const { rename, busy: renaming, takenName } = useRenameProject();
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const nameTaken = useTakenName({
    refused: takenName,
    name: draft.trim(),
    errorId: "project-name-error",
  });
  const draftWrong = nameTaken || isInvalidLabel(draft);
  const nameRef = useRef<HTMLInputElement>(null);
  const editRef = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();
  // The removed project-page rename dialog's rule (w21/036): a name the label
  // rule refuses reads inline and is never sent.
  const canSave = isValidLabel(draft) && draft.trim() !== project?.name;
  const projectName = project?.name;

  // `?edit=name` opens the editor once the name is known, then leaves the
  // address (w1/m682).
  const [openedByLink, setOpenedByLink] = useState(false);
  if (edit === "name" && projectName !== undefined && !openedByLink) {
    setOpenedByLink(true);
    setDraft(projectName);
    setEditing(true);
  }
  if (edit !== "name" && openedByLink) setOpenedByLink(false);
  useEffect(() => {
    if (edit !== "name" || !openedByLink) return;
    void navigate({
      to: "/project/$projectId/settings",
      params: { projectId },
      search: {},
      replace: true,
      resetScroll: false,
    });
  }, [edit, openedByLink, projectId, navigate]);

  const { remove, deleting } = useDeleteProject();
  const [deleteOpen, setDeleteOpen] = useState(false);
  const deletingThis = deleting === projectId;
  // Services, databases and key value stores are deleted with the project
  // (w4/m264, w6/m290).
  const doomedResourceCount = project ? projectResourceCount(project) : 0;

  function startEdit() {
    setDraft(project?.name ?? "");
    setEditing(true);
  }

  function stopEdit() {
    setEditing(false);
    focusNext(() => editRef.current);
  }

  async function handleSave() {
    const trimmed = draft.trim();
    if (!project || !trimmed || trimmed === project.name) {
      stopEdit();
      return;
    }
    // The hook republishes the route loader after re-reading the saved name
    // (w4/m186); invalidating here too would race that ordering.
    if (await rename(projectId, trimmed)) stopEdit();
    else focusNext(() => nameRef.current);
  }

  async function handleDelete() {
    if (!project) return;
    const ok = await remove(projectId, project.name);
    if (ok) {
      setDeleteOpen(false);
      void navigate({ to: "/", replace: true });
    }
  }

  if (!project) {
    // not-found renders nothing: the layout's redirect home is in flight
    // (w9/m55). Only a query error stays put, on its inline message.
    if (projectResult.state !== "error") return null;
    return (
      <PageFrame width="form">
        <p className="text-sm text-muted-foreground">
          {t("projects.errorTitle")}
        </p>
      </PageFrame>
    );
  }

  return (
    <PageFrame
      width="form"
      header={<PageHeader title={t("projects.settingsTitle")} />}
    >
      <Card>
        <CardHeader>
          {/* Both mutually exclusive inputs below point at this heading, so
                the control is named by its purpose in either state rather than
                by whatever value it currently holds (w4/134). */}
          <CardTitle id="project-name-card-title">
            {t("projects.nameCardTitle")}
          </CardTitle>
          <CardDescription>{t("projects.nameCardDescription")}</CardDescription>
        </CardHeader>
        <CardContent>
          {editing ? (
            <div className="space-y-2">
              <form
                noValidate
                className="flex items-center gap-2"
                onSubmit={(e) => {
                  e.preventDefault();
                  void handleSave();
                }}
              >
                <Input
                  ref={nameRef}
                  aria-labelledby="project-name-card-title"
                  aria-invalid={draftWrong}
                  aria-describedby={
                    draftWrong ? "project-name-error" : undefined
                  }
                  value={draft}
                  onChange={(e) => setDraft(e.target.value)}
                  autoFocus
                  autoComplete="off"
                  onKeyDown={(e) => {
                    if (e.key === "Escape") stopEdit();
                  }}
                />
                <Button
                  type="submit"
                  size="icon"
                  variant="ghost"
                  aria-label={t("projects.renameSubmit")}
                  disabled={renaming || !canSave}
                >
                  {renaming ? (
                    <Loader2 className="animate-spin" />
                  ) : (
                    <Check className="text-emerald-600" />
                  )}
                </Button>
                <Button
                  type="button"
                  size="icon"
                  variant="ghost"
                  aria-label={t("projects.createCancel")}
                  disabled={renaming}
                  onClick={stopEdit}
                >
                  <X />
                </Button>
              </form>
              <LabelError
                id="project-name-error"
                value={draft}
                taken={nameTaken && t("projects.nameInUse")}
              />
            </div>
          ) : (
            <div className="flex items-center gap-2">
              <Input
                aria-labelledby="project-name-card-title"
                value={project?.name ?? ""}
                disabled
                readOnly
                className="flex-1"
              />
              <Button
                ref={editRef}
                variant="outline"
                size="sm"
                onClick={startEdit}
              >
                <Pencil />
                {t("projects.editNameButton")}
              </Button>
            </div>
          )}
        </CardContent>
      </Card>

      <Card className="border-destructive/50">
        <CardHeader>
          <CardTitle className="text-destructive">
            {t("projects.deleteCardTitle")}
          </CardTitle>
          <CardDescription>
            {t("projects.deleteCardDescription")}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Button variant="destructive" onClick={() => setDeleteOpen(true)}>
            {t("projects.deleteCardButton")}
          </Button>
        </CardContent>
      </Card>

      {/* Render's Delete Project (its dashboard bundle, read 2026-12-30),
          which asks for `delete project <name>`, with no `sudo`, for an empty
          project too (w6/522). */}
      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title={t("projects.deleteCardTitle")}
        notice={
          doomedResourceCount > 0 ? (
            <ProjectDoomedBlueprints project={project} />
          ) : null
        }
        description={
          <>
            <span className="block">
              {withNodes(
                {
                  name: (
                    <strong className="font-semibold text-foreground">
                      {shownName(project.name, project.id)}
                    </strong>
                  ),
                },
                (values) => t("projects.deleteConfirmBody", values),
              )}
            </span>
            {doomedResourceCount > 0 ? (
              <ProjectDoomedResources project={project} />
            ) : null}
            <span className="mt-2 block">
              {t("projects.deleteConfirmGroups")}
            </span>
          </>
        }
        phrase={`delete project ${project.name}`}
        cancelLabel={t("projects.createCancel")}
        confirmLabel={
          <>
            {deletingThis ? <Loader2 className="animate-spin" /> : null}
            {t("projects.deleteCardButton")}
          </>
        }
        pending={deletingThis}
        onConfirm={() => void handleDelete()}
      />
    </PageFrame>
  );
}

/**
 * The workspace's lists, for what the project delete dialog says about the
 * resources it removes. Its two callers mount only with the open dialog, so
 * the page reads the lists only when someone is about to delete.
 */
function useWorkspaceResources() {
  const { services } = useServices({ poll: false });
  const { databases } = useDatabases();
  const { keyValues } = useKeyValues();
  return [services, databases, keyValues];
}

/**
 * Names every service, database and key value store the delete removes, as the
 * environment delete does (w4/542). Until the lists answer, a resource reads as
 * its id.
 */
function ProjectDoomedResources({ project }: { project: DoomedResourceIds }) {
  const { t } = useTranslations();
  const names = doomedResourceNames(project, useWorkspaceResources());
  return (
    <span className="mt-2 block">
      {t("projects.deleteConfirmResources", { resources: names.join(", ") })}
    </span>
  );
}

/** Render's caution for each Blueprint that would create them again. */
function ProjectDoomedBlueprints({ project }: { project: DoomedResourceIds }) {
  return (
    <ProjectBlueprintWarnings
      blueprintIds={doomedBlueprintIds(project, useWorkspaceResources())}
    />
  );
}
