import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { WebPushSettingsPanel } from "@/features/notifications/components/web-push-settings-panel";
import type { WebPushAction } from "@/features/notifications/hooks/use-web-push-subscription";

const queryState = {
  webPushAvailable: true,
  vapidPublicKey: "BKAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
  loading: false,
  error: undefined as Error | undefined,
};

vi.mock(
  "@/features/notifications/hooks/use-push-notification-settings",
  () => ({
    usePushNotificationSettings: () => queryState,
  }),
);

const webPush = {
  status: "prompt" as
    | "unsupported"
    | "unconfigured"
    | "denied"
    | "prompt"
    | "subscribed"
    | "busy"
    | "error",
  errorKey: "notifications.webPushError" as
    "notifications.webPushError" | "common.outcomeUnknown",
  failedAction: null as WebPushAction | null,
  subscribe: vi.fn(),
  unsubscribe: vi.fn(),
};

vi.mock("@/features/notifications/hooks/use-web-push-subscription", () => ({
  useWebPushSubscription: (workspace: string | null) => {
    asked(workspace);
    return webPush;
  },
}));

const asked = vi.fn();
const selected = vi.hoisted(() => ({ currentWorkspaceId: "tea-a" }));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => selected,
}));

beforeEach(() => {
  queryState.webPushAvailable = true;
  queryState.vapidPublicKey = "BKAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA";
  queryState.loading = false;
  queryState.error = undefined;
  webPush.status = "prompt";
  webPush.errorKey = "notifications.webPushError";
  webPush.failedAction = null;
  webPush.subscribe.mockReset();
  webPush.unsubscribe.mockReset();
  webPush.subscribe.mockResolvedValue(true);
  webPush.unsubscribe.mockResolvedValue(true);
});

describe("WebPushSettingsPanel", () => {
  it("is about the selected workspace, and follows a switch", () => {
    const { rerender } = render(<WebPushSettingsPanel />);
    expect(asked).toHaveBeenLastCalledWith("tea-a");
    selected.currentWorkspaceId = "tea-b";
    rerender(<WebPushSettingsPanel />);
    expect(asked).toHaveBeenLastCalledWith("tea-b");
  });

  it("shows unsupported copy", () => {
    webPush.status = "unsupported";
    render(<WebPushSettingsPanel />);
    expect(
      screen.getByText("This browser does not support web push."),
    ).toBeInTheDocument();
  });

  it("shows unconfigured copy when the server has no VAPID transport", () => {
    webPush.status = "unconfigured";
    render(<WebPushSettingsPanel />);
    expect(
      screen.getByText("This bex server has not enabled browser push."),
    ).toBeInTheDocument();
  });

  it("says a failed settings read failed, not that the server has no browser push", () => {
    queryState.error = new Error("boom");
    queryState.webPushAvailable = false;
    webPush.status = "unconfigured";
    render(<WebPushSettingsPanel />);
    expect(screen.getByText("Couldn't load push settings")).toBeInTheDocument();
    expect(
      screen.queryByText("This bex server has not enabled browser push."),
    ).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows denied copy with a recovery hint", () => {
    webPush.status = "denied";
    render(<WebPushSettingsPanel />);
    expect(screen.getByText(/Notifications are blocked/)).toBeInTheDocument();
  });

  it("subscribes from the enable button", async () => {
    const user = userEvent.setup();
    render(<WebPushSettingsPanel />);
    await user.click(
      screen.getByRole("button", { name: /Enable in this browser/ }),
    );
    expect(webPush.subscribe).toHaveBeenCalledTimes(1);
  });

  it("unsubscribes from the disable button", async () => {
    webPush.status = "subscribed";
    const user = userEvent.setup();
    render(<WebPushSettingsPanel />);
    await user.click(
      screen.getByRole("button", { name: /Disable in this browser/ }),
    );
    expect(webPush.unsubscribe).toHaveBeenCalledTimes(1);
  });

  it("offers the failed disable again instead of a dead end", async () => {
    webPush.status = "error";
    webPush.failedAction = "unsubscribe";
    render(<WebPushSettingsPanel />);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Couldn't update browser notifications. Try again.",
    );
    await userEvent.click(screen.getByRole("button", { name: /disable/i }));
    expect(webPush.unsubscribe).toHaveBeenCalledTimes(1);
  });

  it("offers an enable that may have gone through again, without calling it a failure", async () => {
    webPush.status = "error";
    webPush.errorKey = "common.outcomeUnknown";
    webPush.failedAction = "subscribe";
    render(<WebPushSettingsPanel />);
    expect(screen.getByRole("alert")).toHaveTextContent(
      /^No answer came back in time\./,
    );
    await userEvent.click(screen.getByRole("button", { name: /enable/i }));
    expect(webPush.subscribe).toHaveBeenCalledTimes(1);
  });
});
