import { useRouter } from "@tanstack/react-router";
import { ReservedSelect } from "@/common/components/reserved-skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import {
  DEFAULT_LOG_RANGE,
  isLiveTail,
  logRangeFromSearch,
} from "@/features/logs/lib/log-range";
import { parseLogSearch } from "@/features/logs/lib/log-search";
import {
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
 * page will open on it, else the page's default. A custom window's text needs
 * the viewer's clock, so its frame holds the default's room.
 */
export function RangeSelectFrame({
  logs = false,
  className,
}: {
  /** A log explorer's picker, which opens on Last hour and has Live tail. */
  logs?: boolean;
  /** The ready trigger's own width, height and flex classes. */
  className?: string;
}) {
  const { t } = useTranslations();
  // None in a frame rendered on its own, as its tests do.
  const router = useRouter({ warn: false });
  const search: Record<string, unknown> = router?.state.location.search ?? {};
  const fallback = logs ? DEFAULT_LOG_RANGE : DEFAULT_RANGE_PRESET;
  const range = logs
    ? logRangeFromSearch(parseLogSearch(search), fallback)
    : rangeFromSearch(parseMetricsRangeSearch(search), fallback);
  const label = isLiveTail(range)
    ? "logs.rangeLiveTail"
    : RANGE_LABEL_KEYS[(isCustomRange(range) ? fallback : range).id];
  return (
    <ReservedSelect
      value={t(label)}
      className={cn(RANGE_SELECT_WIDTH_CLASS, className)}
    />
  );
}
