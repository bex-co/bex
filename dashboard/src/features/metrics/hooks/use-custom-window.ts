import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatTimeWindow } from "@/common/lib/format";
import {
  isCustomRange,
  type RangeSelection,
} from "@/features/metrics/lib/range";

/**
 * A custom range's window in words, null for any other range. It reads the
 * viewer's clock, which the server's pass does not have, so it is null until
 * hydration too (w6/m107's rule).
 */
export function useCustomWindow(range: RangeSelection | null): string | null {
  const { i18n } = useTranslations();
  const hydrated = useIsHydrated();
  return hydrated && range && isCustomRange(range)
    ? formatTimeWindow(range.startTime, range.endTime, i18n.language)
    : null;
}
