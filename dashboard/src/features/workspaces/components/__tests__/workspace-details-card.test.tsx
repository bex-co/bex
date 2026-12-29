import type { ReactElement, ReactNode } from "react";
import { beforeEach, describe, it, expect, vi } from "vitest";
import { render as renderRaw, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterContextProvider,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { shape } from "@/test/card-shape";
import { WorkspaceDetailsCard } from "@/features/workspaces/components/workspace-details-card";
import { WorkspaceDetailsCardSkeleton } from "@/features/workspaces/components/workspace-details-card-skeleton";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import {
  organizationPlanOwner,
  type WorkspaceView,
} from "@/features/workspaces/types";

const rename = vi.fn();
vi.mock("@/features/workspaces/hooks/use-rename-workspace", () => ({
  useRenameWorkspace: () => ({ rename, busy: false, error: null }),
}));

// The Email row has tests of its own (workspace-email-field.test.tsx); here
// only whether the card lets it edit, and the reason it gives it.
vi.mock("@/features/workspaces/components/workspace-email-field", () => ({
  WorkspaceEmailField: ({
    canEdit,
    noPermissionReason,
  }: {
    canEdit: boolean;
    noPermissionReason?: string;
  }) => (
    <div data-testid="workspace-email-field" data-can-edit={String(canEdit)}>
      {noPermissionReason}
    </div>
  ),
}));

// The caller's workspaces: a secondary links to its primary only when the
// caller is in it.
const workspaceList = vi.hoisted(() => ({ value: [] as { id: string }[] }));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ refetch: vi.fn(), workspaces: workspaceList.value }),
}));

// The Avatar row (w1/m648): its upload and reset are the editor's own tests;
// here only who may use them. Admin unless a test says otherwise.
const avatarActions = vi.hoisted(() => ({ upload: vi.fn(), reset: vi.fn() }));
vi.mock("@/features/avatars/hooks/use-avatar-actions", async (original) => ({
  ...(await original<
    typeof import("@/features/avatars/hooks/use-avatar-actions")
  >()),
  useAvatarActions: () => avatarActions,
}));
// An Admin's capabilities unless a test says otherwise (test/setup.ts resets
// the mock after each test).
const capabilitiesAre = (overrides: Parameters<typeof mockCapabilities>[0]) =>
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities(overrides));
/** A member whose role the check has refused. */
const MEMBER = { role: "DEVELOPER", canManage: false };

const workspace: WorkspaceView = {
  id: "tea-1",
  name: "acme",
  slug: "acme",
  plan: "hobby",
  role: "admin",
  createdAt: null,
  requireTwoFactor: false,
  requireGoogleLogin: false,
  organization: null,
  primary: false,
  privacy: null,
};

/**
 * The card's links resolve through the router: a real one, with the card
 * rendered straight into its context so `rerender` re-renders the card.
 */
async function routedWrapper() {
  const rootRoute = createRootRoute();
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      createRoute({ getParentRoute: () => rootRoute, path: "/" }),
    ]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  await router.load();
  const wrapper = ({ children }: { children: ReactNode }) => (
    <RouterContextProvider router={router}>{children}</RouterContextProvider>
  );
  return { router, wrapper };
}

let wrapper: Awaited<ReturnType<typeof routedWrapper>>["wrapper"];
let router: Awaited<ReturnType<typeof routedWrapper>>["router"];
beforeEach(async () => {
  ({ router, wrapper } = await routedWrapper());
});

/** Renders under the router (testing-library keeps the wrapper on rerender). */
function render(ui: ReactElement) {
  return renderRaw(ui, { wrapper });
}

describe("WorkspaceDetailsCard", () => {
  // Render's order (w39/m6): Name, Email, Avatar, ready and pending alike.
  it("puts the Email row between the name and the avatar", () => {
    const { container } = render(
      <>
        <WorkspaceDetailsCard workspace={workspace} />
        <WorkspaceDetailsCardSkeleton />
      </>,
    );
    const order = [
      ...container.querySelectorAll(
        "input[aria-label=Name], [data-testid=workspace-email-field], [data-skeleton-region=workspace-email] input, p",
      ),
    ].map(
      (el) =>
        el.getAttribute("aria-label") ??
        el.getAttribute("data-testid") ??
        el.textContent,
    );
    expect(order).toEqual([
      "Name",
      "workspace-email-field",
      "Avatar",
      "Name",
      "Email",
      "Avatar",
    ]);
  });

  // w22/162: the name row's shape while the page loads is the ready row's.
  it("previews the name row as the ready row draws it", () => {
    const { container: ready } = render(
      <WorkspaceDetailsCard workspace={workspace} />,
    );
    const { container: pending } = render(<WorkspaceDetailsCardSkeleton />);
    const row = (root: HTMLElement) =>
      root.querySelector("input[aria-label=Name]")!.closest(".space-y-2")!;
    expect(shape(row(pending))).toBe(shape(row(ready)));
  });

  // Render's Settings links its Plan row to the plan page, which returns to
  // Billing (w3/m708); the dialog this card opened is gone.
  it("links Change plan to Render's plan page, returning to Billing", async () => {
    const user = userEvent.setup();
    render(<WorkspaceDetailsCard workspace={workspace} />);

    const link = screen.getByRole("link", { name: "Change plan" });
    expect(link).toHaveAttribute("href", "/billing/update-plan");
    await user.click(link);
    expect(router.state.location.pathname).toBe("/billing/update-plan");
    expect(router.state.location.state.afterPlanUpdate).toBe("/billing");
  });

  it("renders the created date long-form, or an em dash when unknown", () => {
    // Zone-less input parses as local time, so this holds in any runner TZ.
    const { rerender } = render(
      <WorkspaceDetailsCard
        workspace={{ ...workspace, createdAt: "2026-07-16T00:57:00" }}
      />,
    );
    expect(screen.getByText("July 16, 2026")).toBeInTheDocument();

    rerender(<WorkspaceDetailsCard workspace={workspace} />);
    expect(screen.getByText("—")).toBeInTheDocument();
  });
});

// w5/059: the switcher swaps this card's workspace prop without remounting it,
// so a draft seeded once at mount kept the PREVIOUS workspace's name in the
// input while Plan/ID/Created updated around it. Save sits beside that input,
// so pressing it would have renamed the newly selected workspace to the old
// one's name.
describe("WorkspaceDetailsCard — switching workspaces (w5/059)", () => {
  const other: WorkspaceView = {
    id: "tea-2",
    name: "beta",
    slug: "beta",
    plan: "pro",
    role: "admin",
    createdAt: null,
    requireTwoFactor: false,
    requireGoogleLogin: false,
    organization: null,
    primary: false,
    privacy: null,
  };
  const name = () => screen.getByRole("textbox", { name: "Name" });
  const edit = () =>
    userEvent.click(
      screen.getByRole("button", { name: "Edit workspace name" }),
    );

  it("shows the new workspace's name when pointed at a different workspace", () => {
    const { rerender } = render(<WorkspaceDetailsCard workspace={workspace} />);
    expect(name()).toHaveValue("acme");

    rerender(<WorkspaceDetailsCard workspace={other} />);
    expect(name()).toHaveValue("beta");
  });

  it("closes an edit left open on the previous workspace", async () => {
    const { rerender } = render(<WorkspaceDetailsCard workspace={workspace} />);
    await edit();
    await userEvent.type(name(), "-renamed");

    rerender(<WorkspaceDetailsCard workspace={other} />);
    expect(name()).toHaveValue("beta");
    expect(name()).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save changes" })).toBeNull();
  });

  it("does not clobber an in-progress edit of the same workspace", async () => {
    // The rename flow refetches on success, which re-renders this card with the
    // same workspace — a name-keyed reset would wipe whatever is being typed.
    const { rerender } = render(<WorkspaceDetailsCard workspace={workspace} />);
    await edit();
    await userEvent.clear(name());
    await userEvent.type(name(), "acme-renamed");

    rerender(<WorkspaceDetailsCard workspace={workspace} />);
    expect(name()).toHaveValue("acme-renamed");
  });

  // w22/162: a page left open follows a rename made elsewhere, and nothing
  // on it offers to write the old name back.
  it("shows a name saved elsewhere and offers nothing to save", () => {
    const { rerender } = render(<WorkspaceDetailsCard workspace={workspace} />);
    rerender(
      <WorkspaceDetailsCard workspace={{ ...workspace, name: "globex" }} />,
    );
    expect(name()).toHaveValue("globex");
    expect(name()).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save changes" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });

  // w3/m246: the name is Render's freeform display name; the slug is shown
  // read-only next to the id.
  it("renames to a freeform name and shows the slug", async () => {
    rename.mockReset();
    rename.mockResolvedValue(true);
    render(
      <WorkspaceDetailsCard workspace={{ ...workspace, slug: "acme-key" }} />,
    );
    expect(screen.getByText("acme-key")).toBeInTheDocument();
    await edit();
    await userEvent.clear(name());
    await userEvent.type(name(), "  Tian Pan's Workspace ");
    expect(name()).toHaveValue("  Tian Pan's Workspace ");
    await userEvent.click(screen.getByRole("button", { name: "Save changes" }));
    expect(rename).toHaveBeenCalledWith("tea-1", "Tian Pan's Workspace");
    // Saved, the row closes on the stored name.
    expect(
      screen.getByRole("button", { name: "Edit workspace name" }),
    ).toBeInTheDocument();
  });

  it("refuses a blank name", async () => {
    render(<WorkspaceDetailsCard workspace={workspace} />);
    await edit();
    await userEvent.clear(name());
    await userEvent.type(name(), "   ");
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Enter a name of 1–100 characters without line breaks.",
    );
  });

  it("shows every other member the name read-only with the reason", () => {
    capabilitiesAre(MEMBER);
    render(<WorkspaceDetailsCard workspace={workspace} />);
    expect(name()).toHaveValue("acme");
    expect(name()).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Edit workspace name" }),
    ).toBeNull();
    expect(
      screen.getByText("Only workspace admins can rename the workspace."),
    ).toBeInTheDocument();
    expect(name()).toHaveAccessibleDescription(
      "Only workspace admins can rename the workspace.",
    );
  });
});

// w22/170: Name, Email and Avatar are held until the check allows them, and
// say "Only workspace admins…" only once it has refused the role. An Admin
// read that sentence on a hard reload, while the authz service was down, and
// for a moment after the tab sat in the background.
describe("WorkspaceDetailsCard — before the role is known (w22/170)", () => {
  const name = () => screen.getByRole("textbox", { name: "Name" });
  const email = () => screen.getByTestId("workspace-email-field");
  const ROLE_SENTENCES = [
    "Only workspace admins can rename the workspace.",
    "Only workspace admins can change the workspace email.",
    "Only workspace admins can set the workspace image.",
  ];
  const UNAVAILABLE =
    "Permissions could not be refreshed. Try again — this is not a role change.";

  /** Hovers the Avatar's Edit, where its reason shows as a tooltip. */
  async function hoverAvatarEdit() {
    const edit = screen.getByRole("button", { name: "Edit" });
    expect(edit).toBeDisabled();
    await userEvent.hover(edit.parentElement!);
  }

  it("holds every row and names no role while capabilities are checking", async () => {
    capabilitiesAre({ canManage: false, loading: true, loaded: false });
    render(<WorkspaceDetailsCard workspace={workspace} />);
    expect(name()).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Edit workspace name" }),
    ).toBeNull();
    expect(name()).not.toHaveAccessibleDescription();
    expect(email()).toHaveAttribute("data-can-edit", "false");
    expect(email()).toBeEmptyDOMElement();
    await hoverAvatarEdit();
    for (const sentence of ROLE_SENTENCES) {
      expect(screen.queryAllByText(sentence)).toHaveLength(0);
    }
  });

  it("says the check failed, not the role, while capabilities are unavailable", async () => {
    capabilitiesAre({ canManage: false, loaded: false, unavailable: true });
    render(<WorkspaceDetailsCard workspace={workspace} />);
    expect(name()).toBeDisabled();
    expect(name()).toHaveAccessibleDescription(UNAVAILABLE);
    expect(email()).toHaveAttribute("data-can-edit", "false");
    expect(email()).toHaveTextContent(UNAVAILABLE);
    await hoverAvatarEdit();
    expect(await screen.findAllByText(UNAVAILABLE)).not.toHaveLength(0);
    for (const sentence of ROLE_SENTENCES) {
      expect(screen.queryAllByText(sentence)).toHaveLength(0);
    }
  });

  it("names the role on each row once the check has refused it", async () => {
    capabilitiesAre(MEMBER);
    render(<WorkspaceDetailsCard workspace={workspace} />);
    expect(name()).toHaveAccessibleDescription(ROLE_SENTENCES[0]);
    expect(email()).toHaveAttribute("data-can-edit", "false");
    expect(email()).toHaveTextContent(ROLE_SENTENCES[1]);
    await hoverAvatarEdit();
    expect(await screen.findAllByText(ROLE_SENTENCES[2])).not.toHaveLength(0);
  });

  it("lets an Admin edit every row, with no reason", () => {
    render(<WorkspaceDetailsCard workspace={workspace} />);
    expect(
      screen.getByRole("button", { name: "Edit workspace name" }),
    ).toBeEnabled();
    expect(email()).toHaveAttribute("data-can-edit", "true");
    expect(email()).toBeEmptyDOMElement();
    expect(screen.getByRole("button", { name: "Edit" })).toBeEnabled();
  });
});

// w7/m464 (ADR115 D2): a secondary workspace's plan is its organization's,
// managed on the primary, as on Render: no change control here, and a link to
// the primary's settings.
describe("WorkspaceDetailsCard — an organization's secondary (w7/m464)", () => {
  const secondary: WorkspaceView = {
    ...workspace,
    id: "tea-secondary",
    plan: "scale",
    organization: {
      id: "org-1",
      name: "Acme",
      primaryWorkspaceId: "tea-primary",
      requireTwoFactor: false,
      requireGoogleLogin: false,
    },
    primary: false,
    privacy: "public",
  };

  /** The note links through the router, so it renders under a real one. */
  async function renderUnderRouter(ui: ReactElement) {
    const rootRoute = createRootRoute();
    const route = createRoute({
      getParentRoute: () => rootRoute,
      path: "/",
      component: () => ui,
    });
    const router = createRouter({
      routeTree: rootRoute.addChildren([route]),
      history: createMemoryHistory({ initialEntries: ["/"] }),
      context: { client: {} as never, session: null },
    });
    await router.load();
    return renderRaw(<RouterProvider router={router} />);
  }

  it("shows the plan read-only, with a link to the primary's settings", async () => {
    workspaceList.value = [{ id: "tea-primary" }, { id: "tea-secondary" }];
    await renderUnderRouter(<WorkspaceDetailsCard workspace={secondary} />);

    expect(screen.getByText("Scale")).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Change plan" }),
    ).not.toBeInTheDocument();
    expect(screen.getByTestId("organization-plan-note")).toHaveTextContent(
      "Included in your organization's plan. The organization's primary workspace manages its plan and billing.",
    );
    expect(
      screen.getByRole("link", { name: "Go to the primary workspace" }),
    ).toHaveAttribute("href", "/w/tea-primary/settings");
  });

  it("names the primary without a link when the caller is not in it", async () => {
    workspaceList.value = [{ id: "tea-secondary" }];
    await renderUnderRouter(<WorkspaceDetailsCard workspace={secondary} />);

    expect(screen.getByTestId("organization-plan-note")).toBeInTheDocument();
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Change plan" }),
    ).not.toBeInTheDocument();
  });

  it("keeps the change-plan control on the organization's primary", () => {
    workspaceList.value = [{ id: "tea-primary" }];
    render(
      <WorkspaceDetailsCard
        workspace={{ ...secondary, id: "tea-primary", primary: true }}
      />,
    );

    expect(screen.getByRole("link", { name: "Change plan" })).toHaveAttribute(
      "href",
      "/billing/update-plan",
    );
    expect(
      screen.queryByTestId("organization-plan-note"),
    ).not.toBeInTheDocument();
  });

  // Shape parity: the pending card reserves the
  // note's own paragraph, with the same copy, so the swap shifts nothing.
  it.each([
    ["in the primary", ["tea-primary", "tea-secondary"]],
    ["not in the primary", ["tea-secondary"]],
  ])("previews the note's paragraph for a caller %s", async (_, ids) => {
    workspaceList.value = ids.map((id) => ({ id }));
    const { container: pending } = render(
      <WorkspaceDetailsCardSkeleton
        planOwner={organizationPlanOwner(secondary, workspaceList.value)}
      />,
    );
    const { container: ready } = await renderUnderRouter(
      <WorkspaceDetailsCard workspace={secondary} />,
    );
    const pendingNote = pending.querySelector<HTMLElement>(
      '[data-skeleton-region="organization-plan-note"]',
    )!;
    const readyNote = ready.querySelector<HTMLElement>(
      '[data-testid="organization-plan-note"]',
    )!;
    expect(pendingNote.className).toBe(readyNote.className);
    // The same words, reserved invisibly: the bar wraps as the copy does.
    expect(pendingNote.textContent).toBe(readyNote.textContent);
    expect(pendingNote.querySelector("a")).toBeNull();
    // The note is the content's last child in both, after the same grid.
    const pendingContent = pendingNote.parentElement!;
    const readyContent = readyNote.parentElement!;
    expect(pendingContent.lastElementChild).toBe(pendingNote);
    expect(readyContent.lastElementChild).toBe(readyNote);
    expect(shape(pendingContent.querySelector("dl")!).split("[")[0]).toBe(
      shape(readyContent.querySelector("dl")!).split("[")[0],
    );
  });

  it("draws no note for a standalone workspace's pending card", () => {
    const { container } = render(
      <WorkspaceDetailsCardSkeleton
        planOwner={organizationPlanOwner(workspace, [])}
      />,
    );
    expect(
      container.querySelector(
        '[data-skeleton-region="organization-plan-note"]',
      ),
    ).toBeNull();
  });

  // Render's Avatar row, after the name (w1/m648): "Only workspace admins
  // can set the workspace image."
  describe("Avatar", () => {
    const card = (view: WorkspaceView = workspace) =>
      render(<WorkspaceDetailsCard workspace={view} />);

    it("shows an Admin the monogram of the name with Render's Edit menu", async () => {
      const user = userEvent.setup();
      const { container } = card();
      expect(screen.getByText("Avatar")).toBeVisible();
      expect(
        container.querySelector('[data-slot="monogram"]'),
      ).toHaveTextContent("A");
      await user.click(screen.getByRole("button", { name: "Edit" }));
      expect(
        screen.getByRole("menuitem", { name: "Upload image" }),
      ).toBeVisible();
      expect(
        screen.queryByRole("menuitem", { name: "Reset to default" }),
      ).toBeNull();
    });

    it("shows the upload, which an Admin can reset", async () => {
      const user = userEvent.setup();
      card({ ...workspace, avatarURL: "https://api.bex.test/v1/avatars/k" });
      expect(
        screen.getByRole("img", { name: "User-uploaded Avatar" }),
      ).toHaveAttribute("src", "https://api.bex.test/v1/avatars/k");
      await user.click(screen.getByRole("button", { name: "Edit" }));
      await user.click(
        screen.getByRole("menuitem", { name: "Reset to default" }),
      );
      expect(avatarActions.reset).toHaveBeenCalled();
    });

    it("shows every other member the avatar with Edit disabled and the reason", async () => {
      capabilitiesAre(MEMBER);
      const user = userEvent.setup();
      card({ ...workspace, avatarURL: "https://api.bex.test/v1/avatars/k" });
      expect(
        screen.getByRole("img", { name: "User-uploaded Avatar" }),
      ).toBeVisible();
      const edit = screen.getByRole("button", { name: "Edit" });
      expect(edit).toBeDisabled();
      await user.hover(edit.parentElement!);
      expect(
        await screen.findAllByText(
          "Only workspace admins can set the workspace image.",
        ),
      ).not.toHaveLength(0);
    });

    it("reserves the row in the pending card: the 64 px circle over the Edit button", () => {
      const { container } = render(<WorkspaceDetailsCardSkeleton />);
      expect(screen.getByText("Avatar")).toBeInTheDocument();
      expect(container.querySelector(".size-16.rounded-full")).not.toBeNull();
    });
  });
});
