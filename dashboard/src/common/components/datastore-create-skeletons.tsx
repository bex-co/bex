import type { ReactNode } from "react";
import { CREATE_PLAN_ROWS } from "@/common/components/compute-plan-list";
import { DataCenterValueSkeleton } from "@/common/components/create-data-center-field";
import {
  CREATE_INPUT_CLASS,
  CreateActionBarSkeleton,
  CreateFieldSkeleton,
  PlanSummary,
  ProjectSelectsSkeleton,
  SwitchSkeleton,
} from "@/common/components/create-form";
import {
  KEY_VALUE_PLAN_SLOTS,
  POSTGRES_PLAN_SLOTS,
  PlanTierSlots,
} from "@/common/components/datastore-plan-preview";
import { DatastoreViewDocsLink } from "@/common/components/datastore-view-docs-link";
import { FreePlanNote } from "@/common/components/free-plan-note";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { PageSectionsSkeleton } from "@/common/components/page-sections";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { Region } from "@/common/components/skeleton-frame";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  useCachedDatabasePlans,
  useCachedKeyValuePlans,
} from "@/common/hooks/use-cached-datastore-plans";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  DATASTORE_CREATE,
  datastoreCreateCopy,
  datastoreCreateSections,
  type DatastoreCreateField,
  type DatastoreCreateKind,
} from "@/common/lib/datastore-create";
import {
  DATASTORE_DOCS_HREF,
  isFreeDatastorePlan,
} from "@/common/lib/datastore-plan";
import { cn } from "@/common/lib/utils/utils";
import {
  DatabaseCreateSummary,
  DatabaseMonthlyTotal,
  PricedControl,
} from "@/features/databases/components/database-create-price";
import { DiskAutoscalingHint } from "@/features/databases/components/disk-autoscaling-hint";
import { FixedDiskNote } from "@/features/databases/components/fixed-disk-note";
import { PlanSwitchNote } from "@/features/databases/components/plan-switch-note";
import { databaseCreatePricing } from "@/features/databases/lib/plan-review";
import { planStorageFixed } from "@/features/databases/lib/storage";
import { useFirstResource } from "@/features/projects/hooks/use-first-resource";

interface FrameProps {
  /** The URL names the environment, so the form opens with it chosen, and
   *  keeps its Project row for a workspace's first resource too (w1/m686). */
  environmentChosen?: boolean;
}

/** The controls both forms have that are not an input's bar. */
const SHARED_CONTROLS: Record<string, ReactNode> = {
  "project-environment": <ProjectSelectsSkeleton />,
  "data-center": <DataCenterValueSkeleton />,
  "public-access": <SwitchSkeleton />,
};

/**
 * A datastore create page while it loads, at `/new/…` or an environment's URL:
 * the form's own fields (`datastoreCreateSections`), each row with its own
 * copy over an input's bar, or what `controls` puts in its place.
 */
function DatastoreCreateSkeleton<Kind extends DatastoreCreateKind>({
  kind,
  summary,
  controls,
  descriptions = {},
  environmentChosen,
}: FrameProps & {
  kind: Kind;
  /** What the form costs as it opens: the plan it preselects, once the
   *  loader's catalog read lands. */
  summary: ReactNode;
  controls: { [Field in DatastoreCreateField<Kind>]?: ReactNode };
  /** A row whose description the plan decides, or a link ends. */
  descriptions?: { [Field in DatastoreCreateField<Kind>]?: ReactNode };
}) {
  const { t } = useTranslations();
  const first = useFirstResource();
  const copy = DATASTORE_CREATE[kind];
  const sections = datastoreCreateSections(kind, {
    project: environmentChosen || !first,
  });
  const draw: { [Field in DatastoreCreateField<Kind>]?: ReactNode } = {};
  for (const field of sections) {
    const row = datastoreCreateCopy(kind, field, t);
    draw[field] = (
      <CreateFieldSkeleton
        {...row}
        description={descriptions[field] ?? row.description}
      >
        {controls[field] ?? SHARED_CONTROLS[field]}
      </CreateFieldSkeleton>
    );
  }
  return (
    <PageFrame
      pending={`${kind}-create`}
      width="standard"
      header={
        <PageHeader
          title={t(copy.title)}
          description={t(copy.description)}
          actions={<DatastoreViewDocsLink href={DATASTORE_DOCS_HREF[kind]} />}
        />
      }
      footer={
        <Region name="actions">
          <CreateActionBarSkeleton
            submitLabel={t(copy.submit)}
            cancelLabel={t(copy.cancel)}
            summary={summary}
            blocked={t("common.createBlockedName")}
          />
        </Region>
      }
    >
      <div className="space-y-8">
        <PageSectionsSkeleton sections={sections} draw={draw} />
      </div>
    </PageFrame>
  );
}

/**
 * Whether the plan a datastore form preselects, the catalog's first, is Free:
 * assumed while the loader's catalog read has not landed, as the form assumes
 * it while its catalog loads.
 */
function preselectsFree(plan: { id: string; name: string } | undefined) {
  return plan == null || isFreeDatastorePlan(plan.id, plan.name);
}

export function KeyValueCreatePageSkeleton({ environmentChosen }: FrameProps) {
  const { t } = useTranslations();
  // The loader's catalog read, once it lands (w1/182).
  const plans = useCachedKeyValuePlans();
  const free = preselectsFree(plans.at(0));
  return (
    <DatastoreCreateSkeleton
      kind="keyvalue"
      summary={<PlanSummary plan={plans.at(0)} loading reserved />}
      environmentChosen={environmentChosen}
      // Free, the preselected plan, locks persistence at Off (w4/m726).
      descriptions={
        free ? { persistence: t("keyvalue.persistenceFreeHint") } : {}
      }
      controls={{
        // Each row's specs, connection limit and price wrap onto a second
        // line at 390 px: reserved once the catalog is read. Render's Key
        // Value list carries no Free note (w37/067).
        "plan-picker": (
          <PlanTierSlots
            count={KEY_VALUE_PLAN_SLOTS}
            connections
            collapsedCount={CREATE_PLAN_ROWS}
            tiers={plans}
          />
        ),
      }}
    />
  );
}

export function DatabaseCreatePageSkeleton({ environmentChosen }: FrameProps) {
  const { t } = useTranslations();
  // The loader's catalog read, once it lands (w1/182): the form preselects
  // its first plan, whose disk and high availability decide two rows.
  const plans = useCachedDatabasePlans();
  const plan = plans.at(0);
  // The form opens with its storage empty and high availability off.
  const pricing =
    plan &&
    databaseCreatePricing({
      plan,
      diskSizeGB: null,
      storageInvalid: false,
      highAvailability: false,
    });
  return (
    <DatastoreCreateSkeleton
      kind="database"
      summary={<DatabaseCreateSummary pricing={pricing} loading reserved />}
      environmentChosen={environmentChosen}
      descriptions={{ "disk-autoscaling": <DiskAutoscalingHint /> }}
      controls={{
        "plan-picker": (
          <>
            {preselectsFree(plan) ? (
              <FreePlanNote note={t("databases.planPickerFree")} />
            ) : null}
            <PlanTierSlots
              count={POSTGRES_PLAN_SLOTS}
              collapsedCount={CREATE_PLAN_ROWS}
              tiers={plans}
            />
          </>
        ),
        // A fixed disk (Free's) is a sentence that wraps at 390 px; any other
        // plan's is the size input.
        storage: (
          <PricedControl cents={pricing?.storageFieldCents} reserved>
            {plan && planStorageFixed(plan) ? (
              <FixedDiskNote>
                <span className="relative">
                  <ReservedText>
                    {t("databases.fieldDiskFixed", { size: plan.storageGB })}
                  </ReservedText>
                </span>
              </FixedDiskNote>
            ) : (
              <Skeleton className={cn(CREATE_INPUT_CLASS, "w-40 rounded-md")} />
            )}
          </PricedControl>
        ),
        "disk-autoscaling": (
          <>
            <SwitchSkeleton />
            <PlanSwitchNote pending={plan == null} reserved>
              {plan && !plan.supportsDiskAutoscaling
                ? t("databases.fieldDiskAutoscalingPlanUnsupported", {
                    name: plan.name,
                  })
                : null}
            </PlanSwitchNote>
          </>
        ),
        "high-availability": (
          <>
            <PricedControl cents={pricing?.standbyCents} reserved>
              <SwitchSkeleton />
            </PricedControl>
            <PlanSwitchNote pending={plan == null} reserved>
              {plan && !plan.supportsHighAvailability
                ? t("databases.fieldHighAvailabilityPlanUnsupported", {
                    name: plan.name,
                  })
                : null}
            </PlanSwitchNote>
          </>
        ),
        "monthly-total": <DatabaseMonthlyTotal pricing={pricing} reserved />,
      }}
    />
  );
}
