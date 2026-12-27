import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { KeyValueRowActions } from "@/features/keyvalue/components/key-value-row-actions";
import type { KeyValueView } from "@/features/keyvalue/types";
import { MoveDisabledContext } from "@/features/projects/lib/move-disabled";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { lifecycleRows, lifecycleState } from "@/test/mocks/resource-actions";

const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async (importOriginal) => {
  const { PlainLink } = await import("@/test/mocks/router-link");
  return {
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: PlainLink,
    useNavigate: () => navigate,
  };
});

const projection = vi.hoisted(() => ({
  state: null as unknown,
}));
vi.mock("@/features/capabilities/hooks/use-resource-actions", () => ({
  useDatastoreActions: () => projection.state,
}));
const apolloQuery = vi.hoisted(() => vi.fn());
const apolloMutate = vi.hoisted(() => vi.fn());
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ query: apolloQuery }),
  useMutation: () => [apolloMutate],
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-test" }),
}));
// The row's Move (w1/m764) lists the workspace's projects and environments.
vi.mock("@/features/environments/hooks/use-workspace-placement", () => ({
  useWorkspacePlacement: () => ({
    placement: {
      projects: [
        {
          id: "prj-1",
          name: "Shop",
          ownerId: "tea-test",
          serviceIds: [],
          databaseIds: [],
          keyValueIds: [],
        },
      ],
      environments: [],
    },
    error: undefined,
    refetch: async () => undefined,
  }),
}));
vi.mock("@/features/environments/hooks/use-protected-placement", () => ({
  useProtectedPlacement: () => ({
    restricts: () => false,
    reason: undefined,
  }),
}));

const KV: KeyValueView = {
  id: "sessions-cache",
  name: "sessions-cache",
  status: "available",
  plan: "starter",
  version: "8",
  createdAt: null,
  externalHost: null,
  public: false,
  suspended: false,
};

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  projection.state = lifecycleState(KV.id, "allowed");
  apolloQuery.mockReset();
  apolloQuery.mockResolvedValue({
    data: { keyValueActions: lifecycleRows("allowed") },
  });
  apolloMutate.mockReset();
  apolloMutate.mockResolvedValue({ data: {} });
  navigate.mockReset();
});

describe("KeyValueRowActions", () => {
  it("lists Metrics, Settings, Move, Generate Blueprint, and Suspend/Resume in Render's exact order", async () => {
    const user = userEvent.setup();
    render(<KeyValueRowActions keyValue={KV} />);

    await user.click(
      screen.getByRole("button", { name: "Actions for sessions-cache" }),
    );
    const items = await screen.findAllByRole("menuitem");
    expect(items.map((el) => el.textContent?.trim())).toEqual([
      "Metrics",
      "Settings",
      "Move",
      "Generate Blueprint",
      "Suspend",
    ]);
    expect(items[0]).toHaveAttribute(
      "href",
      "/keyvalue/sessions-cache/metrics",
    );
    expect(items[1]).toHaveAttribute("href", "/keyvalue/sessions-cache");
    expect(screen.queryByRole("menuitem", { name: "Delete" })).toBeNull();
  });

  it("omits Move under MoveDisabledContext (Blueprint Resources)", async () => {
    const user = userEvent.setup();
    render(
      <MoveDisabledContext.Provider value>
        <KeyValueRowActions keyValue={KV} />
      </MoveDisabledContext.Provider>,
    );

    await user.click(
      screen.getByRole("button", { name: "Actions for sessions-cache" }),
    );
    const items = await screen.findAllByRole("menuitem");
    expect(items.map((el) => el.textContent?.trim())).toEqual([
      "Metrics",
      "Settings",
      "Generate Blueprint",
      "Suspend",
    ]);
  });

  it.each([
    ["Suspend", KV],
    ["Resume", { ...KV, suspended: true }],
  ])(
    "disables %s with Render's admin-only reason in a protected environment",
    async (name, keyValue) => {
      projection.state = lifecycleState(KV.id, "adminOnly");
      const run = vi.fn().mockResolvedValue({ status: "success" });
      const user = userEvent.setup();
      render(
        <KeyValueRowActions
          keyValue={keyValue}
          lifecycle={{ pending: null, run }}
        />,
      );

      await user.click(screen.getByRole("button", { name: /^Actions for / }));
      const item = await screen.findByRole("menuitem", { name });
      expect(item).toHaveAttribute("aria-disabled", "true");
      await user.hover(item);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        "This action is limited to admins.",
      );
      await user.click(item);
      expect(screen.queryByRole("alertdialog")).toBeNull();
      expect(run).not.toHaveBeenCalled();
    },
  );

  it("gates Suspend behind the sudo phrase and supports protected confirmation", async () => {
    const run = vi
      .fn()
      .mockResolvedValueOnce({
        status: "confirmation_required",
        confirmation: "sudo suspend key value sessions-cache",
      })
      .mockResolvedValueOnce({ status: "success" });
    const user = userEvent.setup();
    render(
      <KeyValueRowActions keyValue={KV} lifecycle={{ pending: null, run }} />,
    );

    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    await user.click(await screen.findByRole("menuitem", { name: "Suspend" }));

    const dialog = await screen.findByRole("alertdialog");
    const confirm = within(dialog).getByRole("button", {
      name: "Suspend Key Value Instance",
    });
    expect(confirm).toBeDisabled();
    await user.type(
      within(dialog).getByRole("textbox"),
      "sudo suspend key value sessions-cache",
    );
    expect(confirm).toBeEnabled();
    await user.click(confirm);

    await waitFor(() =>
      expect(run).toHaveBeenCalledWith(
        "suspend",
        "sessions-cache",
        "sessions-cache",
      ),
    );

    const protectedDialog = await screen.findByRole("dialog");
    await user.type(
      within(protectedDialog).getByRole("textbox"),
      "sudo suspend key value sessions-cache",
    );
    await user.click(
      within(protectedDialog).getByRole("button", { name: "Suspend" }),
    );
    await waitFor(() =>
      expect(run).toHaveBeenLastCalledWith(
        "suspend",
        "sessions-cache",
        "sessions-cache",
        "sudo suspend key value sessions-cache",
      ),
    );
  });

  it("resumes a suspended Key Value instance directly once allowed", async () => {
    const suspendedKv = { ...KV, suspended: true };
    const run = vi.fn().mockResolvedValue({ status: "success" });
    const user = userEvent.setup();
    render(
      <KeyValueRowActions
        keyValue={suspendedKv}
        lifecycle={{ pending: null, run }}
      />,
    );

    await user.click(screen.getByRole("button", { name: /^Actions for / }));
    await user.click(await screen.findByRole("menuitem", { name: "Resume" }));
    await waitFor(() =>
      expect(run).toHaveBeenCalledWith(
        "resume",
        "sessions-cache",
        "sessions-cache",
      ),
    );
  });
});

describe("KeyValueRowActions Generate Blueprint (w3/m681)", () => {
  it("opens the Create Blueprint page with this Key Value", async () => {
    const user = userEvent.setup();
    render(<KeyValueRowActions keyValue={KV} />);
    await user.click(
      screen.getByRole("button", { name: "Actions for sessions-cache" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Generate Blueprint" }),
    );
    expect(navigate).toHaveBeenCalledWith({
      to: "/blueprint/generate",
      state: {
        blueprintExport: {
          account: "usr-test",
          resources: [
            { kind: "keyvalue", id: "sessions-cache", name: "sessions-cache" },
          ],
          source: "table row menu",
        },
      },
    });
  });

  it("is disabled with the role's reason for a Viewer", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false, canOperate: false }),
    );
    const user = userEvent.setup();
    render(<KeyValueRowActions keyValue={KV} />);
    await user.click(
      screen.getByRole("button", { name: "Actions for sessions-cache" }),
    );
    const item = await screen.findByRole("menuitem", {
      name: "Generate Blueprint",
    });
    expect(item).toHaveAttribute("aria-disabled", "true");
    await user.click(item);
    expect(navigate).not.toHaveBeenCalled();
  });
});
