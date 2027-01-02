import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { MetricsStreamPanel } from "@/features/observability/components/metrics-stream-panel";
import type { MetricsStreamView } from "@/features/observability/hooks/use-metrics-stream";
import { METRICS_PROVIDERS } from "@/features/observability/lib/metrics-providers";
import { press } from "@/test/press";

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

beforeAll(() => {
  // Radix Select's pointer handling, which jsdom lacks.
  Element.prototype.hasPointerCapture ??= () => false;
  Element.prototype.releasePointerCapture ??= () => {};
  Element.prototype.scrollIntoView ??= () => {};
});

/** Opens a dropdown of the dialog and picks a choice by its text. */
async function pick(user: UserEvent, field: string, choice: string) {
  await user.click(screen.getByRole("combobox", { name: field }));
  await user.click(screen.getByRole("option", { name: choice }));
}

async function openEdit(stream: MetricsStreamView) {
  state.stream = stream;
  const user = userEvent.setup();
  render(<MetricsStreamPanel />);
  await user.click(
    screen.getByRole("button", { name: "Manage metrics destination" }),
  );
  await user.click(screen.getByRole("menuitem", { name: "Edit destination" }));
  return { user, dialog: within(screen.getByRole("dialog")) };
}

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

    await pick(user, "Observability provider", "Datadog");
    // Render's closed field reads "Select" until a site is chosen.
    expect(within(dialog).getByLabelText("Datadog site")).toHaveTextContent(
      /^Select$/,
    );
    expect(within(dialog).getByLabelText("API key")).toBeVisible();
    await pick(user, "Datadog site", "EU1 - datadoghq.eu");
    await user.type(within(dialog).getByLabelText("API key"), "k3y");
    await user.click(confirm);
    expect(add).toHaveBeenCalledWith({
      provider: "DATADOG",
      url: "https://api.datadoghq.eu/api/v2/series",
      token: "k3y",
    });
  });

  it.each([
    ["Custom", "Endpoint", "Token"],
    ["Datadog", "Datadog site", "API key"],
  ])(
    "says in each field of %s why it is marked",
    async (provider, ...labels) => {
      const user = userEvent.setup();
      render(<MetricsStreamPanel />);
      await user.click(screen.getByRole("button", { name: /Add destination/ }));
      const dialog = screen.getByRole("dialog");
      await pick(user, "Observability provider", provider);
      const fields = labels.map((label) =>
        within(dialog).getByLabelText(label),
      );
      for (const field of fields)
        expect(field).not.toHaveAccessibleDescription();
      fireEvent.submit(fields[0].closest("form")!);
      for (const field of fields) {
        expect(field).toBeInvalid();
        expect(field).toHaveAccessibleDescription("Required field");
      }
      expect(add).not.toHaveBeenCalled();
    },
  );

  it("marks a chosen site no longer", async () => {
    const user = userEvent.setup();
    render(<MetricsStreamPanel />);
    await user.click(screen.getByRole("button", { name: /Add destination/ }));
    await pick(user, "Observability provider", "Datadog");
    const site = screen.getByRole("combobox", { name: "Datadog site" });
    fireEvent.submit(site.closest("form")!);
    expect(site).toBeInvalid();
    await pick(user, "Datadog site", "EU1 - datadoghq.eu");
    expect(site).toBeValid();
    expect(site).not.toHaveAccessibleDescription();
  });

  it("clears both fields when the provider changes, and checks the URL", async () => {
    const user = userEvent.setup();
    render(<MetricsStreamPanel />);
    await user.click(screen.getByRole("button", { name: /Add destination/ }));
    const dialog = screen.getByRole("dialog");
    await pick(user, "Observability provider", "Custom");
    await user.type(within(dialog).getByLabelText("Endpoint"), "not a url");
    await user.type(within(dialog).getByLabelText("Token"), "t");
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "Not a valid URL",
    );
    expect(
      within(dialog).getByLabelText("Endpoint"),
    ).toHaveAccessibleDescription("Not a valid URL");
    expect(
      within(dialog).getByRole("button", { name: "Add destination" }),
    ).toBeDisabled();
    expect(add).not.toHaveBeenCalled();

    await pick(user, "Observability provider", "Better Stack");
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
    await pick(user, "Observability provider", "Custom");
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

// w3-routine/344: Enter in either field is a press of the dialog's button.
describe("by Enter", () => {
  const STREAM = {
    provider: "CUSTOM",
    url: "https://otel.example.com:8000",
    hasToken: true,
  };

  it.each(["Endpoint", "Token"])("adds once from %s", async (field) => {
    const user = userEvent.setup();
    render(<MetricsStreamPanel />);
    await user.click(screen.getByRole("button", { name: /Add destination/ }));
    await pick(user, "Observability provider", "Custom");
    await user.type(screen.getByLabelText("Endpoint"), STREAM.url);
    await user.type(screen.getByLabelText("Token"), "t");
    await user.type(screen.getByLabelText(field), "{Enter}");
    expect(add).toHaveBeenCalledExactlyOnceWith({
      provider: "CUSTOM",
      url: STREAM.url,
      token: "t",
    });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("saves an edit once from Endpoint", async () => {
    const { user, dialog } = await openEdit(STREAM);
    await user.type(dialog.getByLabelText("Endpoint"), "/v1{Enter}");
    expect(edit).toHaveBeenCalledExactlyOnceWith({
      provider: "CUSTOM",
      url: `${STREAM.url}/v1`,
      token: "",
    });
  });

  it("sends nothing while the button is off, nor from Cancel", async () => {
    // Off: nothing has changed yet.
    const { user, dialog } = await openEdit(STREAM);
    await user.type(dialog.getByLabelText("Endpoint"), "{Enter}");
    await user.type(dialog.getByLabelText("Token"), "{Enter}");
    await user.type(dialog.getByLabelText("Token"), "t");
    await press(user, dialog.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(edit).not.toHaveBeenCalled();
  });
});

describe("the dropdowns' choices", () => {
  it("sets Custom apart from the named providers", async () => {
    const user = userEvent.setup();
    render(<MetricsStreamPanel />);
    await user.click(screen.getByRole("button", { name: /Add destination/ }));
    await user.click(
      screen.getByRole("combobox", { name: "Observability provider" }),
    );
    // Radix hides a separator from assistive technology, so it has no role.
    const list = screen.getByRole("listbox");
    const separators = list.querySelectorAll("[data-slot=select-separator]");
    expect(separators).toHaveLength(1);
    expect(separators[0].previousElementSibling).toHaveTextContent("SigNoz");
    expect(separators[0].nextElementSibling).toHaveTextContent("Custom");
  });

  // The choices' words are pinned in metrics-providers.test.ts.
  it.each(
    METRICS_PROVIDERS.flatMap(({ value, url }) =>
      (url.options ?? []).map((option) => ({
        provider: value,
        field: url.label,
        url: option.url,
        choice: option.label,
      })),
    ),
  )(
    "opens $provider stored as $url on $choice",
    async ({ provider, field, url, choice }) => {
      const { user, dialog } = await openEdit({
        provider,
        url,
        hasToken: true,
      });
      const closed = dialog.getByRole("combobox", { name: field });
      expect(closed).toHaveTextContent(choice);
      await user.click(closed);
      expect(screen.getByRole("option", { selected: true })).toHaveTextContent(
        choice,
      );
    },
  );
});

describe("a stored destination", () => {
  beforeEach(() => {
    state.stream = {
      provider: "DATADOG",
      url: "https://api.datadoghq.com/api/v2/series",
      hasToken: true,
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

  it("edits the provider's own fields, and not the provider", async () => {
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
    await pick(user, "Datadog site", "EU1 - datadoghq.eu");
    await user.type(within(dialog).getByLabelText("API key"), "k3y");
    await user.click(save);
    expect(edit).toHaveBeenCalledWith({
      provider: "DATADOG",
      url: "https://api.datadoghq.eu/api/v2/series",
      token: "k3y",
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

// bex-api keeps a stored token only while the URL stays the same.
describe("what an edit says of the stored token", () => {
  const KEEP = /A token is stored\. Leave this blank to keep it\./;
  const DROP = /The stored token is removed when the endpoint changes\./;

  const custom = (hasToken: boolean) => ({
    provider: "CUSTOM",
    url: "https://otel.example.com",
    hasToken,
  });

  it("a blank token keeps it while the URL is the same", async () => {
    const { user, dialog } = await openEdit(custom(true));
    expect(dialog.getByText(KEEP)).toBeVisible();
    expect(dialog.getByLabelText("Token")).toHaveAttribute(
      "placeholder",
      "•••••• (stored)",
    );
    // Space around the URL is trimmed before it is sent.
    await user.type(dialog.getByLabelText("Endpoint"), " ");
    expect(dialog.getByText(KEEP)).toBeVisible();
    expect(dialog.queryByText(DROP)).toBeNull();
  });

  it("a blank token loses it once the URL differs", async () => {
    const { user, dialog } = await openEdit(custom(true));
    const url = dialog.getByLabelText("Endpoint");
    await user.type(url, "/v2");
    expect(dialog.getByText(DROP)).toBeVisible();
    expect(dialog.queryByText(KEEP)).toBeNull();
    expect(dialog.getByLabelText("Token")).toHaveAttribute(
      "placeholder",
      "e.g. tok_1a2b3c4d5e6f",
    );
    await user.type(url, "{Backspace}{Backspace}{Backspace}");
    expect(dialog.getByText(KEEP)).toBeVisible();
  });

  it("a new token for a new URL replaces it, with nothing to warn of", async () => {
    const { user, dialog } = await openEdit(custom(true));
    await user.type(dialog.getByLabelText("Endpoint"), "/v2");
    await user.type(dialog.getByLabelText("Token"), "n3w");
    expect(dialog.queryByText(DROP)).toBeNull();
    expect(dialog.queryByText(KEEP)).toBeNull();
    await user.click(dialog.getByRole("button", { name: "Save Changes" }));
    expect(edit).toHaveBeenCalledWith({
      provider: "CUSTOM",
      url: "https://otel.example.com/v2",
      token: "n3w",
    });
  });

  it("names no stored token for a stream set without one", async () => {
    const { user, dialog } = await openEdit(custom(false));
    const token = dialog.getByLabelText("Token");
    expect(dialog.queryByText(KEEP)).toBeNull();
    expect(token).toHaveAttribute("placeholder", "e.g. tok_1a2b3c4d5e6f");
    await user.type(dialog.getByLabelText("Endpoint"), "/v2");
    expect(dialog.queryByText(DROP)).toBeNull();
    expect(
      dialog.getByText("API key or token for the custom provider."),
    ).toBeVisible();
  });

  it("reads a Better Stack host typed without https:// as the stored URL", async () => {
    const { user, dialog } = await openEdit({
      provider: "BETTER_STACK",
      url: "https://s1.eu-nbg-2.betterstackdata.com",
      hasToken: true,
    });
    const host = dialog.getByLabelText("Ingesting host");
    await user.clear(host);
    expect(dialog.getByText(DROP)).toBeVisible();
    await user.type(host, "s1.eu-nbg-2.betterstackdata.com");
    expect(dialog.getByText(KEEP)).toBeVisible();
    expect(dialog.queryByText(DROP)).toBeNull();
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
  // Not by colour alone inside its sentence (w3-routine/322).
  expect(link).toHaveClass("underline");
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
