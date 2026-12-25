import { Link } from "@tanstack/react-router";
import { PaywallBanner } from "@/common/components/billing-paywall";
import { PaidBadge } from "@/common/components/paid-badge";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card.tsx";
import { Tabs, TabsList, TabsTrigger } from "@/common/components/ui/tabs.tsx";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { CHART_FRAME_STYLE } from "@/features/metrics/components/chart-layout";
import { formatMetricValue } from "@/features/metrics/lib/format";
import {
  FREE_PLAN_CPU_CORES,
  FREE_PLAN_MEMORY_BYTES,
} from "@/features/metrics/lib/free-plan";
import { usePaymentMethodRemoved } from "@/features/usage/hooks/use-payment-method-removed";

/** bex's metrics page, where Render links render.com/docs/service-metrics. */
export const METRICS_DOCS_URL = "https://bex.co/docs/platform/metrics";

/**
 * Render's Application Metrics card for a Free service (`ServiceMetrics`'s
 * free-tier upgrade banner, w4/m728): the title, a banner with the Paid badge,
 * "Upgrade to any paid compute plan to view application metrics like memory
 * and CPU usage." and Upgrade to the service's Compute page, then the card's
 * Percentage/Total control and Memory and CPU charts greyed out and inert.
 * The charts draw fixed mock lines and name the Free plan's limits, so the
 * card reads no metric, and the page's loading frames draw it as it is. A
 * removed payment method dims the banner and stops Upgrade, as on Render,
 * whose banner is the same strip as its paid-only Settings footers (w1/295).
 */
export function FreeApplicationMetricsCard({
  serviceId,
}: {
  serviceId: string;
}) {
  const { t } = useTranslations();
  const paymentMethodRemoved = usePaymentMethodRemoved();
  const sentence = withNodes(
    {
      link: (
        <a
          href={METRICS_DOCS_URL}
          target="_blank"
          rel="noreferrer"
          className="font-medium underline underline-offset-4 hover:text-primary"
        >
          {t("metrics.freeUpgradeNoticeLink")}
        </a>
      ),
    },
    (values) => t("metrics.freeUpgradeNotice", values),
  );
  return (
    <Card data-free-metrics="application">
      <CardHeader>
        <CardTitle>{t("metrics.applicationTitle")}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-6">
        <PaywallBanner
          disabled={paymentMethodRemoved}
          badge={<PaidBadge>{t("metrics.freeUpgradeBadge")}</PaidBadge>}
          message={sentence}
          action={
            <Button
              asChild
              size="sm"
              className="max-lg:h-11 pointer-coarse:h-11"
            >
              <Link to="/services/$serviceId/compute" params={{ serviceId }}>
                {t("metrics.freeUpgradeAction")}
              </Link>
            </Button>
          }
        />
        <div
          inert
          data-free-metrics="mock"
          className="pointer-events-none space-y-6 opacity-50 select-none"
        >
          <div className="flex justify-end">
            <Tabs value="percentage">
              <TabsList>
                <TabsTrigger value="percentage">
                  {t("metrics.filterPercentage")}
                </TabsTrigger>
                <TabsTrigger value="total">
                  {t("metrics.filterTotal")}
                </TabsTrigger>
              </TabsList>
            </Tabs>
          </div>
          <MockResourceChart
            title={t("metrics.memory")}
            limit={formatMetricValue("bytes", FREE_PLAN_MEMORY_BYTES, t)}
            color="var(--chart-1)"
            values={MEMORY_MOCK}
          />
          <MockResourceChart
            title={t("metrics.cpu")}
            limit={formatMetricValue("cpu", FREE_PLAN_CPU_CORES, t)}
            color="var(--chart-2)"
            values={CPU_MOCK}
          />
        </div>
      </CardContent>
    </Card>
  );
}

// Fixed percentages for the greyed charts: never the service's own usage.
const MEMORY_MOCK = [42, 44, 43, 47, 45, 48, 46, 49, 47, 50, 48, 51, 49];
const CPU_MOCK = [18, 26, 21, 34, 24, 30, 22, 38, 27, 31, 23, 35, 28];

/**
 * One greyed chart: the title with "Limit" and the plan's limit, as the real
 * card's section header shows them, over a static line in the chart's frame.
 */
function MockResourceChart({
  title,
  limit,
  color,
  values,
}: {
  title: string;
  limit: string;
  color: string;
  values: readonly number[];
}) {
  const { t } = useTranslations();
  const line = values
    .map(
      (value, index) =>
        `${index === 0 ? "M" : "L"}${(index / (values.length - 1)) * 100},${100 - value}`,
    )
    .join(" ");
  return (
    <div>
      <div className="mb-2 flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
        <div className="text-sm font-medium text-foreground">{title}</div>
        <span className="text-xs text-muted-foreground">
          <span className="underline underline-offset-2">
            {t("metrics.limitLink")}
          </span>{" "}
          {limit}
        </span>
      </div>
      <svg
        viewBox="0 0 100 100"
        preserveAspectRatio="none"
        className="w-full rounded-md border"
        style={CHART_FRAME_STYLE}
        aria-hidden="true"
      >
        {[25, 50, 75].map((y) => (
          <line
            key={y}
            x1="0"
            x2="100"
            y1={y}
            y2={y}
            stroke="var(--border)"
            vectorEffect="non-scaling-stroke"
          />
        ))}
        <path d={`${line} L100,100 L0,100 Z`} fill={color} fillOpacity={0.12} />
        <path
          d={line}
          fill="none"
          stroke={color}
          strokeWidth={2}
          vectorEffect="non-scaling-stroke"
        />
      </svg>
    </div>
  );
}
