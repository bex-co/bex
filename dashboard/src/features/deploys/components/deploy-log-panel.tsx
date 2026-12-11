import { useEffect, useMemo, useRef, useState } from "react";
import { ChevronDown, WifiOff } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { EmptyState } from "@/common/components/empty-state";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { LogEmptyState } from "@/features/logs/components/log-empty-state";
import { LogOptionsMenu } from "@/features/logs/components/log-explorer";
import { MaximizeButton } from "@/common/components/maximize-button";
import { useLogExplorer } from "@/features/logs/hooks/use-log-explorer";
import { useDownloadLogs } from "@/features/logs/hooks/use-download-logs";
import type { LogDownloadTarget } from "@/features/logs/lib/log-download";
import { LogLineList } from "@/features/logs/components/log-line-list";
import { LogPanelSkeleton } from "@/features/logs/components/log-panel-skeleton";
import { LogTruncationNotice } from "@/features/logs/components/log-truncation-notice";
import { LogSearchBox } from "@/features/logs/components/log-search-box";
import { logLineMatcher } from "@/features/logs/lib/log-line-match";
import {
  parseSearchOperators,
  searchFields,
} from "@/features/logs/lib/log-search-operators";
import {
  APP_LOG_LEVELS,
  EMPTY_LOG_FILTERS,
  type LogLine,
  type StructuredFilterKey,
} from "@/features/logs/types";
import type { EventSourceFactory } from "@/features/logs/hooks/use-live-logs";
import { useDeployLogs } from "../hooks/use-deploy-logs";
import {
  DEPLOY_LOG_TOOLBAR_CLASS,
  DEPLOY_LOG_TOOLBAR_END_CLASS,
} from "./deploy-page-layout";
import { LOG_RANGES, RANGE_LABEL_KEYS, type LogRange } from "../lib/log-range";
import { deployLogTypes, type DeployLogType } from "../lib/deploy-log-types";
import { LogThemeFrame } from "@/features/logs/components/log-theme-frame";

// The radio group needs a value for "no ?r= param" (the deploy window).
const DEPLOY_WINDOW = "deploy";

// Render's deploy-page type selector (w1/029): All logs / Application logs /
// Build logs — a client-side filter over the already-merged lines, so the
// three windowed queries stay untouched. "app" covers app + pre-deploy lines
// (Render's Application bucket has no separate pre-deploy entry).
type LogTypeChoice = "all" | DeployLogType;

const LOG_TYPE_KEYS: Record<LogTypeChoice, string> = {
  all: "deploys.logTypeAll",
  app: "deploys.logTypeApp",
  build: "deploys.logTypeBuild",
};

// Render's deploy explorer names each line's instance
// (`shouldDisplayInstanceId: true`), so its search box's Add a filter offers
// `level:` and `instance:` under All and Application logs and `level:` alone
// under Build logs (`DeployContainer-*.js`, `log-filters-*.js`, w4/825).
const SEARCH_FIELDS: Record<LogTypeChoice, readonly StructuredFilterKey[]> = {
  all: searchFields(false),
  app: searchFields(false),
  build: searchFields(false, { instances: false }),
};

/**
 * The box's Common filter values: the levels and instances the shown lines
 * carry. Once any line names a level, the levels are Render's eight and then
 * any other a line carries, as the Logs tab's are; with none, the box shows
 * Render's examples instead.
 */
function knownValues(
  lines: readonly LogLine[],
): Partial<Record<StructuredFilterKey, readonly string[]>> {
  const levels = new Set<string>();
  const instances = new Set<string>();
  for (const line of lines) {
    if (line.level) levels.add(line.level);
    if (line.instance) instances.add(line.instance);
  }
  const named: readonly string[] = APP_LOG_LEVELS;
  const others = [...levels].filter((level) => !named.includes(level)).sort();
  return {
    level: levels.size === 0 ? [] : [...named, ...others],
    instance: [...instances].sort(),
  };
}

export interface DeployLogPanelProps {
  resource: string;
  /** The deploy's name, shown over the log in full-screen mode. */
  title?: string;
  /** The deploy whose page this is: its build and pre-deploy lines are scoped
   *  to it, not just to its time window (w21/m324). A relative `range` widens
   *  the view to the service's logs across deploys. */
  deployId?: string;
  startTime: string | undefined;
  endTime: string | undefined;
  /** Where the deploy's own build lines end, when later than `endTime`: a
   *  build canceled while it ran can print after the cancel, and its
   *  `==> Deploy canceled` follows (w32/123). Read only with `deployId`. */
  buildEndTime?: string;
  /** When the deploy began (its creation, whatever range is shown): each
   *  line's time card says how long after it the line came, Render's From
   *  start (w4/716). */
  startedAt?: string;
  /** Whether this deploy has a pre-deploy step — skips the predeploy log leg when false. */
  hasPreDeploy: boolean;
  /** Follow the active build pod while this deploy is build_in_progress. */
  followBuild: boolean;
  /** The active `?r=` relative window (w9/003); undefined = the deploy window. */
  range?: LogRange;
  /** Selects a relative window (undefined = back to the deploy window).
   *  Omitted => the range picker is hidden (no URL to write it to). */
  onRangeChange?: (range: LogRange | undefined) => void;
  /** Test seam for the build SSE source. */
  createEventSource?: EventSourceFactory;
  /**
   * Set when the deploy window may end before a canceled deploy's continued
   * pre-deploy step did (w4/m198): its end fact is missing, or the read failed
   * (`onRetry` re-reads it). The wider ranges stay available in Log options.
   */
  limitedWindow?: { onRetry?: () => void };
  /** What Options ▸ Download logs saves: the deploy's own window, whatever
   *  range is shown, as on Render (w4/m885). Omitted => no item. */
  download?: LogDownloadTarget;
  /** The log types this deploy has (`deployLogTypes`): with one, a static
   *  site's build or a prebuilt image's application, the panel shows that
   *  type alone and draws no type selector, as Render's does (w4/826).
   *  Omitted => both. */
  logTypes?: readonly DeployLogType[];
}

/**
 * The deploy detail page's log viewer (w9/m1/t003): a deploy-window-scoped
 * twin of the Logs tab's full viewer, minus the level/method filter dropdowns
 * the Logs tab needs and this page doesn't — a deploy already knows its own
 * window and defaults to build+predeploy+app interleaved. Render's deploy
 * explorer offers exactly a type selector (All / Application / Build logs) on
 * top of that default, so this panel carries the same three-way choice as a
 * client-side filter over the merged lines (w1/029); a deploy with one type
 * (a static site's Build logs, a prebuilt image's Application logs) shows it
 * with no selector, as Render's does (w4/826). Its search is Render's
 * box (w4/825): Add a filter, the `level:` and `instance:` chips and the
 * text, with Render's wildcards and regular expressions, filter the merged
 * lines in the browser as bex-api filters a Logs tab's read (the windowed
 * queries take none of them, since each change would refetch three type
 * queries); follow-to-bottom comes from the reused LogLineList.
 *
 * w9/003 adds Render's viewer affordances: an options menu (the `?r=` time
 * range the URL owns, plus wrap/timestamp display toggles) and a maximize
 * button that expands the viewer into a full-screen overlay. w3/m509 gives
 * it every explorer's Options (Copy logs, Order by, Display, w3/088) and
 * Render's shortcuts (`/`, `M`, `Esc`, `Home`/`End`, `⌘/Ctrl ⇧ C`); it has
 * no live tail of its own, so no Clear logs or `Shift+L` (w3/092). Render's
 * Download logs saves the deploy's window as a file (w4/m885).
 */
export function DeployLogPanel({
  resource,
  title,
  deployId,
  startTime,
  endTime,
  buildEndTime,
  startedAt,
  hasPreDeploy,
  followBuild,
  range,
  onRangeChange,
  createEventSource,
  limitedWindow,
  download: downloadTarget,
  logTypes = deployLogTypes(null),
}: DeployLogPanelProps) {
  const { t } = useTranslations();
  const hydrated = useIsHydrated();
  const [pickedType, setPickedType] = useState<LogTypeChoice>("all");
  // A deploy with one type shows it from the first view, with no selector.
  const typeMenu = logTypes.length > 1;
  const typeChoice = typeMenu ? pickedType : logTypes[0];
  const fields = SEARCH_FIELDS[typeChoice];
  // `search` is the box's text as typed; `committedText` is what filters,
  // 300 ms behind it, as a Logs tab's search is.
  const [search, setSearch] = useState("");
  const [committedText, setCommittedText] = useState("");
  const [level, setLevel] = useState("");
  const [instanceFilter, setInstanceFilter] = useState("");
  const [wrap, setWrap] = useState(true);
  const [showTimestamps, setShowTimestamps] = useState(true);
  const { explorer, attachList, attachSearch } = useLogExplorer();
  const { maximized } = explorer;
  const download = useDownloadLogs(downloadTarget);

  const {
    lines,
    inLogBucket,
    loading,
    error,
    buildStoreUnavailable,
    buildLiveStatus,
    hasMore,
    loadingOlder,
    loadOlder,
  } = useDeployLogs(
    resource,
    startTime,
    endTime,
    hasPreDeploy,
    followBuild,
    createEventSource,
    // A picked range asks for the service's logs across deploys.
    range ? undefined : deployId,
    buildEndTime,
  );

  // A typed or pasted `level:error` (or `instance:…` where Add a filter
  // offers it) becomes its chip after the pause, and only the remaining words
  // search, as on the Logs tab (w4/538).
  const pendingText = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(pendingText.current), []);
  const changeText = (value: string) => {
    setSearch(value);
    clearTimeout(pendingText.current);
    pendingText.current = setTimeout(() => {
      const typed = parseSearchOperators(value, fields);
      const { level: typedLevel, instance: typedInstance } = typed.filters;
      const next = typedLevel || typedInstance ? typed.text : value;
      if (next !== value) setSearch(next);
      setCommittedText(next);
      if (typedLevel) setLevel(typedLevel);
      if (typedInstance) setInstanceFilter(typedInstance);
    }, 300);
  };

  const shown = useMemo(
    () =>
      typeChoice === "all"
        ? lines
        : lines.filter((l) => inLogBucket(l, typeChoice)),
    [lines, inLogBucket, typeChoice],
  );
  const matches = useMemo(
    () =>
      logLineMatcher({
        text: committedText,
        level,
        instance: instanceFilter,
      }),
    [committedText, level, instanceFilter],
  );
  const filtered = useMemo(
    () => (matches ? shown.filter(matches) : shown),
    [shown, matches],
  );
  // Common filter values, read from the lines only while a chip is typed.
  const [valueField, setValueField] = useState<StructuredFilterKey | null>(
    null,
  );
  const values = useMemo(
    () => (valueField ? knownValues(shown) : undefined),
    [valueField, shown],
  );

  // Only a type the user picked narrows the log; a one-type deploy's is
  // the whole of it.
  const narrowed = !!matches || (typeMenu && typeChoice !== "all");

  let body;
  if (error) {
    body = <LogEmptyState reason="failed" error={error} />;
  } else if ((loading || startTime === undefined) && lines.length === 0) {
    // `startTime === undefined` = still awaiting the deploy's window (the panel
    // mounts in parallel with the header query, w9/m62 t002); show the same
    // loading affordance rather than a premature "no logs" empty state.
    body = <LogPanelSkeleton fillViewport="flush" />;
  } else if (buildStoreUnavailable && lines.length === 0) {
    body = (
      <EmptyState
        iconName="DatabaseZap"
        title={t("deploys.buildLogsStoreUnavailable")}
        description={t("deploys.buildLogsStoreUnavailableBody")}
      />
    );
  } else if (filtered.length === 0) {
    // The panel shows its own truncation notice, so no pages are passed.
    body = (
      <LogEmptyState
        reason="empty"
        filtered={narrowed && lines.length > 0}
        emptyTitle={t("logs.emptyTitle")}
        emptyBody={t("logs.emptyBody")}
      />
    );
  } else {
    body = (
      <LogLineList
        lines={filtered}
        onInstanceFilter={setInstanceFilter}
        wrap={wrap}
        showTimestamps={showTimestamps}
        order={explorer.order}
        display={explorer.display}
        handleRef={attachList}
        fill={maximized}
        // The deploy's log runs to the bottom of the screen, as the Logs
        // tab's does, and anything under it starts at the fold rather than
        // being cut by it. It keeps that height however few its lines (the
        // loading placeholder holds the same box, so nothing moves when they
        // land); a finished deploy's log says where it ends, and one that
        // only just overflows grows to show whole rather than hide a row.
        fillViewport="flush"
        ended={endTime !== undefined}
        hasMore={hasMore}
        loadingOlder={loadingOlder}
        onLoadOlder={loadOlder}
        startedAt={startedAt}
        // Build logs leave a line's time blank in the second before's, as
        // Render's deploy page does under its Build logs type and when build
        // is its only type, a static site's.
        omitRepeatedTimes={typeChoice === "build"}
      />
    );
  }

  return (
    // Maximized (w9/003): a full-screen overlay, the log list filling
    // everything under the control row.
    <LogThemeFrame className="space-y-3" maximized={maximized}>
      {/* Full screen covers the page's own title, so it names the log. */}
      {maximized && title ? (
        <p className="truncate text-sm font-medium">{title}</p>
      ) : null}
      <div className={DEPLOY_LOG_TOOLBAR_CLASS}>
        {typeMenu ? (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                variant="outline"
                className="shrink-0"
                aria-label={t("deploys.logTypeFilter")}
              >
                {t(LOG_TYPE_KEYS[typeChoice] as Parameters<typeof t>[0])}
                <ChevronDown className="ml-1 h-4 w-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-48">
              <DropdownMenuRadioGroup
                value={typeChoice}
                onValueChange={(v) => setPickedType(v as LogTypeChoice)}
              >
                {(["all", ...logTypes] as LogTypeChoice[]).map((choice) => (
                  <DropdownMenuRadioItem key={choice} value={choice}>
                    {t(LOG_TYPE_KEYS[choice] as Parameters<typeof t>[0])}
                  </DropdownMenuRadioItem>
                ))}
              </DropdownMenuRadioGroup>
            </DropdownMenuContent>
          </DropdownMenu>
        ) : null}
        <LogSearchBox
          text={search}
          onTextChange={changeText}
          filters={{ ...EMPTY_LOG_FILTERS, level, instance: instanceFilter }}
          onFilterChange={(key, value) =>
            key === "instance" ? setInstanceFilter(value) : setLevel(value)
          }
          fields={fields}
          values={values}
          onEditField={setValueField}
          inputRef={attachSearch}
          // Uneditable until handlers attach: text typed into the server
          // HTML is wiped by hydration (w4/m219).
          disabled={!hydrated}
          placeholder={t("logs.searchPlaceholder")}
          // Search takes the row's spare width, as Render's does, and
          // shrinks with it on the narrowest phones.
          className="min-w-0"
          heightClassName="min-h-9"
        />
        {followBuild && buildLiveStatus === "error" && (
          <span className="flex items-center gap-1 text-xs text-muted-foreground">
            <WifiOff className="h-3.5 w-3.5" />
            {t("logs.disconnected")}
          </span>
        )}
        <div className={DEPLOY_LOG_TOOLBAR_END_CLASS}>
          <LogOptionsMenu
            explorer={explorer}
            canCopy={filtered.length > 0}
            download={download}
            triggerClassName="size-9"
          >
            {onRangeChange && (
              <>
                <DropdownMenuLabel>
                  {t("deploys.logRangeLabel")}
                </DropdownMenuLabel>
                <DropdownMenuRadioGroup
                  value={range ?? DEPLOY_WINDOW}
                  onValueChange={(v) =>
                    onRangeChange(
                      v === DEPLOY_WINDOW ? undefined : (v as LogRange),
                    )
                  }
                >
                  <DropdownMenuRadioItem value={DEPLOY_WINDOW}>
                    {t("deploys.logRangeDeploy")}
                  </DropdownMenuRadioItem>
                  {LOG_RANGES.map((r) => (
                    <DropdownMenuRadioItem key={r} value={r}>
                      {t(RANGE_LABEL_KEYS[r] as Parameters<typeof t>[0])}
                    </DropdownMenuRadioItem>
                  ))}
                </DropdownMenuRadioGroup>
                <DropdownMenuSeparator />
              </>
            )}
            <DropdownMenuCheckboxItem
              checked={wrap}
              onCheckedChange={(v) => setWrap(!!v)}
            >
              {t("deploys.logWrap")}
            </DropdownMenuCheckboxItem>
            <DropdownMenuCheckboxItem
              checked={showTimestamps}
              onCheckedChange={(v) => setShowTimestamps(!!v)}
            >
              {t("deploys.logTimestamps")}
            </DropdownMenuCheckboxItem>
          </LogOptionsMenu>
          <MaximizeButton
            surface="logs"
            maximized={explorer.maximized}
            onToggle={() => explorer.setMaximized((value) => !value)}
            className="size-9"
          />
        </div>
      </div>
      {buildStoreUnavailable && lines.length > 0 ? (
        <div
          role="status"
          className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground"
        >
          <span className="font-medium text-foreground">
            {t("deploys.buildLogsStoreUnavailable")}.
          </span>{" "}
          {t("deploys.buildLogsStoreUnavailableBody")}
        </div>
      ) : null}
      {limitedWindow && !range ? (
        <div
          role="status"
          className="flex flex-wrap items-center gap-2 rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground"
        >
          {limitedWindow.onRetry ? (
            <>
              <span>{t("deploys.logStepEndUnavailable")}</span>
              <Button
                variant="outline"
                size="sm"
                className="h-6 px-2 text-xs"
                onClick={limitedWindow.onRetry}
              >
                {t("common.tryAgain")}
              </Button>
            </>
          ) : (
            <span>{t("deploys.logStepEndMissing")}</span>
          )}
        </div>
      ) : null}
      {hasMore && lines.length > 0 ? (
        <LogTruncationNotice
          loadingOlder={loadingOlder}
          onLoadOlder={loadOlder}
          message={t("deploys.logPartiallyLoaded")}
        />
      ) : null}
      {body}
    </LogThemeFrame>
  );
}
