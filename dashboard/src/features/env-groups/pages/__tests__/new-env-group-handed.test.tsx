import { useLayoutEffect } from "react";
import { describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { mockWorkspaceContext } from "@/test/mocks/workspace";
import {
  forgetHandedEnvGroupContents,
  newEnvGroupWith,
} from "@/features/env-groups/hooks/use-handed-env-group-contents";
import { NewEnvGroupPage } from "@/features/env-groups/pages/new-env-group-page";

// New Environment Group filled by the navigation that opened it (w4/m739,
// w6/211), under a real router: what it holds while the person leaves it and
// comes back.

vi.mock("@/features/workspaces/context/hooks", () =>
  mockWorkspaceContext("tea-1"),
);
vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useApolloClient: () => ({ query: async () => ({ data: {} }) }),
}));
vi.mock("@/features/env-groups/hooks/use-env-group-mutations", () => ({
  useEnvGroupMutations: () => ({ createGroup: vi.fn(), busy: false }),
}));

const scope = { projectId: "prj-1", environmentId: "evm-staging" };

const keys = () =>
  screen
    .getAllByRole("textbox", { name: /^Variable \d+ key$/ })
    .map((key) => (key as HTMLInputElement).value);

/** The page at `/new/env-group` and, inside an environment, at `/scoped`,
 *  with `/other`, which finishes loading when `otherLoad` does. */
function pageRouter(
  initialEntry: string,
  {
    otherLoad,
    onScopedMount,
  }: { otherLoad?: Promise<void>; onScopedMount?: () => void } = {},
) {
  const root = createRootRoute();
  const home = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => <p>home</p>,
  });
  const page = createRoute({
    getParentRoute: () => root,
    path: "/new/env-group",
    component: () => <NewEnvGroupPage />,
  });
  const scoped = createRoute({
    getParentRoute: () => root,
    path: "/scoped",
    component: function ScopedPage() {
      useLayoutEffect(() => {
        onScopedMount?.();
      }, []);
      return <NewEnvGroupPage scope={scope} />;
    },
  });
  const other = createRoute({
    getParentRoute: () => root,
    path: "/other",
    loader: () => otherLoad,
    component: () => <p>other</p>,
  });
  const router = createRouter({
    routeTree: root.addChildren([home, page, scoped, other]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return router;
}

/** The page, opened from `/` with two variables and a secret file. */
async function openHanded(options?: Parameters<typeof pageRouter>[1]) {
  const router = pageRouter("/", options);
  await screen.findByText("home");
  await act(() =>
    router.navigate(
      newEnvGroupWith({
        envVars: [
          { key: "DATABASE_URL", value: "postgres://db" },
          { key: "API_KEY", value: "k1" },
        ],
        secretFiles: [{ name: "cert.pem", content: "pem" }],
      }) as never,
    ),
  );
  expect(keys()).toEqual(["DATABASE_URL", "API_KEY"]);
  return router;
}

describe("New Environment Group opened with contents", () => {
  it("keeps them, and what was typed, while the page a link asked for loads, then gives way to it", async () => {
    let loaded = () => {};
    const router = await openHanded({
      otherLoad: new Promise((resolve) => (loaded = resolve)),
    });
    const user = userEvent.setup();
    await user.type(screen.getByLabelText("Group name"), "shared");

    let left: Promise<void> | undefined;
    await act(async () => {
      left = router.navigate({ to: "/other" } as never);
    });
    expect(router.state.location.pathname).toBe("/other");
    expect(screen.getByLabelText("Group name")).toHaveValue("shared");
    expect(keys()).toEqual(["DATABASE_URL", "API_KEY"]);
    expect(
      screen.getByRole("textbox", { name: "Secret file 1 contents" }),
    ).toHaveValue("pem");

    await act(async () => {
      loaded();
      await left;
    });
    expect(await screen.findByText("other")).toBeVisible();
    expect(screen.queryByLabelText("Group name")).toBeNull();
  });

  it("shows them again on Back, until they are forgotten", async () => {
    const router = await openHanded();
    const leaveAndComeBack = async () => {
      await act(() => router.navigate({ to: "/other" } as never));
      await screen.findByText("other");
      act(() => router.history.back());
      await screen.findByLabelText("Group name");
    };

    await leaveAndComeBack();
    expect(keys()).toEqual(["DATABASE_URL", "API_KEY"]);

    forgetHandedEnvGroupContents();
    await leaveAndComeBack();
    expect(keys()).toEqual([""]);
  });

  it("hands none of them to an environment's page opened from it", async () => {
    let first: string[] | undefined;
    const router = await openHanded({ onScopedMount: () => (first = keys()) });
    await act(() => router.navigate({ to: "/scoped" } as never));

    expect(first).toEqual([""]);
    expect(keys()).toEqual([""]);
  });

  it("is blank from a pasted link", async () => {
    pageRouter("/new/env-group");
    await screen.findByLabelText("Group name");
    expect(keys()).toEqual([""]);
  });
});
