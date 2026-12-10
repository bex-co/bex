import {
  RangeSelect,
  type RangeSelectProps,
} from "@/features/metrics/components/range-select";
import { useTranslations } from "@/common/hooks/use-translations";
import { rangeToSearch } from "@/features/metrics/lib/range";
import {
  DEFAULT_LOG_RANGE,
  LIVE_TAIL,
  LOG_RANGE_PRESETS,
  isLiveTail,
  type LogRange,
} from "../lib/log-range";
import { searchHref } from "../lib/log-search";

/**
 * A log explorer's time range picker (w3/m537): Render's list, Live tail
 * first, then Render's log ranges, Last hour to Last 30 days (w3/100), and
 * Custom. Picking Live tail starts the tail and any other range stops it, so
 * the explorer has one control for when, as on Render. Where bex's tail
 * cannot run, Live tail is disabled, described by the explorer's note saying
 * why, and an explorer on it shows Last hour.
 *
 * A resource with a Metrics page (a service, a Postgres, a Key Value) passes
 * its `metricsPath`, and the Custom picker then offers Render's "Open in
 * metrics" (w4/m884): that page on the window the picker holds, in a new tab.
 * A project view has none, as Render's (`servicePath: null`).
 */
export function LogRangeSelect({
  range,
  onRangeChange,
  liveTailDisabled,
  liveTailReasonId,
  metricsPath,
  ...props
}: Omit<
  RangeSelectProps,
  "range" | "onRangeChange" | "liveTail" | "presets" | "customLink"
> & {
  range: LogRange;
  onRangeChange: (range: LogRange) => void;
  liveTailDisabled?: boolean;
  liveTailReasonId?: string;
  metricsPath?: string;
}) {
  const { t } = useTranslations();
  const live = isLiveTail(range) && !liveTailDisabled;
  return (
    <RangeSelect
      {...props}
      range={isLiveTail(range) ? DEFAULT_LOG_RANGE : range}
      onRangeChange={onRangeChange}
      presets={LOG_RANGE_PRESETS}
      customLink={
        metricsPath
          ? {
              label: t("logs.openInMetrics"),
              href: (window) =>
                searchHref(metricsPath, { ...rangeToSearch(window) }),
            }
          : undefined
      }
      liveTail={{
        label: t("logs.rangeLiveTail"),
        selected: live,
        disabled: liveTailDisabled,
        describedBy: liveTailReasonId,
        onSelect: () => onRangeChange(LIVE_TAIL),
      }}
    />
  );
}
