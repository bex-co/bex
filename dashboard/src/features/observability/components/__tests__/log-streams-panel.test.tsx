import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { LogStreamsPanel } from "@/features/observability/components/log-streams-panel";
import type {
  LogStreamDefaultView,
  LogStreamEligibilityView,
  LogStreamOverrideView,
  LogStreamResourceView,
} from "@/features/observability/types";
import { press } from "@/test/press";

/** An override of a resource, named as bex-api's logStreamSettings names it. */
function override(
  resource: LogStreamResourceView,
  setting: "send" | "drop" = "drop",
  endpoint = "",
): LogStreamOverrideView {
  return {
    resourceId: resource.id,
    setting,
    endpoint,
    hasToken: false,
    resource,
  };
}

const API = { id: "srv-api", name: "api", type: "SERVER", subtype: "web" };
const WORKER = {
  id: "srv-worker",
  name: "worker",
  type: "SERVER",
  subtype: "worker",
};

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
      href={
        to.replace(/\$(\w+)/g, (_, key: string) => params?.[key] ?? "") +
        (hash ? `#${hash}` : "")
      }
    >
      {children}
    </a>
  ),
}));

const saveDefault = vi.fn();
const removeDefault = vi.fn();
vi.mock("@/features/observability/hooks/use-log-stream-actions", () => ({
  useLogStreamActions: () => ({
    saveDefault,
    removeDefault,
    busy: false,
  }),
}));

let canManage = true;
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => ({ canManage, loaded: true }),
}));

beforeEach(() => {
  state.defaultStream = { endpoint: "", preview: "send", hasToken: false };
  state.overrides = [];
  state.eligibility = { canDrop: true, canRedirect: true };
  state.error = undefined;
  canManage = true;
  saveDefault.mockReset().mockResolvedValue(null);
  removeDefault.mockReset().mockResolvedValue(null);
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

  // w3-routine/344: Enter in either field is a press of the dialog's button.
  describe("by Enter", () => {
    const FIELDS = ["Log Endpoint", "Token (Optional)"];

    async function openAdd() {
      const user = userEvent.setup();
      render(<LogStreamsPanel />);
      await user.click(screen.getByRole("button", { name: /Set default/ }));
      return { user, dialog: within(screen.getByRole("dialog")) };
    }

    it.each(FIELDS)("adds the stream once from %s", async (field) => {
      const { user, dialog } = await openAdd();
      await user.type(
        dialog.getByLabelText("Log Endpoint"),
        "logs.example.com:6514",
      );
      await user.type(dialog.getByLabelText(field), "{Enter}");
      expect(saveDefault).toHaveBeenCalledExactlyOnceWith(
        { endpoint: "logs.example.com:6514", token: "" },
        "send",
      );
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    it("adds nothing while the button is off, nor from Cancel", async () => {
      const { user, dialog } = await openAdd();
      for (const field of FIELDS) {
        await user.type(dialog.getByLabelText(field), "{Enter}");
      }
      await user.type(
        dialog.getByLabelText("Log Endpoint"),
        "logs.example.com:6514",
      );
      await press(user, dialog.getByRole("button", { name: "Cancel" }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(saveDefault).not.toHaveBeenCalled();
    });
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

describe("what an edit says of the stored token", () => {
  const KEEP = /A token is stored\. Leave this blank to keep it\./;
  const DROP = /The stored token is removed when the endpoint changes\./;
  const PLAIN = /bex sends the token with every log line, if you set one\./;

  async function openEdit(hasToken: boolean) {
    state.defaultStream = {
      endpoint: "logs.example.com:6514",
      preview: "send",
      hasToken,
    };
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    await user.click(screen.getByRole("button", { name: "Manage log stream" }));
    await user.click(screen.getByRole("menuitem", { name: "Edit log stream" }));
    const dialog = within(screen.getByRole("dialog"));
    return {
      user,
      dialog,
      endpoint: dialog.getByLabelText("Log Endpoint"),
      token: dialog.getByLabelText("Token (Optional)"),
    };
  }

  it("a blank token keeps it while the endpoint is the same", async () => {
    const { user, dialog, endpoint, token } = await openEdit(true);
    expect(dialog.getByText(KEEP)).toBeVisible();
    expect(token).toHaveAttribute("placeholder", "•••••• (stored)");
    // Space around the endpoint is trimmed before it is sent.
    await user.type(endpoint, " ");
    expect(dialog.getByText(KEEP)).toBeVisible();
    expect(token).toHaveAttribute("placeholder", "•••••• (stored)");
    expect(dialog.getByRole("button", { name: "Save Changes" })).toBeDisabled();
  });

  it("a blank token loses it once the endpoint differs", async () => {
    const { user, dialog, endpoint, token } = await openEdit(true);
    await user.type(endpoint, "5");
    expect(dialog.getByText(DROP)).toBeVisible();
    expect(dialog.queryByText(KEEP)).toBeNull();
    expect(token).toHaveAttribute("placeholder", "e.g., tok_123");
    await user.type(endpoint, "{Backspace}");
    expect(dialog.getByText(KEEP)).toBeVisible();
  });

  it("a new token for a new endpoint replaces it, with nothing to warn of", async () => {
    const { user, dialog, endpoint, token } = await openEdit(true);
    await user.type(endpoint, "5");
    await user.type(token, "n3w");
    expect(dialog.getByText(PLAIN)).toBeVisible();
    expect(dialog.queryByText(KEEP)).toBeNull();
    expect(dialog.queryByText(DROP)).toBeNull();
    expect(token).toHaveAttribute("placeholder", "e.g., tok_123");
  });

  it("names no stored token for a stream set without one", async () => {
    const { user, dialog, endpoint, token } = await openEdit(false);
    expect(dialog.getByText(PLAIN)).toBeVisible();
    expect(token).toHaveAttribute("placeholder", "e.g., tok_123");
    await user.type(endpoint, "5");
    expect(dialog.getByText(PLAIN)).toBeVisible();
    expect(dialog.queryByText(DROP)).toBeNull();
  });
});

it("links the card to the log streams docs in a new tab", () => {
  render(<LogStreamsPanel />);
  const link = screen.getByRole("link", { name: "Learn more." });
  expect(link).toHaveAttribute(
    "href",
    "https://bex.co/docs/platform/log-streams",
  );
  expect(link).toHaveAttribute("target", "_blank");
});

it("opens the docs' section on endpoints and tokens from the token help", async () => {
  const user = userEvent.setup();
  render(<LogStreamsPanel />);
  await user.click(screen.getByRole("button", { name: /Set default/ }));
  const link = within(
    screen.getByRole("dialog", { name: "Add Log Stream" }),
  ).getByRole("link", { name: "Learn more about tokens in our docs." });
  expect(link).toHaveAttribute(
    "href",
    "https://bex.co/docs/platform/log-streams#providers",
  );
  expect(link).toHaveAttribute("target", "_blank");
});

describe("who may change it", () => {
  it("disables every control for a non-admin and says why", () => {
    canManage = false;
    state.overrides = [override(API)];
    render(<LogStreamsPanel />);
    expect(screen.getByRole("button", { name: /Set default/ })).toBeDisabled();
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
      override(API),
      override(WORKER, "send", "other.example.com:9"),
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

  it("edits no override: no button, no row menu, and no plan line on Hobby", () => {
    state.eligibility = { canDrop: false, canRedirect: false };
    render(<LogStreamsPanel />);
    expect(screen.queryByRole("button", { name: /Add override/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Actions for/ })).toBeNull();
    expect(screen.queryByRole("status")).toBeNull();
    expect(screen.queryByText(/needs a Pro/)).toBeNull();
    expect(screen.getAllByRole("columnheader")).toHaveLength(2);
  });

  it("shows no Overrides section when the workspace has none", () => {
    state.overrides = [];
    render(<LogStreamsPanel />);
    expect(screen.queryByText("Overrides")).toBeNull();
    expect(screen.queryByRole("table")).toBeNull();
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
    Array.from({ length: n }, (_, i) =>
      override(
        { id: `srv-${i}`, name: `svc-${i}`, type: "SERVER", subtype: "web" },
        "send",
        `logs${i}.example.com:514`,
      ),
    );

  it("links each service name to its own Log Stream section", () => {
    state.overrides = [override(API, "send", "logs.example.com:514")];
    render(<LogStreamsPanel />);
    expect(screen.getByRole("link", { name: "api" })).toHaveAttribute(
      "href",
      "/services/srv-api/settings#service-log-stream",
    );
  });

  // w22/081: Render's Service cell names every row's resource with its icon;
  // bex's named only services, so a datastore's or replica's row showed a raw
  // id linked to a service page that does not exist.
  it("names a Postgres's, a read replica's and a Key Value's override and links each to a page that exists", () => {
    state.overrides = [
      override({
        id: "dpg-d1abcdefghijklmnopq0",
        name: "main-db",
        type: "POSTGRES",
        subtype: null,
      }),
      override({
        id: "dpg-d1abcdefghijklmnopq0-ro-read-replica",
        // A renamed replica: its own name, its first name kept in its id.
        name: "Analytics EU",
        type: "POSTGRES",
        subtype: null,
      }),
      override({
        id: "red-d1abcdefghijklmnopq0",
        name: "cache",
        type: "REDIS",
        subtype: null,
      }),
      override({
        id: "crn-d1abcdefghijklmnopq0",
        name: "nightly",
        type: "CRON_JOB",
        subtype: null,
      }),
      override({
        id: "srv-d1abcdefghijklmnopq0",
        name: "internal",
        type: "SERVER",
        subtype: "pserv",
      }),
    ];
    render(<LogStreamsPanel />);
    const hrefs = Object.fromEntries(
      within(screen.getByRole("table"))
        .getAllByRole("link")
        .map((a) => [a.textContent, a.getAttribute("href")]),
    );
    expect(hrefs).toEqual({
      "main-db": "/databases/dpg-d1abcdefghijklmnopq0/info#service-log-stream",
      // A replica's row reads its own name (w6/340) and opens its own Info
      // (w6/m1158).
      "Analytics EU":
        "/databases/dpg-d1abcdefghijklmnopq0-ro-read-replica/info#service-log-stream",
      cache: "/keyvalue/red-d1abcdefghijklmnopq0/info#service-log-stream",
      nightly: "/services/crn-d1abcdefghijklmnopq0/settings#service-log-stream",
      internal:
        "/services/srv-d1abcdefghijklmnopq0/settings#service-log-stream",
    });
    expect(screen.queryByText(/^(dpg|red|srv|crn)-/)).toBeNull();
    const types = (name: string) =>
      within(screen.getByRole("row", { name: new RegExp(name) }))
        .getByRole("img")
        .getAttribute("aria-label");
    expect(types("Analytics EU")).toBe("Postgres");
    expect(types("cache")).toBe("Key Value");
    expect(types("nightly")).toBe("Cron Job");
    expect(types("internal")).toBe("Private Service");
  });

  it("shows a resource of a type it does not know by name, linking nowhere", () => {
    state.overrides = [
      override({ id: "x-1", name: "mystery", type: "WORKFLOW", subtype: null }),
    ];
    render(<LogStreamsPanel />);
    expect(screen.getByText("mystery")).toBeVisible();
    expect(within(screen.getByRole("table")).queryByRole("link")).toBeNull();
  });

  it("searches overrides by their resource's name", async () => {
    state.overrides = [
      ...many(4),
      override({
        id: "red-d1abcdefghijklmnopq0",
        name: "cache",
        type: "REDIS",
        subtype: null,
      }),
    ];
    const user = userEvent.setup();
    render(<LogStreamsPanel />);
    await user.type(screen.getByRole("searchbox"), "cach");
    expect(screen.getAllByRole("row")).toHaveLength(1 + 1);
    expect(screen.getByRole("link", { name: "cache" })).toBeVisible();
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
