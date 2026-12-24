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

import { csvTextField, quoteCsvField } from "@/common/lib/csv";
import type { BillingInvoice, ChargeLine } from "../hooks/use-usage";
import { isUnnamedWorkspaceResource } from "./charge-labels";
import { currentPeriod, type ChargeCategory } from "./charges";

/**
 * Pure helpers behind Render's three billing detail URLs (w3/149):
 * - `/i/<id>/view` (finalized invoice detail)
 * - `/usage/<id>/view` (a month's usage detail for an invoice)
 * - `/pending-invoice/<month>/<year>/view` (upcoming/unbilled invoice detail)
 *
 * Render's bundle (`urls-*.js`, `invoice-table-utils-*.js`, `Usage-*.js`,
 * `PendingInvoice-*.js`, `ChargesTableSummary-*.js`) builds these paths with
 * English month names (`January`..`December`) and serves all three through the
 * same breakdown view and CSV exporter.
 */

const ENGLISH_MONTHS = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
] as const;

const MONTH_NAME_TO_NUMBER: Readonly<Record<string, number>> =
  Object.fromEntries(
    ENGLISH_MONTHS.map((name, index) => [name.toLowerCase(), index + 1]),
  );

const MIN_YEAR = 2000;
const MAX_YEAR = 2100;
const PERIOD_PATTERN = /^\d{4}-(0[1-9]|1[0-2])$/;

export interface ParsedPendingPeriod {
  /** Canonical `"YYYY-MM"` period key accepted by bex-api's `usage(period)`. */
  period: string;
  /** Canonical English month name (`January`..`December`). */
  monthName: string;
  yearNumber: number;
}

/**
 * Parse Render's `/pending-invoice/<month>/<year>/view` path params.
 * Accepts English month names case-insensitively (`January`..`December`) and
 * 4-digit years within `[2000, 2100]`. Returns `null` for malformed inputs so
 * the route shows Render's `Error404` (`PageNotFound`) without querying.
 */
export function parsePendingInvoicePeriod(
  month: string | undefined,
  year: string | undefined,
): ParsedPendingPeriod | null {
  if (!month || !year || !/^\d{4}$/.test(year)) return null;
  const monthNum = MONTH_NAME_TO_NUMBER[month.trim().toLowerCase()];
  const yearNum = Number.parseInt(year, 10);
  if (
    monthNum === undefined ||
    !Number.isInteger(yearNum) ||
    yearNum < MIN_YEAR ||
    yearNum > MAX_YEAR
  ) {
    return null;
  }
  return {
    period: `${yearNum}-${String(monthNum).padStart(2, "0")}`,
    monthName: ENGLISH_MONTHS[monthNum - 1]!,
    yearNumber: yearNum,
  };
}

/** True when `period` ("YYYY-MM") is strictly after the current calendar month. */
export function isFuturePeriod(
  period: string,
  now: Date = new Date(),
): boolean {
  return period > currentPeriod(now);
}

/** Extract a valid `"YYYY-MM"` period from an invoice's `periodStart` RFC3339 instant. */
export function invoicePeriod(
  invoice: Pick<BillingInvoice, "periodStart">,
): string | null {
  if (!invoice.periodStart || invoice.periodStart.length < 7) return null;
  const candidate = invoice.periodStart.slice(0, 7);
  return PERIOD_PATTERN.test(candidate) ? candidate : null;
}

/** The label key of each Stripe status a finalized invoice can carry. */
export const INVOICE_STATUS_KEYS = {
  OPEN: "usage.invoiceStatusOpen",
  PAID: "usage.invoiceStatusPaid",
  VOID: "usage.invoiceStatusVoid",
  UNCOLLECTIBLE: "usage.invoiceStatusUncollectible",
} as const;

/** True when an invoice still owes and can be paid on Stripe's hosted page. */
export function isInvoiceUnpaid(
  invoice: Pick<BillingInvoice, "status">,
): boolean {
  return invoice.status === "OPEN" || invoice.status === "UNCOLLECTIBLE";
}

/** Canonical Render URL for an upcoming/pending invoice of `"YYYY-MM"`. */
export function pendingInvoiceViewHref(period: string): string | null {
  if (!PERIOD_PATTERN.test(period)) return null;
  const year = period.slice(0, 4);
  const monthIndex = Number.parseInt(period.slice(5, 7), 10) - 1;
  const monthName = ENGLISH_MONTHS[monthIndex];
  if (!monthName) return null;
  return `/pending-invoice/${monthName}/${year}/view`;
}

/** Filename Render's invoice/usage CSV download uses. */
export function invoiceCsvFileName(period: string): string {
  const safe = period.replace(/[^A-Za-z0-9_-]/g, "");
  return `download-${safe || "invoice"}.csv`;
}

export interface InvoiceCsvLabels {
  category: (categoryKey: string) => string;
  charge: (charge: ChargeLine) => string;
  rate: (charge: ChargeLine) => string;
  cost: (costUsd: string) => string;
}

/**
 * Build Render's invoice/usage CSV export:
 * `invoice_date,charge_type,name,charge,rate,usage,cost`
 *
 * Fields are quoted as Render's `ChargesTableSummary` quotes them. The name
 * column alone is a csvTextField, a difference from Render the user signed off
 * (docs/ADR018/billing-invoicing.md); the amounts stay as they are.
 */
export function buildInvoiceCsv(
  period: string,
  categories: readonly ChargeCategory[],
  labels: InvoiceCsvLabels,
): string {
  const rows: string[][] = [
    ["invoice_date", "charge_type", "name", "charge", "rate", "usage", "cost"],
  ];
  for (const category of categories) {
    const chargeType = labels.category(category.key);
    for (const resource of category.resources) {
      const resourceName = isUnnamedWorkspaceResource(resource)
        ? chargeType
        : resource.serviceName || resource.serviceId;
      for (const line of resource.charges) {
        const chargeLabel = line.tier
          ? `${labels.charge(line)} (${line.tier})`
          : labels.charge(line);
        const usageLabel = line.unit
          ? `${line.quantity} ${line.unit}`
          : line.quantity;
        rows.push([
          quoteCsvField(period),
          quoteCsvField(chargeType),
          csvTextField(resourceName),
          quoteCsvField(chargeLabel),
          quoteCsvField(labels.rate(line)),
          quoteCsvField(usageLabel),
          quoteCsvField(labels.cost(line.costUsd)),
        ]);
      }
    }
  }
  return rows.map((row) => row.join(",")).join("\n");
}
