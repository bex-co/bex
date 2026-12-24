import { useEffect, useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import type { ShellTicket } from "@/common/components/shell-terminal";

// The terminal itself (xterm.js, the WebSocket) has its own tests: here it
// mints as the real one does and shows the ticket, or the refusal in the
// tab's words.
vi.mock("@/common/components/shell-terminal", () => ({
  ShellTerminal: ({
    mint,
    mintErrorMessage,
  }: {
    mint: () => Promise<ShellTicket>;
    mintErrorMessage: (err: unknown) => string;
  }) => {
    const [shown, setShown] = useState("");
    useEffect(() => {
      mint().then(
        (ticket) => setShown(`open ${ticket.url} ${ticket.ticket}`),
        (err: unknown) => setShown(mintErrorMessage(err)),
      );
    }, [mint, mintErrorMessage]);
    return <p data-testid="terminal">{shown}</p>;
  },
}));

import { SandboxShellTab } from "@/features/sandbox-group-pages/components/sandbox-shell-tab";
import type { SandboxRow } from "@/features/sandbox-group-pages/hooks/use-group-pages";

const GROUP_ID = "sbg-dc44tha9086ovmjtv6c0";
const SANDBOX = {
  id: "sbx-0000000000000000000a",
  status: "running",
} as SandboxRow;

type Answer = { data: unknown } | { errors: unknown[] };

/** A bex-api that answers the permission and the mint as told, and records
 *  each operation it is sent. */
function shellApi(
  access: { permissionLevel: string; message: string | null },
  mint: Answer,
) {
  const sent: Array<{ name: string; variables: Record<string, unknown> }> = [];
  const link = new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        sent.push({
          name: operation.operationName ?? "",
          variables: operation.variables,
        });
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
                        ...access,
                      },
                    },
                  },
                },
              }
            : (mint as never),
        );
        observer.complete();
      }),
  );
  return {
    client: new ApolloClient({ link, cache: new InMemoryCache() }),
    sent,
  };
}

const ALLOWED = { permissionLevel: "ALLOWED", message: null };
const TICKET: Answer = {
  data: {
    createSandboxShellSession: {
      __typename: "SandboxShellSession",
      url: "wss://ssh.bex.co/shell",
      expiresAt: "2026-12-24T12:01:30Z",
      ticket: "tkt",
    },
  },
};

function renderTab(api: ReturnType<typeof shellApi>, sandbox = SANDBOX) {
  render(
    <ApolloProvider client={api.client}>
      <SandboxShellTab sandbox={sandbox} groupId={GROUP_ID} />
    </ApolloProvider>,
  );
}

/** A refusal with code and bex-api's message (`message`, else "refused"),
 *  its other params beside the code. */
function refusal(
  code: string,
  { message = "refused", ...params }: Record<string, unknown> = {},
): Answer {
  return { errors: [{ message, extensions: { code, ...params } }] };
}

describe("SandboxShellTab (w8-routine/m991)", () => {
  it("opens a terminal on the ticket the sandbox's mint answers", async () => {
    const api = shellApi(ALLOWED, TICKET);
    renderTab(api);
    expect(
      await screen.findByText("open wss://ssh.bex.co/shell tkt"),
    ).toBeInTheDocument();
    expect(api.sent).toEqual([
      { name: "sandboxGroupShellPermission", variables: { id: GROUP_ID } },
      {
        name: "CreateSandboxShellSession",
        variables: { sandboxId: SANDBOX.id },
      },
    ]);
  });

  it("says shell access is limited, with the group's message, and mints nothing", async () => {
    const api = shellApi(
      {
        permissionLevel: "DENY_INSUFFICIENT_ROLE",
        message: "You don't have permission to open a shell in this sandbox.",
      },
      TICKET,
    );
    renderTab(api);
    expect(
      await screen.findByText("Shell access is limited"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "You don't have permission to open a shell in this sandbox.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByTestId("terminal")).toBeNull();
    expect(api.sent.map((op) => op.name)).toEqual([
      "sandboxGroupShellPermission",
    ]);
  });

  it("names a protected environment's refusal as Render does", async () => {
    renderTab(
      shellApi(
        { permissionLevel: "DENY_PROTECTED_ENVIRONMENT", message: null },
        TICKET,
      ),
    );
    expect(
      await screen.findByText("Protected environment"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "You don't have permission to open a shell in this sandbox.",
      ),
    ).toBeInTheDocument();
  });

  it("asks before it resumes a suspended sandbox, then opens the shell", async () => {
    const api = shellApi(ALLOWED, TICKET);
    renderTab(api, { ...SANDBOX, status: "suspended" } as SandboxRow);
    expect(
      await screen.findByText("This sandbox is suspended"),
    ).toBeInTheDocument();
    expect(api.sent.map((op) => op.name)).toEqual([
      "sandboxGroupShellPermission",
    ]);
    await userEvent.click(
      screen.getByRole("button", { name: "Resume and open shell" }),
    );
    expect(
      await screen.findByText("open wss://ssh.bex.co/shell tkt"),
    ).toBeInTheDocument();
  });

  it.each([
    [
      "SANDBOX_RESUMING",
      {},
      "The sandbox is still resuming. Try again shortly.",
    ],
    [
      "SANDBOX_GROUP_CONCURRENCY_LIMIT",
      { concurrencyLimit: 20 },
      "This group is at its limit of 20 running sandboxes. Stop one, then try again.",
    ],
    [
      "sandbox_not_running",
      {},
      "The sandbox has ended, so a shell can't start.",
    ],
    [
      "SANDBOX_NOT_FOUND",
      {},
      "A shell isn't available for this sandbox. It may have ended.",
    ],
    [
      "FORBIDDEN",
      {},
      "You don't have permission to open a shell in this sandbox.",
    ],
    [
      "INTERNAL",
      { message: "" },
      "The shell couldn't start. Try again shortly.",
    ],
    [
      "payment_info_required",
      { message: "a payment method is required to resume this sandbox" },
      "A payment method is required to resume this sandbox",
    ],
  ])(
    "words a %s refusal of the mint as Render does",
    async (code, extensions, words) => {
      renderTab(shellApi(ALLOWED, refusal(code, extensions)));
      expect(await screen.findByText(words)).toBeInTheDocument();
    },
  );
});
