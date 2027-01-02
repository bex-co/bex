import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { PageSections } from "@/common/components/page-sections";
import { useTranslations } from "@/common/hooks/use-translations";
import { SelectItem } from "@/common/components/ui/select";
import {
  CreateSwitch,
  CreateActionBar,
  CreateCapLimitAlert,
  CreateField,
  CreateFields,
  CreateForm,
  CreateSelectField,
  PlanSummary,
} from "@/common/components/create-form";
import { CreateTextField } from "@/common/components/create-text-field";
import { useCreatePress } from "@/common/hooks/use-create-press";
import { heldByPlans } from "@/common/lib/create-held";
import { useKeyValueInstanceTypes } from "@/features/keyvalue/hooks/use-key-value-instance-types";
import { useCreateKeyValue } from "@/features/keyvalue/hooks/use-create-key-value";
import {
  MAXMEMORY_POLICIES,
  PERSISTENCE_LABEL_KEYS,
  PERSISTENCE_MODES,
  RECOMMENDED_MAXMEMORY_POLICY,
  recommendedSuffix,
} from "@/features/keyvalue/lib/labels";
import {
  KEY_VALUE_PLAN_SLOTS,
  PlanTierSlots,
} from "@/common/components/datastore-plan-preview";
import { PlanCatalogUnavailable } from "@/common/components/plan-catalog-unavailable";
import { CreateDataCenterField } from "@/common/components/create-data-center-field";
import {
  CREATE_PLAN_ROWS,
  ComputePlanList,
} from "@/common/components/compute-plan-list";
import { ProjectEnvironmentSelector } from "@/features/environments/components/project-environment-selector";
import { useFirstProject } from "@/features/projects/hooks/use-first-project";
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

// The persistence modes and maxmemory (eviction) policies live in the
// feature's shared lib so the create page and the detail-page editors agree.
// A paid plan defaults to journal-snapshot, matching the API create path. Free
// is Render's in-memory instance with no disk (w4/m726), so on Free the
// persistence control is locked at Off, as Render's form locks it. The plan
// list carries no Free note: Render's sets the Key Value note to null
// (`[REDIS]: null` in `useAutoGenerateProject-*.js`, read 2026-12-28, w37/067),
// and its title bar's View docs opens the docs, as bex's does.

/**
 * Render's "New Key Value" form (`/new/redis`, docs/render-artifacts/key-value.md):
 * a full page, not a dialog — bex's subset covers name, plan (tier cards from
 * the shared tiers catalog), the public (external endpoint) toggle, and the
 * Maxmemory Policy / Persistence Mode settings (w5/011, now backed by the
 * KeyValue CR). Project/Environment assignment uses the shared create selector.
 * In place of Render's Region it states the data center the store will run in
 * (ADR128, w10/m1021).
 * There is no version field, as Render's form has none: a new instance always
 * runs Valkey 8 (w4/743).
 */
export function NewKeyValuePage({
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
  } = useKeyValueInstanceTypes();
  const {
    create,
    dryRun,
    busy: creating,
    capLimit,
    capLimitUpgrade,
  } = useCreateKeyValue();

  const [name, setName] = useState("");
  const [planOverride, setPlanOverride] = useState<string | null>(null);
  const [isPublic, setIsPublic] = useState(false);
  const [maxmemoryPolicy, setMaxmemoryPolicy] = useState<string>(
    MAXMEMORY_POLICIES[0],
  );
  const [persistenceMode, setPersistenceMode] = useState<string>(
    PERSISTENCE_MODES[0],
  );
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

  const plan = planOverride ?? instanceTypes[0]?.id ?? "";
  const selectedPlan = instanceTypes.find((it) => it.id === plan);
  // Free, the first card, is preselected, so it counts as chosen while the
  // catalog first loads: the lock and the note never arrive late.
  const freeChosen =
    isFreeDatastorePlan(plan, selectedPlan?.name) ||
    (plan === "" && catalogLoading);
  const effectivePersistence = freeChosen ? "off" : persistenceMode;

  // Any name but an empty one, sent as typed (w6/465).
  const nameValid = name !== "";
  const press = useCreatePress(nameValid);
  const held = plan !== "" ? null : heldByPlans(catalogLoading, t);
  const canSubmit = held === null && !busy;

  async function handleSubmit() {
    if (!canSubmit) return;
    const input = (environmentId?: string) => ({
      name,
      plan,
      public: isPublic,
      maxmemoryPolicy,
      persistenceMode: effectivePersistence,
      environmentId,
    });
    const id = await firstProject.create(
      (environmentId) => create(input(environmentId)),
      () => dryRun(input()),
    );
    if (id) {
      await navigate({
        to: "/keyvalue/$keyValueId",
        params: { keyValueId: id },
      });
    }
  }

  const pageCopy = DATASTORE_CREATE.keyvalue;
  const copy = (field: DatastoreCreateField<"keyvalue">) =>
    datastoreCreateCopy("keyvalue", field, t);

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
                <DatastoreViewDocsLink href={DATASTORE_DOCS_HREF.keyvalue} />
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
                <PlanSummary plan={selectedPlan} loading={catalogLoading} />
              }
              blocked={held}
              errors={press.failed ? t("common.createErrors") : null}
            />
          }
        >
          <CreateFields>
            <PageSections
              sections={datastoreCreateSections("keyvalue", {
                project: !firstProject.hidden,
              })}
              draw={{
                name: (
                  <CreateTextField
                    id="kv-name"
                    {...copy("name")}
                    value={name}
                    onChange={setName}
                    placeholder={t("keyvalue.fieldNamePlaceholder")}
                    error={
                      !nameValid && press.pressed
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
                "data-center": <CreateDataCenterField />,
                "memory-policy": (
                  <CreateSelectField
                    id="kv-maxmemory"
                    {...copy("memory-policy")}
                    value={maxmemoryPolicy}
                    onValueChange={setMaxmemoryPolicy}
                  >
                    {MAXMEMORY_POLICIES.map((p) => (
                      <SelectItem key={p} value={p}>
                        {p}
                        {p === RECOMMENDED_MAXMEMORY_POLICY
                          ? recommendedSuffix(
                              t("keyvalue.fieldMaxmemoryRecommended"),
                            )
                          : ""}
                      </SelectItem>
                    ))}
                  </CreateSelectField>
                ),
                persistence: (
                  <CreateSelectField
                    id="kv-persistence"
                    {...copy("persistence")}
                    description={
                      freeChosen
                        ? t("keyvalue.persistenceFreeHint")
                        : copy("persistence").description
                    }
                    value={effectivePersistence}
                    onValueChange={setPersistenceMode}
                    disabled={freeChosen}
                  >
                    {PERSISTENCE_MODES.map((m) => (
                      <SelectItem key={m} value={m}>
                        {t(PERSISTENCE_LABEL_KEYS[m])}
                      </SelectItem>
                    ))}
                  </CreateSelectField>
                ),
                "plan-picker": (
                  <CreateField {...copy("plan-picker")}>
                    {/* The ready list's inert rows, one per catalog plan with its
                      connection-limit column, while the catalog first loads,
                      so nothing below jumps (w4/330, w6/m459); a settled failed
                      or empty catalog says so and retries in place (w4/m218). */}
                    {catalogLoading && instanceTypes.length === 0 ? (
                      <PlanTierSlots
                        count={KEY_VALUE_PLAN_SLOTS}
                        connections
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
                        ariaLabel={t("keyvalue.fieldPlan")}
                        onChange={setPlanOverride}
                        collapsedCount={CREATE_PLAN_ROWS}
                      />
                    )}
                  </CreateField>
                ),
                "public-access": (
                  <CreateField {...copy("public-access")} htmlFor="kv-public">
                    <CreateSwitch
                      id="kv-public"
                      checked={isPublic}
                      onCheckedChange={setIsPublic}
                    />
                  </CreateField>
                ),
              }}
            />

            {capLimit ? (
              <CreateCapLimitAlert
                title={t("keyvalue.capLimitTitle")}
                message={capLimit}
                upgradeLabel={t("keyvalue.capLimitUpgrade")}
                showUpgrade={capLimitUpgrade}
              />
            ) : null}
          </CreateFields>
        </PageFrame>
      </CreateForm>
    </DashboardLayout>
  );
}
