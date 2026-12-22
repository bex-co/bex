import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, it, vi } from "vitest";
import { INVITE_TOKEN_STORAGE_KEY } from "@/common/lib/invite-token";
import { memoryStorage } from "@/test/mocks/storage";
import { dismissInvite } from "../invite-dismissal";

const mocks = vi.hoisted(() => ({
  loading: false,
  workspaceInvites: [] as { id: string; workspaceName: string }[],
  organizationInvites: [] as { id: string; organizationName: string }[],
}));
vi.mock("@apollo/client/react", () => ({
  useQuery: (_doc: unknown, options: { skip?: boolean }) => ({
    loading: !options.skip && mocks.loading,
    data:
      options.skip || mocks.loading
        ? undefined
        : {
            viewerWorkspaceInvites: mocks.workspaceInvites.map((i) => ({
              ...i,
              workspaceId: `tea-${i.id}`,
            })),
            viewerOrganizationInvites: mocks.organizationInvites.map((i) => ({
              ...i,
              organizationId: `org-${i.id}`,
            })),
          },
  }),
}));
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
  PendingInviteDialog: ({
    invite,
    onDone,
  }: {
    invite: { kind: string; name: string };
    onDone: () => void;
  }) => (
    <div>
      <p>
        pending dialog: {invite.kind} {invite.name}
      </p>
      <button onClick={onDone}>close</button>
    </div>
  ),
}));
import { InviteDialogs } from "../invite-dialogs";

// A well-formed capability built by expression, so no literal looks like a key.
const TOKEN = "ab".repeat(16);

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  window.sessionStorage.clear();
  window.history.replaceState(null, "", "/");
  mocks.loading = false;
  mocks.workspaceInvites = [
    { id: "ws-1", workspaceName: "Acme" },
    { id: "ws-2", workspaceName: "Beta" },
  ];
  mocks.organizationInvites = [
    { id: "org-1", organizationName: "Acme Org" },
    { id: "org-2", organizationName: "Beta Org" },
  ];
});

async function close() {
  await userEvent.click(screen.getByRole("button", { name: "close" }));
}

// w10/078: Render runs its organization and team invite machines side by
// side and shows the organization's dialog first, so one page load offers at
// most one invite of each kind, the organization's first. Mounted in the
// dashboard chrome and on the payment wall alike.
it("offers the first organization invite, then the first workspace invite once it closes, and nothing more", async () => {
  const { container } = render(<InviteDialogs />);
  expect(
    await screen.findByText("pending dialog: organization Acme Org"),
  ).toBeVisible();
  expect(screen.queryByText(/pending dialog: workspace/)).toBeNull();

  await close();
  expect(screen.getByText("pending dialog: workspace Acme")).toBeVisible();

  await close();
  expect(container).toBeEmptyDOMElement();
});

it("skips invites this browser dismissed", async () => {
  dismissInvite("organization", "org-1");
  dismissInvite("workspace", "ws-1");
  render(<InviteDialogs />);
  expect(
    await screen.findByText("pending dialog: organization Beta Org"),
  ).toBeVisible();
  await close();
  expect(screen.getByText("pending dialog: workspace Beta")).toBeVisible();
});

it("offers the workspace invite at once when no organization invite is pending", async () => {
  mocks.organizationInvites = [];
  render(<InviteDialogs />);
  expect(
    await screen.findByText("pending dialog: workspace Acme"),
  ).toBeVisible();
});

it("opens an organization invite pending for the person before a workspace link's dialog", async () => {
  window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, TOKEN);
  const { container } = render(<InviteDialogs />);
  expect(
    await screen.findByText("pending dialog: organization Acme Org"),
  ).toBeVisible();
  expect(screen.queryByText(/link dialog/)).toBeNull();

  await close();
  expect(screen.getByText(`link dialog: workspace ${TOKEN}`)).toBeVisible();

  // The link was the workspace's turn: no pending workspace invite follows.
  await userEvent.click(screen.getByRole("button", { name: "answered" }));
  expect(container).toBeEmptyDOMElement();
});

it("an organization link takes the organization's turn, and the first workspace invite follows", async () => {
  window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, `org:${TOKEN}`);
  render(<InviteDialogs />);
  expect(
    await screen.findByText(`link dialog: organization ${TOKEN}`),
  ).toBeVisible();
  expect(screen.queryByText(/pending dialog/)).toBeNull();

  await userEvent.click(screen.getByRole("button", { name: "answered" }));
  expect(screen.getByText("pending dialog: workspace Acme")).toBeVisible();
  expect(screen.queryByText(/pending dialog: organization/)).toBeNull();
});

it("a link that opened nothing leaves its kind's turn to that kind's first pending invite", async () => {
  window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, `org:${TOKEN}`);
  render(<InviteDialogs />);
  await userEvent.click(
    await screen.findByRole("button", { name: "opened nothing" }),
  );
  expect(
    screen.getByText("pending dialog: organization Acme Org"),
  ).toBeVisible();
  await close();
  expect(screen.getByText("pending dialog: workspace Acme")).toBeVisible();
});

it("holds a workspace link's dialog until the pending invites have loaded", async () => {
  mocks.loading = true;
  mocks.organizationInvites = [];
  window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, TOKEN);
  const { container, rerender } = render(<InviteDialogs />);
  await Promise.resolve();
  expect(container).toBeEmptyDOMElement();

  mocks.loading = false;
  rerender(<InviteDialogs />);
  expect(
    await screen.findByText(`link dialog: workspace ${TOKEN}`),
  ).toBeVisible();
});

it("opens nothing when no invite is pending and there is no link", async () => {
  mocks.workspaceInvites = [];
  mocks.organizationInvites = [];
  const { container } = render(<InviteDialogs />);
  await Promise.resolve();
  expect(container).toBeEmptyDOMElement();
});
