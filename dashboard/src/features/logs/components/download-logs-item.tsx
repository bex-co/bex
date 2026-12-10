import { useId, type ReactNode } from "react";
import { Check, Download, Loader2, X } from "lucide-react";
import { DropdownMenuItem } from "@/common/components/ui/dropdown-menu";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";
import type { LogDownload, LogDownloadState } from "../hooks/use-download-logs";

const TITLE_KEYS = {
  idle: "logs.downloadLogs",
  downloading: "logs.downloadLogs",
  downloaded: "logs.downloadedLogs",
  empty: "logs.downloadEmpty",
  failed: "logs.downloadFailedItem",
} as const satisfies Record<LogDownloadState, string>;

const STATE_ICONS = {
  idle: null,
  downloading: <Loader2 className="ml-auto animate-spin" aria-hidden />,
  downloaded: <Check className="ml-auto" aria-hidden />,
  empty: <X className="ml-auto" aria-hidden />,
  failed: <X className="ml-auto" aria-hidden />,
} satisfies Record<LogDownloadState, ReactNode>;

/**
 * Options ▸ Download logs (w4/m885), Render's item under Copy logs: it stays
 * open while the file is read, so its title says how it went (Downloaded
 * logs, No logs to download, Failed to download) for two seconds. Past the
 * plan's window it is disabled with Render's "Logs expire after N days".
 */
export function DownloadLogsItem({ download }: { download: LogDownload }) {
  const { t } = useTranslations();
  const reasonId = useId();
  const { state, expiredAfterDays } = download;
  if (expiredAfterDays !== null) {
    const reason = t("logs.downloadExpired", { count: expiredAfterDays });
    // A disabled item takes no pointer events, so its reason hangs on a
    // wrapper, as LogRowMenu's does.
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <div>
            <DropdownMenuItem disabled aria-describedby={reasonId}>
              <Download />
              {t("logs.downloadLogs")}
            </DropdownMenuItem>
            <span id={reasonId} className="sr-only">
              {reason}
            </span>
          </div>
        </TooltipTrigger>
        <TooltipContent className="max-w-64">{reason}</TooltipContent>
      </Tooltip>
    );
  }
  return (
    <DropdownMenuItem
      disabled={state === "downloading"}
      onSelect={(event) => {
        // The menu stays open, so the item can say how the download went.
        event.preventDefault();
        download.download();
      }}
    >
      <Download />
      {t(TITLE_KEYS[state])}
      {STATE_ICONS[state]}
    </DropdownMenuItem>
  );
}
