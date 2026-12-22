import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ServiceNotificationsRow } from "../service-notifications-row";

const setNotificationsToSend = vi.fn(async () => true);
vi.mock("@/features/services/hooks/use-service-notifications", () => ({
  useServiceNotifications: () => ({ setNotificationsToSend, busy: false }),
}));

beforeEach(() => {
  setNotificationsToSend.mockClear();
});

const trigger = () =>
  screen.getByRole("combobox", { name: "Service Notifications" });

describe("ServiceNotificationsRow", () => {
  it("renders the current policy in a disabled select with a pencil", () => {
    render(
      <ServiceNotificationsRow
        serviceId="srv-1"
        workspaceLevel="failure"
        notificationsToSend={null}
      />,
    );
    expect(trigger()).toBeDisabled();
    expect(trigger()).toHaveTextContent(
      "Use workspace default (Only failure notifications)",
    );
    expect(
      screen.queryByRole("button", { name: "Save changes" }),
    ).not.toBeInTheDocument();
  });

  it("names the workspace's saved level, not a hard-coded one (w3/m271)", () => {
    const { rerender } = render(
      <ServiceNotificationsRow
        serviceId="srv-1"
        workspaceLevel="all"
        notificationsToSend="default"
      />,
    );
    expect(trigger()).toHaveTextContent(
      "Use workspace default (All notifications)",
    );

    rerender(
      <ServiceNotificationsRow
        serviceId="srv-1"
        workspaceLevel="none"
        notificationsToSend="default"
      />,
    );
    expect(trigger()).toHaveTextContent("Use workspace default (None)");
  });

  it("claims no level while the workspace policy is unknown", () => {
    render(
      <ServiceNotificationsRow
        serviceId="srv-1"
        workspaceLevel={null}
        notificationsToSend={null}
      />,
    );
    expect(trigger()).toHaveTextContent(/^Use workspace default$/);
  });

  it("edits and persists an explicit override via the select variant", async () => {
    const user = userEvent.setup();
    render(
      <ServiceNotificationsRow
        serviceId="srv-1"
        workspaceLevel="failure"
        notificationsToSend="default"
      />,
    );

    await user.click(
      screen.getByRole("button", { name: "Edit service notifications" }),
    );
    await user.click(trigger());
    await user.click(
      screen.getByRole("option", { name: "Only failure notifications" }),
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(setNotificationsToSend).toHaveBeenCalledWith("srv-1", "failure");
  });

  // Render's row: "Cron Job Notifications" on a cron job, "Service
  // Notifications" on every other type, each with Render's help (w1/m1125).
  it.each([
    [
      "a service",
      false,
      "Service Notifications",
      "Set notifications to receive for your service. This setting will override your workspace's default settings.",
      "Edit service notifications",
    ],
    [
      "a cron job",
      true,
      "Cron Job Notifications",
      "Set notifications to receive for your cron job. This setting will override your workspace's default settings.",
      "Edit cron job notifications",
    ],
  ])("labels %s's row as Render does", (_, cron, label, help, edit) => {
    render(
      <ServiceNotificationsRow
        serviceId="srv-1"
        workspaceLevel="failure"
        notificationsToSend={null}
        cron={cron}
      />,
    );
    expect(screen.getByRole("combobox", { name: label })).toBeInTheDocument();
    expect(screen.getByText(help)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: edit })).toBeInTheDocument();
  });
});
