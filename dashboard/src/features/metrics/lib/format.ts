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

/** Extra fractional digits an axis may add before giving up (w4/381). */
const MAX_EXTRA_DIGITS = 4;

/**
 * Labels for one axis' tick values, at one precision for the whole axis
 * (w4/381). The compact formatter rounds each tick on its own, so a narrow
 * range (midpoint ≈0.7%, max ≈1.4%) labels two gridlines `1%`, and a cpu or
 * percentage tick that rounds to zero falls back to three significant digits
 * beside its neighbours' fixed ones (`0% | 0.458% | 1%`, w3-routine/244).
 * Differing ticks share the smallest extra precision that keeps their labels
 * distinct and, for cpu and percentage, every nonzero tick nonzero
 * (`0.0% | 0.5% | 0.9%`). Ordinary magnitudes keep the compact labels, and a
 * flat axis keeps its single repeated label rather than inventing precision.
 * Past a few extra digits the values are indistinguishable at chart scale, so
 * the escalation is capped; a cpu or percentage axis that reaches the cap
 * keeps the compact labels, which never print a nonzero tick as zero.
 */
export function formatAxisTickLabels(unit: string, values: number[]): string[] {
  const base = values.map((v) => formatMetricShort(unit, v));
  if (new Set(values).size <= 1) return base;
  // The units whose compact labels give a too-small tick its own precision.
  const nonzero = unit === "cpu" || unit === "percentage";
  if (!nonzero && allDistinct(base)) return base;
  for (let extra = nonzero ? 0 : 1; extra <= MAX_EXTRA_DIGITS; extra++) {
    const labels = values.map((v) => formatShortExtra(unit, v, extra));
    const readsZero = (v: number, i: number) =>
      v !== 0 && Number.parseFloat(labels[i]) === 0;
    if (allDistinct(labels) && !(nonzero && values.some(readsZero))) {
      return labels;
    }
  }
  return nonzero
    ? base
    : values.map((v) => formatShortExtra(unit, v, MAX_EXTRA_DIGITS));
}

function allDistinct(labels: string[]): boolean {
  return new Set(labels).size === labels.length;
}

/**
 * formatMetricShort with `extra` more fractional digits than the base, every
 * tick at the same precision (no significant-digit fallback).
 */
function formatShortExtra(unit: string, value: number, extra: number): string {
  switch (unit) {
    case "cpu":
      return value.toFixed(2 + extra);
    case "MB":
      return formatMegabytes(value, 1 + extra);
    case "bytes":
      return formatBytes(value, 1 + extra);
    case "seconds":
      return `${(value * 1000).toFixed(extra)}ms`;
    case "percentage":
      return `${value.toFixed(extra)}%`;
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
