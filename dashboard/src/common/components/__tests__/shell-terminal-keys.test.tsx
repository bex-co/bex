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
import type { SandboxDrawerTab } from "@/features/sandbox-group-pages/lib/drawer-tabs";
import { SandboxGroupDetailProvider } from "@/features/sandbox-group-pages/lib/group-detail";

// w3-routine/377, w3-routine/378: who gets a key typed in the two sheets that
// hold a terminal, and who has the keyboard as its shell opens. Radix and
// xterm.js both listen for it, so both are the real ones here, and only the
// WebSocket is a fake.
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

function SandboxSheet({ at = "shell" }: { at?: SandboxDrawerTab }) {
  const [open, setOpen] = useState(true);
  const [tab, setTab] = useState(at);
  const group = { id: "sbg-dc44tha9086ovmjtv6c0", ownerId: "tea-a" };
  return open ? (
    <ApolloProvider client={bexApi}>
      <SandboxGroupDetailProvider
        value={{ group: group as never, refetch: vi.fn() }}
      >
        <SandboxDrawer
          sandboxId="sbx-0000000000000000000a"
          tab={tab}
          onTabChange={setTab}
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

/** The WebSocket of the shell that starts, which has not opened yet. */
async function connecting() {
  await waitFor(() => expect(FakeWebSocket.last).toBeDefined());
  return FakeWebSocket.last!;
}
function opens(ws: FakeWebSocket) {
  act(() => {
    ws.readyState = FakeWebSocket.OPEN;
    ws.onopen?.();
  });
}
const says = (ws: FakeWebSocket, frame: object) =>
  act(() => ws.onmessage?.({ data: JSON.stringify(frame) }));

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
  async function openShell() {
    render(<Sheet />);
    const ws = await connecting();
    opens(ws);
    return ws;
  }

  it("go to the shell once it has opened, with no click", async () => {
    render(<Sheet />);
    const ws = await connecting();
    opens(ws);
    expect(terminal()).toHaveFocus();
    await userEvent.keyboard("ls");
    expect(ws.typed).toBe("ls");
  });

  it("stay with the control the person went to before the shell opened", async () => {
    render(<Sheet />);
    const ws = await connecting();
    act(() => terminal().focus());
    await userEvent.tab();
    expect(close()).toHaveFocus();
    opens(ws);
    expect(close()).toHaveFocus();
  });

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
    render(<Sheet />);
    const ws = await connecting();
    expect(type(KEYS.tab)).toBe(true);
    type(KEYS.escape);
    await closed();
    expect(ws.typed).toBe("");
  });

  it("are the sheet's once the shell has ended", async () => {
    const ws = await openShell();
    says(ws, { type: "exit", code: 0 });
    expect(type(KEYS.tab)).toBe(true);
    type(KEYS.escape);
    await closed();
    expect(ws.typed).toBe("");
  });
});

describe("the focus as a sandbox's shell opens", () => {
  const shellTab = () => screen.getByRole("tab", { name: "Shell" });

  it("goes from the Shell tab to the terminal, and to each new shell's", async () => {
    render(<SandboxSheet at="events" />);
    await userEvent.click(shellTab());
    const first = await connecting();
    expect(shellTab()).toHaveFocus();
    opens(first);
    expect(terminal()).toHaveFocus();

    says(first, { type: "exit", code: 0 });
    FakeWebSocket.last = undefined;
    await userEvent.click(
      screen.getByRole("button", { name: "Start a new shell" }),
    );
    const second = await connecting();
    expect(terminal()).not.toHaveFocus();
    opens(second);
    expect(terminal()).toHaveFocus();
  });

  it("goes there from the Shell tab that an arrow key chose", async () => {
    render(<SandboxSheet at="logs" />);
    act(() => screen.getByRole("tab", { name: "Logs" }).focus());
    await userEvent.keyboard("{ArrowRight}");
    const ws = await connecting();
    opens(ws);
    expect(terminal()).toHaveFocus();
  });

  it("stays in the drawer's menu", async () => {
    render(<SandboxSheet at="events" />);
    await userEvent.click(shellTab());
    const ws = await connecting();
    await userEvent.click(
      screen.getByRole("button", { name: "Sandbox actions" }),
    );
    opens(ws);
    expect(screen.getByRole("menu")).toContainElement(
      document.activeElement as HTMLElement,
    );
  });
});

it("a session's Terminal takes the focus once its sandbox is up, not while it starts", async () => {
  render(<SessionSheet />);
  const ws = await connecting();
  says(ws, { type: "starting" });
  opens(ws);
  expect(close()).toHaveFocus();
  says(ws, { type: "ready" });
  expect(terminal()).toHaveFocus();
});
