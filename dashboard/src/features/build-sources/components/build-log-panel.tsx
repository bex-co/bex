import { useState } from "react";
import { WifiOff } from "lucide-react";
import { EmptyState } from "@/common/components/empty-state";
import { DropdownMenuCheckboxItem } from "@/common/components/ui/dropdown-menu";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  DEPLOY_LOG_TOOLBAR_CLASS,
  DEPLOY_LOG_TOOLBAR_END_CLASS,
} from "@/features/deploys/components/deploy-page-layout";
import {
  LogEmptyState,
  RunLogEmptyState,
} from "@/features/logs/components/log-empty-state";
import { LogOptionsMenu } from "@/features/logs/components/log-explorer";
import { MaximizeButton } from "@/common/components/maximize-button";
import { LogLineList } from "@/features/logs/components/log-line-list";
import { LogSearchBox } from "@/features/logs/components/log-search-box";
import { LogPanelSkeleton } from "@/features/logs/components/log-panel-skeleton";
import { LogThemeFrame } from "@/features/logs/components/log-theme-frame";
import { LogTruncationNotice } from "@/features/logs/components/log-truncation-notice";
import type { EventSourceFactory } from "@/features/logs/hooks/use-live-logs";
import { useLogExplorer } from "@/features/logs/hooks/use-log-explorer";
import { useLogLineSearch } from "@/features/logs/hooks/use-log-line-search";
import { useDownloadLogs } from "@/features/logs/hooks/use-download-logs";
import type { LogDownloadTarget } from "@/features/logs/lib/log-download";
import { searchFields } from "@/features/logs/lib/log-search-operators";
import { useBuildLogs } from "@/features/build-sources/hooks/use-build-logs";
import { streamDisconnectedText } from "@/features/logs/lib/tail-refusal";

// Render's Build Source build drawer mounts the log explorer with the one
// `build` type and `shouldDisplayInstanceId: false` (`ArtifactDrawer-*.js`),
// so its search box's Add a filter offers `level:` alone (`log-filters-*.js`,
// w4/834).
const SEARCH_FIELDS = searchFields(false, { instances: false });

export interface BuildLogPanelProps {
  buildSourceId: string;
  buildId: string;
  title?: string;
  startTime: string | undefined;
  endTime: string | undefined;
  startedAt?: string;
  followBuild: boolean;
  createEventSource?: EventSourceFactory;
  /** What Options ▸ Download logs saves: the build's window, as Render's
   *  build drawer does (w4/m885). Omitted => no item. */
  download?: LogDownloadTarget;
}

/**
 * Historical + live SSE build-log viewer scoped strictly to a Build Source
 * (`resource=bds-…`) and build (`build=[bld-…]`, `w2/m611`, `w2/m614/t004`).
 * Its search is Render's box, as a deploy's log is (w4/834): Add a filter,
 * the `level:` chip and the text, with Render's wildcards and regular
 * expressions, filter history and the live feed on the server.
 */
export function BuildLogPanel({
  buildSourceId,
  buildId,
  title,
  startTime,
  endTime,
  startedAt,
  followBuild,
  createEventSource,
  download: downloadTarget,
}: BuildLogPanelProps) {
  const { t } = useTranslations();
  const hydrated = useIsHydrated();
  const [wrap, setWrap] = useState(true);
  const [showTimestamps, setShowTimestamps] = useState(true);
  const { explorer, attachList, attachSearch } = useLogExplorer();
  const { maximized } = explorer;
  const download = useDownloadLogs(downloadTarget);

  const search = useLogLineSearch(SEARCH_FIELDS);
  const {
    lines,
    loading,
    error,
    buildStoreUnavailable,
    buildLiveStatus,
    buildLiveRefusal,
    hasMore,
    loadingOlder,
    loadOlder,
  } = useBuildLogs({
    buildSourceId,
    buildId,
    startTime,
    endTime,
    followBuild,
    createEventSource,
    filters: search.filters,
  });

  let body;
  if (error) {
    body = <LogEmptyState reason="failed" error={error} />;
  } else if ((loading || startTime === undefined) && lines.length === 0) {
    body = <LogPanelSkeleton fillViewport="flush" />;
  } else if (buildStoreUnavailable && lines.length === 0) {
    body = (
      <EmptyState
        iconName="DatabaseZap"
        title={t("deploys.buildLogsStoreUnavailable")}
        description={t("deploys.buildLogsStoreUnavailableBody")}
      />
    );
  } else if (lines.length === 0 && hasMore) {
    body = null;
  } else if (lines.length === 0) {
    body = (
      <RunLogEmptyState
        resource={buildSourceId}
        endTime={endTime}
        filtered={search.narrowed}
      />
    );
  } else {
    body = (
      <LogLineList
        lines={lines}
        wrap={wrap}
        showTimestamps={showTimestamps}
        order={explorer.order}
        display={explorer.display}
        handleRef={attachList}
        fill={maximized}
        fillViewport="flush"
        ended={endTime !== undefined}
        hasMore={hasMore}
        loadingOlder={loadingOlder}
        onLoadOlder={loadOlder}
        startedAt={startedAt}
        // A build's one log type: Render leaves a line's time blank in the
        // second before's.
        omitRepeatedTimes
      />
    );
  }

  return (
    <LogThemeFrame
      className="space-y-3"
      maximized={maximized}
      data-region="build-logs"
    >
      {maximized && title ? (
        <p className="truncate text-sm font-medium">{title}</p>
      ) : null}
      <div className={DEPLOY_LOG_TOOLBAR_CLASS}>
        <LogSearchBox
          key={JSON.stringify([buildSourceId, buildId])}
          {...search.box(lines)}
          inputRef={attachSearch}
          // Uneditable until handlers attach: text typed into the server
          // HTML is wiped by hydration (w4/m219).
          disabled={!hydrated}
          placeholder={t("logs.searchPlaceholder")}
          className="min-w-0"
          heightClassName="min-h-9"
        />
        {followBuild && buildLiveStatus === "error" ? (
          <span className="text-muted-foreground flex items-center gap-1 text-xs">
            <WifiOff className="h-3.5 w-3.5" aria-hidden="true" />
            {streamDisconnectedText(buildLiveRefusal, t)}
          </span>
        ) : null}
        <div className={DEPLOY_LOG_TOOLBAR_END_CLASS}>
          <LogOptionsMenu
            explorer={explorer}
            canCopy={lines.length > 0}
            download={download}
            triggerClassName="size-9"
          >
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
          className="text-muted-foreground rounded-md border border-dashed px-3 py-2 text-xs"
        >
          <span className="text-foreground font-medium">
            {t("deploys.buildLogsStoreUnavailable")}.
          </span>{" "}
          {t("deploys.buildLogsStoreUnavailableBody")}
        </div>
      ) : null}

      {hasMore ? (
        <LogTruncationNotice
          loadingOlder={loadingOlder}
          onLoadOlder={loadOlder}
          partial={lines.length === 0}
        />
      ) : null}

      {body}
    </LogThemeFrame>
  );
}
