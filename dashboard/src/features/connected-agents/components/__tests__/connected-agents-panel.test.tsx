import { describe, it, expect, vi, beforeEach } from "vitest";
import { tableHeaders } from "@/test/table";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ConnectedAgentsPanel } from "@/features/connected-agents/components/connected-agents-panel";
import type { ConnectedAgentView } from "@/features/connected-agents/types";

const agentsState: {
  agents: ConnectedAgentView[];
  loading: boolean;
  error: boolean;
  disconnectingAll: boolean;
} = { agents: [], loading: false, error: false, disconnectingAll: false };
const revoke = vi.fn();
const disconnectAll = vi.fn();
vi.mock("@/features/connected-agents/hooks/use-connected-agents", () => ({
  useConnectedAgents: () => ({
    ...agentsState,
    revoke,
    revoking: null,
    disconnectAll,
    refetch: vi.fn(),
  }),
}));

const CLAUDE: ConnectedAgentView = {
  clientId: "agent-1",
  clientName: "Claude Code",
  scopes: ["openid"],
  grantedAt: "2026-01-01T00:00:00.000Z",
};

beforeEach(() => {
  agentsState.agents = [];
  agentsState.loading = false;
  agentsState.error = false;
  agentsState.disconnectingAll = false;
  revoke.mockReset();
  disconnectAll.mockReset();
});

describe("ConnectedAgentsPanel", () => {
  it("lists every client the user has authorized, with scopes and grant date", () => {
    agentsState.agents = [
      {
        clientId: "agent-1",
        clientName: "Claude Code",
        scopes: ["openid", "offline_access"],
        grantedAt: "2026-01-01T00:00:00.000Z",
      },
    ];
    render(<ConnectedAgentsPanel />);

    expect(screen.getByText("Claude Code")).toBeInTheDocument();
    expect(screen.getByText("openid")).toBeInTheDocument();
    expect(screen.getByText("offline_access")).toBeInTheDocument();
  });

  it("marks write and sensitive scopes as destructive badges", () => {
    agentsState.agents = [
      {
        clientId: "agent-2",
        clientName: "Write Agent",
        scopes: ["bex.read", "bex.write", "bex.sensitive"],
        grantedAt: "2026-01-01T00:00:00.000Z",
      },
    ];
    render(<ConnectedAgentsPanel />);

    expect(screen.getByText("bex.read")).toHaveAttribute("data-slot", "badge");
    expect(screen.getByText("bex.write").className).toMatch(/destructive/);
    expect(screen.getByText("bex.sensitive").className).toMatch(/destructive/);
  });

  it("shows an empty state with no connected agents", () => {
    render(<ConnectedAgentsPanel />);
    expect(screen.getByText("No agents listed")).toBeInTheDocument();
  });

  // An empty list is not proof that nothing has access.
  it.each([
    ["agents", { agents: [CLAUDE] }],
    ["no agents", {}],
    ["a list that failed to load", { error: true }],
  ])(
    "says older approvals may be missing and offers Disconnect all with %s",
    async (_, state) => {
      Object.assign(agentsState, state);
      const user = userEvent.setup();
      render(<ConnectedAgentsPanel />);
      expect(
        screen.getByText(/December 24, 2026 or earlier may not be listed/),
      ).toBeInTheDocument();

      await user.click(screen.getByRole("button", { name: "Disconnect all" }));
      const dialog = await screen.findByRole("alertdialog");
      expect(dialog).toHaveTextContent(/including any not listed here/);
      expect(dialog).toHaveTextContent(
        /bex CLI and the bex desktop and mobile apps/,
      );
      expect(disconnectAll).not.toHaveBeenCalled();
      await user.click(
        within(dialog).getByRole("button", { name: "Disconnect all" }),
      );
      expect(disconnectAll).toHaveBeenCalledTimes(1);
      expect(revoke).not.toHaveBeenCalled();
    },
  );

  it("cancelling Disconnect all changes nothing", async () => {
    agentsState.agents = [CLAUDE];
    const user = userEvent.setup();
    render(<ConnectedAgentsPanel />);
    await user.click(screen.getByRole("button", { name: "Disconnect all" }));
    const dialog = await screen.findByRole("alertdialog");
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));

    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(disconnectAll).not.toHaveBeenCalled();
    expect(screen.getByText("Claude Code")).toBeInTheDocument();
  });

  it("cannot be asked twice while it runs", () => {
    agentsState.disconnectingAll = true;
    render(<ConnectedAgentsPanel />);
    expect(
      screen.getByRole("button", { name: "Disconnect all" }),
    ).toBeDisabled();
  });

  it("shows a generic error state on failure", () => {
    agentsState.error = true;
    render(<ConnectedAgentsPanel />);
    expect(
      screen.getByText("Couldn't load connected agents"),
    ).toBeInTheDocument();
  });

  it("confirming the dialog calls revoke with the client's id and name", async () => {
    agentsState.agents = [
      {
        clientId: "agent-1",
        clientName: "Claude Code",
        scopes: [],
        grantedAt: null,
      },
    ];
    revoke.mockResolvedValue(true);
    const user = userEvent.setup();
    render(<ConnectedAgentsPanel />);

    await user.click(
      screen.getByRole("button", {
        name: "Revoke connected agent Claude Code",
      }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getAllByRole("button", { name: "Revoke" })[0],
    );

    expect(revoke).toHaveBeenCalledWith("agent-1", "Claude Code");
  });

  it("frames the ready table's header while the grants load (w4/686)", () => {
    agentsState.agents = [
      {
        clientId: "agent-1",
        clientName: "Claude Code",
        scopes: ["openid"],
        grantedAt: "2026-01-01T00:00:00.000Z",
      },
    ];
    const ready = render(<ConnectedAgentsPanel />);
    const readyHeaders = tableHeaders(ready.container);
    ready.unmount();

    agentsState.agents = [];
    agentsState.loading = true;
    const { container } = render(<ConnectedAgentsPanel />);
    expect(tableHeaders(container)).toEqual(readyHeaders);
    expect(
      container.querySelectorAll(
        "tbody tr[data-testid='panel-table-row-placeholder']",
      ),
    ).toHaveLength(1);
  });
});
