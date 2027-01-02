import { useMemo, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { AlertTriangle, ArrowLeft } from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import {
  CREATE_INPUT_CLASS,
  CREATE_SELECT_CLASS,
  CreateActionBar,
  CreateAdvanced,
  CreateField,
  CreateFields,
  CreateForm,
  CreateSection,
  CreateSelectField,
} from "@/common/components/create-form";
import { CreateTextField } from "@/common/components/create-text-field";
import { useCreatePress } from "@/common/hooks/use-create-press";
import { goToField } from "@/common/lib/go-to-field";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { LabelError } from "@/common/components/label-error";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
import { Checkbox } from "@/common/components/ui/checkbox";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { useTranslations } from "@/common/hooks/use-translations";
import { dataCenterLabel } from "@/common/lib/data-center";
import { CreateDataCenterField } from "@/common/components/create-data-center-field";
import {
  isInvalidLabel,
  isValidLabel,
} from "@/common/lib/utils/resource-label";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useWorkspaceFormVisibility } from "@/features/capabilities/hooks/use-workspace-form-visibility";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import { useProjects } from "@/features/projects/hooks/use-projects";
import { PathList } from "@/features/services/components/build-deploy-section";
import { CreateEnvVarEditor } from "@/features/services/components/create-env-var-editor";
import { CreateSecretFileEditor } from "@/features/services/components/create-secret-file-editor";
import { CreateSourceSummary } from "@/features/services/components/create-source-summary";
import { RegistryCredentialSelect } from "@/features/services/components/registry-credential-select";
import {
  ServiceSourcePicker,
  type SourceTab,
} from "@/features/services/components/service-source-picker";
import { useRepoField } from "@/features/services/hooks/use-repo-field";
import { useServices } from "@/features/services/hooks/use-services";
import { useBuildRuntimeFields } from "@/features/services/hooks/use-build-runtime-fields";
import { useSourceBranchAndFolder } from "@/features/services/hooks/use-source-branch";
import { buildFilterPatternError } from "@/features/services/lib/build-settings-validation";
import {
  RUNTIME_COMMANDS,
  RUNTIME_DEFS,
  isNativeRuntime,
  type GitRuntime,
} from "@/features/services/lib/runtime";
import {
  SERVICE_TYPE_LABEL,
  deriveServiceType,
} from "@/features/services/lib/service-type";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { CreateBuildSourceRouteSkeleton } from "@/features/build-sources/components/build-source-skeletons";
import { useCreateBuildSource } from "@/features/build-sources/hooks/use-create-build-source";
import { useBranchCheck } from "@/features/git/hooks/use-branch-check";
import { useRepoRefusal } from "@/features/services/hooks/use-repo-refusal";
import { branchToCheck } from "@/features/git/lib/branch-lookup";
import {
  buildCreateBuildSourceParams,
  createBuildSourceEmptyFields,
  getCreateBuildSourceFieldErrors,
  isBuildSourceSourceChosen,
  isCreateBuildSourceSubmittable,
  isGitCreateTab,
  repoToSend,
  suggestBuildSourceName,
  type CreateBuildSourceFormState,
} from "@/features/build-sources/lib/create-build-source-input";
import { isLinkableServiceType } from "@/features/build-sources/lib/linkable-service-type";

const NONE_VALUE = "__none__";

export interface CreateBuildSourcePageProps {
  initialProjectId?: string;
}

/** What the Build Source is made from. */
type SourceFields = Pick<
  CreateBuildSourceFormState,
  "tab" | "selectedRepo" | "gitUrl" | "imageUrl" | "imageRegistryCredentialId"
> & { linkReading: boolean };

/** The fields below it, without the two a link can name
 *  (useSourceBranchAndFolder) and the runtime's own (useBuildRuntimeFields). */
interface FormFields extends Omit<
  CreateBuildSourceFormState,
  | keyof SourceFields
  | "branch"
  | "rootDir"
  | "name"
  | "runtime"
  | "buildCommand"
  | "dockerfilePath"
> {
  /** As typed; null while the form suggests one. */
  name: string | null;
}

const NO_SOURCE: SourceFields = {
  tab: "github",
  selectedRepo: null,
  gitUrl: "",
  linkReading: false,
  imageUrl: "",
  imageRegistryCredentialId: "",
};

function initialFormFields(initialProjectId?: string): FormFields {
  return {
    name: null,
    projectId: initialProjectId ?? null,
    dockerContext: "",
    gitRegistryCredentialId: "",
    buildFilterPaths: [],
    buildFilterIgnored: [],
    envVars: [],
    secretFiles: [],
    envGroupIds: [],
    serviceIds: [],
  };
}

/** What the chosen source names itself, for the form to suggest. */
function sourceName(source: SourceFields): string {
  if (source.tab === "github") return source.selectedRepo?.fullName ?? "";
  return source.tab === "git" ? source.gitUrl : source.imageUrl;
}

export function CreateBuildSourcePage({
  initialProjectId,
}: CreateBuildSourcePageProps) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { currentWorkspaceId } = useWorkspace();
  const {
    canCreate,
    loaded: capabilitiesLoaded,
    generation,
    allows,
    reasonKey,
  } = useCapabilities();
  const showForm = useWorkspaceFormVisibility({
    workspaceId: currentWorkspaceId,
    generation,
    loaded: capabilitiesLoaded,
    allowed: canCreate,
  });
  const { projects } = useProjects({ poll: false });
  const { services } = useServices({ poll: false });
  const { groups: envGroups } = useEnvGroups();

  const {
    create,
    busy,
    nameTaken,
    clearNameTaken,
    refusedRepo,
    partiallyLinked,
    clearPartiallyLinked,
  } = useCreateBuildSource();

  const [source, setSourceFields] = useState(NO_SOURCE);
  const [start] = useState(() => initialFormFields(initialProjectId));
  // Another repository or image starts the form afresh, as Render's does
  // (w3-routine/332).
  const { value: fields, update } = useRepoField(
    { ...source, image: source.imageUrl },
    { start },
  );
  const { branch, setBranch, rootDir, setRootDir, fillFromPage } =
    useSourceBranchAndFolder(source);
  const build = useBuildRuntimeFields(source, { branch, rootDir });
  const form: CreateBuildSourceFormState = {
    ...source,
    ...fields,
    runtime: build.runtime,
    buildCommand: build.buildCommand,
    dockerfilePath: build.dockerfilePath,
    branch,
    rootDir,
    name: fields.name ?? suggestBuildSourceName(sourceName(source)),
  };
  const [editingSource, setEditingSource] = useState(false);

  const isGit = isGitCreateTab(form.tab);
  const isDocker = isGit && form.runtime === "docker";
  const sourceChosen = isBuildSourceSourceChosen(form);
  const fieldErrors = getCreateBuildSourceFieldErrors(form);
  const showNameInvalid = isInvalidLabel(form.name);
  const showNameTaken = isValidLabel(form.name) && nameTaken;
  // Render looks a typed branch up before it creates (w2/m863).
  const branchTarget = branchToCheck(form);
  const branchCheck = useBranchCheck(branchTarget);
  const repoError = useRepoRefusal({
    refusedRepo,
    repo: repoToSend(form),
    errorId: "bds-repo-error",
  });
  const press = useCreatePress(
    !showNameTaken && isCreateBuildSourceSubmittable(form),
  );
  const empty = createBuildSourceEmptyFields(form);
  const nameMissing = press.pressed && empty.name;
  // What holds the button that is no field to fill in: Render's form is inert
  // until it has a source.
  const blocked = !canCreate
    ? { reason: t(reasonKey("can_create") ?? "capabilities.actionChecking") }
    : !sourceChosen
      ? { reason: t("buildSources.createBlockedSource") }
      : null;
  const submittable = blocked === null && !busy && !branchCheck.checking;

  const advancedInvalid = Boolean(
    (press.pressed && empty.envKey) ||
    fieldErrors.buildFilter ||
    fieldErrors.envVarsInvalid ||
    fieldErrors.secretFilesInvalid ||
    fieldErrors.secretFilesLimit,
  );

  const linkableServices = useMemo(
    () => services.filter((svc) => isLinkableServiceType(svc.type)),
    [services],
  );
  const serviceNameById = useMemo(
    () => new Map(services.map((svc) => [svc.id, shownName(svc.name, svc.id)])),
    [services],
  );
  // Render only allows workspace-level env groups (not environment-scoped ones)
  // to be linked into a Build Source's build-time environment.
  const workspaceEnvGroups = useMemo(
    () => envGroups.filter((group) => group.environmentId == null),
    [envGroups],
  );

  function patch(
    next: Partial<FormFields> | ((prev: FormFields) => Partial<FormFields>),
  ) {
    update((prev) => ({
      ...prev,
      ...(typeof next === "function" ? next(prev) : next),
    }));
  }

  function setSource(next: Partial<SourceFields>) {
    // Another source brings its own name and starts the form afresh.
    clearNameTaken();
    press.reset();
    setSourceFields((prev) => ({ ...prev, ...next }));
  }

  function handleTabChange(nextTab: SourceTab) {
    if (nextTab === "build-source") return;
    clearPartiallyLinked();
    setSource({ tab: nextTab });
  }

  function toggleEnvGroup(id: string) {
    patch((prev) => ({
      envGroupIds: prev.envGroupIds.includes(id)
        ? prev.envGroupIds.filter((item) => item !== id)
        : [...prev.envGroupIds, id],
    }));
  }

  function toggleService(id: string) {
    patch((prev) => ({
      serviceIds: prev.serviceIds.includes(id)
        ? prev.serviceIds.filter((item) => item !== id)
        : [...prev.serviceIds, id],
    }));
  }

  const patternError = (value: string) => {
    const reason = buildFilterPatternError(value);
    return reason ? t(reason) : null;
  };

  async function handleSubmit() {
    if (!submittable || currentWorkspaceId === null || !allows("can_create")) {
      return;
    }
    let branch = form.branch;
    if (branchTarget) {
      const checked = await branchCheck.check();
      if (checked === null) {
        goToField(document.getElementById("bds-branch"));
        return;
      }
      // The repository's own spelling is the one saved, as on Render.
      if (checked !== branchTarget.branch) {
        branch = checked;
        setBranch(branch);
      }
    }
    const built = await build.answered();
    if (!allows("can_create")) return;
    const created = await create(
      buildCreateBuildSourceParams({ ...form, ...built, branch }),
    );
    if (!created) return;
    await navigate({
      to: "/build-sources/$buildSourceId",
      params: { buildSourceId: created.id },
    });
  }

  const header = (
    <PageHeader
      leading={
        <Button variant="ghost" size="icon" asChild>
          <Link to="/build-sources" aria-label={t("buildSources.backToList")}>
            <ArrowLeft />
          </Link>
        </Button>
      }
      title={t("buildSources.createTitle")}
      description={t("buildSources.createDescription")}
    />
  );

  if (!showForm) {
    // The server never has the workspace's capabilities: until they are
    // read, the route's frame, which the form replaces in place (w1/247).
    if (!capabilitiesLoaded) return <CreateBuildSourceRouteSkeleton />;
    return (
      <DashboardLayout>
        <PageFrame width="standard" header={header}>
          <Card>
            <CardContent className="space-y-4 py-6">
              <p className="text-muted-foreground text-sm" role="status">
                {t("buildSources.createPermissionDenied")}
              </p>
              <Button asChild size="sm" variant="outline">
                <Link to="/build-sources">
                  <ArrowLeft aria-hidden="true" />
                  {t("buildSources.backToList")}
                </Link>
              </Button>
            </CardContent>
          </Card>
        </PageFrame>
      </DashboardLayout>
    );
  }

  const buildCommandPlaceholder = isNativeRuntime(form.runtime)
    ? RUNTIME_COMMANDS[form.runtime].build
    : "";

  return (
    <DashboardLayout>
      <CreateForm admits={press.admits} onSubmit={handleSubmit}>
        <PageFrame
          width="standard"
          header={header}
          footer={
            <CreateActionBar
              submitLabel={t("buildSources.createSubmit")}
              canSubmit={submittable}
              busy={busy || branchCheck.checking}
              cancelLabel={t("common.cancel")}
              onCancel={() => void navigate({ to: "/build-sources" })}
              blocked={blocked}
              errors={
                press.failed || branchCheck.error || repoError
                  ? t("common.createErrors")
                  : null
              }
            />
          }
        >
          {partiallyLinked ? (
            <Alert variant="destructive" role="alert">
              <AlertTriangle className="size-4" aria-hidden="true" />
              <AlertTitle>{t("buildSources.partiallyLinkedTitle")}</AlertTitle>
              <AlertDescription className="space-y-2">
                <p>
                  {t("buildSources.partiallyLinkedDescription", {
                    id: partiallyLinked.buildSourceId,
                  })}
                </p>
                {partiallyLinked.linkedServiceIds.length > 0 ? (
                  <p className="text-xs">
                    {t("buildSources.partiallyLinkedSucceeded", {
                      services: partiallyLinked.linkedServiceIds
                        .map((id) => serviceNameById.get(id) ?? id)
                        .join(", "),
                    })}
                  </p>
                ) : null}
                {partiallyLinked.failedServiceId ? (
                  <p className="text-xs">
                    {t("buildSources.partiallyLinkedFailed", {
                      service:
                        serviceNameById.get(partiallyLinked.failedServiceId) ??
                        partiallyLinked.failedServiceId,
                    })}
                  </p>
                ) : null}
                <div className="pt-1">
                  <Button asChild size="sm" variant="outline">
                    {partiallyLinked.buildSourceId ? (
                      <Link
                        to="/build-sources/$buildSourceId"
                        params={{
                          buildSourceId: partiallyLinked.buildSourceId,
                        }}
                      >
                        {t("buildSources.viewBuildSource")}
                      </Link>
                    ) : (
                      <Link to="/build-sources">
                        {t("buildSources.viewBuildSources")}
                      </Link>
                    )}
                  </Button>
                </div>
              </AlertDescription>
            </Alert>
          ) : null}

          <CreateFields>
            <div data-region="source-picker">
              <CreateField
                label={t("buildSources.fieldSource")}
                description={t("buildSources.fieldSourceDescription")}
                ownEnter
              >
                {form.tab === "github" &&
                form.selectedRepo &&
                !editingSource ? (
                  <CreateSourceSummary
                    repo={form.selectedRepo}
                    branch={form.branch || form.selectedRepo.defaultBranch}
                    onEdit={() => setEditingSource(true)}
                    error={repoError}
                    errorId="bds-repo-error"
                  />
                ) : (
                  <ServiceSourcePicker
                    titleKey={null}
                    primed
                    idPrefix="bds"
                    tab={form.tab}
                    onTabChange={handleTabChange}
                    selectedRepo={form.selectedRepo}
                    onSelectRepo={(selectedRepo) => {
                      setSource({ selectedRepo });
                      setEditingSource(false);
                    }}
                    gitUrl={form.gitUrl}
                    onGitUrlChange={(gitUrl, linkReading) =>
                      setSource({ gitUrl, linkReading })
                    }
                    onGitHubPage={fillFromPage}
                    repoError={repoError}
                    image={{
                      value: form.imageUrl,
                      onChange: (imageUrl) => setSource({ imageUrl }),
                      registryCredentialId: form.imageRegistryCredentialId,
                      onRegistryCredentialChange: (imageRegistryCredentialId) =>
                        setSource({ imageRegistryCredentialId }),
                    }}
                  />
                )}
              </CreateField>
            </div>

            <div data-region="details" className="space-y-8">
              <CreateField
                label={t("buildSources.fieldName")}
                htmlFor="bds-name"
                description={t("buildSources.fieldNameDescription")}
              >
                <Input
                  id="bds-name"
                  value={form.name}
                  onChange={(event) => {
                    clearNameTaken();
                    patch({ name: event.target.value });
                  }}
                  placeholder={t("buildSources.fieldNamePlaceholder")}
                  autoComplete="off"
                  aria-invalid={showNameInvalid || showNameTaken || nameMissing}
                  aria-describedby={
                    showNameInvalid || showNameTaken || nameMissing
                      ? "bds-name-error"
                      : undefined
                  }
                  className={CREATE_INPUT_CLASS}
                />
                {showNameInvalid ? (
                  <LabelError id="bds-name-error" value={form.name} />
                ) : showNameTaken || nameMissing ? (
                  <p
                    id="bds-name-error"
                    role="alert"
                    className="text-destructive text-sm"
                  >
                    {nameMissing
                      ? t("buildSources.errorNameRequired")
                      : t("buildSources.errorNameTaken", {
                          name: form.name.trim(),
                        })}
                  </p>
                ) : null}
              </CreateField>

              <CreateField
                label={t("buildSources.fieldProject")}
                htmlFor="bds-project"
                optional
                description={t("buildSources.fieldProjectDescription")}
              >
                <div>
                  <Select
                    value={form.projectId ?? NONE_VALUE}
                    onValueChange={(value) =>
                      patch({ projectId: value === NONE_VALUE ? null : value })
                    }
                  >
                    <SelectTrigger
                      id="bds-project"
                      className={CREATE_SELECT_CLASS}
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value={NONE_VALUE}>
                        {t("buildSources.fieldProjectNone")}
                      </SelectItem>
                      {projects.map((project) => (
                        <SelectItem key={project.id} value={project.id}>
                          {project.name}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              </CreateField>

              <CreateDataCenterField />
            </div>

            {isGit ? (
              <div data-region="build-settings" className="space-y-8">
                <CreateSelectField
                  id="bds-runtime"
                  label={t("buildSources.fieldRuntime")}
                  description={t("buildSources.fieldRuntimeDescription")}
                  value={form.runtime}
                  onValueChange={(value) =>
                    build.setRuntime(value as GitRuntime)
                  }
                >
                  {RUNTIME_DEFS.map(({ id, labelKey }) => (
                    <SelectItem key={id} value={id}>
                      {t(labelKey)}
                    </SelectItem>
                  ))}
                </CreateSelectField>

                <CreateTextField
                  id="bds-branch"
                  label={t("buildSources.fieldBranch")}
                  optional
                  value={form.branch}
                  onChange={setBranch}
                  placeholder={
                    (form.tab === "github" &&
                      form.selectedRepo?.defaultBranch) ||
                    t("services.createFieldBranchPlaceholder")
                  }
                  description={t("buildSources.fieldBranchDescription")}
                  error={branchCheck.error ?? undefined}
                />

                {!isDocker ? (
                  <CreateTextField
                    id="bds-build-command"
                    label={t("services.createFieldBuildCommand")}
                    command
                    value={form.buildCommand}
                    onChange={build.setBuildCommand}
                    placeholder={buildCommandPlaceholder}
                    description={t(
                      "services.createFieldBuildCommandDescription",
                    )}
                    error={
                      press.pressed && empty.buildCommand
                        ? t("buildSources.errorBuildCommandRequired")
                        : undefined
                    }
                  />
                ) : (
                  <>
                    <CreateTextField
                      id="bds-dockerfile-path"
                      label={t("services.dockerfilePathLabel")}
                      optional
                      mono
                      value={form.dockerfilePath}
                      onChange={build.setDockerfilePath}
                      placeholder="./Dockerfile"
                      description={t("services.dockerfilePathHint")}
                      error={
                        fieldErrors.dockerfilePath
                          ? t(fieldErrors.dockerfilePath)
                          : undefined
                      }
                    />
                    <CreateTextField
                      id="bds-docker-context"
                      label={t("services.dockerContextLabel")}
                      optional
                      mono
                      value={form.dockerContext}
                      onChange={(dockerContext) => patch({ dockerContext })}
                      placeholder="."
                      description={t("services.dockerContextHint")}
                      error={
                        fieldErrors.dockerContext
                          ? t(fieldErrors.dockerContext)
                          : undefined
                      }
                    />
                    <CreateField
                      label={t("services.createRegistryCredentialLabel")}
                      htmlFor="bds-git-registry-credential"
                      optional
                      description={t(
                        "buildSources.fieldGitRegistryDescription",
                      )}
                    >
                      <RegistryCredentialSelect
                        id="bds-git-registry-credential"
                        hideLabel
                        value={form.gitRegistryCredentialId}
                        onValueChange={(gitRegistryCredentialId) =>
                          patch({ gitRegistryCredentialId })
                        }
                        description={t(
                          "services.createRegistryCredentialDescription",
                        )}
                      />
                    </CreateField>
                  </>
                )}

                <CreateTextField
                  id="bds-root-dir"
                  label={t("services.createFieldRootDir")}
                  optional
                  mono
                  value={form.rootDir}
                  onChange={setRootDir}
                  placeholder={t("services.createFieldRootDirPlaceholder")}
                  description={t("services.createFieldRootDirHint")}
                  error={
                    fieldErrors.rootDir ? t(fieldErrors.rootDir) : undefined
                  }
                />

                <CreateAdvanced forceOpen={advancedInvalid}>
                  <CreateField
                    label={t("services.buildFilterLabel")}
                    optional
                    description={t("services.buildFilterHint")}
                    ownEnter
                  >
                    <div className="space-y-4">
                      <PathList
                        title={t("services.buildFilterIncludedTitle")}
                        hint={t("services.buildFilterIncludedHint")}
                        placeholder={t(
                          "services.buildFilterIncludedPlaceholder",
                        )}
                        addLabel={t("services.buildFilterAddIncluded")}
                        removeLabel={t("services.buildFilterRemoveIncluded")}
                        values={form.buildFilterPaths}
                        onChange={(buildFilterPaths) =>
                          patch({ buildFilterPaths })
                        }
                        validate={patternError}
                      />
                      <PathList
                        title={t("services.buildFilterIgnoredTitle")}
                        hint={t("services.buildFilterIgnoredHint")}
                        placeholder={t(
                          "services.buildFilterIgnoredPlaceholder",
                        )}
                        addLabel={t("services.buildFilterAddIgnored")}
                        removeLabel={t("services.buildFilterRemoveIgnored")}
                        values={form.buildFilterIgnored}
                        onChange={(buildFilterIgnored) =>
                          patch({ buildFilterIgnored })
                        }
                        validate={patternError}
                      />
                    </div>
                  </CreateField>

                  <CreateEnvVarEditor
                    id="bds-env"
                    rows={form.envVars}
                    onChange={(envVars) => patch({ envVars })}
                    showRequired={press.pressed}
                  />

                  <CreateSecretFileEditor
                    rows={form.secretFiles}
                    onChange={(secretFiles) => patch({ secretFiles })}
                    access="build-time-only"
                  />

                  <CreateField
                    label={t("buildSources.fieldEnvGroups")}
                    optional
                    description={t("buildSources.fieldEnvGroupsDescription")}
                  >
                    {workspaceEnvGroups.length === 0 ? (
                      <p className="text-muted-foreground text-sm">
                        {t("buildSources.fieldEnvGroupsEmpty")}
                      </p>
                    ) : (
                      <div className="space-y-2 rounded-md border p-3">
                        {workspaceEnvGroups.map((group) => {
                          const checked = form.envGroupIds.includes(group.id);
                          const checkboxId = `bds-env-group-${group.id}`;
                          return (
                            <div
                              key={group.id}
                              className="flex items-center gap-2.5"
                            >
                              <Checkbox
                                id={checkboxId}
                                checked={checked}
                                onCheckedChange={() => toggleEnvGroup(group.id)}
                              />
                              <Label
                                htmlFor={checkboxId}
                                className="min-w-0 flex-1 cursor-pointer font-normal"
                              >
                                <span className="truncate font-medium">
                                  {group.name}
                                </span>
                              </Label>
                            </div>
                          );
                        })}
                      </div>
                    )}
                  </CreateField>
                </CreateAdvanced>
              </div>
            ) : null}

            <div data-region="link-services">
              <CreateSection
                title={t("buildSources.linkServicesTitle")}
                description={t("buildSources.linkServicesDescription")}
              >
                {linkableServices.length === 0 ? (
                  <p className="text-muted-foreground text-sm">
                    {t("buildSources.linkServicesEmpty")}
                  </p>
                ) : (
                  <div className="space-y-2">
                    {linkableServices.map((service) => {
                      const checked = form.serviceIds.includes(service.id);
                      const checkboxId = `bds-service-${service.id}`;
                      const typeKey = deriveServiceType(service.type);
                      return (
                        <div
                          key={service.id}
                          className="flex items-center gap-3 rounded-md border px-3 py-2.5"
                        >
                          <Checkbox
                            id={checkboxId}
                            checked={checked}
                            onCheckedChange={() => toggleService(service.id)}
                          />
                          <Label
                            htmlFor={checkboxId}
                            className="flex min-w-0 flex-1 cursor-pointer flex-wrap items-center justify-between gap-2 font-normal"
                          >
                            <span className="truncate font-medium">
                              {shownName(service.name, service.id)}
                            </span>
                            <span className="flex shrink-0 items-center gap-1.5">
                              <Badge variant="outline">
                                {t(SERVICE_TYPE_LABEL[typeKey])}
                              </Badge>
                              {service.dataCenter ? (
                                <Badge variant="secondary">
                                  {dataCenterLabel(service.dataCenter, t)}
                                </Badge>
                              ) : null}
                            </span>
                          </Label>
                        </div>
                      );
                    })}
                  </div>
                )}
              </CreateSection>
            </div>
          </CreateFields>
        </PageFrame>
      </CreateForm>
    </DashboardLayout>
  );
}
