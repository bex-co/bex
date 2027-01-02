import type { ReactNode } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { NewWorkspacePage } from "../new-workspace-page";
import { useAccountId } from "@/common/hooks/use-account-id";
import type { WorkspaceCreationAttempt } from "@/features/workspaces/hooks/use-workspace-creation-billing";
import { serverRendered } from "@/test/hydration";

const prepare = vi.fn();
const finalize = vi.fn();
const cancel = vi.fn();
const observedPlans: string[] = [];
const creationState = {
  policy: {
    mode: "off",
    paymentRequired: false,
    providerAvailable: false,
  },
  attempt: null as WorkspaceCreationAttempt | null,
};
vi.mock("@/features/workspaces/hooks/use-workspace-creation-billing", () => ({
  useWorkspaceCreationBilling: (plan: string) => {
    observedPlans.push(plan);
    return {
      ...creationState,
      policyLoading: false,
      prepare,
      finalize,
      cancel,
      busy: false,
      error: null,
    };
  },
}));

const planFees = vi.hoisted(() => ({ charged: false }));
vi.mock("@/features/workspaces/hooks/use-workspace-plans", () => ({
  useWorkspacePlans: () => ({
    catalog: new Map([
      ["hobby", { id: "hobby", feeCharged: false }],
      ["pro", { id: "pro", feeCharged: planFees.charged }],
    ]),
  }),
}));

const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: { error: (...args: unknown[]) => toastError(...args) },
}));

const setCurrentWorkspaceId = vi.fn();
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    setCurrentWorkspaceId,
    currentWorkspaceId: "tea-current",
  }),
}));

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

function pageRouter() {
  const rootRoute = createRootRoute();
  const newRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/new/workspace",
    component: NewWorkspacePage,
  });
  const homeRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <p>Workspace home</p>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([newRoute, homeRoute]),
    history: createMemoryHistory({ initialEntries: ["/new/workspace"] }),
    context: {
      client: {} as never,
      session: {
        identity: { traits: { email: "user@example.com" } },
      } as never,
    },
  });
  return router;
}

function renderPage() {
  const router = pageRouter();
  return { ...render(<RouterProvider router={router} />), router };
}

beforeEach(() => {
  vi.clearAllMocks();
  observedPlans.length = 0;
  creationState.policy = {
    mode: "off",
    paymentRequired: false,
    providerAvailable: false,
  };
  creationState.attempt = null;
  planFees.charged = false;
  prepare.mockResolvedValue({
    id: "wca-attempt",
    workspaceId: "tea-returned-id",
    name: "acme",
    plan: "hobby",
    billingEmail: "user@example.com",
    paymentRequired: false,
    state: "prepared",
    expiresAt: "2026-09-01T00:00:00Z",
    clientSecret: "",
    publishableKey: "",
  });
  finalize.mockResolvedValue({
    id: "tea-returned-id",
    name: "acme",
    plan: "hobby",
    role: "admin",
    createdAt: null,
  });
});

describe("NewWorkspacePage", () => {
  it("uses a page heading and a workspace slug field", async () => {
    renderPage();
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Create a workspace",
      }),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Workspace slug")).toBeInTheDocument();
    expect(screen.getByLabelText("Billing Email")).toHaveValue(
      "user@example.com",
    );
    expect(screen.getByLabelText("Billing Email")).toHaveAttribute("readonly");
    expect(
      screen.getByText(/A unique key for the CLI and API/),
    ).toBeInTheDocument();
  });

  // w4/m689: a new paid workspace is charged from its creation.
  it("says a paid plan's monthly fee is charged from the start, once fees are", async () => {
    planFees.charged = true;
    const user = userEvent.setup();
    renderPage();

    const pro = await screen.findByRole("radio", { name: /Pro/ });
    expect(screen.queryByTestId("plan-fee-note")).not.toBeInTheDocument();
    await user.click(pro);
    expect(screen.getByTestId("plan-fee-note")).toHaveTextContent(
      "The Pro plan’s monthly fee is charged for the time the workspace is on it",
    );
  });

  it("does not submit an invalid slug", async () => {
    const user = userEvent.setup();
    renderPage();

    const slug = await screen.findByLabelText("Workspace slug");
    await user.type(slug, "Acme HQ");
    expect(slug).toBeInvalid();
    expect(slug).toHaveAccessibleDescription(
      /^A unique key for the CLI and API\..+ no leading\/trailing hyphen\.$/,
    );
    expect(
      screen.getByRole("button", { name: "Create Workspace" }),
    ).toBeDisabled();
    expect(prepare).not.toHaveBeenCalled();
  });

  it("selects the returned workspace before landing on its home context", async () => {
    const user = userEvent.setup();
    const { router } = renderPage();

    await user.type(await screen.findByLabelText("Name"), "acme");
    await user.click(screen.getByRole("button", { name: "Create Workspace" }));

    await waitFor(() => expect(router.state.location.pathname).toBe("/"));
    expect(setCurrentWorkspaceId).toHaveBeenCalledWith("tea-returned-id");
    expect(router.history.location.pathname).toBe("/");
  });

  // w3/m246: Render asks for a freeform name; the slug is derived from it and
  // the name is applied once the workspace exists.
  it("creates under the derived slug and names the workspace", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.type(await screen.findByLabelText("Name"), "Acme Corp");
    expect(screen.getByLabelText("Workspace slug")).toHaveValue("acme-corp");
    await user.click(screen.getByRole("button", { name: "Create Workspace" }));

    await waitFor(() => expect(finalize).toHaveBeenCalled());
    expect(prepare).toHaveBeenCalledWith(
      "acme-corp",
      expect.any(String),
      false,
    );
    expect(finalize.mock.calls[0][1]).toBe("Acme Corp");
  });

  it("does not switch or navigate when create fails", async () => {
    finalize.mockResolvedValueOnce(null);
    const user = userEvent.setup();
    const { router } = renderPage();

    await user.type(await screen.findByLabelText("Name"), "acme");
    await user.click(screen.getByRole("button", { name: "Create Workspace" }));

    await waitFor(() => expect(finalize).toHaveBeenCalled());
    expect(router.state.location.pathname).toBe("/new/workspace");
    expect(setCurrentWorkspaceId).not.toHaveBeenCalled();
    expect(screen.getByLabelText("Workspace slug")).toHaveValue("acme");
  });

  it("stays on the page and says so when cancelling the attempt fails", async () => {
    cancel.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const user = userEvent.setup();
    const { router } = renderPage();

    await user.click(await screen.findByRole("button", { name: "Cancel" }));

    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith(
        "Couldn't cancel workspace creation. Try again.",
      ),
    );
    expect(router.state.location.pathname).toBe("/new/workspace");
  });

  it("leaves the page once the attempt is cancelled", async () => {
    cancel.mockResolvedValueOnce(undefined);
    const user = userEvent.setup();
    const { router } = renderPage();

    await user.click(await screen.findByRole("button", { name: "Cancel" }));

    await waitFor(() => expect(router.state.location.pathname).toBe("/"));
    expect(toastError).not.toHaveBeenCalled();
  });

  it("always shows Payment Method and allows optional Hobby creation", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.type(await screen.findByLabelText("Name"), "acme");
    expect(
      screen.getByRole("heading", { name: "Payment Method" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Create Workspace" }),
    ).toBeEnabled();
  });

  it("disables Create on Pro when the paid-intent gate is on and billing is not ready", async () => {
    creationState.policy = {
      mode: "all",
      paymentRequired: true,
      providerAvailable: true,
    };
    const user = userEvent.setup();
    renderPage();

    await user.type(await screen.findByLabelText("Name"), "acme");
    await user.click(screen.getByRole("radio", { name: /Pro/ }));
    expect(
      screen.getByRole("heading", { name: "Payment Method" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Create Workspace" }),
    ).toBeDisabled();
    expect(finalize).not.toHaveBeenCalled();
  });

  it("allows Pro create when the paid-intent gate is off", async () => {
    creationState.policy = {
      mode: "off",
      paymentRequired: false,
      providerAvailable: false,
    };
    const user = userEvent.setup();
    renderPage();

    await user.type(await screen.findByLabelText("Name"), "acme");
    await user.click(screen.getByRole("radio", { name: /Pro/ }));
    expect(
      screen.getByRole("heading", { name: "Payment Method" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Create Workspace" }),
    ).toBeEnabled();
    const email = screen.getByLabelText("Billing Email");
    expect(email).not.toHaveAttribute("readonly");

    await user.clear(email);
    await user.type(email, "not-an-email");
    expect(email).toBeInvalid();
    expect(email).toHaveAccessibleDescription(
      / Enter a valid billing email\.$/,
    );
  });

  // w3/166: Render's TeamPlanPicker renders Enterprise as Get in touch on New
  // Workspace too, never a selectable plan.
  it("draws Enterprise as Get in touch and cannot select or submit it", async () => {
    const user = userEvent.setup();
    renderPage();

    await screen.findByRole("heading", {
      level: 1,
      name: "Create a workspace",
    });
    expect(screen.getAllByRole("radio")).toHaveLength(3);
    expect(
      screen.queryByRole("radio", { name: /Enterprise/ }),
    ).not.toBeInTheDocument();
    const contact = screen.getByRole("link", { name: "Get in touch" });
    expect(contact).toHaveAttribute("href", "mailto:hello@bex.co");

    await user.type(screen.getByLabelText("Name"), "acme");
    await user.click(screen.getByRole("radio", { name: /Scale/ }));
    await user.keyboard("{ArrowRight}");
    await user.click(screen.getByRole("button", { name: "Create Workspace" }));

    await waitFor(() => expect(prepare).toHaveBeenCalled());
    expect(observedPlans).not.toContain("enterprise");
    expect(observedPlans.at(-1)).toBe("hobby");
  });
});

// w4/m219 (a846): a slug typed into the server-rendered form before handlers
// attach is wiped by hydration.
it("keeps the slug uneditable until hydration, then focuses it (w4/m219)", async () => {
  const router = pageRouter();
  await router.load();
  const { hydrate, getByLabelText } = serverRendered(
    <RouterProvider router={router} />,
  );
  const name = () => getByLabelText<HTMLInputElement>("Name");
  const slug = () => getByLabelText<HTMLInputElement>("Workspace slug");
  expect(name().disabled).toBe(true);
  expect(slug().disabled).toBe(true);
  await hydrate();
  expect(slug().disabled).toBe(false);
  expect(name()).toHaveFocus();
  // w3/m246: the freeform name suggests the slug until the slug is edited.
  await userEvent.type(name(), "Acme Prod");
  expect(slug().value).toBe("acme-prod");
  await userEvent.type(slug(), "-2");
  await userEvent.type(name(), "uction");
  expect(slug().value).toBe("acme-prod-2");
});

it("hands focus to the name only when nothing else holds it (w4/m219)", async () => {
  const router = pageRouter();
  await router.load();
  const { hydrate, getByLabelText } = serverRendered(
    <RouterProvider router={router} />,
  );
  const email = getByLabelText<HTMLInputElement>(/Billing email/i);
  email.focus();
  await hydrate();
  expect(email).toHaveFocus();
});

it("keeps a resumed attempt's slug locked after hydration (w4/m219)", async () => {
  creationState.attempt = {
    id: "wca-resume",
    name: "acme",
    plan: "hobby",
    billingEmail: "user@example.com",
    paymentRequired: false,
    state: "prepared",
    clientSecret: "",
    publishableKey: "",
  };
  const router = pageRouter();
  await router.load();
  const { hydrate, getByLabelText } = serverRendered(
    <RouterProvider router={router} />,
  );
  const slug = () => getByLabelText<HTMLInputElement>("Workspace slug");
  await hydrate();
  expect(slug().disabled).toBe(true);
  expect(slug().value).toBe("acme");
});

// The payment step leaves the page and comes back with the attempt alone.
it("hands a resumed attempt's name back to the account that chose it", async () => {
  const user = userEvent.setup();
  creationState.policy = {
    mode: "all",
    paymentRequired: true,
    providerAvailable: true,
  };
  const attempt: WorkspaceCreationAttempt = {
    id: "wca-named",
    name: "acme-corp",
    plan: "hobby",
    billingEmail: "user@example.com",
    paymentRequired: true,
    state: "prepared",
    clientSecret: "",
    publishableKey: "",
  };
  prepare.mockResolvedValue(attempt);
  const { unmount } = renderPage();
  await user.type(await screen.findByLabelText("Name"), "Acme Corp");
  await user.click(screen.getByRole("button", { name: /add payment method/i }));
  await waitFor(() => expect(prepare).toHaveBeenCalled());
  unmount();

  creationState.attempt = attempt;
  const resumed = renderPage();
  expect(await screen.findByLabelText("Name")).toHaveValue("Acme Corp");
  resumed.unmount();

  vi.mocked(useAccountId).mockReturnValue("usr-other");
  try {
    renderPage();
    expect(await screen.findByLabelText("Name")).toHaveValue("acme-corp");
  } finally {
    vi.mocked(useAccountId).mockReset();
  }
});

// w3/m246: an attempt resumed without its stored name (blocked storage, another
// tab, or started before names existed) still finishes, named by its slug.
it("finishes a resumed attempt with no stored name under its slug", async () => {
  creationState.attempt = {
    id: "wca-no-name",
    name: "acme",
    plan: "hobby",
    billingEmail: "user@example.com",
    paymentRequired: false,
    state: "prepared",
    clientSecret: "",
    publishableKey: "",
  };
  const user = userEvent.setup();
  renderPage();
  const create = await screen.findByRole("button", {
    name: "Create Workspace",
  });
  expect(screen.getByLabelText("Name")).toHaveValue("acme");
  await waitFor(() => expect(create).toBeEnabled());
  await user.click(create);
  await waitFor(() => expect(finalize).toHaveBeenCalled());
  expect(finalize.mock.calls[0][1]).toBe("acme");
});
