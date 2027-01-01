// Copyright 2026 Tian Pan
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import { formatMinorUnits } from "@/common/lib/format";
import { CRON_MINIMUM_USD } from "@/common/lib/cron-minimum";
import type { ChargeLine, ResourceEstimate } from "../hooks/use-usage";

/** Agent-model lines carry the model id as their tier, and are priced at the
 * provider's cost plus a markup rather than a per-unit rate (ADR091). */
export const isAgentModelChargeLine = (kind: string) =>
  kind.startsWith("agent_model_");

/** The rate column. A zero rate is "Included" only for plan-priced meters: an
 * agent-model token line is a usage breakdown that ADR091's cost line bills,
 * never a plan allowance, so it shows no rate instead of claiming one. */
export function chargeRate(
  charge: ChargeLine,
  t: (key: string, params?: Record<string, string>) => string,
): string {
  if (charge.kind === "agent_model_cost_microusd") {
    return t("usage.chargeAgentModelRate");
  }
  if (charge.kind === "cron_minimum_microusd") {
    return t("usage.chargeCronMinimumRate", { minimum: CRON_MINIMUM_USD });
  }
  if (charge.kind === "plan_fee_microusd") {
    return t("usage.chargePlanFeeRate");
  }
  if (
    charge.kind === "plan_fee_waived_microusd" ||
    isAgentModelChargeLine(charge.kind)
  ) {
    return "—";
  }
  return charge.rateUsd === "0"
    ? t("usage.chargeFree")
    : `$${charge.rateUsd}/${charge.unit}`;
}

/** The arithmetic behind the billing page's charge tree, kept out of the view. */

/** Fixed category order, so the tree does not reshuffle as usage appears. */
export const CATEGORY_ORDER = [
  "workspace_plan",
  "service",
  "postgres",
  "key_value",
  "object_storage",
  "custom_domains",
  "sandbox",
  "agent_session",
] as const;

export interface ChargeCategory {
  key: string;
  resources: ResourceEstimate[];
  totalUsd: number;
}

/** Display-side USD math on the backend's normalized "12.34" strings. */
export function usd(amount: string): number {
  const n = Number.parseFloat(amount);
  return Number.isFinite(n) ? n : 0;
}

/** A USD amount in dollars, formatted for the active locale ("$1.23"). */
export function money(value: number, locale: string): string {
  return formatMinorUnits(Math.round(value * 100), "usd", locale);
}

/**
 * A session-sized USD amount from the backend's cents string ("0.42"):
 * `lessThan` wraps "$0.01" (localized "<$0.01") when billed requests round to
 * zero cents, so a session that did spend never reads as free.
 */
export function sessionUsd(
  amount: string,
  requests: number,
  locale: string,
  lessThan: (amount: string) => string,
): string {
  const value = usd(amount);
  if (requests > 0 && value === 0) return lessThan(money(0.01, locale));
  return money(value, locale);
}

/**
 * "YYYY-MM" for a given instant — the period the charge tree treats as live.
 * bex-api bills by the UTC month, so this is the UTC month whatever the
 * viewer's zone.
 */
export function currentPeriod(now: Date): string {
  return `${now.getUTCFullYear()}-${String(now.getUTCMonth() + 1).padStart(2, "0")}`;
}

/** Group resources into categories, keeping CATEGORY_ORDER then anything new. */
export function groupByCategory(
  resources: ResourceEstimate[],
): ChargeCategory[] {
  const byKind = new Map<string, ResourceEstimate[]>();
  for (const r of resources) {
    const key = r.resourceKind || "service";
    const bucket = byKind.get(key);
    if (bucket) bucket.push(r);
    else byKind.set(key, [r]);
  }
  const keys = [
    ...CATEGORY_ORDER.filter((k) => byKind.has(k)),
    // A resource kind the frontend has not been taught yet still bills, so it
    // must appear rather than silently vanish from the total.
    ...[...byKind.keys()].filter(
      (k) => !CATEGORY_ORDER.includes(k as (typeof CATEGORY_ORDER)[number]),
    ),
  ];
  return keys.map((key) => {
    const group = byKind.get(key)!;
    return {
      key,
      resources: [...group].sort((a, b) => usd(b.costUsd) - usd(a.costUsd)),
      totalUsd: group.reduce((sum, r) => sum + usd(r.costUsd), 0),
    };
  });
}

/**
 * Linear projection of where spend lands at the close of a billing window:
 * spend so far, scaled by how much of the window remains. The window is an
 * explicit parameter because the numerator does not always accrue from the
 * 1st — Stripe rates the subscription period (e.g. the 16th → the 16th), and
 * dividing that total by the calendar month's elapsed fraction understated
 * the projection ~2.4× (w6/050). Callers pass the window the spend actually
 * covers.
 */
export function projectPeriodEnd(
  spentUsd: number,
  now: Date,
  start: Date,
  end: Date,
): number | null {
  const startMs = start.getTime();
  const endMs = end.getTime();
  if (Number.isNaN(startMs) || Number.isNaN(endMs) || endMs <= startMs) {
    return null;
  }
  const elapsed = now.getTime() - startMs;
  // Guard the first moments of a window, where the ratio explodes, and a
  // window that has already closed, where extrapolation is meaningless.
  if (elapsed <= 0 || now.getTime() >= endMs || spentUsd <= 0) return null;
  return (spentUsd * (endMs - startMs)) / elapsed;
}

/**
 * The calendar-month window — right for the fallback total summed from the
 * charge tree, whose meters accrue from the 1st of bex-api's UTC month. Only
 * meaningful while the month is still running, so callers pass null for a
 * historical period.
 */
export function projectMonthEnd(spentUsd: number, now: Date): number | null {
  const year = now.getUTCFullYear();
  const month = now.getUTCMonth();
  return projectPeriodEnd(
    spentUsd,
    now,
    new Date(Date.UTC(year, month, 1)),
    new Date(Date.UTC(year, month + 1, 1)),
  );
}

/**
 * Parse the RFC3339 bounds Stripe reports for a rated total into a projection
 * window. null when either bound is missing or unparseable — a rated total
 * with an unknowable window must not be projected at all, rather than
 * projected over the wrong (calendar-month) one.
 */
export function billingWindow(
  startIso: string | null | undefined,
  endIso: string | null | undefined,
): { start: Date; end: Date } | null {
  if (!startIso || !endIso) return null;
  const start = new Date(startIso);
  const end = new Date(endIso);
  if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime())) return null;
  return { start, end };
}
