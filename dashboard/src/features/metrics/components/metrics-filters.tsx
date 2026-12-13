import { PanelRight } from "lucide-react";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select.tsx";
import { Button } from "@/common/components/ui/button.tsx";
import { RangeSelect } from "@/features/metrics/components/range-select";
import { useMetricsRetentionBound } from "@/features/metrics/hooks/use-metrics-retention";
import type { RangePreset, RangeSelection } from "@/features/metrics/lib/range";
import type { EventTimelineFilter } from "@/features/events/lib/timeline";
import { useTranslations } from "@/common/hooks/use-translations";

/** The event filter and the show-timeline toggle, which travel together. */
interface MetricsEventControls {
  filter: EventTimelineFilter;
  onFilterChange: (filter: EventTimelineFilter) => void;
  timelineShown: boolean;
  onTimelineShownChange: (shown: boolean) => void;
}

interface MetricsFiltersProps {
  /** The service whose charts the toolbar ranges over. */
  resource: string;
  range: RangeSelection;
  onRangeChange: (range: RangeSelection) => void;
  /** Omitted for a cron job, whose Render page has no event timeline. */
  events?: MetricsEventControls;
  /** The ranges offered, the full ladder unless the page is bandwidth-only
   *  (`BANDWIDTH_ONLY_RANGE_PRESETS`, w4/766). */
  presets?: RangePreset[];
  /** The service's Logs page, which the Custom picker offers as Render's
   *  Open in logs (w4/818); omitted where the service has none. */
  logsPath?: string;
}

/**
 * Render's minimal Metrics toolbar (captured live 2026-07-17, w5/m42):
 * `[event filter] [time range ▾] … [show-timeline toggle]`. Time is the only
 * page-level dimension — every chart reads the same range so the numbers
 * always agree; the per-card controls (Percentage/Total, Status Code,
 * Percentile) live on the cards they alter, exactly where Render puts them.
 * The range reaches back only as far as the workspace plan keeps metrics
 * (w7/m427): wider presets are disabled and the picker says which plans keep
 * more. Without `events` the toolbar is the range picker alone, as Render's
 * cron job Metrics page draws it (w3/103).
 */
export function MetricsFilters({
  resource,
  range,
  onRangeChange,
  events,
  presets,
  logsPath,
}: MetricsFiltersProps) {
  const { t } = useTranslations();
  const rangeBound = useMetricsRetentionBound(resource);
  const customLink = logsPath
    ? { label: t("metrics.openInLogs"), path: logsPath }
    : undefined;

  if (!events) {
    return (
      <div className="flex items-center">
        <RangeSelect
          range={range}
          onRangeChange={onRangeChange}
          bound={rangeBound}
          presets={presets}
          customLink={customLink}
        />
      </div>
    );
  }

  const timelineToggleLabel = t(
    events.timelineShown
      ? "metrics.eventTimelineHide"
      : "metrics.eventTimelineShow",
  );

  return (
    // One row on a phone too: the two selects share the width beside the
    // timeline toggle, which wrapped alone onto a second row.
    <div className="flex flex-wrap items-center gap-3 max-sm:flex-nowrap max-sm:gap-2">
      <Select
        value={events.filter}
        onValueChange={(value) =>
          events.onFilterChange(value as EventTimelineFilter)
        }
      >
        <SelectTrigger
          size="sm"
          className="w-40 max-sm:w-auto max-sm:min-w-0 max-sm:flex-1"
          aria-label={t("metrics.eventsFilterLabel")}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="all">{t("metrics.eventsFilterAll")}</SelectItem>
          <SelectItem value="deploy">
            {t("metrics.eventsFilterDeploys")}
          </SelectItem>
          <SelectItem value="lifecycle">
            {t("metrics.eventsFilterLifecycle")}
          </SelectItem>
          <SelectItem value="config">
            {t("metrics.eventsFilterConfig")}
          </SelectItem>
        </SelectContent>
      </Select>

      <RangeSelect
        range={range}
        onRangeChange={onRangeChange}
        bound={rangeBound}
        presets={presets}
        customLink={customLink}
        // Shares the phone row with the events select and the toggle.
        triggerClassName="max-sm:w-auto max-sm:min-w-0 max-sm:flex-1"
      />

      <Button
        size="sm"
        variant={events.timelineShown ? "default" : "outline"}
        className="ml-auto max-lg:min-w-11 pointer-coarse:min-w-11"
        aria-pressed={events.timelineShown}
        aria-label={timelineToggleLabel}
        title={timelineToggleLabel}
        onClick={() => events.onTimelineShownChange(!events.timelineShown)}
      >
        <PanelRight aria-hidden="true" />
      </Button>
    </div>
  );
}
