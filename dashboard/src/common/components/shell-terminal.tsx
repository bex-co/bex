import {
  type ReactNode,
  useCallback,
  useEffect,
  useEffectEvent,
  useId,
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
import {
  SHELL_TERMINAL_INSET,
  type ShellCell,
  ShellFrame,
  ShellStarting,
  STATUS_LINE_CLASS,
} from "@/common/components/shell-frame";
import { Button } from "@/common/components/ui/button";
import {
  type Translate,
  useTranslations,
} from "@/common/hooks/use-translations";
import { formatDuration } from "@/common/lib/format";
import {
  endsSession,
  isStartFailureReason,
  NO_SHELL,
  RECONNECT_TRIES,
  reconnectDelay,
  type ShellClose,
} from "@/common/lib/shell-reconnect";
import {
  enableUnicode11,
  enableWebglRenderer,
} from "@/common/lib/xterm-addons";
import {
  focusAfterShell,
  focusBeforeShell,
  leavesShell,
  mayFocusShell,
} from "@/common/lib/shell-keys";
import { restartStartingClock } from "@/common/lib/shell-starting-clock";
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
  /** Only a surface that passes `idleTimeoutSeconds` needs this. Takes
   *  `{duration}`. */
  idleClosed?: CopyKey;
}

/** How often the idle clock looks, as Render's sandbox Shell's does. */
const IDLE_CHECK_MS = 30_000;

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
  const [{ Terminal }, { FitAddon }, { Unicode11Addon }, { WebglAddon }] =
    await Promise.all([
      import("@xterm/xterm"),
      import("@xterm/addon-fit"),
      import("@xterm/addon-unicode11"),
      import("@xterm/addon-webgl"),
    ]);
  return (container) => {
    const term = new Terminal({
      // The Unicode 11 addon's `activeVersion` is a proposed API.
      allowProposedApi: true,
      cursorBlink: true,
      fontSize: 13,
      fontFamily:
        "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace",
      theme: { background: "#0a0a0a", foreground: "#e5e5e5" },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    enableUnicode11(term, Unicode11Addon);
    term.open(container);
    enableWebglRenderer(term, WebglAddon);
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

/**
 * The keyboard's way out of a terminal: Ctrl+Shift+M calls `leave`. Every other
 * key is the shell's, but for Tab and Escape while `takesKeys` says that no
 * shell wants them: those are the page's.
 */
function attachWayOut(
  term: XTerminal,
  leave: () => void,
  takesKeys: () => boolean,
) {
  // False leaves a key to the browser.
  term.attachCustomKeyEventHandler((event) => {
    if (!leavesShell(event)) {
      return takesKeys() || (event.key !== "Tab" && event.key !== "Escape");
    }
    event.preventDefault();
    if (event.type === "keydown") leave();
    return false;
  });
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
 * A surface with `copy.idleClosed` closes an open session that has had no
 * input and no output for `idleTimeoutSeconds`, as Render's sandbox Shell
 * does so the sandbox can suspend (w8-routine/504). The clock looks every
 * 30 seconds and reads the timeout as it is then; none or 0 never closes it.
 *
 * It takes the focus as its shell opens, a new one's included, unless the
 * person has gone elsewhere meanwhile (w3-routine/378).
 *
 * It sits in a sheet, whose `onEscapeKeyDown` is `leaveEscapeToShell`. An open
 * shell gets every key, Escape and Tab included, but Ctrl+Shift+M, which goes
 * on to the sheet's Close button and which a line says while the terminal has
 * the focus (w3-routine/377). With no open shell, Tab and Escape are the
 * sheet's.
 *
 * `mint` and `mintErrorMessage` are the surface's own; a new `mint` (another
 * target) opens a new session.
 */
export function ShellTerminal({
  mint,
  mintErrorMessage,
  copy,
  onEnd,
  idleTimeoutSeconds,
  fill = false,
}: {
  mint: () => Promise<ShellTicket>;
  mintErrorMessage: (err: unknown) => string;
  copy: ShellTerminalCopy;
  /** Called with the reason the gateway gave for ending the session, or for
   *  not opening it. Never called for an end it gave no reason for. */
  onEnd?: (reason: string) => void;
  idleTimeoutSeconds?: number | null;
  /** Fill the parent's height (a sheet) instead of a fixed 24rem. */
  fill?: boolean;
}) {
  const { t, i18n } = useTranslations();
  const language = i18n.language;
  const ended = useEffectEvent((reason: string) => onEnd?.(reason));
  const idleTimeout = useEffectEvent(() => idleTimeoutSeconds ?? 0);
  const leaveHintId = useId();
  const describe = useEffectEvent((term: XTerminal) =>
    term.textarea?.setAttribute("aria-describedby", leaveHintId),
  );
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
    // When the session last had input or output, and the clock that looks.
    let lastActivity = 0;
    let idleClock: ReturnType<typeof setInterval> | undefined;

    const shellOpen = () =>
      !starting && !finalized && ws?.readyState === WebSocket.OPEN;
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
      let open: Awaited<ReturnType<typeof loadTerminal>>;
      try {
        open = await loadTerminal();
      } catch {
        if (cancelled) return;
        setStatus("error");
        setDetail(t("common.loadErrorRetry"));
        return;
      }
      if (cancelled || !containerRef.current) return;
      const container = containerRef.current;
      const opened = open(container);
      term = opened.term;
      const { fit } = opened;
      describe(term);
      attachWayOut(term, () => focusAfterShell(container), shellOpen);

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

      const connected = () => {
        setStatus("connected");
        if (mayFocusShell(container)) term?.focus();
      };

      // A session that ended otherwise stops the clock at its next look.
      const checkIdle = (idleClosed: CopyKey) => {
        if (finalized || ws?.readyState !== WebSocket.OPEN) {
          clearInterval(idleClock);
          return;
        }
        const seconds = idleTimeout();
        if (seconds <= 0 || Date.now() - lastActivity < seconds * 1000) return;
        clearInterval(idleClock);
        finalized = true;
        ws.close();
        setStatus("ended");
        setDetail(
          t(idleClosed, {
            duration: formatDuration(seconds * 1000, language),
          }),
        );
      };

      ws.onopen = () => {
        if (cancelled) return;
        if (!starting) connected();
        sendResize();
        lastActivity = Date.now();
        const { idleClosed } = copy;
        if (idleClosed) {
          idleClock = setInterval(() => checkIdle(idleClosed), IDLE_CHECK_MS);
        }
      };
      ws.onmessage = (event) => {
        if (!term) return;
        if (typeof event.data === "string") {
          handleControl(event.data);
          return;
        }
        lastActivity = Date.now();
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
        lastActivity = Date.now();
        if (shellOpen()) ws?.send(encoder.encode(data));
      });

      observer = new ResizeObserver(() => sendResize());
      observer.observe(container);

      function handleControl(raw: string) {
        const msg = parseControl(raw);
        if (!msg) return;
        if (msg.type === "starting") {
          markStarting(msg.elapsed);
        } else if (msg.type === "ready") {
          starting = false;
          connected();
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
      clearInterval(idleClock);
      observer?.disconnect();
      ws?.close();
      term?.dispose();
    };
  }, [mint, mintErrorMessage, copy, attempt, t, language]);

  return (
    <div
      className={cn(
        "group/shell space-y-2",
        fill && "flex min-h-0 flex-1 flex-col",
      )}
    >
      <div className="flex items-center justify-between gap-2">
        <StatusBadge status={status} copy={copy} />
        {(status === "closed" || status === "ended" || status === "error") && (
          <Button variant="outline" size="sm" onClick={reconnect}>
            <RotateCw />
            {t(copy.reconnect)}
          </Button>
        )}
        {status === "connected" && (
          <p
            id={leaveHintId}
            className="text-muted-foreground hidden text-right text-xs pointer-fine:group-focus-within/shell:block"
          >
            {t("common.shellLeaveHint")}
          </p>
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
          data-shell-open={status === "connected" ? "" : undefined}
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
 * The words of a service Shell's status bar (w1/m692), as catalog keys. The
 * starting indicator's are `ShellStarting`'s own.
 */
export interface ShellReconnectCopy {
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
}

type Tone = "neutral" | "warning" | "critical";

/**
 * What the box shows (w1/203, Render's): the starting indicator at the
 * cursor while a session starts, until its shell writes something visible;
 * the "Reconnecting…" bar while a try waits or connects; the end's bar; or,
 * once a ticket mint is refused, the refusal in the terminal's place.
 */
interface View {
  /** The indicator: where, and which showing of it (a new one remounts). */
  starting: { cell?: ShellCell; key: number } | null;
  reconnecting: boolean;
  ended: { line: string; tone: Tone } | null;
  refused: { error: unknown } | null;
}

const STARTED: View = {
  starting: { key: 0 },
  reconnecting: false,
  ended: null,
  refused: null,
};

const HIDE_CURSOR = "\x1b[?25l";
const SHOW_CURSOR = "\x1b[?25h";
// Render's test for output that draws nothing: escape sequences that only
// move or set modes, and carriage returns.
// eslint-disable-next-line no-control-regex
const DRAWS_NOTHING = /\x1b\[[0-9;?!]*[@-~]|\x1b[78=>]|\r/g;
const drawsSomething = (text: string) =>
  text.replace(DRAWS_NOTHING, "").trim() !== "";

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

/** The cursor's cell, relative to the terminal's container, as Render's. */
function cursorCell(
  term: XTerminal,
  container: HTMLElement,
): ShellCell | undefined {
  const screen = term.element?.querySelector(".xterm-screen");
  if (!screen || !term.cols || !term.rows) return undefined;
  const drawn = screen.getBoundingClientRect();
  const origin = container.getBoundingClientRect();
  const width = drawn.width / term.cols;
  const height = drawn.height / term.rows;
  if (!width || !height) return undefined;
  const buffer = term.buffer.active;
  const row = buffer.baseY - buffer.viewportY + buffer.cursorY;
  return {
    left: drawn.left - origin.left + buffer.cursorX * width,
    top: drawn.top - origin.top + row * height,
    width,
    height,
  };
}

/**
 * A service's Shell terminal (w1/m692): `ShellTerminal`'s connection, which
 * also reconnects by itself, with Render's rule, its starting indicator and
 * its status bar (docs/render-artifacts/shell-page.md § Reconnecting).
 *
 * - While a session starts, Render's spinner sits at the cursor, with
 *   "Connecting…" beside it, and the cursor is hidden, until the shell writes
 *   something visible (w1/203). Output that draws nothing waits for it.
 * - A session that drops tries again up to five times, waiting 1, 2, 4, 8 and
 *   16 s, and then ends with "The shell disconnected.". Typing resets the
 *   count, and a try that comes due while the tab is hidden waits until it is
 *   shown. Meanwhile the bar says "Reconnecting…" and the spinner, unlabelled,
 *   sits at the cursor.
 * - Every try mints a new ticket, so the server authorizes it again and
 *   records it as a session of its own. A refused mint is never tried again:
 *   `refusal` draws why in the terminal's place, as Render's error page.
 * - The session ends for good when the shell exits (other than 137 or 143,
 *   which a stopping instance gives) and when the image has no /bin/sh. A
 *   shell that could not start tries again, and says so if the last try
 *   could not start either (w1/174). Any other reason the gateway gives tries
 *   again, as Render's rule reads it.
 * - The terminal, with its scrollback, stays across tries and restarts.
 *   "Start a new shell", or any key after the shell exited or gave up, opens
 *   a new session in it.
 * - Keys typed while a session connects or a try waits are sent, in order,
 *   once its shell first writes (w1/202). A session that ends drops them.
 *
 * The bar shows only while a try is under way or after an end, and the
 * terminal refits to the room it leaves in the box. `onEnd` is told every
 * reason the gateway gives, as `ShellTerminal`'s is, and `onRefused` that a
 * ticket mint was refused.
 *
 * The terminal takes the focus as it comes on the page, as Render's does, so
 * the first key is the shell's, unless the person has gone elsewhere meanwhile
 * (w3-routine/378). Ctrl+Shift+M leaves it for the control above it, which is
 * Maximize or Minimize. Render's has no such key and no line about one, so only
 * a screen reader is told, with the terminal (w3-routine/383). After an end that
 * no key restarts, Tab and Escape are the page's.
 *
 * `maximized` puts its box over the whole window (w1/m763). After each
 * toggle the terminal refits and takes focus, on the next frame, as Render's
 * does. The session goes on: the terminal is the same one.
 */
export function ReconnectingShellTerminal({
  mint,
  refusal,
  copy,
  onEnd,
  onRefused,
  maximized = false,
  ephemeral = false,
}: {
  mint: () => Promise<ShellTicket>;
  /** What a refused ticket mint shows in the terminal's place. */
  refusal: (err: unknown) => ReactNode;
  copy: ShellReconnectCopy;
  onEnd?: (reason: string) => void;
  onRefused?: () => void;
  maximized?: boolean;
  /** Temporary cron-shell instance: do not auto-retry failed starts. */
  ephemeral?: boolean;
}) {
  const { t, i18n } = useTranslations();
  const language = i18n.language;
  const ended = useEffectEvent((reason: string) => onEnd?.(reason));
  const refused = useEffectEvent(() => onRefused?.());
  const leaveHintId = useId();
  const describe = useEffectEvent((term: XTerminal) =>
    term.textarea?.setAttribute("aria-describedby", leaveHintId),
  );
  const containerRef = useRef<HTMLDivElement>(null);
  const startingRef = useRef<HTMLDivElement>(null);
  const restart = useRef<() => void>(() => {});
  const refit = useRef<() => void>(() => {});
  const [view, setView] = useState<View>(STARTED);

  // As ShellTerminal's: a change to the effect's inputs opens a new session,
  // so the view starts over. Keep this list in step with its dependencies.
  const [session, setSession] = useState({
    mint,
    copy,
    ephemeral,
    t,
    language,
  });
  if (
    session.mint !== mint ||
    session.copy !== copy ||
    session.ephemeral !== ephemeral ||
    session.t !== t ||
    session.language !== language
  ) {
    setSession({ mint, copy, ephemeral, t, language });
    setView(STARTED);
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
    // Render's starting state: the indicator shows and the cursor is hidden
    // until the shell writes something visible; output before that which
    // draws nothing is held. `shown` counts the indicator's showings.
    let starting = true;
    let shown = 0;
    let held: Uint8Array[] = [];
    let decoder = new TextDecoder();

    const resize = () => {
      if (!term || !fit) return;
      fit.fit();
      if (ws?.readyState === WebSocket.OPEN) {
        ws.send(
          JSON.stringify({ type: "resize", cols: term.cols, rows: term.rows }),
        );
      }
    };
    // Puts the indicator at the cursor.
    const place = () => {
      const container = containerRef.current;
      if (!starting || !term || !container) return;
      const cell = cursorCell(term, container);
      const key = shown;
      setView((v) => ({ ...v, starting: { cell, key } }));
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
    // Render's `show`, as a try starts to wait and before each new session:
    // it leaves what the last session's programs turned on, so a mouse
    // report or a bracketed paste typed meanwhile does not reach the next
    // shell as garbage (w1/202), hides the cursor and shows the indicator
    // at it.
    const showStarting = () => {
      if (!term) return;
      const reset = hasOutput ? newSessionReset(term) : "";
      hasOutput = false;
      held = [];
      if (starting) {
        if (reset) term.write(reset);
        return;
      }
      starting = true;
      shown += 1;
      restartStartingClock();
      term.write(reset + HIDE_CURSOR, place);
    };
    // The shell wrote something visible, or the session ended: the cursor
    // shows again.
    const stopStarting = () => {
      if (starting) term?.write(SHOW_CURSOR);
      starting = false;
      held = [];
    };
    const end = (
      next: Pick<View, "ended" | "refused">,
      restartOnKey = false,
    ) => {
      release();
      stopWaiting();
      typedAhead = [];
      over = { restartOnKey };
      stopStarting();
      setView({ starting: null, reconnecting: false, ...next });
    };
    const finish = (line: string, tone: Tone, restartOnKey = false) =>
      end({ ended: { line, tone }, refused: null }, restartOnKey);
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
      if (endsSession(close, hasOutput, { ephemeral })) {
        // An image with no /bin/sh: a key does not start another shell,
        // which would fail the same way. The button still does.
        if (reason === NO_SHELL) finish(t(copy.noShell), "critical");
        else if (ephemeral && (!hasOutput || isStartFailureReason(reason)))
          // An ephemeral cron shell that failed to start or timed out stops
          // after 1 try; only an explicit click on "Start a new shell" starts
          // another temporary pod (w38/m1053).
          finish(t(copy.couldntStart), "critical");
        else if (close.kind === "exit" && close.code !== 0)
          finish(t(copy.exitedWithCode, { code: close.code }), "warning", true);
        else finish(t(copy.exited), "neutral", true);
        return;
      }
      if (tries >= RECONNECT_TRIES) {
        // The last try's shell never started: Render's line for a shell that
        // couldn't start, where any other last close disconnected.
        if (isStartFailureReason(reason))
          finish(t(copy.couldntStart), "critical", true);
        else finish(t(copy.disconnected), "warning", true);
        return;
      }
      showStarting();
      setView((v) => ({ ...v, reconnecting: true }));
      timer = setTimeout(due, reconnectDelay(tries));
      tries += 1;
    };

    async function connect() {
      const current = ++sessions;
      release();
      showStarting();
      decoder = new TextDecoder();
      let ticket: ShellTicket;
      try {
        ticket = await mint();
      } catch (err) {
        if (cancelled || current !== sessions) return;
        // Never tried again: the next try would be refused the same way.
        end({ ended: null, refused: { error: err } });
        refused();
        return;
      }
      if (cancelled || current !== sessions) return;
      const socket = openShellSocket(ticket);
      ws = socket;
      socket.onopen = resize;
      socket.onmessage = (event) => {
        if (typeof event.data !== "string") {
          const bytes = new Uint8Array(event.data as ArrayBuffer);
          if (!hasOutput) {
            hasOutput = true;
            for (const data of typedAhead) socket.send(encoder.encode(data));
            typedAhead = [];
          }
          if (!starting) {
            term?.write(bytes);
            return;
          }
          if (!drawsSomething(decoder.decode(bytes, { stream: true }))) {
            held.push(bytes);
            return;
          }
          // The shell is up: the cursor comes back with its first visible
          // output, and the indicator goes, then the bar, as Render's.
          const chunks = held;
          stopStarting();
          for (const chunk of chunks) term?.write(chunk);
          const showing = shown;
          term?.write(bytes, () => {
            if (startingRef.current)
              startingRef.current.style.visibility = "hidden";
            requestAnimationFrame(() => {
              if (cancelled || starting || shown !== showing) return;
              restartStartingClock();
              setView((v) => ({ ...v, starting: null, reconnecting: false }));
            });
          });
          return;
        }
        const msg = parseControl(event.data);
        if (msg?.type === "exit") {
          settle({ kind: "exit", code: msg.code ?? 0 });
        } else if (msg?.type === "error") {
          // The page moves off an instance that is gone (w1/m691), and reads
          // the service again after an end of access (w1/203), before this
          // terminal would try again.
          if (msg.reason) ended(msg.reason);
          settle({ kind: "error", reason: msg.reason });
        }
      };
      socket.onclose = (event) => settle({ kind: "close", code: event.code });
    }

    restart.current = () => {
      if (cancelled) return;
      if (!term) {
        // xterm.js itself did not load: ask for it again.
        if (!over) return;
        over = null;
        starting = true;
        setView(STARTED);
        void start();
        return;
      }
      over = null;
      tries = 0;
      stopWaiting();
      setView((v) => ({ ...v, ended: null, reconnecting: false }));
      void connect();
      term.focus();
    };
    refit.current = () => {
      resize();
      term?.focus();
    };

    async function start() {
      let open: Awaited<ReturnType<typeof loadTerminal>>;
      try {
        open = await loadTerminal();
      } catch {
        if (!cancelled) finish(t("common.loadErrorRetry"), "critical");
        return;
      }
      const container = containerRef.current;
      if (cancelled || !container) return;
      // Render's terminal hides its cursor before it first draws.
      container.style.opacity = "0";
      ({ term, fit } = open(container));
      describe(term);
      attachWayOut(
        term,
        () => focusBeforeShell(container),
        () => !over || over.restartOnKey,
      );
      if (mayFocusShell(container)) term.focus();
      term.write(HIDE_CURSOR, () => {
        container.style.opacity = "";
      });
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
      term.onResize(() => requestAnimationFrame(place));
      requestAnimationFrame(place);
      observer = new ResizeObserver(resize);
      observer.observe(container);
      document.addEventListener("visibilitychange", onVisibility);
      void connect();
    }
    void start();

    return () => {
      cancelled = true;
      stopWaiting();
      document.removeEventListener("visibilitychange", onVisibility);
      observer?.disconnect();
      release();
      term?.dispose();
    };
  }, [mint, copy, ephemeral, t, language]);

  // A terminal that comes on the page has its size and its focus already.
  const fitted = useRef(maximized);
  useEffect(() => {
    if (fitted.current === maximized) return;
    fitted.current = maximized;
    const frame = requestAnimationFrame(() => refit.current());
    return () => cancelAnimationFrame(frame);
  }, [maximized]);

  return (
    <ShellFrame
      size={maximized ? "maximized" : "page"}
      bar={
        view.refused ? null : view.ended ? (
          <EndedBar
            line={view.ended.line}
            tone={view.ended.tone}
            startNew={t(copy.startNew)}
            onRestart={() => restart.current()}
          />
        ) : view.reconnecting ? (
          <ReconnectingBar line={t(copy.reconnecting)} />
        ) : null
      }
    >
      {/* Render hides the terminal, and keeps it, where a refusal shows. */}
      <div
        ref={containerRef}
        className={cn(SHELL_TERMINAL_INSET, view.refused && "invisible")}
      />
      <p id={leaveHintId} hidden>
        {t("common.shellLeaveHint")}
      </p>
      {view.starting && !view.refused ? (
        <ShellStarting
          key={view.starting.key}
          ref={startingRef}
          cell={view.starting.cell}
          labelled={!view.reconnecting}
        />
      ) : null}
      {view.refused ? refusal(view.refused.error) : null}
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

/** Render's bar after an end: its tone, its line and "Start a new shell". */
function EndedBar({
  line,
  tone,
  startNew,
  onRestart,
}: {
  line: string;
  tone: Tone;
  startNew: string;
  onRestart: () => void;
}) {
  return (
    <>
      {TONE_ICONS[tone]}
      <p className={STATUS_LINE_CLASS}>{line}</p>
      <Button variant="secondary" size="sm" onClick={onRestart}>
        <RotateCw />
        {startNew}
      </Button>
    </>
  );
}

/** Render's bar while a try waits or connects. */
function ReconnectingBar({ line }: { line: string }) {
  return (
    <>
      <LoaderCircle
        className="size-4 shrink-0 animate-spin text-neutral-400"
        aria-hidden
      />
      <p className={STATUS_LINE_CLASS}>{line}</p>
    </>
  );
}
