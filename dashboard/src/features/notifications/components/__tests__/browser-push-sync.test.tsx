import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { AppToaster } from "@/common/providers/app-toaster";
import { useSignIn } from "@/common/hooks/use-account-id";
import i18n from "@/i18n/init";
import { BrowserPushSync } from "@/features/notifications/components/browser-push-sync";

const push = vi.hoisted(() => ({
  syncBrowserPush: vi.fn(),
  resumeBrowserPush: vi.fn(),
}));
vi.mock("@/features/notifications/lib/browser-push", () => push);
const client = vi.hoisted(() => ({}));
vi.mock("@apollo/client/react", () => ({ useApolloClient: () => client }));

const first = { account: "usr-a", session: "sess-1" };
const next = { account: "usr-a", session: "sess-2" };

beforeEach(() => {
  push.syncBrowserPush.mockReset().mockResolvedValue(null);
  push.resumeBrowserPush.mockReset().mockResolvedValue(undefined);
  vi.mocked(useSignIn).mockReset().mockReturnValue(first);
  vi.stubGlobal("Notification", {
    requestPermission: vi.fn().mockResolvedValue("granted"),
  });
});

afterEach(async () => {
  await act(() => i18n.changeLanguage("en"));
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

  vi.mocked(useSignIn).mockReturnValue(null);
  rerender(<>{page}</>);
  await waitFor(() => expect(button()).toBeNull());

  vi.mocked(useSignIn).mockReturnValue(first);
  rerender(page);
  await waitFor(() => expect(button()).toBeInTheDocument());
  await userEvent.click(button()!);
  await waitFor(() =>
    expect(push.resumeBrowserPush).toHaveBeenCalledWith(client, refused, {
      account: "usr-a",
      session: "sess-1",
    }),
  );
});

it("keeps the offer through the account's next session", async () => {
  push.syncBrowserPush
    .mockResolvedValueOnce({ vapidPublicKey: "key", workspaces: ["tea-a"] })
    .mockResolvedValue(null);
  const tree = () => (
    <>
      <AppToaster />
      <BrowserPushSync />
    </>
  );
  const { rerender } = render(tree());
  const name = { name: "Enable in this browser" };
  await screen.findByRole("button", name);
  vi.mocked(useSignIn).mockReturnValue(next);
  rerender(tree());
  await waitFor(() => expect(push.syncBrowserPush).toHaveBeenCalledTimes(2));
  // Longer than a dismissed toast takes to leave.
  await new Promise((resolve) => setTimeout(resolve, 400));
  expect(screen.getByRole("button", name)).toBeInTheDocument();
});

it("syncs once per session of the account", () => {
  const { rerender } = render(<BrowserPushSync />);
  rerender(<BrowserPushSync />);
  vi.mocked(useSignIn).mockReturnValue(next);
  rerender(<BrowserPushSync />);
  expect(push.syncBrowserPush.mock.calls.map(([, signIn]) => signIn)).toEqual([
    first,
    next,
  ]);
});

it("syncs again when the dashboard's language changes", async () => {
  render(<BrowserPushSync />);
  expect(push.syncBrowserPush).toHaveBeenCalledTimes(1);
  await act(() => i18n.changeLanguage("zh"));
  expect(push.syncBrowserPush).toHaveBeenCalledTimes(2);
});

it("makes an offer the language changed under, and none to the next account", async () => {
  const answers: ((refused: unknown) => void)[] = [];
  push.syncBrowserPush.mockImplementation(
    () => new Promise((resolve) => answers.push(resolve)),
  );
  const refused = { vapidPublicKey: "key", workspaces: ["tea-a"] };
  const tree = () => (
    <>
      <AppToaster />
      <BrowserPushSync />
    </>
  );
  const { rerender } = render(tree());
  await act(() => i18n.changeLanguage("zh"));
  expect(answers).toHaveLength(2);
  await act(async () => answers[0](refused));
  // The second one finds the choice forgotten.
  await act(async () => answers[1](null));
  const offer = () =>
    screen.queryByRole("button", { name: "在此浏览器启用" });
  await waitFor(() => expect(offer()).toBeInTheDocument());

  vi.mocked(useSignIn).mockReturnValue(next);
  rerender(tree());
  vi.mocked(useSignIn).mockReturnValue({ account: "usr-b", session: "sess-b" });
  rerender(tree());
  await waitFor(() => expect(offer()).toBeNull());
  await act(async () => answers[2](refused));
  await new Promise((resolve) => setTimeout(resolve, 50));
  expect(offer()).toBeNull();
});

it("does nothing while no account is signed in", () => {
  vi.mocked(useSignIn).mockReturnValue(null);
  render(page);
  expect(push.syncBrowserPush).not.toHaveBeenCalled();
});
