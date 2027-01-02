import { useCallback, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { CRON_MINIMUM_USD } from "@/common/lib/cron-minimum";
import { Loader2 } from "lucide-react";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame } from "@/common/components/page-frame";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import {
  CREATE_INPUT_CLASS,
  CREATE_SELECT_CLASS,
  CreateSwitch,
  CreateActionBar,
  CreateAdvanced,
  CreateCapLimitAlert,
  CreateField,
  CreateFields,
  CreateForm,
  CreateSelectField,
  PlanSummary,
} from "@/common/components/create-form";
import { CreateTextField } from "@/common/components/create-text-field";
import { useCreatePress } from "@/common/hooks/use-create-press";
import { heldByPlans, type CreateHeld } from "@/common/lib/create-held";
import { afterPress } from "@/common/lib/after-press";
import { goToField } from "@/common/lib/go-to-field";
import { cn } from "@/common/lib/utils/utils";
import {
  buildSourceDisplayLabel,
  type BuildSourceOption,
} from "@/features/services/hooks/use-build-sources";
import {
  CREATE_PLAN_ROWS,
  ComputePlanList,
} from "@/common/components/compute-plan-list";
import { useCreateService } from "@/features/services/hooks/use-create-service";
import { cronScheduleProblem } from "@/features/services/lib/cron";
import { describeCronRun } from "@/features/services/lib/cron-schedule-words";
import { commandPromptPrefix } from "@/features/services/lib/format";
import { CronScheduleHelp } from "@/features/services/components/cron-schedule-help";
import { CreateDataCenterField } from "@/common/components/create-data-center-field";
import { ProjectEnvironmentSelector } from "@/features/environments/components/project-environment-selector";
import { useFirstProject } from "@/features/projects/hooks/use-first-project";
import { RegistryCredentialSelect } from "@/features/services/components/registry-credential-select";
import { PathList } from "@/features/services/components/build-deploy-section";
import { useNewServiceForm } from "@/features/services/hooks/use-new-service-form";
import { RUNTIME_DEFS, type GitRuntime } from "@/features/services/lib/runtime";
import { ServiceSourcePicker } from "@/features/services/components/service-source-picker";
import { CreateSourceSummary } from "@/features/services/components/create-source-summary";
import { ServiceCreateHeader } from "@/features/services/components/service-create-header";
import { CreateEnvVarEditor } from "@/features/services/components/create-env-var-editor";
import { buildFilterPatternError } from "@/features/services/lib/build-settings-validation";
import { CreateSecretFileEditor } from "@/features/services/components/create-secret-file-editor";
import { CreateDiskFields } from "@/features/services/components/create-disk-fields";
import { CreateEnvGroupFields } from "@/features/services/components/create-env-group-fields";
import {
  buildCreateServiceInput,
  buildShape,
  createFormErrors,
  emptyFields,
  isSubmittable,
  repoToSend,
  secretFilesInvalid,
  sourceChosen,
  type BuildShape,
  type CreateFormErrors,
  type NewServiceForm,
} from "@/features/services/lib/create-service-input";
import {
  serviceTypeCreateCopy,
  type NewServiceSearch,
  type ServiceType,
} from "@/features/services/lib/create-context";
import { PlanTierSlots } from "@/common/components/datastore-plan-preview";
import { PlanCatalogUnavailable } from "@/common/components/plan-catalog-unavailable";
import {
  offersFreeTier,
  servicePlanSlotCount,
} from "@/features/services/lib/instance-type";
import { FreePlanNote } from "@/common/components/free-plan-note";
import type {
  ImageCheck,
  ImageCheckStatus,
} from "@/features/services/hooks/use-image-check";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import { useBranchCheck } from "@/features/git/hooks/use-branch-check";
import { useRepoRefusal } from "@/features/services/hooks/use-repo-refusal";
import { branchToCheck } from "@/features/git/lib/branch-lookup";

/** The create form's state and setters, as useNewServiceForm hands them out. */
type NewServiceFormState = ReturnType<typeof useNewServiceForm>;

/**
 * Render's service create page (render.com/web/new and its siblings, live
 * captures 2026-11-21), one template for all five types at Render's own
 * paths (`/web/new`, `/pserv/new`, `/worker/new`, `/cron/new`, `/static/new`):
 * the type is the page's heading, switched from the breadcrumb ("New Web
 * Service ▾", dashboard-breadcrumbs.tsx); Source Code comes first and
 * the settings appear once a source is chosen; rows run Name, Project, the
 * type's build and run fields, Compute, Environment Variables, then a
 * collapsed Advanced card; the type-specific Deploy button and the plan's
 * price ride the sticky action bar.
 */
export function NewServicePage({
  serviceType,
  search,
}: {
  /** The page's path names the type (Render's /web/new …). */
  serviceType: ServiceType;
  /** The Project/Environment context a contextual link passes. */
  search: NewServiceSearch;
}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const {
    create,
    dryRun,
    busy: creating,
    capLimit,
    freeHoursExhausted,
    nameConflict,
    clearNameConflict,
    imageRefusal,
    clearImageRefusal,
    refusedRepo,
  } = useCreateService();
  // The spent-Free-hours refusal answers the Deploy click at the foot of the
  // form, so it is brought into view above the sticky action bar when it
  // appears. Stable, so a re-render while it shows does not scroll again.
  const scrollIntoViewOnMount = useCallback(
    (el: HTMLDivElement | null) => el?.scrollIntoView?.({ block: "center" }),
    [],
  );
  const {
    form,
    set,
    setSource,
    setBranch,
    setRootDir,
    fillFromPage,
    setTab,
    setServiceType,
    imageCheck,
    buildSources,
    build,
    name,
    instanceTypes,
    catalog,
    envGroups,
  } = useNewServiceForm({ ...search, type: serviceType });
  const firstProject = useFirstProject({
    projectId: form.projectId,
    environmentId: form.environmentId,
    onPlaced: set,
  });
  // Render looks a typed branch up before it creates (w2/m863).
  const branchTarget = branchToCheck(form);
  const branchCheck = useBranchCheck(branchTarget);
  const repoError = useRepoRefusal({
    refusedRepo,
    repo: repoToSend(form),
    errorId: "svc-repo-error",
  });
  const busy = creating || firstProject.busy || branchCheck.checking;

  // The breadcrumb's type switcher moves between the five create paths, which
  // share one layout route: the page stays mounted and the draft survives the
  // switch (w6/045); the form follows the path's type.
  if (form.serviceType !== serviceType) setServiceType(serviceType);

  // The settings appear once a source is chosen and stay: correcting the
  // source later must not fold away what was already filled in.
  const chosen = sourceChosen(form);
  const [revealed, setRevealed] = useState(chosen);
  if (chosen && !revealed) setRevealed(true);

  const shape = buildShape(form);
  const imageHeld = shape.isImageSource && imageCheck.status !== "deployable";
  const fieldErrors = createFormErrors(form);
  const createCopy = serviceTypeCreateCopy(form.serviceType);

  const scheduleProblem =
    shape.isCronType && form.schedule.trim() !== ""
      ? cronScheduleProblem(form.schedule)
      : null;
  const showNameTaken = name.nameValid && (name.nameTaken || nameConflict);
  const press = useCreatePress(
    name.nameValid && !showNameTaken && isSubmittable(form),
  );
  const selectedPlan = instanceTypes.find((it) => it.id === form.plan);
  const blocked = deployHeld({
    t,
    chosen,
    imageHeld,
    imageStatus: imageCheck.status,
    planMissing: shape.showPlan && form.plan === "",
    catalogLoading: catalog.loading,
  });
  const canSubmit = blocked === null && !busy;

  async function handleSubmit() {
    if (!canSubmit) return;
    let branch = form.branch;
    if (branchTarget) {
      const checked = await branchCheck.check();
      if (checked === null) {
        goToField(document.getElementById("svc-branch"));
        return;
      }
      // The repository's own spelling is the one saved, as on Render.
      if (checked !== branchTarget.branch) {
        branch = checked;
        setBranch(branch);
      }
    }
    const built = await build.answered();
    const input = (environmentId?: string) =>
      buildCreateServiceInput({
        ...form,
        ...built,
        branch,
        environmentId: environmentId ?? null,
      });
    const result = await firstProject.create(
      (environmentId) => create(input(environmentId)),
      () => dryRun(input()),
    );
    if (!result) return;
    // A static site lands in its own tree: through `/services/…` the loader
    // would redirect it, a second address change (w1/240).
    const base = serviceBaseForType(form.serviceType);
    await (result.deployId
      ? navigate({
          to: `${base}/$serviceId/deploys/$deployId`,
          params: { serviceId: result.id, deployId: result.deployId },
        })
      : navigate({
          to: `${base}/$serviceId`,
          params: { serviceId: result.id },
        }));
  }

  return (
    <DashboardLayout>
      <CreateForm admits={press.admits} onSubmit={handleSubmit}>
        <PageFrame
          width="standard"
          header={<ServiceCreateHeader serviceType={form.serviceType} />}
          footer={
            revealed ? (
              <CreateActionBar
                submitLabel={t(createCopy.submitKey)}
                canSubmit={canSubmit}
                busy={busy}
                cancelLabel={t("services.createCancel")}
                onCancel={() => void navigate({ to: "/" })}
                summary={
                  shape.showPlan ? (
                    <PlanSummary
                      plan={selectedPlan}
                      runTimePricing={shape.isCronType}
                      loading={catalog.loading}
                    />
                  ) : null
                }
                blocked={blocked}
                errors={
                  press.failed || branchCheck.error || repoError
                    ? t("common.createErrors")
                    : null
                }
                // The image is checked again on every edit (w1/184).
                reserve={
                  shape.isImageSource
                    ? t("services.createBlockedImageChecking")
                    : null
                }
              />
            ) : undefined
          }
        >
          <CreateFields>
            <ServiceSourceField
              form={form}
              setSource={(patch) => {
                // Another source brings its own name and starts the form afresh.
                clearNameConflict();
                press.reset();
                setSource(patch);
              }}
              fillFromPage={fillFromPage}
              setTab={(tab) => {
                clearNameConflict();
                press.reset();
                setTab(tab);
              }}
              buildSources={buildSources}
              shape={shape}
              imageCheck={imageCheck}
              repoError={repoError}
              imageRefusal={imageRefusal}
              clearImageRefusal={clearImageRefusal}
            />

            {revealed ? (
              <>
                <ServiceNameField
                  name={name}
                  showNameTaken={showNameTaken}
                  clearNameConflict={clearNameConflict}
                  showRequired={press.pressed}
                />

                {firstProject.hidden ? null : (
                  <ProjectEnvironmentSelector
                    projectId={form.projectId}
                    environmentId={form.environmentId}
                    onProjectChange={(projectId) => set({ projectId })}
                    onEnvironmentChange={(environmentId) =>
                      set({ environmentId })
                    }
                  />
                )}

                <CreateDataCenterField />

                <ServiceBuildFields
                  form={form}
                  set={set}
                  setBranch={setBranch}
                  setRootDir={setRootDir}
                  build={build}
                  shape={shape}
                  fieldErrors={fieldErrors}
                  branchError={branchCheck.error}
                  scheduleProblem={scheduleProblem}
                  showRequired={press.pressed}
                />

                {shape.showPlan ? (
                  <ServicePlanField
                    form={form}
                    set={set}
                    shape={shape}
                    instanceTypes={instanceTypes}
                    catalog={catalog}
                  />
                ) : null}

                <CreateEnvVarEditor
                  id="svc-env"
                  rows={form.envVars}
                  onChange={(envVars) => set({ envVars })}
                  showRequired={press.pressed}
                />

                <ServiceAdvancedCard
                  form={form}
                  set={set}
                  build={build}
                  shape={shape}
                  fieldErrors={fieldErrors}
                  envGroups={envGroups}
                  showRequired={press.pressed}
                />

                {capLimit ? (
                  <CreateCapLimitAlert
                    title={t("services.capLimitTitle")}
                    message={capLimit}
                    upgradeLabel={t("services.capLimitUpgrade")}
                  />
                ) : null}
                {freeHoursExhausted ? (
                  <Alert variant="destructive" ref={scrollIntoViewOnMount}>
                    <AlertDescription>
                      {t("services.freeInstanceHoursExhausted")}
                    </AlertDescription>
                  </Alert>
                ) : null}
              </>
            ) : null}
          </CreateFields>
        </PageFrame>
      </CreateForm>
    </DashboardLayout>
  );
}

/**
 * What holds Deploy that is no field to fill in, in words for the bar: Render
 * has no form, and so no button, before there is a source it can deploy. Null
 * when Deploy can be pressed.
 */
function deployHeld({
  t,
  chosen,
  imageHeld,
  imageStatus,
  planMissing,
  catalogLoading,
}: {
  t: Translate;
  chosen: boolean;
  imageHeld: boolean;
  imageStatus: ImageCheckStatus;
  planMissing: boolean;
  catalogLoading: boolean;
}): CreateHeld | null {
  if (!chosen) return { reason: t("services.createBlockedSource") };
  if (imageHeld) {
    return {
      reason: t(
        imageStatus === "failed"
          ? "services.createBlockedImage"
          : "services.createBlockedImageChecking",
      ),
      fieldId: "svc-image",
    };
  }
  return planMissing ? heldByPlans(catalogLoading, t) : null;
}

/**
 * The Source Code row: a picked GitHub repository folds into a summary with
 * its Edit, and otherwise the source picker's tabs (GitHub, Public Git URL,
 * Existing Image, Build source) choose where the service comes from.
 */
function ServiceSourceField({
  form,
  setSource,
  fillFromPage,
  setTab,
  buildSources,
  shape,
  imageCheck,
  repoError,
  imageRefusal,
  clearImageRefusal,
}: {
  form: NewServiceForm;
  setSource: NewServiceFormState["setSource"];
  fillFromPage: NewServiceFormState["fillFromPage"];
  setTab: NewServiceFormState["setTab"];
  buildSources: NewServiceFormState["buildSources"];
  shape: BuildShape;
  imageCheck: ImageCheck;
  repoError: string | null;
  imageRefusal: string | null;
  clearImageRefusal: () => void;
}) {
  const { t } = useTranslations();
  const [editingSource, setEditingSource] = useState(false);
  return (
    <CreateField label={t("services.createSourceTitle")} ownEnter>
      {form.tab === "github" && form.selectedRepo && !editingSource ? (
        <CreateSourceSummary
          repo={form.selectedRepo}
          branch={form.branch || form.selectedRepo.defaultBranch}
          onEdit={() => setEditingSource(true)}
          error={repoError}
          errorId="svc-repo-error"
        />
      ) : (
        <ServiceSourcePicker
          titleKey={null}
          primed
          tab={form.tab}
          onTabChange={setTab}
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
          // A static site has no image source (ADR029): omitting the
          // prop is what removes the Existing Image tab, same as the
          // Blueprint caller.
          image={
            shape.isStaticType
              ? undefined
              : {
                  value: form.image,
                  onChange: (image) => {
                    clearImageRefusal();
                    setSource({ image });
                  },
                  serverError: imageRefusal,
                  registryCredentialId: form.registryCredentialId,
                  onRegistryCredentialChange: (imageRegistryCredentialId) =>
                    setSource({ imageRegistryCredentialId }),
                  check: { state: imageCheck, messages: "create" },
                }
          }
          buildSource={
            shape.isStaticType ? undefined : (
              <BuildSourceCreatePicker
                sources={buildSources.sources}
                loading={buildSources.loading}
                failed={buildSources.error !== undefined}
                value={form.buildSourceId ?? ""}
                selected={form.selectedBuildSource ?? null}
                onValueChange={(buildSourceId) => setSource({ buildSourceId })}
              />
            )
          }
        />
      )}
    </CreateField>
  );
}

/**
 * The Name row: the free-form name, the resource name bex derives from it,
 * and the availability check's progress and answer. Render marks an empty one
 * as the field is left, before the form is pressed.
 */
function ServiceNameField({
  name,
  showNameTaken,
  clearNameConflict,
  showRequired,
}: {
  name: NewServiceFormState["name"];
  showNameTaken: boolean;
  clearNameConflict: () => void;
  showRequired: boolean;
}) {
  const { t } = useTranslations();
  const [left, setLeft] = useState(false);
  const missing = !name.nameValid && (showRequired || left);
  const showChecking = name.checkingName && !showNameTaken;
  return (
    <CreateField
      label={t("services.createFieldName")}
      htmlFor="svc-name"
      description={t("services.createFieldNameDescription")}
    >
      {/* The availability check runs as the name is typed: its
          progress is a spinner inside the input and a status for
          assistive technology, so the rows below never jump while
          it runs; only a result that needs action takes a line. */}
      <div className="relative">
        <Input
          id="svc-name"
          value={name.name}
          onChange={(e) => {
            name.editName(e.target.value);
            clearNameConflict();
          }}
          onBlur={() => afterPress(() => setLeft(true))}
          placeholder={t("services.createFieldNamePlaceholder")}
          autoComplete="off"
          aria-invalid={showNameTaken || missing}
          aria-describedby={
            showNameTaken || missing ? "svc-name-error" : undefined
          }
          className={`${CREATE_INPUT_CLASS} pr-9`}
        />
        {showChecking ? (
          <Loader2
            aria-hidden
            className="text-muted-foreground absolute top-1/2 right-3 size-4 -translate-y-1/2 animate-spin motion-reduce:animate-none"
          />
        ) : null}
      </div>
      <span role="status" className="sr-only">
        {showChecking ? t("services.createFieldNameChecking") : ""}
      </span>
      {name.resourceNamePreview !== null ? (
        <p className="text-sm text-muted-foreground">
          {t("services.createFieldNameResourceName", {
            name: name.resourceNamePreview,
          })}
        </p>
      ) : null}
      {showNameTaken ? (
        <p
          id="svc-name-error"
          role="alert"
          className="flex flex-wrap items-center gap-2 text-sm text-destructive"
        >
          <span>{t("services.createFieldNameTaken")}</span>
          {name.nameTaken && name.nameSuggestion ? (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-6 px-2 text-xs"
              onClick={name.acceptSuggestion}
            >
              {t("services.createFieldNameUseSuggestion", {
                name: name.nameSuggestion,
              })}
            </Button>
          ) : null}
        </p>
      ) : missing ? (
        <p
          id="svc-name-error"
          role="alert"
          className="text-destructive text-sm"
        >
          {t("common.createRequired")}
        </p>
      ) : null}
    </CreateField>
  );
}

/**
 * The type's build and run rows, each shown only for the build shape that
 * owns it: Runtime, Branch and Root Directory, the native build's commands,
 * a cron job's Schedule and Command, a static site's Build Command and
 * Publish Directory.
 */
function ServiceBuildFields({
  form,
  set,
  setBranch,
  setRootDir,
  build,
  shape,
  fieldErrors,
  branchError,
  scheduleProblem,
  showRequired,
}: {
  form: NewServiceForm;
  set: NewServiceFormState["set"];
  setBranch: NewServiceFormState["setBranch"];
  setRootDir: NewServiceFormState["setRootDir"];
  build: NewServiceFormState["build"];
  shape: BuildShape;
  fieldErrors: CreateFormErrors;
  branchError: string | null;
  scheduleProblem: ReturnType<typeof cronScheduleProblem>;
  /** The form was pressed: what is empty reads `Required`. */
  showRequired: boolean;
}) {
  const { t, i18n } = useTranslations();
  const empty = emptyFields(form);
  const required = (missing: boolean) =>
    showRequired && missing ? t("common.createRequired") : undefined;
  const scheduleDescription = shape.isCronType
    ? describeCronRun(form.schedule, i18n.language)
    : null;
  return (
    <>
      {shape.isBuildableGit ? (
        <CreateSelectField
          id="svc-runtime"
          label={t("services.createFieldRuntime")}
          description={t("services.createFieldRuntimeDescription")}
          value={form.runtime}
          onValueChange={(value) => build.setRuntime(value as GitRuntime)}
        >
          {RUNTIME_DEFS.map(({ id, labelKey }) => (
            <SelectItem key={id} value={id}>
              {t(labelKey)}
            </SelectItem>
          ))}
        </CreateSelectField>
      ) : null}

      {shape.isGitSource ? (
        <>
          <CreateTextField
            id="svc-branch"
            label={t("services.createFieldBranch")}
            optional
            value={form.branch}
            onChange={setBranch}
            placeholder={
              (form.tab === "github" && form.selectedRepo?.defaultBranch) ||
              t("services.createFieldBranchPlaceholder")
            }
            description={t("services.createFieldBranchDescription")}
            error={branchError ?? undefined}
          />
          <CreateTextField
            id="svc-rootdir"
            label={t("services.createFieldRootDir")}
            optional
            mono
            value={form.rootDir}
            onChange={setRootDir}
            placeholder={t("services.createFieldRootDirPlaceholder")}
            description={t("services.createFieldRootDirHint")}
            error={fieldErrors.rootDir ? t(fieldErrors.rootDir) : undefined}
          />
        </>
      ) : null}

      {shape.isNativeBuild ? (
        <>
          <CreateTextField
            id="svc-build-command"
            label={t("services.createFieldBuildCommand")}
            command
            value={form.buildCommand}
            onChange={build.setBuildCommand}
            description={t("services.createFieldBuildCommandDescription")}
            error={required(empty.buildCommand)}
          />
          {!shape.isCronType ? (
            <CreateTextField
              id="svc-start-command"
              label={t("services.createFieldStartCommand")}
              command
              value={form.startCommand}
              onChange={build.setStartCommand}
              description={t("services.createFieldStartCommandDescription")}
              error={required(empty.runCommand)}
            />
          ) : null}
        </>
      ) : null}

      {shape.isNativeBuildSource && !shape.isCronType ? (
        <CreateTextField
          id="svc-build-source-start-command"
          label={t("services.createFieldStartCommand")}
          command
          value={form.buildSourceStartCommand ?? ""}
          onChange={(buildSourceStartCommand) =>
            set({ buildSourceStartCommand })
          }
          description={t("services.sourceBuildSourceStartHint")}
          error={required(empty.runCommand)}
        />
      ) : null}

      {shape.isCronType ? (
        <>
          <CreateTextField
            id="svc-schedule"
            label={t("services.createFieldSchedule")}
            mono
            value={form.schedule}
            onChange={(schedule) => set({ schedule })}
            placeholder={t("services.createFieldSchedulePlaceholder")}
            description={<CronScheduleHelp />}
            hint={scheduleDescription ?? undefined}
            error={
              scheduleProblem === "never_fires"
                ? t("services.cronScheduleNeverFires")
                : scheduleProblem === "format"
                  ? t("services.createFieldScheduleError")
                  : required(empty.schedule)
            }
          />
          {shape.isNativeBuild || shape.isNativeBuildSource ? (
            <CreateTextField
              id="svc-command"
              label={t("services.createFieldCommand")}
              command
              valuePrefix={commandPromptPrefix(
                shape.isGitSource ? form.rootDir : null,
              )}
              value={form.command}
              onChange={(command) => set({ command })}
              placeholder={t("services.createFieldCommandPlaceholder")}
              description={t("services.createFieldCommandHint")}
              error={required(empty.runCommand)}
            />
          ) : null}
        </>
      ) : null}

      {shape.isStaticBuild ? (
        <CreateTextField
          id="svc-static-build-command"
          label={t("services.createFieldBuildCommand")}
          optional
          command
          value={form.staticBuildCommand}
          onChange={(staticBuildCommand) => set({ staticBuildCommand })}
          placeholder={t("services.buildCommandPlaceholder")}
          description={t("services.buildCommandHintStatic")}
        />
      ) : null}

      {shape.isStaticType ? (
        <CreateTextField
          id="svc-publish-path"
          label={t("services.createFieldPublishPath")}
          mono
          value={form.publishPath}
          onChange={(publishPath) => set({ publishPath })}
          placeholder={t("services.createFieldPublishPathPlaceholder")}
          description={t("services.createFieldPublishPathHint")}
          error={
            fieldErrors.publishPath
              ? t(fieldErrors.publishPath)
              : required(empty.publishPath)
          }
        />
      ) : null}
    </>
  );
}

/**
 * The Compute row: the type's plans from the catalog, a preview of their
 * rows while it loads, or its failure with a Retry; Render's Free note
 * follows a Free selection.
 */
function ServicePlanField({
  form,
  set,
  shape,
  instanceTypes,
  catalog,
}: {
  form: NewServiceForm;
  set: NewServiceFormState["set"];
  shape: BuildShape;
  instanceTypes: NewServiceFormState["instanceTypes"];
  catalog: NewServiceFormState["catalog"];
}) {
  const { t } = useTranslations();
  // Render's Free note follows a Free selection (w4/m727). Free, the first
  // plan a web service is offered, is preselected, so it counts as chosen
  // while the catalog first loads: the note never arrives late.
  const freeChosen =
    form.plan === "free" ||
    (form.plan === "" && catalog.loading && offersFreeTier(form.serviceType));
  return (
    <CreateField
      label={t("services.createFieldPlan")}
      description={
        shape.isCronType
          ? t("services.createFieldPlanCronHint", {
              minimum: CRON_MINIMUM_USD,
            })
          : t("services.createFieldPlanDescription")
      }
    >
      {freeChosen ? (
        <FreePlanNote note={t("services.planPickerFreeLimits")} />
      ) : null}
      {instanceTypes.length === 0 && !catalog.loading ? (
        <PlanCatalogUnavailable
          onRetry={() => void catalog.retry()}
          retrying={catalog.retrying}
        />
      ) : instanceTypes.length === 0 ? (
        <PlanTierSlots
          count={servicePlanSlotCount(form.serviceType)}
          collapsedCount={CREATE_PLAN_ROWS}
        />
      ) : (
        <ComputePlanList
          instanceTypes={instanceTypes}
          value={form.plan}
          ariaLabel={t("services.createFieldPlan")}
          onChange={(planOverride) => set({ planOverride })}
          runTimePricing={shape.isCronType}
          collapsedCount={CREATE_PLAN_ROWS}
        />
      )}
    </CreateField>
  );
}

/**
 * Render's Advanced card, in its order (docs/render-artifacts/
 * new-service-wizard.md § The Advanced section): Secret Files, Linked
 * Environment Groups, Disk, Health Check Path, the Docker build's settings,
 * Docker Command, Pre-Deploy Command, Auto-Deploy, Build Filters.
 */
function ServiceAdvancedCard({
  form,
  set,
  build,
  shape,
  fieldErrors,
  envGroups,
  showRequired,
}: {
  form: NewServiceForm;
  set: NewServiceFormState["set"];
  build: NewServiceFormState["build"];
  shape: BuildShape;
  fieldErrors: CreateFormErrors;
  envGroups: NewServiceFormState["envGroups"];
  /** As `ServiceBuildFields`'s. */
  showRequired: boolean;
}) {
  const { t } = useTranslations();
  // Add Disk opens on an empty path, which is no error before the press.
  const mountPathError =
    showRequired || form.disk?.mountPath.trim()
      ? fieldErrors.diskMountPath
      : undefined;
  // A field marked inside Advanced holds the card open, so what Deploy waits
  // for is never folded away.
  const advancedInvalid = Boolean(
    mountPathError ||
    fieldErrors.diskSize ||
    fieldErrors.healthCheckPath ||
    fieldErrors.dockerfilePath ||
    fieldErrors.dockerContext ||
    fieldErrors.buildFilter ||
    fieldErrors.secretFilesLimit ||
    secretFilesInvalid(form),
  );
  const patternError = (value: string) => {
    const reason = buildFilterPatternError(value);
    return reason ? t(reason) : null;
  };
  return (
    <CreateAdvanced forceOpen={advancedInvalid}>
      <CreateSecretFileEditor
        rows={form.secretFiles}
        onChange={(secretFiles) => set({ secretFiles })}
        // Render's create form: an image or a build source's
        // service has its files at runtime, a static site during
        // builds, any other service both (w4/m738).
        access={
          shape.isImageSource || shape.isBuildSource
            ? "run-time-only"
            : shape.isStaticType
              ? "build-time-only"
              : "default"
        }
      />

      <CreateEnvGroupFields
        groups={envGroups.groups}
        environmentId={form.environmentId}
        value={form.envGroups}
        onChange={(next) => set({ envGroups: next })}
        onOpen={() => void envGroups.refetch().catch(() => {})}
      />

      {shape.showDisk ? (
        <CreateDiskFields
          disk={form.disk}
          onChange={(disk) => set({ disk })}
          mountPathError={mountPathError}
          sizeError={fieldErrors.diskSize}
        />
      ) : null}

      {shape.showHealthCheckPath ? (
        <CreateTextField
          id="svc-health-check-path"
          label={t("services.settingsHealthCheckPath")}
          optional
          mono
          value={form.healthCheckPath}
          onChange={(healthCheckPath) => set({ healthCheckPath })}
          placeholder={t("services.settingsHealthCheckPathPlaceholder")}
          description={t("services.settingsHealthCheckPathHint")}
          error={
            fieldErrors.healthCheckPath
              ? t(fieldErrors.healthCheckPath)
              : undefined
          }
        />
      ) : null}

      {shape.isDockerBuild ? (
        <>
          <CreateField
            label={t("services.createRegistryCredentialLabel")}
            htmlFor="svc-registry-credential-docker"
          >
            <RegistryCredentialSelect
              id="svc-registry-credential-docker"
              hideLabel
              value={form.registryCredentialId}
              onValueChange={(registryCredentialId) =>
                set({ registryCredentialId })
              }
              description={t("services.createRegistryCredentialDescription")}
            />
          </CreateField>
          <CreateTextField
            id="svc-docker-context"
            label={t("services.dockerContextLabel")}
            optional
            mono
            value={form.dockerContext}
            onChange={(dockerContext) => set({ dockerContext })}
            placeholder={t("services.dockerContextPlaceholder")}
            description={t("services.dockerContextHint")}
            error={
              fieldErrors.dockerContext
                ? t(fieldErrors.dockerContext)
                : undefined
            }
          />
          <CreateTextField
            id="svc-dockerfile-path"
            label={t("services.createFieldDockerfilePath")}
            mono
            value={form.dockerfilePath}
            onChange={build.setDockerfilePath}
            placeholder={t("services.createFieldDockerfilePathPlaceholder")}
            description={t("services.createFieldDockerfilePathHint")}
            error={
              fieldErrors.dockerfilePath
                ? t(fieldErrors.dockerfilePath)
                : undefined
            }
          />
          <CreateTextField
            id="svc-docker-command"
            label={t("services.createFieldDockerCommand")}
            command
            value={form.startCommand}
            onChange={build.setStartCommand}
            placeholder={t("services.createFieldDockerCommandPlaceholder")}
            description={t("services.createFieldDockerCommandDescription")}
          />
        </>
      ) : null}

      {shape.isImageSource ? (
        <CreateTextField
          id="svc-image-docker-command"
          label={t("services.createFieldDockerCommand")}
          command
          value={form.imageCommand}
          onChange={(imageCommand) => set({ imageCommand })}
          placeholder={t("services.imageCommandPlaceholder")}
          description={t("services.createFieldDockerCommandDescription")}
        />
      ) : null}

      {shape.isContainerBuildSource ? (
        <CreateTextField
          id="svc-build-source-docker-command"
          label={t("services.createFieldDockerCommand")}
          optional
          command
          value={form.buildSourceDockerCommand ?? ""}
          onChange={(buildSourceDockerCommand) =>
            set({ buildSourceDockerCommand })
          }
          placeholder={t("services.imageCommandPlaceholder")}
          description={t("services.createFieldDockerCommandDescription")}
        />
      ) : null}

      {/* On Free the field is Render's GatedInput, empty and
          locked with its tooltip, as Settings' row is; the draft
          comes back with a paid plan and is never sent on Free. */}
      {shape.showPreDeployCommand ? (
        <CreateTextField
          id="svc-pre-deploy-command"
          label={t("services.preDeployLabel")}
          optional
          command
          gated={
            shape.preDeployPaidOnly
              ? t("services.preDeployPaidOnly")
              : undefined
          }
          value={shape.preDeployPaidOnly ? "" : form.preDeployCommand}
          onChange={(preDeployCommand) => set({ preDeployCommand })}
          placeholder={t("services.preDeployPlaceholder")}
          description={t("services.preDeployHint")}
        />
      ) : null}

      {shape.isGitSource || shape.isBuildSource ? (
        <CreateField
          label={t("services.createFieldAutoDeploy")}
          htmlFor="svc-autodeploy"
          description={t(
            shape.isBuildSource
              ? "services.createBuildSourceAutoDeployHint"
              : "services.createFieldAutoDeployHint",
          )}
        >
          <CreateSwitch
            id="svc-autodeploy"
            checked={form.autoDeploy}
            onCheckedChange={(autoDeploy) => set({ autoDeploy })}
          />
        </CreateField>
      ) : null}

      {shape.isGitSource ? (
        <CreateField
          label={t("services.buildFilterLabel")}
          description={t("services.buildFilterHint")}
          ownEnter
        >
          <div className="space-y-6">
            <PathList
              title={t("services.buildFilterIncludedTitle")}
              hint={t("services.buildFilterIncludedHint")}
              placeholder={t("services.buildFilterIncludedPlaceholder")}
              addLabel={t("services.buildFilterAddIncluded")}
              removeLabel={t("services.buildFilterRemoveIncluded")}
              values={form.buildFilterPaths}
              onChange={(buildFilterPaths) => set({ buildFilterPaths })}
              validate={patternError}
            />
            <PathList
              title={t("services.buildFilterIgnoredTitle")}
              hint={t("services.buildFilterIgnoredHint")}
              placeholder={t("services.buildFilterIgnoredPlaceholder")}
              addLabel={t("services.buildFilterAddIgnored")}
              removeLabel={t("services.buildFilterRemoveIgnored")}
              values={form.buildFilterIgnored}
              onChange={(buildFilterIgnored) => set({ buildFilterIgnored })}
              validate={patternError}
            />
          </div>
        </CreateField>
      ) : null}
    </CreateAdvanced>
  );
}

/**
 * Build Source selector inside `/services/new`'s `ServiceSourcePicker`
 * (`build-source` tab, w2/m612 t003). Shows workspace Build Sources with kind
 * and repo/image info. It names no region: a service links a Build Source
 * whatever region each names (ADR128 D5, w10/m1021).
 */
function BuildSourceCreatePicker({
  sources,
  loading,
  failed,
  value,
  selected,
  onValueChange,
}: {
  sources: BuildSourceOption[];
  loading: boolean;
  failed: boolean;
  value: string;
  selected: BuildSourceOption | null;
  onValueChange: (id: string) => void;
}) {
  const { t } = useTranslations();
  if (loading && sources.length === 0) {
    return (
      <div className="space-y-2" aria-busy="true">
        <Skeleton className="h-4 w-24" />
        <Skeleton className={cn(CREATE_INPUT_CLASS, "w-full rounded-md")} />
      </div>
    );
  }
  if (sources.length === 0) {
    return (
      <p
        role={failed ? "alert" : undefined}
        className="rounded-lg border p-4 text-sm text-muted-foreground"
      >
        {t(
          failed
            ? "services.sourceBuildSourceLoadError"
            : "services.sourceBuildSourceEmpty",
        )}
      </p>
    );
  }
  return (
    <div className="space-y-3">
      <div className="space-y-2">
        <Label htmlFor="svc-build-source">
          {t("services.sourceBuildSourceLabel")}
        </Label>
        {/* Its own box, as CreateSelectField's. */}
        <div>
          <Select value={value} onValueChange={onValueChange}>
            <SelectTrigger
              id="svc-build-source"
              className={CREATE_SELECT_CLASS}
            >
              <SelectValue
                placeholder={t("services.sourceBuildSourcePlaceholder")}
              />
            </SelectTrigger>
            <SelectContent>
              {sources.map((source) => (
                <SelectItem key={source.id} value={source.id}>
                  <span>{source.name}</span>
                  {source.source ? (
                    <span className="ml-2 font-mono text-xs text-muted-foreground">
                      {buildSourceDisplayLabel(source)}
                    </span>
                  ) : null}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      </div>
      {selected ? (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          <span>
            {t(
              selected.kind === "git"
                ? "services.buildSourceKindGit"
                : "services.buildSourceKindImage",
            )}
          </span>
          {selected.source ? (
            <span className="font-mono break-all">
              {buildSourceDisplayLabel(selected)}
            </span>
          ) : null}
          <span className="font-mono">{selected.id}</span>
        </div>
      ) : null}
    </div>
  );
}
