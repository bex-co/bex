import { describe, it, expect, vi, beforeEach } from "vitest";
import { tableHeaders } from "@/test/table";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { ApiKeysPanel } from "@/features/api-keys/components/api-keys-panel";
import { ApiKeysPanelSkeleton } from "@/features/api-keys/components/api-keys-panel-skeleton";
import type { ApiKeyView } from "@/features/api-keys/types";

const apiKeysState: {
  keys: ApiKeyView[];
  loading: boolean;
  error: Error | undefined;
} = { keys: [], loading: false, error: undefined };
const refetch = vi.fn();
vi.mock("@/features/api-keys/hooks/use-api-keys", () => ({
  useApiKeys: () => ({ ...apiKeysState, refetch }),
}));

const revoke = vi.fn();
vi.mock("@/features/api-keys/hooks/use-revoke-api-key", () => ({
  useRevokeApiKey: () => ({ revoke, revoking: null }),
}));

vi.mock("@/features/api-keys/components/create-api-key-dialog", () => ({
  CreateApiKeyDialog: () => null,
}));

beforeEach(() => {
  apiKeysState.keys = [];
  apiKeysState.loading = false;
  apiKeysState.error = undefined;
  refetch.mockReset();
  revoke.mockReset();
});

function key(id: string, name: string): ApiKeyView {
  return {
    id,
    name,
    workspaceId: "tea-other",
    workspaceName: "Workspace Other",
    createdAt: null,
    lastUsedAt: null,
    permissions: { all: true, grants: [] },
  };
}

describe("ApiKeysPanel", () => {
  // Search's API Keys shortcut sends `/settings#api-keys`, Render's anchor
  // for this card (w4/711): the fragment must land on the card itself, clear
  // of the sticky section bar.
  it("anchors settings#api-keys on the card", () => {
    render(<ApiKeysPanel />);

    const target = document.getElementById("api-keys");
    expect(target).not.toBeNull();
    expect(within(target!).getByText("API Keys")).toBeInTheDocument();
    expect(target).toHaveClass(...SECTION_NAVIGATION_TARGET_CLASS.split(" "));
  });

  it("links API key setup to the CLI guide", () => {
    render(<ApiKeysPanel />);

    expect(
      screen.getByRole("link", { name: "Set up the CLI." }),
    ).toHaveAttribute("href", "https://bex.co/docs/cli");
  });

  it("lists personal keys from different workspaces with their Client IDs", () => {
    apiKeysState.keys = [
      key("key-1", "deploy-agent"),
      {
        id: "key-2",
        name: "ci-bot",
        workspaceId: "tea-current",
        workspaceName: "Workspace Current",
        createdAt: null,
        lastUsedAt: null,
        permissions: { all: true, grants: [] },
      },
    ];
    render(<ApiKeysPanel />);

    expect(screen.getByText("deploy-agent")).toBeInTheDocument();
    expect(screen.getByText("ci-bot")).toBeInTheDocument();
    expect(screen.getByText("Workspace Other")).toBeInTheDocument();
    expect(screen.getByText("Workspace Current")).toBeInTheDocument();
    expect(screen.getByText("Client ID")).toBeInTheDocument();
    expect(screen.getByText("Permissions")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Change permissions for ci-bot" }),
    ).toBeInTheDocument();
    expect(screen.getByText("key-1")).toBeInTheDocument();
    expect(screen.getByText("key-2")).toBeInTheDocument();
  });

  it("lists the caller's own keys alone, with no switch to anyone else's, in the panel and in its skeleton alike (w9/137)", () => {
    apiKeysState.keys = [key("key-mine", "ci")];
    for (const view of [<ApiKeysPanel />, <ApiKeysPanelSkeleton />]) {
      const { container, unmount } = render(view);
      expect(container).toHaveTextContent(
        "You can manage the keys you created across workspaces. Set up the CLI.",
      );
      expect(container.querySelector("[role='tablist']")).toBeNull();
      unmount();
    }
  });

  it("lists the keys a member below Developer minted, each with its gear and revoke (w9/m514)", () => {
    // Every role manages its own keys; none reads a forbidden state.
    apiKeysState.keys = [
      {
        id: "key-mine",
        name: "status-page",
        workspaceId: "tea-other",
        workspaceName: "Workspace Other",
        createdAt: null,
        lastUsedAt: null,
        permissions: {
          all: false,
          grants: [{ permission: "services", level: "read" }],
        },
      },
    ];
    render(<ApiKeysPanel />);

    expect(screen.queryByText("Not authorized")).not.toBeInTheDocument();
    expect(screen.getByText("status-page")).toBeInTheDocument();
    expect(
      screen.getByRole("button", {
        name: "Change permissions for status-page",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Revoke API key status-page" }),
    ).toBeInTheDocument();
  });

  it("shows an empty state with no keys", () => {
    render(<ApiKeysPanel />);
    expect(screen.getByText("No API keys")).toBeInTheDocument();
  });

  it("shows a forbidden state and not the table when the query 403s", () => {
    apiKeysState.error = codedGraphQLError("FORBIDDEN");
    render(<ApiKeysPanel />);
    expect(screen.getByText("Not authorized")).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("shows a generic error state for any other failure", () => {
    apiKeysState.error = new Error("boom");
    render(<ApiKeysPanel />);
    expect(screen.getByText("Couldn't load API keys")).toBeInTheDocument();
  });

  it("a failed revoke does not refetch — the key stays listed (t006)", async () => {
    apiKeysState.keys = [key("key-1", "deploy-agent")];
    revoke.mockResolvedValue(false);
    const user = userEvent.setup();
    render(<ApiKeysPanel />);

    await user.click(
      screen.getByRole("button", { name: "Revoke API key deploy-agent" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getAllByRole("button", { name: "Revoke" })[0],
    );

    expect(revoke).toHaveBeenCalledWith("key-1", "deploy-agent", "tea-other");
    expect(refetch).not.toHaveBeenCalled();
    expect(screen.getByText("deploy-agent")).toBeInTheDocument();
  });

  it("a successful revoke refetches the list", async () => {
    apiKeysState.keys = [key("key-1", "deploy-agent")];
    revoke.mockResolvedValue(true);
    const user = userEvent.setup();
    render(<ApiKeysPanel />);

    await user.click(
      screen.getByRole("button", { name: "Revoke API key deploy-agent" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getAllByRole("button", { name: "Revoke" })[0],
    );

    expect(refetch).toHaveBeenCalled();
  });

  it("frames the ready table's header while the keys load (w4/686)", () => {
    apiKeysState.keys = [key("key-1", "deploy-agent")];
    const ready = render(<ApiKeysPanel />);
    const readyHeaders = tableHeaders(ready.container);
    ready.unmount();

    apiKeysState.keys = [];
    apiKeysState.loading = true;
    const { container } = render(<ApiKeysPanel />);
    expect(tableHeaders(container)).toEqual(readyHeaders);
    const rows = container.querySelectorAll(
      "tbody tr[data-testid='panel-table-row-placeholder']",
    );
    expect(rows).toHaveLength(1);
    // One cell per column, the last the 36 px revoke slot.
    const cells = rows[0].querySelectorAll("td");
    expect(cells).toHaveLength(readyHeaders.length);
    expect(cells[cells.length - 1].firstElementChild).toHaveClass("size-9");
    // The Permissions column (w9/m496): its summary beside the 32 px gear.
    expect(readyHeaders[2]).toBe("Permissions");
    expect(
      cells[2].querySelector(
        "[data-testid='api-key-permissions-placeholder'] .size-8",
      ),
    ).not.toBeNull();
  });

  it("the route's pending frame draws the ready table's header and the panel's own loading row", () => {
    apiKeysState.keys = [
      {
        id: "key-1",
        name: "deploy-agent",
        workspaceId: "tea-other",
        workspaceName: "Workspace Other",
        createdAt: null,
        lastUsedAt: null,
        permissions: { all: false, grants: [] },
      },
    ];
    const ready = render(<ApiKeysPanel />);
    const readyHeaders = tableHeaders(ready.container);
    ready.unmount();

    apiKeysState.keys = [];
    apiKeysState.loading = true;
    const loading = render(<ApiKeysPanel />);
    const loadingRow = loading.container.querySelector("tbody")?.innerHTML;
    loading.unmount();

    const { container } = render(<ApiKeysPanelSkeleton />);
    expect(tableHeaders(container)).toEqual(readyHeaders);
    expect(container.querySelector("tbody")?.innerHTML).toBe(loadingRow);
  });
});

describe("ApiKeysPanel — Render's columns at fixed widths (w9/132)", () => {
  /** The width class of each column, as the table's colgroup sets it. */
  function colWidths(root: ParentNode): string[] {
    return [...root.querySelectorAll("table colgroup col")].map(
      (col) => col.className,
    );
  }

  /** The table's class, and each column's width class. */
  function layout(root: ParentNode) {
    return {
      table: root.querySelector("table")?.className,
      cols: colWidths(root),
    };
  }

  /** Whether a row's first cell holds at the left and its last at the right. */
  function holdsEnds(row: Element | null): boolean {
    const cells = row ? [...row.children] : [];
    return (
      cells.length > 0 &&
      cells[0].classList.contains("sticky") &&
      cells[0].classList.contains("left-0") &&
      cells[cells.length - 1].classList.contains("sticky") &&
      cells[cells.length - 1].classList.contains("right-0")
    );
  }

  it("includes Workspace and omits Created by in the personal inventory", () => {
    apiKeysState.keys = [key("key-1", "deploy-agent")];
    const { container } = render(<ApiKeysPanel />);

    expect(tableHeaders(container)).toEqual([
      "Name",
      "Workspace",
      "Permissions",
      "Client ID",
      "Created",
      "Last used",
      "Actions",
    ]);
    expect(container.querySelector("table")).toHaveClass("table-fixed");
    // Name takes what the fixed columns leave.
    expect(colWidths(container)).toEqual([
      "",
      "w-32",
      "w-36",
      "w-34",
      "w-18",
      "w-22",
      "w-13",
    ]);
    expect(container.querySelectorAll("tbody tr td")).toHaveLength(7);
  });

  it("lays out the loading frame and the route's skeleton with the ready table's columns", () => {
    apiKeysState.keys = [key("key-1", "deploy-agent")];
    const ready = render(<ApiKeysPanel />);
    const readyLayout = layout(ready.container);
    expect(readyLayout.cols).toHaveLength(7);
    ready.unmount();

    apiKeysState.keys = [];
    apiKeysState.loading = true;
    const loading = render(<ApiKeysPanel />);
    expect(layout(loading.container)).toEqual(readyLayout);
    loading.unmount();

    const { container } = render(<ApiKeysPanelSkeleton />);
    expect(layout(container)).toEqual(readyLayout);
  });

  it("holds the name and the revoke at the table's ends, in the table and its frame alike", () => {
    apiKeysState.keys = [key("key-1", "deploy-agent")];
    const ready = render(<ApiKeysPanel />);
    expect(holdsEnds(ready.container.querySelector("thead tr"))).toBe(true);
    expect(holdsEnds(ready.container.querySelector("tbody tr"))).toBe(true);
    ready.unmount();

    apiKeysState.keys = [];
    apiKeysState.loading = true;
    const { container } = render(<ApiKeysPanel />);
    expect(holdsEnds(container.querySelector("thead tr"))).toBe(true);
    expect(holdsEnds(container.querySelector("tbody tr"))).toBe(true);
  });
});
