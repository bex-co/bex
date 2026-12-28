import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { DeleteWorkspaceCard } from "@/features/workspaces/components/delete-workspace-card";
import type { WorkspaceView } from "@/features/workspaces/types";
import type { BillingBalanceDue } from "@/common/lib/graphql-error";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";

const mockNavigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => mockNavigate,
}));

const remove = vi.fn();
const deleteState: { balanceDue: BillingBalanceDue | null } = {
  balanceDue: null,
};
vi.mock("@/features/workspaces/hooks/use-delete-workspace", () => ({
  useDeleteWorkspace: () => ({
    remove,
    busy: false,
    error: null,
    balanceDue: deleteState.balanceDue,
  }),
}));

const setCurrentWorkspaceId = vi.fn();
const refetch = vi.fn();
const workspaceState: { workspaces: WorkspaceView[] } = { workspaces: [] };
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ ...workspaceState, setCurrentWorkspaceId, refetch }),
}));

const WORKSPACE: WorkspaceView = {
  id: "tea-1",
  name: "acme-hq",
  slug: "acme-hq",
  plan: "hobby",
  role: "admin",
  createdAt: null,
  requireTwoFactor: false,
  requireGoogleLogin: false,
  organization: null,
  primary: false,
  privacy: null,
};
const OTHER: WorkspaceView = {
  id: "tea-2",
  name: "acme-staging",
  slug: "acme-staging",
  plan: "pro",
  role: "admin",
  createdAt: null,
  requireTwoFactor: false,
  requireGoogleLogin: false,
  organization: null,
  primary: false,
  privacy: null,
};

beforeEach(() => {
  mockNavigate.mockReset();
  remove.mockReset();
  remove.mockResolvedValue(true);
  setCurrentWorkspaceId.mockReset();
  refetch.mockReset();
  workspaceState.workspaces = [WORKSPACE, OTHER];
  deleteState.balanceDue = null;
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
});

// Render's live guard: the full "sudo delete workspace <name>" phrase, not the
// bare name (w6/m5/t002, docs/render-artifacts/workspace-lifecycle.md).
const PHRASE = "sudo delete workspace acme-hq";

describe("DeleteWorkspaceCard — sudo-phrase confirm guard (w6/m3/t004, w6/m5/t002)", () => {
  it("keeps delete disabled until the full sudo phrase is typed (bare name is not enough)", async () => {
    const user = userEvent.setup();
    render(<DeleteWorkspaceCard workspace={WORKSPACE} />);

    // The exact phrase is body copy; the input itself is labeled "Sudo Command".
    expect(screen.getByText(PHRASE)).toBeInTheDocument();
    const input = screen.getByLabelText("Sudo Command");
    const button = screen.getByRole("button", { name: "Delete Workspace" });
    expect(button).toBeDisabled();

    // The bare workspace name is deliberately insufficient.
    await user.type(input, "acme-hq");
    expect(button).toBeDisabled();
    expect(remove).not.toHaveBeenCalled();

    await user.clear(input);
    await user.type(input, PHRASE);
    expect(button).toBeEnabled();
  });

  it("a typo is a no-op, not a destroyed workspace", async () => {
    const user = userEvent.setup();
    render(<DeleteWorkspaceCard workspace={WORKSPACE} />);

    await user.type(screen.getByLabelText("Sudo Command"), `${PHRASE}x`);
    const button = screen.getByRole("button", { name: "Delete Workspace" });
    expect(button).toBeDisabled();

    await user.click(button);
    expect(remove).not.toHaveBeenCalled();
  });

  it("deletes on Enter once the phrase matches, and not before", async () => {
    const user = userEvent.setup();
    render(<DeleteWorkspaceCard workspace={WORKSPACE} />);
    const input = screen.getByLabelText("Sudo Command");

    await user.type(input, `${PHRASE}x{Enter}`);
    expect(remove).not.toHaveBeenCalled();
    await user.type(input, "{Backspace}{Enter}");
    expect(remove).toHaveBeenCalledExactlyOnceWith("tea-1", "acme-hq", PHRASE);
  });

  it("on success, switches to a remaining workspace and navigates home", async () => {
    const user = userEvent.setup();
    render(<DeleteWorkspaceCard workspace={WORKSPACE} />);

    await user.type(screen.getByLabelText("Sudo Command"), PHRASE);
    await user.click(screen.getByRole("button", { name: "Delete Workspace" }));

    expect(remove).toHaveBeenCalledWith("tea-1", "acme-hq", PHRASE);
    expect(setCurrentWorkspaceId).toHaveBeenCalledWith("tea-2");
    expect(mockNavigate).toHaveBeenCalledWith({
      to: "/",
      replace: true,
      ignoreBlocker: true,
    });
  });

  // Render deletes a caller's only workspace on a paid plan (w10/074).
  it("routes to /new/workspace when no workspace remains", async () => {
    workspaceState.workspaces = [OTHER];
    const user = userEvent.setup();
    render(<DeleteWorkspaceCard workspace={OTHER} />);

    await user.type(
      screen.getByLabelText("Sudo Command"),
      "sudo delete workspace acme-staging",
    );
    await user.click(screen.getByRole("button", { name: "Delete Workspace" }));

    expect(remove).toHaveBeenCalledWith(
      "tea-2",
      "acme-staging",
      "sudo delete workspace acme-staging",
    );
    expect(setCurrentWorkspaceId).not.toHaveBeenCalled();
    expect(mockNavigate).toHaveBeenCalledWith({
      to: "/new/workspace",
      replace: true,
      ignoreBlocker: true,
      search: { attempt: undefined },
    });
  });
});

describe("DeleteWorkspaceCard — unpaid balance (ADR091 D10.4)", () => {
  it("shows the balance and a Pay invoice link instead of a generic error", () => {
    deleteState.balanceDue = {
      workspaceId: "tea-1",
      amountDueCents: 300,
      currency: "usd",
      hostedInvoiceUrl: "https://invoice.stripe.com/i/acct_1/in_1",
    };
    render(<DeleteWorkspaceCard workspace={WORKSPACE} />);

    expect(screen.getByText("Unpaid balance")).toBeInTheDocument();
    expect(
      screen.getByText(
        "This workspace has an unpaid balance of $3.00. Pay the invoice, then try again.",
      ),
    ).toBeInTheDocument();
    const pay = screen.getByRole("link", { name: /Pay invoice/ });
    expect(pay).toHaveAttribute(
      "href",
      "https://invoice.stripe.com/i/acct_1/in_1",
    );
    expect(pay).toHaveAttribute("target", "_blank");
    expect(pay.getAttribute("rel")).toContain("noopener");
    expect(screen.queryByText("Couldn't delete workspace")).toBeNull();
  });

  it("words the balance without an amount and omits the link without a URL", () => {
    deleteState.balanceDue = {
      workspaceId: "tea-1",
      amountDueCents: null,
      currency: "usd",
      hostedInvoiceUrl: null,
    };
    render(<DeleteWorkspaceCard workspace={WORKSPACE} />);

    expect(
      screen.getByText(
        "This workspace has an unpaid balance. Pay the invoice, then try again.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /Pay invoice/ })).toBeNull();
  });
});

// Render's WorkspaceSettings chunk (read 2026-12-14, w10/074): Delete Workspace
// is always drawn, and disabled with a tooltip for a member without the
// permission, an organization's primary workspace, and the caller's only
// workspace on Hobby, in that order.
describe("DeleteWorkspaceCard — Render's disabled reasons (w10/074)", () => {
  const NO_PERMISSION = "Only workspace admins can delete this workspace.";
  const PRIMARY =
    "You can’t delete your primary organization workspace. Please downgrade first.";
  const ONLY_WORKSPACE =
    "You can’t delete your only workspace. If you are looking to delete your account, please visit your account settings.";
  const ORG_PRIMARY: WorkspaceView = {
    ...WORKSPACE,
    plan: "scale",
    organization: {
      id: "org-1",
      name: "Acme",
      primaryWorkspaceId: "tea-1",
      requireTwoFactor: false,
      requireGoogleLogin: false,
    },
    primary: true,
    privacy: "public",
  };

  /** The card's field and button, both disabled, and the button's reason. */
  async function expectBlocked(reason: string) {
    const user = userEvent.setup();
    expect(screen.getByLabelText("Sudo Command")).toBeDisabled();
    const button = screen.getByRole("button", { name: "Delete Workspace" });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement!);
    expect(await screen.findAllByText(reason)).not.toHaveLength(0);
    await user.click(button);
    expect(remove).not.toHaveBeenCalled();
  }

  it("refuses a member without the permission", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    render(<DeleteWorkspaceCard workspace={WORKSPACE} />);

    await expectBlocked(NO_PERMISSION);
  });

  it("refuses an organization's primary workspace", async () => {
    workspaceState.workspaces = [ORG_PRIMARY, OTHER];
    render(<DeleteWorkspaceCard workspace={ORG_PRIMARY} />);

    await expectBlocked(PRIMARY);
  });

  it("refuses the caller's only workspace on Hobby", async () => {
    workspaceState.workspaces = [WORKSPACE];
    render(<DeleteWorkspaceCard workspace={WORKSPACE} />);

    await expectBlocked(ONLY_WORKSPACE);
  });

  it("names the missing permission before the workspace's own reason", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    workspaceState.workspaces = [ORG_PRIMARY];
    render(<DeleteWorkspaceCard workspace={ORG_PRIMARY} />);

    await expectBlocked(NO_PERMISSION);
    expect(screen.queryByText(PRIMARY)).toBeNull();
  });

  it("names the primary workspace before the only workspace", async () => {
    const hobbyPrimary = { ...ORG_PRIMARY, plan: "hobby" };
    workspaceState.workspaces = [hobbyPrimary];
    render(<DeleteWorkspaceCard workspace={hobbyPrimary} />);

    await expectBlocked(PRIMARY);
    expect(screen.queryByText(ONLY_WORKSPACE)).toBeNull();
  });

  it.each([
    ["a Hobby workspace beside another", WORKSPACE, [WORKSPACE, OTHER]],
    ["the caller's only workspace on a paid plan", OTHER, [OTHER]],
    [
      "an organization's secondary workspace",
      { ...ORG_PRIMARY, id: "tea-3", primary: false },
      [ORG_PRIMARY, { ...ORG_PRIMARY, id: "tea-3", primary: false }],
    ],
  ])("lets an admin delete %s", async (_, workspace, workspaces) => {
    workspaceState.workspaces = workspaces;
    const user = userEvent.setup();
    render(<DeleteWorkspaceCard workspace={workspace} />);

    const button = screen.getByRole("button", { name: "Delete Workspace" });
    await user.hover(button);
    expect(screen.queryByRole("tooltip")).toBeNull();
    await user.type(
      screen.getByLabelText("Sudo Command"),
      `sudo delete workspace ${workspace.name}`,
    );
    expect(button).toBeEnabled();
    await user.click(button);
    expect(remove).toHaveBeenCalledWith(
      workspace.id,
      workspace.name,
      `sudo delete workspace ${workspace.name}`,
    );
  });
});
