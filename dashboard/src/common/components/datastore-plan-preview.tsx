import type { ReactNode } from "react";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Skeleton } from "@/common/components/ui/skeleton";
import { RadioDot } from "@/common/components/radio-dot";
import {
  COMPUTE_PLAN_LIST_CLASS,
  COMPUTE_PLAN_ROW_CLASS,
  type ComputePlanTier,
} from "@/common/components/compute-plan-list";
import { usePlanRowWords } from "@/common/hooks/use-plan-row-words";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { cn } from "@/common/lib/utils/utils";
import {
  computePlanRowClasses,
  planListCollapses,
} from "@/common/lib/plan-list";
import { useTranslations } from "@/common/hooks/use-translations";
import { FreePlanNote } from "@/common/components/free-plan-note";
import { DiskAutoscalingHint } from "@/features/databases/components/disk-autoscaling-hint";

/**
 * Inert tier rows with a ready plan row's anatomy (ComputePlanList): the list
 * frame, the row box, the radio, a name line with the specs under it on a
 * narrow list or beside it on a wide one, and the price — so a plan region
 * keeps its geometry while the catalog loads (w4/m208). `connections` adds
 * the connection-limit column every Key Value row carries (w6/m459);
 * `collapsedCount` stands for the rows a collapsed create list shows and its
 * "Show all plans" button. With the catalog's `tiers` already read, each slot
 * reserves its row's own words instead, so it wraps as the row will at this
 * width and in this language (w1/182).
 */
export function PlanTierSlots({
  count = 3,
  connections = false,
  collapsedCount,
  tiers = [],
}: {
  count?: number;
  connections?: boolean;
  collapsedCount?: number;
  tiers?: readonly ComputePlanTier[];
}) {
  const words = usePlanRowWords();
  const known = tiers.length > 0;
  const total = known ? tiers.length : count;
  const collapses = planListCollapses(total, collapsedCount);
  const rows = collapses ? (collapsedCount ?? total) : total;
  // The ready row's own layout classes, so each slot takes the row's shape.
  const row = computePlanRowClasses(
    known ? tiers.some((it) => it.connectionLimit) : connections,
  );
  return (
    <div className={COMPUTE_PLAN_LIST_CLASS} aria-hidden="true">
      {Array.from({ length: rows }, (_, i) => {
        const tier = tiers.at(i);
        const text = tier ? words(tier) : undefined;
        return (
          <div
            key={i}
            className={`${COMPUTE_PLAN_ROW_CLASS} flex-wrap border-transparent`}
          >
            <RadioDot checked={false} />
            <span className={row.specs}>
              <span className={`flex h-6 items-center ${row.name}`}>
                <Skeleton className="h-4 w-24" />
              </span>
              {text ? (
                <span className={row.specLine}>
                  <Reserved className={row.cpu}>{text.cpu}</Reserved>
                  <Reserved className={row.ram}>{text.ram}</Reserved>
                  {text.connections ? (
                    <Reserved className={row.conn}>{text.connections}</Reserved>
                  ) : null}
                </span>
              ) : (
                <span className={`min-h-5 items-center ${row.specLine}`}>
                  <span className={`flex h-5 items-center ${row.cpu}`}>
                    <Skeleton className="h-3.5 w-12" />
                  </span>
                  <span className={`flex h-5 items-center ${row.ram}`}>
                    <Skeleton className="h-3.5 w-16" />
                  </span>
                  {connections ? (
                    <span className={`flex h-5 items-center ${row.conn}`}>
                      <Skeleton className="h-3.5 w-24" />
                    </span>
                  ) : null}
                </span>
              )}
            </span>
            <span className={`flex justify-end ${row.price}`}>
              {text ? (
                <Reserved>{text.price}</Reserved>
              ) : (
                <Skeleton className="h-4 w-16" />
              )}
            </span>
            {tier?.available === false && tier.unavailableReason ? (
              // A paused row's reason, on its own line as on the ready row.
              <span className="basis-full ps-7 text-sm">
                <Reserved className="block">{tier.unavailableReason}</Reserved>
              </span>
            ) : null}
          </div>
        );
      })}
      {collapses ? (
        <div className="px-1.5 pt-1 pb-0.5">
          <Skeleton className="h-11 w-36 rounded-md sm:h-9" />
        </div>
      ) : null}
    </div>
  );
}

/** A slot's words, laid out invisibly under a bar the size of their box. */
function Reserved({
  className,
  children,
}: {
  className?: string;
  children: ReactNode;
}) {
  return (
    <span className={cn("relative", className)}>
      <ReservedText>{children}</ReservedText>
    </span>
  );
}

/**
 * How many tiers each datastore catalog serves (lego/types/tiers/tiers.yaml),
 * so the loading grid has the ready grid's rows. Postgres went from three to
 * six with the ≥1-CPU plans (w2/m171): two rows at three columns, six stacked
 * on a phone.
 */
export const POSTGRES_PLAN_SLOTS = 6;
/** One slot per Key Value catalog tier, paused ones included. */
export const KEY_VALUE_PLAN_SLOTS = 9;

const PLAN_COPY = {
  postgres: {
    title: "databases.planTitle",
    description: "databases.planDescription",
    cancel: "databases.planPickerCancel",
    save: "databases.planPickerSave",
    slots: POSTGRES_PLAN_SLOTS,
    connections: false,
    freeNote: "databases.planPickerFree",
    // The Storage row below the footer (Render's Plan page Storage, w2/m307),
    // then Storage Autoscaling's switch row under it (w3/m641).
    storage: {
      title: "databases.storageTitle",
      edit: "databases.storageEdit",
      autoscaling: "databases.diskAutoscalingLabel",
      autoscalingUnsupported: "databases.diskAutoscalingPlanUnsupported",
    },
  },
  keyvalue: {
    title: "keyvalue.planTitle",
    description: "keyvalue.planDescription",
    cancel: "keyvalue.planPickerCancel",
    save: "keyvalue.planPickerSave",
    slots: KEY_VALUE_PLAN_SLOTS,
    connections: true,
    freeNote: null,
    storage: null,
  },
} as const;

/**
 * A datastore plan card before its resource or code is ready: the ready
 * card's real title, description, tier slots and bordered footer — plus
 * Postgres's Storage and Storage Autoscaling rows, their values slots — inert,
 * so every loading stage keeps the ready bounds (w4/m208).
 */
export function DatastorePlanPreview({
  kind,
  free = false,
}: {
  kind: keyof typeof PLAN_COPY;
  /** A Free Postgres database, whose card carries Render's Free note above
   *  the plan rows (w4/m727, w37/056). */
  free?: boolean;
}) {
  const { t } = useTranslations();
  const copy = PLAN_COPY[kind];
  return (
    <Card inert aria-busy="true">
      <CardHeader>
        <CardTitle>{t(copy.title)}</CardTitle>
        <CardDescription>{t(copy.description)}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {free && copy.freeNote ? (
          <FreePlanNote note={t(copy.freeNote)} />
        ) : null}
        <PlanTierSlots count={copy.slots} connections={copy.connections} />
        <div className="flex justify-end gap-2 border-t pt-4">
          <Button variant="outline" disabled>
            {t(copy.cancel)}
          </Button>
          <Button disabled>{t(copy.save)}</Button>
        </div>
        {copy.storage ? (
          <>
            {/* The ready row's classes; its `#storage` id is the ready
                control's alone (w3/m656). */}
            <div className="flex scroll-mt-6 items-center justify-between gap-4 border-t pt-4">
              <div className="min-w-0 space-y-1">
                <p className="text-sm font-medium">{t(copy.storage.title)}</p>
                {/* The size line: text-sm's 20px line box. */}
                <Skeleton className="h-5 w-12" />
              </div>
              <Button variant="outline" size="sm" disabled>
                {t(copy.storage.edit)}
              </Button>
            </div>
            <div className="flex items-center justify-between gap-4 border-t pt-4">
              <div className="min-w-0 space-y-1">
                <p className="text-sm font-medium">
                  {t(copy.storage.autoscaling)}
                </p>
                {/* The size and cap line, a slot like the Storage size. */}
                <Skeleton className="h-5 w-40" />
                <p className="relative max-w-prose text-sm">
                  <ReservedText>
                    <DiskAutoscalingHint />
                  </ReservedText>
                </p>
                {free ? (
                  <p className="relative text-sm">
                    <ReservedText>
                      {t(copy.storage.autoscalingUnsupported)}
                    </ReservedText>
                  </p>
                ) : null}
              </div>
              {/* The switch; its position is data. */}
              <Skeleton className="h-5 w-9 shrink-0 rounded-full" />
            </div>
          </>
        ) : null}
      </CardContent>
    </Card>
  );
}
