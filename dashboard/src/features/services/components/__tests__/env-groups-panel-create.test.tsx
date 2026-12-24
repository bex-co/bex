import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { mockWorkspaceContext } from "@/test/mocks/workspace";

// w6/211: the Environment page's Create environment group is Render's header
// button (createEnvironmentGroup with includeSecretFiles): it reads the
// service's variables and secret files and opens New Environment Group filled
// with them, linking no service. The real panel and the real page, under a
// real router; only the hooks that reach bex-api are faked.

const revealEnv = vi.fn();
const revealFile = vi.fn();
const createGroup = vi.fn();
const toastError = vi.fn();
let envKeys: Array<{ id: string; key: string }> = [];
let envKeysError: Error | undefined;
let fileNames: Array<{ id: string; name: string }> = [];

vi.mock("sonner", () => ({
  toast: {
    success: vi.fn(),
    error: (...a: unknown[]) => toastError(...a),
    warning: vi.fn(),
  },
}));
vi.mock("@/features/workspaces/context/hooks", () =>
  mockWorkspaceContext("tea-1"),
);
vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useApolloClient: () => ({ query: async () => ({ data: {} }) }),
}));
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: (id: string) => ({
    service: { id, name: id, linkedEnvGroupIds: [], environmentId: null },
    loading: false,
    error: undefined,
    refetch: async () => [],
  }),
}));
vi.mock("@/features/env-groups/hooks/use-env-group-scope-index", () => {
  const scope = {
    projects: [],
    environments: [],
    byId: new Map(),
    serviceEnvironmentById: new Map(),
    loading: false,
    ready: true,
    error: undefined,
    retry: () => undefined,
    ownerId: "tea-1",
  };
  return {
    useEnvGroupScopeIndex: () => scope,
    useWorkspaceEnvironmentIndex: () => scope,
  };
});
vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({
    keys: envKeys,
    loading: false,
    error: envKeysError,
    refetch: async () => envKeys,
  }),
  useRevealEnvVar: () => revealEnv,
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({
    names: fileNames,
    loading: false,
    error: undefined,
    refetch: async () => fileNames,
  }),
  useRevealSecretFile: () => revealFile,
}));
vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroups: () => ({
    groups: [],
    loading: false,
    error: undefined,
    refetch: async () => [],
  }),
}));
vi.mock("@/features/env-groups/hooks/use-env-group-mutations", () => ({
  useEnvGroupMutations: () => ({
    createGroup,
    linkGroup: vi.fn(),
    unlinkGroup: vi.fn(),
    busy: false,
  }),
}));

import { EnvGroupsPanel } from "@/features/services/components/env-groups-panel";
import { NewEnvGroupPage } from "@/features/env-groups/pages/new-env-group-page";

function renderPanel() {
  const root = createRootRoute();
  const service = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => <EnvGroupsPanel serviceId="srv-web" />,
  });
  const newGroup = createRoute({
    getParentRoute: () => root,
    path: "/new/env-group",
    component: () => <NewEnvGroupPage />,
  });
  const router = createRouter({
    routeTree: root.addChildren([service, newGroup]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return router;
}

const createButton = () =>
  screen.findByRole("button", { name: "Create environment group" });
const newGroupHeading = () =>
  screen.queryByRole("heading", { level: 1, name: "New Environment Group" });

beforeEach(() => {
  envKeys = [
    { id: "DATABASE_URL", key: "DATABASE_URL" },
    { id: "WIN_PATH", key: "WIN_PATH" },
  ];
  envKeysError = undefined;
  fileNames = [{ id: "cert.pem", name: "cert.pem" }];
  const values: Record<string, string> = {
    DATABASE_URL: "postgres://db",
    WIN_PATH: "C:\\Users\\me",
  };
  revealEnv.mockReset().mockImplementation(async (key: string) => values[key]);
  revealFile.mockReset().mockResolvedValue("-----BEGIN CERT-----\nabc\n");
  createGroup.mockReset().mockResolvedValue("evg-new");
  toastError.mockReset();
});

describe("EnvGroupsPanel Create environment group (w6/211)", () => {
  it("opens New Environment Group with the service's variables and secret files, and links no service", async () => {
    const user = userEvent.setup();
    const router = renderPanel();
    await user.click(await createButton());

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "New Environment Group",
      }),
    ).toBeInTheDocument();
    // The values are in neither the URL nor the navigation's state.
    expect(router.state.location.href).toBe("/new/env-group");
    expect(JSON.stringify(router.state.location.state)).not.toMatch(
      /postgres|BEGIN CERT/,
    );
    expect(
      screen
        .getAllByRole("textbox", { name: /^Variable \d+ key$/ })
        .map((key) => (key as HTMLInputElement).value),
    ).toEqual(["DATABASE_URL", "WIN_PATH"]);
    expect(
      screen.getByRole("textbox", { name: "File name for secret file 1" }),
    ).toHaveValue("cert.pem");
    expect(
      screen.getByRole("textbox", { name: "Secret file 1 contents" }),
    ).toHaveValue("-----BEGIN CERT-----\nabc\n");

    await user.type(screen.getByLabelText("Group name"), "from-web");
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );
    expect(createGroup).toHaveBeenCalledWith({
      name: "from-web",
      envVars: [
        {
          key: "DATABASE_URL",
          value: "postgres://db",
          generateValue: undefined,
        },
        { key: "WIN_PATH", value: "C:\\Users\\me", generateValue: undefined },
      ],
      secretFiles: [
        { name: "cert.pem", content: "-----BEGIN CERT-----\nabc\n" },
      ],
      // Nothing is linked, so nothing deploys.
      serviceIds: [],
      environmentId: null,
    });
  });

  it("opens nothing and says so when a value cannot be read", async () => {
    revealFile.mockRejectedValue(new Error("forbidden"));
    const user = userEvent.setup();
    const router = renderPanel();
    await user.click(await createButton());

    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith(
        "Couldn't export the complete environment. No file was downloaded.",
      ),
    );
    expect(router.state.location.href).toBe("/");
    expect(newGroupHeading()).toBeNull();
    expect(await createButton()).toBeEnabled();
  });

  it("opens nothing when the service's variables did not load", async () => {
    envKeysError = new Error("store unavailable");
    const user = userEvent.setup();
    const router = renderPanel();
    await user.click(await createButton());

    expect(toastError).toHaveBeenCalledWith(
      "Couldn't export the complete environment. No file was downloaded.",
    );
    expect(revealEnv).not.toHaveBeenCalled();
    expect(router.state.location.href).toBe("/");
    expect(newGroupHeading()).toBeNull();
  });

  it("keeps the button from a role that cannot create, with its reason", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    const user = userEvent.setup();
    renderPanel();
    const button = await createButton();
    expect(button).toBeDisabled();
    await user.hover(button.parentElement!);
    expect(
      (await screen.findAllByText(/Your role can.t make this change/))[0],
    ).toBeInTheDocument();
    expect(revealEnv).not.toHaveBeenCalled();
  });
});
