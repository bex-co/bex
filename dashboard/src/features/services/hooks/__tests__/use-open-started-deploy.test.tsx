import { act, render, waitFor } from "@testing-library/react";
import { ApolloProvider } from "@apollo/client/react";
import { toast } from "sonner";
import {
  Outlet,
  RouterProvider,
  createBrowserHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useBuildCommand } from "@/features/services/hooks/use-build-command";
import { useCronJob } from "@/features/services/hooks/use-cron-job";
import { useDiskMutations } from "@/features/services/hooks/use-disks";
import { useDockerContext } from "@/features/services/hooks/use-docker-context";
import { useDockerfilePath } from "@/features/services/hooks/use-dockerfile-path";
import { useHealthCheckPath } from "@/features/services/hooks/use-health-check-path";
import { usePreDeployCommand } from "@/features/services/hooks/use-pre-deploy-command";
import { useRootDir } from "@/features/services/hooks/use-root-dir";
import { useStartCommand } from "@/features/services/hooks/use-start-command";
import { useStaticSiteMutations } from "@/features/services/hooks/use-static-site";
import {
  ServiceBaseProvider,
  type ServiceBase,
} from "@/features/services/lib/service-base";
import { fakeBexApi, settle } from "@/test/fake-bex-api";

/**
 * w7/m1098: which saves open the deploy they started, and which stay, as read
 * from Render's dashboard bundle
 * (docs/render-artifacts/service-settings-page.md). Real hooks, client and
 * router over the browser's own history.
 */
vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() },
}));

const toasts = {
  success: "services.startCommandSuccess",
  error: "services.startCommandError",
};
const refetch = async () => [];

/** Each save by its mutation's root field; Docker Command shares one. */
function useSaves() {
  const { setHealthCheckPath } = useHealthCheckPath();
  const { setStartCommand } = useStartCommand(toasts, false);
  const { setStartCommand: setDockerCommand } = useStartCommand(toasts, true);
  const { setBuildCommand } = useBuildCommand();
  const { setPreDeployCommand } = usePreDeployCommand();
  const { setRootDir } = useRootDir();
  const { setPublishPath } = useStaticSiteMutations("srv-1", refetch);
  const { updateCronJob } = useCronJob();
  const { setDockerfilePath } = useDockerfilePath();
  const { setDockerContext } = useDockerContext();
  const { addDisk, deleteDisk } = useDiskMutations("srv-1", async () => {});
  return {
    setHealthCheckPath: () => setHealthCheckPath("srv-1", "/healthz"),
    setStartCommand: () => setStartCommand("srv-1", "npm start"),
    setDockerCommand: () => setDockerCommand("srv-1", "./serve"),
    setBuildCommand: () => setBuildCommand("srv-1", "npm ci"),
    setPreDeployCommand: () => setPreDeployCommand("srv-1", "npm run migrate"),
    setRootDir: () => setRootDir("srv-1", "api"),
    setPublishPath: () => setPublishPath("dist"),
    updateCronJob: () =>
      updateCronJob("srv-1", "0 3 * * *", "./report", "command"),
    setDockerfilePath: () => setDockerfilePath("srv-1", "deploy/Dockerfile"),
    setDockerContext: () => setDockerContext("srv-1", "deploy"),
    addDisk: () => addDisk({ mountPath: "/var/data", sizeGB: 10 }),
    removeDisk: () => deleteDisk("dsk-1"),
  };
}
type Saves = ReturnType<typeof useSaves>;
type Field = keyof Saves;

const OPENS: Field[] = [
  "setHealthCheckPath",
  "setStartCommand",
  "setDockerCommand",
  "setBuildCommand",
  "setPreDeployCommand",
  "setRootDir",
  "setPublishPath",
  "updateCronJob",
];
const STAYS: Field[] = [
  "setDockerfilePath",
  "setDockerContext",
  "addDisk",
  "removeDisk",
];

/** The saves Render opens the deploy of without its path guard (w7/120). */
const FROM_ANY_PAGE: Field[] = [
  "setDockerCommand",
  "setRootDir",
  "updateCronJob",
];

const rootField = (field: Field) =>
  field === "setDockerCommand" ? "setStartCommand" : field;
const operation = (field: Field) => {
  const root = rootField(field);
  return root[0].toUpperCase() + root.slice(1);
};

async function openPage(
  field: Field,
  deployId: string | null,
  base: ServiceBase = "/services",
  waits = false,
) {
  window.history.replaceState(null, "", `${base}/srv-1/settings`);
  const disk = field.endsWith("Disk");
  const { client, names } = fakeBexApi({
    [operation(field)]: {
      [rootField(field)]: {
        __typename: disk ? "Disk" : "Service",
        id: disk ? "dsk-1" : "srv-1",
        latestDeployId: deployId,
        latestDeployWaits: waits,
      },
    },
    Server: { server: { __typename: "Service", id: "srv-1" } },
  });
  let saves: Saves | undefined;
  function Settings() {
    saves = useSaves();
    return null;
  }
  const root = createRootRoute({
    component: () => (
      <ServiceBaseProvider value={base}>
        <Outlet />
      </ServiceBaseProvider>
    ),
  });
  const page = (path: string, component: () => null) =>
    createRoute({ getParentRoute: () => root, path, component });
  const blank = () => null;
  const router = createRouter({
    routeTree: root.addChildren([
      page("/services/$serviceId/settings", Settings),
      page("/static/$serviceId/settings", Settings),
      page("/services/$serviceId/logs", blank),
      page("/services/$serviceId/deploys/$deployId", blank),
      page("/static/$serviceId/deploys/$deployId", blank),
    ]),
    history: createBrowserHistory(),
    context: { client: {} as never, session: null },
  });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  await waitFor(() => expect(saves).toBeDefined());
  return { router, names, save: () => saves![field]() };
}

let start: string;
beforeEach(() => {
  vi.mocked(toast.success).mockClear();
  start = window.location.href;
});
afterEach(() => {
  window.history.replaceState(null, "", start);
});

describe("a save that started a deploy (w7/m1098)", () => {
  it.each(OPENS)("%s opens it", async (field) => {
    const { save } = await openPage(field, "dep-9");
    await act(save);
    await waitFor(() =>
      expect(window.location.pathname).toBe("/services/srv-1/deploys/dep-9"),
    );
  });

  it("opens it under a static site's own base", async () => {
    const { save } = await openPage("setPublishPath", "dep-9", "/static");
    await act(save);
    await waitFor(() =>
      expect(window.location.pathname).toBe("/static/srv-1/deploys/dep-9"),
    );
  });

  it.each(STAYS)("%s stays on its page", async (field) => {
    const { save, names } = await openPage(field, "dep-9");
    await act(save);
    await settle();
    expect(names()).toContain(operation(field));
    expect(window.location.pathname).toBe("/services/srv-1/settings");
  });

  it.each<Field>(["addDisk", "removeDisk"])(
    "%s reads the service again",
    async (field) => {
      const { save, names } = await openPage(field, "dep-9");
      await act(save);
      await settle();
      expect(names()).toContain("Server");
    },
  );

  it.each(OPENS)("%s after its owner left the page", async (field) => {
    const { router, save } = await openPage(field, "dep-9");
    await act(async () => {
      const saving = save();
      await router.navigate({ to: "/services/srv-1/logs" as never });
      await saving;
    });
    await settle();
    expect(window.location.pathname).toBe(
      FROM_ANY_PAGE.includes(field)
        ? "/services/srv-1/deploys/dep-9"
        : "/services/srv-1/logs",
    );
  });
});

it.each(OPENS)(
  "%s stays on its page when it started no deploy",
  async (field) => {
    const { save, names } = await openPage(field, null);
    await act(save);
    await settle();
    expect(names()).toContain(operation(field));
    expect(window.location.pathname).toBe("/services/srv-1/settings");
  },
);

it.each(OPENS)(
  "%s stays on its page when its deploy waits for the one in progress",
  async (field) => {
    const { save, names } = await openPage(field, "dep-9", "/services", true);
    await act(save);
    await settle();
    expect(names()).toContain(operation(field));
    expect(window.location.pathname).toBe("/services/srv-1/settings");
  },
);

/** The saves whose toast says that a deploy started, and what it says. */
const CLAIMS: [Field, started: string, otherwise: string][] = [
  [
    "setHealthCheckPath",
    "Health check path updated. A new deploy has started.",
    "Health check path updated.",
  ],
  [
    "setPreDeployCommand",
    "Pre-Deploy Command updated. A new deploy has started.",
    "Pre-Deploy Command updated.",
  ],
  [
    "updateCronJob",
    "A deploy is applying the new command; runs after it use it.",
    "Docker Command updated.",
  ],
  ["addDisk", "Disk attached. The service is redeploying.", "Disk attached."],
];

describe("a save's toast (w7/122)", () => {
  /** The toast's last line: a cron job's says it under its title. */
  async function toastOf(field: Field, deployId: string | null, waits = false) {
    const { save } = await openPage(field, deployId, "/services", waits);
    await act(save);
    await settle();
    expect(toast.success).toHaveBeenCalledTimes(1);
    const [title, options] = vi.mocked(toast.success).mock.calls[0];
    return options?.description ?? title;
  }

  it.each(CLAIMS)("%s says that its deploy started", async (field, started) => {
    expect(await toastOf(field, "dep-9")).toBe(started);
  });

  it.each(CLAIMS)(
    "%s does not when its deploy waits for the one in progress",
    async (field, _, otherwise) => {
      expect(await toastOf(field, "dep-9", true)).toBe(otherwise);
    },
  );

  it.each(CLAIMS)(
    "%s does not when it started no deploy",
    async (field, _, otherwise) => {
      expect(await toastOf(field, null)).toBe(otherwise);
    },
  );
});
