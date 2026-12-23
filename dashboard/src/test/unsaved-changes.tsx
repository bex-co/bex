import { useEffect, useState, type ReactNode } from "react";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { MockedProvider } from "@apollo/client/testing/react";
import { expect } from "vitest";
import { UnsavedChangesProvider } from "@/common/providers/unsaved-changes-provider";

/** Stands in for the server and the cache behind the mocked save hooks. */
export const server = {
  /** A save answers once this settles. */
  answer: Promise.resolve(),
  /** Puts a saved value into the row under test, as the cache would. */
  store: (_value: unknown): void => {},
};

/** The busy flag and save of a mocked mutation hook. */
export function useFakeSave() {
  const [busy, setBusy] = useState(false);
  async function save<T>(value: T): Promise<T> {
    setBusy(true);
    await server.answer;
    server.store(value);
    setBusy(false);
    return value;
  }
  return { busy, save };
}

/** A row's saved value, which `server.store` replaces. */
export function useStored<T>(initial: T): T {
  const [value, setValue] = useState(initial);
  useEffect(() => {
    server.store = (next) => setValue(next as T);
  }, []);
  return value;
}

/** Renders a settings row under the root's unsaved-changes provider. */
export async function renderGuarded(ui: ReactNode) {
  const root = createRootRoute({
    component: () => (
      <UnsavedChangesProvider>
        <Outlet />
      </UnsavedChangesProvider>
    ),
  });
  const page = (path: string, component: () => ReactNode) =>
    createRoute({ getParentRoute: () => root, path, component });
  const router = createRouter({
    routeTree: root.addChildren([
      page("/", () => ui),
      page("/elsewhere", () => <h1>Elsewhere</h1>),
      page("/$", () => <h1>Elsewhere</h1>),
    ]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
  await act(async () => {
    render(
      <MockedProvider>
        <RouterProvider router={router} />
      </MockedProvider>,
    );
  });
  const leave = () =>
    act(async () => {
      router.history.push("/elsewhere");
    });
  return {
    router,
    user: userEvent.setup(),
    leave,
    /** Leaving asks, naming `fields`; the page and its edit are then kept. */
    async expectHeld(fields: string) {
      await leave();
      const dialog = await screen.findByRole("alertdialog");
      expect(
        within(dialog).getByRole("heading", {
          name: "Discard unsaved changes?",
        }),
      ).toBeInTheDocument();
      expect(dialog.querySelector("strong")).toHaveTextContent(
        new RegExp(`^${fields}$`),
      );
      await userEvent.click(
        within(dialog).getByRole("button", { name: "Keep editing" }),
      );
      await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
      expect(router.state.location.pathname).toBe("/");
    },
    async expectNotHeld() {
      await leave();
      expect(
        await screen.findByRole("heading", { name: "Elsewhere" }),
      ).toBeInTheDocument();
      expect(screen.queryByRole("alertdialog")).toBeNull();
    },
  };
}
