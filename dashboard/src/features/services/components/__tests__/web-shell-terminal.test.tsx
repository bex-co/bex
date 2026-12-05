import { act, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ServiceShellCardsSkeleton } from "@/common/components/route-skeletons";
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
    open: () => {},
    onData: (cb: (d: string) => void) => {
      dataCb = cb;
    },
    write: (d: Uint8Array | string) => {
      writes.push(d);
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
  Terminal: function Terminal() {
    return h.term;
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

/** Runs pending promises and any timer due within `ms`, inside act. */
async function advance(ms = 0) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

/** Opens the current socket and has the shell write its prompt. */
async function live() {
  await act(async () => {
    lastSocket().open();
    lastSocket().output("$ ");
  });
}

let visibility: DocumentVisibilityState = "visible";

beforeEach(() => {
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
  it("mints a ticket and opens the gateway WebSocket carrying it in a subprotocol, never the URL", async () => {
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    expect(createShellSession).toHaveBeenCalledWith("srv-x", undefined);
    const ws = lastSocket();
    // w1/042 L8: the URL lands in the edge proxy's access log, so the ticket
    // must ride the Sec-WebSocket-Protocol offer instead.
    expect(ws.url).toBe("wss://ssh.bex.co/shell");
    expect(ws.protocols).toEqual(["bex.shell", "bex.ticket.tkt-1"]);
    expect(screen.getByRole("status")).toHaveTextContent(
      "Connecting to a running instance…",
    );
    await act(async () => ws.open());
    // On open it sends an initial resize control frame.
    expect(
      ws.sent.some(
        (m) => typeof m === "string" && m.includes('"type":"resize"'),
      ),
    ).toBe(true);
    // Connected once the shell writes: the gateway can still refuse after
    // the socket opens.
    expect(screen.getByRole("status")).not.toHaveTextContent("Connected");
    await act(async () => ws.output("$ "));
    expect(screen.getByRole("status")).toHaveTextContent("Connected");
  });

  it("draws the terminal over its status bar in the box its frames use", async () => {
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    // ShellFrame: the box the loading frame and the panel's waits draw, at
    // Render's height in the page (w1/m763).
    expect(screen.getByRole("status").parentElement).toHaveAttribute(
      "data-shell-box",
      "page",
    );
  });

  // w1/200: the route's frame and the terminal reserve the same space for the
  // box and its bar at every step, so a status that comes, goes or wraps
  // moves neither the page nor the terminal's bottom.
  it("keeps its frame's box and bar at every step, with a long line clamped", async () => {
    const space = (box: Element) => ({
      box: box.className,
      height: (box as HTMLElement).style.height,
      terminal: box.firstElementChild!.className,
      bar: box.querySelector(':scope > [role="status"]')!.className,
    });
    const frame = render(
      <ServiceShellCardsSkeleton access={{ eligible: true }} />,
    );
    const reserved = space(
      frame.container.querySelector('[data-shell-box="page"]')!,
    );
    frame.unmount();
    // A height of its own, not a least one its line can outgrow.
    expect(reserved.bar.split(" ")).toEqual(
      expect.arrayContaining([
        "h-[49px]",
        "max-lg:h-[61px]",
        "pointer-coarse:h-[61px]",
      ]),
    );
    expect(reserved.bar).not.toMatch(/min-h-/);

    render(<WebShellTerminal serviceId="srv-x" />);
    const status = () => screen.getByRole("status");
    const step = (line: string) => {
      expect(status()).toHaveTextContent(line);
      expect(space(status().parentElement!)).toEqual(reserved);
      // At most the bar's two lines, whatever the language or the width.
      expect(within(status()).getByText(line)).toHaveClass("line-clamp-2");
    };
    await advance();
    step("Connecting to a running instance…");
    await live();
    step("Connected");
    await act(async () => lastSocket().drop(1006));
    step("Reconnecting…");
    await advance(1000);
    await live();
    const ineligible =
      "This service no longer has shell access (its plan or type changed), which ended this session.";
    await act(async () =>
      lastSocket().frame({ type: "error", reason: "ineligible" }),
    );
    step(ineligible);
    // A clamped line's tooltip holds all of it.
    expect(within(status()).getByText(ineligible)).toHaveAttribute(
      "title",
      ineligible,
    );

    createShellSession.mockRejectedValueOnce(
      new ShellUnavailableError("web shell transport not configured"),
    );
    await act(async () => {
      screen.getByRole("button", { name: "Start a new shell" }).click();
    });
    await advance();
    step(
      "The in-browser shell isn't enabled on this platform. Use the SSH command below instead.",
    );
  });

  // w1/m763: Render's Maximize moves the box; the session goes on.
  it("refits and focuses the same session after each toggle of Maximize", async () => {
    const { rerender } = render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    await live();
    const box = screen.getByRole("status").parentElement!;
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
    expect(screen.getByRole("status").parentElement).toBe(box);
    expect(box).toHaveAttribute("data-shell-box", "page");
    expect(h.term.focus).toHaveBeenCalledTimes(2);
    expect(resizes()).toBe(before + 2);
    // One ticket, one socket, one terminal across both toggles.
    expect(createShellSession).toHaveBeenCalledTimes(1);
    expect(sockets()).toHaveLength(1);
    expect(h.term.dispose).not.toHaveBeenCalled();
  });

  it("reports a refused ticket mint, and a new shell tried after it", async () => {
    const onRefusedChange = vi.fn();
    createShellSession.mockRejectedValueOnce(
      codedGraphQLError("FORBIDDEN", {}, "forbidden"),
    );
    render(
      <WebShellTerminal serviceId="srv-x" onRefusedChange={onRefusedChange} />,
    );
    await advance();
    expect(onRefusedChange).toHaveBeenCalledExactlyOnceWith(true);
    await act(async () => {
      screen.getByRole("button", { name: "Start a new shell" }).click();
    });
    expect(onRefusedChange).toHaveBeenLastCalledWith(false);
    await advance();
    await live();
    expect(onRefusedChange).toHaveBeenCalledTimes(2);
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
    expect(
      h.writes.map((w) => new TextDecoder().decode(w as Uint8Array)),
    ).toEqual(["$ "]);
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
      const write = vi
        .spyOn(h.term, "write")
        .mockImplementation(() => void sentAtWrite.push(stdin(ws)));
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
        lastSocket().frame({ type: "error", reason: "revoked" });
      });
      expect(screen.getByRole("status")).toHaveTextContent(
        "Your access to this service ended.",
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
      expect(screen.getByRole("status")).toHaveTextContent("Forbidden");
      await act(async () => {
        screen.getByRole("button", { name: "Start a new shell" }).click();
      });
      await advance();
      await live();
      expect(sockets()).toHaveLength(1);
      expect(stdin(lastSocket())).toEqual([]);
    });
  });

  describe("reconnecting (w1/m692, Render's rule)", () => {
    it("tries again after 1, 2, 4, 8 and 16 s, with a new ticket each time, then gives up", async () => {
      render(<WebShellTerminal serviceId="srv-x" />);
      await advance();
      await live();

      for (const [n, wait] of [1000, 2000, 4000, 8000, 16000].entries()) {
        await act(async () => lastSocket().drop());
        expect(screen.getByRole("status")).toHaveTextContent("Reconnecting…");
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

    // w4/m352: these keep bex's own sentences, in the reader's language.
    const finalReasons: [string, string, string][] = [
      [
        "revoked",
        "Your access to this service ended.",
        "你对此服务的访问权限已结束。",
      ],
      [
        "suspended",
        "The service was suspended, which ended this session. Resume it to open a new one.",
        "服务已暂停，此会话随之结束。恢复服务后即可打开新会话。",
      ],
      [
        "ineligible",
        "This service no longer has shell access (its plan or type changed), which ended this session.",
        "此服务已不再支持 Shell 访问（其实例类型或服务类型已变更），此会话随之结束。",
      ],
    ];
    it.each(finalReasons)(
      "ends for good when the gateway says %s, in en and zh",
      async (reason, en, zh) => {
        const frame = {
          type: "error",
          reason,
          message: "the gateway's english sentence",
        };
        const view = render(<WebShellTerminal serviceId="srv-x" />);
        await advance();
        await live();
        await act(async () => lastSocket().frame(frame));
        expect(screen.getByRole("status")).toHaveTextContent(en);
        expect(screen.queryByText(/english sentence/)).toBeNull();
        await advance(60_000);
        expect(createShellSession).toHaveBeenCalledTimes(1);
        // A key does not start one; only the button does.
        act(() => h.typeInto("x"));
        await advance();
        expect(createShellSession).toHaveBeenCalledTimes(1);
        view.unmount();

        const i18n = (await import("@/i18n/init")).default;
        await i18n.changeLanguage("zh");
        try {
          render(<WebShellTerminal serviceId="srv-x" />);
          await advance();
          await live();
          await act(async () => lastSocket().frame(frame));
          expect(screen.getByRole("status")).toHaveTextContent(zh);
          expect(
            screen.getByRole("button", { name: "启动新的 Shell" }),
          ).toBeInTheDocument();
        } finally {
          await i18n.changeLanguage("en");
        }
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
      expect(screen.getByRole("status")).toHaveTextContent("Forbidden");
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
      expect(screen.getByRole("status")).toHaveTextContent(
        "Connecting to a running instance…",
      );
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
          "\x1b[?1047l\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[!p\r\n",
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
        expect(screen.getByRole("status")).toHaveTextContent(
          "The shell disconnected.",
        );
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

  // w4/m352: a refused mint shows the server's own sentence, not generic copy.
  it("shows a 409 mint refusal's own reason, and does not try again", async () => {
    createShellSession.mockRejectedValueOnce(
      codedGraphQLError(
        "CONFLICT",
        {},
        "conflict: the service has no running instance yet; wait for the current deploy to go live",
      ),
    );
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    expect(screen.getByRole("status")).toHaveTextContent(
      "The service has no running instance yet; wait for the current deploy to go live",
    );
    expect(screen.queryByText("The shell couldn't start.")).toBeNull();
    await advance(60_000);
    expect(createShellSession).toHaveBeenCalledTimes(1);
    expect(sockets()).toHaveLength(0);
  });

  // w4/728: a protected environment's coded refusal of a non-Admin reads as
  // Render's admin-only reason, not the server's words.
  it("reads a protected environment's mint refusal as admin-only", async () => {
    createShellSession.mockRejectedValueOnce(
      codedGraphQLError(
        "PROTECTED_ENVIRONMENT_ADMIN_REQUIRED",
        { environmentId: "evm-1" },
        "only workspace Admins can open a shell in a protected environment",
      ),
    );
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    expect(screen.getByRole("status")).toHaveTextContent(
      "This action is limited to admins.",
    );
    expect(screen.queryByText(/only workspace Admins/)).toBeNull();
    expect(sockets()).toHaveLength(0);
  });

  it("says Render's The shell couldn't start. for a mint failure with no reason", async () => {
    createShellSession.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    expect(screen.getByRole("status")).toHaveTextContent(
      "The shell couldn't start.",
    );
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
    expect(screen.getByRole("status")).toHaveTextContent(
      /isn't enabled on this platform/i,
    );
    expect(sockets()).toHaveLength(0);
  });

  it("starts over at Connecting when pointed at another service", async () => {
    const { rerender } = render(<WebShellTerminal serviceId="srv-x" />);
    await advance();
    await live();
    expect(screen.getByRole("status")).toHaveTextContent("Connected");

    rerender(<WebShellTerminal serviceId="srv-y" />);
    expect(screen.getByRole("status")).toHaveTextContent(
      "Connecting to a running instance…",
    );
    await advance();
    expect(createShellSession).toHaveBeenLastCalledWith("srv-y", undefined);
  });
});
