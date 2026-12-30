import type { Translate } from "../../common/vocabulary";
import {
  normalizeDegradedSources,
  type UsageSource,
} from "../usage/usage-glance";

export type MetricWireSeries = {
  unit: string | null;
  labels:
    readonly ({ field: string | null; value: string | null } | null)[] | null;
  values:
    readonly ({ time: string | null; value: number | null } | null)[] | null;
};

export type MetricPoint = { timestamp: string; value: number };

export type MetricSnapshot = {
  unit: string;
  points: MetricPoint[];
  current: number | null;
  degradedSources: UsageSource[];
  partial: boolean;
};

export function adaptMetricSeries(
  raw: readonly (MetricWireSeries | null)[] | null | undefined,
): MetricSnapshot {
  const series = (raw ?? []).filter(
    (candidate): candidate is MetricWireSeries => Boolean(candidate),
  );
  const totals = new Map<number, number>();
  let discarded = 0;
  let accepted = 0;
  const degraded: string[] = [];

  for (const item of series) {
    const labels = Object.fromEntries(
      (item.labels ?? []).flatMap((label) =>
        label?.field && label.value ? [[label.field, label.value]] : [],
      ),
    );
    degraded.push(...(labels.degraded_sources ?? "").split(","));
    for (const point of item.values ?? []) {
      const time = point?.time ? Date.parse(point.time) : Number.NaN;
      if (!Number.isFinite(time) || !Number.isFinite(point?.value)) {
        discarded += 1;
        continue;
      }
      accepted += 1;
      totals.set(time, (totals.get(time) ?? 0) + (point?.value ?? 0));
    }
  }

  const points = [...totals.entries()]
    .sort(([left], [right]) => left - right)
    .map(([time, value]) => ({
      timestamp: new Date(time).toISOString(),
      value,
    }));
  const units = new Set(series.map((item) => item.unit).filter(Boolean));
  return {
    unit: series.find((item) => item.unit)?.unit ?? "",
    points,
    current: points.at(-1)?.value ?? null,
    degradedSources: normalizeDegradedSources(degraded),
    partial:
      discarded > 0 ||
      (accepted > 0 &&
        series.some((item) => (item.values?.length ?? 0) === 0)) ||
      units.size > 1,
  };
}

export function newestMetricTimestamp(
  snapshots: readonly Pick<MetricSnapshot, "points">[],
): string | null {
  let newest: { timestamp: string; time: number } | null = null;
  for (const point of snapshots.flatMap((snapshot) => snapshot.points)) {
    const time = Date.parse(point.timestamp);
    if (Number.isFinite(time) && (!newest || time > newest.time)) {
      newest = { timestamp: point.timestamp, time };
    }
  }
  return newest?.timestamp ?? null;
}

/** What a page shows for a value that is not there. */
export const NO_VALUE = "—";

export function formatMetricValue(
  unit: string,
  value: number | null,
  t: Translate,
  language: string,
): string {
  if (value === null) return NO_VALUE;
  switch (unit) {
    case "cpu":
      return t("metrics.cores", { value: formatDecimal(value, 3, language) });
    case "MB":
      return formatBytes(value * 1024 * 1024, language);
    case "bytes":
      return formatBytes(value, language);
    case "percentage":
      return formatDecimal(value / 100, 1, language, "percent");
    case "seconds":
      return `${formatDecimal(value * 1_000, 0, language)} ms`;
    case "count":
      return value.toLocaleString(language, { maximumFractionDigits: 1 });
    default:
      return value.toLocaleString(language, { maximumFractionDigits: 2 });
  }
}

/**
 * The row of a metric for a screen reader, which makes one stop there: its
 * name, its value, how much its chart shows, and the note below them.
 */
export function metricRowLabel(
  t: Translate,
  {
    metric,
    value,
    points,
    note,
    loading,
  }: {
    metric: string;
    value: string;
    points: number;
    note?: string | null;
    loading: boolean;
  },
): string {
  if (loading) return t("metrics.loading", { metric });
  return [
    metric,
    value !== NO_VALUE && t("metrics.current", { value }),
    points > 0 && t("metrics.samples", { points }),
    note,
  ]
    .filter(Boolean)
    .join(", ");
}

/** Always `digits` decimals, written the language's way. What is above zero but
 * too small for them reads "<0.001", never "0.000". */
function formatDecimal(
  value: number,
  digits: number,
  language: string,
  style: "decimal" | "percent" = "decimal",
): string {
  const smallest = 10 ** -(style === "percent" ? digits + 2 : digits);
  const below = value > 0 && value < smallest;
  const shown = (below ? smallest : value).toLocaleString(language, {
    style,
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  });
  return below ? `<${shown}` : shown;
}

function formatBytes(value: number, language: string): string {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let shown = value;
  let index = 0;
  while (Math.abs(shown) >= 1024 && index < units.length - 1) {
    shown /= 1024;
    index += 1;
  }
  return `${formatDecimal(shown, index === 0 ? 0 : 1, language)} ${units[index]}`;
}
