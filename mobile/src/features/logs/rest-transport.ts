import { buildLogQuery, buildTailQuery } from "./query";
import { assertCurrentAccess } from "../../common/apollo/access-link";
import { LostConnectionError, request } from "../../common/request";
import { withinTimeLimit } from "../../common/time-limit";
import { classifyLogError, SSEParser } from "./sse-parser";
import type {
  LogFilters,
  LogHistoryPage,
  LogTailCallbacks,
  LogTailConnection,
  LogTailFilters,
  LogTransport,
} from "./types";
import { LogApiError } from "./types";

/** React Native's AbortSignal has no `throwIfAborted`; calling it failed every
 * log read before a request was sent. */
function throwIfAborted(signal: AbortSignal): void {
  if (signal.aborted) {
    throw Object.assign(new Error("log request canceled"), {
      name: "AbortError",
    });
  }
}

export type LogCredentials = {
  getAccessToken: () => Promise<string>;
  forceRefresh: () => Promise<unknown>;
};

type FetchLike = typeof fetch;

/** What an answer that is not a 2xx says went wrong. */
function refusal(status: number, body: unknown, fallback: string): LogApiError {
  const { message, error, id } = (
    typeof body === "object" && body !== null ? body : {}
  ) as { message?: unknown; error?: unknown; id?: unknown };
  const said = [message, error].find((text) => typeof text === "string");
  return classifyLogError(status, said ?? fallback, id);
}

// Cumulative byte budget for one live-tail XHR (codex round-9 #11): React
// Native's XHR keeps every received byte in responseText for the lifetime of
// the request, so a long-lived high-volume stream grows the JS heap until the
// process dies — the visible LogBuffer cap cannot release it. When the budget
// trips, the connection recycles through the session's existing reconnect
// path, which resumes from the newest buffered timestamp on a fresh XHR (the
// old one, and its responseText, become garbage).
export const defaultMaxStreamBytes = 32 * 1024 * 1024;

// A search reads the log store for up to 18 s, and bex-api answers every REST
// request within 28 s. The live stream has no limit: it may stay silent.
const HISTORY_LIMIT_MS = 30_000;

export class RestLogTransport implements LogTransport {
  constructor(
    private readonly apiOrigin: string,
    private readonly ownerId: string,
    private readonly credentials: LogCredentials,
    private readonly fetchImpl: FetchLike = request,
    private readonly maxStreamBytes: number = defaultMaxStreamBytes,
  ) {}

  async history(
    filters: LogFilters,
    signal: AbortSignal,
  ): Promise<LogHistoryPage> {
    try {
      return await withinTimeLimit(
        (limited) => this.readHistory(filters, limited),
        { signal, limitMs: HISTORY_LIMIT_MS },
      );
    } catch (error) {
      if (error instanceof LostConnectionError)
        throw new LogApiError("network", error.message);
      throw error;
    }
  }

  private async readHistory(
    filters: LogFilters,
    signal: AbortSignal,
  ): Promise<LogHistoryPage> {
    let response: Response;
    try {
      response = await this.fetchHistory(filters, signal);
    } catch (error) {
      if (signal.aborted) throw error;
      throw new LogApiError(
        "network",
        error instanceof Error ? error.message : "Log history disconnected.",
      );
    }
    if (response.status === 401) {
      await this.credentials.forceRefresh();
      try {
        response = await this.fetchHistory(filters, signal);
      } catch (error) {
        if (signal.aborted) throw error;
        throw new LogApiError(
          "network",
          error instanceof Error ? error.message : "Log history disconnected.",
        );
      }
    }
    let body: unknown;
    try {
      body = await response.json();
    } catch (error) {
      if (error instanceof LostConnectionError) throw error;
      body = undefined;
    }
    if (!response.ok) {
      throw refusal(
        response.status,
        body,
        `Log history failed (${response.status}).`,
      );
    }
    return body as LogHistoryPage;
  }

  private async fetchHistory(
    filters: LogFilters,
    signal: AbortSignal,
  ): Promise<Response> {
    const accessToken = await this.credentials.getAccessToken();
    throwIfAborted(signal);
    assertCurrentAccess("can_view_logs");
    return this.fetchImpl(
      `${this.apiOrigin}/v1/logs?${buildLogQuery(filters, this.ownerId)}`,
      {
        method: "GET",
        headers: { Authorization: `Bearer ${accessToken}` },
        signal,
      },
    );
  }

  async subscribe(
    filters: LogTailFilters,
    callbacks: LogTailCallbacks,
    signal: AbortSignal,
  ): Promise<LogTailConnection> {
    const accessToken = await this.credentials.getAccessToken();
    throwIfAborted(signal);
    assertCurrentAccess("can_view_logs");
    let refreshing = false;
    return openXHRStream(
      `${this.apiOrigin}/v1/logs/subscribe?${buildTailQuery(filters, this.ownerId)}`,
      accessToken,
      {
        ...callbacks,
        onError: (error) => {
          if (error.code !== "unauthorized" || refreshing || signal.aborted) {
            callbacks.onError(error);
            return;
          }
          refreshing = true;
          void this.credentials.forceRefresh().then(
            () =>
              callbacks.onError(
                new LogApiError("network", "Log credentials refreshed."),
              ),
            () => callbacks.onError(error),
          );
        },
      },
      signal,
      this.maxStreamBytes,
    );
  }
}

function openXHRStream(
  url: string,
  accessToken: string,
  callbacks: LogTailCallbacks,
  signal: AbortSignal,
  maxStreamBytes: number = defaultMaxStreamBytes,
): LogTailConnection {
  const xhr = new XMLHttpRequest();
  const parser = new SSEParser();
  let consumed = 0;
  let terminal = false;

  // Also after the stream has ended: React Native keeps responseText until
  // abort(), and the signal outlives every stream the session reconnects.
  const close = () => {
    terminal = true;
    signal.removeEventListener("abort", close);
    xhr.abort();
  };
  signal.addEventListener("abort", close, { once: true });
  xhr.open("GET", url, true);
  xhr.setRequestHeader("Accept", "text/event-stream");
  xhr.setRequestHeader("Authorization", `Bearer ${accessToken}`);
  xhr.onprogress = () => {
    if (terminal) return;
    // codex round-9 #11: responseText is cumulative and cannot be released
    // while the request lives; past the budget, recycle the connection instead
    // of growing the heap. The emitted error is a normal network-class error,
    // so the session reconnects and resumes from the newest buffered line.
    if (maxStreamBytes > 0 && xhr.responseText.length > maxStreamBytes) {
      close();
      callbacks.onError(
        new LogApiError("network", "Log stream byte budget reached."),
      );
      return;
    }
    const chunk = xhr.responseText.slice(consumed);
    consumed = xhr.responseText.length;
    for (const event of parser.feed(chunk)) {
      // An error, or a callback, may have ended the stream before this event.
      if (terminal) return;
      if (event.type === "line") callbacks.onLine(event.line);
      else {
        close();
        callbacks.onError(event.error);
      }
    }
  };
  xhr.onerror = () => {
    if (!terminal)
      callbacks.onError(classifyLogError(0, "Log stream disconnected."));
  };
  xhr.onload = () => {
    if (terminal) return;
    terminal = true;
    if (xhr.status < 200 || xhr.status >= 300) {
      callbacks.onError(refusalFromText(xhr.status, xhr.responseText));
    } else {
      callbacks.onClose();
    }
  };
  xhr.send();
  return { close };
}

function refusalFromText(status: number, text: string): LogApiError {
  const fallback = `Log stream failed (${status}).`;
  try {
    return refusal(status, JSON.parse(text), fallback);
  } catch {
    return classifyLogError(status, text || fallback);
  }
}
