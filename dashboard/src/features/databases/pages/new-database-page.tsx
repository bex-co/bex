import { useId, useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { PageSections } from "@/common/components/page-sections";
import { useTranslations } from "@/common/hooks/use-translations";
import { SelectItem } from "@/common/components/ui/select";
import { Input } from "@/common/components/ui/input";
import { cn } from "@/common/lib/utils/utils";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  CREATE_INPUT_CLASS,
  CreateSwitch,
  CreateActionBar,
  CreateCapLimitAlert,
  CreateField,
  CreateFields,
  CreateForm,
  CreateSelectField,
} from "@/common/components/create-form";
import { CreateTextField } from "@/common/components/create-text-field";
import { useCreatePress } from "@/common/hooks/use-create-press";
import { heldByPlans } from "@/common/lib/create-held";
import {
  CREATE_PLAN_ROWS,
  ComputePlanList,
} from "@/common/components/compute-plan-list";
import {
  POSTGRES_PLAN_SLOTS,
  PlanTierSlots,
} from "@/common/components/datastore-plan-preview";
import { PlanCatalogUnavailable } from "@/common/components/plan-catalog-unavailable";
import { FreePlanNote } from "@/common/components/free-plan-note";
import { DatastoreViewDocsLink } from "@/common/components/datastore-view-docs-link";
import {
  DATASTORE_CREATE,
  datastoreCreateCopy,
  datastoreCreateSections,
  type DatastoreCreateField,
} from "@/common/lib/datastore-create";
import {
  DATASTORE_DOCS_HREF,
  isFreeDatastorePlan,
} from "@/common/lib/datastore-plan";
import { useDatabaseInstanceTypes } from "@/features/databases/hooks/use-database-instance-types";
import { useCreateDatabase } from "@/features/databases/hooks/use-create-database";
import {
  DEFAULT_POSTGRES_VERSION,
  POSTGRES_VERSIONS,
} from "@/features/databases/lib/versions";
import {
  isReservedPostgresDatabaseName,
  isValidPostgresIdentifier,
  reservedRoleMessageKey,
  reservedRoleOwner,
} from "@/features/databases/lib/identifiers";
import { databaseCreatePricing } from "@/features/databases/lib/plan-review";
import {
  STORAGE_MIN_GB,
  planStorageFixed,
} from "@/features/databases/lib/storage";
import { CreateDataCenterField } from "@/common/components/create-data-center-field";
import { DEFAULT_DATADOG_SITE } from "@/features/databases/lib/datadog";
import {
  DatabaseCreateSummary,
  DatabaseMonthlyTotal,
  PricedControl,
} from "@/features/databases/components/database-create-price";
import { DatadogSiteItems } from "@/features/databases/components/datadog-fields";
import { DiskAutoscalingHint } from "@/features/databases/components/disk-autoscaling-hint";
import { FixedDiskNote } from "@/features/databases/components/fixed-disk-note";
import { PlanSwitchNote } from "@/features/databases/components/plan-switch-note";
import { ProjectEnvironmentSelector } from "@/features/environments/components/project-environment-selector";
import { useFirstProject } from "@/features/projects/hooks/use-first-project";

/**
 * Render's "New Postgres" form, bex's subset: name, project, the optional
 * physical database and user, version, plan (from the shared tiers catalog —
 * never a hardcoded ladder), storage, disk autoscaling (w3-routine/305) and
 * high availability (w2/m171), each offered on the plans the catalog marks as
 * supporting it, and the public (external endpoint) toggle. In place of
 * Render's Region it states the data center the database will run in (ADR128,
 * w10/m1021). Render's optional Datadog API Key and Datadog Region follow the
 * version, as on Render's form, and send the new database's metrics to that
 * account (w6/m1098).
 */
// eslint-disable-next-line complexity -- one create form: the score counts each field's validation and loading states (name, user, disk, HA), which share the form's state
export function NewDatabasePage({
  initialProjectId = null,
  initialEnvironmentId = null,
}: {
  /** The project and environment an environment's create URL chooses
   *  (`/project/<id>/environment/<envId>/…`, w1/m684). */
  initialProjectId?: string | null;
  initialEnvironmentId?: string | null;
} = {}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const {
    instanceTypes,
    loading: catalogLoading,
    retry: retryCatalog,
    retrying: catalogRetrying,
  } = useDatabaseInstanceTypes();
  const {
    create,
    dryRun,
    busy: creating,
    capLimit,
    capLimitUpgrade,
  } = useCreateDatabase();

  const [name, setName] = useState("");
  const [nameTyped, setNameTyped] = useState(false);
  const [databaseName, setDatabaseName] = useState("");
  const [databaseUser, setDatabaseUser] = useState("");
  // Only an explicit user pick is stored; the effective plan defaults to the
  // catalog's first (default) tier, so no effect is needed to seed it once the
  // async catalog loads (React: "you might not need an effect").
  const [planOverride, setPlanOverride] = useState<string | null>(null);
  // Render's form lists the versions and preselects the default one; there is
  // no separate "default" entry, so the form always sends the major it shows.
  const [version, setVersion] = useState<string>(DEFAULT_POSTGRES_VERSION);
  const [diskSizeGB, setDiskSizeGB] = useState<string>("");
  // A new database accepts connections from any address until restricted, as
  // on Render (w4/553); switching this off creates it private.
  const [isPublic, setIsPublic] = useState(true);
  const [diskAutoscaling, setDiskAutoscaling] = useState(false);
  const [highAvailability, setHighAvailability] = useState(false);
  // Render's optional Datadog monitoring (w6/m1098): a key sends the
  // database's metrics to that account. The region is sent only with a key.
  const [datadogApiKey, setDatadogApiKey] = useState("");
  const [datadogSite, setDatadogSite] = useState<string>(DEFAULT_DATADOG_SITE);
  const [projectId, setProjectId] = useState<string | null>(initialProjectId);
  const [environmentId, setEnvironmentId] = useState<string | null>(
    initialEnvironmentId,
  );
  const firstProject = useFirstProject({
    projectId,
    environmentId,
    onPlaced: (placement) => {
      setProjectId(placement.projectId);
      setEnvironmentId(placement.environmentId);
    },
  });
  const busy = creating || firstProject.busy;
  const diskDescriptionId = useId();
  const autoscalingHintId = useId();
  const autoscalingNoteId = useId();
  const haDescriptionId = useId();
  const haNoteId = useId();
  const haPriceId = useId();
  const diskPriceId = useId();
  const publicDescriptionId = useId();

  const plan = planOverride ?? instanceTypes[0]?.id ?? "";
  const selectedPlan = useMemo(
    () => instanceTypes.find((it) => it.id === plan),
    [instanceTypes, plan],
  );
  // Render's Free note follows a Free selection (w4/m727). Free, the first
  // plan, is preselected, so it counts as chosen while the catalog first
  // loads: the note never arrives late.
  const freeChosen =
    isFreeDatastorePlan(plan, selectedPlan?.name) ||
    (plan === "" && catalogLoading);
  // Until the catalog's first answer, no plan says what it offers.
  const planPending = selectedPlan == null && catalogLoading;
  // Autoscaling and HA are offered only where the catalog says the plan
  // supports them (bex-api's rules: a paid plan, and Render's "at least 1
  // CPU"). Each switch keeps the user's choice, but a plan without it shows it
  // off and disabled and never sends it.
  const autoscalingSupported = selectedPlan?.supportsDiskAutoscaling === true;
  const enableDiskAutoscaling = diskAutoscaling && autoscalingSupported;
  const haSupported = selectedPlan?.supportsHighAvailability === true;
  const enableHighAvailability = highAvailability && haSupported;

  // Any name but an empty one, sent as typed (w6/465).
  const nameValid = name !== "";
  const databaseNameReserved = isReservedPostgresDatabaseName(databaseName);
  const databaseUserReservedBy = reservedRoleOwner(databaseUser, "owner");
  const databaseNameValid =
    databaseName === "" ||
    (isValidPostgresIdentifier(databaseName) && !databaseNameReserved);
  const databaseUserValid =
    databaseUser === "" ||
    (isValidPostgresIdentifier(databaseUser) && databaseUserReservedBy == null);
  const diskCeiling = selectedPlan?.maxStorageGB;
  // A plan whose default is its ceiling (Free: 1 GB) has a fixed disk: say so in
  // words, never validate a range of one, and let the server apply it (w4/376).
  const diskFixed = selectedPlan != null && planStorageFixed(selectedPlan);
  const diskEntered = !diskFixed && diskSizeGB.trim() !== "";
  const diskNum = Number(diskSizeGB);
  const diskValid =
    !diskEntered ||
    (Number.isInteger(diskNum) &&
      diskNum >= STORAGE_MIN_GB &&
      diskCeiling != null &&
      diskNum <= diskCeiling);
  const showDiskError = diskEntered && !diskValid && diskCeiling != null;
  // What the form costs a month as it stands (w3-routine/286).
  const pricing =
    selectedPlan &&
    databaseCreatePricing({
      plan: selectedPlan,
      diskSizeGB: diskEntered ? diskNum : null,
      storageInvalid: !diskValid,
      highAvailability: enableHighAvailability,
    });
  const press = useCreatePress(
    nameValid && databaseNameValid && databaseUserValid && diskValid,
  );
  const held =
    selectedPlan != null && diskCeiling != null
      ? null
      : heldByPlans(catalogLoading, t);
  const canSubmit = held === null && !busy;

  async function handleSubmit() {
    if (!canSubmit) return;
    const input = (environmentId?: string) => ({
      name,
      databaseName,
      databaseUser,
      plan,
      version,
      diskSizeGB: diskFixed ? 0 : Number(diskSizeGB) || 0,
      diskAutoscaling: enableDiskAutoscaling,
      public: isPublic,
      highAvailability: enableHighAvailability,
      environmentId,
      ...(datadogApiKey.trim()
        ? { datadogApiKey: datadogApiKey.trim(), datadogSite }
        : {}),
    });
    const id = await firstProject.create(
      (environmentId) => create(input(environmentId)),
      () => dryRun(input()),
    );
    if (id) {
      await navigate({
        to: "/databases/$databaseId",
        params: { databaseId: id },
      });
    }
  }

  const pageCopy = DATASTORE_CREATE.database;
  const copy = (field: DatastoreCreateField<"database">) =>
    datastoreCreateCopy("database", field, t);

  return (
    <DashboardLayout>
      <CreateForm admits={press.admits} onSubmit={handleSubmit}>
        <PageFrame
          width="standard"
          header={
            <PageHeader
              title={t(pageCopy.title)}
              description={t(pageCopy.description)}
              actions={
                <DatastoreViewDocsLink href={DATASTORE_DOCS_HREF.database} />
              }
            />
          }
          footer={
            <CreateActionBar
              submitLabel={t(pageCopy.submit)}
              canSubmit={canSubmit}
              busy={busy}
              cancelLabel={t(pageCopy.cancel)}
              onCancel={() => void navigate({ to: "/" })}
              summary={
                <DatabaseCreateSummary
                  pricing={pricing}
                  loading={catalogLoading}
                />
              }
              blocked={held}
              errors={press.failed ? t("common.createErrors") : null}
            />
          }
        >
          <CreateFields>
            <PageSections
              sections={datastoreCreateSections("database", {
                project: !firstProject.hidden,
              })}
              draw={{
                name: (
                  <CreateTextField
                    id="db-name"
                    {...copy("name")}
                    value={name}
                    onChange={(value) => {
                      setName(value);
                      setNameTyped(true);
                    }}
                    placeholder={t("databases.fieldNamePlaceholder")}
                    // Render's form marks it as soon as it is emptied.
                    error={
                      !nameValid && (nameTyped || press.pressed)
                        ? t("common.createRequired")
                        : undefined
                    }
                  />
                ),
                "project-environment": (
                  <ProjectEnvironmentSelector
                    projectId={projectId}
                    environmentId={environmentId}
                    onProjectChange={setProjectId}
                    onEnvironmentChange={setEnvironmentId}
                  />
                ),
                "database-name": (
                  <CreateTextField
                    id="db-database-name"
                    {...copy("database-name")}
                    value={databaseName}
                    onChange={setDatabaseName}
                    placeholder={t("databases.fieldDatabaseNamePlaceholder")}
                    mono
                    error={
                      databaseNameValid
                        ? undefined
                        : databaseNameReserved
                          ? t("databases.fieldPhysicalNameReserved", {
                              name: databaseName,
                            })
                          : t("databases.fieldPhysicalNameError")
                    }
                  />
                ),
                "database-user": (
                  <CreateTextField
                    id="db-database-user"
                    {...copy("database-user")}
                    value={databaseUser}
                    onChange={setDatabaseUser}
                    placeholder={t("databases.fieldDatabaseUserPlaceholder")}
                    mono
                    error={
                      databaseUserValid
                        ? undefined
                        : databaseUserReservedBy != null
                          ? t(reservedRoleMessageKey[databaseUserReservedBy], {
                              name: databaseUser,
                            })
                          : t("databases.fieldPhysicalNameError")
                    }
                  />
                ),
                "data-center": <CreateDataCenterField />,
                version: (
                  <CreateSelectField
                    id="db-version"
                    {...copy("version")}
                    value={version}
                    onValueChange={setVersion}
                  >
                    {POSTGRES_VERSIONS.map((v) => (
                      <SelectItem key={v} value={v}>
                        PostgreSQL {v}
                      </SelectItem>
                    ))}
                  </CreateSelectField>
                ),
                "datadog-key": (
                  <CreateTextField
                    id="db-datadog-key"
                    {...copy("datadog-key")}
                    value={datadogApiKey}
                    onChange={setDatadogApiKey}
                  />
                ),
                "datadog-region": (
                  <CreateSelectField
                    id="db-datadog-site"
                    {...copy("datadog-region")}
                    value={datadogSite}
                    onValueChange={setDatadogSite}
                  >
                    <DatadogSiteItems />
                  </CreateSelectField>
                ),
                "plan-picker": (
                  <CreateField {...copy("plan-picker")}>
                    {freeChosen ? (
                      <FreePlanNote note={t("databases.planPickerFree")} />
                    ) : null}
                    {/* The ready list's inert rows while the catalog first loads, so
                      nothing below jumps; a settled failed or empty catalog
                      says so and re-reads in place rather than leaving an
                      empty picker (w4/m218). */}
                    {catalogLoading && instanceTypes.length === 0 ? (
                      <PlanTierSlots
                        count={POSTGRES_PLAN_SLOTS}
                        collapsedCount={CREATE_PLAN_ROWS}
                      />
                    ) : instanceTypes.length === 0 ? (
                      <PlanCatalogUnavailable
                        onRetry={() => void retryCatalog()}
                        retrying={catalogRetrying}
                      />
                    ) : (
                      <ComputePlanList
                        instanceTypes={instanceTypes}
                        value={plan}
                        ariaLabel={t("databases.fieldPlan")}
                        onChange={setPlanOverride}
                        collapsedCount={CREATE_PLAN_ROWS}
                      />
                    )}
                  </CreateField>
                ),
                storage: (
                  <CreateField
                    {...copy("storage")}
                    htmlFor={diskFixed ? undefined : "db-disk"}
                    descriptionId={diskDescriptionId}
                  >
                    {planPending ? (
                      // Until the catalog says whether the plan's disk is fixed, the
                      // field's own height, so nothing below moves when it does.
                      <Skeleton
                        aria-hidden
                        className={cn(CREATE_INPUT_CLASS, "w-40 rounded-md")}
                      />
                    ) : diskFixed ? (
                      // A fixed disk is a fact of the plan, not a field: no input
                      // that looks editable but ignores typing (w4/376) — a note.
                      <PricedControl cents={pricing?.storageFieldCents} off>
                        <FixedDiskNote>
                          {t("databases.fieldDiskFixed", {
                            size: selectedPlan.storageGB,
                          })}
                        </FixedDiskNote>
                      </PricedControl>
                    ) : (
                      <>
                        <PricedControl
                          id={diskPriceId}
                          cents={pricing?.storageFieldCents}
                        >
                          <div className="flex items-center gap-2">
                            <Input
                              id="db-disk"
                              type="number"
                              inputMode="numeric"
                              min={STORAGE_MIN_GB}
                              max={diskCeiling ?? undefined}
                              disabled={diskCeiling == null}
                              value={diskSizeGB}
                              onChange={(e) => setDiskSizeGB(e.target.value)}
                              placeholder={
                                selectedPlan
                                  ? String(selectedPlan.storageGB)
                                  : undefined
                              }
                              aria-invalid={showDiskError}
                              aria-describedby={`${diskDescriptionId} ${
                                showDiskError ? "db-disk-error" : diskPriceId
                              }`}
                              className={`w-32 tabular-nums ${CREATE_INPUT_CLASS}`}
                            />
                            <span className="text-sm text-muted-foreground">
                              {t("databases.fieldDiskUnit")}
                            </span>
                          </div>
                        </PricedControl>
                        {showDiskError ? (
                          <p
                            id="db-disk-error"
                            role="alert"
                            className="text-sm text-destructive"
                          >
                            {t("databases.fieldDiskError", {
                              min: STORAGE_MIN_GB,
                              max: diskCeiling,
                            })}
                          </p>
                        ) : null}
                      </>
                    )}
                  </CreateField>
                ),
                "disk-autoscaling": (
                  <CreateField
                    {...copy("disk-autoscaling")}
                    htmlFor="db-disk-autoscaling"
                    description={<DiskAutoscalingHint id={autoscalingHintId} />}
                  >
                    <CreateSwitch
                      id="db-disk-autoscaling"
                      checked={enableDiskAutoscaling}
                      disabled={!autoscalingSupported}
                      aria-describedby={
                        selectedPlan == null || autoscalingSupported
                          ? autoscalingHintId
                          : `${autoscalingHintId} ${autoscalingNoteId}`
                      }
                      onCheckedChange={setDiskAutoscaling}
                    />
                    <PlanSwitchNote
                      id={autoscalingNoteId}
                      pending={planPending}
                    >
                      {selectedPlan && !autoscalingSupported
                        ? t("databases.fieldDiskAutoscalingPlanUnsupported", {
                            name: selectedPlan.name,
                          })
                        : null}
                    </PlanSwitchNote>
                  </CreateField>
                ),
                "high-availability": (
                  <CreateField
                    {...copy("high-availability")}
                    htmlFor="db-ha"
                    descriptionId={haDescriptionId}
                  >
                    <PricedControl
                      id={haPriceId}
                      cents={pricing?.standbyCents}
                      off={!enableHighAvailability}
                    >
                      <CreateSwitch
                        id="db-ha"
                        checked={enableHighAvailability}
                        disabled={!haSupported}
                        aria-describedby={
                          selectedPlan == null
                            ? haDescriptionId
                            : `${haDescriptionId} ${haSupported ? haPriceId : haNoteId}`
                        }
                        onCheckedChange={setHighAvailability}
                      />
                    </PricedControl>
                    <PlanSwitchNote id={haNoteId} pending={planPending}>
                      {selectedPlan && !haSupported
                        ? t("databases.fieldHighAvailabilityPlanUnsupported", {
                            name: selectedPlan.name,
                          })
                        : null}
                    </PlanSwitchNote>
                  </CreateField>
                ),
                "public-access": (
                  <CreateField
                    {...copy("public-access")}
                    htmlFor="db-public"
                    description={
                      isPublic
                        ? copy("public-access").description
                        : t("databases.fieldPublicHintOff")
                    }
                    descriptionId={publicDescriptionId}
                  >
                    <CreateSwitch
                      id="db-public"
                      checked={isPublic}
                      aria-describedby={publicDescriptionId}
                      onCheckedChange={setIsPublic}
                    />
                  </CreateField>
                ),
                "monthly-total":
                  pricing || catalogLoading ? (
                    <CreateField {...copy("monthly-total")}>
                      <DatabaseMonthlyTotal pricing={pricing} />
                    </CreateField>
                  ) : null,
              }}
            />

            {capLimit ? (
              <CreateCapLimitAlert
                title={t("databases.capLimitTitle")}
                message={capLimit}
                upgradeLabel={t("databases.capLimitUpgrade")}
                showUpgrade={capLimitUpgrade}
              />
            ) : null}
          </CreateFields>
        </PageFrame>
      </CreateForm>
    </DashboardLayout>
  );
}
