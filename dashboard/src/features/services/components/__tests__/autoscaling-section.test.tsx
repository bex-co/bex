import type { ReactNode } from "react";
import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { AutoscalingSection } from "../autoscaling-section";
import type { UseAutoscalingResult } from "@/features/services/hooks/use-autoscaling";

// The plan notice links to Billing; render the router Link as its anchor.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({
    to,
    children,
    className,
  }: {
    to: string;
    children: ReactNode;
    className?: string;
  }) => (
    <a href={to} className={className}>
      {children}
    </a>
  ),
}));

function storedFreeConfig(
  overrides: Partial<UseAutoscalingResult> = {},
): UseAutoscalingResult {
  return {
    enabled: true,
    loading: false,
    saving: false,
    minInstances: 1,
    maxInstances: 1,
    targetCPUPercent: 70,
    targetMemoryPercent: null,
    disabledCPUPercent: null,
    disabledMemoryPercent: null,
    metricsUnavailable: false,
    save: vi.fn(async () => true),
    disable: vi.fn(async () => true),
    ...overrides,
  };
}

describe("AutoscalingSection on the free plan (w4/365)", () => {
  it("shows a stored config as saved-but-inactive with a working turn-off", async () => {
    const as = storedFreeConfig();
    render(<AutoscalingSection autoscaling={as} plan="free" />);

    // Stored and visible — not a plain "Autoscaling off" hiding settings
    // nobody can remove.
    expect(screen.getByText("Autoscaling on")).toBeInTheDocument();
    expect(
      screen.getByText(/saved but inactive on the Free plan/),
    ).toBeInTheDocument();
    expect(screen.getByText(/Number of Instances: 1–1/)).toBeInTheDocument();

    // Turning it off is reachable and runs the existing disable flow.
    fireEvent.click(screen.getByRole("switch"));
    fireEvent.click(await screen.findByRole("button", { name: "Disable" }));
    expect(as.disable).toHaveBeenCalledOnce();
  });

  it("without a stored config keeps the paid-only gate with the switch off and disabled", () => {
    const as = storedFreeConfig({ enabled: false });
    render(<AutoscalingSection autoscaling={as} plan="free" />);

    expect(screen.getByText("Autoscaling off")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Autoscaling is available on paid plans. Upgrade to enable it.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("switch")).toBeDisabled();
  });
});

// w4/597: a disable keeps the settings turned off, so turning autoscaling back
// on starts from them and saves them unchanged.
describe("AutoscalingSection after a disable (w4/597)", () => {
  it("turns back on with the kept range and targets", async () => {
    const as = storedFreeConfig({
      enabled: false,
      minInstances: 2,
      maxInstances: 4,
      targetCPUPercent: 70,
    });
    render(
      <AutoscalingSection autoscaling={as} instances={5} plan="starter" />,
    );

    expect(screen.getByText("Autoscaling off")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("switch"));
    fireEvent.click(await screen.findByRole("button", { name: "Enable" }));
    expect(as.save).toHaveBeenCalledWith({
      minInstances: 2,
      maxInstances: 4,
      targetCPUPercent: 70,
      targetMemoryPercent: null,
    });
  });
});

// w4/m364: the operator could not read utilization on production, held every
// autoscaled service at its count, and the card still read as active
// autoscaling. A paused autoscaler now says so.
describe("AutoscalingSection while utilization metrics are unavailable (w4/m364)", () => {
  it("says autoscaling is paused and keeps the settings editable", () => {
    const as = storedFreeConfig({ maxInstances: 3, metricsUnavailable: true });
    render(<AutoscalingSection autoscaling={as} plan="starter" />);

    expect(
      screen.getByText(
        "Autoscaling is paused: utilization metrics are unavailable",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("Autoscaling on")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Save Changes" }),
    ).toBeInTheDocument();
  });

  it("shows no notice while metrics are read", () => {
    render(
      <AutoscalingSection
        autoscaling={storedFreeConfig({ maxInstances: 3 })}
        plan="starter"
      />,
    );
    expect(screen.queryByText(/Autoscaling is paused/)).not.toBeInTheDocument();
  });

  it("shows no notice when autoscaling is off", () => {
    render(
      <AutoscalingSection
        autoscaling={storedFreeConfig({
          enabled: false,
          metricsUnavailable: true,
        })}
        plan="starter"
      />,
    );
    expect(screen.queryByText(/Autoscaling is paused/)).not.toBeInTheDocument();
  });
});

// w7/m429: Render offers autoscaling on Pro workspaces and higher. On Hobby
// the card says so with a Billing link instead of letting the user fill the
// form and receive a 400. A stale enabled policy can still be turned off.
describe("AutoscalingSection on a Hobby workspace (w7/m429)", () => {
  const notice =
    "Autoscaling is available on the Pro workspace plan and higher. This workspace is on Hobby.";

  it("shows the plan notice and holds the switch off", () => {
    const as = storedFreeConfig({ enabled: false });
    render(
      <AutoscalingSection
        autoscaling={as}
        plan="starter"
        workspacePlan="hobby"
      />,
    );

    expect(screen.getByText("Autoscaling off")).toBeInTheDocument();
    expect(screen.getByText(notice, { exact: false })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open Billing" })).toHaveAttribute(
      "href",
      "/billing",
    );
    expect(screen.getByRole("switch")).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Save Changes" }),
    ).not.toBeInTheDocument();
  });

  it("shows a stale policy read-only, and turning it off still works", async () => {
    const as = storedFreeConfig({ maxInstances: 3, targetCPUPercent: 60 });
    render(
      <AutoscalingSection
        autoscaling={as}
        plan="starter"
        workspacePlan="hobby"
      />,
    );

    expect(screen.getByText("Autoscaling on")).toBeInTheDocument();
    expect(
      screen.getByText(
        /Turn off the active policy below to return to the manual instance count/,
      ),
    ).toBeInTheDocument();
    expect(screen.getByText(/Number of Instances: 1–3/)).toBeInTheDocument();
    // No editor: a change would be refused by the plan.
    expect(
      screen.queryByRole("button", { name: "Save Changes" }),
    ).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("switch"));
    fireEvent.click(await screen.findByRole("button", { name: "Disable" }));
    expect(as.disable).toHaveBeenCalledOnce();
    expect(as.save).not.toHaveBeenCalled();
  });

  it("draws the notice in the loading frame too, so the ready card does not shift", () => {
    const { unmount } = render(
      <AutoscalingSection
        autoscaling={storedFreeConfig({ loading: true, enabled: false })}
        plan="starter"
        workspacePlan="hobby"
      />,
    );
    const loading = screen.getByTestId("autoscaling-loading");
    expect(
      within(loading).getByText(notice, { exact: false }),
    ).toBeInTheDocument();
    unmount();
  });

  it("leaves Pro and higher unchanged", () => {
    for (const workspacePlan of ["pro", "scale", "enterprise", undefined]) {
      const { unmount } = render(
        <AutoscalingSection
          autoscaling={storedFreeConfig({ enabled: false })}
          plan="starter"
          workspacePlan={workspacePlan}
        />,
      );
      expect(
        screen.queryByText(notice, { exact: false }),
      ).not.toBeInTheDocument();
      const toggle = screen.getByRole("switch");
      expect(toggle).toBeEnabled();
      fireEvent.click(toggle);
      expect(
        screen.getByRole("alertdialog", { name: "Enable Autoscaling?" }),
      ).toBeInTheDocument();
      unmount();
    }
  });

  it("keeps the Free-instance rule first on a Hobby workspace", () => {
    render(
      <AutoscalingSection
        autoscaling={storedFreeConfig({ enabled: false })}
        plan="free"
        workspacePlan="hobby"
      />,
    );
    expect(
      screen.getByText(
        "Autoscaling is available on paid plans. Upgrade to enable it.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(notice, { exact: false }),
    ).not.toBeInTheDocument();
  });
});

// w4/m696: Render's switch saves nothing by itself. Turning autoscaling on asks
// first with the billing note, and turning off the last utilization target
// asks to turn autoscaling off, as Render's docs say ("If you enable neither
// toggle, autoscaling is disabled"), where bex used to refuse the save
// (Render's dashboard bundle, docs/render-artifacts/manual-scaling.md).
describe("AutoscalingSection's confirmations (w4/m696)", () => {
  const enableBody =
    "When your service scales up, each running instance uses the same compute plan and is billed accordingly.";

  // A service that never configured autoscaling reads zero bounds and no
  // target (autoscalingView of a nil spec.autoscaling).
  function neverConfigured(): UseAutoscalingResult {
    return storedFreeConfig({
      enabled: false,
      minInstances: 0,
      maxInstances: 0,
      targetCPUPercent: null,
    });
  }

  function running(overrides: Partial<UseAutoscalingResult> = {}) {
    return storedFreeConfig({ maxInstances: 3, ...overrides });
  }

  it("asks before turning autoscaling on, and Cancel saves nothing", async () => {
    const as = neverConfigured();
    render(
      <AutoscalingSection autoscaling={as} instances={3} plan="starter" />,
    );

    fireEvent.click(screen.getByRole("switch"));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Enable Autoscaling?",
    });
    expect(within(dialog).getByText(enableBody)).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));

    expect(
      screen.queryByRole("alertdialog", { name: "Enable Autoscaling?" }),
    ).not.toBeInTheDocument();
    expect(as.save).not.toHaveBeenCalled();
    expect(screen.getByText("Autoscaling off")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Save Changes" }),
    ).not.toBeInTheDocument();
  });

  it("enables from the instance count up to twice it, CPU and memory at 60%", async () => {
    const as = neverConfigured();
    render(
      <AutoscalingSection autoscaling={as} instances={3} plan="starter" />,
    );

    fireEvent.click(screen.getByRole("switch"));
    fireEvent.click(await screen.findByRole("button", { name: "Enable" }));
    expect(as.save).toHaveBeenCalledWith({
      minInstances: 3,
      maxInstances: 6,
      targetCPUPercent: 60,
      targetMemoryPercent: 60,
    });
  });

  it("holds a first enable's maximum to 100 instances", async () => {
    const as = neverConfigured();
    render(
      <AutoscalingSection autoscaling={as} instances={70} plan="starter" />,
    );

    fireEvent.click(screen.getByRole("switch"));
    fireEvent.click(await screen.findByRole("button", { name: "Enable" }));
    expect(as.save).toHaveBeenCalledWith(
      expect.objectContaining({ minInstances: 70, maxInstances: 100 }),
    );
  });

  it("asks to turn autoscaling off when the last target goes off, and Disable does", async () => {
    const as = running({ targetCPUPercent: 70, targetMemoryPercent: null });
    render(<AutoscalingSection autoscaling={as} plan="starter" />);

    fireEvent.click(
      screen.getByRole("switch", { name: "Target CPU Utilization" }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: "Disable Autoscaling?",
    });
    expect(
      within(dialog).getByText(
        "Disabling CPU-driven autoscaling will disable autoscaling entirely for this service. Are you sure?",
      ),
    ).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole("button", { name: "Disable" }));

    expect(as.disable).toHaveBeenCalledOnce();
    expect(as.save).not.toHaveBeenCalled();
    expect(screen.queryByText(/At least one utilization target/)).toBeNull();
  });

  it("names memory when memory was the last target", async () => {
    const as = running({ targetCPUPercent: null, targetMemoryPercent: 80 });
    render(<AutoscalingSection autoscaling={as} plan="starter" />);

    fireEvent.click(
      screen.getByRole("switch", { name: "Target Memory Utilization" }),
    );
    expect(
      await screen.findByText(
        "Disabling memory-driven autoscaling will disable autoscaling entirely for this service. Are you sure?",
      ),
    ).toBeInTheDocument();
  });

  it("keeps the last target on when the disable is cancelled", async () => {
    const as = running({ targetCPUPercent: 70, targetMemoryPercent: null });
    render(<AutoscalingSection autoscaling={as} plan="starter" />);

    const cpu = screen.getByRole("switch", { name: "Target CPU Utilization" });
    fireEvent.click(cpu);
    fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));

    expect(as.disable).not.toHaveBeenCalled();
    expect(cpu).toBeChecked();
    expect(screen.getByRole("button", { name: "Save Changes" })).toBeDisabled();
  });

  it("saves one of two targets turned off as an edit, with no dialog", () => {
    const as = running({ targetCPUPercent: 75, targetMemoryPercent: 80 });
    render(<AutoscalingSection autoscaling={as} plan="starter" />);

    fireEvent.click(
      screen.getByRole("switch", { name: "Target CPU Utilization" }),
    );
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Save Changes" }));
    expect(as.save).toHaveBeenCalledWith({
      minInstances: 1,
      maxInstances: 3,
      targetCPUPercent: null,
      targetMemoryPercent: 80,
      disabledCPUPercent: 75,
    });
  });

  it.each([75, 0, null])(
    "uses the saved disabled CPU percentage on re-enable (%s)",
    (disabledCPUPercent) => {
      const as = running({
        targetCPUPercent: null,
        targetMemoryPercent: 80,
        disabledCPUPercent,
      });
      render(<AutoscalingSection autoscaling={as} plan="starter" />);

      fireEvent.click(
        screen.getByRole("switch", { name: "Target CPU Utilization" }),
      );
      const expected = disabledCPUPercent || 60;
      expect(
        screen.getByRole("spinbutton", { name: "Target CPU Utilization" }),
      ).toHaveValue(expected);
      fireEvent.click(screen.getByRole("button", { name: "Save Changes" }));
      expect(as.save).toHaveBeenCalledWith(
        expect.objectContaining({ targetCPUPercent: expected }),
      );
    },
  );

  it("preserves a cleared target on an unrelated bounds save", () => {
    const as = running({ targetCPUPercent: null, targetMemoryPercent: 80 });
    render(<AutoscalingSection autoscaling={as} plan="starter" />);

    fireEvent.change(screen.getByLabelText("Maximum instances"), {
      target: { value: "5" },
    });
    fireEvent.blur(screen.getByLabelText("Maximum instances"));
    fireEvent.click(screen.getByRole("button", { name: "Save Changes" }));
    expect(as.save).toHaveBeenCalledWith({
      minInstances: 1,
      maxInstances: 5,
      targetCPUPercent: null,
      targetMemoryPercent: 80,
    });
  });

  it("enters a multi-digit maximum and saves it with one click", async () => {
    const user = userEvent.setup();
    const as = running({ minInstances: 3, maxInstances: 6 });
    render(<AutoscalingSection autoscaling={as} plan="starter" />);

    const max = screen.getByRole("spinbutton", { name: "Maximum instances" });
    await user.clear(max);
    expect(max).toHaveValue(null);
    await user.keyboard("1");
    expect(max).toHaveValue(1);
    await user.keyboard("0");
    expect(max).toHaveValue(10);
    const save = screen.getByRole("button", { name: "Save Changes" });
    expect(save).toBeEnabled();
    await user.click(save);

    expect(as.save).toHaveBeenCalledWith(
      expect.objectContaining({ minInstances: 3, maxInstances: 10 }),
    );
  });

  it("replaces a text draft when the range slider moves", async () => {
    const user = userEvent.setup();
    const as = running({ minInstances: 3, maxInstances: 6 });
    render(<AutoscalingSection autoscaling={as} plan="starter" />);

    const min = screen.getByRole("spinbutton", { name: "Minimum instances" });
    const max = screen.getByRole("spinbutton", { name: "Maximum instances" });
    await user.clear(max);
    await user.keyboard("10");
    const lowerThumb = screen.getByRole("slider", { name: "Minimum" });
    fireEvent.keyDown(lowerThumb, { key: "ArrowRight" });
    expect(min).toHaveValue(4);
    expect(max).toHaveValue(6);
  });

  it("commits utilization on Enter and clamps drafts at the field bounds", async () => {
    const user = userEvent.setup();
    const as = running({
      minInstances: 3,
      maxInstances: 6,
      targetCPUPercent: 60,
      targetMemoryPercent: 60,
    });
    render(<AutoscalingSection autoscaling={as} plan="starter" />);

    const cpu = screen.getByRole("spinbutton", {
      name: "Target CPU Utilization",
    });
    const memory = screen.getByRole("spinbutton", {
      name: "Target Memory Utilization",
    });
    const max = screen.getByRole("spinbutton", { name: "Maximum instances" });
    const save = screen.getByRole("button", { name: "Save Changes" });
    await user.clear(cpu);
    await user.keyboard("80");
    expect(cpu).toHaveValue(80);
    expect(
      screen.getByRole("slider", { name: "Target CPU Utilization" }),
    ).toHaveAttribute("aria-valuenow", "60");
    await user.keyboard("{Enter}");
    expect(as.save).not.toHaveBeenCalled();

    await user.clear(memory);
    await user.keyboard("999");
    expect(memory).toHaveValue(999);
    await user.clear(max);
    expect(memory).toHaveValue(90);
    expect(max).toHaveValue(null);
    await user.tab();
    expect(max).toHaveValue(3);
    await user.click(save);

    expect(as.save).toHaveBeenCalledWith({
      minInstances: 3,
      maxInstances: 3,
      targetCPUPercent: 80,
      targetMemoryPercent: 90,
    });
  });

  it("asks before turning autoscaling off from the switch", async () => {
    const as = running();
    render(<AutoscalingSection autoscaling={as} plan="starter" />);

    fireEvent.click(screen.getByRole("switch", { name: "Autoscaling on" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Disable Autoscaling?",
    });
    expect(
      within(dialog).getByText(
        "Your service will run the fixed number of instances specified under Manual Scaling.",
      ),
    ).toBeInTheDocument();
    fireEvent.click(within(dialog).getByRole("button", { name: "Disable" }));
    expect(as.disable).toHaveBeenCalledOnce();
  });

  it("waits for a change before Save Changes, and shows Cancel only then", () => {
    const as = running();
    render(<AutoscalingSection autoscaling={as} plan="starter" />);

    expect(screen.getByRole("button", { name: "Save Changes" })).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Cancel" }),
    ).not.toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("Maximum instances"), {
      target: { value: "5" },
    });
    fireEvent.blur(screen.getByLabelText("Maximum instances"));
    expect(screen.getByRole("button", { name: "Save Changes" })).toBeEnabled();
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByRole("button", { name: "Save Changes" })).toBeDisabled();
    expect(as.save).not.toHaveBeenCalled();
  });

  // w10/m802: surface live running instance count beside the configured min–max
  // range while keeping first-enable seeding on manual `instances`.
  it("shows live runningInstances beside the min–max controls when autoscaling is enabled", () => {
    const as = running({ minInstances: 1, maxInstances: 6 });
    const { rerender } = render(
      <AutoscalingSection
        autoscaling={as}
        instances={1}
        runningInstances={4}
        plan="starter"
      />,
    );
    expect(
      screen.getByTestId("autoscaling-running-instances"),
    ).toHaveTextContent("Currently running: 4 instances");

    rerender(
      <AutoscalingSection
        autoscaling={as}
        instances={1}
        runningInstances={1}
        plan="starter"
      />,
    );
    expect(
      screen.getByTestId("autoscaling-running-instances"),
    ).toHaveTextContent("Currently running: 1 instance");

    rerender(
      <AutoscalingSection
        autoscaling={as}
        instances={1}
        runningInstances={null}
        plan="starter"
      />,
    );
    expect(
      screen.queryByTestId("autoscaling-running-instances"),
    ).not.toBeInTheDocument();
  });

  it("seeds first-enable min/max from manual instances rather than runningInstances", async () => {
    const as = neverConfigured();
    render(
      <AutoscalingSection
        autoscaling={as}
        instances={2}
        runningInstances={5}
        plan="starter"
      />,
    );
    expect(
      screen.queryByTestId("autoscaling-running-instances"),
    ).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("switch", { name: "Autoscaling off" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Enable Autoscaling?",
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Enable" }));
    expect(as.save).toHaveBeenCalledWith({
      minInstances: 2,
      maxInstances: 4,
      targetCPUPercent: 60,
      targetMemoryPercent: 60,
    });
  });
});
