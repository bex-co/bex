import { useId, useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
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
  CreateForm,
  CreateSelectField,
  CreateTextField,
  PlanSummary,
} from "@/common/components/create-form";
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
import { isFreeDatastorePlan } from "@/common/lib/datastore-plan";
import { isValidLabel } from "@/common/lib/utils/resource-label";
import { useDatabaseInstanceTypes } from "@/features/databases/hooks/use-database-instance-types";
import { useCreateDatabase } from "@/features/databases/hooks/use-create-database";
import {
  DEFAULT_POSTGRES_VERSION,
  POSTGRES_VERSIONS,
} from "@/features/databases/lib/versions";
import {
  isReservedPostgresDatabaseName,
  isReservedPostgresRole,
  isValidPostgresIdentifier,
} from "@/features/databases/lib/identifiers";
import { planStorageFixed } from "@/features/databases/lib/storage";
import { CreateDataCenterField } from "@/common/components/create-data-center-field";
import {
  DATADOG_SITES,
  DEFAULT_DATADOG_SITE,
} from "@/features/databases/lib/datadog";
import { FixedDiskNote } from "@/features/databases/components/fixed-disk-note";
import { ProjectEnvironmentSelector } from "@/features/environments/components/project-environment-selector";
import { useFirstProject } from "@/features/projects/hooks/use-first-project";

/**
 * Render's "New Postgres" form, bex's subset: name, project, the optional
 * physical database and user, version, plan (from the shared tiers catalog —
 * never a hardcoded ladder), storage, high availability, offered on the plans
 * the catalog marks as supporting it (w2/m171), and the public (external
 * endpoint) toggle. In place of Render's Region it states the data center the
 * database will run in (ADR128, w10/m1021). Its optional Datadog
 * API key and site send the new database's metrics to that account (w2/130);
 * storage autoscaling at create is omitted, not faked.
 */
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
  const [highAvailability, setHighAvailability] = useState(false);
  // Render's optional Datadog monitoring (w2/130): a key sends the database's
  // metrics to that account. The site means nothing without one.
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
  const haDescriptionId = useId();
  const haNoteId = useId();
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
  // HA is offered only where the catalog says the plan supports it (bex-api's
  // rule, Render's "at least 1 CPU"). The switch keeps the user's choice, but
  // a plan without HA shows it off and disabled and never sends it.
  const haSupported = selectedPlan?.supportsHighAvailability === true;
  const enableHighAvailability = highAvailability && haSupported;

  // A free-form label (w5/m153), sent trimmed.
  const nameValid = isValidLabel(name);
  const showNameError = name.length > 0 && !nameValid;
  const databaseNameReserved = isReservedPostgresDatabaseName(databaseName);
  const databaseUserReserved = isReservedPostgresRole(databaseUser);
  const databaseNameValid =
    databaseName === "" ||
    (isValidPostgresIdentifier(databaseName) && !databaseNameReserved);
  const databaseUserValid =
    databaseUser === "" ||
    (isValidPostgresIdentifier(databaseUser) && !databaseUserReserved);
  const diskFloor = selectedPlan?.storageGB ?? 1;
  const diskCeiling = selectedPlan?.maxStorageGB;
  // A plan whose floor is its ceiling (Free: 1 GB) has a fixed disk: say so in
  // words, never validate a range of one, and let the server apply it (w4/376).
  const diskFixed = selectedPlan != null && planStorageFixed(selectedPlan);
  const diskEntered = !diskFixed && diskSizeGB.trim() !== "";
  const diskNum = Number(diskSizeGB);
  const diskValid =
    !diskEntered ||
    (Number.isInteger(diskNum) &&
      diskNum >= diskFloor &&
      diskCeiling != null &&
      diskNum <= diskCeiling);
  const showDiskError = diskEntered && !diskValid && diskCeiling != null;
  const canSubmit =
    nameValid &&
    databaseNameValid &&
    databaseUserValid &&
    diskValid &&
    selectedPlan != null &&
    diskCeiling != null &&
    !busy;

  async function handleSubmit() {
    if (!canSubmit) return;
    const input = (environmentId?: string) => ({
      name: name.trim(),
      databaseName,
      databaseUser,
      plan,
      version,
      diskSizeGB: diskFixed ? 0 : Number(diskSizeGB) || 0,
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
      void navigate({
        to: "/databases/$databaseId",
        params: { databaseId: id },
      });
    }
  }

  return (
    <DashboardLayout>
      <PageFrame
        width="standard"
        header={
          <PageHeader
            title={t("databases.createTitle")}
            description={t("databases.createDescription")}
          />
        }
        footer={
          <CreateActionBar
            submitLabel={t("databases.createSubmit")}
            onSubmit={() => void handleSubmit()}
            canSubmit={canSubmit}
            busy={busy}
            cancelLabel={t("databases.createCancel")}
            onCancel={() => void navigate({ to: "/" })}
            summary={
              <PlanSummary plan={selectedPlan} loading={catalogLoading} />
            }
            blocked={
              !nameValid
                ? { reason: t("common.createBlockedName"), fieldId: "db-name" }
                : !databaseNameValid || !databaseUserValid || !diskValid
                  ? { reason: t("common.createBlockedFields") }
                  : selectedPlan == null && catalogLoading
                    ? { reason: t("common.createBlockedLoadingPlans") }
                    : null
            }
          />
        }
      >
        <CreateForm>
          <CreateTextField
            id="db-name"
            label={t("databases.fieldName")}
            description={t("databases.fieldNameDescription")}
            value={name}
            onChange={setName}
            placeholder={t("databases.fieldNamePlaceholder")}
            error={showNameError ? t("databases.fieldNameError") : undefined}
          />

          {firstProject.hidden ? null : (
            <ProjectEnvironmentSelector
              projectId={projectId}
              environmentId={environmentId}
              onProjectChange={setProjectId}
              onEnvironmentChange={setEnvironmentId}
            />
          )}

          <CreateTextField
            id="db-database-name"
            label={t("databases.fieldDatabaseName")}
            optional
            description={t("databases.fieldDatabaseNameDescription")}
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

          <CreateTextField
            id="db-database-user"
            label={t("databases.fieldDatabaseUser")}
            optional
            description={t("databases.fieldDatabaseUserDescription")}
            value={databaseUser}
            onChange={setDatabaseUser}
            placeholder={t("databases.fieldDatabaseUserPlaceholder")}
            mono
            error={
              databaseUserValid
                ? undefined
                : databaseUserReserved
                  ? t("databases.fieldPhysicalNameReserved", {
                      name: databaseUser,
                    })
                  : t("databases.fieldPhysicalNameError")
            }
          />

          <CreateDataCenterField />

          <CreateSelectField
            id="db-version"
            label={t("databases.fieldVersion")}
            description={t("databases.fieldVersionDescription")}
            value={version}
            onValueChange={setVersion}
          >
            {POSTGRES_VERSIONS.map((v) => (
              <SelectItem key={v} value={v}>
                PostgreSQL {v}
              </SelectItem>
            ))}
          </CreateSelectField>

          <CreateField
            label={t("databases.fieldPlan")}
            description={t("databases.fieldPlanDescription")}
          >
            {freeChosen ? (
              <FreePlanNote note={t("databases.planPickerFree")} />
            ) : null}
            {/* The ready list's inert rows while the catalog first loads, so
                nothing below jumps; a settled failed or empty catalog says so
                and re-reads in place rather than leaving an empty picker
                (w4/m218). */}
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

          <CreateField
            label={t("databases.fieldDisk")}
            htmlFor={diskFixed ? undefined : "db-disk"}
            description={t("databases.fieldDiskDescription")}
            descriptionId={diskDescriptionId}
          >
            {selectedPlan == null && catalogLoading ? (
              // Until the catalog says whether the plan's disk is fixed, the
              // field's own height, so nothing below moves when it does.
              <Skeleton
                aria-hidden
                className={cn(CREATE_INPUT_CLASS, "w-40 rounded-md")}
              />
            ) : diskFixed ? (
              // A fixed disk is a fact of the plan, not a field: no input
              // that looks editable but ignores typing (w4/376) — a note.
              <FixedDiskNote>
                {t("databases.fieldDiskFixed", { size: diskFloor })}
              </FixedDiskNote>
            ) : (
              <>
                <div className="flex items-center gap-2">
                  <Input
                    id="db-disk"
                    type="number"
                    inputMode="numeric"
                    min={diskFloor}
                    max={diskCeiling ?? undefined}
                    disabled={diskCeiling == null}
                    value={diskSizeGB}
                    onChange={(e) => setDiskSizeGB(e.target.value)}
                    placeholder={
                      selectedPlan ? String(selectedPlan.storageGB) : undefined
                    }
                    aria-invalid={showDiskError}
                    aria-describedby={
                      showDiskError
                        ? `${diskDescriptionId} db-disk-error`
                        : diskDescriptionId
                    }
                    className={`w-32 tabular-nums ${CREATE_INPUT_CLASS}`}
                  />
                  <span className="text-sm text-muted-foreground">
                    {t("databases.fieldDiskUnit")}
                  </span>
                </div>
                {showDiskError ? (
                  <p
                    id="db-disk-error"
                    role="alert"
                    className="text-sm text-destructive"
                  >
                    {t("databases.fieldDiskError", {
                      min: diskFloor,
                      max: diskCeiling,
                    })}
                  </p>
                ) : null}
              </>
            )}
          </CreateField>

          <CreateField
            label={t("databases.fieldHighAvailability")}
            htmlFor="db-ha"
            description={t("databases.fieldHighAvailabilityHint")}
            descriptionId={haDescriptionId}
          >
            <CreateSwitch
              id="db-ha"
              checked={enableHighAvailability}
              disabled={!haSupported}
              aria-describedby={
                !haSupported && selectedPlan != null
                  ? `${haDescriptionId} ${haNoteId}`
                  : haDescriptionId
              }
              onCheckedChange={setHighAvailability}
            />
            {selectedPlan == null && catalogLoading ? (
              // The plan decides whether a reason follows: hold its line.
              <span aria-hidden className="flex h-5 items-center">
                <Skeleton className="h-3.5 w-3/4" />
              </span>
            ) : null}
            {!haSupported && selectedPlan != null ? (
              <p id={haNoteId} className="text-sm text-muted-foreground">
                {t("databases.fieldHighAvailabilityPlanUnsupported", {
                  name: selectedPlan.name,
                })}
              </p>
            ) : null}
          </CreateField>

          <CreateField
            label={t("databases.fieldPublic")}
            htmlFor="db-public"
            description={t(
              isPublic
                ? "databases.fieldPublicHint"
                : "databases.fieldPublicHintOff",
            )}
            descriptionId={publicDescriptionId}
          >
            <CreateSwitch
              id="db-public"
              checked={isPublic}
              aria-describedby={publicDescriptionId}
              onCheckedChange={setIsPublic}
            />
          </CreateField>

          <CreateField
            label={t("databases.datadogKeyLabel")}
            htmlFor="db-datadog-key"
            optional
            description={t("databases.datadogKeyDescription")}
          >
            <Input
              id="db-datadog-key"
              type="password"
              autoComplete="off"
              value={datadogApiKey}
              onChange={(e) => setDatadogApiKey(e.target.value)}
              placeholder={t("databases.datadogKeyPlaceholder")}
              className={CREATE_INPUT_CLASS}
            />
          </CreateField>

          {datadogApiKey.trim() !== "" ? (
            <CreateSelectField
              id="db-datadog-site"
              label={t("databases.datadogSiteLabel")}
              description={t("databases.datadogSiteDescription")}
              value={datadogSite}
              onValueChange={setDatadogSite}
            >
              {DATADOG_SITES.map((code) => (
                <SelectItem key={code} value={code}>
                  {code}
                </SelectItem>
              ))}
            </CreateSelectField>
          ) : null}

          {capLimit ? (
            <CreateCapLimitAlert
              title={t("databases.capLimitTitle")}
              message={capLimit}
              upgradeLabel={t("databases.capLimitUpgrade")}
              showUpgrade={capLimitUpgrade}
            />
          ) : null}
        </CreateForm>
      </PageFrame>
    </DashboardLayout>
  );
}
