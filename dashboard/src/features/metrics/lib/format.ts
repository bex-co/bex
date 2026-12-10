import { formatBytes } from "@/common/lib/format/format-bytes";
import type { Translate } from "@/common/hooks/use-translations";
import type { MetricId } from "@/features/metrics/types";

/**
 * Formats a metric's value for its unit, matching bex-api's `unit` field, in
 * the dashboard's language.
 */
export function formatMetricValue(
  unit: string,
  value: number,
  t: Translate,
): string {
  switch (unit) {
    case "cpu":
      return t("metrics.cpuCores", { value: toFixedNonzero(value, 3) });
    case "MB":
      return formatMegabytes(value);
    case "bytes":
      return formatBytes(value);
    case "seconds":
      return `${(value * 1000).toFixed(0)} ms`;
    case "percentage":
      return `${toFixedNonzero(value, 1)}%`;
    case "count":
      return formatCount(value);
    default:
      return String(value);
  }
}

const GIB = 1024 ** 3;

/**
 * A provisioned disk size as the plan, disk and autoscaling copy state it:
 * whole "GB" (bex's GB is 2^30 bytes, w4/513). Sizes below one GB are not a
 * provisioned size, so they keep the byte formatter.
 */
export function formatDiskCapacity(bytes: number): string {
  if (bytes < GIB) return formatBytes(bytes);
  const gb = Math.round((bytes / GIB) * 100) / 100;
  return `${gb} GB`;
}

/** Compact axis/tooltip value — shorter than formatMetricValue's full label. */
export function formatMetricShort(unit: string, value: number): string {
  switch (unit) {
    case "cpu":
      return toFixedNonzero(value, 2);
    case "MB":
      return formatMegabytes(value, 1);
    case "bytes":
      return formatBytes(value, 1);
    case "seconds":
      return `${(value * 1000).toFixed(0)}ms`;
    case "percentage":
      return `${toFixedNonzero(value, 0)}%`;
    case "count":
      return formatCount(value);
    default:
      return String(value);
  }
}

/**
 * Gridline values for an axis: min, midpoint, max (w4/382). Instances and
 * requests are whole things, so a count axis snaps the midpoint to an integer
 * and drops it when that collides with an end ("0, 1" not "0, 0.5, 1"). A flat
 * axis keeps its repeated value so it still renders one label.
 */
export function axisTickValues(
  unit: string,
  min: number,
  max: number,
): number[] {
  const mid = (min + max) / 2;
  if (unit !== "count" || Number.isInteger(mid) || min === max) {
    return [min, mid, max];
  }
  const snapped = Math.round(mid);
  return snapped > min && snapped < max ? [min, snapped, max] : [min, max];
}

/**
 * Labels for one axis' tick values (w4/381). The compact formatter rounds
 * each tick independently, so a narrow range (midpoint ≈0.7%, max ≈1.4%)
 * labels two gridlines `1%`. Here the whole axis shares the smallest extra
 * precision that makes every differing value's label distinct; ordinary
 * magnitudes keep the compact labels unchanged, and a flat axis (all
 * values equal) keeps its single repeated label rather than inventing
 * precision. Capped escalation: past a few extra digits the values are
 * indistinguishable at chart scale anyway.
 */
export function formatAxisTickLabels(unit: string, values: number[]): string[] {
  const base = values.map((v) => formatMetricShort(unit, v));
  if (new Set(base).size === base.length || new Set(values).size <= 1) {
    return base;
  }
  for (let extra = 1; extra <= 4; extra++) {
    const labels = values.map((v) => formatShortExtra(unit, v, extra));
    if (new Set(labels).size === labels.length) {
      return labels;
    }
  }
  return values.map((v) => formatShortExtra(unit, v, 4));
}

/** formatMetricShort with `extra` more fractional digits than the base. */
function formatShortExtra(unit: string, value: number, extra: number): string {
  switch (unit) {
    case "cpu":
      return toFixedNonzero(value, 2 + extra);
    case "MB":
      return formatMegabytes(value, 1 + extra);
    case "bytes":
      return formatBytes(value, 1 + extra);
    case "seconds":
      return `${(value * 1000).toFixed(extra)}ms`;
    case "percentage":
      return `${toFixedNonzero(value, extra)}%`;
    case "count":
      return Math.abs(value) >= 1000
        ? `${(value / 1000).toFixed(1 + extra)}K`
        : value.toFixed(extra);
    default:
      return value.toFixed(extra);
  }
}

/**
 * `value.toFixed(digits)`, except a nonzero value that would round to zero
 * keeps three significant digits instead (`0.000125`, `0.0710`; exponent
 * notation like `1.00e-9` below 1e-6 keeps the label bounded). A lightly used
 * service's CPU/percentage readings stay legible and its axis ticks distinct,
 * while ordinary magnitudes and true zero keep the fixed convention.
 */
function toFixedNonzero(value: number, digits: number): string {
  const fixed = value.toFixed(digits);
  if (value === 0 || !Number.isFinite(value) || Number(fixed) !== 0) {
    return fixed;
  }
  return value.toPrecision(3);
}

/** Formats a monthToDateBandwidth MB figure using the same byte-unit scaling. */
export function formatMegabytes(mb: number, digits?: number): string {
  return formatBytes(mb * 1024 * 1024, digits);
}

function formatCount(value: number): string {
  if (Math.abs(value) >= 1000) {
    return `${(value / 1000).toFixed(1)}K`;
  }
  // Integer request counts (http_requests after w4/m108) and whole instance
  // counts render without a decimal; rare fractional leftovers from
  // increase() extrapolation keep one digit.
  return value.toFixed(value % 1 === 0 ? 0 : 1);
}

/** Human label for a metric id, matching Render's naming for each chart. */
export const METRIC_LABELS: Record<MetricId, string> = {
  cpu: "CPU",
  memory: "Memory",
  cpu_limit: "CPU Limit",
  memory_limit: "Memory Limit",
  instance_count: "Total Instances",
  http_requests: "Total Requests",
  http_latency: "Response Times",
  bandwidth: "Outbound Bandwidth",
  cpu_target: "CPU Target",
  memory_target: "Memory Target",
};
