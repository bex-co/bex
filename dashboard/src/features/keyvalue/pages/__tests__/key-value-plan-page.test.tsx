import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { KeyValueDetailProvider } from "@/features/keyvalue/lib/key-value-detail";
import { KeyValuePlanPage } from "@/features/keyvalue/pages/key-value-plan-page";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import type { KeyValueView } from "@/features/keyvalue/types";

// w3/127: Render's `/r/<id>/plan` is a full-page plan chooser under the Key
// Value layout whose Cancel and whose successful plan change both return to
// Info at the bare URL (`/keyvalue/<id>`).

const updatePlan = vi.fn();
const refetch = vi.fn();

const TIERS = [
  {
    id: "free",
    name: "Free",
    cpu: "0.1",
    memory: "128Mi",
    storageGB: 1,
    monthlyUsd: "0.00",
    connectionLimit: 50,
  },
  {
    id: "starter",
    name: "Starter",
    cpu: "0.1",
    memory: "256Mi",
    storageGB: 1,
    monthlyUsd: "7.00",
    connectionLimit: 250,
  },
  {
    id: "standard",
    name: "Standard",
    cpu: "0.5",
    memory: "1Gi",
    storageGB: 5,
    monthlyUsd: "14.00",
    connectionLimit: 1000,
  },
];

vi.mock("@/features/keyvalue/hooks/use-key-value-instance-types", () => ({
  useKeyValueInstanceTypes: () => ({
    instanceTypes: TIERS,
    loading: false,
    error: undefined,
    retry: vi.fn(),
    retrying: false,
  }),
}));

vi.mock("@/features/keyvalue/hooks/use-update-key-value-plan", () => ({
  useUpdateKeyValuePlan: () => ({ updatePlan, busy: false }),
}));

const persistence = vi.hoisted(() => ({ mode: "journal-snapshot" }));

vi.mock("@/features/keyvalue/hooks/use-set-key-value-persistence-mode", () => ({
  useSetKeyValuePersistenceMode: () => ({
    mode: persistence.mode,
    loading: false,
    saving: false,
    save: vi.fn(),
  }),
}));

const KEY_VALUE: KeyValueView = {
  id: "red-main",
  name: "sessions-cache",
  status: "available",
  plan: "starter",
  version: "8",
  createdAt: null,
  externalHost: null,
  public: false,
  suspended: false,
};

function renderPlanPage(keyValue: KeyValueView = KEY_VALUE) {
  const root = createRootRoute({ component: Outlet });
  const layout = createRoute({
    getParentRoute: () => root,
    path: "/keyvalue/$keyValueId",
    component: () => (
      <KeyValueDetailProvider value={{ keyValue, refetch }}>
        <Outlet />
      </KeyValueDetailProvider>
    ),
  });
  const index = createRoute({
    getParentRoute: () => layout,
    path: "/",
    component: () => <div>info page</div>,
  });
  const plan = createRoute({
    getParentRoute: () => layout,
    path: "/plan",
    component: KeyValuePlanPage,
  });
  const router = createRouter({
    routeTree: root.addChildren([layout.addChildren([index, plan])]),
    history: createMemoryHistory({
      initialEntries: [`/keyvalue/${keyValue.id}/plan`],
    }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  persistence.mode = "journal-snapshot";
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  updatePlan.mockReset().mockResolvedValue({ ok: true });
  refetch.mockReset();
});

describe("KeyValuePlanPage (w3/127)", () => {
  it("opens with the current plan selected, smaller plans disabled, and Cancel ready", async () => {
    renderPlanPage();

    expect(await screen.findByRole("radiogroup")).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /Starter/ })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    expect(screen.getByRole("radio", { name: /Free/ })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  });

  it("returns to Info at the bare URL on Cancel without mutating", async () => {
    const router = renderPlanPage();

    await userEvent
      .setup()
      .click(await screen.findByRole("button", { name: "Cancel" }));

    expect(await screen.findByText("info page")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/keyvalue/red-main");
    expect(updatePlan).not.toHaveBeenCalled();
  });

  it("still lets a member without can_create leave via Cancel", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    const router = renderPlanPage();

    const cancel = await screen.findByRole("button", { name: "Cancel" });
    expect(cancel).toBeEnabled();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();

    await userEvent.setup().click(cancel);
    expect(await screen.findByText("info page")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/keyvalue/red-main");
  });

  it("updates the plan, refetches, and returns to Info at the bare URL", async () => {
    const user = userEvent.setup();
    const router = renderPlanPage();

    await user.click(await screen.findByRole("radio", { name: /Standard/ }));
    await user.click(screen.getByRole("button", { name: "Save" }));
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Upgrade compute" }),
    );

    expect(updatePlan).toHaveBeenCalledWith("red-main", "standard", "Standard");
    expect(refetch).toHaveBeenCalledOnce();
    expect(await screen.findByText("info page")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/keyvalue/red-main");
  });

  it("stays on /plan with the review error when the change is refused", async () => {
    updatePlan.mockResolvedValue({ ok: false, error: "Plan unavailable." });
    const user = userEvent.setup();
    const router = renderPlanPage();

    await user.click(await screen.findByRole("radio", { name: /Standard/ }));
    await user.click(screen.getByRole("button", { name: "Save" }));
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Upgrade compute" }),
    );

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "Plan unavailable.",
    );
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/keyvalue/red-main/plan"),
    );
    expect(refetch).not.toHaveBeenCalled();
  });
});
