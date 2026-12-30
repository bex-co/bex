import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import {
  MaintenanceModeSection,
  type MaintenanceModeSectionProps,
} from "@/features/services/components/maintenance-mode-section";
import { PaidOnlyFooterSkeleton } from "@/features/services/components/paid-only-section";
import { usePaymentMethodRemoved } from "@/features/usage/hooks/use-payment-method-removed";
import { toResourceSnapshot } from "@/features/capabilities/lib/resource-actions";
import type { ResourceActionsState } from "@/features/capabilities/hooks/use-resource-actions";

// Stub the mutation hook so tests don't need an Apollo context.
const mockSetMaintenanceMode = vi.fn().mockResolvedValue(true);
vi.mock("@/features/services/hooks/use-maintenance-mode", () => ({
  useMaintenanceMode: () => ({
    setMaintenanceMode: mockSetMaintenanceMode,
    busy: false,
  }),
}));

vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});

// The switch reads the service's toggle decision from serverActions (w4/725).
let actions: ResourceActionsState;
vi.mock("@/features/capabilities/hooks/use-resource-actions", () => ({
  useServerActions: () => actions,
}));

/** The toggle row serverActions answers `caller` about service "web". */
function toggleAnswer(caller: "allowed" | "adminOnly" | "viewer") {
  const answer = {
    allowed: { outcome: "allowed", reason: null },
    adminOnly: {
      outcome: "denied",
      reason: "protected_environment_admin_required",
    },
    viewer: { outcome: "denied", reason: "insufficient_permission" },
  }[caller];
  return {
    status: "ready" as const,
    snapshot: toResourceSnapshot("tea-test", "web", [
      { action: "toggle_maintenance_mode", ...answer, precondition: null },
    ]),
    refresh: async () => undefined,
  };
}

const ADMIN_ONLY = "This action is limited to admins.";

/** The section on a Free service, whose footer links the Compute page. */
async function renderFree(
  props: Omit<MaintenanceModeSectionProps, "serviceId" | "serviceName">,
) {
  const rootRoute = createRootRoute();
  const indexRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => (
      <MaintenanceModeSection
        serviceId="web"
        serviceName="web"
        plan="free"
        {...props}
      />
    ),
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([indexRoute]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
  render(<RouterProvider router={router} />);
  await screen.findByText("Maintenance Mode");
}

const PHRASE = "sudo maintenance web service web";

/** Types the open confirmation's command and presses its button. */
async function confirmToggle(user: ReturnType<typeof userEvent.setup>) {
  const dialog = await screen.findByRole("alertdialog");
  await user.type(within(dialog).getByLabelText("Sudo Command"), PHRASE);
  await user.click(
    within(dialog).getByRole("button", { name: / Maintenance Mode$/ }),
  );
}

const PAID_ONLY = "Maintenance mode is only available for paid instances.";

beforeEach(() => {
  mockSetMaintenanceMode.mockClear();
  actions = toggleAnswer("allowed");
});

describe("MaintenanceModeSection", () => {
  it("shows disabled when maintenanceMode is null (never configured)", () => {
    render(
      <MaintenanceModeSection
        serviceId="web"
        serviceName="web"
        maintenanceMode={null}
      />,
    );
    expect(screen.getByText("Disabled")).toBeInTheDocument();
    expect(screen.getByRole("switch")).not.toBeChecked();
  });

  it("shows enabled and the custom uri when configured", () => {
    render(
      <MaintenanceModeSection
        serviceId="web"
        serviceName="web"
        maintenanceMode={{ enabled: true, uri: "https://status.example.com" }}
      />,
    );
    expect(screen.getByText("Enabled")).toBeInTheDocument();
    expect(screen.getByRole("switch")).toBeChecked();
    expect(screen.getByLabelText(/Custom maintenance page URL/)).toHaveValue(
      "https://status.example.com",
    );
  });

  // Render's paid-only section (w1/m1126): both rows dimmed and inert under
  // a footer with the Paid badge, Render's sentence and Upgrade.
  it("draws Render's paid-only gate on the free plan", async () => {
    await renderFree({ maintenanceMode: { enabled: false, uri: "" } });
    const footer = screen.getByRole("note");
    expect(footer).toHaveTextContent(`Paid${PAID_ONLY}Upgrade`);
    expect(
      within(footer).getByRole("link", { name: "Upgrade" }),
    ).toHaveAttribute("href", "/services/web/compute");
    const body = document.querySelector('[data-paid-only="body"]');
    expect(body).toHaveAttribute("inert");
    expect(body).toHaveAttribute("aria-disabled", "true");
    const toggle = screen.getByRole("switch", { hidden: true });
    expect(body).toContainElement(toggle);
    expect(toggle).toBeDisabled();
    // The switch keeps its own hint; the footer alone says why.
    expect(
      screen.getByText(
        "Every host this service serves will answer with the maintenance page.",
      ),
    ).toBeInTheDocument();
  });

  // Render dims the strip for PAYMENT_METHOD_REMOVED alone (w1/295).
  it("dims the paid-only strip and stops Upgrade while the payment method is removed", async () => {
    vi.mocked(usePaymentMethodRemoved).mockReturnValue(true);
    await renderFree({ maintenanceMode: { enabled: false, uri: "" } });
    const footer = screen.getByRole("note");
    expect(footer).toHaveClass("opacity-50", "pointer-events-none");
    expect(footer).toHaveTextContent(`Paid${PAID_ONLY}Upgrade`);
    // Out of the keyboard's reach too, with the sentence still readable.
    expect(
      within(footer).getByText("Upgrade").closest("[inert]"),
    ).not.toBeNull();
    expect(within(footer).getByText(PAID_ONLY).closest("[inert]")).toBeNull();
  });

  it("keeps the strip live in every other billing state", async () => {
    await renderFree({ maintenanceMode: { enabled: false, uri: "" } });
    const footer = screen.getByRole("note");
    expect(footer).not.toHaveClass("opacity-50");
    expect(footer).not.toHaveClass("pointer-events-none");
    expect(within(footer).getByText("Upgrade").closest("[inert]")).toBeNull();
  });

  it.each([true, false])(
    "draws the strip's loading frame as the strip will be (removed: %s)",
    (removed) => {
      vi.mocked(usePaymentMethodRemoved).mockReturnValue(removed);
      const { container } = render(<PaidOnlyFooterSkeleton message="…" />);
      const frame = container.querySelector(
        "[data-skeleton-item=paid-only-footer]",
      )!;
      expect(frame.classList.contains("opacity-50")).toBe(removed);
    },
  );

  it("draws no paid-only gate on a paid plan", () => {
    render(
      <MaintenanceModeSection
        serviceId="web"
        serviceName="web"
        plan="starter"
        maintenanceMode={{ enabled: false, uri: "" }}
      />,
    );
    expect(screen.getByRole("switch")).toBeEnabled();
    expect(screen.queryByRole("note")).toBeNull();
    expect(screen.queryByText(PAID_ONLY)).toBeNull();
    expect(document.querySelector("[data-paid-only]")).toBeNull();
  });

  // w5/m928: bex-api refuses turning it on while the instances still run
  // Free with a paid plan saved, so the switch says so before the click, and
  // turning it off stays open.
  it("holds the switch on Free-running instances with a paid plan saved", () => {
    render(
      <MaintenanceModeSection
        serviceId="web"
        serviceName="web"
        plan="starter"
        runningPlan="free"
        maintenanceMode={{ enabled: false, uri: "" }}
      />,
    );
    expect(screen.getByRole("switch")).toBeDisabled();
    expect(
      screen.getByText(
        "This service still runs Free. Deploy it to apply its saved compute plan, then turn on maintenance mode.",
      ),
    ).toBeInTheDocument();
  });

  // The toggle row names paid_plan_required in this state, as the verb
  // refuses it, but that precondition's shared copy is the shell's. The
  // pending-plan line stays the switch's one explanation.
  it("gives a switch held for its paid plan's deploy no shell reason", () => {
    actions = {
      status: "ready" as const,
      snapshot: toResourceSnapshot("tea-test", "web", [
        {
          action: "toggle_maintenance_mode",
          outcome: "allowed",
          reason: null,
          precondition: "paid_plan_required",
        },
      ]),
      refresh: async () => undefined,
    };
    render(
      <MaintenanceModeSection
        serviceId="web"
        serviceName="web"
        plan="starter"
        runningPlan="free"
        maintenanceMode={{ enabled: false, uri: "" }}
      />,
    );
    const toggle = screen.getByRole("switch");
    expect(toggle).toBeDisabled();
    expect(toggle.closest('[data-slot="tooltip-trigger"]')).toBeNull();
    expect(screen.queryByText(/Shell access/)).toBeNull();
    expect(
      screen.getByText(
        "This service still runs Free. Deploy it to apply its saved compute plan, then turn on maintenance mode.",
      ),
    ).toBeInTheDocument();
  });

  it("still turns it off on Free-running instances with a paid plan saved", async () => {
    const user = userEvent.setup();
    render(
      <MaintenanceModeSection
        serviceId="web"
        serviceName="web"
        plan="starter"
        runningPlan="free"
        maintenanceMode={{ enabled: true, uri: "" }}
      />,
    );
    await user.click(screen.getByRole("switch"));
    await confirmToggle(user);
    expect(mockSetMaintenanceMode).toHaveBeenCalledWith("web", false, "");
  });

  // w6/491: Render asks for one command, whichever way the switch goes.
  it.each([
    {
      enabled: false,
      title: "Enable Maintenance Mode",
      body: "This service will be unreachable from the public internet. bex will serve a maintenance page for all incoming requests.",
    },
    {
      enabled: true,
      title: "Disable Maintenance Mode",
      body: "This will resume public internet traffic to your service.",
    },
  ])(
    "$title sends nothing before Render's command, and once after",
    async ({ enabled, title, body }) => {
      const uri = "https://status.example.com";
      const user = userEvent.setup();
      render(
        <MaintenanceModeSection
          serviceId="web"
          serviceName="web"
          maintenanceMode={{ enabled, uri }}
        />,
      );

      await user.click(screen.getByRole("switch"));
      const dialog = screen.getByRole("alertdialog", { name: title });
      expect(dialog).toHaveTextContent(body);
      expect(dialog).toHaveTextContent(`Type ${PHRASE} below to confirm.`);
      const field = within(dialog).getByLabelText("Sudo Command");
      const confirm = within(dialog).getByRole("button", { name: title });
      await user.type(field, "sudo maintenance web service{Enter}");
      expect(confirm).toBeDisabled();
      await user.click(confirm);
      expect(mockSetMaintenanceMode).not.toHaveBeenCalled();

      await user.type(field, " web{Enter}");
      expect(mockSetMaintenanceMode).toHaveBeenCalledExactlyOnceWith(
        "web",
        !enabled,
        uri,
      );
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();

      // It opens empty again.
      await user.click(screen.getByRole("switch"));
      expect(screen.getByLabelText("Sudo Command")).toHaveValue("");
    },
  );

  it("URL field is disabled until Edit, Save gates on a dirty draft, and saves with the current enabled state", async () => {
    const user = userEvent.setup();
    render(
      <MaintenanceModeSection
        serviceId="web"
        serviceName="web"
        maintenanceMode={{ enabled: true, uri: "" }}
      />,
    );

    const input = screen.getByLabelText(/Custom maintenance page URL/);
    expect(input).toBeDisabled();

    await user.click(
      screen.getByRole("button", { name: "Edit maintenance page URL" }),
    );
    expect(input).toBeEnabled();
    // Save is disabled until the draft differs from the persisted URL.
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();

    await user.type(input, "https://status.example.com/m");
    const save = screen.getByRole("button", { name: "Save changes" });
    expect(save).toBeEnabled();

    await user.click(save);
    expect(mockSetMaintenanceMode).toHaveBeenCalledWith(
      "web",
      true,
      "https://status.example.com/m",
      "uri",
    );
  });

  it("does not offer a URL edit affordance on the free plan", async () => {
    await renderFree({ maintenanceMode: { enabled: false, uri: "" } });

    expect(screen.getByLabelText(/Custom maintenance page URL/)).toBeDisabled();
    expect(
      screen.queryByRole("button", {
        name: "Edit maintenance page URL",
        hidden: true,
      }),
    ).not.toBeInTheDocument();
  });

  // In a protected environment only an Admin toggles maintenance mode, either
  // way (w4/725). Before, a Developer's switch was enabled, the confirmation
  // opened, and the verb answered 403 after it. An Admin, and a Developer
  // outside a protected environment, read "allowed" and keep the switch.
  describe.each([
    ["on", false],
    ["off", true],
  ])("turning maintenance mode %s", (_, enabled) => {
    it("is disabled with Render's reason for a Developer in a protected environment", async () => {
      actions = toggleAnswer("adminOnly");
      const user = userEvent.setup();
      render(
        <MaintenanceModeSection
          serviceId="web"
          serviceName="web"
          plan="standard"
          maintenanceMode={{ enabled, uri: "" }}
        />,
      );

      const toggle = screen.getByRole("switch");
      expect(toggle).toBeDisabled();
      expect(screen.getByText(ADMIN_ONLY)).toBeInTheDocument();
      await user.click(toggle);
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
      expect(mockSetMaintenanceMode).not.toHaveBeenCalled();
    });

    it("stays enabled for a caller the projection allows", async () => {
      const user = userEvent.setup();
      render(
        <MaintenanceModeSection
          serviceId="web"
          serviceName="web"
          plan="standard"
          maintenanceMode={{ enabled, uri: "" }}
        />,
      );

      expect(screen.queryByText(ADMIN_ONLY)).not.toBeInTheDocument();
      await user.click(screen.getByRole("switch"));
      await confirmToggle(user);
      expect(mockSetMaintenanceMode).toHaveBeenCalledWith("web", !enabled, "");
    });
  });

  it("gives a Viewer the role reason", () => {
    actions = toggleAnswer("viewer");
    render(
      <MaintenanceModeSection
        serviceId="web"
        serviceName="web"
        maintenanceMode={{ enabled: false, uri: "" }}
      />,
    );
    expect(screen.getByRole("switch")).toBeDisabled();
    expect(
      screen.getByText(
        "Your role can’t perform this action. Ask a workspace admin.",
      ),
    ).toBeInTheDocument();
  });

  it("keeps the page URL editable for a Developer in a protected environment", async () => {
    actions = toggleAnswer("adminOnly");
    const user = userEvent.setup();
    render(
      <MaintenanceModeSection
        serviceId="web"
        serviceName="web"
        maintenanceMode={{ enabled: true, uri: "" }}
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit maintenance page URL" }),
    );
    await user.type(
      screen.getByLabelText(/Custom maintenance page URL/),
      "https://status.example.com/m",
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(mockSetMaintenanceMode).toHaveBeenCalledWith(
      "web",
      true,
      "https://status.example.com/m",
      "uri",
    );
  });

  it("holds the switch while access is checked, keeping its hint", () => {
    actions = { status: "checking", refresh: async () => undefined };
    render(
      <MaintenanceModeSection
        serviceId="web"
        serviceName="web"
        maintenanceMode={{ enabled: false, uri: "" }}
      />,
    );
    expect(screen.getByRole("switch")).toBeDisabled();
    expect(screen.queryByText(ADMIN_ONLY)).not.toBeInTheDocument();
    expect(
      screen.queryByText("Checking whether you can perform this action…"),
    ).not.toBeInTheDocument();
  });

  it("explains a free service's switch by its plan, not the role", async () => {
    actions = toggleAnswer("adminOnly");
    await renderFree({ maintenanceMode: { enabled: false, uri: "" } });
    expect(screen.getByRole("switch", { hidden: true })).toBeDisabled();
    expect(screen.getByRole("note")).toHaveTextContent(PAID_ONLY);
    expect(screen.queryByText(ADMIN_ONLY)).not.toBeInTheDocument();
  });
});
