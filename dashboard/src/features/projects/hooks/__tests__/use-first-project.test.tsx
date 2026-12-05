import { useState, type ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ApolloClient } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { toast } from "sonner";
import { ProjectsDocument } from "@/graphql/definitions";
import { hasGraphQLErrorCode } from "@/common/lib/graphql-error";
import {
  PaymentRequiredContext,
  type PaymentRequiredContextValue,
} from "@/features/usage/context/payment-required-context";
import { PaymentOnboardingCancelledError } from "@/features/usage/context/payment-required-error";
import { FirstProjectServer } from "@/test/first-project-server";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";
import { useFirstProject } from "../use-first-project";

// w1/m686: what a workspace's first create makes, and where. Real client,
// cache and hooks over a fake bex-api, so each retry and race below goes
// through the reads and writes a browser makes.
vi.unmock("@/features/projects/hooks/use-first-resource");
vi.mock("sonner", () => ({ toast: { error: vi.fn(), success: vi.fn() } }));
const OWNER = "tea-new";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: OWNER }),
}));

let server: FirstProjectServer;
/** What the person does in the payment dialog, should it open. */
let dialog: "pay" | "close";
beforeEach(() => {
  vi.clearAllMocks();
  server = new FirstProjectServer(OWNER);
  dialog = "close";
});

/** PaymentRequiredProvider's contract: a 402 opens the dialog, which either
 *  retries the action once paid or rejects as cancelled once closed. */
const gate: PaymentRequiredContextValue = {
  run: async (action) => {
    try {
      return await action();
    } catch (error) {
      if (!hasGraphQLErrorCode(error, "PAYMENT_REQUIRED")) throw error;
    }
    server.log.push("PaymentDialog");
    if (dialog === "close") throw new PaymentOnboardingCancelledError();
    server.paymentRequired = false;
    return action();
  },
};

function wrapper(client: ApolloClient) {
  return ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>
      <PaymentRequiredContext.Provider value={gate}>
        {children}
      </PaymentRequiredContext.Provider>
    </ApolloProvider>
  );
}

/** A create form's own use of the hook: the choice its row would show. */
function useForm(chosen: { projectId?: string; environmentId?: string }) {
  const [projectId, setProjectId] = useState(chosen.projectId ?? null);
  const [environmentId, setEnvironmentId] = useState(
    chosen.environmentId ?? null,
  );
  const firstProject = useFirstProject({
    projectId,
    environmentId,
    onPlaced: (placement) => {
      setProjectId(placement.projectId);
      setEnvironmentId(placement.environmentId);
    },
  });
  // The form's dry run is bex-api's, unless a test hands its own.
  const create = <T,>(
    run: (environmentId: string | undefined) => Promise<T | null>,
    dryRun = () => server.dryRun(),
  ) => firstProject.create(run, dryRun);
  return { ...firstProject, create, projectId, environmentId };
}

/** A form opened in `client`'s tab, once its reads have settled. */
async function openForm(
  chosen: Parameters<typeof useForm>[0] = {},
  client: ApolloClient = server.client(),
) {
  const reads = server.count("FirstServiceCreationCompleted");
  const { result } = renderHook(() => useForm(chosen), {
    wrapper: wrapper(client),
  });
  await waitFor(() =>
    expect(server.count("FirstServiceCreationCompleted")).toBeGreaterThan(
      reads,
    ),
  );
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 5));
  });
  return result;
}

/** A resource create that lands, as bex-api records it. */
const lands = () =>
  vi.fn(async (_environmentId: string | undefined) => {
    server.completed = true;
    return "srv-1";
  });
/** One bex-api refuses: its hook toasts and resolves null. */
const refused = () =>
  vi.fn(
    async (_environmentId: string | undefined): Promise<string | null> => null,
  );

describe("useFirstProject", () => {
  it("makes My project with Production, then creates the first resource there", async () => {
    const form = await openForm();
    expect(form.current.hidden).toBe(true);

    const run = vi.fn(async (environmentId: string | undefined) => {
      // The project is there before the resource is asked for.
      expect(server.projects).toEqual([{ id: "prj-1", name: "My project" }]);
      expect(server.environments).toEqual([
        { id: "evm-1", projectId: "prj-1", name: "Production" },
      ]);
      server.completed = true;
      return environmentId;
    });
    let created: unknown;
    await act(async () => {
      created = await form.current.create(run);
    });
    expect(created).toBe("evm-1");
    expect(run).toHaveBeenCalledOnce();
    expect(server.count("CreateProject")).toBe(1);
    expect(toast.success).not.toHaveBeenCalled();
    // Busy, and the row still out, until the resource's page opens.
    expect(form.current).toMatchObject({ busy: true, hidden: true });
  });

  it("shows the row again, and makes nothing, on the second create", async () => {
    const client = server.client();
    const first = await openForm({}, client);
    await act(() => first.current.create(lands()));

    // The same tab and another one, and after the project is gone too.
    for (const tab of [client, server.client()]) {
      const { result } = renderHook(() => useForm({}), {
        wrapper: wrapper(tab),
      });
      await waitFor(() => expect(result.current.hidden).toBe(false));
      const run = lands();
      await act(() => result.current.create(run));
      expect(run).toHaveBeenCalledWith(undefined);
      expect(result.current.busy).toBe(false);
    }
    server.projects = [];
    server.environments = [];
    const form = await openForm();
    expect(form.current.hidden).toBe(false);
    await act(() => form.current.create(lands()));
    expect(server.projects).toEqual([]);
    expect(server.count("CreateProject")).toBe(1);
  });

  // The tab reads no new answer before its next loading frame, so the create
  // itself has to update the one it holds: here the project is gone again, and
  // only that answer says the row belongs there.
  it("remembers the create in its own tab", async () => {
    const client = server.client();
    const form = await openForm({}, client);
    await act(() => form.current.create(lands()));
    server.projects = [];
    await act(() =>
      client.query({
        query: ProjectsDocument,
        variables: { ownerId: OWNER },
        fetchPolicy: "network-only",
      }),
    );
    const reads = server.count("FirstServiceCreationCompleted");
    server.completed = false;
    const { result } = renderHook(() => useForm({}), {
      wrapper: wrapper(client),
    });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 5));
    });
    expect(result.current.hidden).toBe(false);
    expect(server.count("FirstServiceCreationCompleted")).toBe(reads);
  });

  it.each<[string, () => void]>([
    ["has created a resource", () => (server.completed = true)],
    ["has a project", () => server.addProject("Site", ["Staging"])],
  ])("leaves a workspace that %s as it is", async (_name, arrange) => {
    arrange();
    const before = structuredClone(server.projects);
    const form = await openForm();
    expect(form.current.hidden).toBe(false);
    const run = lands();
    await act(() => form.current.create(run));
    expect(run).toHaveBeenCalledWith(undefined);
    expect(server.projects).toEqual(before);
    expect(server.count("CreateProject")).toBe(0);
    // The create itself meets the payment check: no dry run first.
    expect(server.count("DryRun")).toBe(0);
  });

  // An environment's create URL opens with both ids (w1/m684). The choice
  // stands whatever the reads say: here they say there is no project.
  it("keeps a chosen environment, and its row", async () => {
    const form = await openForm({
      projectId: "prj-chosen",
      environmentId: "evm-chosen",
    });
    expect(form.current.hidden).toBe(false);
    const run = lands();
    await act(() => form.current.create(run));
    expect(run).toHaveBeenCalledWith("evm-chosen");
    expect(server.count("CreateProject")).toBe(0);
    expect(server.count("DryRun")).toBe(0);
  });

  it.each<[string, string]>([
    ["the workspace's record", "FirstServiceCreationCompleted"],
    ["its projects", "Projects"],
  ])("shows the row when %s cannot be read", async (_name, operation) => {
    server.failOnce.set(
      operation,
      codedGraphQLError("INTERNAL", {}, "internal error"),
    );
    const { result } = renderHook(() => useForm({}), {
      wrapper: wrapper(server.client()),
    });
    await waitFor(() => expect(server.log).toContain(operation));
    await waitFor(() => expect(result.current.hidden).toBe(false));
    const run = lands();
    await act(() => result.current.create(run));
    expect(run).toHaveBeenCalledWith(undefined);
    expect(server.projects).toEqual([]);
  });

  // w1/192: Render's form runs its paywall and payment checks before it makes
  // the project. bex-api decides payment, so the create is asked as a dry run.
  describe("when the workspace must pay first", () => {
    beforeEach(() => {
      server.paymentRequired = true;
    });

    it("makes nothing when the payment dialog is closed", async () => {
      const form = await openForm();
      const asked = server.log.length;
      const run = lands();
      let created: unknown;
      await act(async () => {
        created = await form.current.create(run);
      });
      expect(created).toBeNull();
      expect(run).not.toHaveBeenCalled();
      // Only the dry run was sent: no read of the projects, no project.
      expect(server.log.slice(asked)).toEqual(["DryRun", "PaymentDialog"]);
      expect(server.projects).toEqual([]);
      expect(toast.error).not.toHaveBeenCalled();
      expect(form.current).toMatchObject({ busy: false, hidden: true });
    });

    it("makes My project / Production once paid, and creates the resource there", async () => {
      dialog = "pay";
      const form = await openForm();
      const asked = server.log.length;
      const run = lands();
      await act(() => form.current.create(run));
      expect(run).toHaveBeenCalledExactlyOnceWith("evm-1");
      expect(server.log.slice(asked, asked + 3)).toEqual([
        "DryRun",
        "PaymentDialog",
        "DryRun",
      ]);
      expect(server.projects).toEqual([{ id: "prj-1", name: "My project" }]);
      expect(server.count("CreateProject")).toBe(1);
    });

    it("pays on a retry after a closed dialog, in one project", async () => {
      const form = await openForm();
      await act(() => form.current.create(lands()));
      dialog = "pay";
      const retry = lands();
      await act(() => form.current.create(retry));
      expect(retry).toHaveBeenCalledExactlyOnceWith("evm-1");
      expect(server.count("CreateProject")).toBe(1);
    });

    // The last submit made the project but could not read its environment.
    // Closing the dialog now must not give the row back: the next submit
    // still belongs in that project.
    it("keeps a form whose project is already made as it was", async () => {
      server.paymentRequired = false;
      const form = await openForm();
      server.failOnce.set("Environments", uncodedGraphQLError("down"));
      await act(() => form.current.create(lands()));
      expect(server.projects).toHaveLength(1);

      server.paymentRequired = true;
      await act(() => form.current.create(lands()));
      expect(form.current).toMatchObject({ busy: false, hidden: true });

      dialog = "pay";
      const retry = lands();
      await act(() => form.current.create(retry));
      expect(retry).toHaveBeenCalledExactlyOnceWith("evm-1");
      expect(server.projects).toHaveLength(1);
    });

    // Render's forms meet any other refusal after the project is made, and
    // the create's own hook says it in its own place (a name, a cap).
    it("leaves any other refusal of the dry run to the create", async () => {
      const form = await openForm();
      const run = refused();
      await act(() =>
        form.current.create(run, () =>
          Promise.reject(codedGraphQLError("CONFLICT", {}, "name taken")),
        ),
      );
      expect(run).toHaveBeenCalledExactlyOnceWith("evm-1");
      expect(server.projects).toEqual([{ id: "prj-1", name: "My project" }]);
      expect(toast.error).not.toHaveBeenCalled();
    });
  });

  describe("when the resource is refused after its project was made", () => {
    it("shows the row with the project chosen, and the retry makes no second one", async () => {
      const form = await openForm();
      await act(() => form.current.create(refused()));
      expect(form.current).toMatchObject({
        hidden: false,
        busy: false,
        projectId: "prj-1",
        environmentId: "evm-1",
      });

      const retry = lands();
      await act(() => form.current.create(retry));
      expect(retry).toHaveBeenCalledWith("evm-1");
      expect(server.projects).toHaveLength(1);
      expect(server.count("CreateProject")).toBe(1);
    });

    it("makes no second one from a reloaded form either, which has its row back", async () => {
      const form = await openForm();
      await act(() => form.current.create(refused()));

      const reloaded = await openForm();
      expect(reloaded.current.hidden).toBe(false);
      await act(() => reloaded.current.create(lands()));
      expect(server.projects).toHaveLength(1);
    });

    it("frees the form when the create throws", async () => {
      const form = await openForm();
      await act(async () => {
        await expect(
          form.current.create(() => Promise.reject(new Error("boom"))),
        ).rejects.toThrow("boom");
      });
      expect(form.current).toMatchObject({ busy: false, hidden: false });
      expect(form.current.environmentId).toBe("evm-1");
    });
  });

  describe("when the project cannot be made", () => {
    it.each<[string, string]>([
      ["reading the projects", "Projects"],
      ["reading the workspace's record", "FirstServiceCreationCompleted"],
      ["making the project", "CreateProject"],
      ["reading its environment", "Environments"],
    ])("says so and creates nothing else: %s", async (_name, operation) => {
      const form = await openForm();
      server.failOnce.set(
        operation,
        codedGraphQLError(
          "FORBIDDEN",
          {},
          "forbidden: you need the Developer role",
        ),
      );
      const run = lands();
      let created: unknown;
      await act(async () => {
        created = await form.current.create(run);
      });
      expect(created).toBeNull();
      expect(run).not.toHaveBeenCalled();
      expect(toast.error).toHaveBeenCalledExactlyOnceWith(
        "Forbidden: you need the Developer role",
      );
      expect(form.current).toMatchObject({ busy: false, hidden: true });

      // The retry ends in one project, with the resource in it, whether or not
      // the failed try had made the project.
      const retry = lands();
      await act(() => form.current.create(retry));
      expect(retry).toHaveBeenCalledExactlyOnceWith("evm-1");
      expect(server.projects).toEqual([{ id: "prj-1", name: "My project" }]);
    });

    it("gives the row back once a retry placed the resource", async () => {
      const form = await openForm();
      server.failOnce.set("Environments", uncodedGraphQLError("down"));
      await act(() => form.current.create(lands()));
      await act(() => form.current.create(refused()));
      expect(form.current).toMatchObject({
        hidden: false,
        environmentId: "evm-1",
      });
    });

    it("gives the row back when the retry finds it is no longer the first", async () => {
      const form = await openForm();
      server.failOnce.set("Projects", uncodedGraphQLError("down"));
      await act(() => form.current.create(lands()));
      expect(form.current.hidden).toBe(true);
      server.addProject("Site", ["Prod"]);
      const run = refused();
      await act(() => form.current.create(run));
      expect(run).toHaveBeenCalledExactlyOnceWith(undefined);
      await waitFor(() =>
        expect(form.current).toMatchObject({ busy: false, hidden: false }),
      );
    });

    it("words a network failure itself", async () => {
      const form = await openForm();
      server.failOnce.set("CreateProject", "network");
      await act(() => form.current.create(lands()));
      expect(toast.error).toHaveBeenCalledExactlyOnceWith(
        'Failed to create project "My project".',
      );
      expect(server.projects).toEqual([]);
      expect(form.current.hidden).toBe(true);
    });

    it("joins the project whose answer was lost instead of making another", async () => {
      const form = await openForm();
      server.loseAnswerOnce.add("CreateProject");
      const lost = lands();
      await act(() => form.current.create(lost));
      expect(lost).not.toHaveBeenCalled();
      expect(server.projects).toHaveLength(1);

      const retry = lands();
      await act(() => form.current.create(retry));
      expect(retry).toHaveBeenCalledWith("evm-1");
      expect(server.projects).toHaveLength(1);
    });
  });

  describe("when another form gets there first", () => {
    // Several tabs or members, submitting at the same moment.
    it("ends in one project with every resource in it", async () => {
      const forms = [await openForm(), await openForm(), await openForm()];
      for (const form of forms) expect(form.current.hidden).toBe(true);
      const runs = forms.map(() => lands());
      await act(async () => {
        await Promise.all(forms.map((form, i) => form.current.create(runs[i])));
      });
      // The race was real: more than one form asked for the project.
      expect(server.count("CreateProject")).toBeGreaterThan(1);
      expect(server.projects).toEqual([{ id: "prj-1", name: "My project" }]);
      expect(server.environments).toHaveLength(1);
      for (const run of runs) expect(run).toHaveBeenCalledWith("evm-1");
      expect(toast.error).not.toHaveBeenCalled();
    });

    it("joins a project a form opened earlier has since made", async () => {
      const [early, late] = [await openForm(), await openForm()];
      await act(() => early.current.create(lands()));
      const run = lands();
      await act(() => late.current.create(run));
      expect(run).toHaveBeenCalledWith("evm-1");
      expect(server.count("CreateProject")).toBe(1);
    });

    // The other form made its project and its resource between this one's two
    // reads. Reading the projects first saw neither, then a true record.
    it("joins a project made, with its resource, while it was reading", async () => {
      const form = await openForm();
      server.beforeOnce.set("FirstServiceCreationCompleted", () => {
        server.addProject("My project", ["Production"]);
        server.completed = true;
      });
      const run = lands();
      await act(() => form.current.create(run));
      expect(run).toHaveBeenCalledExactlyOnceWith("evm-1");
      expect(server.count("CreateProject")).toBe(0);
    });

    it.each<[string, () => void]>([
      [
        "a resource outside any project (the CLI)",
        () => (server.completed = true),
      ],
      ["a project of another name", () => server.addProject("Site", ["Prod"])],
      [
        "a My project with no Production",
        () => server.addProject("My project", ["Staging"]),
      ],
    ])("makes no project when the workspace got %s", async (_name, change) => {
      const form = await openForm();
      expect(form.current.hidden).toBe(true);
      change();
      const run = lands();
      await act(() => form.current.create(run));
      expect(run).toHaveBeenCalledWith(undefined);
      expect(server.count("CreateProject")).toBe(0);
    });

    // Taken between the read and the write, by a project that is not the one
    // another form makes: the workspace got a project some other way.
    it("makes no project when one without Production takes the name meanwhile", async () => {
      const form = await openForm();
      server.beforeOnce.set("CreateProject", () =>
        server.addProject("My project", ["Staging"]),
      );
      const run = lands();
      await act(() => form.current.create(run));
      expect(run).toHaveBeenCalledExactlyOnceWith(undefined);
      expect(server.projects).toHaveLength(1);
      expect(toast.error).not.toHaveBeenCalled();
    });
  });
});
