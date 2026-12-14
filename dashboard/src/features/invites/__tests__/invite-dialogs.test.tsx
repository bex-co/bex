import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, it, vi } from "vitest";
import { INVITE_TOKEN_STORAGE_KEY } from "@/common/lib/invite-token";

vi.mock("../link-invite-dialog", () => ({
  LinkInviteDialog: ({
    invite,
    onDone,
  }: {
    invite: { kind: string; token: string };
    onDone: (opened: boolean) => void;
  }) => (
    <div>
      <p>
        link dialog: {invite.kind} {invite.token}
      </p>
      <button onClick={() => onDone(false)}>opened nothing</button>
      <button onClick={() => onDone(true)}>answered</button>
    </div>
  ),
}));
vi.mock("../pending-invite-dialog", () => ({
  PendingInviteDialog: () => <p>pending invites dialog</p>,
}));
import { InviteDialogs } from "../invite-dialogs";

// A well-formed capability built by expression, so no literal looks like a key.
const TOKEN = "ab".repeat(16);

beforeEach(() => {
  window.sessionStorage.clear();
  window.history.replaceState(null, "", "/");
});

// w10/m1115: one invite per page load, the emailed link's first. Mounted in
// the dashboard chrome and on the payment wall alike.
it("opens the link's dialog first, and the pending invites wait", async () => {
  window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, `org:${TOKEN}`);
  render(<InviteDialogs />);
  expect(
    await screen.findByText(`link dialog: organization ${TOKEN}`),
  ).toBeVisible();
  expect(screen.queryByText("pending invites dialog")).not.toBeInTheDocument();
});

it("offers the first pending invite when the link opened nothing", async () => {
  window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, TOKEN);
  render(<InviteDialogs />);
  await userEvent.click(
    await screen.findByRole("button", { name: "opened nothing" }),
  );
  expect(screen.getByText("pending invites dialog")).toBeVisible();
});

it("offers nothing more once the link's dialog was answered", async () => {
  window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, TOKEN);
  const { container } = render(<InviteDialogs />);
  await userEvent.click(
    await screen.findByRole("button", { name: "answered" }),
  );
  expect(container).toBeEmptyDOMElement();
});

it("opens the pending invites dialog when there is no link", async () => {
  render(<InviteDialogs />);
  expect(await screen.findByText("pending invites dialog")).toBeVisible();
});
