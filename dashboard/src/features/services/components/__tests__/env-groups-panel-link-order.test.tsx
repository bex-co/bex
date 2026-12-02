import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { mockWorkspaceContext } from "@/test/mocks/workspace";

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() },
}));
// The page the panel is on; a deploying link opens what it started from here
// (w4/773).
const router = vi.hoisted(() => ({
  state: { location: { pathname: "/services/srv-1/env" } },
  navigate: vi.fn(),
}));
vi.mock("@/features/workspaces/context/hooks", () =>
  mockWorkspaceContext("tea-1"),
);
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
  useEnvVarKeys: () => ({ keys: [], loading: false, error: undefined }),
  useRevealEnvVar: () => vi.fn(),
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({ names: [], loading: false, error: undefined }),
  useRevealSecretFile: () => vi.fn(),
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => vi.fn(),
  useRouter: () => router,
}));

import { toast } from "sonner";
import { EnvGroupsPanel } from "@/features/services/components/env-groups-panel";

/**
 * w4/322: Link/Unlink answer a bare boolean, so the panel's Server read (link
 * order) stayed cached while the refetched group list already showed the new
 * membership: a just-linked group ranked below the old one and the page
 * struck through the winner's SHARED/shared.txt until a background poll. Real
 * Apollo cache, real panel and group hooks; only the network is faked, with
 * Server reads that can be held or failed after the write.
 */
interface FakeServer {
  // linkedEnvGroupIds as bex-api reports it (last wins). bex-api keeps it in
  // group creation order (w4/m355); this fake appends a link, so a relink can
  // reorder it, which is what exercises the panel re-reading the order.
  linked: string[];
  holdServer: boolean;
  failServerReads: number;
  held: Array<() => void>;
  // The service's kind (type, source, Auto-Deploy) over serverData's
  // image-backed web service, and what a link or unlink answers it started.
  kind: Record<string, unknown>;
  started: { deployId: string | null; buildId: string | null };
  // A rebuild refused after the change stood (w4/777).
  rolloutError: string | null;
  // A link or unlink refused before it happened, with this message (w4/777).
  refuse: string | null;
}
let server: FakeServer;

const GROUPS = [
  { id: "evg-z", name: "zeta" },
  { id: "evg-a", name: "alpha" },
];

function serverData(id: string) {
  return {
    __typename: "Service",
    id,
    name: "web",
    immutableName: "web",
    slug: "web",
    displayName: "",
    type: "web_service",
    suspended: "not_suspended",
    dashboardUrl: "",
    region: "fsn1",
    url: "",
    publicRoutingNotice: "",
    undeployedChanges: false,
    undeployedChangesApplying: false,
    internalAddress: "",
    createdAt: "2026-10-16T00:00:00Z",
    sshAddress: "",
    phase: "Running",
    replicas: 1,
    revision: "rev-1",
    plan: "free",
    idleTTLSeconds: 0,
    maintenanceMode: null,
    repo: "",
    branch: "",
    imagePath: "docker.io/library/node:24",
    rootDir: "",
    runtime: "image",
    builder: "auto",
    buildCommand: "",
    startCommand: "",
    dockerfilePath: "",
    dockerContext: "",
    registryCredentialId: "",
    buildFilter: null,
    autoDeploy: false,
    autoDeployTrigger: "off",
    environmentId: null,
    linkedEnvGroupIds: [...server.linked],
    pushDeliveryMethod: "none",
    repoAccessLost: false,
    notifyOnFail: "default",
    notificationsToSend: "default",
    renderSubdomainPolicy: null,
    port: 8080,
    healthCheckPath: "",
    maxShutdownDelaySeconds: null,
    preDeployCommand: "",
    schedule: "",
    command: "",
    lastSuccessfulRunAt: "",
    nextRunAt: "",
    runs: [],
    publishPath: "",
    routes: [],
    headers: [],
    ipAllowList: [],
    ipAllowListEntries: [],
    ipAllowListProxiedDomains: [],
    outboundIps: { __typename: "OutboundIPs", type: "shared", ips: [] },
    disk: null,
    ...server.kind,
  };
}

const link = new ApolloLink(
  (op) =>
    new Observable((sub) => {
      const v = op.variables as { id?: string; serviceId?: string };
      const send = (result: Record<string, unknown>) =>
        setTimeout(() => {
          sub.next(result);
          sub.complete();
        }, 0);
      const fail = () =>
        setTimeout(() => sub.error(new Error("503 Service Unavailable")), 0);
      const refused = () => {
        send({ data: null, errors: [{ message: server.refuse }] });
      };
      switch (op.operationName) {
        case "LinkEnvGroup":
          if (server.refuse) return refused();
          server.linked = [...server.linked.filter((g) => g !== v.id), v.id!];
          send({
            data: {
              linkEnvGroup: {
                __typename: "EnvGroupLinkResult",
                ...server.started,
                rolloutError: server.rolloutError,
              },
            },
          });
          return;
        case "UnlinkEnvGroup":
          if (server.refuse) return refused();
          server.linked = server.linked.filter((g) => g !== v.id);
          send({
            data: {
              unlinkEnvGroup: {
                __typename: "EnvGroupLinkResult",
                ...server.started,
                rolloutError: server.rolloutError,
              },
            },
          });
          return;
        case "EnvGroups":
          send({
            data: {
              envGroups: GROUPS.map((group) => ({
                __typename: "EnvGroup",
                ...group,
                ownerId: "tea-1",
                environmentId: null,
                createdAt: null,
                updatedAt: null,
                revision: null,
                availability: null,
                serviceLinks: server.linked.includes(group.id) ? ["srv-1"] : [],
                envVars: [{ __typename: "EnvGroupVar", key: "SHARED" }],
                secretFiles: [
                  { __typename: "EnvGroupSecretFile", name: "shared.txt" },
                ],
              })),
            },
          });
          return;
        case "Server": {
          if (server.failServerReads > 0) {
            server.failServerReads -= 1;
            fail();
            return;
          }
          const respond = () => send({ data: { server: serverData(v.id!) } });
          if (server.holdServer) server.held.push(respond);
          else respond();
          return;
        }
      }
      sub.error(new Error(`unexpected operation ${op.operationName}`));
    }),
);

function renderPanel() {
  const client = new ApolloClient({
    link,
    cache: new InMemoryCache(apolloCacheConfig),
  });
  return render(
    <ApolloProvider client={client}>
      <EnvGroupsPanel serviceId="srv-1" />
    </ApolloProvider>,
  );
}

const loserTitle = (winner: string) =>
  `Overridden by ${winner}, which was created later`;

function linkedSection() {
  return screen
    .getByRole("heading", { name: /Linked/, level: 4 })
    .closest("section")!;
}

beforeEach(() => {
  server = {
    linked: ["evg-z"],
    holdServer: false,
    failServerReads: 0,
    held: [],
    kind: {},
    started: { deployId: null, buildId: null },
    rolloutError: null,
    refuse: null,
  };
  router.state.location.pathname = "/services/srv-1/env";
  router.navigate.mockReset();
  vi.mocked(toast.success).mockReset();
  vi.mocked(toast.warning).mockReset();
});

describe("EnvGroupsPanel link order after a membership write (w4/322)", () => {
  it("claims no winner until the post-link Server read lands, then ranks the new link first", async () => {
    const user = userEvent.setup();
    renderPanel();
    await screen.findByRole("button", { name: /^Link / });

    server.holdServer = true;
    await user.click(screen.getByRole("button", { name: /^Link / }));
    // Membership is fresh (both linked) while the order read is held: the
    // stale cached order [Z] must not strike through A, the actual winner.
    await waitFor(() =>
      expect(within(linkedSection()).getAllByRole("link")).toHaveLength(2),
    );
    expect(
      document.querySelectorAll(`[title="${loserTitle("zeta")}"]`),
    ).toHaveLength(0);
    expect(document.querySelectorAll("s")).toHaveLength(0);
    expect(screen.getByRole("status")).toHaveTextContent(
      "Confirming which linked group wins",
    );

    await act(async () => {
      server.held.splice(0).forEach((respond) => respond());
    });
    await waitFor(() =>
      expect(
        document.querySelectorAll(`[title="${loserTitle("alpha")}"]`),
      ).toHaveLength(2),
    );
    const names = within(linkedSection())
      .getAllByRole("link")
      .map((node) => node.textContent?.trim());
    expect(names).toEqual(["alpha", "zeta"]);
    expect(screen.queryByText(/Confirming which linked group wins/)).toBeNull();
  });

  it("re-reads the order after an unlink and a relink", async () => {
    server.linked = ["evg-z", "evg-a"];
    const user = userEvent.setup();
    renderPanel();
    await waitFor(() =>
      expect(
        document.querySelectorAll(`[title="${loserTitle("alpha")}"]`),
      ).toHaveLength(2),
    );
    // The server now reports Z last, with the same two-group membership.
    await user.click(
      within(linkedSection()).getAllByRole("button", { name: /Unlink/ })[1],
    );
    // Unlink asks first (w4/m740); its face runs the preselected choice.
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: /: \w+$/,
      }),
    );
    await waitFor(() =>
      expect(within(linkedSection()).getAllByRole("link")).toHaveLength(1),
    );
    await user.click(screen.getByRole("button", { name: /^Link / }));
    await waitFor(() =>
      expect(
        document.querySelectorAll(`[title="${loserTitle("zeta")}"]`),
      ).toHaveLength(2),
    );
    expect(
      document.querySelectorAll(`[title="${loserTitle("alpha")}"]`),
    ).toHaveLength(0);
  });

  it("keeps the write but leaves precedence unclaimed with a retry when the order read fails", async () => {
    const user = userEvent.setup();
    renderPanel();
    await screen.findByRole("button", { name: /^Link / });

    server.failServerReads = 1;
    await user.click(screen.getByRole("button", { name: /^Link / }));
    await screen.findByText(/couldn't confirm which group wins/);
    // The same failed read also leaves the service's scope unknown, which the
    // panel already reports; one successful re-read clears both.
    const alert = screen
      .getByText(/couldn't confirm which group wins/)
      .closest("[role=alert]") as HTMLElement;
    expect(alert).toHaveTextContent("couldn't confirm which group wins");
    expect(within(linkedSection()).getAllByRole("link")).toHaveLength(2);
    expect(document.querySelectorAll("s")).toHaveLength(0);
    expect(server.linked).toEqual(["evg-z", "evg-a"]);

    await user.click(within(alert).getByRole("button", { name: /Try again/ }));
    await waitFor(() =>
      expect(
        document.querySelectorAll(`[title="${loserTitle("alpha")}"]`),
      ).toHaveLength(2),
    );
    expect(screen.queryByRole("alert")).toBeNull();
    // The retry re-read; it did not repeat the link.
    expect(server.linked).toEqual(["evg-z", "evg-a"]);
  });
});

// Render's Environment page names the kind of service in its toast and opens
// the deploy a link or unlink started, a cron job's only when it rebuilds
// (`JO` and `j` in its dashboard bundle, w4/773). Real panel, hooks and Apollo
// cache; the network answers what each choice started.
describe("EnvGroupsPanel after a deploying link or unlink (w4/773)", () => {
  const repoBacked = {
    repo: "https://github.com/acme/web",
    imagePath: "",
    runtime: "node",
    autoDeploy: true,
    autoDeployTrigger: "commit",
  };
  const deployPage = (base: string) => ({
    to: `${base}/$serviceId/deploys/$deployId`,
    params: { serviceId: "srv-1", deployId: "dep-1" },
  });

  it.each([
    {
      kind: "a web service's rebuild",
      service: { ...repoBacked, type: "web_service" },
      choice: "Link, rebuild, and deploy",
      toast: "Linked alpha to this web service.",
      to: deployPage("/services"),
    },
    {
      kind: "a private service's deploy",
      service: { type: "private_service" },
      choice: "Link and deploy",
      toast: "Linked alpha to this private service.",
      to: deployPage("/services"),
    },
    {
      kind: "a background worker's deploy",
      service: { ...repoBacked, type: "background_worker" },
      choice: "Link and deploy",
      toast: "Linked alpha to this background worker.",
      to: deployPage("/services"),
    },
    {
      kind: "a static site's deploy",
      service: { ...repoBacked, type: "static_site", publishPath: "dist" },
      choice: "Link and deploy",
      toast: "Linked alpha to this static site.",
      to: deployPage("/static"),
    },
    {
      kind: "a cron job's rebuild",
      service: { ...repoBacked, type: "cron_job", schedule: "0 * * * *" },
      choice: "Link, rebuild, and apply on next run",
      toast: "Linked alpha to this cron job.",
      to: deployPage("/services"),
    },
    {
      kind: "a cron job's apply on next run",
      service: { ...repoBacked, type: "cron_job", schedule: "0 * * * *" },
      choice: "Link and apply on next run",
      toast: "Linked alpha to this cron job.",
      to: null,
    },
    {
      kind: "a web service's Link only",
      service: { ...repoBacked, type: "web_service" },
      choice: "Link only",
      toast: "Linked alpha to this web service.",
      to: null,
    },
  ])("$kind", async ({ service, choice, toast: title, to }) => {
    server.kind = service;
    if (choice !== "Link only") server.started.deployId = "dep-1";
    const user = userEvent.setup();
    renderPanel();
    await user.click(
      await screen.findByRole("button", { name: "More ways to link alpha" }),
    );
    await user.click(screen.getByRole("menuitem", { name: choice }));

    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(title, expect.anything()),
    );
    if (to) {
      await waitFor(() => expect(router.navigate).toHaveBeenCalledWith(to));
    } else {
      expect(router.navigate).not.toHaveBeenCalled();
    }
  });

  it("opens the deploy an unlink started, and nothing once the owner has left", async () => {
    server.kind = { ...repoBacked, type: "web_service" };
    server.started.deployId = "dep-1";
    const user = userEvent.setup();
    renderPanel();
    await user.click(
      await screen.findByRole("button", { name: "Unlink zeta" }),
    );
    const dialog = screen.getByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", { name: "More ways to unlink zeta" }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Unlink and deploy" }),
    );
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Unlinked zeta from this web service.",
        { description: "Triggering a deploy." },
      ),
    );
    expect(router.navigate).toHaveBeenCalledWith(deployPage("/services"));

    // Left the page while the link was in flight: Render's isSamePath.
    router.navigate.mockReset();
    server.holdServer = true;
    await user.click(
      screen.getByRole("button", { name: "More ways to link alpha" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Link and deploy" }));
    router.state.location.pathname = "/services/srv-1/logs";
    await act(async () => {
      server.held.splice(0).forEach((respond) => respond());
    });
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Linked alpha to this web service.",
        expect.anything(),
      ),
    );
    expect(router.navigate).not.toHaveBeenCalled();
  });
});

describe("EnvGroupsPanel when a link or its deploy is refused (w4/777)", () => {
  const repoBacked = {
    type: "web_service",
    repo: "https://github.com/acme/web",
    imagePath: "",
    runtime: "node",
    autoDeploy: true,
    autoDeployTrigger: "commit",
  };
  const untilDismissed = { duration: Infinity, closeButton: true };
  const groupNames = (section: HTMLElement) =>
    within(section)
      .getAllByRole("link")
      .map((link) => link.textContent);

  it("warns that the deploy was not triggered and lists the link", async () => {
    server.kind = repoBacked;
    server.rolloutError = "workspace billing enforcement is active";
    const user = userEvent.setup();
    renderPanel();
    await user.click(
      await screen.findByRole("button", { name: "More ways to link alpha" }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Link, rebuild, and deploy" }),
    );

    await waitFor(() =>
      expect(toast.warning).toHaveBeenCalledWith(
        "Linked alpha to this web service.",
        {
          description:
            "We weren't able to trigger a deploy. Workspace billing enforcement is active",
          ...untilDismissed,
        },
      ),
    );
    await waitFor(() =>
      expect(groupNames(linkedSection())).toContain("alpha"),
    );
    expect(toast.success).not.toHaveBeenCalled();
    expect(router.navigate).not.toHaveBeenCalled();
  });

  it("warns that an unlink's deploy was not triggered and closes the dialog", async () => {
    server.kind = repoBacked;
    server.rolloutError = "workspace billing enforcement is active";
    const user = userEvent.setup();
    renderPanel();
    await user.click(
      await screen.findByRole("button", { name: "Unlink zeta" }),
    );
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "More ways to unlink zeta",
      }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Unlink, rebuild, and deploy" }),
    );

    await waitFor(() =>
      expect(toast.warning).toHaveBeenCalledWith(
        "Unlinked zeta from this web service.",
        {
          description:
            "We weren't able to trigger a deploy. Workspace billing enforcement is active",
          ...untilDismissed,
        },
      ),
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(router.navigate).not.toHaveBeenCalled();
  });

  it("warns that a refused link did not happen, and keeps the group available", async () => {
    server.kind = repoBacked;
    server.refuse = "a deploy is already starting";
    const user = userEvent.setup();
    renderPanel();
    await user.click(
      await screen.findByRole("button", { name: "More ways to link alpha" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Link and deploy" }));

    await waitFor(() =>
      expect(toast.warning).toHaveBeenCalledWith(
        "We weren't able to link alpha to web. Refresh and try again?",
        { description: "A deploy is already starting", ...untilDismissed },
      ),
    );
    expect(groupNames(linkedSection())).not.toContain("alpha");
    expect(toast.success).not.toHaveBeenCalled();
    expect(router.navigate).not.toHaveBeenCalled();
  });

  it("warns that a refused unlink did not happen, and closes the dialog as Render's does", async () => {
    server.kind = repoBacked;
    server.refuse = "a deploy is already starting";
    const user = userEvent.setup();
    renderPanel();
    await user.click(
      await screen.findByRole("button", { name: "Unlink zeta" }),
    );
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "More ways to unlink zeta",
      }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Unlink only" }));

    await waitFor(() =>
      expect(toast.warning).toHaveBeenCalledWith(
        "We weren't able to unlink zeta from web. Refresh and try again?",
        { description: "A deploy is already starting", ...untilDismissed },
      ),
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(groupNames(linkedSection())).toContain("zeta");
  });
});
