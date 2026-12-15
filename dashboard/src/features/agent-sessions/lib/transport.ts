import type { ChatTransport, UIMessage, UIMessageChunk } from "ai";
import {
  EventSourceParserStream,
  type EventSourceMessage,
} from "eventsource-parser/stream";
import { parseTranscriptChunk } from "./transcript-chunk";
import { config } from "@/config/config";

// The chat transport for the agent-session conversation column (ADR047 D9 +
// w3/m43). It connects the column to the same-origin stream endpoint
// `api.bex.co/v1/agent-sessions/{id}/stream` — GET replays the durable
// transcript then live-tails (terminal sessions: replay + `[DONE]`), POST
// submits a live prompt turn — and authenticates every connection with a
// short-lived attach ticket carried in the `X-Bex-Agent-Ticket` header.
//
// The 90s ticket TTL makes a fresh mint mandatory per connection: each send
// (POST) and each reconnect (GET) mints exactly one ticket (each mint is a real
// `attach` mutation). The ticket rides a header, never the URL (web-shell
// precedent, D3 invariant #2). Cookies are irrelevant on this path —
// `credentials: "omit"` — the ticket is the sole credential.
//
// A conversation column holds at most one open GET (w6/171). The gateway counts
// each open stream against the person's concurrent sessions
// (`BEX_SSH_MAX_SESSIONS_PER_IDENTITY`, shared with SSH and the web shell), and
// a live splice ends only when the client hangs up or at the 4-hour cap. The
// SDK's own reconnect passes no abort signal, so a stream it opened stayed open
// after an in-place re-attach replaced it, or after the column unmounted. The
// reconnect here ends the stream it replaces before it mints, and `close()` ends
// the last one.
//
// `[DONE]` ends a stream only once its turn has settled (ADR047 D9, w3/m406);
// a stream the gateway closes without it was cut before that, and the column
// attaches again. Preserve the SSE event ID beside the validated chunk until
// the consumer has applied it. Never advance from an incomplete frame.

/** The header the m43 gateway attach listener verifies the attach ticket in. */
export const AGENT_TICKET_HEADER = "X-Bex-Agent-Ticket";

/** A freshly minted attach ticket (t001's attach/resume/steer mint verbs). */
export interface MintedTicket {
  ticket: string;
  /**
   * The mint's server-authoritative phase-1 SSE stream URL, if the backend has
   * BEX_API_PUBLIC_URL configured (w10/m9 t003, w3/013) — else the
   * config-derived one below. NOT the same as the mint's `url` field, which is
   * the phase-2 raw-ACP WebSocket gateway origin and is never a stream
   * endpoint; do not read `url` for this purpose.
   */
  streamUrl?: string | null;
}

export interface AgentSessionTransportOptions {
  sessionId: string;
  /**
   * Mints a fresh 90s attach ticket. Wired to t001's `attach` mutation in the
   * component; injected as a spy in tests. Called once per connection (send or
   * reconnect) so a stale ticket is never reused.
   */
  mintTicket: () => Promise<MintedTicket>;
  /** Override the endpoint (tests / a mint-advertised URL); else config-derived. */
  api?: string;
  /** Injectable fetch — the default transport uses `globalThis.fetch`. */
  fetch?: typeof globalThis.fetch;
}

/**
 * The same-origin m43 stream endpoint for a session. Same origin as bex-api's
 * REST/SSE surface (`config.apiBaseUrl`), so there is no second origin in
 * dashboard config and no CORS to configure on the dashboard side.
 */
export function agentSessionStreamUrl(sessionId: string): string {
  return `${config.agentStreamBaseUrl}/v1/agent-sessions/${encodeURIComponent(sessionId)}/stream`;
}

type StreamTransport = ChatTransport<UIMessage>;

/** The conversation only needs the SDK's wire protocol and types. */
export class AgentSessionTransport implements StreamTransport {
  readonly #api: string;
  readonly #fetch: typeof globalThis.fetch;
  readonly #mint: AgentSessionTransportOptions["mintTicket"];
  #live: AbortController | undefined;
  #cut = false;
  #done = false;
  #session?: string;
  #lastEventID?: string;

  get completedCleanly() {
    return this.#done;
  }

  constructor(options: AgentSessionTransportOptions) {
    this.#api = options.api ?? agentSessionStreamUrl(options.sessionId);
    this.#fetch = options.fetch ?? globalThis.fetch.bind(globalThis);
    this.#mint = options.mintTicket;
  }

  async sendMessages(options: Parameters<StreamTransport["sendMessages"]>[0]) {
    const { chatId, messages, trigger, messageId, abortSignal, body } = options;
    const headers = new Headers(options.headers);
    headers.set("Content-Type", "application/json");
    headers.set(AGENT_TICKET_HEADER, (await this.#mint()).ticket);
    const response = await this.#fetch(this.#api, {
      method: "POST",
      credentials: "omit",
      signal: abortSignal,
      headers,
      body: JSON.stringify({
        ...body,
        id: chatId,
        messages,
        trigger,
        messageId,
      }),
    });
    return this.#read(response);
  }

  /**
   * GET the session's stream (replay, then the live tail), after ending the
   * stream this transport opened before. One replaced before it connected
   * resolves to `null`, the SDK's "nothing to resume", never to an error.
   */
  async reconnectToStream(
    options: Parameters<StreamTransport["reconnectToStream"]>[0] & {
      resumeFrom?: string | null;
    },
  ): Promise<ReadableStream<TranscriptChunk> | null> {
    this.close();
    this.#cut = false;
    this.#done = false;
    if (this.#session !== options.chatId) this.#lastEventID = undefined;
    else if (options.resumeFrom !== undefined)
      this.#lastEventID = options.resumeFrom ?? undefined;
    this.#session = options.chatId;
    const cursor = this.#lastEventID;
    const live = new AbortController();
    this.#live = live;
    try {
      const response = await this.#fetch(this.#api, {
        method: "GET",
        headers: {
          [AGENT_TICKET_HEADER]: (await this.#mint()).ticket,
          ...(cursor && { "Last-Event-ID": cursor }),
        },
        credentials: "omit",
        signal: live.signal,
      });
      if (response.status === 204) return null;
      return await this.#read(response, live);
    } catch (err) {
      if (live.signal.aborted) return null;
      throw err;
    }
  }

  // Only a reconnect can advance the replay cursor or mark a stream cut.
  async #read(response: Response, live?: AbortController) {
    if (!response.ok) throw new Error(await response.text());
    if (!response.body) throw new Error("The response body is empty.");
    let done = false;
    let partial = false;
    return response.body
      .pipeThrough(new TextDecoderStream())
      .pipeThrough(
        new EventSourceParserStream({
          onComment: (value) => {
            if (value === "replay-partial") partial = true;
          },
        }),
      )
      .pipeThrough(
        new TransformStream<EventSourceMessage, TranscriptChunk>({
          transform: ({ id, data }, controller) => {
            done = data === "[DONE]";
            if (done) return;
            const parsed: TranscriptChunk = parseTranscriptChunk(data);
            // The SSE id is the only source of durable replay boundaries.
            if ("eventID" in parsed) delete parsed.eventID;
            const eventID = live && validCursor(id) ? id : undefined;
            if (
              live &&
              this.#live === live &&
              (eventID || parsed.type === "start")
            )
              this.#lastEventID = eventID;
            controller.enqueue(eventID ? { ...parsed, eventID } : parsed);
          },
          flush: () => {
            if (!live || this.#live !== live) return;
            this.#cut = !done;
            this.#done = done && !partial;
          },
        }),
      );
  }

  /**
   * Whether the last stream this transport opened closed without `[DONE]`: cut
   * before its turn settled. False while it is open, and for one that ended
   * with `[DONE]`, failed or was replaced.
   */
  get endedWithoutDone(): boolean {
    return this.#cut;
  }

  /** Ends the open stream, if any. The column calls it when it unmounts. */
  close(): void {
    this.#live?.abort();
    this.#live = undefined;
  }
}

export type TranscriptChunk = UIMessageChunk & { eventID?: string };

function validCursor(id?: string): boolean {
  if (!id || id.length > 29) return false;
  const match =
    /^(?:t:([1-9]\d{0,9})|p:([1-9]\d{0,9}):(0|[1-9]\d{0,15}))$/.exec(id);
  return (
    !!match &&
    Number(match[1] ?? match[2]) <= 2147483647 &&
    (!match[3] || Number.isSafeInteger(Number(match[3])))
  );
}

/**
 * Builds the transport for a session. Kept as a plain factory (no React) so it
 * is unit-testable with an injected `fetch` and `mintTicket`, and so the
 * component can construct it lazily on the client only.
 */
export function createAgentSessionTransport(
  options: AgentSessionTransportOptions,
): AgentSessionTransport {
  return new AgentSessionTransport(options);
}
