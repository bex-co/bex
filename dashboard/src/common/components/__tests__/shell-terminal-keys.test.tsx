import { useState } from "react";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SessionTerminalSheet } from "@/features/agent-sessions/components/session-terminal-sheet";
import type { AgentSessionView } from "@/features/agent-sessions/types";
import { SandboxDrawer } from "@/features/sandbox-group-pages/components/sandbox-drawer";
import { SandboxGroupDetailProvider } from "@/features/sandbox-group-pages/lib/group-detail";

// w3-routine/377: who gets a key typed in the two sheets that hold a terminal.
// Radix and xterm.js both listen for it, so both are the real ones here, and
// only the WebSocket is a fake.
const ticket = { ticket: "tkt", url: "wss://ssh.bex.co/shell" };

vi.mock(
  "@/features/agent-sessions/hooks/use-agent-session-terminal",
  async (importOriginal) => {
    const createTerminal = async () => ticket;
    return {
      ...(await importOriginal<object>()),
      useAgentSessionTerminal: () => ({ createTerminal }),
    };
  },
);
vi.mock(
  "@/features/sandbox-group-pages/hooks/use-group-pages",
  async (importOriginal) => ({
    ...(await importOriginal<object>()),
    useSandboxDetails: () => ({
      sandbox: {
        id: "sbx-0000000000000000000a",
        name: "alpha",
        status: "running",
        sandboxGroupId: "sbg-dc44tha9086ovmjtv6c0",
      },
      loading: false,
      notFound: false,
    }),
    useSandboxEvents: () => ({ events: [] }),
  }),
);

class FakeWebSocket {
  static OPEN = 1;
  static last: FakeWebSocket | undefined;
  readyState = 0;
  typed = "";
  onopen: (() => void) | null = null;
  onmessage: ((e: { data: unknown }) => void) | null = null;
  constructor() {
    FakeWebSocket.last = this;
  }
  send(data: unknown) {
    if (typeof data !== "string") {
      this.typed += new TextDecoder().decode(data as ArrayBufferView);
    }
  }
  close() {
    this.readyState = 3;
  }
}

const bexApi = new ApolloClient({
  cache: new InMemoryCache(),
  link: new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        observer.next({
          data:
            operation.operationName === "sandboxGroupShellPermission"
              ? {
                  sandboxGroup: {
                    __typename: "SandboxGroup",
                    id: "sbg-dc44tha9086ovmjtv6c0",
                    permissions: {
                      __typename: "SandboxGroupPermissions",
                      accessShell: {
                        __typename: "PermissionResult",
                        permissionLevel: "ALLOWED",
                        message: null,
                      },
                    },
                  },
                }
              : {
                  createSandboxShellSession: {
                    __typename: "SandboxShellSession",
                    expiresAt: "2027-01-01T00:01:30Z",
                    ...ticket,
                  },
                },
        });
        observer.complete();
      }),
  ),
});

function SessionSheet() {
  const [open, setOpen] = useState(true);
  return (
    <SessionTerminalSheet
      session={{ id: "ags-1", phase: "running" } as AgentSessionView}
      open={open}
      onOpenChange={setOpen}
    />
  );
}

function SandboxSheet() {
  const [open, setOpen] = useState(true);
  const group = { id: "sbg-dc44tha9086ovmjtv6c0", ownerId: "tea-a" };
  return open ? (
    <ApolloProvider client={bexApi}>
      <SandboxGroupDetailProvider
        value={{ group: group as never, refetch: vi.fn() }}
      >
        <SandboxDrawer
          sandboxId="sbx-0000000000000000000a"
          tab="shell"
          onTabChange={vi.fn()}
          onClose={() => setOpen(false)}
          onChanged={vi.fn()}
          logs={{ search: {}, onChange: vi.fn(), onView: vi.fn() }}
        />
      </SandboxGroupDetailProvider>
    </ApolloProvider>
  ) : null;
}

const KEYS = {
  escape: { key: "Escape", code: "Escape", keyCode: 27 },
  tab: { key: "Tab", code: "Tab", keyCode: 9 },
  leave: {
    key: "M",
    code: "KeyM",
    keyCode: 77,
    ctrlKey: true,
    shiftKey: true,
  },
};

const terminal = () => screen.getByRole("textbox", { name: "Terminal input" });
const close = () => screen.getByRole("button", { name: "Close" });
const closed = () =>
  waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());

/** Presses a key in the terminal: true when the browser still acts on it. */
function type(key: object) {
  act(() => terminal().focus());
  return fireEvent.keyDown(terminal(), key);
}

beforeEach(() => {
  FakeWebSocket.last = undefined;
  vi.stubGlobal("WebSocket", FakeWebSocket);
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe.each([
  ["a session's Terminal", SessionSheet],
  ["a sandbox's Shell", SandboxSheet],
])("the keys of %s", (_, Sheet) => {
  /** The sheet over a WebSocket that has not opened yet. */
  async function connecting() {
    render(<Sheet />);
    await waitFor(() => expect(FakeWebSocket.last).toBeDefined());
    return FakeWebSocket.last!;
  }
  async function openShell() {
    const ws = await connecting();
    act(() => {
      ws.readyState = FakeWebSocket.OPEN;
      ws.onopen?.();
    });
    return ws;
  }

  it("go to an open shell, Escape and Tab included", async () => {
    const ws = await openShell();
    type(KEYS.escape);
    expect(type(KEYS.tab)).toBe(false);
    type({ ...KEYS.tab, shiftKey: true });
    expect(ws.typed).toBe("\x1b\t\x1b[Z");
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(terminal()).toHaveFocus();
  });

  it("leave the terminal for Close with Ctrl+Shift+M, which it says", async () => {
    const ws = await openShell();
    expect(terminal()).toHaveAccessibleDescription(
      "Press Ctrl+Shift+M to leave the terminal",
    );
    expect(type(KEYS.leave)).toBe(false);
    expect(close()).toHaveFocus();
    expect(ws.typed).toBe("");

    // A Russian layout has another letter on that key.
    type({ ...KEYS.leave, key: "Ь" });
    expect(close()).toHaveFocus();

    await userEvent.keyboard("{Escape}");
    await closed();
  });

  it("are the sheet's before the shell opens", async () => {
    const ws = await connecting();
    expect(type(KEYS.tab)).toBe(true);
    type(KEYS.escape);
    await closed();
    expect(ws.typed).toBe("");
  });

  it("are the sheet's once the shell has ended", async () => {
    const ws = await openShell();
    act(() =>
      ws.onmessage?.({ data: JSON.stringify({ type: "exit", code: 0 }) }),
    );
    expect(type(KEYS.tab)).toBe(true);
    type(KEYS.escape);
    await closed();
    expect(ws.typed).toBe("");
  });
});
