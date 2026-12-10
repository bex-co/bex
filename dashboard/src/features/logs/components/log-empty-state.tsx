import type { ReactNode } from "react";
import {
  AlertCircle,
  Clock,
  Hourglass,
  RefreshCcw,
  ScrollText,
} from "lucide-react";
import { EmptyState } from "@/common/components/empty-state";
import { Button } from "@/common/components/ui/button";
import { useNow } from "@/common/hooks/use-now";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  mutationErrorMessage,
  relayableReason,
} from "@/common/lib/graphql-error";
import { formatWholeUnitsAgo } from "@/common/lib/format";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import type { RangePreset } from "@/features/metrics/lib/range";
import type { LogPanelFill } from "@/features/logs/hooks/use-log-panel-height";
import { LogPanelState } from "./log-panel-state";
import { LogTruncationNotice } from "./log-truncation-notice";
import { UpdatePlanLink } from "./update-plan-link";
import type { UseLogHistoryResult } from "../hooks/use-log-history";
import type { LogRangeBound } from "../hooks/use-log-retention";
import type { MostRecentLog } from "../hooks/use-most-recent-log";
import {
  emptyRangeWords,
  isPresetRange,
  type LogRange,
} from "../lib/log-range";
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
}

const DAY_SECONDS = 24 * 60 * 60;

/** Where an empty range before the plan's window says how long logs are
 *  kept: bex's logging docs, as Render's opens its logging docs' retention
 *  section. */
const LOG_RETENTION_DOCS_URL = "https://bex.co/docs/platform/logging";

/**
 * A log view with no lines to show: its search timed out, failed, matched
 * nothing, or found no logs at all. The service, datastore and deploy log
 * views all render it (w5/m125), each naming its own failed and empty copy.
 * A view whose panel fills the screen (the service Logs tab) passes its
 * `fillViewport`, and the state takes the panel's own box instead of a card.
 */
export function LogEmptyState(
  props: { fillViewport?: LogPanelFill } & (
    | { reason: "timeout" }
    | {
        reason: "failed";
        title: string;
        /** The failed read: its server refusal is shown, else generic copy. */
        error: unknown;
        /** Reads the history again; shown as Try again in the panel. */
        onRetry?: () => void;
        /** The live tail is still streaming: new lines will land here. */
        liveTailing?: boolean;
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
    case "timeout":
      // The search could not cover any of the range in the server's budget;
      // the same search would time out again (w4/m140).
      return fill !== undefined ? (
        <LogPanelState
          fillViewport={fill}
          role="alert"
          icon={Hourglass}
          title={t("logs.timeoutTitle")}
          body={t("logs.timeoutBody")}
        />
      ) : (
        <EmptyState
          role="alert"
          iconName="AlertCircle"
          title={t("logs.timeoutTitle")}
          description={t("logs.timeoutBody")}
        />
      );
    case "failed":
      return fill !== undefined ? (
        // What failed and what to do, then the server's own words, for
        // support; a read that never got an answer has none (w5/167).
        <LogPanelState
          fillViewport={fill}
          role="alert"
          icon={AlertCircle}
          tone="destructive"
          title={props.title}
          body={t(props.liveTailing ? "logs.errorBodyLive" : "logs.errorBody")}
          detail={relayableReason(props.error) || undefined}
          action={
            props.onRetry ? (
              <Button variant="outline" size="sm" onClick={props.onRetry}>
                <RefreshCcw className="size-3.5" aria-hidden="true" />
                {t("common.tryAgain")}
              </Button>
            ) : undefined
          }
        />
      ) : (
        <EmptyState
          role="alert"
          iconName="AlertCircle"
          title={props.title}
          description={mutationErrorMessage(
            props.error,
            t("common.loadErrorRetry"),
          )}
        />
      );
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
        <RangeEmptyState fillViewport={fill} {...ranged} />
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
 * below the longest window, and what to check. Render's longest window
 * suggests a log stream instead, which bex does not offer (ADR018 § Logs:
 * Log streams), so it says only how long logs are kept.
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
      : null;
    title = t("logs.retentionEmptyTitle", { count: days });
    body = (
      <>
        <span className="block">
          {t("logs.retentionEmptyBody", { count: days })}
          {upgrade ? <> {upgrade}</> : null}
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
 * that ended before the plan's window. There Render also suggests a log
 * stream, or a log stream or upgrading below its top plan; log streams are a
 * non-goal (ADR018 § Logs: Log streams), so bex suggests upgrading alone,
 * below the plan that keeps logs longest. Render's link opens its logging
 * docs' retention section; bex's opens its logging docs page.
 */
function RangeEmptyState({
  fillViewport,
  range,
  bound,
}: EmptyWindow & { fillViewport?: LogPanelFill }) {
  const { t } = useTranslations();
  const now = useNow();
  const words = emptyRangeWords(range, bound, now);
  const title = t("logs.rangeEmptyTitle");
  let body: ReactNode;
  if (words === "expired") {
    const docs = (
      <a
        href={LOG_RETENTION_DOCS_URL}
        target="_blank"
        rel="noopener noreferrer"
        className="underline underline-offset-2"
      >
        {t("logs.rangeEmptyExpiredLink")}
      </a>
    );
    const upgrade = bound?.upgradePlan
      ? withNodes(
          {
            link: (
              <UpdatePlanLink>
                {t("logs.rangeEmptyExpiredUpgradeLink")}
              </UpdatePlanLink>
            ),
          },
          (values) => t("logs.rangeEmptyExpiredUpgrade", values),
        )
      : null;
    body = (
      <>
        {withNodes({ link: docs }, (values) =>
          t("logs.rangeEmptyExpired", values),
        )}
        {upgrade ? <> {upgrade}</> : null}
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
