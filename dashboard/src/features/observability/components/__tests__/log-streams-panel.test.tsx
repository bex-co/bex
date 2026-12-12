import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { LogStreamsPanel } from "@/features/observability/components/log-streams-panel";
import type {
  LogStreamDefaultView,
  LogStreamEligibilityView,
  LogStreamOverrideView,
} from "@/features/observability/types";

const state: {
  defaultStream: LogStreamDefaultView;
  overrides: LogStreamOverrideView[];
  eligibility: LogStreamEligibilityView;
  loading: boolean;
  error: Error | undefined;
} = {
  defaultStream: { endpoint: "", preview: "send", hasToken: false },
  overrides: [],
  eligibility: { canDrop: true, canRedirect: true },
  loading: false,
  error: undefined,
};
vi.mock("@/features/observability/hooks/use-log-streams", () => ({
  useLogStreams: () => state,
}));

// The panel renders without a router: a link is its target as an anchor.
vi.mock("@tanstack/react-router", () => ({
  Link: ({
    to,
    params,
    hash,
    children,
    className,
  }: {
    to: string;
    params?: Record<string, string>;
    hash?: string;
    children: React.ReactNode;
    className?: string;
  }) => (
    <a
      className={className}
      href={`${to.replace("$serviceId", params?.serviceId ?? "")}#${hash}`}
    >
      {children}
    </a>
  ),
}));

const saveDefault = vi.fn();
const removeDefault = vi.fn();
const saveOverride = vi.fn();
const resetOverride = vi.fn();
vi.mock("@/features/observability/hooks/use-log-stream-actions", () => ({
  useLogStreamActions: () => ({
    saveDefault,
    removeDefault,
    saveOverride,
    resetOverride,
    busy: false,
  }),
}));

let canManage = true;
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => ({ canManage, loaded: true }),
}));

vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({
    services: [
      { id: "srv-api", name: "api", type: "web_service" },
      { id: "srv-worker", name: "worker", type: "background_worker" },
      { id: "srv-site", name: "docs", type: "static_site" },
    ],
  }),
}));

beforeEach(() => {
  state.defaultStream = { endpoint: "", preview: "send", hasToken: false };
  state.overrides = [];
  state.eligibility = { canDrop: true, canRedirect: true };
  state.error = undefined;
  canManage = true;
  saveDefault.mockReset().mockResolvedValue(null);
  removeDefault.mockReset().mockResolvedValue(null);
  saveOverride.mockReset().mockResolvedValue(null);
  resetOverride.mockReset().mockResolvedValue(null);
});

describe("the default destination", () => {
  it("sets a default with Render's fields and sends the stored preview", async () => {
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    await user.click(screen.getByRole("button", { name: /Set default/ }));
    const dialog = screen.getByRole("dialog", { name: "Add Log Stream" });
    const add = within(dialog).getByRole("button", { name: "Add Log Stream" });
    expect(add).toBeDisabled();

    await user.type(
      within(dialog).getByLabelText("Log Endpoint"),
      "logs.example.com",
    );
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "Value should be in host:port format",
    );
    expect(add).toBeDisabled();

    await user.type(within(dialog).getByLabelText("Log Endpoint"), ":6514");
    await user.type(
      within(dialog).getByLabelText("Token (Optional)"),
      "s3cret",
    );
    await user.click(add);
    expect(saveDefault).toHaveBeenCalledWith(
      { endpoint: "logs.example.com:6514", token: "s3cret" },
      "send",
    );
    expect(
      screen.queryByRole("dialog", { name: "Add Log Stream" }),
    ).not.toBeInTheDocument();
  });

  it("shows that a token is stored and never its value", async () => {
    state.defaultStream = {
      endpoint: "logs.example.com:6514",
      preview: "send",
      hasToken: true,
    };
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    expect(screen.getByTestId("logstream-endpoint")).toHaveTextContent(
      "logs.example.com:6514",
    );
    expect(screen.getByTestId("logstream-token")).toHaveTextContent("••••••");

    await user.click(screen.getByRole("button", { name: "Manage log stream" }));
    await user.click(screen.getByRole("menuitem", { name: "Edit log stream" }));
    const dialog = screen.getByRole("dialog", { name: "Edit Log Stream" });
    const token = within(dialog).getByLabelText("Token (Optional)");
    expect(token).toHaveValue("");
    expect(
      within(dialog).getByRole("button", { name: "Save Changes" }),
    ).toBeDisabled();
    expect(
      within(dialog).getByText(/Leave this blank to keep it/),
    ).toBeVisible();
  });

  it("warns that a new endpoint drops the stored token, and keeps the preview setting", async () => {
    state.defaultStream = {
      endpoint: "logs.example.com:6514",
      preview: "drop",
      hasToken: true,
    };
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    await user.click(screen.getByRole("button", { name: "Manage log stream" }));
    await user.click(screen.getByRole("menuitem", { name: "Edit log stream" }));
    const dialog = screen.getByRole("dialog", { name: "Edit Log Stream" });
    const endpoint = within(dialog).getByLabelText("Log Endpoint");
    await user.clear(endpoint);
    await user.type(endpoint, "other.example.com:1");
    expect(within(dialog).getByText(/token is removed/)).toBeVisible();
    await user.click(
      within(dialog).getByRole("button", { name: "Save Changes" }),
    );
    expect(saveDefault).toHaveBeenCalledWith(
      { endpoint: "other.example.com:1", token: "" },
      "drop",
    );
  });

  it("shows a refusal inside the dialog and keeps it open", async () => {
    saveDefault.mockResolvedValue("endpoint is not a public address");
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    await user.click(screen.getByRole("button", { name: /Set default/ }));
    const dialog = screen.getByRole("dialog", { name: "Add Log Stream" });
    await user.type(
      within(dialog).getByLabelText("Log Endpoint"),
      "10.0.0.1:514",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Add Log Stream" }),
    );
    expect(
      await within(dialog).findByText("endpoint is not a public address"),
    ).toBeVisible();
  });

  it("deletes only after the phrase is typed", async () => {
    state.defaultStream = {
      endpoint: "logs.example.com:6514",
      preview: "send",
      hasToken: false,
    };
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    await user.click(screen.getByRole("button", { name: "Manage log stream" }));
    await user.click(
      screen.getByRole("menuitem", { name: "Delete log stream" }),
    );
    const dialog = screen.getByRole("alertdialog");
    const confirm = within(dialog).getByRole("button", {
      name: "Delete log stream",
    });
    expect(confirm).toBeDisabled();
    await user.type(
      within(dialog).getByRole("textbox"),
      "sudo delete log stream",
    );
    await user.click(confirm);
    expect(removeDefault).toHaveBeenCalledTimes(1);
  });
});

describe("who may change it", () => {
  it("disables every control for a non-admin and says why", () => {
    canManage = false;
    state.overrides = [
      { resourceId: "srv-api", setting: "drop", endpoint: "", hasToken: false },
    ];
    render(<LogStreamsPanel />);
    expect(screen.getByRole("button", { name: /Set default/ })).toBeDisabled();
    expect(screen.getByRole("button", { name: /Add override/ })).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Actions for api" }),
    ).toBeDisabled();
  });
});

describe("overrides", () => {
  beforeEach(() => {
    state.defaultStream = {
      endpoint: "logs.example.com:6514",
      preview: "send",
      hasToken: false,
    };
    state.overrides = [
      { resourceId: "srv-api", setting: "drop", endpoint: "", hasToken: false },
      {
        resourceId: "srv-worker",
        setting: "send",
        endpoint: "other.example.com:9",
        hasToken: true,
      },
    ];
  });

  it("lists each service by name, with Excluded for a drop", () => {
    render(<LogStreamsPanel />);
    const rows = screen.getAllByRole("row");
    expect(within(rows[1]).getByText("api")).toBeVisible();
    expect(within(rows[1]).getByText("Excluded")).toBeVisible();
    expect(within(rows[2]).getByText("worker")).toBeVisible();
    expect(within(rows[2]).getByText("other.example.com:9")).toBeVisible();
  });

  it("adds an override that forwards nothing, naming a service without one", async () => {
    state.overrides = [state.overrides[1]];
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    await user.click(screen.getByRole("button", { name: /Add override/ }));
    const dialog = screen.getByRole("dialog", {
      name: "Override default log stream",
    });
    await user.click(within(dialog).getByRole("combobox"));
    // The worker has an override already and a static site streams nothing.
    expect(screen.getByRole("option", { name: "api" })).toBeVisible();
    expect(screen.queryByRole("option", { name: "worker" })).toBeNull();
    expect(screen.queryByRole("option", { name: "docs" })).toBeNull();
    await user.click(screen.getByRole("option", { name: "api" }));
    await user.click(
      within(dialog).getByRole("radio", {
        name: "Don't forward this service's logs",
      }),
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Save override" }),
    );
    expect(saveOverride).toHaveBeenCalledWith("srv-api", { setting: "drop" });
  });

  it("redirects to another endpoint on Scale", async () => {
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    await user.click(
      screen.getByRole("button", { name: "Actions for worker" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Edit override" }));
    const dialog = screen.getByRole("dialog", {
      name: "Override default log stream",
    });
    const endpoint = within(dialog).getByLabelText("Log Endpoint");
    expect(endpoint).toHaveValue("other.example.com:9");
    await user.clear(endpoint);
    await user.type(endpoint, "third.example.com:3");
    await user.click(
      within(dialog).getByRole("button", { name: "Save override" }),
    );
    expect(saveOverride).toHaveBeenCalledWith("srv-worker", {
      setting: "send",
      endpoint: "third.example.com:3",
      token: "",
    });
  });

  it("offers only Don't forward on Pro, with the Scale badge on the other choice", async () => {
    state.eligibility = { canDrop: true, canRedirect: false };
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    await user.click(screen.getByRole("button", { name: /Add override/ }));
    const dialog = screen.getByRole("dialog", {
      name: "Override default log stream",
    });
    const send = within(dialog).getByRole("radio", {
      name: "Forward to a different destination",
    });
    expect(send).toBeDisabled();
    expect(within(dialog).getByText("Scale")).toBeVisible();
    expect(
      within(dialog).getByRole("radio", {
        name: "Don't forward this service's logs",
      }),
    ).toBeChecked();
  });

  it("offers no override on Hobby, and says what the plan needs", () => {
    state.eligibility = { canDrop: false, canRedirect: false };
    render(<LogStreamsPanel />);
    expect(screen.queryByRole("button", { name: /Add override/ })).toBeNull();
    expect(screen.getByRole("status")).toHaveTextContent(
      "needs a Pro or higher workspace",
    );
  });

  it("resets one override to the default after a confirmation", async () => {
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    await user.click(screen.getByRole("button", { name: "Actions for api" }));
    await user.click(
      screen.getByRole("menuitem", { name: "Reset to default" }),
    );
    const dialog = screen.getByRole("alertdialog");
    expect(dialog).toHaveTextContent("logs.example.com:6514");
    expect(resetOverride).not.toHaveBeenCalled();
    await user.click(
      within(dialog).getByRole("button", { name: "Confirm and reset" }),
    );
    expect(resetOverride).toHaveBeenCalledWith("srv-api");
  });
});

describe("a failed read", () => {
  it("says so in place of the sections", () => {
    state.error = new Error("boom");
    render(<LogStreamsPanel />);
    expect(screen.getByText("Couldn't load log streams")).toBeVisible();
    expect(screen.queryByRole("button", { name: /Set default/ })).toBeNull();
  });
});

describe("the overrides list", () => {
  const many = (n: number): LogStreamOverrideView[] =>
    Array.from({ length: n }, (_, i) => ({
      resourceId: `srv-${i}`,
      setting: "send" as const,
      endpoint: `logs${i}.example.com:514`,
      hasToken: false,
    }));

  it("links each service name to its own Log Stream section", () => {
    state.overrides = [
      {
        resourceId: "srv-api",
        setting: "send",
        endpoint: "logs.example.com:514",
        hasToken: false,
      },
    ];
    render(<LogStreamsPanel />);
    expect(screen.getByRole("link", { name: "api" })).toHaveAttribute(
      "href",
      "/services/srv-api/settings#service-log-stream",
    );
  });

  it("shows five rows a page and no pager below ten rows", () => {
    state.overrides = many(9);
    render(<LogStreamsPanel />);
    expect(screen.getAllByRole("row")).toHaveLength(1 + 5);
    expect(screen.queryByRole("button", { name: "Next page" })).toBeNull();
  });

  it("pages ten rows five at a time, with 5, 10 and 25 as page sizes", async () => {
    state.overrides = many(12);
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    expect(screen.getAllByRole("row")).toHaveLength(1 + 5);
    await user.click(screen.getByRole("button", { name: "Next page" }));
    expect(screen.getByText("logs5.example.com:514")).toBeInTheDocument();
    expect(screen.queryByText("logs0.example.com:514")).toBeNull();

    await user.click(
      screen.getByRole("combobox", { name: "Items to show per page" }),
    );
    expect(screen.getAllByRole("option").map((o) => o.textContent)).toEqual([
      "5 per page",
      "10 per page",
      "25 per page",
    ]);
  });
});
