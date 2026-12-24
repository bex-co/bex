import { beforeEach, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { AppToaster } from "@/common/providers/app-toaster";
import { useAccountId } from "@/common/hooks/use-account-id";
import { BrowserPushSync } from "@/features/notifications/components/browser-push-sync";

const push = vi.hoisted(() => ({
  syncBrowserPush: vi.fn(),
  resumeBrowserPush: vi.fn(),
}));
vi.mock("@/features/notifications/lib/browser-push", () => push);
const client = vi.hoisted(() => ({}));
vi.mock("@apollo/client/react", () => ({ useApolloClient: () => client }));

beforeEach(() => {
  push.syncBrowserPush.mockReset().mockResolvedValue(null);
  push.resumeBrowserPush.mockReset().mockResolvedValue(undefined);
  vi.mocked(useAccountId).mockReset().mockReturnValue("usr-a");
  vi.stubGlobal("Notification", {
    requestPermission: vi.fn().mockResolvedValue("granted"),
  });
});

const page = (
  <>
    <AppToaster />
    <BrowserPushSync />
  </>
);

it("turns alerts back on from the toast's click, and withdraws the offer at sign-out", async () => {
  const refused = { vapidPublicKey: "key", workspaces: ["tea-a", "tea-b"] };
  push.syncBrowserPush.mockResolvedValue(refused);
  const { rerender } = render(page);
  const button = () =>
    screen.queryByRole("button", { name: "Enable in this browser" });
  await waitFor(() => expect(button()).toBeInTheDocument());

  vi.mocked(useAccountId).mockReturnValue(null);
  rerender(<>{page}</>);
  await waitFor(() => expect(button()).toBeNull());

  vi.mocked(useAccountId).mockReturnValue("usr-a");
  rerender(page);
  await waitFor(() => expect(button()).toBeInTheDocument());
  await userEvent.click(button()!);
  await waitFor(() =>
    expect(push.resumeBrowserPush).toHaveBeenCalledWith(
      client,
      refused,
      "usr-a",
    ),
  );
});

it("does nothing while no account is signed in", () => {
  vi.mocked(useAccountId).mockReturnValue(null);
  render(page);
  expect(push.syncBrowserPush).not.toHaveBeenCalled();
});
