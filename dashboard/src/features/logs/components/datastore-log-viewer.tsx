import { useUrlEcho } from "@/common/hooks/use-url-echo";
import { useMemo, useState, type ReactNode } from "react";
import { Loader2 } from "lucide-react";
import { LogsGate } from "@/features/capabilities/components/logs-gate";
import { useTranslations } from "@/common/hooks/use-translations";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { cn } from "@/common/lib/utils/utils.ts";
import { LogClearedState, LogExplorerActions } from "./log-explorer";
import { useClearedLines, useLogExplorer } from "../hooks/use-log-explorer";
import { LogEmptyState, LogRetentionEnd } from "./log-empty-state";
import { LogLineList } from "./log-line-list";
import {
  DATASTORE_LOG_ACTIONS_CLASS,
  LOG_MAXIMIZED_BODY_CLASS,
  LOG_MAXIMIZED_LIST_CLASS,
} from "./log-toolbar-layout";
import { LogTruncationNotice } from "./log-truncation-notice";
import { LogPanelSkeleton } from "./log-panel-skeleton";
import { StreamDisconnected, StreamStatus } from "./log-viewer";
import { LogRangeSelect } from "./log-range-select";
import { LogSearchBox } from "./log-search-box";
import { useLogRetentionBound } from "../hooks/use-log-retention";
import { useMostRecentLog } from "../hooks/use-most-recent-log";
import {
  useLiveLogs,
  useNewLogsWatch,
  type LogSubscription,
  type EventSourceFactory,
} from "../hooks/use-live-logs";
import { mergeLogLines } from "../lib/map";
import { searchFields } from "../lib/log-search-operators";
import { useLogLabelValues } from "../hooks/use-log-label-values";
import {
  DEFAULT_DATASTORE_LOG_RANGE,
  rangeWindow,
} from "../lib/datastore-log-range";
import {
  LIVE_TAIL,
  historyRange,
  isLiveTail,
  isPresetRange,
  logRangeEndMs,
  reachesRetentionFloor,
  type LogRange,
} from "../lib/log-range";
import {
  datastoreLogContextHref,
  type DatastoreLogFilters,
} from "../lib/datastore-log-search";
import type { LogRowMenuItems } from "./log-row-menu";
import { useLogHistory } from "../hooks/use-log-history";
import {
  EMPTY_LOG_FILTERS,
  hasLogSearch,
  LOG_LEVELS,
  LOG_PAGE_SIZE,
  LOG_TYPE_ALL,
  type LogLine,
  type StructuredFilterKey,
} from "../types";
import { LogThemeFrame } from "./log-theme-frame";

// Valkey's markers name no error level (`#` is warning), so Key Value offers
// the levels its lines can carry (w5/m139).
const KEY_VALUE_LEVELS = LOG_LEVELS.filter((level) => level !== "error");

// Render's datastore and sandbox explorers name no instance on a line
// (`shouldDisplayInstanceId: false`, w4/832), so their search offers `level:`
// alone (its `log-filters-*.js`, w4/824). A link naming an instance still
// narrows the read, and shows as its chip.
const SEARCH_FIELDS = searchFields(false, { instances: false });

function searchKey({ text, instance, level }: DatastoreLogFilters) {
  return JSON.stringify([text, instance, level]);
}

// The Logs tab of a managed datastore — Postgres (`dpg-`) or Key Value (`red-`).
// The two are one viewer: the same window/text/instance/level filters (the
// datastore logs contract answers service-only filters with a named 400,
// docs/render-artifacts/keyvalue-logs.md), the same paging, a live tail
// (w5/m139) picked as the range's Live tail (w3/m537), and copy that
// differs only by namespace.
export type DatastoreLogKind = "databases" | "keyvalue";

// A sandbox's Logs tab (w1/m757) is the same viewer over a sandbox group
// `resource` narrowed to one sandbox: its window, text and level, no
// instance (a sandbox line names none) and no View in context.
type LogPanelKind = DatastoreLogKind | "sandbox";

type Translate = ReturnType<typeof useTranslations>["t"];

type DatastoreLogCopy = Record<
  "loading" | "emptyTitle" | "emptyBody" | "rangeLabel",
  string
>;

// One literal t("…") per key, so translation-keys-exist checks every one.
function datastoreLogCopy(kind: LogPanelKind, t: Translate): DatastoreLogCopy {
  if (kind === "sandbox") {
    return {
      loading: t("sandboxGroupPages.logsLoading"),
      emptyTitle: t("sandboxGroupPages.logsEmptyTitle"),
      emptyBody: t("sandboxGroupPages.logsEmptyBody"),
      rangeLabel: t("sandboxGroupPages.logsRangeLabel"),
    };
  }
  return kind === "databases"
    ? {
        loading: t("databases.logsLoading"),
        emptyTitle: t("databases.logsEmptyTitle"),
        emptyBody: t("databases.logsEmptyBody"),
        rangeLabel: t("databases.logsRangeLabel"),
      }
    : {
        loading: t("keyvalue.logsLoading"),
        emptyTitle: t("keyvalue.logsEmptyTitle"),
        emptyBody: t("keyvalue.logsEmptyBody"),
        rangeLabel: t("keyvalue.logsRangeLabel"),
      };
}

// `range` and `filters` (text + instance) are the URL-persisted state threaded
// down from the hosting route (`databases.$databaseId` / `keyvalue.$keyValueId`,
// w6/065, w4/228) — this is a component, not a route, so persistence has to
// come from its host. A standalone mount (unit tests) falls back to local state.
//
// Behind the role's logs gate (w9/145): a Viewer or a Billing member gets the
// role's reason, and neither the history read nor the live tail opens.
export function DatastoreLogViewer(props: DatastoreLogViewerProps) {
  return (
    <LogsGate>
      <DatastoreLogs {...props} />
    </LogsGate>
  );
}

/**
 * A sandbox's Logs tab (w1/m757): its group's logs narrowed to the sandbox,
 * Render's `resource=<sbg-…>&sandbox=<sbx-…>`. A sandbox's output is logs,
 * so it sits behind the role's logs gate as a service's does.
 */
export function SandboxLogViewer({
  group,
  sandbox,
  ...props
}: Omit<DatastoreLogViewerProps, "kind" | "resource"> & {
  group: string;
  sandbox: string;
}) {
  return (
    <LogsGate>
      <DatastoreLogs
        {...props}
        kind="sandbox"
        resource={group}
        sandbox={sandbox}
      />
    </LogsGate>
  );
}

interface DatastoreLogViewerProps {
  kind: DatastoreLogKind;
  resource: string;
  /** Live tail tails; the tab opens on its one-shot Last hour. */
  range?: LogRange;
  onRangeChange?: (range: LogRange) => void;
  filters?: DatastoreLogFilters;
  onFiltersChange?: (patch: Partial<DatastoreLogFilters>) => void;
  /** The line a View in context link marks (w3/m528). */
  contextLine?: string;
  /** The live tail's stream factory; tests inject a fake (as LogViewer). */
  createEventSource?: EventSourceFactory;
  /**
   * The empty state's explanation in place of the kind's own, for a viewer
   * embedded where an empty window means something narrower (the version
   * upgrade page's logs, w3/m676).
   */
  emptyBody?: string;
}

function DatastoreLogs({
  kind,
  resource,
  sandbox,
  range: rangeProp,
  onRangeChange,
  filters: urlFilters,
  onFiltersChange,
  contextLine,
  createEventSource,
  emptyBody,
}: Omit<DatastoreLogViewerProps, "kind"> & {
  kind: LogPanelKind;
  sandbox?: string;
}) {
  const { t } = useTranslations();
  const hydrated = useIsHydrated();
  const isSandbox = kind === "sandbox";
  const copy = {
    ...datastoreLogCopy(kind, t),
    ...(emptyBody && { emptyBody }),
  };
  const [localRange, setLocalRange] = useState<LogRange>(
    DEFAULT_DATASTORE_LOG_RANGE,
  );
  const range = rangeProp ?? localRange;
  const setRange = onRangeChange ?? setLocalRange;
  const live = isLiveTail(range);
  // Adopt back/forward before issuing a read. An echo of our own patch
  // leaves any text typed since submission alone.
  const url = urlFilters ?? { text: "", instance: "", level: "" };
  const echo = useUrlEcho(searchKey(url));
  const [local, setLocal] = useState(url);
  const [searchVersion, setSearchVersion] = useState(0);
  const active = echo.foreign ? url : local;
  if (echo.foreign) {
    setLocal(url);
    setSearchVersion(searchVersion + 1);
  }
  echo.showing(searchKey(active));
  const { text: queryText, instance, level } = active;
  const changeSearch = (patch: Partial<DatastoreLogFilters>) => {
    const next = { ...active, ...patch };
    if (searchKey(active) === searchKey(next)) return;
    setLocal(next);
    onFiltersChange?.(patch);
  };

  // A relative range is resampled whenever the reader's predicate changes —
  // resource, committed search or instance — in this same render, so the first
  // request for a new search ends now rather than when the page opened (w4/319).
  // The viewer stays a one-shot reader: an unchanged predicate keeps its window
  // and pages, and an explicit Custom range passes through unchanged. Leaving
  // Live tail is a new range too, so a paused tab's window, and its watch for
  // new lines, starts at that moment (w3/m528).
  // Keyed by value, so a parent re-deriving an equal range object is no change.
  const reader = JSON.stringify([range, resource, queryText, instance, level]);
  const [sampled, setSampled] = useState(() => ({
    reader,
    win: rangeWindow(historyRange(range)),
  }));
  let win = sampled.win;
  if (sampled.reader !== reader) {
    win = rangeWindow(historyRange(range));
    setSampled({ reader, win });
  }
  const queryFilters = useMemo(
    () => ({ ...EMPTY_LOG_FILTERS, text: queryText, instance, level }),
    [queryText, instance, level],
  );
  // Paged exactly like the service Logs tab (w4/m107): scrolling to the top
  // loads older pages until `hasMore` is false (w4/m136).
  const history = useLogHistory(
    resource,
    queryFilters,
    win,
    // A sandbox narrows its group's read (useLogHistory's `sandbox`).
    ...(sandbox ? ([undefined, undefined, undefined, sandbox] as const) : []),
  );
  // Follows the datastore's pods from the window's edge with the same text,
  // instance and level, merged into the history beside it (as the service tab).
  const customEndMs = logRangeEndMs(range);
  const rangeBound = useLogRetentionBound(resource);
  // What the tail follows, and the paused tab's watch with it (w3/m528).
  const subscription: LogSubscription = {
    resource,
    sandbox,
    type: LOG_TYPE_ALL,
    text: queryText,
    textMode: undefined,
    instance,
    requestFilters: queryFilters,
  };
  const stream = useLiveLogs({
    ...subscription,
    enabled: live,
    startTime: win.startTime,
    createEventSource,
  });
  // Until the tail has streamed anything the history is the reader as it
  // always was; after, the two merge, and a paused tail's lines stay on screen.
  const lines = useMemo(
    () =>
      stream.lines.length === 0
        ? history.lines
        : mergeLogLines(
            history.lines,
            stream.lines,
            Date.parse(win.startTime),
            customEndMs,
          ),
    [history.lines, stream.lines, win.startTime, customEndMs],
  );
  // Render's explorer controls (w3/m509): Options, Maximize and the
  // shortcuts, `Shift+L` clearing the lines while the tail is live.
  const cleared = useClearedLines(lines, live, reader);
  const { explorer, attachList, attachSearch } = useLogExplorer({
    clear: cleared.clear,
  });
  // Render's row menu (w3/m528): View in context while a search or a pick
  // narrows the tab. A datastore has no Shell.
  const narrowed = hasLogSearch(queryFilters);
  const rowMenu = useMemo<LogRowMenuItems>(
    () => ({
      contextHref:
        narrowed && kind !== "sandbox"
          ? (line: LogLine) => datastoreLogContextHref(kind, resource, line)
          : undefined,
    }),
    [narrowed, kind, resource],
  );
  // On a preset range, a new line brings up Render's "New logs in Live
  // Tail" (w3/m528), whose click picks Live tail (w3/m537).
  const pickLiveTail = () => setRange(LIVE_TAIL);
  const watch = useNewLogsWatch({
    enabled: isPresetRange(range),
    subscription,
    since: win.endTime,
    resetKey: reader,
    createEventSource,
  });
  // A preset range that came back empty with nothing searched or picked asks
  // for the newest line, to say when it was captured and jump to it (w4/m884,
  // Render's `mostRecentLog`). A sandbox's tab, and a viewer embedded with its
  // own empty copy (the version upgrade page's), keep theirs.
  const newest = useMostRecentLog(
    { resource, type: LOG_TYPE_ALL, retentionResource: resource },
    {
      endTime: win.endTime,
      skip:
        isSandbox ||
        Boolean(emptyBody) ||
        narrowed ||
        !isPresetRange(range) ||
        lines.length > 0 ||
        history.loading ||
        Boolean(history.error) ||
        cleared.cleared,
    },
  );
  // The instance values a linked `instance:` chip lists while it is edited
  // (Render's Common filter values), read only then.
  const [valueField, setValueField] = useState<StructuredFilterKey | null>(
    null,
  );
  const instances = useLogLabelValues(resource, "instance", {
    skip: isSandbox || valueField !== "instance",
  });

  let body: ReactNode;
  let listShown = false;
  if (history.error) {
    // Render's words for a failed read, in every explorer (w4/821).
    body = <LogEmptyState reason="failed" error={history.error} />;
  } else if (history.loading && lines.length === 0) {
    // A sandbox's panel loads at the height its lines take, with the status
    // line under it reserved, so nothing moves when they land (w1/m757).
    body = isSandbox ? (
      <LogPanelSkeleton />
    ) : (
      <div className="flex h-64 items-center justify-center rounded-md border text-muted-foreground">
        <Loader2 className="mr-2 h-4 w-4 animate-spin" />
        {copy.loading}
      </div>
    );
  } else if (cleared.cleared && cleared.lines.length === 0) {
    body = <LogClearedState fillViewport={false} onRestore={cleared.restore} />;
  } else if (lines.length === 0) {
    body = (
      <LogEmptyState
        reason="empty"
        filtered={narrowed}
        emptyTitle={copy.emptyTitle}
        emptyBody={copy.emptyBody}
        pages={history}
        newest={{ answer: newest, onJump: setRange }}
        // Live tail and a custom range read Render's words for their range
        // (w4/819); a viewer embedded with its own copy keeps it.
        window={
          emptyBody
            ? undefined
            : { range, bound: rangeBound, logStreams: !isSandbox }
        }
      />
    );
  } else {
    listShown = true;
    body = (
      <div
        className={cn(
          "space-y-2",
          explorer.maximized && LOG_MAXIMIZED_BODY_CLASS,
        )}
      >
        {history.hasMore ? (
          <LogTruncationNotice
            partial={history.lines.length < LOG_PAGE_SIZE}
            loadingOlder={history.loadingOlder}
            onLoadOlder={history.loadOlder}
          />
        ) : !narrowed &&
          reachesRetentionFloor(
            win,
            rangeBound,
            history.lines[0]?.timestamp,
          ) ? (
          <LogRetentionEnd logStreams={!isSandbox} />
        ) : null}
        {live && stream.status === "error" ? <StreamDisconnected /> : null}
        <div className={cn(explorer.maximized && LOG_MAXIMIZED_LIST_CLASS)}>
          <LogLineList
            fill={explorer.maximized}
            lines={cleared.lines}
            displayInstanceId={false}
            hasMore={history.hasMore}
            loadingOlder={history.loadingOlder}
            onLoadOlder={history.loadOlder}
            order={explorer.order}
            display={explorer.display}
            handleRef={attachList}
            holdWhileAway={live}
            rowMenu={rowMenu}
            markedKey={contextLine}
            newLogsInLiveTail={
              watch.available
                ? { onSwitch: pickLiveTail, onDismiss: watch.dismiss }
                : undefined
            }
          />
        </div>
        {isSandbox ? (
          <div className="h-4">
            {live ? <StreamStatus status={stream.status} /> : null}
          </div>
        ) : live ? (
          <StreamStatus status={stream.status} />
        ) : null}
      </div>
    );
  }

  return (
    <LogThemeFrame className="space-y-4" maximized={explorer.maximized}>
      {/* Render's explorer row: the search, then the range. A phone puts
          the range first and the search on a row of its own. */}
      <div className="flex flex-wrap items-center gap-3">
        <LogSearchBox
          key={JSON.stringify([resource, sandbox, searchVersion])}
          filters={queryFilters}
          onCommit={changeSearch}
          fields={SEARCH_FIELDS}
          values={{
            level: kind === "keyvalue" ? KEY_VALUE_LEVELS : LOG_LEVELS,
            instance: instances,
          }}
          onEditField={setValueField}
          inputRef={attachSearch}
          // Uneditable until handlers attach: text typed into the server
          // HTML is wiped by hydration (w4/m219).
          disabled={!hydrated}
          placeholder={t("logs.searchPlaceholder")}
          className="min-w-56 max-sm:basis-full"
          heightClassName="min-h-9"
        />

        <LogRangeSelect
          range={range}
          onRangeChange={setRange}
          ariaLabel={copy.rangeLabel}
          bound={rangeBound}
          triggerClassName="max-sm:order-first"
          metricsPath={isSandbox ? undefined : `/${kind}/${resource}/metrics`}
        />

        {/* On a phone, on the range's row: the toolbar wraps a control a
            row there, and they would otherwise take one of their own. */}
        <LogExplorerActions
          explorer={explorer}
          canCopy={listShown}
          className={DATASTORE_LOG_ACTIONS_CLASS}
        />
      </div>
      {body}
    </LogThemeFrame>
  );
}
