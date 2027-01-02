import { useRef, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import {
  AlertTriangle,
  ExternalLink,
  FolderKanban,
  Loader2,
  Save,
} from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { CopyButton } from "@/common/components/copy-button";
import { LabelError } from "@/common/components/label-error";
import { ShellCommandTextarea } from "@/common/components/shell-command-textarea";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import {
  firstControl,
  focusAfterPress,
  useFocusNext,
  type FindControl,
} from "@/common/hooks/use-focus-next";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { useUnsavedFieldWarning } from "@/common/providers/unsaved-changes-context";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { dataCenterLabel } from "@/common/lib/data-center";
import { isValidDockerImageRef } from "@/common/lib/utils/docker-image";
import { isValidGitUrl, parseGitHubPage } from "@/common/lib/utils/git-url";
import {
  isInvalidLabel,
  isValidLabel,
} from "@/common/lib/utils/resource-label";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useProjects } from "@/features/projects/hooks/use-projects";
import { PathList } from "@/features/services/components/build-deploy-section";
import { RegistryCredentialSelect } from "@/features/services/components/registry-credential-select";
import {
  VerifyRootDirDialog,
  type VerifyRootDirValues,
} from "@/features/services/components/verify-root-dir-dialog";
import {
  buildFilterPatternError,
  relativePathError,
  rootDirError,
} from "@/features/services/lib/build-settings-validation";
import { commandText } from "@/features/services/lib/command-text";
import {
  RUNTIME_COMMANDS,
  RUNTIME_DEFS,
  isNativeRuntime,
  type GitRuntime,
} from "@/features/services/lib/runtime";
import { useBuildSourceDetailContext } from "@/features/build-sources/components/build-source-detail-context";
import { useDeleteBuildSource } from "@/features/build-sources/hooks/use-delete-build-source";
import { useUpdateBuildSource } from "@/features/build-sources/hooks/use-update-build-source";
import { useBranchCheck } from "@/features/git/hooks/use-branch-check";
import { buildSourceSudoDeletePhrase } from "@/features/build-sources/lib/build-status";
import type { BuildSourceView } from "@/features/build-sources/types";
import type { UpdateBuildSourceMutationVariables } from "@/graphql/definitions";

function initialDraft(source: BuildSourceView) {
  return {
    name: source.name,
    repoUrl: source.git?.repoUrl ?? "",
    branch: source.git?.branch ?? "",
    runtime: (source.git?.runtime ?? "node") as GitRuntime,
    buildCommand: source.git?.buildCommand ?? "",
    rootDir: source.git?.rootDir ?? "",
    dockerfilePath: source.git?.dockerfilePath ?? "",
    dockerContext: source.git?.dockerContext ?? "",
    gitRegistryCredentialId: source.git?.registryCredentialId ?? "",
    buildFilterPaths: source.git?.buildFilter?.paths ?? [],
    buildFilterIgnored: source.git?.buildFilter?.ignoredPaths ?? [],
    imageUrl: source.image?.imageUrl ?? "",
    imageRegistryCredentialId: source.image?.registryCredentialId ?? "",
  };
}

type Draft = ReturnType<typeof initialDraft>;

/** What a save would send of a field: text trimmed, a list row by row. */
const comparable = (value: string | string[]) =>
  typeof value === "string" ? value.trim() : JSON.stringify(value);

/** What the draft's source fields get wrong, each as its field shows it. */
function draftFieldErrors(draft: Draft, isGit: boolean, isDocker: boolean) {
  return {
    gitRepoValid:
      !isGit ||
      (draft.repoUrl.trim() !== "" &&
        isValidGitUrl(draft.repoUrl.trim()) &&
        parseGitHubPage(draft.repoUrl.trim())?.file !== true),
    imageValid:
      isGit ||
      (draft.imageUrl.trim() !== "" &&
        isValidDockerImageRef(draft.imageUrl.trim())),
    rootDirErr:
      isGit && draft.rootDir.trim() ? rootDirError(draft.rootDir) : null,
    dockerfileErr:
      isDocker && draft.dockerfilePath.trim()
        ? relativePathError(draft.dockerfilePath)
        : null,
    dockerContextErr:
      isDocker && draft.dockerContext.trim()
        ? rootDirError(draft.dockerContext)
        : null,
    buildFilterInvalid:
      isGit &&
      [...draft.buildFilterPaths, ...draft.buildFilterIgnored].some(
        (p) => p.trim() !== "" && buildFilterPatternError(p) !== null,
      ),
  };
}

type DraftFieldErrors = ReturnType<typeof draftFieldErrors>;

/**
 * Render looks a branch up before it saves one (w2/m863): a branch, or the
 * repository it names, that this save changes, or null when it changes neither.
 */
function branchLookupTarget(
  source: BuildSourceView,
  draft: Draft,
  gitRepoValid: boolean,
) {
  return source.kind === "git" &&
    gitRepoValid &&
    draft.branch.trim() !== "" &&
    (draft.repoUrl.trim() !== (source.git?.repoUrl ?? "").trim() ||
      draft.branch.trim() !== (source.git?.branch ?? "").trim())
    ? { repo: draft.repoUrl.trim(), branch: draft.branch.trim() }
    : null;
}

/**
 * The fields Render asks about before the page is left (w39/m4): not the
 * repository, the runtime or an image, which it edits in dialogs of its own.
 */
function useUnsavedSettingsFieldWarnings(
  t: Translate,
  unsaved: (field: keyof Draft) => boolean,
  isGit: boolean,
  isDocker: boolean,
) {
  useUnsavedFieldWarning(
    unsaved("name"),
    t("buildSources.fieldName"),
    "bds-settings-name",
  );
  useUnsavedFieldWarning(
    unsaved("branch"),
    t("buildSources.fieldBranch"),
    "bds-settings-branch",
  );
  useUnsavedFieldWarning(
    isGit && !isDocker && unsaved("buildCommand"),
    t("services.createFieldBuildCommand"),
    "bds-settings-build-command",
  );
  useUnsavedFieldWarning(
    isDocker && unsaved("dockerfilePath"),
    t("services.dockerfilePathLabel"),
    "bds-settings-dockerfile",
  );
  useUnsavedFieldWarning(
    isDocker && unsaved("dockerContext"),
    t("services.dockerContextLabel"),
    "bds-settings-docker-context",
  );
  useUnsavedFieldWarning(
    isDocker && unsaved("gitRegistryCredentialId"),
    t("services.createRegistryCredentialLabel"),
    "bds-settings-git-registry",
  );
  useUnsavedFieldWarning(
    unsaved("rootDir"),
    t("services.createFieldRootDir"),
    "bds-settings-root-dir",
  );
  useUnsavedFieldWarning(
    unsaved("buildFilterPaths") || unsaved("buildFilterIgnored"),
    t("services.buildFilterLabel"),
    "bds-settings-build-filters",
  );
}

/** The field of `form` that has the focus: Enter there saves. */
function focusedField(form: HTMLElement | null): HTMLInputElement | null {
  const focused = document.activeElement;
  return form?.contains(focused) && focused?.matches("input, textarea")
    ? (focused as HTMLInputElement)
    : null;
}

/** Finds `field` in the form as saved. A save drops the blank paths, so a path
 *  has moved up by those above it, and the next one is in a blank one's place.
 *  Call it while the blank ones are still drawn. */
function fieldOnceSaved(field: HTMLInputElement): FindControl {
  const list = field.closest<HTMLElement>("[data-path-list]");
  if (!list) return () => field;
  const rows = () => [...list.querySelectorAll("input")];
  const above = rows().slice(0, rows().indexOf(field));
  const index = above.filter((row) => row.value.trim() !== "").length;
  return () => rows()[index] ?? rows().at(-1) ?? firstControl(list);
}

/**
 * Settings & Safe Delete tab (`/build-sources/$buildSourceId/settings`,
 * `w2/m614/t006`): persists edits via `updateBuildSource` without triggering a
 * build, displays immutable identity fields, and guards deletion while any
 * service remains linked.
 */
export function BuildSourceSettingsTab() {
  const { buildSource } = useBuildSourceDetailContext();
  return <BuildSourceSettingsForm key={buildSource.id} source={buildSource} />;
}

function BuildSourceSettingsForm({ source }: { source: BuildSourceView }) {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  const { canCreate } = capabilities;
  const createReasonKey = capabilities.reasonKey("can_create");
  const createReason = createReasonKey ? t(createReasonKey) : undefined;
  const {
    update,
    busy: saving,
    nameTaken,
    clearNameTaken,
  } = useUpdateBuildSource();

  const [draft, setDraft] = useState(() => initialDraft(source));
  const nameRef = useRef<HTMLInputElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const focusField = useFocusNext();
  const [verifyBranch, setVerifyBranch] = useState<string | null>(null);

  const isGit = source.kind === "git";
  const isDocker = isGit && draft.runtime === "docker";
  const fieldsDisabled = !canCreate || saving;

  const patch = (next: Partial<Draft>) =>
    setDraft((prev) => ({ ...prev, ...next }));

  const showNameInvalid = isInvalidLabel(draft.name);
  const showNameTaken = isValidLabel(draft.name) && nameTaken;
  const errors = draftFieldErrors(draft, isGit, isDocker);

  const saved = initialDraft(source);
  const edited = (field: keyof Draft) =>
    field === "buildCommand"
      ? commandText(draft.buildCommand) !== commandText(saved.buildCommand)
      : comparable(draft[field]) !== comparable(saved[field]);
  const dirty = (Object.keys(saved) as (keyof Draft)[]).some(edited);

  const branchTarget = branchLookupTarget(source, draft, errors.gitRepoValid);
  const branchCheck = useBranchCheck(branchTarget);

  const unsaved = (field: keyof Draft) =>
    !saving && !branchCheck.checking && edited(field);
  useUnsavedSettingsFieldWarnings(t, unsaved, isGit, isDocker);

  const valid =
    isValidLabel(draft.name) &&
    !showNameTaken &&
    !branchCheck.held &&
    errors.gitRepoValid &&
    errors.imageValid &&
    !errors.rootDirErr &&
    !errors.dockerfileErr &&
    !errors.dockerContextErr &&
    !errors.buildFilterInvalid;

  const canSave =
    canCreate && dirty && valid && !saving && !branchCheck.checking;

  function buildVariables(
    branch: string,
    verified?: VerifyRootDirValues,
  ): UpdateBuildSourceMutationVariables {
    const variables: UpdateBuildSourceMutationVariables = {
      id: source.id,
      ...(draft.name.trim() !== source.name ? { name: draft.name.trim() } : {}),
    };

    if (isGit) {
      const paths = draft.buildFilterPaths.map((p) => p.trim()).filter(Boolean);
      const ignoredPaths = draft.buildFilterIgnored
        .map((p) => p.trim())
        .filter(Boolean);
      const rootDir = verified ? verified.rootDir : draft.rootDir.trim();
      const buildCommand = verified
        ? verified.buildCommand
        : commandText(draft.buildCommand);
      const dockerfilePath = verified
        ? verified.dockerfilePath
        : draft.dockerfilePath.trim();
      const dockerContext = verified
        ? verified.dockerContext
        : draft.dockerContext.trim();
      variables.git = {
        repoUrl: draft.repoUrl.trim(),
        branch,
        runtime: draft.runtime,
        rootDir,
        ...(isDocker
          ? {
              dockerfilePath,
              dockerContext,
              registryCredentialId: draft.gitRegistryCredentialId.trim(),
            }
          : {
              buildCommand,
            }),
        buildFilter: { paths, ignoredPaths },
      };
    } else {
      variables.image = {
        imageUrl: draft.imageUrl.trim(),
        registryCredentialId: draft.imageRegistryCredentialId.trim(),
      };
    }

    return variables;
  }

  async function persist(variables: UpdateBuildSourceMutationVariables) {
    // Save stays off once all is saved.
    const focusNext = focusAfterPress();
    // Enter in a field: the save turns the field off for a while.
    const field = focusedField(formRef.current);
    const updated = await update(variables);
    if (updated) {
      setDraft(initialDraft(updated));
      focusNext(() => nameRef.current);
    }
    if (field) focusField(updated ? fieldOnceSaved(field) : () => field);
    return Boolean(updated);
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    if (!canSave) return;

    let branch = draft.branch.trim();
    if (isGit) {
      if (branchTarget) {
        const checked = await branchCheck.check();
        if (checked === null) return;
        // The repository's own spelling is the one saved, as on Render.
        branch = checked;
        if (checked !== branchTarget.branch) patch({ branch: checked });
      }
      const rootDirChanged =
        draft.rootDir.trim() !== (source.git?.rootDir ?? "").trim();
      if (rootDirChanged) {
        setVerifyBranch(branch);
        return;
      }
    }

    await persist(buildVariables(branch));
  }

  async function handleVerifyRootDirSubmit(values: VerifyRootDirValues) {
    const ok = await persist(
      buildVariables(verifyBranch ?? draft.branch.trim(), values),
    );
    if (ok) {
      setVerifyBranch(null);
    }
  }

  return (
    <div data-region="build-settings" className="space-y-6">
      <BuildSourceIdentityCard source={source} />

      {/* Editable configuration */}
      <form ref={formRef} onSubmit={(e) => void handleSave(e)}>
        <Card>
          <CardHeader>
            <CardTitle>{t("buildSources.settingsConfigTitle")}</CardTitle>
            <CardDescription>
              {t("buildSources.settingsNoBuildNote")}
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-5">
            <div className="space-y-2">
              <Label htmlFor="bds-settings-name">
                {t("buildSources.fieldName")}
              </Label>
              <Input
                ref={nameRef}
                id="bds-settings-name"
                value={draft.name}
                disabled={fieldsDisabled}
                onChange={(e) => {
                  clearNameTaken();
                  patch({ name: e.target.value });
                }}
                aria-invalid={showNameInvalid || showNameTaken}
                aria-describedby={
                  showNameInvalid || showNameTaken
                    ? "bds-settings-name-error"
                    : undefined
                }
                autoComplete="off"
              />
              {showNameInvalid ? (
                <LabelError id="bds-settings-name-error" value={draft.name} />
              ) : showNameTaken ? (
                <p
                  id="bds-settings-name-error"
                  role="alert"
                  className="text-destructive text-sm"
                >
                  {t("buildSources.errorNameTaken", {
                    name: draft.name.trim(),
                  })}
                </p>
              ) : null}
            </div>

            {isGit ? (
              <GitSourceFields
                draft={draft}
                patch={patch}
                disabled={fieldsDisabled}
                isDocker={isDocker}
                errors={errors}
                branchError={branchCheck.error}
              />
            ) : (
              <ImageSourceFields
                draft={draft}
                patch={patch}
                disabled={fieldsDisabled}
                imageValid={errors.imageValid}
              />
            )}
          </CardContent>
          <CardFooter className="flex flex-wrap items-center justify-between gap-2 border-t pt-4">
            {createReason ? (
              <p className="text-muted-foreground text-xs">{createReason}</p>
            ) : (
              <span />
            )}
            <div className="flex items-center gap-2">
              {dirty ? (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={saving}
                  onClick={() => {
                    clearNameTaken();
                    setDraft(initialDraft(source));
                  }}
                >
                  {t("common.cancel")}
                </Button>
              ) : null}
              <PermissionTooltip reason={createReason}>
                <Button type="submit" size="sm" disabled={!canSave}>
                  {saving || branchCheck.checking ? (
                    <Loader2
                      className="size-4 animate-spin"
                      aria-hidden="true"
                    />
                  ) : (
                    <Save className="size-4" aria-hidden="true" />
                  )}
                  {saving || branchCheck.checking
                    ? t("buildSources.settingsSaving")
                    : t("buildSources.settingsSaveButton")}
                </Button>
              </PermissionTooltip>
            </div>
          </CardFooter>
        </Card>
      </form>

      {isGit ? (
        <VerifyRootDirDialog
          open={verifyBranch !== null}
          onOpenChange={(next) => {
            if (!next) setVerifyBranch(null);
          }}
          kind={isDocker ? "build-source-docker" : "build-source-native"}
          busy={saving}
          contentTestId="artifactSourceRootDir-modal-content"
          initial={{
            rootDir: draft.rootDir.trim(),
            buildCommand: draft.buildCommand,
            dockerfilePath: draft.dockerfilePath,
            dockerContext: draft.dockerContext,
          }}
          onSubmit={handleVerifyRootDirSubmit}
        />
      ) : null}

      <BuildSourceDangerZone
        source={source}
        canCreate={canCreate}
        createReason={createReason}
      />
    </div>
  );
}

/** Immutable identity metadata: the id, the data center and the project. */
function BuildSourceIdentityCard({ source }: { source: BuildSourceView }) {
  const { t } = useTranslations();
  const { projects } = useProjects({ poll: false });
  const project = source.projectId
    ? projects.find((p) => p.id === source.projectId)
    : undefined;
  const dataCenter = source.dataCenter
    ? dataCenterLabel(source.dataCenter, t)
    : null;

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("buildSources.settingsIdentityTitle")}</CardTitle>
        <CardDescription>
          {t("buildSources.settingsIdentityDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <dl className="grid grid-cols-1 gap-4 text-sm sm:grid-cols-3">
          <div className="space-y-1">
            <dt className="text-muted-foreground text-xs">
              {t("buildSources.settingsFieldId")}
            </dt>
            <dd className="inline-flex items-center gap-1 font-mono text-xs font-medium">
              <span className="break-all">{source.id}</span>
              <CopyButton
                value={source.id}
                label={t("buildSources.copyId")}
                successText={t("buildSources.copied")}
                errorText={t("buildSources.copyError")}
              />
            </dd>
          </div>

          {dataCenter ? (
            <div className="space-y-1">
              <dt className="text-muted-foreground text-xs">
                {t("common.dataCenterLabel")}
              </dt>
              <dd className="font-medium">{dataCenter}</dd>
            </div>
          ) : null}

          <div className="space-y-1">
            <dt className="text-muted-foreground text-xs">
              {t("buildSources.colProject")}
            </dt>
            <dd className="font-medium">
              {source.projectId ? (
                <Link
                  to="/project/$projectId"
                  params={{ projectId: source.projectId }}
                  className="inline-flex items-center gap-1 hover:underline"
                >
                  <FolderKanban className="size-3.5" aria-hidden="true" />
                  {project?.name ?? source.projectId}
                </Link>
              ) : (
                t("buildSources.workspaceScope")
              )}
            </dd>
          </div>
        </dl>
      </CardContent>
    </Card>
  );
}

/** The draft and its setter, as a block of source fields edits them. */
interface DraftFieldsProps {
  draft: Draft;
  patch: (next: Partial<Draft>) => void;
  disabled: boolean;
}

/**
 * A git source's fields: repository, branch, runtime, the runtime's build
 * fields (a build command, or Docker's paths and registry credential), root
 * directory and build filters.
 */
function GitSourceFields({
  draft,
  patch,
  disabled,
  isDocker,
  errors,
  branchError,
}: DraftFieldsProps & {
  isDocker: boolean;
  errors: DraftFieldErrors;
  branchError: string | null;
}) {
  const { t } = useTranslations();
  const { gitRepoValid, rootDirErr, dockerfileErr, dockerContextErr } = errors;
  const buildCommandPlaceholder = isNativeRuntime(draft.runtime)
    ? RUNTIME_COMMANDS[draft.runtime].build
    : "";

  return (
    <>
      <div className="space-y-2">
        <Label htmlFor="bds-settings-repo">
          {t("buildSources.settingsFieldRepoUrl")}
        </Label>
        <Input
          id="bds-settings-repo"
          value={draft.repoUrl}
          disabled={disabled}
          onChange={(e) => patch({ repoUrl: e.target.value })}
          className="font-mono"
          aria-invalid={!gitRepoValid}
          aria-describedby={
            !gitRepoValid ? "bds-settings-repo-error" : undefined
          }
          autoComplete="off"
        />
        {!gitRepoValid ? (
          <p
            id="bds-settings-repo-error"
            role="alert"
            className="text-destructive text-xs"
          >
            {t("buildSources.settingsInvalidRepoUrl")}
          </p>
        ) : null}
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="space-y-2">
          <Label htmlFor="bds-settings-branch">
            {t("buildSources.fieldBranch")}
          </Label>
          <Input
            id="bds-settings-branch"
            value={draft.branch}
            disabled={disabled}
            onChange={(e) => patch({ branch: e.target.value })}
            className="font-mono"
            autoComplete="off"
            aria-invalid={branchError !== null || undefined}
            aria-describedby={
              branchError !== null ? "bds-settings-branch-error" : undefined
            }
          />
          {branchError !== null ? (
            <p
              id="bds-settings-branch-error"
              role="alert"
              className="text-destructive text-xs"
            >
              {branchError}
            </p>
          ) : null}
        </div>

        <div className="space-y-2">
          <Label htmlFor="bds-settings-runtime">
            {t("buildSources.fieldRuntime")}
          </Label>
          <Select
            value={draft.runtime}
            disabled={disabled}
            onValueChange={(value) => patch({ runtime: value as GitRuntime })}
          >
            <SelectTrigger id="bds-settings-runtime">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {RUNTIME_DEFS.map(({ id, labelKey }) => (
                <SelectItem key={id} value={id}>
                  {t(labelKey)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      </div>

      {!isDocker ? (
        <div className="space-y-2">
          <Label htmlFor="bds-settings-build-command">
            {t("services.createFieldBuildCommand")}
          </Label>
          <ShellCommandTextarea
            id="bds-settings-build-command"
            value={draft.buildCommand}
            disabled={disabled}
            onChange={(e) => patch({ buildCommand: e.target.value })}
            placeholder={buildCommandPlaceholder}
          />
        </div>
      ) : (
        <>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="bds-settings-dockerfile">
                {t("services.dockerfilePathLabel")}
              </Label>
              <Input
                id="bds-settings-dockerfile"
                value={draft.dockerfilePath}
                disabled={disabled}
                onChange={(e) => patch({ dockerfilePath: e.target.value })}
                placeholder="./Dockerfile"
                className="font-mono"
                aria-invalid={Boolean(dockerfileErr)}
                aria-describedby={
                  dockerfileErr ? "bds-settings-dockerfile-error" : undefined
                }
                autoComplete="off"
              />
              {dockerfileErr ? (
                <p
                  id="bds-settings-dockerfile-error"
                  role="alert"
                  className="text-destructive text-xs"
                >
                  {t(dockerfileErr)}
                </p>
              ) : null}
            </div>

            <div className="space-y-2">
              <Label htmlFor="bds-settings-docker-context">
                {t("services.dockerContextLabel")}
              </Label>
              <Input
                id="bds-settings-docker-context"
                value={draft.dockerContext}
                disabled={disabled}
                onChange={(e) => patch({ dockerContext: e.target.value })}
                placeholder="."
                className="font-mono"
                aria-invalid={Boolean(dockerContextErr)}
                aria-describedby={
                  dockerContextErr
                    ? "bds-settings-docker-context-error"
                    : undefined
                }
                autoComplete="off"
              />
              {dockerContextErr ? (
                <p
                  id="bds-settings-docker-context-error"
                  role="alert"
                  className="text-destructive text-xs"
                >
                  {t(dockerContextErr)}
                </p>
              ) : null}
            </div>
          </div>

          <div className="space-y-2">
            <Label htmlFor="bds-settings-git-registry">
              {t("services.createRegistryCredentialLabel")}
            </Label>
            <RegistryCredentialSelect
              id="bds-settings-git-registry"
              hideLabel
              disabled={disabled}
              value={draft.gitRegistryCredentialId}
              onValueChange={(gitRegistryCredentialId) =>
                patch({ gitRegistryCredentialId })
              }
              description={t("buildSources.fieldGitRegistryDescription")}
            />
          </div>
        </>
      )}

      <div className="space-y-2">
        <Label htmlFor="bds-settings-root-dir">
          {t("services.createFieldRootDir")}
        </Label>
        <Input
          id="bds-settings-root-dir"
          value={draft.rootDir}
          disabled={disabled}
          onChange={(e) => patch({ rootDir: e.target.value })}
          placeholder={t("services.createFieldRootDirPlaceholder")}
          className="font-mono"
          aria-invalid={Boolean(rootDirErr)}
          aria-describedby={
            rootDirErr ? "bds-settings-root-dir-error" : undefined
          }
          autoComplete="off"
        />
        {rootDirErr ? (
          <p
            id="bds-settings-root-dir-error"
            role="alert"
            className="text-destructive text-xs"
          >
            {t(rootDirErr)}
          </p>
        ) : null}
      </div>

      <BuildFilterFields draft={draft} patch={patch} disabled={disabled} />
    </>
  );
}

/** A git source's Build Filters: the included and the ignored path lists. */
function BuildFilterFields({ draft, patch, disabled }: DraftFieldsProps) {
  const { t } = useTranslations();
  const patternError = (value: string) => {
    const reason = buildFilterPatternError(value);
    return reason ? t(reason) : null;
  };

  return (
    <div id="bds-settings-build-filters" className="space-y-3 border-t pt-4">
      <div>
        <p className="text-sm font-medium">{t("services.buildFilterLabel")}</p>
        <p className="text-muted-foreground text-xs">
          {t("services.buildFilterHint")}
        </p>
      </div>
      <div className="space-y-4">
        <PathList
          title={t("services.buildFilterIncludedTitle")}
          hint={t("services.buildFilterIncludedHint")}
          placeholder={t("services.buildFilterIncludedPlaceholder")}
          addLabel={t("services.buildFilterAddIncluded")}
          removeLabel={t("services.buildFilterRemoveIncluded")}
          values={draft.buildFilterPaths}
          disabled={disabled}
          onChange={(buildFilterPaths) => patch({ buildFilterPaths })}
          validate={patternError}
        />
        <PathList
          title={t("services.buildFilterIgnoredTitle")}
          hint={t("services.buildFilterIgnoredHint")}
          placeholder={t("services.buildFilterIgnoredPlaceholder")}
          addLabel={t("services.buildFilterAddIgnored")}
          removeLabel={t("services.buildFilterRemoveIgnored")}
          values={draft.buildFilterIgnored}
          disabled={disabled}
          onChange={(buildFilterIgnored) => patch({ buildFilterIgnored })}
          validate={patternError}
        />
      </div>
    </div>
  );
}

/** An image source's fields: the image URL and its registry credential. */
function ImageSourceFields({
  draft,
  patch,
  disabled,
  imageValid,
}: DraftFieldsProps & { imageValid: boolean }) {
  const { t } = useTranslations();

  return (
    <>
      <div className="space-y-2">
        <Label htmlFor="bds-settings-image-url">
          {t("services.createImageLabel")}
        </Label>
        <Input
          id="bds-settings-image-url"
          value={draft.imageUrl}
          disabled={disabled}
          onChange={(e) => patch({ imageUrl: e.target.value })}
          className="font-mono"
          aria-invalid={!imageValid}
          aria-describedby={
            !imageValid ? "bds-settings-image-url-error" : undefined
          }
          autoComplete="off"
        />
        {!imageValid ? (
          <p
            id="bds-settings-image-url-error"
            role="alert"
            className="text-destructive text-xs"
          >
            {t("buildSources.settingsInvalidImageUrl")}
          </p>
        ) : null}
      </div>

      <div className="space-y-2">
        <Label htmlFor="bds-settings-image-registry">
          {t("services.createRegistryCredentialLabel")}
        </Label>
        <RegistryCredentialSelect
          id="bds-settings-image-registry"
          hideLabel
          disabled={disabled}
          value={draft.imageRegistryCredentialId}
          onValueChange={(imageRegistryCredentialId) =>
            patch({ imageRegistryCredentialId })
          }
          description={t("services.createRegistryCredentialDescription")}
        />
      </div>
    </>
  );
}

/**
 * Danger Zone: deletes the build source behind its sudo phrase, refused while
 * any service is still linked to it.
 */
function BuildSourceDangerZone({
  source,
  canCreate,
  createReason,
}: {
  source: BuildSourceView;
  canCreate: boolean;
  createReason: string | undefined;
}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { remove, busy: deleting } = useDeleteBuildSource();
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [confirmText, setConfirmText] = useState("");

  const expectedPhrase = buildSourceSudoDeletePhrase(source.name);
  const hasLinkedServices = source.serviceLinks.length > 0;
  const deleteMatches = sudoCommandMatches(confirmText, expectedPhrase);

  async function handleDelete() {
    if (!deleteMatches || deleting || hasLinkedServices || !canCreate) return;
    const deleted = await remove(source.id, source.name);
    if (!deleted) return;
    setDeleteOpen(false);
    // An edit to a build source that is gone has nothing left to keep.
    void navigate({
      to: "/build-sources",
      replace: true,
      ignoreBlocker: true,
    });
  }

  return (
    <Card className="border-destructive/50" data-region="build-danger-zone">
      <CardHeader>
        <CardTitle className="text-destructive">
          {t("buildSources.dangerZoneTitle")}
        </CardTitle>
        <CardDescription>
          {t("buildSources.dangerZoneDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {hasLinkedServices ? (
          <Alert data-testid="delete-blocked-linked-services">
            <AlertTriangle className="size-4" aria-hidden="true" />
            <AlertTitle>
              {t("buildSources.deleteBlockedTitle", {
                count: source.serviceLinks.length,
              })}
            </AlertTitle>
            <AlertDescription className="space-y-2">
              <p>{t("buildSources.deleteBlockedDescription")}</p>
              <ul className="space-y-1 text-xs">
                {source.serviceLinks.map((svc) => (
                  <li key={svc.id}>
                    <Link
                      to="/services/$serviceId/settings"
                      params={{ serviceId: svc.id }}
                      className="text-primary inline-flex items-center gap-1 font-medium hover:underline"
                    >
                      {shownName(svc.name, svc.id)}
                      <ExternalLink className="size-3" aria-hidden="true" />
                    </Link>
                  </li>
                ))}
              </ul>
            </AlertDescription>
          </Alert>
        ) : null}

        <PermissionTooltip reason={createReason}>
          <Button
            type="button"
            variant="destructive"
            disabled={!canCreate || hasLinkedServices || deleting}
            onClick={() => {
              setConfirmText("");
              setDeleteOpen(true);
            }}
          >
            {t("buildSources.deleteButton")}
          </Button>
        </PermissionTooltip>
      </CardContent>

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={(next) => {
          setDeleteOpen(next);
          if (!next) setConfirmText("");
        }}
        title={t("buildSources.deleteConfirmTitle", { name: source.name })}
        description={t("buildSources.deleteConfirmBody")}
        cancelLabel={t("common.cancel")}
        confirmLabel={
          <>
            {deleting ? (
              <Loader2 className="animate-spin" aria-hidden="true" />
            ) : null}
            {t("buildSources.deleteConfirmButton")}
          </>
        }
        confirmDisabled={!deleteMatches || deleting}
        pending={deleting}
        closeOnConfirm={false}
        onConfirm={() => void handleDelete()}
      >
        <SudoCommandField
          id="build-source-delete-confirm"
          promptKey="buildSources.deleteConfirmPrompt"
          phrase={expectedPhrase}
          value={confirmText}
          onValueChange={setConfirmText}
        />
      </ConfirmDialog>
    </Card>
  );
}
