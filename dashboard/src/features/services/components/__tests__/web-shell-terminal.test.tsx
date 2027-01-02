import { act, render, screen, within, fireEvent } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { WebShellSkeleton } from "@/features/services/components/service-shell-skeleton";
import { WebShellTerminal } from "@/features/services/components/web-shell-terminal";
import i18n, { switchLanguage } from "@/i18n/init";
import { codedGraphQLError } from "@/test/mocks/apollo";

// xterm.js is DOM/canvas-heavy and imported dynamically inside the effect;
// replace it with a spy so the test drives the connection logic, not rendering.
const h = vi.hoisted(() => {
  const writes: (Uint8Array | string)[] = [];
  let dataCb: (d: string) => void = () => {};
  const term = {
    loadAddon: () => {},
    unicode: { activeVersion: "6" },
    open: () => {},
    attachCustomKeyEventHandler: () => {},
    onData: (cb: (d: string) => void) => {
      dataCb = cb;
    },
    onResize: () => ({ dispose: () => {} }),
    // xterm.js calls back once it has parsed a write.
    write: (d: Uint8Array | string, done?: () => void) => {
      writes.push(d);
      done?.();
    },
    focus: vi.fn(),
    dispose: vi.fn(),
    buffer: { active: { type: "normal" }, normal: { cursorX: 0 } },
    cols: 90,
    rows: 30,
  };
  class ShellUnavailableError extends Error {}
  let minted = 0;
  const createShellSession = vi.fn(
    async (_id: string, _instanceId?: string) => ({
      ticket: `tkt-${++minted}`,
      url: "wss://ssh.bex.co/shell",
      expiresAt: "",
    }),
  );
  return {
    /** Whether xterm.js fails to load. */
    loads: { fail: false },
    term,
    writes,
    typeInto: (d: string) => dataCb(d),
    ShellUnavailableError,
    createShellSession,
    resetMinted: () => {
      minted = 0;
    },
  };
});
const { createShellSession, ShellUnavailableError } = h;

vi.mock("@xterm/xterm", () => ({
  get Terminal() {
    if (h.loads.fail) {
      throw new TypeError("Failed to fetch dynamically imported module: x");
    }
    return function Terminal() {
      return h.term;
    };
  },
}));
vi.mock("@xterm/addon-unicode11", () => ({
  Unicode11Addon: function Unicode11Addon() {
    return {};
  },
}));
vi.mock("@xterm/addon-webgl", () => ({
  WebglAddon: function WebglAddon() {
    return { onContextLoss: () => {}, dispose: () => {} };
  },
}));
vi.mock("@xterm/addon-fit", () => ({
  FitAddon: function FitAddon() {
    return { fit: () => {} };
  },
}));
vi.mock("@xterm/xterm/css/xterm.css", () => ({}));

vi.mock("@/features/services/hooks/use-shell-session", () => ({
  useShellSession: () => ({ createShellSession: h.createShellSession }),
  ShellUnavailableError: h.ShellUnavailableError,
}));

class FakeWebSocket {
  static OPEN = 1;
  static instances: FakeWebSocket[] = [];
  url: string;
  protocols: string[];
  readyState = 0;
  sent: unknown[] = [];
  closed = false;
  onopen: (() => void) | null = null;
  onmessage: ((e: { data: unknown }) => void) | null = null;
  onclose: ((e: { code: number }) => void) | null = null;
  onerror: (() => void) | null = null;
  constructor(url: string, protocols?: string | string[]) {
    this.url = url;
    this.protocols =
      protocols === undefined
        ? []
        : Array.isArray(protocols)
          ? protocols
          : [protocols];
    FakeWebSocket.instances.push(this);
  }
  send(data: unknown) {
    this.sent.push(data);
  }
  close() {
    this.closed = true;
    this.readyState = 3;
  }
  // What the gateway does to this socket.
  open() {
    this.readyState = FakeWebSocket.OPEN;
    this.onopen?.();
  }
  output(text: string) {
    this.onmessage?.({ data: new TextEncoder().encode(text).buffer });
  }
  frame(body: object) {
    this.onmessage?.({ data: JSON.stringify(body) });
  }
  drop(code = 1006) {
    this.readyState = 3;
    this.onclose?.({ code });
  }
}

const sockets = () => FakeWebSocket.instances;
const lastSocket = () => sockets()[sockets().length - 1]!;
/** What a socket carried to the shell's stdin, frame by frame. */
const stdin = (ws: FakeWebSocket) =>
  ws.sent
    .filter((m) => typeof m !== "string")
    .map((m) => new TextDecoder().decode(m as ArrayBufferView));

/** What the shell's output put in the terminal, write by write. */
const printed = () =>
  h.writes
    .filter((w): w is Uint8Array => typeof w !== "string")
    .map((w) => new TextDecoder().decode(w));

const HIDE_CURSOR = "\x1b[?25l";
const SHOW_CURSOR = "\x1b[?25h";

/** Render's starting indicator in the box (w1/203). */
const starting = () => document.querySelector("[data-shell-starting]");
/** The box's status bar, which shows only while a try is under way or after
 *  an end (w1/203). */
const bar = () => document.querySelector('[data-shell-box] > [role="status"]');

/** Runs pending promises and any timer due within `ms`, inside act. */
async function advance(ms = 0) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

/** Opens the current socket and has the shell write its prompt, and lets
 *  the frame after it pass, when the starting indicator goes. */
async function live() {
  await act(async () => {
    lastSocket().open();
    lastSocket().output("$ ");
  });
  await advance(16);
}

let visibility: DocumentVisibilityState = "visible";

beforeEach(() => {
  h.loads.fail = false;
  vi.useFakeTimers();
  FakeWebSocket.instances = [];
  h.writes.length = 0;
  h.term.dispose.mockClear();
  h.term.focus.mockClear();
  createShellSession.mockClear();
  h.resetMinted();
  visibility = "visible";
  Object.defineProperty(document, "visibilityState", {
    configurable: true,
    get: () => visibility,
  });
  vi.stubGlobal("WebSocket", FakeWebSocket);
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("WebShellTerminal", () => {
  // w39/m4: xterm.js's chunk went with an older deploy. The page used to
  // reload for it; left alone, the box said "Connecting…" for good.
  it("says the terminal did not load, and Start a new shell loads it again", async () => {
    h.loads.fail = true;
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    expect(bar()).toHaveTextContent(
      "Something went wrong while loading. Refresh the page to try again.",
    );
    expect(starting()).toBeNull();
    expect(createShellSession).not.toHaveBeenCalled();

    h.loads.fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Start a new shell" }));
    await advance();
    await live();
    expect(createShellSession).toHaveBeenCalledOnce();
    expect(bar()).toBeNull();
  });

  it("mints a ticket and opens the gateway WebSocket carrying it in a subprotocol, never the URL", async () => {
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    expect(createShellSession).toHaveBeenCalledWith("srv-x", undefined);
    const ws = lastSocket();
    // w1/042 L8: the URL lands in the edge proxy's access log, so the ticket
    // must ride the Sec-WebSocket-Protocol offer instead.
    expect(ws.url).toBe("wss://ssh.bex.co/shell");
    expect(ws.protocols).toEqual(["bex.shell", "bex.ticket.tkt-1"]);
    // Render's spinner and "Connecting…" at the cursor, and no bar (w1/203).
    expect(starting()).toHaveTextContent("Connecting…");
    expect(bar()).toBeNull();
    await act(async () => ws.open());
    // On open it sends an initial resize control frame.
    expect(
      ws.sent.some(
        (m) => typeof m === "string" && m.includes('"type":"resize"'),
      ),
    ).toBe(true);
    // Starting until the shell writes: the gateway can still refuse after
    // the socket opens.
    expect(starting()).not.toBeNull();
    await live();
    expect(starting()).toBeNull();
    expect(bar()).toBeNull();
  });

  it("draws the terminal in the box its frames use", async () => {
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    // ShellFrame: the box the loading frame and the panel's waits draw, at
    // Render's height in the page (w1/m763).
    expect(starting()!.closest("[data-shell-box]")).toHaveAttribute(
      "data-shell-box",
      "page",
    );
  });

  // w1/203, keeping w1/200's fixed box: the route's frame and the terminal
  // draw the same box at every step, Render's starting indicator where the
  // frame draws it, and Render's bar only while a try is under way or after
  // an end, so the page never moves and only the terminal refits.
  it("keeps its frame's box at every step, with Render's bar only while it reconnects or after an end", async () => {
    const space = (box: Element) => ({
      box: box.className,
      height: (box as HTMLElement).style.height,
      terminal: box.firstElementChild!.className,
    });
    const frame = render(<WebShellSkeleton access={{ eligible: true }} />);
    const frameBox = frame.container.querySelector('[data-shell-box="page"]')!;
    const reserved = space(frameBox);
    const frameStarting = frameBox.querySelector(
      "[data-shell-starting]",
    )!.outerHTML;
    expect(frameStarting).toContain("Connecting…");
    expect(frameBox.querySelector(':scope > [role="status"]')).toBeNull();
    frame.unmount();

    render(<WebShellTerminal serviceId="srv-x" />);
    const box = () => document.querySelector('[data-shell-box="page"]')!;
    await advance();
    expect(space(box())).toEqual(reserved);
    // The frame's indicator, where the frame drew it.
    expect(starting()!.outerHTML).toBe(frameStarting);
    expect(bar()).toBeNull();

    await live();
    expect(space(box())).toEqual(reserved);
    expect(starting()).toBeNull();
    expect(bar()).toBeNull();

    await act(async () => lastSocket().drop(1006));
    expect(bar()).toHaveTextContent("Reconnecting…");
    // A height of its own (w1/200), not a least one its line can outgrow.
    expect(bar()!.className.split(" ")).toEqual(
      expect.arrayContaining([
        "h-[49px]",
        "max-lg:h-[61px]",
        "pointer-coarse:h-[61px]",
      ]),
    );
    expect(bar()!.className).not.toMatch(/min-h-/);
    // The spinner stays at the cursor, with no words beside it.
    expect(starting()).not.toBeNull();
    expect(starting()).not.toHaveTextContent("Connecting…");
    expect(space(box())).toEqual(reserved);

    await advance(1000);
    await live();
    expect(bar()).toBeNull();
    expect(starting()).toBeNull();

    const ended = "The shell exited with code 3.";
    await act(async () => lastSocket().frame({ type: "exit", code: 3 }));
    expect(space(box())).toEqual(reserved);
    // Render's one line, cut with an ellipsis, and its labelled button.
    const line = within(bar() as HTMLElement).getByText(ended);
    expect(line).toHaveClass("truncate");
    expect(line).not.toHaveAttribute("title");
    const button = within(bar() as HTMLElement).getByRole("button", {
      name: "Start a new shell",
    });
    expect(button).toHaveTextContent("Start a new shell");
    expect(button.querySelector(".sr-only, [class*='sr-only']")).toBeNull();
    expect(button).not.toHaveAttribute("title");
  });

  it("hides the cursor while it starts, and holds output that draws nothing until the shell writes something visible", async () => {
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    // Render's terminal hides its cursor before it first draws.
    expect(h.writes).toEqual([HIDE_CURSOR]);
    const ws = lastSocket();
    await act(async () => {
      ws.open();
      // Bracketed paste on, and a carriage return: nothing to see yet.
      ws.output("\x1b[?2004h\r");
    });
    await advance(16);
    expect(printed()).toEqual([]);
    expect(starting()).toHaveTextContent("Connecting…");

    await act(async () => ws.output("$ "));
    // The cursor comes back with the first visible output, before it.
    expect(h.writes.filter((w) => typeof w === "string")).toEqual([
      HIDE_CURSOR,
      SHOW_CURSOR,
    ]);
    expect(h.writes.indexOf(SHOW_CURSOR)).toBe(1);
    expect(printed()).toEqual(["\x1b[?2004h\r", "$ "]);
    await advance(16);
    expect(starting()).toBeNull();
    await act(async () => ws.output("ls\r\n"));
    expect(printed()).toEqual(["\x1b[?2004h\r", "$ ", "ls\r\n"]);
  });

  it("shows the spinner again, unlabelled, while a try waits, and hides the cursor until the next shell writes", async () => {
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    await live();
    h.writes.length = 0;
    await act(async () => lastSocket().drop());
    // Render's reset after a session that wrote (w1/202), then the cursor
    // goes.
    expect(h.writes).toEqual([
      "\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[!p" + HIDE_CURSOR,
    ]);
    expect(bar()).toHaveTextContent("Reconnecting…");
    expect(starting()).not.toBeNull();
    // Only the bar speaks while it reconnects.
    expect(screen.getAllByRole("status")).toEqual([bar()]);
    await advance(1000);
    await live();
    expect(h.writes.at(-2)).toBe(SHOW_CURSOR);
    expect(bar()).toBeNull();
    expect(starting()).toBeNull();
  });

  // Render's: measured from xterm.js's screen, its cell size and the cursor.
  it("puts the spinner in the cursor's cell once the terminal says where it is", async () => {
    const term = h.term as typeof h.term & { element?: unknown };
    const active = h.term.buffer.active as Record<string, unknown>;
    term.element = {
      // 90 × 30 cells of 10 × 15 px, 8 px in from the container.
      querySelector: () => ({
        getBoundingClientRect: () => ({
          left: 8,
          top: 8,
          width: 900,
          height: 450,
        }),
      }),
    };
    Object.assign(active, { cursorX: 4, cursorY: 2, baseY: 5, viewportY: 5 });
    try {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance(16);
      const cell = starting()!.querySelector<HTMLElement>(
        '[aria-hidden="true"] > span',
      )!;
      expect(cell.style.left).toBe("calc(48px)");
      expect(cell.style.top).toBe("38px");
      expect(cell.style.width).toBe("10px");
      expect(cell.style.height).toBe("15px");
      // "Connecting…" two cells to its right.
      expect(
        starting()!.querySelector<HTMLElement>(
          ".animate-shell-connecting-first",
        )!.style.left,
      ).toBe("calc(68px)");
    } finally {
      delete term.element;
      for (const key of ["cursorX", "cursorY", "baseY", "viewportY"])
        delete active[key];
    }
  });

  it("says Connecting… and Still connecting… in Render's words, in each of the eight languages", async () => {
    const words: Record<string, [string, string]> = {
      en: ["Connecting…", "Still connecting…"],
      de: [
        "Verbindung wird hergestellt…",
        "Verbindung wird weiterhin hergestellt…",
      ],
      es: ["Conectando…", "Todavía conectando…"],
      ja: ["接続しています…", "まだ接続しています…"],
      ko: ["연결하는 중…", "아직 연결하는 중…"],
      pt: ["Conectando…", "Ainda conectando…"],
      ru: ["Подключение…", "Подключение всё ещё идёт…"],
      zh: ["正在连接…", "仍在连接…"],
    };
    try {
      for (const [lang, [first, later]] of Object.entries(words)) {
        await switchLanguage(lang);
        const view = render(<WebShellTerminal serviceId="srv-x" />);
        await advance();
        const shown = starting()!;
        // "Connecting…" for 6 s, then "Still connecting…", as Render's
        // animations step between them; assistive technology hears the first.
        expect(
          shown.querySelector(".animate-shell-connecting-first"),
        ).toHaveTextContent(first);
        expect(
          shown.querySelector(".animate-shell-connecting-later"),
        ).toHaveTextContent(later);
        expect(
          within(shown as HTMLElement).getByRole("status"),
        ).toHaveTextContent(first);
        view.unmount();
      }
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  // w3-routine/378: Render's terminal has the focus as it comes on the page.
  describe("the keyboard as the terminal comes on the page", () => {
    const control = () => screen.getByTestId("control");

    it.each([
      ["the link that opened the page", <a data-testid="control" href="/x" />],
      ["the top of the page", <p data-testid="control" />],
    ])("is the terminal's, from %s", async (_, before) => {
      const { rerender } = render(before);
      act(() => control().focus());
      rerender(
        <>
          {before}
          <WebShellTerminal serviceId="srv-x" />
        </>,
      );
      await advance(20);
      expect(h.term.focus).toHaveBeenCalledTimes(1);
    });

    it.each([
      ["a field", <input data-testid="control" />],
      [
        "a dialog over the page",
        <div role="dialog" data-state="open">
          <button data-testid="control" />
        </div>,
      ],
    ])("stays in %s", async (_, before) => {
      render(
        <>
          {before}
          <WebShellTerminal serviceId="srv-x" />
        </>,
      );
      act(() => control().focus());
      await advance(20);
      expect(h.term.focus).not.toHaveBeenCalled();
    });

    /** The page that Tab went to a link on, and then its terminal. */
    async function tabThenTerminal(pressed: boolean) {
      const link = <a data-testid="control" href="#shell" />;
      const { rerender } = render(link);
      fireEvent.keyDown(document.body, { key: "Tab" });
      act(() => control().focus());
      if (pressed) fireEvent.click(control());
      rerender(
        <>
          {link}
          <WebShellTerminal serviceId="srv-x" />
        </>,
      );
      await advance(20);
    }

    it("stays with a link that Tab went to while the page was loading", async () => {
      await tabThenTerminal(false);
      expect(h.term.focus).not.toHaveBeenCalled();
    });

    it("is the terminal's once that link is pressed", async () => {
      await tabThenTerminal(true);
      expect(h.term.focus).toHaveBeenCalledTimes(1);
    });
  });

  // w1/m763: Render's Maximize moves the box; the session goes on.
  it("refits and focuses the same session after each toggle of Maximize", async () => {
    const { rerender } = render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    await live();
    const box = document.querySelector("[data-shell-box]")!;
    const resizes = () =>
      lastSocket().sent.filter(
        (m) => typeof m === "string" && m.includes('"type":"resize"'),
      ).length;
    const before = resizes();
    h.term.focus.mockClear();

    rerender(<WebShellTerminal serviceId="srv-x" maximized />);
    expect(box).toHaveAttribute("data-shell-box", "maximized");
    // On the next frame, as Render's.
    expect(h.term.focus).not.toHaveBeenCalled();
    await advance(20);
    expect(h.term.focus).toHaveBeenCalledTimes(1);
    expect(resizes()).toBe(before + 1);

    rerender(<WebShellTerminal serviceId="srv-x" />);
    await advance(20);
    expect(document.querySelector("[data-shell-box]")).toBe(box);
    expect(box).toHaveAttribute("data-shell-box", "page");
    expect(h.term.focus).toHaveBeenCalledTimes(2);
    expect(resizes()).toBe(before + 2);
    // One ticket, one socket, one terminal across both toggles.
    expect(createShellSession).toHaveBeenCalledTimes(1);
    expect(sockets()).toHaveLength(1);
    expect(h.term.dispose).not.toHaveBeenCalled();
  });

  // w1/203: Render's error page has no button; it says to refresh.
  it("reports a refused ticket mint once, and offers nothing that tries again", async () => {
    const onRefused = vi.fn();
    createShellSession.mockRejectedValueOnce(
      codedGraphQLError("FORBIDDEN", {}, "forbidden"),
    );
    render(<WebShellTerminal serviceId="srv-x" onRefused={onRefused} />);
    await advance();
    expect(onRefused).toHaveBeenCalledOnce();
    expect(screen.queryByRole("button")).toBeNull();
    expect(starting()).toBeNull();
    expect(bar()).toBeNull();
    act(() => h.typeInto("x"));
    await advance(60_000);
    expect(createShellSession).toHaveBeenCalledTimes(1);
    expect(sockets()).toHaveLength(0);
  });

  it("passes a pinned instance id to the ticket mint", async () => {
    render(<WebShellTerminal serviceId="srv-x" instanceId="srv-x-pod01" />);
    await advance();
    expect(createShellSession).toHaveBeenCalledWith("srv-x", "srv-x-pod01");
  });

  it("writes binary frames to the terminal and sends keystrokes as binary stdin", async () => {
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    await live();
    expect(printed()).toEqual(["$ "]);
    act(() => h.typeInto("ls\n"));
    expect(stdin(lastSocket())).toEqual(["ls\n"]);
  });

  // w1/202: Render's terminal keeps keys typed before a session's first
  // output, or while no socket is open, and sends them with that output.
  describe("keys typed before the shell writes (w1/202)", () => {
    /** Holds the next ticket mint until it is granted or refused. */
    function holdMint() {
      let settle!: { grant: () => void; refuse: (err: unknown) => void };
      createShellSession.mockImplementationOnce(
        () =>
          new Promise((resolve, reject) => {
            settle = {
              grant: () =>
                resolve({
                  ticket: "tkt-held",
                  url: "wss://ssh.bex.co/shell",
                  expiresAt: "",
                }),
              refuse: reject,
            };
          }),
      );
      return {
        grant: () => act(async () => settle.grant()),
        refuse: (err: unknown) => act(async () => settle.refuse(err)),
      };
    }

    it("sends them once, in order, with the shell's first output", async () => {
      const mint = holdMint();
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      act(() => h.typeInto("ec")); // while the ticket is minted
      await mint.grant();
      const ws = lastSocket();
      act(() => h.typeInto("ho")); // while the socket opens
      await act(async () => ws.open());
      act(() => h.typeInto(" hi\r")); // open, but the shell has not written
      expect(stdin(ws)).toEqual([]);

      // Sent before the output reaches the terminal, as Render's are, so
      // they reach the shell before the terminal answers anything it asked.
      const sentAtWrite: string[][] = [];
      // The shell's output, not the cursor coming back before it (w1/203).
      const write = vi.spyOn(h.term, "write").mockImplementation((data) => {
        if (typeof data !== "string") sentAtWrite.push(stdin(ws));
      });
      try {
        await act(async () => ws.output("$ "));
      } finally {
        write.mockRestore();
      }
      expect(sentAtWrite).toEqual([["ec", "ho", " hi\r"]]);
      // And never again.
      await act(async () => ws.output("hi\r\n$ "));
      act(() => h.typeInto("x"));
      expect(stdin(ws)).toEqual(["ec", "ho", " hi\r", "x"]);
    });

    it("keeps keys typed while it reconnects for the next session's first output", async () => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();
      const first = lastSocket();
      await act(async () => first.drop());
      expect(screen.getByRole("status")).toHaveTextContent("Reconnecting…");
      act(() => h.typeInto("l"));
      act(() => h.typeInto("s\r"));
      await advance(1000);
      const next = lastSocket();
      expect(next).not.toBe(first);
      act(() => h.typeInto("pwd\r")); // while the next try connects
      await act(async () => next.open());
      expect(stdin(next)).toEqual([]);
      await act(async () => next.output("$ "));
      expect(stdin(next)).toEqual(["l", "s\r", "pwd\r"]);
      expect(stdin(first)).toEqual([]);
    });

    it("keeps them across a try that closed before the shell wrote", async () => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      act(() => h.typeInto("ls\r"));
      await act(async () => {
        lastSocket().open();
        lastSocket().drop();
      });
      await advance(1000);
      await live();
      expect(sockets()).toHaveLength(2);
      expect(stdin(sockets()[0]!)).toEqual([]);
      expect(stdin(lastSocket())).toEqual(["ls\r"]);
    });

    it("sends nothing to the next session after one that ended for good", async () => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      act(() => h.typeInto("ls\r"));
      await act(async () => {
        lastSocket().open();
        lastSocket().frame({ type: "error", reason: "no_shell" });
      });
      expect(bar()).toHaveTextContent(
        "This image has no /bin/sh, so the shell can't start.",
      );
      await act(async () => {
        screen.getByRole("button", { name: "Start a new shell" }).click();
      });
      await advance();
      await live();
      expect(sockets()).toHaveLength(2);
      expect(stdin(sockets()[0]!)).toEqual([]);
      expect(stdin(lastSocket())).toEqual([]);
    });

    it("drops keys typed while it reconnected once it gives up", async () => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();
      await act(async () => lastSocket().drop());
      // The key also resets the count, so five more tries follow.
      act(() => h.typeInto("ls\r"));
      for (const wait of [1000, 1000, 2000, 4000, 8000, 16000]) {
        await advance(wait);
        await act(async () => lastSocket().drop());
      }
      expect(screen.getByRole("status")).toHaveTextContent(
        "The shell disconnected.",
      );
      // A key starts a new shell, and neither it nor the keys before reach it.
      act(() => h.typeInto("a"));
      await advance();
      await live();
      expect(sockets()).toHaveLength(8);
      for (const ws of sockets()) expect(stdin(ws)).toEqual([]);
    });

    it("drops them when the ticket is refused", async () => {
      const mint = holdMint();
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      act(() => h.typeInto("ls\r"));
      await mint.refuse(codedGraphQLError("FORBIDDEN", {}, "forbidden"));
      expect(screen.getByTestId("web-shell-mint-refused")).toHaveTextContent(
        "You don't have permission to open a shell for this service.",
      );
      act(() => h.typeInto("pwd\r"));
      await advance(60_000);
      expect(sockets()).toHaveLength(0);
    });
  });

  describe("reconnecting (w1/m692, Render's rule)", () => {
    it("tries again after 1, 2, 4, 8 and 16 s, with a new ticket each time, then gives up", async () => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();

      for (const [n, wait] of [1000, 2000, 4000, 8000, 16000].entries()) {
        await act(async () => lastSocket().drop());
        expect(bar()).toHaveTextContent("Reconnecting…");
        expect(createShellSession).toHaveBeenCalledTimes(n + 1);
        await advance(wait - 1);
        expect(
          createShellSession,
          `try ${n + 1} waits ${wait} ms`,
        ).toHaveBeenCalledTimes(n + 1);
        await advance(1);
        expect(createShellSession).toHaveBeenCalledTimes(n + 2);
        // Every try is a new session: a new ticket on a new socket.
        expect(sockets()).toHaveLength(n + 2);
        expect(lastSocket().protocols).toEqual([
          "bex.shell",
          `bex.ticket.tkt-${n + 2}`,
        ]);
      }

      await act(async () => lastSocket().drop());
      expect(screen.getByRole("status")).toHaveTextContent(
        "The shell disconnected.",
      );
      expect(
        screen.getByRole("button", { name: "Start a new shell" }),
      ).toBeInTheDocument();
      await advance(120_000);
      expect(createShellSession).toHaveBeenCalledTimes(6);
      expect(sockets()).toHaveLength(6);
      // The same terminal, with its scrollback, across every try.
      expect(h.term.dispose).not.toHaveBeenCalled();
    });

    it("counts tries across sessions that opened, until a key resets the count", async () => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();
      await act(async () => lastSocket().drop());
      await advance(1000);
      await live();
      await act(async () => lastSocket().drop());
      // An open session did not reset the count: the second try waits 2 s.
      await advance(1999);
      expect(createShellSession).toHaveBeenCalledTimes(2);
      await advance(1);
      expect(createShellSession).toHaveBeenCalledTimes(3);
      await live();
      act(() => h.typeInto("x"));
      await act(async () => lastSocket().drop());
      // Typing reset it: back to 1 s.
      await advance(1000);
      expect(createShellSession).toHaveBeenCalledTimes(4);
    });

    it("waits for a hidden tab to be shown before it tries again", async () => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();
      visibility = "hidden";
      await act(async () => lastSocket().drop());
      await advance(60_000);
      expect(createShellSession).toHaveBeenCalledTimes(1);
      expect(screen.getByRole("status")).toHaveTextContent("Reconnecting…");

      visibility = "visible";
      await act(async () => {
        document.dispatchEvent(new Event("visibilitychange"));
      });
      await advance();
      expect(createShellSession).toHaveBeenCalledTimes(2);
      expect(sockets()).toHaveLength(2);
    });

    it.each([
      ["exit 137", { type: "exit", code: 137 }],
      ["exit 143", { type: "exit", code: 143 }],
      ["the instance gone", { type: "error", reason: "instance_gone" }],
      ["the gateway's drain bound", { type: "error", reason: "timeout" }],
      [
        "an access check with no answer",
        { type: "error", reason: "unverified" },
      ],
      ["an error with no reason", { type: "error", message: "lost" }],
      ["a reason it doesn't know", { type: "error", reason: "something_new" }],
      // w1/203: Render has no named ends, so these try again too.
      ["access that ended", { type: "error", reason: "revoked" }],
      ["a suspension", { type: "error", reason: "suspended" }],
      ["a plan or type change", { type: "error", reason: "ineligible" }],
      // w1/174: the gateway's exec failures other than no /bin/sh.
      ["a lost stream", { type: "error", reason: "stream_lost" }],
      [
        "a shell that couldn't start",
        { type: "error", reason: "start_failed" },
      ],
    ])("tries again after %s", async (_, frame) => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();
      await act(async () => lastSocket().frame(frame));
      expect(screen.getByRole("status")).toHaveTextContent("Reconnecting…");
      expect(lastSocket().closed).toBe(true);
      await advance(1000);
      expect(createShellSession).toHaveBeenCalledTimes(2);
    });

    it.each([
      ["an exit", { type: "exit", code: 0 }],
      ["a clean close", null],
    ])(
      "tries again after %s before the shell wrote anything",
      async (_, frame) => {
        render(<WebShellTerminal serviceId="srv-x" />);
        await advance();
        await act(async () => {
          lastSocket().open();
          if (frame) lastSocket().frame(frame);
          else lastSocket().drop(1000);
        });
        await advance(1000);
        expect(createShellSession).toHaveBeenCalledTimes(2);
      },
    );

    it.each([
      ["exit 0", { type: "exit", code: 0 }, "The shell exited."],
      ["exit 3", { type: "exit", code: 3 }, "The shell exited with code 3."],
      ["a clean close with no frame", null, "The shell exited."],
    ])("ends for good after %s", async (_, frame, line) => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();
      await act(async () => {
        if (frame) lastSocket().frame(frame);
        else lastSocket().drop(1000);
      });
      expect(screen.getByRole("status")).toHaveTextContent(line);
      await advance(60_000);
      expect(createShellSession).toHaveBeenCalledTimes(1);
    });

    // w1/203: Render ends these through its page, which draws what the
    // service's state says. The session tries again, as Render's rule reads
    // any other close, the page is told so that it reads the service again,
    // and the next try's refused ticket shows in the terminal's place.
    it.each(["revoked", "suspended", "ineligible"])(
      "tries again when the gateway says %s, and tells the page",
      async (reason) => {
        const onAccessEnded = vi.fn();
        render(
          <WebShellTerminal serviceId="srv-x" onAccessEnded={onAccessEnded} />,
        );
        await advance();
        await live();
        await act(async () =>
          lastSocket().frame({
            type: "error",
            reason,
            message: "the gateway's english sentence",
          }),
        );
        expect(onAccessEnded).toHaveBeenCalledOnce();
        expect(bar()).toHaveTextContent("Reconnecting…");
        expect(screen.queryByText(/english sentence/)).toBeNull();
        createShellSession.mockRejectedValueOnce(
          codedGraphQLError("FORBIDDEN", {}, "forbidden"),
        );
        await advance(1000);
        expect(createShellSession).toHaveBeenCalledTimes(2);
        expect(screen.getByTestId("web-shell-mint-refused")).toHaveTextContent(
          "You don't have permission to open a shell for this service.",
        );
        expect(bar()).toBeNull();
        await advance(120_000);
        expect(createShellSession).toHaveBeenCalledTimes(2);
      },
    );

    describe("why a shell failed (w1/174)", () => {
      const noShell = {
        type: "error",
        reason: "no_shell",
        message: "this image has no /bin/sh, so the shell can't start",
      };
      const startFailed = {
        type: "error",
        reason: "start_failed",
        message: "the shell couldn't start",
      };
      const streamLost = {
        type: "error",
        reason: "stream_lost",
        message: "the connection to the shell was lost",
      };

      /** Ends the current try with `frame`, after output when `wrote`. */
      async function endTry(frame: object, wrote: boolean) {
        await act(async () => {
          lastSocket().open();
          if (wrote) lastSocket().output("$ ");
          lastSocket().frame(frame);
        });
      }

      /** Ends the first session and each of its five tries with `frames`. */
      async function failEveryTry(...frames: [object, boolean][]) {
        for (const [n, wait] of [0, 1000, 2000, 4000, 8000, 16000].entries()) {
          await advance(wait);
          expect(createShellSession).toHaveBeenCalledTimes(n + 1);
          await endTry(...frames[Math.min(n, frames.length - 1)]!);
        }
      }

      const statusIcon = (tone: string) =>
        screen.getByRole("status").querySelector(`svg.${tone}`);

      it.each([
        ["before", false],
        ["after", true],
      ])(
        "ends for good when the image has no /bin/sh, %s output, and only the button starts another",
        async (_, wrote) => {
          render(<WebShellTerminal serviceId="srv-x" />);
          await advance();
          await endTry(noShell, wrote);
          expect(screen.getByRole("status")).toHaveTextContent(
            "This image has no /bin/sh, so the shell can't start.",
          );
          expect(statusIcon("text-red-400")).not.toBeNull();
          expect(screen.queryByText(/this image has no/)).toBeNull();
          await advance(120_000);
          expect(createShellSession).toHaveBeenCalledTimes(1);
          // A key would start a shell that fails the same way.
          act(() => h.typeInto("x"));
          await advance(60_000);
          expect(createShellSession).toHaveBeenCalledTimes(1);
          await act(async () => {
            screen.getByRole("button", { name: "Start a new shell" }).click();
          });
          await advance();
          expect(createShellSession).toHaveBeenCalledTimes(2);
          expect(sockets()).toHaveLength(2);
        },
      );

      it("tries a shell that couldn't start again, then says it couldn't start", async () => {
        render(<WebShellTerminal serviceId="srv-x" />);
        await advance();
        await failEveryTry([startFailed, false]);
        expect(screen.getByRole("status")).toHaveTextContent(
          "The shell couldn't start.",
        );
        expect(statusIcon("text-red-400")).not.toBeNull();
        expect(screen.queryByText(/disconnected/)).toBeNull();
        await advance(120_000);
        expect(createShellSession).toHaveBeenCalledTimes(6);
        // As after any give-up, a key starts a new shell.
        act(() => h.typeInto("a"));
        await advance();
        expect(createShellSession).toHaveBeenCalledTimes(7);
      });

      // w38/m1053: a cron job's temporary shell must stop in 1 attempt on
      // startup failure, 90s startup timeout, or pre-output socket drop so it
      // never spawns 6 billed AppJob pods automatically, while preserving
      // explicit manual retry via "Start a new shell".
      it.each([
        ["startup failure (start_failed)", startFailed],
        [
          "90s startup timeout (start_timeout)",
          {
            type: "error",
            reason: "start_timeout",
            message:
              "the temporary shell instance did not start in time; start a new shell to try again",
          },
        ],
        [
          "instance_gone before output",
          {
            type: "error",
            reason: "instance_gone",
            message: "the instance this session ran on stopped",
          },
        ],
        ["socket close before output", null],
      ])(
        "stops an ephemeral cron shell in 1 attempt on %s without sandbox wording, and retries only on manual button click",
        async (_, frame) => {
          render(<WebShellTerminal serviceId="srv-cron" ephemeral />);
          await advance();
          expect(createShellSession).toHaveBeenCalledTimes(1);
          await act(async () => {
            lastSocket().open();
            lastSocket().frame({ type: "starting" });
            if (frame) lastSocket().frame(frame);
            else lastSocket().drop(1006);
          });
          const statusBar = screen.getByRole("status");
          expect(statusBar).toHaveTextContent("The shell couldn't start.");
          expect(statusBar.textContent?.toLowerCase()).not.toContain("sandbox");
          expect(statusIcon("text-red-400")).not.toBeNull();
          expect(statusBar).not.toHaveTextContent("Reconnecting…");
          // No automatic retries even after full reconnect backoff window.
          await advance(120_000);
          expect(createShellSession).toHaveBeenCalledTimes(1);
          expect(sockets()).toHaveLength(1);
          // A stray keystroke must not silently spin up another billed AppJob.
          act(() => h.typeInto("x"));
          await advance(60_000);
          expect(createShellSession).toHaveBeenCalledTimes(1);
          // Explicit "Start a new shell" click starts a fresh attempt.
          await act(async () => {
            screen.getByRole("button", { name: "Start a new shell" }).click();
          });
          await advance();
          expect(createShellSession).toHaveBeenCalledTimes(2);
          expect(sockets()).toHaveLength(2);
        },
      );

      it("tries a lost stream again, then says the shell disconnected", async () => {
        render(<WebShellTerminal serviceId="srv-x" />);
        await advance();
        await failEveryTry([streamLost, true]);
        expect(screen.getByRole("status")).toHaveTextContent(
          "The shell disconnected.",
        );
        expect(statusIcon("text-amber-400")).not.toBeNull();
        await advance(120_000);
        expect(createShellSession).toHaveBeenCalledTimes(6);
      });

      it.each([
        [
          "a lost stream, then tries that couldn't start",
          [
            [streamLost, true],
            [startFailed, false],
          ] as [object, boolean][],
          "The shell couldn't start.",
        ],
        [
          "tries that couldn't start, then a dropped last try",
          [
            [startFailed, false],
            [startFailed, false],
            [startFailed, false],
            [startFailed, false],
            [startFailed, false],
            [{ type: "error", message: "lost" }, false],
          ] as [object, boolean][],
          "The shell disconnected.",
        ],
      ])("names how the last try ended: %s", async (_, frames, line) => {
        render(<WebShellTerminal serviceId="srv-x" />);
        await advance();
        await failEveryTry(...frames);
        expect(screen.getByRole("status")).toHaveTextContent(line);
      });

      // Render's three lines, in each of the eight languages.
      const lines: [string, string, string, string][] = [
        [
          "en",
          "This image has no /bin/sh, so the shell can't start.",
          "The shell couldn't start.",
          "The shell disconnected.",
        ],
        [
          "zh",
          "此镜像中没有 /bin/sh，因此无法启动 Shell。",
          "无法启动 Shell。",
          "Shell 已断开连接。",
        ],
        [
          "ko",
          "이 이미지에는 /bin/sh가 없어 셸을 시작할 수 없습니다.",
          "셸을 시작하지 못했습니다.",
          "셸 연결이 끊어졌습니다.",
        ],
        [
          "ja",
          "このイメージには /bin/sh がないため、シェルを開始できません。",
          "シェルを開始できませんでした。",
          "シェルの接続が切れました。",
        ],
        [
          "es",
          "Esta imagen no tiene /bin/sh, así que el shell no puede iniciarse.",
          "No se pudo iniciar el shell.",
          "El shell se desconectó.",
        ],
        [
          "pt",
          "Esta imagem não tem /bin/sh, então o shell não pode ser iniciado.",
          "Não foi possível iniciar o shell.",
          "O shell foi desconectado.",
        ],
        [
          "ru",
          "В этом образе нет /bin/sh, поэтому оболочку нельзя запустить.",
          "Не удалось запустить оболочку.",
          "Соединение с оболочкой прервано.",
        ],
        [
          "de",
          "Dieses Image hat kein /bin/sh, daher kann die Shell nicht starten.",
          "Die Shell konnte nicht gestartet werden.",
          "Die Verbindung zur Shell wurde getrennt.",
        ],
      ];
      it.each(lines)(
        "says each line in %s",
        async (lang, noShellLine, couldntStartLine, disconnectedLine) => {
          await switchLanguage(lang);
          try {
            for (const [frames, line] of [
              [[[noShell, false]], noShellLine],
              [[[startFailed, false]], couldntStartLine],
              [[[streamLost, true]], disconnectedLine],
            ] as [[object, boolean][], string][]) {
              createShellSession.mockClear();
              const view = render(<WebShellTerminal serviceId="srv-x" />);
              await advance();
              if (frames[0]![0] === noShell) await endTry(...frames[0]!);
              else await failEveryTry(...frames);
              expect(screen.getByRole("status")).toHaveTextContent(line);
              view.unmount();
            }
          } finally {
            await i18n.changeLanguage("en");
          }
        },
      );
    });

    // A revoked permission must not turn into a storm of attempts: the try
    // after a drop mints a new ticket, the server refuses it, and that ends
    // the session.
    it("ends, and stops trying, when the next try's ticket is refused", async () => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();
      createShellSession.mockRejectedValueOnce(
        codedGraphQLError("FORBIDDEN", {}, "forbidden"),
      );
      await act(async () => lastSocket().drop());
      await advance(1000);
      expect(createShellSession).toHaveBeenCalledTimes(2);
      expect(screen.getByTestId("web-shell-mint-refused")).toHaveTextContent(
        "You don't have permission to open a shell for this service.",
      );
      expect(sockets()).toHaveLength(1);
      await advance(120_000);
      expect(createShellSession).toHaveBeenCalledTimes(2);
      expect(sockets()).toHaveLength(1);
    });

    it("Start a new shell opens a new session in the same terminal, with the count reset", async () => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();
      await act(async () => lastSocket().frame({ type: "exit", code: 0 }));
      await act(async () => {
        screen.getByRole("button", { name: "Start a new shell" }).click();
      });
      // Render's spinner and "Connecting…" at the cursor, and no bar.
      expect(starting()).toHaveTextContent("Connecting…");
      expect(bar()).toBeNull();
      await advance();
      expect(createShellSession).toHaveBeenCalledTimes(2);
      expect(lastSocket().protocols).toEqual(["bex.shell", "bex.ticket.tkt-2"]);
      expect(h.term.dispose).not.toHaveBeenCalled();
      await live();
      await act(async () => lastSocket().drop());
      await advance(1000);
      expect(createShellSession).toHaveBeenCalledTimes(3);
    });

    it("leaves a full-screen program's screen as the try starts to wait, before keys typed meanwhile", async () => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();
      h.term.buffer.active.type = "alternate";
      h.term.buffer.normal.cursorX = 4;
      try {
        await act(async () => lastSocket().drop());
        // As Render's does: a mouse report or bracketed paste the program
        // turned on would otherwise wrap a key typed while it waits.
        expect(h.writes.at(-1)).toBe(
          "\x1b[?1047l\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[!p\r\n" +
            HIDE_CURSOR,
        );
        const written = h.writes.length;
        await advance(1000);
        expect(createShellSession).toHaveBeenCalledTimes(2);
        expect(h.writes).toHaveLength(written);
      } finally {
        h.term.buffer.active.type = "normal";
        h.term.buffer.normal.cursorX = 0;
      }
    });

    it.each([
      ["exited", { type: "exit", code: 0 }],
      ["gave up", null],
    ])("a key after the shell %s starts a new shell", async (_, frame) => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();
      if (frame) {
        await act(async () => lastSocket().frame(frame));
      } else {
        for (const wait of [1000, 2000, 4000, 8000, 16000]) {
          await act(async () => lastSocket().drop());
          await advance(wait);
        }
        await act(async () => lastSocket().drop());
        expect(bar()).toHaveTextContent("The shell disconnected.");
      }
      const before = createShellSession.mock.calls.length;
      act(() => h.typeInto("a"));
      await advance();
      expect(createShellSession).toHaveBeenCalledTimes(before + 1);
      // The key starts the shell; it is not typed into it.
      expect(lastSocket().sent).toEqual([]);
      await live();
      expect(stdin(lastSocket())).toEqual([]);
    });

    it("stops trying once unmounted", async () => {
      const view = render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();
      await act(async () => lastSocket().drop());
      view.unmount();
      await advance(60_000);
      expect(createShellSession).toHaveBeenCalledTimes(1);
    });
  });

  // w1/203: a refused mint shows Render's error page in the terminal's
  // place, with the server's own reason (w4/m352) as its error.
  const refusedPage = () => screen.getByTestId("web-shell-mint-refused");
  const refusedLines = () =>
    [...refusedPage().querySelectorAll("p")].map((p) => p.textContent);
  it("shows a 409 mint refusal in Render's words, with its own reason, and does not try again", async () => {
    createShellSession.mockRejectedValueOnce(
      codedGraphQLError(
        "CONFLICT",
        {},
        "conflict: the service has no live deploy yet; deploy it first, or wait for a running deploy to go live",
      ),
    );
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    expect(refusedPage()).toHaveTextContent(
      "We were unable to launch your shell. Try refreshing the page or manually deploying your service again.",
    );
    expect(refusedPage()).toHaveTextContent(
      "Error: The service has no live deploy yet; deploy it first, or wait for a running deploy to go live",
    );
    // In the terminal's place: the terminal is kept, hidden, with no bar.
    expect(refusedPage().closest("[data-shell-box]")).toHaveAttribute(
      "data-shell-box",
      "page",
    );
    expect(bar()).toBeNull();
    expect(starting()).toBeNull();
    await advance(60_000);
    expect(createShellSession).toHaveBeenCalledTimes(1);
    expect(sockets()).toHaveLength(0);
  });

  // Render reads any 403 as `forbidden`: a protected environment's coded
  // refusal of a non-Admin (w4/728) too.
  it.each([
    ["a refused caller", codedGraphQLError("FORBIDDEN", {}, "forbidden")],
    [
      "a protected environment's non-Admin",
      codedGraphQLError(
        "PROTECTED_ENVIRONMENT_ADMIN_REQUIRED",
        { environmentId: "evm-1" },
        "only workspace Admins can open a shell in a protected environment",
      ),
    ],
  ])("says %s may not open a shell, in Render's words", async (_, err) => {
    createShellSession.mockRejectedValueOnce(err);
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    // Render's permission block (w1/253), the same for both: its `startShell`
    // refusal reads no permission level.
    expect(refusedLines()).toEqual([
      "Shell access is limited",
      "You don't have permission to open a shell for this service.",
    ]);
    expect(refusedPage()).not.toHaveTextContent(/Error:|only workspace/);
    expect(sockets()).toHaveLength(0);
  });

  it("gives no error line for a mint failure with no reason of its own", async () => {
    createShellSession.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    expect(refusedPage()).toHaveTextContent(
      "We were unable to launch your shell. Try refreshing the page or manually deploying your service again.",
    );
    expect(refusedPage()).not.toHaveTextContent(/Error:|Failed to fetch/);
  });

  // w1/m691: the page moves to another instance, whether the shell could not
  // open on this one or it stopped under an open one.
  it.each([
    ["at connect", false],
    ["under an open session", true],
  ])("reports its instance gone %s, once", async (_, open) => {
    const onInstanceGone = vi.fn();
    render(
      <WebShellTerminal
        serviceId="srv-x"
        instanceId="srv-x-pod01"
        onInstanceGone={onInstanceGone}
      />,
    );
    await advance();
    if (open) await live();
    await act(async () => {
      lastSocket().frame({
        type: "error",
        reason: "instance_gone",
        message: "gone",
      });
      lastSocket().drop(1000);
    });
    expect(onInstanceGone).toHaveBeenCalledExactlyOnceWith("srv-x-pod01");
  });

  it.each([
    ["another end", "srv-x-pod01", { reason: "revoked" }],
    ["a refusal with no reason", "srv-x-pod01", {}],
    ["a shell that names no instance", undefined, { reason: "instance_gone" }],
  ])("reports none gone for %s", async (_, instanceId, frame) => {
    const onInstanceGone = vi.fn();
    render(
      <WebShellTerminal
        serviceId="srv-x"
        instanceId={instanceId}
        onInstanceGone={onInstanceGone}
      />,
    );
    await advance();
    await live();
    await act(async () =>
      lastSocket().frame({ type: "error", message: "why", ...frame }),
    );
    expect(onInstanceGone).not.toHaveBeenCalled();
  });

  it("explains when the browser transport is unconfigured (503)", async () => {
    createShellSession.mockRejectedValueOnce(
      new ShellUnavailableError("web shell transport not configured"),
    );
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    // The command is in the header, above the terminal (w1/198).
    expect(refusedPage()).toHaveTextContent(
      "Error: The in-browser shell isn't enabled on this platform. Use the SSH command above instead.",
    );
    expect(sockets()).toHaveLength(0);
  });

  it("says why a ticket was refused in each of the eight languages", async () => {
    const words: Record<string, [string, string, string]> = {
      en: [
        "Shell access is limited",
        "You don't have permission to open a shell for this service.",
        "Error: The service has no live deploy yet",
      ],
      de: [
        "Shell-Zugriff ist eingeschränkt",
        "Du hast keine Berechtigung, für diesen Service eine Shell zu öffnen.",
        "Fehler: The service has no live deploy yet",
      ],
      es: [
        "El acceso a shell está limitado",
        "No tienes permiso para abrir un shell en este servicio.",
        "Error: The service has no live deploy yet",
      ],
      ja: [
        "シェルアクセスは制限されています",
        "このサービスでシェルを開く権限がありません。",
        "エラー: The service has no live deploy yet",
      ],
      ko: [
        "셸 액세스가 제한되어 있습니다",
        "이 서비스에서 셸을 열 권한이 없습니다.",
        "오류: The service has no live deploy yet",
      ],
      pt: [
        "O acesso ao shell é limitado",
        "Você não tem permissão para abrir um shell neste serviço.",
        "Erro: The service has no live deploy yet",
      ],
      ru: [
        "Доступ к оболочке ограничен",
        "У вас нет прав на открытие оболочки для этого сервиса.",
        "Ошибка: The service has no live deploy yet",
      ],
      zh: [
        "Shell 访问受限",
        "你没有为此服务打开 Shell 的权限。",
        "错误：The service has no live deploy yet",
      ],
    };
    try {
      for (const [lang, [title, forbiddenLine, errorLine]] of Object.entries(
        words,
      )) {
        await switchLanguage(lang);
        createShellSession.mockRejectedValueOnce(
          codedGraphQLError("FORBIDDEN", {}, "forbidden"),
        );
        const first = render(<WebShellTerminal serviceId="srv-x" />);
        await advance();
        expect(refusedLines()).toEqual([title, forbiddenLine]);
        first.unmount();
        createShellSession.mockRejectedValueOnce(
          codedGraphQLError(
            "CONFLICT",
            {},
            "conflict: the service has no live deploy yet",
          ),
        );
        const second = render(<WebShellTerminal serviceId="srv-x" />);
        await advance();
        expect(refusedPage()).toHaveTextContent(errorLine);
        expect(refusedPage().querySelector("p")!.textContent).toBe(
          i18n.t("services.shellRefusedGeneric"),
        );
        second.unmount();
      }
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  it("starts over at Connecting when pointed at another service", async () => {
    const { rerender } = render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    await live();
    expect(starting()).toBeNull();

    rerender(<WebShellTerminal serviceId="srv-y" />);
    expect(starting()).toHaveTextContent("Connecting…");
    await advance();
    expect(createShellSession).toHaveBeenLastCalledWith("srv-y", undefined);
  });
});
