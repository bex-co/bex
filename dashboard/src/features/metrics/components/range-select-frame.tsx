import { Pencil } from "lucide-react";
import {
  ReservedButton,
  ReservedSelect,
} from "@/common/components/reserved-skeleton";
import { usePendingSearch } from "@/common/hooks/use-pending-search";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import {
  DEFAULT_LOG_RANGE,
  isLiveTail,
  logRangeFromSearch,
} from "@/features/logs/lib/log-range";
import { parseLogSearch } from "@/features/logs/lib/log-search";
import { useCustomWindow } from "@/features/metrics/hooks/use-custom-window";
import {
  CUSTOM_RANGE_CLASS,
  DEFAULT_RANGE_PRESET,
  RANGE_LABEL_KEYS,
  RANGE_SELECT_WIDTH_CLASS,
  isCustomRange,
  parseMetricsRangeSearch,
  rangeFromSearch,
} from "@/features/metrics/lib/range";

/**
 * A `RangeSelect` while its page loads, as wide as the ready one, which grows
 * with its label (w3-routine/306): around the range the URL names, as the
 * page will open on it, else the page's default. A custom window has its Edit
 * button too, so a row that wraps on a phone wraps in the frame
 * (w3-routine/320).
 */
export function RangeSelectFrame({
  logs = false,
  className,
  customClassName,
}: {
  /** A log explorer's picker, which opens on Last hour and has Live tail. */
  logs?: boolean;
  /** The ready trigger's own width, height and flex classes. */
  className?: string;
  /** Those it adds on a custom window. */
  customClassName?: string;
}) {
  const { t } = useTranslations();
  const search = usePendingSearch();
  const fallback = logs ? DEFAULT_LOG_RANGE : DEFAULT_RANGE_PRESET;
  const range = logs
    ? logRangeFromSearch(parseLogSearch(search), fallback)
    : rangeFromSearch(parseMetricsRangeSearch(search), fallback);
  const customWindow = useCustomWindow(isLiveTail(range) ? null : range);
  if (!isLiveTail(range) && isCustomRange(range)) {
    return (
      <>
        <ReservedSelect
          value={customWindow ?? t("metrics.rangeCustom")}
          className={cn(
            RANGE_SELECT_WIDTH_CLASS,
            className,
            CUSTOM_RANGE_CLASS,
            customClassName,
          )}
        />
        <ReservedButton variant="outline" size="sm" data-touch-spacer="">
          <Pencil />
          {t("metrics.rangeCustomEdit")}
        </ReservedButton>
      </>
    );
  }
  return (
    <ReservedSelect
      value={t(
        isLiveTail(range) ? "logs.rangeLiveTail" : RANGE_LABEL_KEYS[range.id],
      )}
      className={cn(RANGE_SELECT_WIDTH_CLASS, className)}
    />
  );
}
