import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from "@tanstack/react-router";
import { FirstProjectServer } from "@/test/first-project-server";
import { PaymentRequiredProvider } from "@/features/usage/context/payment-required";
import { NewServicePage } from "@/features/services/pages/new-service-page";
import { NewDatabasePage } from "@/features/databases/pages/new-database-page";
import { NewKeyValuePage } from "@/features/keyvalue/pages/new-key-value-page";
import type { ServiceType } from "@/features/services/lib/create-context";

// w1/m686: each of the seven create forms leaves its Project row out for a
// workspace's first resource and creates it in My project / Production. The
// pages, the placement and the payment dialog are real, over a fake bex-api;
// the catalogs, the source pickers, the billing reads and the final create
// are stand-ins.
vi.unmock("@/features/projects/hooks/use-first-resource");
vi.mock("sonner", () => ({ toast: { error: vi.fn(), success: vi.fn() } }));
const OWNER = "tea-new";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    currentWorkspaceId: OWNER,
    currentWorkspace: null,
    workspaces: [],
  }),
}));
vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => children,
}));
vi.mock("@/features/environments/hooks/use-protected-placement", () => ({
  useProtectedPlacement: () => ({ restricts: () => false, reason: undefined }),
}));

const PLAN = {
  id: "starter",
  name: "Starter",
  cpu: "0.5",
  memory: "1Gi",
  storageGB: 5,
  maxStorageGB: 100,
  connectionLimit: 250,
  monthlyUsd: "4.90",
  available: true,
  unavailableReason: "",
};
const catalog = vi.hoisted(() => () => ({
  instanceTypes: [] as unknown[],
  loading: false,
  error: undefined,
  byID: () => undefined,
  retry: async () => undefined,
  retrying: false,
}));
vi.mock("@/features/services/hooks/use-instance-types", () => ({
  useInstanceTypes: () => ({ ...catalog(), instanceTypes: [PLAN] }),
}));
vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({ ...catalog(), instanceTypes: [PLAN] }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value-instance-types", () => ({
  useKeyValueInstanceTypes: () => ({ ...catalog(), instanceTypes: [PLAN] }),
}));

// A repository with a Dockerfile needs no commands, whatever the type.
vi.mock("@/features/services/hooks/use-repo-runtime-detection", () => ({
  useRepoRuntimeDetection: () => ({ runtime: "docker", answer: null }),
}));
vi.mock("@/features/services/hooks/use-service-name-availability", () => ({
  useServiceNameAvailability: () => ({
    taken: false,
    suggestion: null,
    checking: false,
  }),
}));
vi.mock("@/features/services/hooks/use-repos", () => ({
  useRepos: () => ({
    repos: [
      {
        id: 1,
        fullName: "acme-corp/web-frontend",
        private: false,
        defaultBranch: "main",
        htmlUrl: "https://github.com/acme-corp/web-frontend",
        cloneUrl: "https://github.com/acme-corp/web-frontend.git",
        accountLogin: "acme-corp",
      },
    ],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/git/hooks/use-git-connection", () => {
  const connection = {
    connected: true,
    accountLogin: "acme-corp",
    installationId: 1,
    createdAt: "",
    installUrl: "",
  };
  return {
    useGitConnections: () => ({
      connections: [connection],
      connected: true,
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    }),
    useGitConnection: () => ({
      connection,
      loading: false,
      refetch: vi.fn(),
    }),
  };
});
vi.mock("@/features/git/hooks/use-connect-git", () => ({
  useConnectGitAccount: () => ({ connect: vi.fn(), busy: false }),
}));
vi.mock("@/features/git/hooks/use-disconnect-git", () => ({
  useDisconnectGit: () => ({ disconnect: vi.fn(), busy: false }),
}));
vi.mock(
  "@/features/services/hooks/use-build-sources",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/services/hooks/use-build-sources")
    >()),
    useBuildSources: () => ({ sources: [], loading: false, error: undefined }),
  }),
);
vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroups: () => ({
    groups: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock(
  "@/features/services/hooks/use-image-check",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/services/hooks/use-image-check")
    >()),
    useImageCheck: (await import("@/test/image-check")).fakeUseImageCheck,
  }),
);

// The payment dialog's billing reads: a payment method is added once the
// person goes through checkout.
const billing = vi.hoisted(() => ({
  setReady: null as null | ((ready: boolean) => void),
  checkout: () => {},
}));
vi.mock("@/features/usage/hooks/use-billing-onboarding", async () => {
  const React = await import("react");
  return {
    useBillingOnboarding: () => {
      const [ready, setReady] = React.useState(false);
      billing.setReady = setReady;
      return {
        readiness: {
          workspaceId: "tea-new",
          mode: "test",
          customerReady: true,
          subscriptionReady: true,
          paymentMethodReady: ready,
          paymentMethodBrand: "",
          paymentMethodLast4: "",
          paymentMethodRequired: true,
          paymentMethodOnboardingRequired: true,
          lifecycle: {
            status: "healthy",
            reason: "",
            graceDeadline: "",
            enforcementOwned: false,
            recoveryPending: false,
            allowedActions: ["update_payment_method", "open_portal"],
            updatedAt: "",
            overdueInvoice: null,
          },
          tax: {
            configured: true,
            enabled: true,
            reason: "",
            productTaxCode: "txcd_test",
            taxBehavior: "exclusive",
            registrationCount: 1,
          },
        },
        loading: false,
        error: undefined,
        checkoutBusy: false,
        portalBusy: false,
        openCheckout: async () => billing.checkout(),
        openPortal: vi.fn(),
        refetch: vi.fn().mockResolvedValue(undefined),
      };
    },
  };
});

const create = vi.hoisted(() => vi.fn());
// The create as a dry run: bex-api's answer, payment included (w1/192).
const dryRun = vi.hoisted(() => vi.fn());
vi.mock("@/features/services/hooks/use-create-service", () => ({
  useCreateService: () => ({
    create,
    dryRun,
    busy: false,
    capLimit: null,
    freeHoursExhausted: false,
    nameConflict: false,
    clearNameConflict: vi.fn(),
    imageRefusal: null,
    clearImageRefusal: vi.fn(),
    refusedRepo: null,
  }),
}));
vi.mock("@/features/databases/hooks/use-create-database", () => ({
  useCreateDatabase: () => ({ create, dryRun, busy: false, capLimit: null }),
}));
vi.mock("@/features/keyvalue/hooks/use-create-key-value", () => ({
  useCreateKeyValue: () => ({ create, dryRun, busy: false, capLimit: null }),
}));

let server: FirstProjectServer;
beforeEach(() => {
  server = new FirstProjectServer(OWNER);
  create.mockReset();
  dryRun.mockReset().mockImplementation(() => server.dryRun());
  billing.checkout = () => {
    server.paymentRequired = false;
    billing.setReady?.(true);
  };
});

interface Form {
  page: (chosen?: {
    projectId: string;
    environmentId: string;
  }) => React.ReactNode;
  /** Fills what the form needs beyond its name. */
  fill?: (user: ReturnType<typeof userEvent.setup>) => Promise<void>;
  submit: string;
  created: unknown;
}

function serviceForm(
  serviceType: ServiceType,
  submit: string,
  extra?: Form["fill"],
): Form {
  return {
    page: (chosen) => (
      <NewServicePage serviceType={serviceType} search={chosen ?? {}} />
    ),
    fill: async (user) => {
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await extra?.(user);
    },
    submit,
    created: { id: "srv-1" },
  };
}

const FORMS: [string, Form][] = [
  ["web service", serviceForm("web_service", "Deploy web service")],
  ["private service", serviceForm("private_service", "Deploy private service")],
  [
    "background worker",
    serviceForm("background_worker", "Deploy background worker"),
  ],
  ["cron job", serviceForm("cron_job", "Deploy cron job")],
  [
    "static site",
    serviceForm("static_site", "Deploy static site", async (user) => {
      await user.type(screen.getByLabelText(/Publish directory/i), "dist");
    }),
  ],
  [
    "Postgres",
    {
      page: (chosen) => (
        <NewDatabasePage
          initialProjectId={chosen?.projectId}
          initialEnvironmentId={chosen?.environmentId}
        />
      ),
      submit: "Create database",
      created: "dpg-1",
    },
  ],
  [
    "Key Value",
    {
      page: (chosen) => (
        <NewKeyValuePage
          initialProjectId={chosen?.projectId}
          initialEnvironmentId={chosen?.environmentId}
        />
      ),
      submit: "Create Key Value Instance",
      created: "red-1",
    },
  ],
];

async function open(form: Form, chosen?: Parameters<Form["page"]>[0]) {
  const root = createRootRoute();
  const landing = (path: string) =>
    createRoute({
      getParentRoute: () => root,
      path,
      component: () => <p>its page</p>,
    });
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: "/",
        component: () => form.page(chosen),
      }),
      landing("/services/$serviceId"),
      landing("/static/$serviceId"),
      landing("/databases/$databaseId"),
      landing("/keyvalue/$keyValueId"),
    ]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  const user = userEvent.setup();
  render(
    <ApolloProvider client={server.client()}>
      <PaymentRequiredProvider>
        <RouterProvider router={router} />
      </PaymentRequiredProvider>
    </ApolloProvider>,
  );
  await waitFor(() =>
    expect(server.log).toContain("FirstServiceCreationCompleted"),
  );
  await form.fill?.(user);
  const name = await screen.findByLabelText("Name");
  await user.clear(name);
  await user.type(name, "first");
  return { user, submit: screen.getByRole("button", { name: form.submit }) };
}

const row = () => screen.queryByRole("combobox", { name: "Project" });

describe.each(FORMS)("%s form", (_name, form) => {
  it("creates a workspace's first resource in My project / Production, with no Project row", async () => {
    const { user, submit } = await open(form);
    create.mockImplementation(async () => {
      // The project exists, the row is still out and the button is off while
      // the resource is created.
      expect(server.projects).toEqual([{ id: "prj-1", name: "My project" }]);
      expect(row()).toBeNull();
      expect(submit).toBeDisabled();
      server.completed = true;
      return form.created;
    });
    await waitFor(() => expect(row()).toBeNull());
    expect(screen.queryByRole("combobox", { name: "Environment" })).toBeNull();
    await user.click(submit);
    expect(await screen.findByText("its page")).toBeInTheDocument();
    expect(create).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ environmentId: "evm-1" }),
    );
    expect(server.environments).toEqual([
      { id: "evm-1", projectId: "prj-1", name: "Production" },
    ]);
    // The same create was asked as a dry run, outside any environment, before
    // anything was made.
    expect(dryRun).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ name: "first", environmentId: undefined }),
    );
    expect(server.log.indexOf("DryRun")).toBeLessThan(
      server.log.indexOf("CreateProject"),
    );
  });

  it("has its Project row, and makes no project, once the workspace has created a resource", async () => {
    server.completed = true;
    create.mockResolvedValue(form.created);
    const { user, submit } = await open(form);
    expect(row()).toHaveTextContent("No project");
    await user.click(submit);
    expect(await screen.findByText("its page")).toBeInTheDocument();
    expect(create).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ environmentId: undefined }),
    );
    expect(server.projects).toEqual([]);
  });

  it("keeps the environment its URL chose", async () => {
    const projectId = server.addProject("Shop", ["Staging"]);
    create.mockResolvedValue(form.created);
    const { user, submit } = await open(form, {
      projectId,
      environmentId: "evm-1",
    });
    await waitFor(() => expect(row()).toHaveTextContent("Shop"));
    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toHaveTextContent("Staging");
    await user.click(submit);
    expect(await screen.findByText("its page")).toBeInTheDocument();
    expect(create).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ environmentId: "evm-1" }),
    );
    expect(server.projects).toEqual([{ id: "prj-1", name: "Shop" }]);
  });

  it("shows its row with the new project chosen when the create is refused, and reuses it", async () => {
    create.mockResolvedValueOnce(null).mockResolvedValueOnce(form.created);
    const { user, submit } = await open(form);
    await waitFor(() => expect(row()).toBeNull());
    await user.click(submit);
    await waitFor(() => expect(row()).toHaveTextContent("My project"));
    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toHaveTextContent("Production");
    await user.click(submit);
    expect(await screen.findByText("its page")).toBeInTheDocument();
    expect(create).toHaveBeenCalledTimes(2);
    expect(create).toHaveBeenLastCalledWith(
      expect.objectContaining({ environmentId: "evm-1" }),
    );
    expect(server.projects).toHaveLength(1);
    expect(server.count("CreateProject")).toBe(1);
  });

  // w1/192: Render checks payment before it makes the project.
  it("makes no project when the create is refused for payment, and the paid retry lands in My project / Production", async () => {
    server.paymentRequired = true;
    create.mockImplementation(async () => {
      server.completed = true;
      return form.created;
    });
    const { user, submit } = await open(form);
    await waitFor(() => expect(row()).toBeNull());

    const asked = server.log.length;
    await user.click(submit);
    const dialog = await screen.findByRole("dialog", {
      name: "Add a payment method to continue",
    });
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() => expect(submit).toBeEnabled());
    // Only the dry run was sent: no read of the projects, no project.
    expect(server.log.slice(asked)).toEqual(["DryRun"]);
    expect(server.projects).toEqual([]);
    expect(create).not.toHaveBeenCalled();
    expect(row()).toBeNull();

    await user.click(submit);
    await user.click(
      await screen.findByRole("button", { name: "Add test payment method" }),
    );
    expect(await screen.findByText("its page")).toBeInTheDocument();
    expect(create).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ environmentId: "evm-1" }),
    );
    expect(server.projects).toEqual([{ id: "prj-1", name: "My project" }]);
    expect(server.count("CreateProject")).toBe(1);
  });

  it("sends no dry run once the workspace has created a resource", async () => {
    server.completed = true;
    create.mockResolvedValue(form.created);
    const { user, submit } = await open(form);
    await waitFor(() => expect(row()).toHaveTextContent("No project"));
    await user.click(submit);
    expect(await screen.findByText("its page")).toBeInTheDocument();
    expect(dryRun).not.toHaveBeenCalled();
  });
});
