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

import { useCallback, useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { ChevronDown, Download, ExternalLink } from "lucide-react";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { EmptyState } from "@/common/components/empty-state";
import {
  PageFrame,
  PageHeader,
  PageScroll,
} from "@/common/components/page-frame";
import { PageNotFound } from "@/common/components/resource-not-found";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { safeHttpHref } from "@/common/lib/external-url";
import { formatDateISO } from "@/common/lib/format";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  CATEGORY_LABEL_KEYS,
  CHARGE_LABEL_KEYS,
  UNBILLED_CHARGE_LABEL_KEYS,
} from "@/features/usage/lib/charge-labels";
import {
  chargeRate,
  groupByCategory,
  money,
  usd,
  type ChargeCategory,
} from "@/features/usage/lib/charges";
import {
  buildInvoiceCsv,
  INVOICE_STATUS_KEYS,
  invoiceCsvFileName,
  invoicePeriod,
  isFuturePeriod,
  isInvoiceUnpaid,
  parsePendingInvoicePeriod,
} from "@/features/usage/lib/invoice-view";
import { periodLabel } from "@/features/usage/lib/period";
import {
  useUsage,
  type BillingInvoice,
  type ChargeLine,
} from "../hooks/use-usage";
import {
  CategoryRow,
  ChargesCard,
  CoverageCaveat,
} from "./charges-card";
import { InvoiceViewPageSkeleton } from "./invoice-view-skeleton";

export type InvoiceViewMode = "invoice" | "usage" | "pending";

export interface InvoiceViewPageProps {
  mode: InvoiceViewMode;
  invoiceId?: string;
  month?: string;
  year?: string;
  /** Injected for deterministic date tests; defaults to now. */
  now?: Date;
}

/** Trigger a client-side CSV file download without leaving the page. */
function triggerCsvDownload(csv: string, fileName: string) {
  const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = fileName;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  URL.revokeObjectURL(url);
}

/**
 * Render's invoice/usage/pending-invoice detail page (w3/149).
 *
 * Serves all three Render billing detail routes through one view, matching
 * Render's `Usage-D1-dmMwX.js` / `UsageWrapper` / `PendingInvoice`:
 * - `/i/<id>/view/*` — finalized invoice ("Invoice for <Month Year>")
 * - `/usage/<id>/view/*` — finalized month usage ("Usage for <Month Year>")
 * - `/pending-invoice/<month>/<year>/view/*` — upcoming/unbilled invoice
 */
export function InvoiceViewPage({
  mode,
  invoiceId,
  month,
  year,
  now = new Date(),
}: InvoiceViewPageProps) {
  const { t } = useTranslations();
  const billingDenied = useCapabilities().denied("can_view_billing");

  if (billingDenied) {
    return (
      <DashboardLayout>
        <PageFrame
          header={
            <PageHeader
              title={t(
                mode === "usage"
                  ? "usage.usagePageTitle"
                  : "usage.invoicePageTitle",
              )}
              description={t("usage.pageSubtitle")}
            />
          }
        >
          <EmptyState
            iconName="LockKeyhole"
            title={t("usage.billingDetailsDeniedTitle")}
            description={t("capabilities.reasonCanViewBilling")}
          />
        </PageFrame>
      </DashboardLayout>
    );
  }

  if (mode === "pending") {
    return <PendingInvoiceView month={month} year={year} now={now} />;
  }

  return (
    <FinalizedInvoiceView
      mode={mode}
      invoiceId={invoiceId ?? ""}
      now={now}
    />
  );
}

function DownloadMenu({
  period,
  categories,
  pdfHref,
}: {
  period: string;
  categories: readonly ChargeCategory[];
  pdfHref?: string;
}) {
  const { t, i18n } = useTranslations();
  const hasCsv = categories.length > 0;
  const handleCsvDownload = useCallback(() => {
    const csv = buildInvoiceCsv(period, categories, {
      category: (key) => {
        const labelKey = CATEGORY_LABEL_KEYS[key];
        return labelKey ? t(labelKey) : key;
      },
      charge: (line: ChargeLine) => {
        const labelKey =
          (line.unbilled ? UNBILLED_CHARGE_LABEL_KEYS[line.kind] : undefined) ??
          CHARGE_LABEL_KEYS[line.kind];
        return labelKey ? t(labelKey) : line.kind;
      },
      rate: (line) => chargeRate(line, t),
      cost: (costUsd) => money(usd(costUsd), i18n.language),
    });
    triggerCsvDownload(csv, invoiceCsvFileName(period));
  }, [categories, i18n.language, period, t]);

  if (!hasCsv && !pdfHref) return null;

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm">
          <Download aria-hidden="true" />
          <span>{t("usage.invoiceDownloadButton")}</span>
          <ChevronDown aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {hasCsv ? (
          <DropdownMenuItem onSelect={handleCsvDownload}>
            {t("usage.invoiceDownloadCsv")}
          </DropdownMenuItem>
        ) : null}
        {pdfHref ? (
          <DropdownMenuItem asChild>
            <a href={pdfHref} target="_blank" rel="noopener noreferrer">
              <span className="flex-1">{t("usage.invoiceDownloadPdfMenu")}</span>
              <ExternalLink aria-hidden="true" />
            </a>
          </DropdownMenuItem>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function InvoiceNotFound({ entityId }: { entityId: string }) {
  const { t } = useTranslations();
  return (
    <DashboardLayout>
      <PageScroll>
        <PageNotFound
          id={entityId}
          action={{
            label: t("usage.invoiceHistoryAction"),
            to: "/billing",
            hash: "invoice-history",
          }}
        />
      </PageScroll>
    </DashboardLayout>
  );
}

function FinalizedInvoiceView({
  mode,
  invoiceId,
}: {
  mode: "invoice" | "usage";
  invoiceId: string;
  now: Date;
}) {
  const { t, i18n } = useTranslations();
  const [expandAll, setExpandAll] = useState(false);

  const { summary, loading, error } = useUsage();
  const invoice: BillingInvoice | undefined = useMemo(
    () => summary?.billing?.invoices.find((item) => item.id === invoiceId),
    [invoiceId, summary?.billing?.invoices],
  );

  const period = invoice ? invoicePeriod(invoice) : null;
  const sameAsCurrent = period != null && period === summary?.period;
  const periodQuery = useUsage(period ?? undefined, {
    skip: !invoice || !period || sameAsCurrent,
  });

  const breakdownSummary = sameAsCurrent ? summary : periodQuery.summary;
  const breakdownLoading = !sameAsCurrent && periodQuery.loading;
  const categories = useMemo(
    () => groupByCategory(breakdownSummary?.estimatedCost?.resources ?? []),
    [breakdownSummary?.estimatedCost],
  );

  if (loading && !summary) {
    return (
      <DashboardLayout>
        <InvoiceViewPageSkeleton />
      </DashboardLayout>
    );
  }

  if ((error && !summary) || !invoice) {
    return <InvoiceNotFound entityId={invoiceId} />;
  }

  const periodTitle = period ? periodLabel(period, i18n.language) : invoice.id;
  const heading = t(
    mode === "invoice"
      ? "usage.invoiceForPeriodTitle"
      : "usage.usageForPeriodTitle",
    { period: periodTitle },
  );
  const statusKey =
    INVOICE_STATUS_KEYS[invoice.status as keyof typeof INVOICE_STATUS_KEYS];
  const pdfHref = safeHttpHref(invoice.invoicePdfUrl);
  const payHref = isInvoiceUnpaid(invoice)
    ? safeHttpHref(invoice.hostedInvoiceUrl)
    : undefined;
  const gross = usd(invoice.amountUsd);
  const credits = usd(invoice.creditsAppliedUsd);
  const due = usd(invoice.amountDueUsd);
  const treeTotal = categories.reduce((sum, cat) => sum + cat.totalUsd, 0);
  const hasMoney = gross > 0 || due > 0 || credits > 0;
  const hasContent = breakdownLoading || categories.length > 0 || hasMoney;
  const windowStart = formatDateISO(invoice.periodStart);
  const windowEnd = formatDateISO(invoice.periodEnd);
  const coverage = breakdownSummary?.coverage ?? null;

  return (
    <DashboardLayout>
      <PageFrame
        header={
          <PageHeader
            title={heading}
            description={
              <span className="inline-flex flex-wrap items-center gap-2">
                <Badge
                  variant={invoice.status === "PAID" ? "secondary" : "outline"}
                >
                  {statusKey ? t(statusKey) : invoice.status}
                </Badge>
                {invoice.kind === "agent_model_charge" ? (
                  <Badge variant="outline" className="font-normal">
                    {t("usage.invoiceKindAgentModelCharge")}
                  </Badge>
                ) : null}
                {windowStart && windowEnd ? (
                  <span>
                    {t("usage.invoiceSummaryDescription", {
                      start: windowStart,
                      end: windowEnd,
                    })}
                  </span>
                ) : null}
              </span>
            }
            actions={
              <DownloadMenu
                period={period ?? invoice.id}
                categories={categories}
                pdfHref={pdfHref}
              />
            }
          />
        }
      >
        {payHref ? (
          <Alert variant="destructive" data-testid="unpaid-invoice-banner">
            <AlertTitle>{t("usage.unpaidInvoiceBannerTitle")}</AlertTitle>
            <AlertDescription className="flex flex-wrap items-center justify-between gap-3">
              <span>
                {t("usage.unpaidInvoiceBannerBody", { period: periodTitle })}
              </span>
              <Button asChild size="sm" variant="outline">
                <a href={payHref} target="_blank" rel="noopener noreferrer">
                  <span>{t("usage.unpaidInvoicePayAction")}</span>
                  <ExternalLink aria-hidden="true" />
                </a>
              </Button>
            </AlertDescription>
          </Alert>
        ) : null}

        {!hasContent ? (
          <p className="text-muted-foreground text-sm">
            {t(
              mode === "invoice"
                ? "usage.noInvoiceForPeriod"
                : "usage.noUsageForPeriod",
              { period: periodTitle },
            )}
          </p>
        ) : (
          <Card>
            <CardHeader>
              <CardTitle>{t("usage.chargesTitle")}</CardTitle>
              <CardDescription>
                {windowStart && windowEnd
                  ? t("usage.invoiceSummaryDescription", {
                      start: windowStart,
                      end: windowEnd,
                    })
                  : t("usage.invoiceSummaryDescriptionNoRange")}
              </CardDescription>
              {coverage &&
              coverage.state !== "complete" &&
              (coverage.through !== "" ||
                coverage.degradedSources.length > 0) ? (
                <CoverageCaveat coverage={coverage} />
              ) : null}
            </CardHeader>
            <CardContent className="space-y-4">
              {breakdownLoading && categories.length === 0 ? (
                <div className="space-y-2">
                  {Array.from({ length: 3 }, (_, index) => (
                    <Skeleton
                      key={index}
                      className="h-11 w-full rounded-md"
                    />
                  ))}
                </div>
              ) : categories.length > 0 ? (
                <>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setExpandAll((open) => !open)}
                  >
                    {expandAll ? t("usage.collapseAll") : t("usage.expandAll")}
                  </Button>
                  <div className="space-y-2">
                    {categories.map((category) => (
                      <CategoryRow
                        key={category.key}
                        category={category}
                        expandAll={expandAll}
                      />
                    ))}
                  </div>
                </>
              ) : null}

              <dl className="space-y-1 border-t pt-4">
                {credits > 0 ? (
                  <>
                    <div className="flex items-baseline justify-between gap-4 text-sm">
                      <dt className="font-medium">
                        {t("usage.invoiceSubtotal")}
                      </dt>
                      <dd className="font-mono tabular-nums">
                        {money(gross, i18n.language)} USD
                      </dd>
                    </div>
                    <div className="flex items-baseline justify-between gap-4 text-sm">
                      <dt>
                        <Link
                          to="/billing"
                          hash="credit-balance"
                          className="text-emerald-700 hover:underline dark:text-emerald-400"
                        >
                          {t("usage.invoiceCreditsApplied")}
                        </Link>
                      </dt>
                      <dd className="font-mono text-emerald-700 tabular-nums dark:text-emerald-400">
                        −{money(credits, i18n.language)} USD
                      </dd>
                    </div>
                  </>
                ) : null}
                <div className="flex items-baseline justify-between gap-4">
                  <dt className="font-medium">{t("usage.invoiceTotal")}</dt>
                  <dd className="font-mono text-lg font-semibold tabular-nums">
                    {money(due, i18n.language)} USD
                  </dd>
                </div>
                {categories.length > 0 &&
                Math.abs(treeTotal - gross) >= 0.01 ? (
                  <div className="text-muted-foreground flex items-baseline justify-between gap-4 text-sm">
                    <dt>
                      {t("usage.invoiceBreakdownMonthTotal", {
                        period: periodTitle,
                      })}
                    </dt>
                    <dd className="font-mono tabular-nums">
                      {money(treeTotal, i18n.language)} USD
                    </dd>
                  </div>
                ) : null}
              </dl>
            </CardContent>
          </Card>
        )}
      </PageFrame>
    </DashboardLayout>
  );
}

function PendingInvoiceView({
  month,
  year,
  now,
}: {
  month?: string;
  year?: string;
  now: Date;
}) {
  const { t, i18n } = useTranslations();
  const parsed = useMemo(
    () => parsePendingInvoicePeriod(month, year),
    [month, year],
  );
  const invalid = !parsed || isFuturePeriod(parsed.period, now);
  const { summary, loading, error } = useUsage(
    invalid ? undefined : parsed.period,
    { skip: invalid },
  );

  const categories = useMemo(
    () => groupByCategory(summary?.estimatedCost?.resources ?? []),
    [summary?.estimatedCost],
  );

  if (invalid) {
    return <InvoiceNotFound entityId={t("usage.pendingInvoiceEntity")} />;
  }

  if (loading && !summary) {
    return (
      <DashboardLayout>
        <InvoiceViewPageSkeleton />
      </DashboardLayout>
    );
  }

  if (error && !summary) {
    return <InvoiceNotFound entityId={t("usage.pendingInvoiceEntity")} />;
  }

  const periodTitle = periodLabel(parsed.period, i18n.language);
  const billing = summary?.billing ?? null;
  const ratedAmount = billing?.currentCost?.amountUsd ?? null;
  const hasRated = ratedAmount != null && usd(ratedAmount) > 0;
  const hasContent = loading || categories.length > 0 || hasRated;

  return (
    <DashboardLayout>
      <PageFrame
        header={
          <PageHeader
            title={t("usage.invoiceForPeriodTitle", { period: periodTitle })}
            actions={
              <DownloadMenu period={parsed.period} categories={categories} />
            }
          />
        }
      >
        {!hasContent ? (
          <p className="text-muted-foreground text-sm">
            {t("usage.noInvoiceForPeriod", { period: periodTitle })}
          </p>
        ) : (
          <ChargesCard
            estimatedCost={summary?.estimatedCost ?? null}
            coverage={summary?.coverage ?? null}
            invoicedUsd={billing?.currentCost?.amountUsd ?? null}
            amountDueUsd={billing?.currentCost?.amountDueUsd ?? null}
            ratedPeriodStart={billing?.currentCost?.periodStart ?? null}
            ratedPeriodEnd={billing?.currentCost?.periodEnd ?? null}
            loading={loading}
            period={parsed.period}
            now={now}
          />
        )}
      </PageFrame>
    </DashboardLayout>
  );
}
