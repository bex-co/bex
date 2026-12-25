import { Link } from "@tanstack/react-router";
import { ArrowUpCircle } from "lucide-react";
import { PaywallBanner } from "@/common/components/billing-paywall";
import { PaidBadge } from "@/common/components/paid-badge";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import { CHART_FRAME_STYLE } from "@/features/metrics/components/chart-layout";
import { usePaymentMethodRemoved } from "@/features/usage/hooks/use-payment-method-removed";

/**
 * Render's Disk Activity section for an in-memory Free Key Value (w5/m855):
 * dimmed title, empty-chart notice and paywall footer linking to `/plan`,
 * which a removed payment method dims and stops, as on Render (w1/295). It
 * reads no metric, so the page's loading frame draws it as it is (w27/012).
 */
export function InMemoryKeyValueDiskSection({
  resource,
}: {
  resource: string;
}) {
  const { t } = useTranslations();
  const paymentMethodRemoved = usePaymentMethodRemoved();
  return (
    <div data-free-metrics="keyvalue-disk" className="space-y-3">
      <div className="text-sm font-medium text-foreground opacity-50">
        {t("metrics.diskActivityTitle")}
      </div>
      <div
        className="flex w-full flex-col items-center justify-center gap-2 rounded-md border border-dashed px-4 text-center text-sm text-muted-foreground"
        style={CHART_FRAME_STYLE}
      >
        <ArrowUpCircle className="size-5 shrink-0" aria-hidden="true" />
        <span>{t("metrics.freeKeyValueNoDisk")}</span>
      </div>
      <PaywallBanner
        disabled={paymentMethodRemoved}
        badge={<PaidBadge>{t("metrics.freeUpgradeBadge")}</PaidBadge>}
        message={t("metrics.freeKeyValueDiskUpgradeNotice")}
        action={
          <Button asChild size="sm" className="max-lg:h-11 pointer-coarse:h-11">
            <Link
              to="/keyvalue/$keyValueId/plan"
              params={{ keyValueId: resource }}
            >
              {t("metrics.freeUpgradeAction")}
            </Link>
          </Button>
        }
      />
    </div>
  );
}
