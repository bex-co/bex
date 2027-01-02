import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { toast } from "sonner";
import i18n, { switchLanguage } from "@/i18n/init";
import { EnvGroupActions } from "@/features/env-groups/components/env-group-actions";
import { useEnvGroupMutations } from "@/features/env-groups/hooks/use-env-group-mutations";
import { NewEnvGroupPage } from "@/features/env-groups/pages/new-env-group-page";
import { NewEnvironmentDialog } from "@/features/environments/components/new-environment-dialog";
import { EditViewDialog } from "@/features/logs/components/edit-view-dialog";
import { NewProjectDialog } from "@/features/projects/components/new-project-dialog";
import { ProjectSettingsPage } from "@/features/projects/pages/project-settings-page";
import { DisplayNameRow } from "@/features/services/components/display-name-row";
import { SavedSearchType } from "@/graphql/definitions";
import { fakeBexApi } from "@/test/fake-bex-api";
import { loadLanguagesBeforeAll } from "@/test/languages";
import { codedGraphQLError } from "@/test/mocks/apollo";

/**
 * A name that another one has, given in each form that sends one
 * (w3-routine/402). The forms and their hooks are real, over a fake bex-api.
 */

vi.mock("sonner", () => ({ toast: { error: vi.fn(), success: vi.fn() } }));
vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => children,
}));
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  const context = mockWorkspaceContext("tea-1").useWorkspace();
  const other = { ...context.currentWorkspace, id: "tea-2", name: "Other" };
  return {
    useWorkspace: () => ({
      ...context,
      workspaces: [...context.workspaces, other],
    }),
  };
});

const PROJECT = {
  id: "prj-1",
  name: "shop",
  ownerId: "tea-1",
  serviceIds: [],
  databaseIds: [],
  keyValueIds: [],
};

function GroupActions() {
  const mutations = useEnvGroupMutations();
  return (
    <EnvGroupActions
      {...mutations}
      group={{
        id: "evg-1",
        name: "shared",
        ownerId: "tea-1",
        environmentId: null,
        createdAt: null,
        updatedAt: null,
        revision: null,
        availability: null,
        serviceLinks: [],
        envVarKeys: [],
        secretFileNames: [],
      }}
      environments={[]}
      projects={[PROJECT]}
      onDeleted={vi.fn()}
      onCloned={vi.fn()}
    />
  );
}

type User = ReturnType<typeof userEvent.setup>;
const t = (key: string) => i18n.t(key);
const click = async (user: User, role: string, key: string) =>
  user.click(await screen.findByRole(role, { name: t(key) }));
const openMenuItem = (key: string) => async (user: User) => {
  await click(user, "button", "envGroups.manageButton");
  await click(user, "menuitem", key);
};

interface Form {
  page: ReactNode;
  /** Takes the customer to the form. */
  open?: (user: User) => Promise<void>;
  field: string;
  /** Its button; none is Enter in the field. */
  press?: string;
  /** The mutation it sends, the variable that holds the name, and the code of
   *  the refusal. */
  sends: [operation: string, variable: string, code: string];
  en: string;
  de: string;
}

const PROJECT_WORDS = {
  en: "Name is already used by another project",
  de: "Der Name wird bereits von einem anderen Projekt verwendet",
};
const GROUP_WORDS = {
  en: "Environment group name already exists.",
  de: "Eine Umgebungsgruppe mit diesem Namen existiert bereits.",
};
const VIEW_WORDS = {
  en: "Another view in this project already has this name.",
  de: "Eine andere Ansicht in diesem Projekt hat bereits diesen Namen.",
};
const FORMS: Record<string, Form> = {
  "New Project": {
    page: <NewProjectDialog />,
    open: (user) => click(user, "button", "projects.newProjectButton"),
    field: "projects.fieldName",
    press: "projects.createSubmit",
    sends: ["CreateProject", "name", "CONFLICT"],
    ...PROJECT_WORDS,
  },
  "a project's Settings": {
    page: <ProjectSettingsPage />,
    open: (user) => click(user, "button", "projects.editNameButton"),
    field: "projects.nameCardTitle",
    press: "projects.renameSubmit",
    sends: ["RenameProject", "name", "CONFLICT"],
    ...PROJECT_WORDS,
  },
  "New Environment": {
    page: <NewEnvironmentDialog projectId="prj-1" />,
    open: (user) => click(user, "button", "environments.newButton"),
    field: "environments.fieldName",
    press: "environments.createSubmit",
    sends: ["CreateEnvironment", "name", "CONFLICT"],
    en: "Name is already used by another environment in this project",
    de: "Der Name wird bereits von einer anderen Umgebung in diesem Projekt verwendet",
  },
  "New Environment Group": {
    page: <NewEnvGroupPage />,
    field: "envGroups.nameLabel",
    press: "envGroups.createSubmit",
    sends: ["CreateEnvGroup", "name", "ENV_GROUP_NAME_EXISTS"],
    ...GROUP_WORDS,
  },
  "a group's Rename": {
    page: <GroupActions />,
    open: openMenuItem("envGroups.renameButton"),
    field: "envGroups.nameLabel",
    press: "envGroups.renameSubmit",
    sends: ["RenameEnvGroup", "name", "ENV_GROUP_NAME_EXISTS"],
    ...GROUP_WORDS,
  },
  "a group's Clone": {
    page: <GroupActions />,
    open: openMenuItem("envGroups.cloneButton"),
    field: "envGroups.nameLabel",
    press: "envGroups.cloneSubmit",
    sends: ["CloneEnvGroup", "name", "ENV_GROUP_NAME_EXISTS"],
    ...GROUP_WORDS,
  },
  "a service's Settings": {
    page: <DisplayNameRow serviceId="srv-1" name="api" />,
    open: (user) => click(user, "button", "services.displayNameEdit"),
    field: "services.displayNameLabel",
    // The row takes back a focus that its button lost by turning off, which
    // jsdom leaves there (`leaveDisabled`).
    sends: ["SetDisplayName", "displayName", "CONFLICT"],
    en: "Name is already in use",
    de: "Name wird bereits verwendet",
  },
  "New view": {
    page: (
      <EditViewDialog
        projectId="prj-1"
        target={{
          kind: "create",
          type: SavedSearchType.RequestLogs,
          name: "Request Logs",
        }}
        onOpenChange={vi.fn()}
      />
    ),
    field: "logs.viewNameLabel",
    press: "logs.viewDone",
    sends: ["CreateSavedSearch", "name", "duplicate_saved_search_name"],
    ...VIEW_WORDS,
  },
  "Edit view": {
    page: (
      <EditViewDialog
        projectId="prj-1"
        target={{
          kind: "edit",
          view: {
            __typename: "SavedSearch",
            id: "svs-1",
            name: "Errors",
            type: SavedSearchType.RequestLogs,
            filters: { filters: [], version: 1 },
          },
        }}
        onOpenChange={vi.fn()}
      />
    ),
    field: "logs.viewNameLabel",
    press: "logs.viewDone",
    sends: ["UpdateSavedSearch", "name", "duplicate_saved_search_name"],
    ...VIEW_WORDS,
  },
};

async function open(form: Form, user: User, code = form.sends[2]) {
  const [operation, variable] = form.sends;
  const { client, asked } = fakeBexApi({
    [operation]: codedGraphQLError(code),
    EnvGroups: { envGroups: [] },
    Environments: { environments: [] },
    Projects: { projects: [] },
  });
  const rootRoute = createRootRoute();
  const projectRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/project/$projectId",
    loader: () => ({ state: "ready", resource: PROJECT }) as const,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      projectRoute.addChildren([
        createRoute({
          getParentRoute: () => projectRoute,
          path: "settings",
          component: () => form.page,
        }),
      ]),
    ]),
    history: createMemoryHistory({
      initialEntries: ["/project/prj-1/settings"],
    }),
    context: { client: {} as never, session: null },
  });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  await form.open?.(user);
  const name = await screen.findByLabelText(t(form.field));
  const give = async (text: string) => {
    await user.clear(name);
    await user.type(name, text);
  };
  return {
    name,
    give,
    press: () =>
      form.press
        ? user.click(screen.getByRole("button", { name: t(form.press) }))
        : user.type(name, "{Enter}"),
    /** The names sent so far. */
    sent: () =>
      asked
        .filter((read) => read.name === operation)
        .map((read) => read.variables[variable]),
  };
}

beforeEach(async () => {
  vi.clearAllMocks();
  await act(() => switchLanguage("en"));
});

describe("a name that another one has", () => {
  loadLanguagesBeforeAll(["de"]);

  describe.each(Object.keys(FORMS))("in %s", (key) => {
    const form = FORMS[key];

    it.each(["en", "de"] as const)(
      "marks its field with the reason in the reader's language until it changes (%s)",
      async (language) => {
        await act(() => switchLanguage(language));
        const words = form[language];
        const user = userEvent.setup();
        const { name, give, press, sent } = await open(form, user);

        await give("taken");
        expect(name).toBeValid();
        await press();

        // Once on the page, and at the field.
        expect(await screen.findByText(words)).toHaveRole("alert");
        expect(name).toBeInvalid();
        expect(name).toHaveAccessibleDescription(
          expect.stringContaining(words),
        );
        await waitFor(() => expect(name).toHaveFocus());
        expect(sent()).toEqual(["taken"]);

        await user.type(name, "2");
        expect(screen.queryByText(words)).toBeNull();
        expect(name).toBeValid();
        expect(toast.error).not.toHaveBeenCalled();
      },
    );

    it("asks again on the next press", async () => {
      const user = userEvent.setup();
      const { name, give, press, sent } = await open(form, user);
      await give("taken");
      await press();
      await screen.findByText(form.en);
      await waitFor(() => expect(name).toHaveFocus());

      await press();
      await waitFor(() => expect(sent()).toEqual(["taken", "taken"]));
      expect(await screen.findByText(form.en)).toBeVisible();
      await waitFor(() => expect(name).toHaveFocus());
    });

    it("leaves the field alone when it is refused for another reason", async () => {
      const user = userEvent.setup();
      const { name, give, press, sent } = await open(form, user, "FORBIDDEN");
      await give("taken");
      await press();

      await waitFor(() => expect(sent()).toEqual(["taken"]));
      await waitFor(() =>
        expect(
          vi.mocked(toast.error).mock.calls.length +
            screen.queryAllByRole("alert").length,
        ).toBe(1),
      );
      expect(name).toBeValid();
      expect(screen.queryByText(form.en)).toBeNull();
    });
  });

  it("is said of the workspace that a clone goes to, and not once the dialog opens again", async () => {
    const form = FORMS["a group's Clone"];
    const user = userEvent.setup();
    const { name, press } = await open(form, user);
    expect(name).toHaveValue("shared-copy");
    await press();
    expect(await screen.findByText(form.en)).toBeVisible();

    await user.click(screen.getByLabelText("Workspace"));
    await user.click(await screen.findByRole("option", { name: "Other" }));
    expect(name).toBeValid();
    expect(screen.queryByText(form.en)).toBeNull();

    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await form.open!(user);
    const again = await screen.findByLabelText(t(form.field));
    expect(again).toHaveValue("shared-copy");
    expect(again).toBeValid();
  });
});
