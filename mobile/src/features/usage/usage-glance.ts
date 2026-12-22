import type { Translate } from "../../common/vocabulary";
import { en } from "../../translations/en";

export type UsageCoverageState =
  "complete" | "partial" | "unknown" | "unavailable" | "healthy-empty";

export type UsageCoverageWire = {
  state?: string | null;
  through?: string | null;
  degradedSources?: readonly (string | null)[] | null;
};

export type UsageRowWire = {
  kind?: string | null;
  total?: number | null;
};

export type ServiceUsageWire = {
  rows?: readonly (UsageRowWire | null)[] | null;
};

export type UsageSummaryWire = {
  period?: string | null;
  coverage?: UsageCoverageWire | null;
  services?: readonly (ServiceUsageWire | null)[] | null;
};

/** What the server meters from. `backend-vocabulary.test.ts` reads the Go
 * constants and fails when one has no name in the catalog. */
type UsageSource = keyof typeof en.usageGlance.sources;
const USAGE_SOURCES = Object.keys(en.usageGlance.sources) as UsageSource[];

export type UsageTotal = {
  /** Backend meter id; usageMeterLabel names it. */
  kind: string;
  total: number;
};

export type UsageGlance = {
  period: string | null;
  state: UsageCoverageState;
  /** A refresh failed after this payload was cached; evidence stays visible. */
  refreshUnavailable: boolean;
  through: string | null;
  degradedSources: UsageSource[];
  totals: UsageTotal[];
};

type Meter = keyof typeof en.usageGlance.meters;
type MeterUnit =
  | "hours"
  | "minutes"
  | "gbHours"
  | "cpuHours"
  | "vcpuHours"
  | "bytes"
  | "dollars"
  | "count";

// Every meter bex-api has, in the order shown. The dashboard's units
// (`pricing.unitFor`), except that storage is in GB-hours: a part of a month in
// GB-months is too small to read. `backend-vocabulary.test.ts` reads the Go
// constants and fails when one is missing here or has no label.
const METERS: Record<Meter, MeterUnit> = {
  instance_seconds: "hours",
  cron_instance_seconds: "minutes",
  cron_minimum_microusd: "dollars",
  egress_bytes: "bytes",
  build_seconds: "minutes",
  storage_gb_seconds: "gbHours",
  // A Postgres's provisioned storage capacity bills from
  // storageCapacity.billedFrom; its used bytes stay a reading beside it, so
  // the two lines sort adjacent (w4/m713).
  storage_capacity_gb_seconds: "gbHours",
  disk_gb_seconds: "gbHours",
  custom_domain_seconds: "hours",
  object_storage_gb_seconds: "gbHours",
  object_storage_ingress_bytes: "bytes",
  object_storage_egress_bytes: "bytes",
  sandbox_compute_seconds: "vcpuHours",
  sandbox_cpu_seconds: "cpuHours",
  sandbox_memory_gb_seconds: "gbHours",
  sandbox_snapshot_gb_seconds: "gbHours",
  agent_model_cost_microusd: "dollars",
  agent_model_input_tokens: "count",
  agent_model_output_tokens: "count",
  agent_model_cache_read_tokens: "count",
  agent_model_cache_write_tokens: "count",
};
const METER_ORDER: readonly string[] = Object.keys(METERS);

export function knownMeter(kind: string): kind is Meter {
  return Object.hasOwn(METERS, kind);
}

/** A newer server's meter has no name here, and its raw id is not one. */
export function usageMeterLabel(t: Translate, kind: string): string {
  return t(
    knownMeter(kind) ? `usageGlance.meters.${kind}` : "usageGlance.otherMeter",
  );
}

export function knownUsageSource(source: string): source is UsageSource {
  return Object.hasOwn(en.usageGlance.sources, source);
}

/** The line that names the delayed sources. */
export function degradedSourcesNote(
  t: Translate,
  sources: UsageGlance["degradedSources"],
): string {
  return t("usageGlance.degraded", {
    sources: sources
      .map((source) => t(`usageGlance.sources.${source}`))
      .join(", "),
  });
}

// What a meter id ends in says what it counts.
function meterUnit(kind: string): MeterUnit {
  if (knownMeter(kind)) return METERS[kind];
  if (kind.endsWith("_gb_seconds")) return "gbHours";
  if (kind.endsWith("_seconds")) return "hours";
  if (kind.endsWith("_bytes")) return "bytes";
  if (kind.endsWith("_microusd")) return "dollars";
  return "count";
}

/**
 * Converts the API payload into honest mobile display state. In particular,
 * absent/null totals are discarded instead of becoming zero, and coverage
 * that predates the explicit contract remains unknown even when old positive
 * totals are available.
 */
export function buildUsageGlance(input: {
  summary: UsageSummaryWire | null | undefined;
  unavailable?: boolean;
}): UsageGlance {
  const totals = aggregateTotals(input.summary?.services);
  const coverage = input.summary?.coverage;
  const reported = normalizeCoverageState(coverage?.state);
  const state: UsageCoverageState = input.summary
    ? reported === "complete" && hasHealthyEmptyEvidence(input.summary.services)
      ? "healthy-empty"
      : reported
    : input.unavailable
      ? "unavailable"
      : "unknown";

  return {
    period: normalizePeriod(input.summary?.period),
    state,
    refreshUnavailable: Boolean(input.summary && input.unavailable),
    through: normalizeTimestamp(coverage?.through),
    degradedSources: normalizeDegradedSources(coverage?.degradedSources),
    totals,
  };
}

function hasHealthyEmptyEvidence(
  services: readonly (ServiceUsageWire | null)[] | null | undefined,
): boolean {
  if (!services) return false;
  for (const service of services) {
    if (!service?.rows) return false;
    for (const row of service.rows) {
      const kind = row?.kind?.trim();
      const total = row?.total;
      if (
        !kind ||
        typeof total !== "number" ||
        !Number.isFinite(total) ||
        total !== 0
      ) {
        return false;
      }
    }
  }
  return true;
}

export function aggregateTotals(
  services: readonly (ServiceUsageWire | null)[] | null | undefined,
): UsageTotal[] {
  const byKind = new Map<string, number>();
  for (const service of services ?? []) {
    for (const row of service?.rows ?? []) {
      const kind = row?.kind?.trim();
      const total = row?.total;
      if (
        !kind ||
        typeof total !== "number" ||
        !Number.isFinite(total) ||
        total < 0
      ) {
        continue;
      }
      byKind.set(kind, (byKind.get(kind) ?? 0) + total);
    }
  }
  return [...byKind.entries()]
    .sort(
      ([left], [right]) =>
        meterOrder(left) - meterOrder(right) || left.localeCompare(right),
    )
    .map(([kind, total]) => ({ kind, total }));
}

export function formatUsageTotal(
  kind: string,
  total: number,
  t: Translate,
  language: string,
): string {
  const unit = meterUnit(kind);
  switch (unit) {
    case "bytes":
      return formatBytes(total, t, language);
    case "dollars":
      return formatDollars(total / 1_000_000, language);
    case "count":
      return total.toLocaleString(language, { maximumFractionDigits: 2 });
    default: {
      // Sandbox compute counts thousandths of a vCPU.
      const seconds =
        unit === "vcpuHours" ? 3_600_000 : unit === "minutes" ? 60 : 3_600;
      const value = total / seconds;
      return t(`usageGlance.units.${unit}`, {
        value: value.toLocaleString(language, {
          maximumFractionDigits: value < 10 ? 2 : 1,
        }),
      });
    }
  }
}

function normalizeCoverageState(
  value: string | null | undefined,
): "complete" | "partial" | "unknown" {
  switch (value?.trim().toLowerCase()) {
    case "complete":
      return "complete";
    case "partial":
      return "partial";
    default:
      return "unknown";
  }
}

function normalizeTimestamp(value: string | null | undefined): string | null {
  if (!value || !Number.isFinite(Date.parse(value))) return null;
  return new Date(value).toISOString();
}

function normalizePeriod(value: string | null | undefined): string | null {
  return value && /^\d{4}-(0[1-9]|1[0-2])$/.test(value) ? value : null;
}

/** Each delayed source once, in the catalog's order. "other" is the server's
 * word for the rest of a long list, and every source newer than the app. */
function normalizeDegradedSources(
  values: readonly (string | null)[] | null | undefined,
): UsageSource[] {
  const reported = new Set<UsageSource>();
  for (const value of values ?? []) {
    const source = value?.trim();
    if (source) reported.add(knownUsageSource(source) ? source : "other");
  }
  return USAGE_SOURCES.filter((source) => reported.has(source));
}

function meterOrder(kind: string): number {
  const index = METER_ORDER.indexOf(kind);
  return index < 0 ? METER_ORDER.length : index;
}

// 1 GB is 1,024 MB, as the dashboard and the bill count it.
function formatBytes(value: number, t: Translate, language: string): string {
  const units = ["bytes", "kilobytes", "megabytes", "gigabytes", "terabytes"];
  let shown = value;
  let index = 0;
  while (shown >= 1_024 && index < units.length - 1) {
    shown /= 1_024;
    index += 1;
  }
  return t(`usageGlance.units.${units[index]}`, {
    value: shown.toLocaleString(language, {
      maximumFractionDigits: index === 0 ? 0 : 1,
    }),
  });
}

function formatDollars(value: number, language: string): string {
  if (value > 0 && value < 0.01) return "<$0.01";
  return `$${value.toLocaleString(language, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`;
}
