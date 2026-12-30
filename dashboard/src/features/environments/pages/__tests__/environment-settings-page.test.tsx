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

const staging = {
  __typename: "Environment",
  id: "evm-1",
  projectId: "prj-1",
  name: "staging",
  ownerId: "tea-1",
  protectedStatus: "unprotected",
  networkIsolationEnabled: false,
};

// The answer writes the new value into the list the page reads, and the card
// it was saved from stays on the page.
it.each([
  ["Permissions", { protectedStatus: "protected" }, /Protected/, null],
  [
    "Cross-Environment Connections",
    { networkIsolationEnabled: true },
    /Blocked/,
    "Restrict connections",
  ],
])(
  "%s: a finished save puts the keyboard back on Edit (w3-routine/327)",
  async (section, saved, option, confirm) => {
    const after = { ...staging, ...saved };
    const answers = {
      Environments: { environments: [staging] },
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
    await user.click(radio);
    answers.Environments = { environments: [after] };
    await press(user, card.getByRole("button", { name: "Save" }));
    if (confirm) {
      const dialog = await screen.findByRole("alertdialog");
      await press(user, within(dialog).getByRole("button", { name: confirm }));
    }

    await waitFor(() =>
      expect(card.getByRole("button", { name: "Edit" })).toHaveFocus(),
    );
    expect(card.getByRole("radio", { name: option })).toBeChecked();
  },
);
