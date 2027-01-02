import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { DatastoreLogStreamSections } from "@/features/observability/components/datastore-log-stream-sections";
import type { UseLogStreamsResult } from "@/features/observability/hooks/use-log-streams";

const PG = "dpg-d1abcdefghijklmnopq0";
const REPLICA = `${PG}-ro-reports`;
const KV = "red-d1abcdefghijklmnopq0";

const state: UseLogStreamsResult = {
  defaultStream: { endpoint: "", preview: "send", hasToken: false },
  overrides: [],
  eligibility: { canDrop: true, canRedirect: true },
  loading: false,
  error: undefined,
};
vi.mock("@/features/observability/hooks/use-log-streams", () => ({
  useLogStreams: () => state,
}));

const saveOverride = vi.fn();
const resetOverride = vi.fn();
vi.mock("@/features/observability/hooks/use-log-stream-actions", () => ({
  useLogStreamActions: () => ({ saveOverride, resetOverride, busy: false }),
}));

let canManage = true;
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => ({ canManage, loaded: true }),
}));

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
}));

function override(resourceId: string, endpoint: string) {
  return {
    resourceId,
    setting: "send" as const,
    endpoint,
    hasToken: false,
    resource: { id: resourceId, name: "x", type: "POSTGRES", subtype: null },
  };
}

beforeEach(() => {
  state.defaultStream = { endpoint: "", preview: "send", hasToken: false };
  state.overrides = [];
  state.eligibility = { canDrop: true, canRedirect: true };
  state.loading = false;
  canManage = true;
  saveOverride.mockReset().mockResolvedValue(null);
  resetOverride.mockReset().mockResolvedValue(null);
});

describe("DatastoreLogStreamSections", () => {
  // A Postgres's Info holds its own section only: each read replica's is on
  // the replica's own Info (w6/m1158).
  it("shows the datastore's one section, on Pro and Scale only", () => {
    const { container, rerender } = render(
      <DatastoreLogStreamSections id={PG} name="main" />,
    );
    expect(screen.getAllByText("Log Stream")).toHaveLength(1);
    expect(container.querySelector("#service-log-stream")).not.toBeNull();

    state.eligibility = { canDrop: false, canRedirect: false };
    rerender(<DatastoreLogStreamSections id={PG} name="main" />);
    expect(screen.queryByText("Log Stream")).toBeNull();

    state.eligibility = { canDrop: true, canRedirect: true };
    state.loading = true;
    rerender(<DatastoreLogStreamSections id={PG} name="main" />);
    expect(screen.queryByText("Log Stream")).toBeNull();
  });

  it("links the section to the log streams docs in a new tab", () => {
    render(<DatastoreLogStreamSections id={PG} name="main" />);
    const link = screen.getByRole("link", { name: "Learn more." });
    expect(link).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/log-streams",
    );
    expect(link).toHaveAttribute("target", "_blank");
    // Not by colour alone inside its sentence (w3-routine/322).
    expect(link).toHaveClass("underline");
  });

  it("sets a Key Value's redirect under its own id", async () => {
    const user = userEvent.setup();
    render(<DatastoreLogStreamSections id={KV} name="cache" />);
    await user.click(
      screen.getByRole("button", { name: "Override service log stream" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Override" }));
    const endpoint = screen.getByLabelText("Log Endpoint");
    await user.type(endpoint, "logs.papertrailapp.com");
    expect(endpoint).toBeInvalid();
    expect(endpoint).toHaveAccessibleDescription(
      /^Value should be in host:port format/,
    );
    await user.type(endpoint, ":54321");
    expect(endpoint).toBeValid();
    expect(endpoint).not.toHaveAccessibleDescription();
    await user.click(screen.getByRole("button", { name: "Save override" }));
    expect(saveOverride).toHaveBeenCalledWith(KV, {
      setting: "send",
      endpoint: "logs.papertrailapp.com:54321",
      token: "",
    });
  });

  // w3-routine/344
  it.each(["Log Endpoint", /^Token/])(
    "saves the override once by Enter in %s",
    async (field) => {
      const user = userEvent.setup();
      render(<DatastoreLogStreamSections id={KV} name="cache" />);
      await user.click(
        screen.getByRole("button", { name: "Override service log stream" }),
      );
      await user.click(screen.getByRole("menuitem", { name: "Override" }));
      await user.type(
        screen.getByLabelText("Log Endpoint"),
        "logs.example.com:6514",
      );
      await user.type(screen.getByLabelText(field), "{Enter}");
      expect(saveOverride).toHaveBeenCalledOnce();
    },
  );

  it("keys a replica's override by the replica's id, not its Postgres's", async () => {
    const user = userEvent.setup();
    render(
      <DatastoreLogStreamSections
        id={REPLICA}
        name="reports"
        inheritFrom={PG}
      />,
    );
    const section = document.getElementById(
      "service-log-stream",
    ) as HTMLElement;
    await user.click(
      within(section).getByRole("button", {
        name: "Override service log stream",
      }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Override" }));
    await user.click(
      screen.getByLabelText("Don't forward this service's logs"),
    );
    await user.click(screen.getByRole("button", { name: "Save override" }));
    expect(saveOverride).toHaveBeenCalledWith(REPLICA, { setting: "drop" });
  });

  it("offers only 'Don't forward' on Pro", async () => {
    state.eligibility = { canDrop: true, canRedirect: false };
    const user = userEvent.setup();
    render(<DatastoreLogStreamSections id={KV} name="cache" />);
    await user.click(
      screen.getByRole("button", { name: "Override service log stream" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Override" }));
    expect(
      screen.getByLabelText("Forward to a different destination"),
    ).toBeDisabled();
    expect(
      screen.getByLabelText("Don't forward this service's logs"),
    ).toBeChecked();
  });

  it("resets an override with its own id", async () => {
    state.overrides = [override(PG, "logs.example.com:6514")];
    const user = userEvent.setup();
    render(<DatastoreLogStreamSections id={PG} name="main" />);
    expect(screen.getByTestId("service-logstream-endpoint")).toHaveTextContent(
      "logs.example.com:6514",
    );
    await user.click(
      screen.getByRole("button", { name: "Override service log stream" }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Reset to default" }),
    );
    await user.click(screen.getByRole("button", { name: "Confirm and reset" }));
    expect(resetOverride).toHaveBeenCalledWith(PG);
  });

  it("shows a replica with no override of its own the Postgres's, and cannot reset it", async () => {
    state.overrides = [override(PG, "logs.example.com:6514")];
    const user = userEvent.setup();
    render(
      <DatastoreLogStreamSections
        id={REPLICA}
        name="reports"
        inheritFrom={PG}
      />,
    );
    const section = document.getElementById(
      "service-log-stream",
    ) as HTMLElement;
    expect(
      within(section).getByTestId("service-logstream-endpoint"),
    ).toHaveTextContent("logs.example.com:6514");
    expect(
      within(section).getByText("Set by the Postgres log stream"),
    ).toBeInTheDocument();
    await user.click(
      within(section).getByRole("button", {
        name: "Override service log stream",
      }),
    );
    expect(
      screen.getByRole("menuitem", { name: "Reset to default" }),
    ).toHaveAttribute("aria-disabled", "true");
  });

  // A reset leaves the replica on its Postgres's override (ADR129 D8c), so
  // the dialog names that destination, not the workspace default (walked on
  // dev-2, w2/m1102/t006).
  it.each([
    [
      "send",
      "reports will forward its logs to its Postgres's destination, logs.example.com:6514.",
    ],
    [
      "drop",
      "reports will forward no logs, because its Postgres forwards none.",
    ],
  ] as const)(
    "tells a replica's reset it falls back to its Postgres's %s override",
    async (setting, body) => {
      state.defaultStream = {
        endpoint: "logs.default.example.com:514",
        preview: "send",
        hasToken: false,
      };
      state.overrides = [
        {
          ...override(PG, setting === "send" ? "logs.example.com:6514" : ""),
          setting,
          hasToken: setting === "send",
        },
        override(REPLICA, "logs.replica.example.com:6514"),
      ];
      const user = userEvent.setup();
      render(
        <DatastoreLogStreamSections
          id={REPLICA}
          name="reports"
          inheritFrom={PG}
        />,
      );
      await user.click(
        screen.getByRole("button", { name: "Override service log stream" }),
      );
      await user.click(
        screen.getByRole("menuitem", { name: "Reset to default" }),
      );
      const dialog = screen.getByRole("alertdialog");
      expect(dialog).toHaveTextContent(body);
      expect(dialog).not.toHaveTextContent("logs.default.example.com");
      if (setting === "send") expect(dialog).toHaveTextContent("Token: ••••••");
      else expect(dialog).not.toHaveTextContent("Token:");
      await user.click(
        screen.getByRole("button", { name: "Confirm and reset" }),
      );
      expect(resetOverride).toHaveBeenCalledWith(REPLICA);
    },
  );

  // bex-api drops a stored token when the endpoint changes, so the edit says
  // so, as the default stream's dialog does (walked on dev-2, w2/m1102/t006).
  describe("what an edit says of the stored token", () => {
    const KEEP = "A token is stored. Leave this blank to keep it.";
    const DROP =
      "The stored token is removed when the endpoint changes. Enter a token to keep sending one.";

    async function openEdit(hasToken: boolean) {
      state.overrides = [
        { ...override(PG, "logs.example.com:6514"), hasToken },
      ];
      const user = userEvent.setup();
      render(<DatastoreLogStreamSections id={PG} name="main" />);
      await user.click(
        screen.getByRole("button", { name: "Override service log stream" }),
      );
      await user.click(screen.getByRole("menuitem", { name: "Override" }));
      return {
        user,
        endpoint: screen.getByLabelText("Log Endpoint"),
        token: screen.getByLabelText("Token (Optional)"),
      };
    }

    it("a blank token keeps it while the endpoint is the same", async () => {
      const { user, endpoint, token } = await openEdit(true);
      expect(screen.getByText(KEEP)).toBeVisible();
      expect(token).toHaveAttribute("placeholder", "•••••• (stored)");
      // Space around the endpoint is trimmed before it is sent.
      await user.type(endpoint, " ");
      expect(screen.getByText(KEEP)).toBeVisible();
      expect(screen.queryByText(DROP)).toBeNull();
    });

    it("a blank token loses it once the endpoint differs", async () => {
      const { user, endpoint, token } = await openEdit(true);
      await user.type(endpoint, "5");
      expect(screen.getByText(DROP)).toBeVisible();
      expect(screen.queryByText(KEEP)).toBeNull();
      expect(token).toHaveAttribute("placeholder", "e.g., tok_123");
    });

    it("a new token for a new endpoint replaces it, with nothing to warn of", async () => {
      const { user, endpoint, token } = await openEdit(true);
      await user.type(endpoint, "5");
      await user.type(token, "tok_2");
      expect(screen.queryByText(KEEP)).toBeNull();
      expect(screen.queryByText(DROP)).toBeNull();
      expect(token).toHaveAttribute("placeholder", "e.g., tok_123");
    });

    it("names no stored token for an override set without one", async () => {
      const { user, endpoint, token } = await openEdit(false);
      expect(screen.queryByText(KEEP)).toBeNull();
      expect(token).toHaveAttribute("placeholder", "e.g., tok_123");
      await user.type(endpoint, "5");
      expect(screen.queryByText(DROP)).toBeNull();
    });
  });

  it("disables the menu for a non-Admin, with Render's reason", async () => {
    canManage = false;
    const user = userEvent.setup();
    render(<DatastoreLogStreamSections id={KV} name="cache" />);
    const menu = screen.getByRole("button", {
      name: "Override service log stream",
    });
    expect(menu).toBeDisabled();

    await user.hover(menu.parentElement!);
    expect(
      (await screen.findAllByText("This requires admin permissions")).length,
    ).toBeGreaterThan(0);
  });
});
