export type LogType = "app" | "request" | "build" | "predeploy";

export type LogTextMode = "raw" | "display";

export type LogLabel = {
  name: string;
  value: string;
};

export type LogLine = {
  id: string;
  message: string;
  timestamp: string;
  labels: LogLabel[];
};

export type LogFilters = {
  resource: string;
  types?: LogType[];
  text?: string;
  textMode?: LogTextMode;
  startTime?: string;
  endTime?: string;
  limit?: number;
  direction?: "backward" | "forward";
  level?: string[];
  instance?: string[];
  host?: string[];
  statusCode?: string[];
  method?: string[];
  path?: string[];
};

export type LogTailFilters = LogFilters & {
  /** History holds the request lines before this time: the stream leaves them
   * out, also when it starts earlier. */
  requestsFrom?: string;
};

export type LogHistoryPage = {
  hasMore: boolean;
  nextStartTime: string;
  nextEndTime: string;
  logs: LogLine[];
};

export type LogFailureCode =
  | "unauthorized"
  | "forbidden"
  | "not_found"
  | "store_unavailable"
  | "unavailable"
  | "invalid_filter"
  | "network"
  | "no_build"
  | "unknown";

export class LogApiError extends Error {
  constructor(
    readonly code: LogFailureCode,
    message: string,
    readonly status?: number,
  ) {
    super(message);
    this.name = "LogApiError";
  }
}

export type LogTailCallbacks = {
  onLine: (line: LogLine) => void;
  onError: (error: LogApiError) => void;
  onClose: () => void;
};

export type LogTailConnection = {
  close: () => void;
};

export interface LogTransport {
  history(filters: LogFilters, signal: AbortSignal): Promise<LogHistoryPage>;
  subscribe(
    filters: LogTailFilters,
    callbacks: LogTailCallbacks,
    signal: AbortSignal,
  ): Promise<LogTailConnection>;
}
