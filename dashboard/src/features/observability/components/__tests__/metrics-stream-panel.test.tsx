import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MetricsStreamPanel } from "@/features/observability/components/metrics-stream-panel";
import type { MetricsStreamView } from "@/features/observability/hooks/use-metrics-stream";

const state: {
  stream: MetricsStreamView | null;
  loading: boolean;
  error: Error | undefined;
} = { stream: null, loading: false, error: undefined };
vi.mock("@/features/observability/hooks/use-metrics-stream", () => ({
  useMetricsStream: () => state,
}));

const plan = { canDrop: true, loading: false };
vi.mock("@/features/observability/hooks/use-log-streams", () => ({
  useLogStreams: () => ({
    eligibility: { canDrop: plan.canDrop, canRedirect: false },
    loading: plan.loading,
  }),
}));

vi.mock("@tanstack/react-router", () => ({
  Link: ({ to, children }: { to: string; children: React.ReactNode }) => (
    <a href={to}>{children}</a>
  ),
}));

const add = vi.fn();
const edit = vi.fn();
const remove = vi.fn();
vi.mock("@/features/observability/hooks/use-metrics-stream-actions", () => ({
  useMetricsStreamActions: () => ({ add, edit, remove, busy: false }),
}));

let canManage = true;
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => ({ canManage, loaded: true }),
}));

// Radix's Select needs pointer APIs jsdom lacks; a native select keeps the
// dialog's own logic under test.
vi.mock("@/common/components/ui/select", async () => {
  const React = await import("react");
  const Ctx = React.createContext<{
    value: string;
    onValueChange: (v: string) => void;
    id?: string;
  }>({ value: "", onValueChange: () => {} });
  return {
    Select: ({
      value,
      onValueChange,
      children,
    }: {
      value: string;
      onValueChange: (v: string) => void;
      children: React.ReactNode;
    }) => (
      <Ctx.Provider value={{ value, onValueChange }}>{children}</Ctx.Provider>
    ),
    SelectTrigger: ({ id }: { id?: string }) => {
      const c = React.useContext(Ctx);
      return <SelectHost id={id} ctx={c} />;
    },
    SelectValue: () => null,
    SelectContent: () => null,
    SelectItem: () => null,
  };
});
function SelectHost({
  id,
  ctx,
}: {
  id?: string;
  ctx: { value: string; onValueChange: (v: string) => void };
}) {
  return (
    <select
      id={id}
      value={ctx.value}
      onChange={(e) => ctx.onValueChange(e.target.value)}
    >
      <option value="" />
      {SELECT_OPTIONS[id ?? ""]?.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </select>
  );
}
const SELECT_OPTIONS: Record<string, { value: string; label: string }[]> = {
  "metrics-provider": [
    { value: "DATADOG", label: "Datadog" },
    { value: "CUSTOM", label: "Custom" },
    { value: "BETTER_STACK", label: "Better Stack" },
  ],
  "metrics-url": [
    { value: "https://api.datadoghq.eu/api/v2/series", label: "EU1" },
    { value: "https://api.datadoghq.com/api/v2/series", label: "US1" },
  ],
};

beforeEach(() => {
  state.stream = null;
  state.error = undefined;
  plan.canDrop = true;
  plan.loading = false;
  canManage = true;
  add.mockReset().mockResolvedValue(null);
  edit.mockReset().mockResolvedValue(null);
  remove.mockReset().mockResolvedValue(null);
});

describe("adding a destination", () => {
  it("shows a provider's own fields and sends its URL and token", async () => {
    const user = userEvent.setup();
    render(<MetricsStreamPanel />);
    await user.click(screen.getByRole("button", { name: /Add destination/ }));
    const dialog = screen.getByRole("dialog", { name: "Add Metrics Stream" });
    const confirm = within(dialog).getByRole("button", {
      name: "Add destination",
    });
    expect(confirm).toBeDisabled();

    await user.selectOptions(
      within(dialog).getByLabelText("Observability provider"),
      "DATADOG",
    );
    expect(within(dialog).getByLabelText("Datadog site")).toBeVisible();
    expect(within(dialog).getByLabelText("API key")).toBeVisible();
    await user.selectOptions(
      within(dialog).getByLabelText("Datadog site"),
      "https://api.datadoghq.eu/api/v2/series",
    );
    await user.type(within(dialog).getByLabelText("API key"), "k3y");
    await user.click(confirm);
    expect(add).toHaveBeenCalledWith({
      provider: "DATADOG",
      url: "https://api.datadoghq.eu/api/v2/series",
      token: "k3y",
    });
  });

  it("clears both fields when the provider changes, and checks the URL", async () => {
    const user = userEvent.setup();
    render(<MetricsStreamPanel />);
    await user.click(screen.getByRole("button", { name: /Add destination/ }));
    const dialog = screen.getByRole("dialog");
    await user.selectOptions(
      within(dialog).getByLabelText("Observability provider"),
      "CUSTOM",
    );
    await user.type(within(dialog).getByLabelText("Endpoint"), "not a url");
    await user.type(within(dialog).getByLabelText("Token"), "t");
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "Not a valid URL",
    );
    expect(
      within(dialog).getByRole("button", { name: "Add destination" }),
    ).toBeDisabled();
    expect(add).not.toHaveBeenCalled();

    await user.selectOptions(
      within(dialog).getByLabelText("Observability provider"),
      "BETTER_STACK",
    );
    expect(within(dialog).getByLabelText("Ingesting host")).toHaveValue("");
    expect(within(dialog).getByLabelText("Source token")).toHaveValue("");
    await user.type(
      within(dialog).getByLabelText("Ingesting host"),
      "s1.eu-nbg-2.betterstackdata.com",
    );
    await user.type(within(dialog).getByLabelText("Source token"), "tok");
    await user.click(
      within(dialog).getByRole("button", { name: "Add destination" }),
    );
    expect(add).toHaveBeenCalledWith({
      provider: "BETTER_STACK",
      url: "https://s1.eu-nbg-2.betterstackdata.com",
      token: "tok",
    });
  });

  it("shows a refusal inside the dialog and keeps it open", async () => {
    add.mockResolvedValue("url is not a public address");
    const user = userEvent.setup();
    render(<MetricsStreamPanel />);
    await user.click(screen.getByRole("button", { name: /Add destination/ }));
    const dialog = screen.getByRole("dialog");
    await user.selectOptions(
      within(dialog).getByLabelText("Observability provider"),
      "CUSTOM",
    );
    await user.type(
      within(dialog).getByLabelText("Endpoint"),
      "https://10.0.0.1:8000",
    );
    await user.type(within(dialog).getByLabelText("Token"), "t");
    await user.click(
      within(dialog).getByRole("button", { name: "Add destination" }),
    );
    expect(
      await within(dialog).findByText("url is not a public address"),
    ).toBeVisible();
  });
});

describe("a stored destination", () => {
  beforeEach(() => {
    state.stream = {
      provider: "DATADOG",
      url: "https://api.datadoghq.com/api/v2/series",
    };
  });

  it("names the provider and endpoint, never a token", () => {
    render(<MetricsStreamPanel />);
    expect(screen.getByTestId("metrics-provider")).toHaveTextContent("Datadog");
    expect(screen.getByTestId("metrics-endpoint")).toHaveTextContent(
      "https://api.datadoghq.com/api/v2/series",
    );
    expect(
      screen.queryByRole("button", { name: /Add destination/ }),
    ).not.toBeInTheDocument();
  });

  it("edits with a blank token, which keeps the stored one", async () => {
    const user = userEvent.setup();
    render(<MetricsStreamPanel />);
    await user.click(
      screen.getByRole("button", { name: "Manage metrics destination" }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Edit destination" }),
    );
    const dialog = screen.getByRole("dialog", {
      name: "Edit Datadog Metrics Stream",
    });
    expect(
      within(dialog).queryByLabelText("Observability provider"),
    ).not.toBeInTheDocument();
    const save = within(dialog).getByRole("button", { name: "Save Changes" });
    expect(save).toBeDisabled();
    await user.selectOptions(
      within(dialog).getByLabelText("Datadog site"),
      "https://api.datadoghq.eu/api/v2/series",
    );
    await user.click(save);
    expect(edit).toHaveBeenCalledWith({
      provider: "DATADOG",
      url: "https://api.datadoghq.eu/api/v2/series",
      token: "",
    });
  });

  it("deletes only after the phrase is typed", async () => {
    const user = userEvent.setup();
    render(<MetricsStreamPanel />);
    await user.click(
      screen.getByRole("button", { name: "Manage metrics destination" }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Delete destination" }),
    );
    const dialog = screen.getByRole("alertdialog");
    const confirm = within(dialog).getByRole("button", {
      name: "Delete metrics stream",
    });
    expect(confirm).toBeDisabled();
    await user.type(
      within(dialog).getByRole("textbox"),
      "sudo delete metrics stream",
    );
    await user.click(confirm);
    expect(remove).toHaveBeenCalledTimes(1);
  });
});

it("links the card to the metrics streams docs in a new tab", () => {
  render(<MetricsStreamPanel />);
  const link = screen.getByRole("link", { name: "Learn more." });
  expect(link).toHaveAttribute(
    "href",
    "https://bex.co/docs/platform/metrics-streams",
  );
  expect(link).toHaveAttribute("target", "_blank");
});

describe("plan and role states", () => {
  it("disables Add for a non-Admin", () => {
    canManage = false;
    render(<MetricsStreamPanel />);
    expect(
      screen.getByRole("button", { name: /Add destination/ }),
    ).toBeDisabled();
  });

  it("shows the upgrade state on Hobby and disables Add", () => {
    plan.canDrop = false;
    render(<MetricsStreamPanel />);
    expect(
      screen.getByRole("button", { name: /Add destination/ }),
    ).toBeDisabled();
    expect(screen.getByRole("status")).toHaveTextContent("Professional plan");
    expect(screen.getByRole("link", { name: "Upgrade" })).toHaveAttribute(
      "href",
      "/billing",
    );
  });

  it("shows no upgrade notice while the plan is still loading", () => {
    plan.canDrop = false;
    plan.loading = true;
    render(<MetricsStreamPanel />);
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
  });
});
