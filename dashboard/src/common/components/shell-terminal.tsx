import {
  type ReactNode,
  useCallback,
  useEffect,
  useEffectEvent,
  useRef,
  useState,
} from "react";
import type { Terminal as XTerminal } from "@xterm/xterm";
import type { FitAddon } from "@xterm/addon-fit";
import {
  CircleAlert,
  Info,
  LoaderCircle,
  RotateCw,
  TriangleAlert,
} from "lucide-react";
import "@xterm/xterm/css/xterm.css";
import { ShellFrame, STATUS_LINE_CLASS } from "@/common/components/shell-frame";
import { Button } from "@/common/components/ui/button";
import {
  type Translate,
  useTranslations,
} from "@/common/hooks/use-translations";
import { formatDuration } from "@/common/lib/format";
import {
  endsSession,
  NO_SHELL,
  RECONNECT_TRIES,
  reconnectDelay,
  type ShellClose,
  START_FAILED,
} from "@/common/lib/shell-reconnect";
import { cn } from "@/common/lib/utils/utils.ts";

type Status =
  "connecting" | "starting" | "connected" | "closed" | "ended" | "error";

type CopyKey = Parameters<Translate>[0];

/** A minted Web Shell ticket: what the gateway WebSocket is opened with. */
export interface ShellTicket {
  /** The signed exec ticket to present to the gateway WebSocket. */
  ticket: string;
  /** The browser-reachable gateway WebSocket origin (e.g. wss://ssh.bex.co/shell). */
  url: string;
  /** The target is starting, and the gateway opens the shell once it is up. */
  starting?: boolean;
}

/**
 * The words a terminal uses, as catalog keys, so each surface keeps its own:
 * a service's Shell page speaks of instances, an agent session's Terminal of
 * its sandbox. `endReasons` names each reason the gateway ends a session or a
 * wait with (w4/m352, w10/m615); a reason missing there falls back to the
 * gateway's own sentence, so a newer gateway never shows a blank end.
 */
export interface ShellTerminalCopy {
  connecting: CopyKey;
  connected: CopyKey;
  closed: CopyKey;
  errorStatus: CopyKey;
  ended: CopyKey;
  reconnect: CopyKey;
  errorGeneric: CopyKey;
  endReasons: Record<string, CopyKey>;
  /** Only a target that can be starting needs these (w10/m615). */
  starting?: CopyKey;
  startingDetail?: CopyKey;
  /** Takes `{elapsed}`. */
  stillStarting?: CopyKey;
}

/** A gateway → browser control frame (the gateway's `serverControl`). */
interface ControlFrame {
  type?: string;
  code?: number;
  message?: string;
  reason?: string;
  elapsed?: number;
}

function parseControl(raw: string): ControlFrame | null {
  try {
    return JSON.parse(raw) as ControlFrame;
  } catch {
    return null;
  }
}

/**
 * Imports xterm.js and returns what opens a terminal in a container. xterm.js
 * touches `window`/`document`, so it is imported and instantiated only inside
 * a client-side effect, never during SSR.
 */
async function loadTerminal(): Promise<
  (container: HTMLElement) => { term: XTerminal; fit: FitAddon }
> {
  const [{ Terminal }, { FitAddon }] = await Promise.all([
    import("@xterm/xterm"),
    import("@xterm/addon-fit"),
  ]);
  return (container) => {
    const term = new Terminal({
      cursorBlink: true,
      fontSize: 13,
      fontFamily:
        "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace",
      theme: { background: "#0a0a0a", foreground: "#e5e5e5" },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(container);
    fit.fit();
    return { term, fit };
  };
}

/**
 * Opens the gateway WebSocket for a ticket. The ticket rides a
 * Sec-WebSocket-Protocol entry, never the URL — the request line lands in the
 * edge proxy's access log, headers don't (w1/042 L8). The gateway selects the
 * bare "bex.shell" marker, so the credential isn't echoed in the handshake
 * response either.
 */
function openShellSocket(ticket: ShellTicket): WebSocket {
  const ws = new WebSocket(ticket.url, [
    "bex.shell",
    `bex.ticket.${ticket.ticket}`,
  ]);
  ws.binaryType = "arraybuffer";
  return ws;
}

const encoder = new TextEncoder();

/**
 * The Browser Web Shell terminal (w2/m55, docs/ADR035-ssh.md § Browser Web
 * Shell) of an agent session's Terminal (w10/m615). It mints a short-lived
 * exec ticket from bex-api, opens the isolated gateway's WebSocket with it,
 * and streams an interactive TTY through xterm.js. No SSH private key or
 * Kubernetes credential touches the browser — the ticket is the only
 * capability, and the gateway (not bex-api) holds pods/exec. A service's Shell
 * uses `ReconnectingShellTerminal`, which also tries again by itself.
 *
 * A target that is starting (an agent session's sandbox bex-api's mint
 * woke) reads "starting" until the gateway says it is ready: the gateway
 * holds the WebSocket, says so when the wait begins and every 30 seconds,
 * then opens the shell.
 *
 * `mint` and `mintErrorMessage` are the surface's own; a new `mint` (another
 * target) opens a new session.
 */
export function ShellTerminal({
  mint,
  mintErrorMessage,
  copy,
  onEnd,
  fill = false,
}: {
  mint: () => Promise<ShellTicket>;
  mintErrorMessage: (err: unknown) => string;
  copy: ShellTerminalCopy;
  /** Called with the reason the gateway gave for ending the session, or for
   *  not opening it. Never called for an end it gave no reason for. */
  onEnd?: (reason: string) => void;
  /** Fill the parent's height (a sheet) instead of a fixed 24rem. */
  fill?: boolean;
}) {
  const { t, i18n } = useTranslations();
  const language = i18n.language;
  const ended = useEffectEvent((reason: string) => onEnd?.(reason));
  const containerRef = useRef<HTMLDivElement>(null);
  const [status, setStatus] = useState<Status>("connecting");
  const [detail, setDetail] = useState<string>("");
  const [attempt, setAttempt] = useState(0);

  const reconnect = useCallback(() => setAttempt((n) => n + 1), []);

  // Any change to the connection effect's inputs below opens a new session, so
  // the previous one's status and detail no longer apply. They are reset during
  // render ("storing information from previous renders"), not from the effect
  // body; keep this list in step with that effect's dependencies.
  const [session, setSession] = useState({
    mint,
    mintErrorMessage,
    copy,
    attempt,
    t,
    language,
  });
  if (
    session.mint !== mint ||
    session.mintErrorMessage !== mintErrorMessage ||
    session.copy !== copy ||
    session.attempt !== attempt ||
    session.t !== t ||
    session.language !== language
  ) {
    setSession({ mint, mintErrorMessage, copy, attempt, t, language });
    setStatus("connecting");
    setDetail("");
  }

  useEffect(() => {
    let cancelled = false;
    let term: XTerminal | undefined;
    let ws: WebSocket | undefined;
    let observer: ResizeObserver | undefined;
    // Records that a terminal end-reason (exit or error control frame) was
    // already shown, so the socket's own close event doesn't overwrite it with a
    // generic "session closed".
    let finalized = false;
    // The target is starting: the gateway holds the WebSocket until it is up.
    let starting = false;

    const startingDetail = (elapsed?: number) =>
      elapsed && copy.stillStarting
        ? t(copy.stillStarting, {
            elapsed: formatDuration(elapsed * 1000, language),
          })
        : copy.startingDetail
          ? t(copy.startingDetail)
          : "";
    const markStarting = (elapsed?: number) => {
      starting = true;
      setStatus("starting");
      setDetail(startingDetail(elapsed));
    };

    void (async () => {
      const open = await loadTerminal();
      if (cancelled || !containerRef.current) return;
      const opened = open(containerRef.current);
      term = opened.term;
      const { fit } = opened;

      let ticket: ShellTicket;
      try {
        ticket = await mint();
      } catch (err) {
        if (cancelled) return;
        finalized = true;
        setStatus("error");
        // A refusal names its own blocker (w4/506): the surface maps it.
        setDetail(mintErrorMessage(err));
        return;
      }
      if (cancelled) return;
      if (ticket.starting) markStarting();

      ws = openShellSocket(ticket);

      const sendResize = () => {
        if (!term || ws?.readyState !== WebSocket.OPEN) return;
        fit.fit();
        ws.send(
          JSON.stringify({ type: "resize", cols: term.cols, rows: term.rows }),
        );
      };

      ws.onopen = () => {
        if (cancelled) return;
        if (!starting) setStatus("connected");
        sendResize();
      };
      ws.onmessage = (event) => {
        if (!term) return;
        if (typeof event.data === "string") {
          handleControl(event.data);
          return;
        }
        term.write(new Uint8Array(event.data as ArrayBuffer));
      };
      ws.onclose = () => {
        if (cancelled || finalized) return;
        setStatus("closed");
        setDetail("");
      };
      ws.onerror = () => {
        if (cancelled || finalized) return;
        finalized = true;
        setStatus("error");
        setDetail(t(copy.errorGeneric));
      };

      // Browser → gateway: keystrokes/paste as binary stdin frames; resize as a
      // JSON control frame. This matches the gateway's frame-type protocol.
      // Nothing is typed into a shell that has not opened yet.
      term.onData((data) => {
        if (ws?.readyState === WebSocket.OPEN && !starting) {
          ws.send(encoder.encode(data));
        }
      });

      observer = new ResizeObserver(() => sendResize());
      observer.observe(containerRef.current);

      function handleControl(raw: string) {
        const msg = parseControl(raw);
        if (!msg) return;
        if (msg.type === "starting") {
          markStarting(msg.elapsed);
        } else if (msg.type === "ready") {
          starting = false;
          setStatus("connected");
          setDetail("");
        } else if (msg.type === "error") {
          // A reason means the server ended a live session, or refused one for
          // a cause it names. Anything else is a failure.
          const key =
            msg.reason && Object.hasOwn(copy.endReasons, msg.reason)
              ? copy.endReasons[msg.reason]
              : undefined;
          finalized = true;
          setStatus(msg.reason ? "ended" : "error");
          setDetail((key && t(key)) || msg.message || t(copy.errorGeneric));
          if (msg.reason) ended(msg.reason);
        } else if (msg.type === "exit") {
          finalized = true;
          setStatus("closed");
          setDetail("");
        }
      }
    })();

    return () => {
      cancelled = true;
      observer?.disconnect();
      ws?.close();
      term?.dispose();
    };
  }, [mint, mintErrorMessage, copy, attempt, t, language]);

  return (
    <div className={cn("space-y-2", fill && "flex min-h-0 flex-1 flex-col")}>
      <div className="flex items-center justify-between gap-2">
        <StatusBadge status={status} copy={copy} />
        {(status === "closed" || status === "ended" || status === "error") && (
          <Button variant="outline" size="sm" onClick={reconnect}>
            <RotateCw />
            {t(copy.reconnect)}
          </Button>
        )}
      </div>
      <div
        className={cn(
          "bg-[#0a0a0a] overflow-hidden rounded-md border p-2",
          fill && "min-h-0 flex-1",
        )}
      >
        <div
          ref={containerRef}
          className={fill ? "h-full w-full" : "h-96 w-full"}
        />
      </div>
      {detail && <p className="text-muted-foreground text-sm">{detail}</p>}
    </div>
  );
}

function StatusBadge({
  status,
  copy,
}: {
  status: Status;
  copy: ShellTerminalCopy;
}) {
  const { t } = useTranslations();
  const label =
    status === "connecting"
      ? t(copy.connecting)
      : status === "starting"
        ? t(copy.starting ?? copy.connecting)
        : status === "connected"
          ? t(copy.connected)
          : status === "error"
            ? t(copy.errorStatus)
            : status === "ended"
              ? t(copy.ended)
              : t(copy.closed);
  const dot =
    status === "connected"
      ? "bg-emerald-500"
      : status === "connecting"
        ? "bg-amber-500"
        : status === "starting"
          ? "animate-pulse bg-amber-500"
          : status === "error"
            ? "bg-destructive"
            : "bg-muted-foreground";
  return (
    <span className="text-muted-foreground flex items-center gap-2 text-sm">
      <span className={`size-2 rounded-full ${dot}`} aria-hidden />
      {label}
    </span>
  );
}

/**
 * The words of a service Shell's status bar (w1/m692), as catalog keys.
 * `finalReasons` names each reason the gateway ends a session with that ends
 * it for good, with its sentence; the gateway's other reasons try again.
 */
export interface ShellReconnectCopy {
  connecting: CopyKey;
  connected: CopyKey;
  reconnecting: CopyKey;
  disconnected: CopyKey;
  exited: CopyKey;
  /** Takes `{code}`. */
  exitedWithCode: CopyKey;
  /** The image has no /bin/sh (the gateway's `no_shell`, w1/174). */
  noShell: CopyKey;
  /** The last try's shell never started (`start_failed`, w1/174). */
  couldntStart: CopyKey;
  startNew: CopyKey;
  finalReasons: Record<string, CopyKey>;
}

type Tone = "neutral" | "warning" | "critical";

/** What the status bar under the terminal says. */
type Bar =
  | { kind: "connecting" | "connected" | "reconnecting" }
  | { kind: "ended"; line: string; tone: Tone };

/**
 * What Render's terminal writes before a new session in the same terminal:
 * it leaves a full-screen program's alternate screen, stops mouse reporting
 * and soft-resets, so a shell that dropped inside `vim` comes back clean, on a
 * line of its own.
 */
function newSessionReset(term: XTerminal): string {
  const { active, normal } = term.buffer;
  return (
    (active.type === "alternate" ? "\x1b[?1047l" : "") +
    "\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[!p" +
    (normal.cursorX > 0 ? "\r\n" : "")
  );
}

/**
 * A service's Shell terminal (w1/m692): `ShellTerminal`'s connection, which
 * also reconnects by itself, with Render's rule and status bar
 * (docs/render-artifacts/shell-page.md § Reconnecting).
 *
 * - A session that drops tries again up to five times, waiting 1, 2, 4, 8 and
 *   16 s, and then ends with "The shell disconnected.". Typing resets the
 *   count, and a try that comes due while the tab is hidden waits until it is
 *   shown.
 * - Every try mints a new ticket, so the server authorizes it again and
 *   records it as a session of its own. A refused mint ends the session with
 *   its reason, and is never tried again.
 * - The session ends for good when the shell exits (other than 137 or 143,
 *   which a stopping instance gives), when the image has no /bin/sh, and for
 *   the reasons in `finalReasons`. A shell that could not start tries again,
 *   and says so if the last try could not start either (w1/174).
 * - The terminal, with its scrollback, stays across tries and restarts.
 *   "Start a new shell", or any key after the shell exited or gave up, opens
 *   a new session in it.
 * - Keys typed while a session connects or a try waits are sent, in order,
 *   once its shell first writes (w1/202). A session that ends drops them.
 *
 * `onEnd` is told every reason the gateway gives, as `ShellTerminal`'s is.
 * `onRefusedChange` is told when a ticket mint is refused, which no try
 * repeats, and when "Start a new shell" tries again after one.
 *
 * `maximized` puts its box over the whole window (w1/m763). After each
 * toggle the terminal refits and takes focus, on the next frame, as Render's
 * does. The session goes on: the terminal is the same one.
 */
export function ReconnectingShellTerminal({
  mint,
  mintErrorMessage,
  copy,
  onEnd,
  onRefusedChange,
  maximized = false,
}: {
  mint: () => Promise<ShellTicket>;
  mintErrorMessage: (err: unknown) => string;
  copy: ShellReconnectCopy;
  onEnd?: (reason: string) => void;
  onRefusedChange?: (refused: boolean) => void;
  maximized?: boolean;
}) {
  const { t, i18n } = useTranslations();
  const language = i18n.language;
  const ended = useEffectEvent((reason: string) => onEnd?.(reason));
  const refusedChange = useEffectEvent((refused: boolean) =>
    onRefusedChange?.(refused),
  );
  const containerRef = useRef<HTMLDivElement>(null);
  const restart = useRef<() => void>(() => {});
  const refit = useRef<() => void>(() => {});
  const [bar, setBar] = useState<Bar>({ kind: "connecting" });

  // As ShellTerminal's: a change to the effect's inputs opens a new session,
  // so the bar starts over. Keep this list in step with its dependencies.
  const [session, setSession] = useState({
    mint,
    mintErrorMessage,
    copy,
    t,
    language,
  });
  if (
    session.mint !== mint ||
    session.mintErrorMessage !== mintErrorMessage ||
    session.copy !== copy ||
    session.t !== t ||
    session.language !== language
  ) {
    setSession({ mint, mintErrorMessage, copy, t, language });
    setBar({ kind: "connecting" });
  }

  useEffect(() => {
    let cancelled = false;
    let term: XTerminal | undefined;
    let fit: FitAddon | undefined;
    let ws: WebSocket | undefined;
    let observer: ResizeObserver | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    // Tries since the last keystroke or restart (Render's count).
    let tries = 0;
    // A try came due while the tab was hidden, and runs once it is shown.
    let waitingForTab = false;
    // Set once the session has ended for good: whether a keystroke restarts it.
    let over: { restartOnKey: boolean } | null = null;
    // Counts sessions, so a mint that answers after a newer one began is
    // dropped; and whether the current one has written anything.
    let sessions = 0;
    let hasOutput = false;
    // Keys typed before this session's shell wrote anything, or while no
    // socket is open, as Render's terminal keeps them (w1/202).
    let typedAhead: string[] = [];

    const resize = () => {
      if (!term || !fit) return;
      fit.fit();
      if (ws?.readyState === WebSocket.OPEN) {
        ws.send(
          JSON.stringify({ type: "resize", cols: term.cols, rows: term.rows }),
        );
      }
    };
    // Lets the current socket go without hearing from it again.
    const release = () => {
      if (!ws) return;
      ws.onopen = ws.onmessage = ws.onclose = ws.onerror = null;
      ws.close();
      ws = undefined;
    };
    const stopWaiting = () => {
      clearTimeout(timer);
      timer = undefined;
      waitingForTab = false;
    };
    // Leaves what the last session's programs turned on, as Render does when
    // a try starts to wait and before each new session: a mouse report or a
    // bracketed paste typed meanwhile would reach the next shell as garbage.
    const leaveSession = () => {
      if (term && hasOutput) term.write(newSessionReset(term));
      hasOutput = false;
    };
    const finish = (line: string, tone: Tone, restartOnKey = false) => {
      release();
      stopWaiting();
      typedAhead = [];
      over = { restartOnKey };
      setBar({ kind: "ended", line, tone });
    };
    const due = () => {
      timer = undefined;
      if (cancelled || over) return;
      if (document.visibilityState === "hidden") {
        waitingForTab = true;
        return;
      }
      void connect();
    };
    const onVisibility = () => {
      if (document.visibilityState !== "visible" || !waitingForTab) return;
      waitingForTab = false;
      due();
    };

    // The session closed: end it for good, or try again after Render's wait.
    const settle = (close: ShellClose) => {
      release();
      const reason = close.kind === "error" ? close.reason : undefined;
      if (reason && Object.hasOwn(copy.finalReasons, reason)) {
        finish(t(copy.finalReasons[reason]), "warning");
        return;
      }
      if (endsSession(close, hasOutput)) {
        // An image with no /bin/sh: a key does not start another shell,
        // which would fail the same way. The button still does.
        if (reason === NO_SHELL) finish(t(copy.noShell), "critical");
        else if (close.kind === "exit" && close.code !== 0)
          finish(t(copy.exitedWithCode, { code: close.code }), "warning", true);
        else finish(t(copy.exited), "neutral", true);
        return;
      }
      if (tries >= RECONNECT_TRIES) {
        // The last try's shell never started: Render's line for a shell that
        // couldn't start, where any other last close disconnected.
        if (reason === START_FAILED)
          finish(t(copy.couldntStart), "critical", true);
        else finish(t(copy.disconnected), "warning", true);
        return;
      }
      leaveSession();
      setBar({ kind: "reconnecting" });
      timer = setTimeout(due, reconnectDelay(tries));
      tries += 1;
    };

    async function connect() {
      const current = ++sessions;
      release();
      leaveSession();
      let ticket: ShellTicket;
      try {
        ticket = await mint();
      } catch (err) {
        if (cancelled || current !== sessions) return;
        // A refusal names its own blocker (w4/506), and is never retried:
        // the next try would be refused the same way.
        finish(mintErrorMessage(err), "critical");
        refusedChange(true);
        return;
      }
      if (cancelled || current !== sessions) return;
      const socket = openShellSocket(ticket);
      ws = socket;
      socket.onopen = resize;
      socket.onmessage = (event) => {
        if (typeof event.data !== "string") {
          // Connected once the shell writes, as Render's bar clears then: the
          // gateway can still refuse after the socket opens.
          if (!hasOutput) {
            hasOutput = true;
            setBar({ kind: "connected" });
            for (const data of typedAhead) socket.send(encoder.encode(data));
            typedAhead = [];
          }
          term?.write(new Uint8Array(event.data as ArrayBuffer));
          return;
        }
        const msg = parseControl(event.data);
        if (msg?.type === "exit") {
          settle({ kind: "exit", code: msg.code ?? 0 });
        } else if (msg?.type === "error") {
          // The page moves off an instance that is gone (w1/m691) before
          // this terminal would try it again.
          if (msg.reason) ended(msg.reason);
          settle({ kind: "error", reason: msg.reason });
        }
      };
      socket.onclose = (event) => settle({ kind: "close", code: event.code });
    }

    restart.current = () => {
      if (cancelled || !term) return;
      over = null;
      tries = 0;
      stopWaiting();
      setBar({ kind: "connecting" });
      refusedChange(false);
      void connect();
      term.focus();
    };
    refit.current = () => {
      resize();
      term?.focus();
    };

    void (async () => {
      const open = await loadTerminal();
      if (cancelled || !containerRef.current) return;
      ({ term, fit } = open(containerRef.current));
      // Keystrokes and paste go to the shell as binary stdin frames, or wait
      // for its first output. Any key resets the count of tries, and one typed
      // after the shell exited or gave up starts a new shell, as on Render.
      term.onData((data) => {
        tries = 0;
        if (over) {
          if (over.restartOnKey) restart.current();
          return;
        }
        if (hasOutput && ws?.readyState === WebSocket.OPEN) {
          ws.send(encoder.encode(data));
        } else {
          typedAhead.push(data);
        }
      });
      observer = new ResizeObserver(resize);
      observer.observe(containerRef.current);
      document.addEventListener("visibilitychange", onVisibility);
      void connect();
    })();

    return () => {
      cancelled = true;
      stopWaiting();
      document.removeEventListener("visibilitychange", onVisibility);
      observer?.disconnect();
      release();
      term?.dispose();
    };
  }, [mint, mintErrorMessage, copy, t, language]);

  useEffect(() => {
    const frame = requestAnimationFrame(() => refit.current());
    return () => cancelAnimationFrame(frame);
  }, [maximized]);

  return (
    <ShellFrame
      size={maximized ? "maximized" : "page"}
      bar={
        <StatusBarContent
          bar={bar}
          copy={copy}
          onRestart={() => restart.current()}
        />
      }
    >
      <div ref={containerRef} className="absolute inset-2" />
    </ShellFrame>
  );
}

const TONE_ICONS: Record<Tone, ReactNode> = {
  neutral: <Info className="size-4 shrink-0 text-neutral-400" aria-hidden />,
  warning: (
    <TriangleAlert className="size-4 shrink-0 text-amber-400" aria-hidden />
  ),
  critical: (
    <CircleAlert className="size-4 shrink-0 text-red-400" aria-hidden />
  ),
};

/** Render's status bar, plus bex's connecting and connected states. */
function StatusBarContent({
  bar,
  copy,
  onRestart,
}: {
  bar: Bar;
  copy: ShellReconnectCopy;
  onRestart: () => void;
}) {
  const { t } = useTranslations();
  if (bar.kind === "ended") {
    return (
      <>
        {TONE_ICONS[bar.tone]}
        {/* A line longer than the bar's two lines, such as a named end in
            German on a phone, is clamped there (w1/200): its tooltip and
            assistive technology still read all of it. */}
        <p className={STATUS_LINE_CLASS} title={bar.line}>
          {bar.line}
        </p>
        {/* On a phone the label would leave the line a narrow column (a
            Russian end line took 15 rows), so the button keeps only its
            icon there, and the label stays its accessible name. */}
        <Button
          variant="secondary"
          size="sm"
          onClick={onRestart}
          title={t(copy.startNew)}
        >
          <RotateCw />
          <span className="max-sm:sr-only">{t(copy.startNew)}</span>
        </Button>
      </>
    );
  }
  return (
    <>
      <span className="flex size-4 shrink-0 items-center justify-center">
        {bar.kind === "reconnecting" ? (
          <LoaderCircle
            className="size-4 animate-spin text-neutral-400"
            aria-hidden
          />
        ) : (
          <span
            className={cn(
              "size-2 rounded-full",
              bar.kind === "connected" ? "bg-emerald-500" : "bg-amber-500",
            )}
            aria-hidden
          />
        )}
      </span>
      <p className={STATUS_LINE_CLASS}>{t(copy[bar.kind])}</p>
    </>
  );
}
