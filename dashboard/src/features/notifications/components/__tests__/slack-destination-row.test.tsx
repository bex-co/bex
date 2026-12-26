import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { SlackDestinationRow } from "@/features/notifications/components/slack-destination-row";
import type { OwnerNotificationSettingsView } from "@/features/notifications/hooks/use-owner-notification-settings";
import { codedGraphQLError } from "@/test/mocks/apollo";

const hook = vi.hoisted(() => ({
  connect: vi.fn(async () => {}),
  disconnect: vi.fn(async () => {}),
  busy: false,
}));

vi.mock("@/features/notifications/hooks/use-slack-destination", () => ({
  useSlackDestination: () => hook,
}));

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const BASE: OwnerNotificationSettingsView = {
  __typename: "OwnerNotificationSettings",
  ownerId: "tea-1",
  emailEnabled: true,
  notificationsToSend: "failure",
  slackEnabled: false,
  previewNotificationsEnabled: false,
  slackAvailable: true,
  slackConnected: false,
  slackBroken: false,
  slackTeamName: null,
  slackChannelName: null,
};

const CONNECTED: OwnerNotificationSettingsView = {
  ...BASE,
  slackEnabled: true,
  slackConnected: true,
  slackTeamName: "Acme",
  slackChannelName: "deploys",
};

function setup(
  settings: OwnerNotificationSettingsView,
  { readOnly = false, result = null as string | null } = {},
) {
  const onResultSeen = vi.fn();
  render(
    <SlackDestinationRow
      ownerId="tea-1"
      settings={settings}
      readOnly={readOnly}
      result={result}
      onResultSeen={onResultSeen}
    />,
  );
  return { onResultSeen, user: userEvent.setup() };
}

describe("SlackDestinationRow", () => {
  beforeEach(() => {
    hook.connect.mockClear();
    hook.disconnect.mockClear();
    hook.busy = false;
  });

  it("starts Connect Slack from a workspace with no connection", async () => {
    const { user } = setup(BASE);
    await user.click(screen.getByRole("button", { name: "Connect Slack" }));
    expect(hook.connect).toHaveBeenCalledTimes(1);
    expect(
      screen.queryByRole("button", { name: "Disconnect" }),
    ).not.toBeInTheDocument();
  });

  it("shows the connected Slack workspace and channel, never a URL", () => {
    setup(CONNECTED);
    expect(screen.getByText("Posting to #deploys in Acme.")).toBeVisible();
    expect(
      screen.queryByRole("button", { name: "Connect Slack" }),
    ).not.toBeInTheDocument();
    expect(document.body.textContent).not.toContain("hooks.slack.com");
  });

  it("offers Reconnect, and still Disconnect, when Slack refused a post", async () => {
    const { user } = setup({
      ...CONNECTED,
      slackEnabled: false,
      slackBroken: true,
    });
    expect(screen.getByText(/Slack refused the last message/)).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Reconnect" }));
    expect(hook.connect).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("button", { name: "Disconnect" })).toBeVisible();
  });

  it("disconnects only after the confirm", async () => {
    const { user } = setup(CONNECTED);
    await user.click(screen.getByRole("button", { name: "Disconnect" }));
    expect(hook.disconnect).not.toHaveBeenCalled();
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent("#deploys");
    await user.click(
      screen.getAllByRole("button", { name: "Disconnect" }).at(-1)!,
    );
    await waitFor(() => expect(hook.disconnect).toHaveBeenCalledTimes(1));
  });

  it("cancelling the confirm keeps the connection", async () => {
    const { user } = setup(CONNECTED);
    await user.click(screen.getByRole("button", { name: "Disconnect" }));
    await user.click(await screen.findByRole("button", { name: "Cancel" }));
    expect(hook.disconnect).not.toHaveBeenCalled();
  });

  it("is read-only for a member who cannot manage the workspace", () => {
    setup(CONNECTED, { readOnly: true });
    expect(screen.getByText("Posting to #deploys in Acme.")).toBeVisible();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("is hidden when the platform has no Slack app and nothing is connected", () => {
    setup({ ...BASE, slackAvailable: false });
    expect(screen.queryByTestId("slack-destination")).not.toBeInTheDocument();
  });

  it.each([
    [new Error("503"), /Could not start the Slack connection/],
    [
      codedGraphQLError("WRITE_OUTCOME_UNKNOWN"),
      /^No answer came back in time\./,
    ],
  ])(
    "says a failed connect start did not leave the page: %s",
    async (error, message) => {
      hook.connect.mockRejectedValueOnce(error);
      const { user } = setup(BASE);
      await user.click(screen.getByRole("button", { name: "Connect Slack" }));
      expect(await screen.findByText(message)).toBeVisible();
    },
  );

  it("reads the callback's result and lets it be dismissed", async () => {
    const connected = setup(BASE, { result: "connected" });
    expect(screen.getByText("Slack is connected.")).toBeVisible();
    await connected.user.click(screen.getByRole("button", { name: "Dismiss" }));
    expect(connected.onResultSeen).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["expired_state", /expired, was already used/],
    ["not_admin", /Only workspace admins/],
    ["login_required", /sign-in method this workspace allows/],
    ["slack_error", /did not complete the authorization/],
    ["bad_webhook", /could not be connected/],
  ])("explains the callback refusal %s", (code, message) => {
    setup(BASE, { result: code });
    expect(screen.getByText(message)).toBeVisible();
  });
});
