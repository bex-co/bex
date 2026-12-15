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

const replicas = [{ id: REPLICA, name: "reports" }];

describe("DatastoreLogStreamSections", () => {
  it("shows one section for a Postgres and one for each read replica, on Pro and Scale only", () => {
    const { container, rerender } = render(
      <DatastoreLogStreamSections id={PG} name="main" replicas={replicas} />,
    );
    expect(screen.getAllByText("Log Stream")).toHaveLength(2);
    expect(container.querySelector("#service-log-stream")).not.toBeNull();
    expect(
      container.querySelector(`#service-log-stream-${REPLICA}`),
    ).not.toBeNull();

    state.eligibility = { canDrop: false, canRedirect: false };
    rerender(
      <DatastoreLogStreamSections id={PG} name="main" replicas={replicas} />,
    );
    expect(screen.queryByText("Log Stream")).toBeNull();

    state.eligibility = { canDrop: true, canRedirect: true };
    state.loading = true;
    rerender(
      <DatastoreLogStreamSections id={PG} name="main" replicas={replicas} />,
    );
    expect(screen.queryByText("Log Stream")).toBeNull();
  });

  it("sets a Key Value's redirect under its own id", async () => {
    const user = userEvent.setup();
    render(<DatastoreLogStreamSections id={KV} name="cache" />);
    await user.click(
      screen.getByRole("button", { name: "Override service log stream" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Override" }));
    await user.type(
      screen.getByLabelText("Log Endpoint"),
      "logs.papertrailapp.com:54321",
    );
    await user.click(screen.getByRole("button", { name: "Save override" }));
    expect(saveOverride).toHaveBeenCalledWith(KV, {
      setting: "send",
      endpoint: "logs.papertrailapp.com:54321",
      token: "",
    });
  });

  it("keys a replica's override by the replica's id, not its Postgres's", async () => {
    const user = userEvent.setup();
    render(
      <DatastoreLogStreamSections id={PG} name="main" replicas={replicas} />,
    );
    const section = document.getElementById(
      `service-log-stream-${REPLICA}`,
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
      <DatastoreLogStreamSections id={PG} name="main" replicas={replicas} />,
    );
    const section = document.getElementById(
      `service-log-stream-${REPLICA}`,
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
