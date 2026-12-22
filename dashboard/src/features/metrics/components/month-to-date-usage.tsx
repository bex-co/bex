import type { ReactNode } from "react";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { meteringSourceNames } from "@/common/lib/metering-sources";
import { formatMegabytes } from "@/features/metrics/lib/format";
import type { MonthToDateBandwidthFigures } from "@/features/metrics/hooks/use-month-to-date-bandwidth";

/** Render's footer rows: each traffic type, privatelink included. */
const USAGE_ROWS = [
  { key: "http", label: "metrics.trafficSourceHttp" },
  { key: "websocket", label: "metrics.usageWebsocket" },
  { key: "nat", label: "metrics.trafficSourceNat" },
  { key: "privatelink", label: "metrics.trafficSourcePrivateLink" },
] as const;

/**
 * Render's "Usage this month" box under the chart: the month's total beside
 * the title, then each traffic type's figure under it, which add up to it.
 * A degraded source marks the total with an asterisk and names itself in the
 * total's tooltip (w1/m50).
 */
export function MonthToDateUsage({
  figures,
  degradedSources,
}: {
  figures: MonthToDateBandwidthFigures;
  degradedSources: string[];
}) {
  const { t } = useTranslations();
  const degraded = degradedSources.length > 0;
  return (
    <UsageFrame
      total={
        <strong
          className="font-mono font-medium text-foreground tabular-nums"
          title={
            degraded
              ? t("metrics.bandwidthDegradedDetail", {
                  sources: meteringSourceNames(degradedSources, t),
                })
              : undefined
          }
        >
          {formatMegabytes(figures.total)}
          {degraded ? " *" : null}
        </strong>
      }
      value={(key) => formatMegabytes(figures[key])}
    />
  );
}

/**
 * The usage box while its figures load, at its final size: the title, with
 * placeholders for the total and each row. The route frames draw it too.
 */
export function MonthToDateUsageSkeleton() {
  return (
    <UsageFrame
      pending
      total={<Skeleton className="h-5 w-16" />}
      value={() => <Skeleton className="ml-auto h-4 w-14" />}
    />
  );
}

function UsageFrame({
  total,
  value,
  pending = false,
}: {
  total: ReactNode;
  value: (key: (typeof USAGE_ROWS)[number]["key"]) => ReactNode;
  pending?: boolean;
}) {
  const { t } = useTranslations();
  return (
    <section
      aria-label={t("metrics.usageThisMonth")}
      aria-busy={pending || undefined}
      className="rounded-md border p-3 text-sm"
    >
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span className="font-medium text-foreground">
          {t("metrics.usageThisMonth")}
        </span>{" "}
        {total}
      </div>
      <dl className="mt-2">
        {USAGE_ROWS.map((row) => (
          <div
            key={row.key}
            className="flex items-center justify-between gap-6 border-t py-1.5"
          >
            <dt className="text-muted-foreground">{t(row.label)}</dt>
            <dd className="text-right font-mono tabular-nums">
              {value(row.key)}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
