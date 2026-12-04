import { useCallback, useMemo } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import type { ComputePlanTier } from "@/common/components/compute-plan-list";
import { planPriceLabel } from "@/common/lib/plan-list";
import {
  formatInstanceCPU,
  formatInstanceMemory,
} from "@/features/services/lib/instance-type";

/**
 * The words a plan row prints after its name: CPU, RAM, the connection limit
 * where the tier carries one, and the price, or "Unavailable" in its place for
 * a paused tier. ComputePlanList prints them and its loading slots
 * (`PlanTierSlots`) reserve them, so a slot wraps as its row will (w1/182).
 */
export function usePlanRowWords(runTimePricing = false) {
  const { t, i18n } = useTranslations();
  const number = useMemo(
    () => new Intl.NumberFormat(i18n.language),
    [i18n.language],
  );
  return useCallback(
    (it: ComputePlanTier) => ({
      cpu: formatInstanceCPU(it.cpu),
      ram: `${formatInstanceMemory(it.memory)} RAM`,
      connections: it.connectionLimit
        ? t("common.planConnections", {
            count: it.connectionLimit,
            formatted: number.format(it.connectionLimit),
          })
        : undefined,
      price:
        it.available === false
          ? t("common.planUnavailable")
          : planPriceLabel(it, runTimePricing, t),
    }),
    [number, runTimePricing, t],
  );
}
