import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import { FocusKeeper } from "@/common/components/focus-keeper";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { GettingStartedCard } from "../getting-started-card";
import { memoryStorage } from "@/test/mocks/storage";

const state = vi.hoisted(() => ({
  workspaceId: "tea-a" as string | null,
  gitConnected: false,
  members: 1,
  invites: 0,
  seats: null as { used: number; limit: number } | null,
}));

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: state.workspaceId }),
}));
vi.mock("@/features/git/hooks/use-git-connection", () => ({
  useGitConnections: () => ({ connected: state.gitConnected }),
}));
vi.mock("@/features/team/hooks/use-team", () => ({
  useTeam: () => ({
    members: Array.from({ length: state.members }, (_, i) => ({ id: `m${i}` })),
    invites: Array.from({ length: state.invites }, (_, i) => ({ id: `i${i}` })),
    seats: state.seats,
  }),
}));

function renderCard() {
  const rootRoute = createRootRoute();
  const home = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => (
      <>
        <FocusKeeper />
        <GettingStartedCard />
        <a href="/web/new">Create a service</a>
      </>
    ),
  });
  const routes = [
    "/web/new",
    "/settings",
    "/workspace/settings",
    "/billing/update-plan",
  ].map((path) =>
    createRoute({
      getParentRoute: () => rootRoute,
      path,
      component: () => <p>landed on {path}</p>,
    }),
  );
  const router = createRouter({
    routeTree: rootRoute.addChildren([home, ...routes]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return { ...render(<RouterProvider router={router} />), router };
}

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  state.workspaceId = "tea-a";
  state.gitConnected = false;
  state.members = 1;
  state.invites = 0;
  state.seats = null;
});

describe("GettingStartedCard (ADR075 D2)", () => {
  it("links every pending step to the flow that completes it", async () => {
    const { router } = renderCard();
    const card = await screen.findByTestId("getting-started-card");
    expect(within(card).getAllByLabelText("Not done yet")).toHaveLength(3);

    await userEvent.click(
      within(card).getByRole("link", {
        name: "Connect GitHub to deploy from a repository",
      }),
    );
    expect(router.state.location.pathname).toBe("/settings");
    expect(router.state.location.hash).toBe("integrations");
  });

  it("hands the keyboard on once dismissed (w3-routine/343)", async () => {
    renderCard();
    const card = await screen.findByTestId("getting-started-card");
    await press(
      userEvent.setup(),
      within(card).getByRole("button", { name: /Dismiss/ }),
    );
    expect(card).not.toBeInTheDocument();
    await waitFor(() =>
      expect(
        screen.getByRole("link", { name: "Create a service" }),
      ).toHaveFocus(),
    );
  });

  it("marks GitHub and teammate steps done from the workspace's real state", async () => {
    state.gitConnected = true;
    state.invites = 1; // a pending invite counts: the step is "invite", not "accepted"
    renderCard();
    const card = await screen.findByTestId("getting-started-card");
    expect(within(card).getAllByLabelText("Done")).toHaveLength(2);
    expect(
      within(card).queryByRole("link", { name: "Invite a teammate" }),
    ).not.toBeInTheDocument();
    expect(
      within(card).getByRole("link", { name: "Create your first service" }),
    ).toHaveAttribute("href", "/web/new");
  });

  // A Hobby workspace has one seat: inviting would dead-end in the seat wall.
  it("offers the plan change instead of an invite while every seat is used", async () => {
    state.seats = { used: 1, limit: 1 };
    const { router } = renderCard();
    const card = await screen.findByTestId("getting-started-card");
    expect(
      within(card).queryByRole("link", { name: "Invite a teammate" }),
    ).not.toBeInTheDocument();
    await userEvent.click(
      within(card).getByRole("link", {
        name: "Upgrade your plan to invite teammates",
      }),
    );
    // Render's plan page on Pro, the plan with more seats, back home after
    // (w3/m708).
    expect(router.state.location.pathname).toBe("/billing/update-plan");
    expect(router.state.location.search).toEqual({
      plan: "professional",
      next: "/",
    });
  });

  it("keeps the invite step while a seat is free", async () => {
    state.seats = { used: 1, limit: 10 };
    renderCard();
    const card = await screen.findByTestId("getting-started-card");
    expect(
      within(card).getByRole("link", { name: "Invite a teammate" }),
    ).toHaveAttribute("href", "/workspace/settings");
  });

  it("stays dismissed across a reload, per workspace", async () => {
    const first = renderCard();
    await userEvent.click(
      await screen.findByRole("button", { name: "Dismiss getting started" }),
    );
    expect(
      screen.queryByTestId("getting-started-card"),
    ).not.toBeInTheDocument();
    first.unmount();

    renderCard(); // reload: same workspace stays dismissed
    await act(async () => {});
    expect(
      screen.queryByTestId("getting-started-card"),
    ).not.toBeInTheDocument();
  });

  it("shows another workspace's card even after one was dismissed", async () => {
    window.localStorage.setItem("bex.gettingStarted.dismissed.tea-a", "1");
    state.workspaceId = "tea-b";
    renderCard();
    expect(
      await screen.findByTestId("getting-started-card"),
    ).toBeInTheDocument();
  });

  it("renders nothing before a workspace is known", async () => {
    state.workspaceId = null;
    renderCard();
    await act(async () => {});
    expect(
      screen.queryByTestId("getting-started-card"),
    ).not.toBeInTheDocument();
  });
});
