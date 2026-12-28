import type { ReactNode } from "react";
import { GoToFieldButton, PlanSummary } from "@/common/components/create-form";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { monthlyPriceLabel } from "@/common/lib/plan-list";
import { cn } from "@/common/lib/utils/utils";
import type { DatabaseCreatePricing } from "@/features/databases/lib/plan-review";

/**
 * What New Postgres costs a month as its form stands (w3-routine/286,
 * docs/render-artifacts/postgres-dashboard.md § New Postgres form: the price):
 * the price beside a control, the Monthly Total list and the action bar's
 * summary, all from `databaseCreatePricing`. The page and its loading frame
 * draw the same three, the frame's `reserved`: inkless, under bars.
 */

/** A control and, beside it, its own price a month: none while `cents` is
 *  undefined (no plan yet, or one without the control), "—" while unknown. */
export function PricedControl({
  id,
  cents,
  off = false,
  reserved = false,
  children,
}: {
  /** The price's id, for the control's `aria-describedby`. */
  id?: string;
  cents: number | null | undefined;
  /** The control is off or fixed, so its price is not in the total. */
  off?: boolean;
  reserved?: boolean;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <div className="flex items-center gap-4">
      {children}
      {cents === undefined ? null : (
        <span
          id={id}
          className={cn(
            "relative shrink-0 text-sm font-medium tabular-nums",
            off && "text-muted-foreground",
          )}
        >
          <Words reserved={reserved}>{monthlyPriceLabel(cents, t)}</Words>
        </span>
      )}
    </div>
  );
}

/** Render's Monthly Total: a line for the plan, the storage it bills and high
 *  availability while it is on, then what they come to. */
export function DatabaseMonthlyTotal({
  pricing,
  reserved = false,
}: {
  /** Undefined while the plan catalog loads. */
  pricing: DatabaseCreatePricing | undefined;
  reserved?: boolean;
}) {
  const { t } = useTranslations();
  const lines: { label: string; value?: string; cents?: number | null }[] = [
    {
      label: t("databases.monthlyTotalCompute"),
      value: pricing?.plan.name,
      cents: pricing?.planCents,
    },
  ];
  if (pricing?.storageGB != null) {
    const size = pricing.storageGB;
    const instances = pricing.billedInstances;
    lines.push({
      label: t("databases.fieldDisk"),
      value: pricing.storageInvalid
        ? "—"
        : instances > 1
          ? t("databases.monthlyTotalStorageInstances", { size, instances })
          : t("databases.storageSize", { size }),
      cents: pricing.storageCents,
    });
  }
  if (pricing?.highAvailability) {
    lines.push({
      label: t("databases.fieldHighAvailability"),
      value: t("databases.haEnabled"),
      cents: pricing.highAvailabilityCents,
    });
  }
  const price = (cents: number | null | undefined) =>
    cents === undefined ? (
      <Skeleton className="h-3.5 w-20" />
    ) : (
      <span className="relative shrink-0 font-medium tabular-nums">
        <Words reserved={reserved}>{monthlyPriceLabel(cents, t)}</Words>
      </span>
    );
  return (
    <ul
      aria-label={t("databases.monthlyTotalTitle")}
      className="space-y-3 rounded-lg border p-4 text-sm"
    >
      {lines.map((line) => (
        <li
          key={line.label}
          className="flex min-h-5 items-center justify-between gap-4"
        >
          <span className="relative">
            <Words reserved={reserved}>
              <span className="text-muted-foreground">{line.label}</span>{" "}
              <span className="font-medium">{line.value}</span>
            </Words>
          </span>
          {price(line.cents)}
        </li>
      ))}
      <li className="flex min-h-5 items-center justify-between gap-4 border-t pt-3">
        <span className="relative font-medium">
          <Words reserved={reserved}>{t("common.reviewChangesTotal")}</Words>
        </span>
        {price(pricing?.totalCents)}
      </li>
    </ul>
  );
}

/** The action bar's summary: the total, the plan's figures and the storage,
 *  which goes to its field, as on Render. A plan without a price shows none. */
export function DatabaseCreateSummary({
  pricing,
  loading,
  reserved = false,
}: {
  pricing: DatabaseCreatePricing | undefined;
  loading: boolean;
  reserved?: boolean;
}) {
  const { t } = useTranslations();
  const storage =
    pricing?.storageGB == null
      ? null
      : t("databases.createStorageFigure", { size: pricing.storageGB });
  return (
    <PlanSummary
      plan={pricing?.plan}
      loading={loading}
      reserved={reserved}
      total={
        pricing?.planCents == null
          ? undefined
          : monthlyPriceLabel(pricing.totalCents, t)
      }
    >
      {storage == null ? null : reserved ? (
        <span className="invisible">{storage}</span>
      ) : (
        <GoToFieldButton fieldId="db-disk">{storage}</GoToFieldButton>
      )}
    </PlanSummary>
  );
}

/** Words as they read, or, in a loading frame, their footprint under a bar. */
function Words({
  reserved,
  children,
}: {
  reserved: boolean;
  children: ReactNode;
}) {
  return reserved ? <ReservedText>{children}</ReservedText> : children;
}
