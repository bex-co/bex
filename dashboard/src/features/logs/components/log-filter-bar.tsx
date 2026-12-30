import { type ReactNode, type Ref, useId, useRef, useState } from "react";
import { SlidersHorizontal } from "lucide-react";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select.tsx";
import { Input } from "@/common/components/ui/input.tsx";
import { cn } from "@/common/lib/utils/utils";
import { XIcon } from "lucide-react";
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/common/components/ui/sheet";
import { useIsMobile } from "@/common/hooks/use-mobile";
import {
  LOG_CUSTOM_RANGE_CLASS,
  LOG_FILTER_BAR_CLASS,
  LOG_FILTERS_BUTTON_CLASS,
  LOG_RANGE_ROW_CLASS,
  LOG_SEARCH_WIDTH_CLASS,
  LOG_SELECT_WIDTH_CLASS,
} from "./log-toolbar-layout";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { Badge } from "@/common/components/ui/badge";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/common/components/ui/popover";
import { firstControl } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { ClearFilters } from "@/common/components/clear-filters";
import { Button } from "@/common/components/ui/button";
import {
  DEFAULT_LOG_RANGE,
  isCustomLogRange,
  type LogRange,
} from "../lib/log-range";
import { LogRangeSelect } from "./log-range-select";
import { LogSearchBox } from "./log-search-box";
import { UpdatePlanLink } from "./update-plan-link";
import {
  useLogLabelDiscovery,
  useLogLabelValues,
  type LogLabelDiscovery,
  type LogLineFilters,
} from "../hooks/use-log-label-values";
import { useLogRetentionBound } from "../hooks/use-log-retention";
import { useVerifiedDomains } from "../hooks/use-verified-domains";
import { hostExample, searchFields } from "../lib/log-search-operators";
import {
  APP_LOG_LEVELS,
  LOG_LABEL_HOST,
  LOG_LABEL_INSTANCE,
  LOG_LABEL_LEVEL,
  LOG_LABEL_METHOD,
  LOG_LABEL_STATUS_CODE,
  LOG_TYPE_ALL,
  LOG_TYPE_BUILD,
  LOG_TYPE_FILTERS,
  LOG_TYPE_LABEL_KEYS,
  LOG_TYPE_REQUEST,
  STRUCTURED_FILTER_KEYS,
  type LogFilters,
  type LogTypeFilter,
  type StructuredFilterKey,
  LOG_METHODS,
  withoutInstanceFilter,
} from "../types";

// Render's Logs filter row (design source .pm/w5/m6/README.md + the request/
// structured filters of .pm/w5/008, simplified to Render's minimal default in
// w7/m42): the always-visible primary toolbar carries only what Render's does —
// the type dropdown, the wide search box and the range picker, Live tail
// first (w3/m537). The structured filters (level/method/status/instance/
// path/host) live behind one "Filters" popover with an active-count badge,
// and each active one is a removable chip inside the search box, as on
// Render, which also offers them from the box ("Add a filter", w4/m887).
// Every value bex-api honors (w3/m8); the dropdowns discover real observed
// values rather than guessing.

// The Radix Select "no filter" sentinel — it can't represent an empty-string
// value, so "" (all) maps to this and back at the boundary.
const ALL = "all";

// Static fallbacks so the dropdowns are usable before/without discovery (local
// dev has no store, so `logLabelValues` returns nothing). Discovered values the
// App has actually produced are merged in on top. Level/status classes mirror
// Render's fixed filter options.
//
// They are fallbacks for "we could not ask", NOT for "the answer was none" —
// see mergeOptions (w6/m131/t003).

const STATUS_CLASSES = ["2xx", "3xx", "4xx", "5xx"];

// mergeOptions keeps the static fallbacks first (a stable, familiar order) then
// appends discovered values not already listed, in the answer's order, as
// Render's pickers list its logValues (its log-filters chunk lists them as
// they come, w6/m1162): instances by the day each first logged, oldest first,
// and status codes sorted, as the answer gives them.
//
// w6/m131/t003: when discovery has ANSWERED and the answer is "none", the
// fallbacks are dropped. A filter value the store says this App has never
// produced cannot match a single line, and offering it anyway is what made the
// request-log outage invisible — every service advertised
// GET/POST/PUT/PATCH/DELETE from this list while `label=method` returned `[]`,
// so all five selected to an empty page that read as "no traffic". Fallbacks
// still carry the UI while loading and when discovery is UNAVAILABLE (no store
// => 503), where they are a guess in place of an answer rather than a
// contradiction of one. Since w6/344 discovery answers Render's fixed lists
// for level and method, as Render's does, so only the status codes and
// instances an empty answer can still empty.
function mergeOptions(
  fallback: readonly string[],
  discovery: LogLabelDiscovery,
): string[] {
  if (discovery.resolved && discovery.values.length === 0) return [];
  const extra = discovery.values.filter((v) => !fallback.includes(v));
  return [...fallback, ...extra];
}

interface LogFilterBarProps {
  /** App name — scopes the `logLabelValues` discovery queries and names the
   *  service whose verified domains the Request host hint reads. */
  resource: string;
  filters: LogFilters;
  /**
   * The committed search, path and host the log read sends. The Level,
   * Method, Status code and Instance pickers list only the values of the
   * lines they match, as Render's do (w4/m883).
   */
  lineFilters?: LogLineFilters;
  onChange: (patch: Partial<LogFilters>) => void;
  /**
   * True where bex's tail cannot run: a filter it cannot follow, or a plan
   * without request logs. The picker's Live tail is disabled.
   */
  liveTailDisabled?: boolean;
  /**
   * While Live tail is disabled for its filters, the id of the visible text
   * saying why: its description, as a hover title can't be reached by
   * keyboard or screen reader (w4/556).
   */
  liveTailReasonId?: string;
  range?: LogRange;
  onRangeChange?: (range: LogRange) => void;
  /** The resource's Metrics page, which the Custom range picker's Open in
   *  metrics opens on its window (w4/m884). */
  metricsPath?: string;
  /**
   * False for a service that receives no public HTTP requests (a worker,
   * cron job or private service): no request log type and no request
   * filters, as Render generates request logs for web services only (w4/613).
   */
  servesRequests?: boolean;
  /**
   * False for a cron job or one-off job whose Logs explorer renders no
   * `[instance]` tag, skips instance label discovery, ignores `instance`
   * filter state, and offers no `instance:` filter (Render's
   * `shouldDisplayInstanceId: false`, w35/m935, w38/m1054).
   */
  displayInstanceId?: boolean;
  /**
   * True on a plan without HTTP request logs (Hobby): Request logs is listed
   * disabled, behind Render's upgrade tooltip (w3/122).
   */
  requestLogsLocked?: boolean;
  /** The search box, which the explorer's `/` shortcut focuses (w3/m509). */
  searchVersion?: number;
  searchRef?: (input: HTMLInputElement | null) => void;
  /** The Filters button, where the keyboard goes once a page with no line
   *  has cleared its filters. */
  filtersRef?: Ref<HTMLButtonElement>;
  /** The explorer's Maximize and Options buttons (w3/m509), at the bar's
   *  end, in `LOG_ACTIONS_CLASS`'s wrapper. */
  actions?: ReactNode;
}

export function LogFilterBar({
  resource,
  filters: filtersProp,
  lineFilters,
  onChange,
  liveTailDisabled,
  liveTailReasonId,
  range = DEFAULT_LOG_RANGE,
  onRangeChange = () => undefined,
  metricsPath,
  servesRequests = true,
  displayInstanceId = true,
  requestLogsLocked = false,
  searchVersion,
  searchRef,
  filtersRef,
  actions,
}: LogFilterBarProps) {
  const { t } = useTranslations();
  const hydrated = useIsHydrated();
  const filters = displayInstanceId
    ? filtersProp
    : withoutInstanceFilter(filtersProp);

  // Discover real observed values for each dropdown, in the lines the search
  // matches; degrades to [] without the store, where the static fallbacks
  // carry the UI.
  const levels = mergeOptions(
    APP_LOG_LEVELS,
    useLogLabelDiscovery(resource, LOG_LABEL_LEVEL, { lineFilters }),
  );
  const methods = mergeOptions(
    LOG_METHODS,
    useLogLabelDiscovery(resource, LOG_LABEL_METHOD, {
      skip: !servesRequests,
      lineFilters,
    }),
  );
  const statuses = mergeOptions(
    STATUS_CLASSES,
    useLogLabelDiscovery(resource, LOG_LABEL_STATUS_CODE, {
      skip: !servesRequests,
      lineFilters,
    }),
  );
  const instances = mergeOptions(
    [],
    useLogLabelDiscovery(resource, LOG_LABEL_INSTANCE, {
      skip: !displayInstanceId,
      lineFilters,
    }),
  );
  // The hosts a `host:` chip lists while it is typed (Render's Common filter
  // values), read only then and from the lines the search and path match:
  // the store samples them from request lines, a read of about a second that
  // polling made every open tab pay (w22/m1131). The chip's own host is left
  // out, so the hosts it could change to stay listed.
  const [valueField, setValueField] = useState<StructuredFilterKey | null>(
    null,
  );
  const hosts = useLogLabelValues(resource, LOG_LABEL_HOST, {
    skip: !servesRequests || valueField !== LOG_LABEL_HOST,
    lineFilters: lineFilters && { ...lineFilters, host: "" },
    onDemand: true,
  });
  // The Request host hint names the service's verified domains, as Render's
  // `ServerVerifiedDomains` does, not the hosts requests used: a quiet
  // service still shows its domains (w3-routine/201, w4/817).
  const hostHint = hostExample(
    useVerifiedDomains(resource, { skip: !servesRequests }),
  );

  const rangeBound = useLogRetentionBound(resource);

  const active = STRUCTURED_FILTER_KEYS.filter((key) => filters[key] !== "");
  const [filtersOpen, setFiltersOpen] = useState(false);
  const fields = useRef<HTMLDivElement>(null);
  const isPhone = useIsMobile();
  const clearButton = (
    <ClearFilters
      variant="ghost"
      disabled={active.length === 0}
      first={() => firstControl(fields.current)}
      onClear={() =>
        onChange(
          Object.fromEntries(
            STRUCTURED_FILTER_KEYS.map((key) => [key, ""]),
          ) as Partial<LogFilters>,
        )
      }
    >
      {t("logs.clearFilters")}
    </ClearFilters>
  );
  const doneButton = (
    <Button size="sm" className="flex-1" onClick={() => setFiltersOpen(false)}>
      {t("logs.filtersDone")}
    </Button>
  );
  const filtersTrigger = (
    <Button
      ref={filtersRef}
      size="sm"
      variant="outline"
      className={LOG_FILTERS_BUTTON_CLASS}
    >
      <SlidersHorizontal className="h-4 w-4 shrink-0" />
      <span className="truncate">{t("logs.filtersButton")}</span>
      {active.length > 0 ? (
        // On a phone the chips in the search box list each filter already.
        <Badge
          variant="secondary"
          className="h-5 min-w-5 rounded-full px-1.5 max-sm:hidden"
        >
          {active.length}
        </Badge>
      ) : null}
    </Button>
  );
  // The same fields in the phone sheet and the desktop popover.
  const filterFields = (
    <div ref={fields} className="space-y-3">
      <SelectFilterRow
        label={t("logs.levelLabel")}
        allLabel={t("logs.levelAll")}
        value={filters.level}
        options={levels}
        onValueChange={(level) => onChange({ level })}
      />
      {servesRequests && (
        <>
          <SelectFilterRow
            label={t("logs.methodLabel")}
            allLabel={t("logs.methodAll")}
            value={filters.method}
            options={methods}
            onValueChange={(method) => onChange({ method })}
          />
          <SelectFilterRow
            label={t("logs.statusCodeLabel")}
            allLabel={t("logs.statusCodeAll")}
            value={filters.statusCode}
            options={statuses}
            onValueChange={(statusCode) => onChange({ statusCode })}
          />
        </>
      )}
      {displayInstanceId && (
        <SelectFilterRow
          label={t("logs.instanceLabel")}
          allLabel={t("logs.instanceAll")}
          value={filters.instance}
          options={instances}
          onValueChange={(instance) => onChange({ instance })}
        />
      )}
      {servesRequests && (
        <>
          <FilterRow label={t("logs.pathLabel")}>
            <Input
              value={filters.path}
              onChange={(e) => onChange({ path: e.target.value })}
              placeholder={t("logs.pathPlaceholder")}
              aria-label={t("logs.pathLabel")}
              className="h-8"
            />
          </FilterRow>
          <FilterRow label={t("logs.hostLabel")}>
            <Input
              value={filters.host}
              onChange={(e) => onChange({ host: e.target.value })}
              placeholder={hostHint ?? t("logs.hostPlaceholder")}
              aria-label={t("logs.hostLabel")}
              className="h-8"
            />
          </FilterRow>
        </>
      )}
    </div>
  );

  // A phone gets two rows in reading order, [type | search | Options]
  // then [range | Filters], instead of four ragged ones that pushed
  // the first log line past the middle of the screen. It docks under the top bar
  // as whatever sits above it scrolls away, and the log fills the screen below
  // it (see useLogPanelHeight).
  // Render's type dropdown (w3/122): a web service lists All logs over its
  // Application and Request logs, and a private service, worker or cron job,
  // whose one type is its application logs, has no dropdown.
  return (
    <div data-log-dock="" className={LOG_FILTER_BAR_CLASS}>
      {servesRequests ? (
        <Select
          value={filters.type}
          onValueChange={(v) => onChange({ type: v as LogTypeFilter })}
        >
          <SelectTrigger
            size="sm"
            className={LOG_SELECT_WIDTH_CLASS}
            aria-label={t("logs.typeLabel")}
          >
            {/* Its own text, not the copy Radix makes of the picked item one
                render later: the trigger is as wide as its label, so it would
                draw narrow and then grow (w3-routine/306). The deploy page's
                build type never reaches this bar. */}
            <SelectValue>
              {filters.type === LOG_TYPE_BUILD
                ? null
                : t(LOG_TYPE_LABEL_KEYS[filters.type])}
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            {LOG_TYPE_FILTERS.map((f) =>
              f === LOG_TYPE_REQUEST && requestLogsLocked ? (
                <LockedRequestLogsItem key={f} />
              ) : (
                <SelectItem key={f} value={f}>
                  {t(LOG_TYPE_LABEL_KEYS[f])}
                </SelectItem>
              ),
            )}
          </SelectContent>
        </Select>
      ) : null}

      <LogSearchBox
        key={JSON.stringify([resource, filters.type, searchVersion])}
        onCommit={onChange}
        filters={filters}
        resource={resource}
        fields={searchFields(
          servesRequests &&
            (filters.type === LOG_TYPE_REQUEST ||
              (filters.type === LOG_TYPE_ALL && !requestLogsLocked)),
          { instances: displayInstanceId },
        )}
        values={{
          level: levels,
          method: methods,
          statusCode: statuses,
          instance: instances,
          host: hosts,
        }}
        examples={hostHint ? { host: hostHint } : undefined}
        onEditField={setValueField}
        inputRef={searchRef}
        // Uneditable until handlers attach: text typed into the server HTML
        // is wiped by hydration (w4/m219).
        disabled={!hydrated}
        placeholder={t("logs.searchPlaceholder")}
        className={LOG_SEARCH_WIDTH_CLASS}
      />

      <div className={LOG_RANGE_ROW_CLASS}>
        <LogRangeSelect
          range={range}
          onRangeChange={onRangeChange}
          ariaLabel={t("logs.rangeLabel")}
          bound={rangeBound}
          triggerClassName={cn(
            LOG_SELECT_WIDTH_CLASS,
            isCustomLogRange(range) && LOG_CUSTOM_RANGE_CLASS,
          )}
          liveTailDisabled={liveTailDisabled}
          liveTailReasonId={liveTailReasonId}
          metricsPath={metricsPath}
        />

        {isPhone ? (
          // A phone gets a bottom sheet: every field in view at once, rather
          // than a popover under a low trigger that showed three of six.
          <Sheet open={filtersOpen} onOpenChange={setFiltersOpen}>
            <SheetTrigger asChild>{filtersTrigger}</SheetTrigger>
            <SheetContent
              side="bottom"
              data-touch-region=""
              aria-describedby={undefined}
              // The sheet's built-in close sits apart from the title; ours shares
              // the title's row.
              className="max-h-[85dvh] gap-0 rounded-t-xl p-0 [&>button:last-child]:hidden"
            >
              <SheetHeader className="flex-row items-center justify-between border-b px-4 py-2">
                <SheetTitle>{t("logs.filtersButton")}</SheetTitle>
                <SheetClose asChild>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={t("common.close")}
                  >
                    <XIcon className="size-4" />
                  </Button>
                </SheetClose>
              </SheetHeader>
              <div className="overflow-y-auto overscroll-contain px-4 py-4">
                {filterFields}
              </div>
              <SheetFooter className="flex-row border-t px-4 py-3">
                {clearButton}
                {doneButton}
              </SheetFooter>
            </SheetContent>
          </Sheet>
        ) : (
          <Popover open={filtersOpen} onOpenChange={setFiltersOpen}>
            <PopoverTrigger asChild>{filtersTrigger}</PopoverTrigger>
            <PopoverContent
              align="end"
              // A touch region of its own (it is portalled outside the
              // page's): its selects and fields take the touch height on a
              // touch screen.
              data-touch-region=""
              className="max-h-[var(--radix-popover-content-available-height)] w-72 space-y-3 overflow-y-auto overscroll-contain pb-0"
              aria-label={t("logs.filtersButton")}
            >
              <p className="text-sm font-medium">{t("logs.filtersButton")}</p>
              {filterFields}
              {/* A way out that is always in reach, however far the fields
                  run: pinned under them, over the fields scrolling past. */}
              <div className="sticky bottom-0 -mx-4 flex gap-2 border-t bg-popover px-4 py-3">
                {clearButton}
                {doneButton}
              </div>
            </PopoverContent>
          </Popover>
        )}
      </div>

      {actions}
    </div>
  );
}

/**
 * Request logs on a plan without them (w3/122), as Render's dropdown lists a
 * type outside its plan's tiers: disabled, and hovering it shows "Requires a
 * Pro plan or higher. Upgrade your plan", the link opening the plan page and
 * coming back here (Render's `/billing/update-plan` with `afterPlanUpdate`).
 * A disabled item takes no pointer, so the row around it is the tooltip's
 * trigger, and a tap opens it too, as a touch screen has no hover. The option
 * is described by the same words for a screen reader.
 */
function LockedRequestLogsItem() {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const reasonId = useId();
  return (
    <Tooltip open={open} onOpenChange={setOpen}>
      <TooltipTrigger asChild>
        {/* eslint-disable-next-line jsx-a11y-x/click-events-have-key-events,jsx-a11y-x/no-static-element-interactions -- a tap opens the tooltip a touch screen cannot hover; the select moves the keyboard between its options alone, and the option carries the same words as its description */}
        <div
          onClick={(event) => {
            // Opens on a tap; the trigger's own click would close it.
            event.preventDefault();
            setOpen(true);
          }}
        >
          <SelectItem
            value={LOG_TYPE_REQUEST}
            disabled
            aria-describedby={reasonId}
          >
            {t(LOG_TYPE_LABEL_KEYS[LOG_TYPE_REQUEST])}
          </SelectItem>
          <span id={reasonId} className="sr-only">
            {t("logs.typeRequestPlanRequired")}
          </span>
        </div>
      </TooltipTrigger>
      <TooltipContent side="right" className="max-w-64">
        {t("logs.typeRequestPlanRequired")}{" "}
        <UpdatePlanLink>{t("logs.typeRequestUpgrade")}</UpdatePlanLink>
      </TooltipContent>
    </Tooltip>
  );
}

// One labeled row inside the Filters popover — a visible label above the
// control (the control keeps its own aria-label, so a11y queries are stable
// whether the control sits in the bar or the popover).
function FilterRow({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <div className="space-y-1">
      <span className="text-xs font-medium text-muted-foreground">{label}</span>
      {children}
    </div>
  );
}

// One labeled discovery-fed dropdown row in the Filters popover: single-select
// with an "all" sentinel, the label doubling as the trigger's aria-label so
// a11y queries are the same whether the control sits in a bar or a popover.
function SelectFilterRow({
  label,
  allLabel,
  value,
  options,
  onValueChange,
}: {
  label: string;
  allLabel: string;
  value: string;
  options: string[];
  onValueChange: (value: string) => void;
}) {
  return (
    <FilterRow label={label}>
      <Select
        value={value === "" ? ALL : value}
        onValueChange={(v) => onValueChange(v === ALL ? "" : v)}
      >
        <SelectTrigger size="sm" className="w-full" aria-label={label}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value={ALL}>{allLabel}</SelectItem>
          {/* A picked value the search's lines no longer carry stays listed,
              so the trigger still names it (w4/m883). */}
          {(value === "" || options.includes(value)
            ? options
            : [...options, value]
          ).map((o) => (
            <SelectItem key={o} value={o}>
              {o}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </FilterRow>
  );
}
