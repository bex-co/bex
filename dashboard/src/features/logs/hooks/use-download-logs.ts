import { useCallback, useEffect, useRef, useState } from "react";
import { useApolloClient } from "@apollo/client/react";
import { toast } from "sonner";
import { useNow } from "@/common/hooks/use-now";
import { useTranslations } from "@/common/hooks/use-translations";
import { LANGUAGE_TAGS } from "@/i18n/config";
import { dashboardLanguage } from "@/common/lib/format/language";
import { downloadTextFile } from "@/common/lib/download-file";
import { LogsDocument } from "@/graphql/definitions";
import { toLogLine } from "../lib/map";
import {
  LOG_DOWNLOAD_MAX_LINES,
  LOG_DOWNLOAD_PAGE_SIZE,
  logDownloadText,
  logsExpired,
  readLogsForward,
  retainedStart,
  type LogDownloadTarget,
} from "../lib/log-download";
import { useLogRetention } from "./use-log-retention";

/** Render's four item states, and `downloading` while it reads. */
export type LogDownloadState =
  "idle" | "downloading" | "downloaded" | "empty" | "failed";

export interface LogDownload {
  state: LogDownloadState;
  /** The plan's days when they no longer reach the window: the item is
   *  then disabled with "Logs expire after N days". */
  expiredAfterDays: number | null;
  download: () => void;
}

/** How long a finished download's state shows before the item reads
 *  Download logs again (Render's 2 seconds). */
const STATE_MS = 2000;

/**
 * Render's Download logs (w4/m885, its useDownloadLogs-*.js): reads the
 * target's window oldest first through bex-api's `logs`, 1,000 lines a page
 * as Render's does (w4/820), and saves it as a `.log` file. No line reads
 * `empty`, and a failed read `failed` with Render's toast; over 200,000
 * lines the first 200,000 are saved with Render's warning. The window's
 * start is floored at the plan's days, and a window the plan no longer keeps
 * is not read at all. Leaving the page abandons a download in flight.
 * Undefined without a target.
 */
export function useDownloadLogs(
  target: LogDownloadTarget | undefined,
): LogDownload | undefined {
  const { t, i18n } = useTranslations();
  const client = useApolloClient();
  const days = useLogRetention(target?.retentionResource ?? "")?.days;
  const now = useNow();
  const [state, setState] = useState<LogDownloadState>("idle");
  const inFlight = useRef<AbortController | null>(null);
  useEffect(() => () => inFlight.current?.abort(), []);
  useEffect(() => {
    if (state === "idle" || state === "downloading") return;
    const timer = setTimeout(() => setState("idle"), STATE_MS);
    return () => clearTimeout(timer);
  }, [state]);

  const expiredAfterDays =
    target && days !== undefined && logsExpired(target.end, days, now)
      ? days
      : null;

  const download = useCallback(async () => {
    if (!target || inFlight.current) return;
    const at = Date.now();
    if (days !== undefined && logsExpired(target.end, days, at)) return;
    const controller = new AbortController();
    inFlight.current = controller;
    setState("downloading");
    const start = retainedStart(target.start, days, at);
    try {
      const { lines, truncated } = await readLogsForward(
        target.legs.map(({ end, ...leg }) => ({
          start,
          read: async (startTime: string) => {
            const { data } = await client.query({
              query: LogsDocument,
              variables: {
                ...leg,
                startTime,
                endTime: end ?? target.end,
                limit: LOG_DOWNLOAD_PAGE_SIZE,
                direction: "forward",
              },
              fetchPolicy: "no-cache",
              context: { fetchOptions: { signal: controller.signal } },
            });
            const page = data?.logs;
            if (!page) throw new Error("logs read returned no page");
            return {
              lines: page.logs.flatMap((entry) =>
                entry ? [toLogLine(entry)] : [],
              ),
              hasMore: page.hasMore,
              nextStartTime: page.nextStartTime,
            };
          },
        })),
      );
      if (controller.signal.aborted) return;
      if (lines.length === 0) {
        setState("empty");
        return;
      }
      downloadTextFile(target.fileName, logDownloadText(lines));
      setState("downloaded");
      if (truncated) {
        toast.warning(
          t("logs.downloadTruncated", {
            lines: LOG_DOWNLOAD_MAX_LINES.toLocaleString(
              LANGUAGE_TAGS[dashboardLanguage(i18n.language)],
            ),
          }),
        );
      }
    } catch {
      if (controller.signal.aborted) return;
      setState("failed");
      toast.error(t("logs.downloadFailed"));
    } finally {
      if (inFlight.current === controller) inFlight.current = null;
    }
  }, [target, days, client, t, i18n]);

  const startDownload = useCallback(() => void download(), [download]);
  if (!target) return undefined;
  return { state, expiredAfterDays, download: startDownload };
}
