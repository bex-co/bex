import { act, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { SandboxShellTab } from "@/features/sandbox-group-pages/components/sandbox-shell-tab";
import type { SandboxRow } from "@/features/sandbox-group-pages/hooks/use-group-pages";

// w8-routine/504: the drawer's Shell closes a session that had no input and
// no output for the sandbox's idle timeout, as Render's does, so a forgotten
// tab lets the sandbox suspend. xterm.js is replaced with a spy and the
// WebSocket with a fake; the clock is faked once the socket exists.
const h = vi.hoisted(() => {
  let dataCb: (d: string) => void = () => {};
  return {
    term: {
      loadAddon: () => {},
      unicode: { activeVersion: "6" },
      open: () => {},
      attachCustomKeyEventHandler: () => {},
      focus: () => {},
      onData: (cb: (d: string) => void) => {
        dataCb = cb;
      },
      write: () => {},
      dispose: () => {},
      cols: 100,
      rows: 30,
    },
    typeInto: (d: string) => dataCb(d),
  };
});

vi.mock("@xterm/xterm", () => ({
  Terminal: function Terminal() {
    return h.term;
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

class FakeWebSocket {
  static OPEN = 1;
  static instances: FakeWebSocket[] = [];
  readyState = 0;
  closed = false;
  onopen: (() => void) | null = null;
  onmessage: ((e: { data: unknown }) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  constructor(
    readonly url: string,
    readonly protocols: string[],
  ) {
    FakeWebSocket.instances.push(this);
  }
  send() {}
  close() {
    this.closed = true;
    this.readyState = 3;
  }
  output(text: string) {
    this.onmessage?.({ data: new TextEncoder().encode(text).buffer });
  }
}

const GROUP_ID = "sbg-dc44tha9086ovmjtv6c0";

/** A bex-api that lets the caller open a shell and mints its ticket. */
function client() {
  const link = new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        observer.next(
          operation.operationName === "sandboxGroupShellPermission"
            ? {
                data: {
                  sandboxGroup: {
                    __typename: "SandboxGroup",
                    id: GROUP_ID,
                    permissions: {
                      __typename: "SandboxGroupPermissions",
                      accessShell: {
                        __typename: "PermissionResult",
                        permissionLevel: "ALLOWED",
                        message: null,
                      },
                    },
                  },
                },
              }
            : {
                data: {
                  createSandboxShellSession: {
                    __typename: "SandboxShellSession",
                    url: "wss://ssh.bex.co/shell",
                    expiresAt: "2026-12-24T12:01:30Z",
                    ticket: "tkt",
                  },
                },
              },
        );
        observer.complete();
      }),
  );
  return new ApolloClient({ link, cache: new InMemoryCache() });
}

/** Opens the Shell of a running sandbox with this idle timeout, and its
 *  socket, on a fake clock. */
async function openShell(idleTimeoutSeconds: number | null) {
  const sandbox = {
    id: "sbx-0000000000000000000a",
    status: "running",
    idleTimeoutSeconds,
  } as SandboxRow;
  render(
    <ApolloProvider client={client()}>
      <SandboxShellTab sandbox={sandbox} groupId={GROUP_ID} />
    </ApolloProvider>,
  );
  const ws = await waitFor(() => {
    expect(FakeWebSocket.instances).toHaveLength(1);
    return FakeWebSocket.instances[0]!;
  });
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] });
  act(() => {
    ws.readyState = FakeWebSocket.OPEN;
    ws.onopen?.();
  });
  return ws;
}

const seconds = (n: number) => act(() => vi.advanceTimersByTime(n * 1000));
const idleLine = (duration: string) =>
  `Closed after ${duration} without activity, so the sandbox can suspend.`;

beforeEach(() => {
  FakeWebSocket.instances = [];
  vi.stubGlobal("WebSocket", FakeWebSocket);
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("SandboxShellTab's idle close (w8-routine/504)", () => {
  it.each([
    [60, "1m"],
    [5400, "1h 30m"],
  ])(
    "closes a shell quiet for the sandbox's %is idle timeout, in Render's words",
    async (timeout, duration) => {
      const ws = await openShell(timeout);
      seconds(timeout - 30);
      expect(ws.closed).toBe(false);
      expect(screen.getByText("Connected")).toBeInTheDocument();

      seconds(30);
      expect(ws.closed).toBe(true);
      expect(screen.getByText(idleLine(duration))).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Start a new shell" }),
      ).toBeInTheDocument();

      // The socket's own close event, which follows, keeps the reason.
      act(() => ws.onclose?.());
      expect(screen.getByText(idleLine(duration))).toBeInTheDocument();
    },
  );

  it("restarts its clock on input and on output", async () => {
    const ws = await openShell(60);
    seconds(50);
    act(() => h.typeInto("l"));
    seconds(50); // the look at 90 s finds 40 s since the key
    expect(ws.closed).toBe(false);
    ws.output("total 0\r\n");
    seconds(50); // the look at 150 s finds 50 s since the output
    expect(ws.closed).toBe(false);
    seconds(30); // the look at 180 s finds 80 s without either
    expect(ws.closed).toBe(true);
    expect(screen.getByText(idleLine("1m"))).toBeInTheDocument();
  });

  it.each([0, null])(
    "never closes the shell of a sandbox whose idle timeout is %s",
    async (timeout) => {
      const ws = await openShell(timeout);
      seconds(5 * 3600);
      expect(ws.closed).toBe(false);
      expect(screen.queryByText(/without activity/)).toBeNull();
    },
  );

  it("leaves a shell that exited as it ended", async () => {
    const ws = await openShell(60);
    act(() =>
      ws.onmessage?.({ data: JSON.stringify({ type: "exit", code: 0 }) }),
    );
    seconds(120);
    expect(screen.getByText("The shell exited.")).toBeInTheDocument();
    expect(screen.queryByText(/without activity/)).toBeNull();
  });
});
