import { expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type RouteComponent,
} from "@tanstack/react-router";
import { EnvironmentSettingsPage } from "@/features/environments/pages/environment-settings-page";
import { fakeBexApi } from "@/test/fake-bex-api";
import { press } from "@/test/press";

vi.mock(
  "@/features/environments/components/environment-env-groups-card",
  () => ({ EnvironmentEnvGroupsCard: () => null }),
);
vi.mock(
  "@/features/environments/components/environment-networking-card",
  () => ({ EnvironmentNetworkingCard: () => null }),
);

const workspace = vi.hoisted(() => ({ id: "tea-1", plan: "pro" }));
vi.mock("@/features/workspaces/context", () => ({
  useWorkspace: () => ({ currentWorkspace: workspace }),
}));

const staging = {
  __typename: "Environment",
  id: "evm-1",
  projectId: "prj-1",
  name: "staging",
  ownerId: "tea-1",
  protectedStatus: "unprotected",
  networkIsolationEnabled: false,
};

const PROTECTED = { protectedStatus: "protected" };
const ISOLATED = { networkIsolationEnabled: true };
const CONNECTIONS = "Cross-Environment Connections";
const REMOVE = "Yes, remove restrictions";

// The answer writes the new value into the list the page reads, and the card
// it was saved from stays on the page. Below Pro a card with its restriction
// off has Upgrade in place of Edit (w3-routine/369).
it.each([
  ["Permissions", "pro", {}, PROTECTED, /Protected/, null, "Edit"],
  [CONNECTIONS, "pro", {}, ISOLATED, /Blocked/, "Restrict connections", "Edit"],
  ["Permissions", "pro", PROTECTED, {}, /^Default/, REMOVE, "Edit"],
  [CONNECTIONS, "pro", ISOLATED, {}, /Allowed/, REMOVE, "Edit"],
  ["Permissions", "hobby", PROTECTED, {}, /^Default/, REMOVE, "Upgrade"],
  [CONNECTIONS, "hobby", ISOLATED, {}, /Allowed/, REMOVE, "Upgrade"],
])(
  "%s on %s, %o to %o: a finished save puts the keyboard on the card's own button (w3-routine/327)",
  async (section, plan, before, saved, option, confirm, next) => {
    workspace.plan = plan;
    const after = { ...staging, ...saved };
    const answers = {
      Environments: { environments: [{ ...staging, ...before }] },
      UpdateEnvironment: { updateEnvironment: after },
    };
    const { client } = fakeBexApi(answers);
    const root = createRootRoute();
    const router = createRouter({
      routeTree: root.addChildren([
        createRoute({
          getParentRoute: () => root,
          path: "/project/$projectId/environment/$environmentId/settings",
          loader: () => ({
            projectName: "shop",
            environment: { state: "error" as const },
          }),
          component: EnvironmentSettingsPage as RouteComponent,
        }),
      ]),
      history: createMemoryHistory({
        initialEntries: ["/project/prj-1/environment/evm-1/settings"],
      }),
    });
    const user = userEvent.setup();
    render(
      <ApolloProvider client={client}>
        <RouterProvider router={router} />
      </ApolloProvider>,
    );

    const radio = await screen.findByRole("radio", { name: option });
    const card = within(radio.closest("section")!);
    expect(card.getByText(section)).toBeInTheDocument();
    await press(user, card.getByRole("button", { name: "Edit" }));
    await user.keyboard("{ArrowDown}");
    expect(radio).toBeChecked();
    answers.Environments = { environments: [after] };
    await press(user, card.getByRole("button", { name: "Save" }));
    if (confirm) {
      const dialog = await screen.findByRole("alertdialog");
      await press(user, within(dialog).getByRole("button", { name: confirm }));
    }

    await waitFor(() => expect(card.getByText(next)).toHaveFocus());
    expect(radio).toBeChecked();
  },
);
