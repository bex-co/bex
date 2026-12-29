import { LogApiError, type LogLabel, type LogLine } from "./types";

/** How bex-api ends a build's stream when no build runs (ErrBuildNotRunning). */
const noBuildMessage = "no running build is available to follow";

export type SSEEvent =
  { type: "line"; line: LogLine } | { type: "error"; error: LogApiError };

// An event frame that cannot complete inside this budget is dropped with an
// error (codex round-9 #11): without the cap, a hostile or broken producer can
// stream an unterminated frame and grow the parser's pending buffer — and the
// transport's cumulative response body — without bound. The error routes the
// session through its reconnect path, which resumes from the newest buffered
// timestamp on a fresh connection.
export const maxPendingFrameBytes = 1024 * 1024;

function isLogLine(value: unknown): value is LogLine {
  if (typeof value !== "object" || value === null) return false;
  const line = value as Partial<LogLine>;
  return (
    typeof line.id === "string" &&
    typeof line.message === "string" &&
    typeof line.timestamp === "string" &&
    Array.isArray(line.labels) &&
    line.labels.every(
      (label: Partial<LogLabel> | null) =>
        typeof label?.name === "string" && typeof label.value === "string",
    )
  );
}

function parseLine(raw: string): SSEEvent {
  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    return {
      type: "error",
      error: new LogApiError("unknown", "The log stream sent invalid data."),
    };
  }
  if (!isLogLine(value)) {
    return {
      type: "error",
      error: new LogApiError("unknown", "The log stream sent an invalid line."),
    };
  }
  return { type: "line", line: value };
}

export class SSEParser {
  private pending = "";

  feed(chunk: string): SSEEvent[] {
    // Normalize after concatenating so a CRLF split across two network chunks
    // is still recognized as one line ending.
    this.pending = (this.pending + chunk).replace(/\r\n/g, "\n");
    const events: SSEEvent[] = [];
    for (;;) {
      const boundary = this.pending.indexOf("\n\n");
      const ended = boundary >= 0;
      if ((ended ? boundary : this.pending.length) > maxPendingFrameBytes) {
        this.pending = "";
        events.push({
          type: "error",
          error: new LogApiError(
            "unknown",
            "The log stream sent an oversized event frame.",
          ),
        });
        return events;
      }
      if (!ended) return events;
      const event = this.parseBlock(this.pending.slice(0, boundary));
      this.pending = this.pending.slice(boundary + 2);
      if (event) events.push(event);
    }
  }

  private parseBlock(block: string): SSEEvent | undefined {
    let eventName = "message";
    const data: string[] = [];
    for (const line of block.split("\n")) {
      if (line.startsWith(":")) continue;
      if (line.startsWith("event:")) eventName = line.slice(6).trim();
      if (line.startsWith("data:")) data.push(line.slice(5).trimStart());
    }
    if (data.length === 0) return undefined;
    const payload = data.join("\n");
    if (eventName === "error") {
      let message = payload;
      try {
        const decoded: unknown = JSON.parse(payload);
        if (typeof decoded === "string") message = decoded;
      } catch {
        // The server's terminal SSE error is normally a JSON string, but retain
        // a plain-text message so an upstream proxy cannot hide the failure.
      }
      return {
        type: "error",
        error:
          message === noBuildMessage
            ? new LogApiError("no_build", message)
            : classifyLogError(400, message),
      };
    }
    return parseLine(payload);
  }
}

/** `id`: what bex-api calls the refusal, in the body of its answer. */
export function classifyLogError(
  status: number,
  message: string,
  id?: unknown,
): LogApiError {
  const lower = message.toLowerCase();
  if (
    lower.includes("durable log store") ||
    lower.includes("structured log filters require")
  ) {
    return new LogApiError("store_unavailable", message, status);
  }
  if (status === 400) return new LogApiError("invalid_filter", message, status);
  if (status === 401) return new LogApiError("unauthorized", message, status);
  if (status === 403) return new LogApiError("forbidden", message, status);
  // bex-api's own word for it: a 404 of a proxy in front of it passes.
  if (status === 404 && id === "not_found")
    return new LogApiError("not_found", message, status);
  if (status === 503) return new LogApiError("unavailable", message, status);
  if (status === 0) return new LogApiError("network", message, status);
  return new LogApiError("unknown", message, status);
}
