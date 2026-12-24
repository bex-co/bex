import type { ReactNode } from "react";
import { AlertCircle, Clock, ScrollText } from "lucide-react";
import { EmptyState } from "@/common/components/empty-state";
import { Button } from "@/common/components/ui/button";
import { useNow } from "@/common/hooks/use-now";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { relayableReason } from "@/common/lib/graphql-error";
import { formatWholeUnitsAgo } from "@/common/lib/format";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import type { RangePreset } from "@/features/metrics/lib/range";
import { useHasLogStreamEndpoint } from "@/features/observability/hooks/use-log-stream-endpoint";
import { LOG_STREAMS_DOCS } from "@/features/observability/lib/log-stream-anchors";
import type { LogPanelFill } from "@/features/logs/hooks/use-log-panel-height";
import { LogPanelState } from "./log-panel-state";
import { LogTruncationNotice } from "./log-truncation-notice";
import { UpdatePlanLink } from "./update-plan-link";
import type { UseLogHistoryResult } from "../hooks/use-log-history";
import {
  useLogRetentionBound,
  type LogRangeBound,
} from "../hooks/use-log-retention";
import type { MostRecentLog } from "../hooks/use-most-recent-log";
import {
  emptyRangeWords,
  isPresetRange,
  logRangeEndMs,
  type LogRange,
} from "../lib/log-range";
import { logReadFailure } from "../lib/log-read-failure";
import { jumpRange } from "../lib/most-recent-log";

/** An empty explorer's newest line (useMostRecentLog), and the range picker
 *  its Jump to most recent logs sets. */
export interface NewestLog {
  answer: MostRecentLog;
  onJump: (range: RangePreset) => void;
}

/** An explorer's range and the plan's window it is bounded by
 *  (useLogRetentionBound; none where no plan applies). */
export interface EmptyWindow {
  range: LogRange;
  bound: LogRangeBound | undefined;
  /** False where a log stream would not carry these logs (a sandbox's,
   *  ADR129 D2): the state then suggests none. */
  logStreams?: boolean;
}

const DAY_SECONDS = 24 * 60 * 60;

/** Where an empty range before the plan's window says how long logs are
 *  kept: the retention section of bex's logging docs, as Render's opens its
 *  own. */
const LOG_RETENTION_DOCS_URL =
  "https://bex.co/docs/platform/logging#retention-period";

/** A link to bex's docs in a new tab, inside a sentence. */
function DocsLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className="underline underline-offset-2"
    >
      {children}
    </a>
  );
}

/**
 * A log view with no lines to show: its read failed, matched nothing, or
 * found no logs at all. The service, datastore, project and sandbox log
 * views render it (w5/m125), each naming its own empty copy; a deploy's and a
 * build's log use it for a failed read, which reads Render's words in every
 * view (w4/821), and RunLogEmptyState for the rest.
 * A view whose panel fills the screen (the service Logs tab) passes its
 * `fillViewport`, and the state takes the panel's own box instead of a card.
 */
export function LogEmptyState(
  props: { fillViewport?: LogPanelFill } & (
    | {
        reason: "failed";
        /** The failed read: its kind's sentence, else its server refusal. */
        error: unknown;
      }
    | {
        reason: "empty";
        filtered: boolean;
        emptyTitle: string;
        emptyBody: string;
        /** The older pages not searched yet; omitted where the view shows its own notice. */
        pages?: Pick<
          UseLogHistoryResult,
          "hasMore" | "loadingOlder" | "loadOlder"
        >;
        /** The way forward in the panel: Clear filters. */
        action?: ReactNode;
        /**
         * On a preset range with nothing searched, the newest line in the
         * explorer's scope (w4/m884): while it is read or once it is known,
         * Render's state takes the place of the copy and the action above.
         */
        newest?: NewestLog;
        /**
         * The explorer's range (w4/819): on Live tail or a custom range with
         * nothing searched, Render's words for that range take the place of
         * the copy and the action above.
         */
        window?: EmptyWindow;
      }
  ),
) {
  const { t } = useTranslations();
  const fill = props.fillViewport;
  switch (props.reason) {
    case "failed": {
      // Render's ghost state: one title, and a sentence for the failure's
      // kind or the server's own words, with no button (`Logs-*.js`, read
      // 2026-12-10).
      const title = t("logs.errorTitle");
      const body = logReadFailureBody(props.error, t);
      return fill !== undefined ? (
        <LogPanelState
          fillViewport={fill}
          role="alert"
          icon={AlertCircle}
          tone="destructive"
          title={title}
          body={body}
        />
      ) : (
        <EmptyState
          role="alert"
          iconName="AlertCircle"
          title={title}
          description={body}
        />
      );
    }
    case "empty": {
      // A search that matched nothing is not an empty store (w4/195).
      const title = props.filtered
        ? t("logs.emptyFilteredTitle")
        : props.emptyTitle;
      const body = props.filtered
        ? t("logs.emptyFilteredBody")
        : props.emptyBody;
      const ranged =
        !props.filtered && props.window && !isPresetRange(props.window.range)
          ? props.window
          : undefined;
      const newest =
        !props.filtered && props.newest && newestShown(props.newest.answer)
          ? props.newest
          : undefined;
      const empty = ranged ? (
        <RangeEmptyState
          fillViewport={fill}
          endMs={logRangeEndMs(ranged.range)}
          bound={ranged.bound}
          logStreams={ranged.logStreams}
        />
      ) : newest ? (
        <NewestLogState fillViewport={fill} {...newest} />
      ) : fill !== undefined ? (
        <LogPanelState
          fillViewport={fill}
          icon={ScrollText}
          title={title}
          body={body}
          action={props.action}
        />
      ) : (
        <EmptyState iconName="ScrollText" title={title} description={body} />
      );
      // Nothing in the part searched so far, but the rest of the range is
      // still unsearched: say so, and offer to keep going (w4/m140).
      return props.pages?.hasMore ? (
        <div className="space-y-2">
          <LogTruncationNotice
            partial
            loadingOlder={props.pages.loadingOlder}
            onLoadOlder={props.pages.loadOlder}
          />
          {empty}
        </div>
      ) : (
        empty
      );
    }
  }
}

/**
 * A deploy's or a build's log with no lines to show. Render mounts its log
 * explorer there on the run's own window, so an open run (no `endTime`) reads
 * as a custom range still running and a finished one as a range that has
 * ended, or that ended before the plan's window (w3-routine/258).
 */
export function RunLogEmptyState({
  resource,
  endTime,
  filtered,
}: {
  resource: string;
  endTime: string | undefined;
  filtered: boolean;
}) {
  const { t } = useTranslations();
  const bound = useLogRetentionBound(filtered || !endTime ? "" : resource);
  if (filtered) {
    return (
      <EmptyState
        iconName="ScrollText"
        title={t("logs.emptyFilteredTitle")}
        description={t("logs.emptyFilteredBody")}
      />
    );
  }
  return (
    <RangeEmptyState
      endMs={endTime ? Date.parse(endTime) : Infinity}
      bound={bound}
    />
  );
}

/**
 * The sentence under a failed read's title: Render's for the failure's kind,
 * else the server's refusal as a sentence, as Render shows the error's own
 * message. A read with no answer to relay (a transport failure, bex-api's
 * redacted internal error) asks for a refresh in the dashboard's language
 * instead of the browser's English (w5/167).
 */
function logReadFailureBody(error: unknown, t: Translate): string {
  switch (logReadFailure(error)) {
    case "timeout":
      return t("logs.errorTimeout");
    case "unavailable":
      return t("logs.errorUnavailable");
    case "not-found":
      return t("logs.errorNotFound");
    case "forbidden":
      return t("logs.errorForbidden");
    case "rate-limited":
      return t("logs.errorRateLimited");
    case null:
      return relayableReason(error) || t("logs.errorBody");
  }
}

/** Whether the newest-line answer has a state of its own: while it is read,
 *  once a line is found, and when the plan's window holds none and the plan
 *  is known. A read that failed or was not asked keeps the explorer's copy. */
function newestShown(answer: MostRecentLog): boolean {
  return (
    answer.status === "loading" ||
    answer.status === "found" ||
    (answer.status === "none" && answer.retention !== undefined)
  );
}

/**
 * Render's empty explorer on a preset range with nothing searched (its
 * dashboard bundle's Logs-*.js, read 2026-12-09; w4/m884). With a line in the
 * plan's window: "No logs to show", how long ago the newest line was
 * captured, and Jump to most recent logs, which picks the shortest range that
 * shows it and keeps every filter. While that line is read, the same state
 * with its time and button held invisible, so nothing moves when they land.
 * With none: "No logs in the past N days" with the plan's N, the plan page
 * below the longest window, and what to check. On the longest window it
 * suggests streaming the logs instead, as Render's does on Scale and higher
 * (its `Ot`, read 2026-12-14; w6/m1100).
 */
function NewestLogState({
  fillViewport,
  answer,
  onJump,
}: NewestLog & { fillViewport?: LogPanelFill }) {
  const { t, i18n } = useTranslations();
  const now = useNow();
  let title: string;
  let body: ReactNode;
  let action: ReactNode;
  if (answer.status === "none") {
    const days = answer.retention?.days ?? 0;
    const upgrade = answer.retention?.upgradePlan
      ? withNodes(
          {
            link: (
              <UpdatePlanLink>
                {t("logs.retentionEmptyUpgradeLink")}
              </UpdatePlanLink>
            ),
          },
          (values) => t("logs.retentionEmptyUpgrade", values),
        )
      : withNodes(
          {
            link: (
              <DocsLink href={LOG_STREAMS_DOCS}>
                {t("logs.retentionEmptyStreamLink")}
              </DocsLink>
            ),
          },
          (values) => t("logs.retentionEmptyStream", values),
        );
    title = t("logs.retentionEmptyTitle", { count: days });
    body = (
      <>
        <span className="block">
          {t("logs.retentionEmptyBody", { count: days })} {upgrade}
        </span>
        <span className="mt-2 block">{t("logs.retentionEmptyRuntime")}</span>
      </>
    );
  } else {
    const loading = answer.status !== "found";
    const ageMs = loading
      ? 0
      : Math.max(0, now - Date.parse(answer.timestamp ?? ""));
    const ago = loading ? null : formatWholeUnitsAgo(ageMs, i18n.language);
    const days = answer.retention?.days;
    const target = loading
      ? undefined
      : jumpRange(
          ageMs,
          days ? { maxSpanSeconds: days * DAY_SECONDS } : undefined,
        );
    title = t("logs.newestTitle");
    body = (
      <>
        <span className="block">{t("logs.newestBody")}</span>
        <span
          className={cn("mt-2 block", loading && "invisible")}
          aria-hidden={loading || undefined}
        >
          {ago
            ? t("logs.newestCaptured", { ago })
            : t("logs.newestCapturedJustNow")}
        </span>
      </>
    );
    action =
      loading || target ? (
        <Button
          variant="outline"
          size="sm"
          className={cn(loading && "invisible")}
          aria-hidden={loading || undefined}
          tabIndex={loading ? -1 : undefined}
          onClick={() => {
            if (target) onJump(target);
          }}
        >
          {t("logs.newestJump")}
        </Button>
      ) : undefined;
  }
  return fillViewport !== undefined ? (
    <LogPanelState
      fillViewport={fillViewport}
      icon={Clock}
      title={title}
      body={body}
      action={action}
    />
  ) : (
    <EmptyState
      iconName="Clock"
      title={title}
      description={body}
      action={action}
    />
  );
}

/**
 * Render's empty explorer on Live tail or a custom range with nothing
 * searched (its dashboard bundle's `Logs-*.js` `Ft`, read 2026-12-10; w4/819),
 * with no button: _No logs to show_ and "New log entries that match your
 * search parameters will appear here." on Live tail and a custom range still
 * running, "No logs were found in the selected time range." once it has
 * ended, and "The time range is outside your log retention period." for one
 * that ended before the plan's window. There Render's `Pt` also suggests what
 * would have kept them (read 2026-12-14; w6/m1100): with no default log
 * stream, a log stream, or below the plan that keeps logs longest a log
 * stream or upgrading; with one, nothing. Render's links open its logging
 * docs' retention section and its log streams docs; bex's open its logging
 * and log streams docs pages.
 */
function RangeEmptyState({
  fillViewport,
  endMs,
  bound,
  logStreams = true,
}: Omit<EmptyWindow, "range"> & {
  fillViewport?: LogPanelFill;
  /** The range's end, `Infinity` while it is open. */
  endMs: number;
}) {
  const { t } = useTranslations();
  const now = useNow();
  const words = emptyRangeWords(endMs, bound, now);
  const title = t("logs.rangeEmptyTitle");
  let body: ReactNode;
  if (words === "expired") {
    const upgrade = Boolean(bound?.upgradePlan);
    body = (
      <>
        {withNodes(
          {
            link: (
              <DocsLink href={LOG_RETENTION_DOCS_URL}>
                {t("logs.rangeEmptyExpiredLink")}
              </DocsLink>
            ),
          },
          (values) => t("logs.rangeEmptyExpired", values),
        )}
        {logStreams ? (
          <ExpiredStreamSuggestion upgrade={upgrade} />
        ) : (
          <ExpiredSuggestion stream={false} upgrade={upgrade} />
        )}
      </>
    );
  } else {
    body = t(
      words === "ended" ? "logs.rangeEmptyEnded" : "logs.rangeEmptyLive",
    );
  }
  return fillViewport !== undefined ? (
    <LogPanelState
      fillViewport={fillViewport}
      icon={Clock}
      title={title}
      body={body}
    />
  ) : (
    <EmptyState iconName="Clock" title={title} description={body} />
  );
}

/** The expired range's suggestion once the workspace's default log stream is
 *  known: none with one, a log stream without. Until it is known, or when
 *  it cannot be read, an upgrade alone. */
function ExpiredStreamSuggestion({ upgrade }: { upgrade: boolean }) {
  const hasEndpoint = useHasLogStreamEndpoint();
  if (hasEndpoint) return null;
  return <ExpiredSuggestion stream={hasEndpoint === false} upgrade={upgrade} />;
}

/** "Consider setting up a log stream", "… or upgrading your workspace" or
 *  "Consider upgrading your workspace", after the expired range's sentence. */
function ExpiredSuggestion({
  stream,
  upgrade,
}: {
  stream: boolean;
  upgrade: boolean;
}) {
  const { t } = useTranslations();
  if (!stream && !upgrade) return null;
  const nodes = {
    stream: (
      <DocsLink href={LOG_STREAMS_DOCS}>
        {t("logs.rangeEmptyExpiredStreamLink")}
      </DocsLink>
    ),
    upgrade: (
      <UpdatePlanLink>{t("logs.rangeEmptyExpiredUpgradeLink")}</UpdatePlanLink>
    ),
  };
  return (
    <>
      {" "}
      {stream
        ? withNodes(nodes, (values) =>
            t(
              upgrade
                ? "logs.rangeEmptyExpiredStreamOrUpgrade"
                : "logs.rangeEmptyExpiredStream",
              values,
            ),
          )
        : withNodes({ link: nodes.upgrade }, (values) =>
            t("logs.rangeEmptyExpiredUpgrade", values),
          )}
    </>
  );
}

/** The dashed row that ends a log list with no older page left. */
const LOG_END_ROW_CLASS =
  "rounded-md border border-dashed px-3 py-2 text-center text-sm text-muted-foreground";

/**
 * Render's end row once a narrowed read has no older page left (its
 * dashboard bundle's `Logs-*.js` end row, read 2026-12-21; w6/302): "All N
 * matching logs loaded", the count left out for a single line. Render shows
 * it in place of the end-of-retention line whenever a search, a label or a
 * log type other than All logs narrows the explorer.
 */
export function LogMatchesLoaded({ count }: { count: number }) {
  const { t } = useTranslations();
  if (count === 0) return null;
  return (
    <p role="status" className={LOG_END_ROW_CLASS}>
      {count === 1
        ? t("logs.allMatchingLoadedSingle")
        : t("logs.allMatchingLoaded", { count })}
    </p>
  );
}

/**
 * Render's line where paging back stops at the plan's retention floor, in
 * place of Load older (its dashboard bundle's `Logs-*.js` `wi`, read
 * 2026-12-14; w6/m1100): "No more logs to show. Any older entries exceed
 * your account's log retention period.", and "Consider setting up a log
 * stream." while the workspace has no default log stream. A view whose logs
 * no stream carries (a sandbox's) passes `logStreams={false}`.
 */
export function LogRetentionEnd({
  logStreams = true,
}: {
  logStreams?: boolean;
}) {
  const { t } = useTranslations();
  return (
    <p role="status" className={LOG_END_ROW_CLASS}>
      {withNodes(
        {
          link: (
            <DocsLink href={LOG_RETENTION_DOCS_URL}>
              {t("logs.retentionEndLink")}
            </DocsLink>
          ),
        },
        (values) => t("logs.retentionEnd", values),
      )}
      {logStreams ? <RetentionEndStream /> : null}
    </p>
  );
}

/** The end-of-retention line's log stream sentence, only once the workspace
 *  is known to have no default log stream. */
function RetentionEndStream() {
  const { t } = useTranslations();
  if (useHasLogStreamEndpoint() !== false) return null;
  return (
    <>
      {" "}
      {withNodes(
        {
          link: (
            <DocsLink href={LOG_STREAMS_DOCS}>
              {t("logs.retentionEndStreamLink")}
            </DocsLink>
          ),
        },
        (values) => t("logs.retentionEndStream", values),
      )}
    </>
  );
}
