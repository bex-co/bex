import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { renderHook } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import {
  AutoscalingConfigDocument,
  DeploysDocument,
  ServerDocument,
  ServicesDocument,
} from "@/graphql/definitions";
import { latestDeployVariables } from "@/features/deploys/lib/deploy-notices";
import { WorkspaceContext } from "@/features/workspaces/context/context";
import type { WorkspaceContextValue } from "@/features/workspaces/context/context";
import {
  useCachedFreeMetricsCard,
  useCachedFreeSpinDown,
  useCachedLatestDeploy,
  useCachedRunsInstances,
  useCachedServiceName,
  useCachedServiceShellAccess,
  useCachedUpgradeDialog,
  useCachedServiceSource,
  useCachedServiceType,
} from "@/features/services/hooks/use-cached-service-type";

const WORKSPACE = "tea-1";

function setup<T>(
  seed: (cache: InMemoryCache) => void,
  hook: (id: string) => T,
  plan?: string,
) {
  const cache = new InMemoryCache();
  seed(cache);
  const client = new ApolloClient({ cache, link: ApolloLink.empty() });
  const workspace = {
    currentWorkspaceId: WORKSPACE,
    currentWorkspace: plan ? { id: WORKSPACE, plan } : null,
  } as WorkspaceContextValue;
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>
      <WorkspaceContext.Provider value={workspace}>
        {children}
      </WorkspaceContext.Provider>
    </ApolloProvider>
  );
  return (id: string) => renderHook(() => hook(id), { wrapper }).result.current;
}

// Partial writes, as a backend omitting an unrelated field would leave them:
// only `type` decides the skeleton, so the read must not need the rest.
function writeServer(cache: InMemoryCache, id: string, type: string) {
  cache.writeQuery({
    query: ServerDocument,
    variables: { id },
    data: { server: { __typename: "Service", id, type } } as never,
  });
}

function writeServices(
  cache: InMemoryCache,
  services: Array<Record<string, unknown>>,
) {
  cache.writeQuery({
    query: ServicesDocument,
    variables: { ownerId: WORKSPACE },
    data: {
      services: services.map((service) => ({
        __typename: "Service",
        ...service,
      })),
    } as never,
  });
}

describe("useCachedServiceType (w4/m196)", () => {
  it("reads the type from the service's own cached server read", () => {
    const read = setup(
      (cache) => writeServer(cache, "srv-a", "cron_job"),
      useCachedServiceType,
    );
    expect(read("srv-a")).toBe("cron_job");
  });

  it("falls back to the cached workspace services list", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [{ id: "srv-w", type: "background_worker" }]),
      useCachedServiceType,
    );
    expect(read("srv-w")).toBe("background_worker");
  });

  it("stays undecided (null) when nothing cached knows the service", () => {
    const read = setup(
      (cache) => writeServer(cache, "srv-a", "web_service"),
      useCachedServiceType,
    );
    expect(read("srv-other")).toBeNull();
  });
});

// w3/m555: the header's loading frame lays the name out invisibly, so its
// first row wraps where the ready one does.
describe("useCachedServiceName (w3/m555)", () => {
  it("reads the name from the cached services list, else null", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          { id: "srv-a", type: "cron_job", name: "nightly" },
        ]),
      useCachedServiceName,
    );
    expect(read("srv-a")).toBe("nightly");
    expect(read("srv-other")).toBeNull();
  });

  // w3/119: the sidebar and breadcrumb show it while the read loads, so it is
  // the name the ready view shows (toServiceView), a rename's display name.
  it("reads a renamed service's display name, as the ready page shows it", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          { id: "srv-a", type: "web_service", name: "block-eden-mono" },
          {
            id: "srv-b",
            type: "web_service",
            name: "block-eden-mono",
            displayName: "eden-dash-v3",
          },
          {
            id: "srv-c",
            type: "web_service",
            name: "plain",
            displayName: "  ",
          },
        ]),
      useCachedServiceName,
    );
    expect(read("srv-a")).toBe("block-eden-mono");
    expect(read("srv-b")).toBe("eden-dash-v3");
    expect(read("srv-c")).toBe("  "); // any name is kept as typed (w6/465)
  });
});

// w3/094: the header's loading frame draws a repository item only where the
// ready header will. bex-api answers `repo` as "" for an image-backed service.
describe("useCachedServiceSource (w3/094)", () => {
  it("reads an image-backed service's missing repository from the list", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          {
            id: "srv-img",
            type: "web_service",
            repo: "",
            registryCredentialId: null,
          },
          {
            id: "srv-git",
            type: "web_service",
            repo: "https://github.com/acme/app",
            registryCredentialId: null,
          },
        ]),
      useCachedServiceSource,
    );
    expect(read("srv-img")).toEqual({
      repository: false,
      registryCredential: false,
      cron: false,
      suspendedNotice: null,
      autoDeployDisabledReason: null,
      sleeping: false,
      type: "web_service",
      id: "srv-img",
      repo: null,
      branch: null,
      url: null,
    });
    expect(read("srv-git")).toEqual({
      repository: true,
      registryCredential: false,
      cron: false,
      suspendedNotice: null,
      autoDeployDisabledReason: null,
      sleeping: false,
      type: "web_service",
      id: "srv-git",
      repo: "https://github.com/acme/app",
      branch: null,
      url: null,
    });
  });

  // w3/m555: a cron job's header frame has its own action and facts. w3/107,
  // w3/125: a suspended service's of any type has none and the notice for
  // who suspended it, and for a billing suspension which allowance ran out,
  // which the list now says too.
  it("says which services are cron jobs and which are suspended, by whom", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          {
            id: "srv-run",
            type: "cron_job",
            repo: "",
            suspended: "not_suspended",
            suspenders: [],
          },
          {
            id: "srv-off",
            type: "cron_job",
            repo: "",
            suspended: "suspended",
            suspenders: ["user"],
          },
          {
            id: "srv-crash",
            type: "web_service",
            repo: "",
            suspended: "suspended",
            suspenders: ["stuck_crashlooping"],
          },
          {
            id: "srv-billing",
            type: "static_site",
            repo: "",
            suspended: "suspended",
            suspenders: ["billing"],
          },
          {
            id: "srv-free",
            type: "web_service",
            repo: "",
            suspended: "suspended",
            suspenders: ["billing"],
            billingSuspension: "free_tier_usage_exceeded",
          },
          {
            id: "srv-bandwidth",
            type: "background_worker",
            repo: "",
            suspended: "suspended",
            suspenders: ["billing"],
            billingSuspension: "monthly_quota_exceeded",
          },
        ]),
      useCachedServiceSource,
    );
    expect(read("srv-run")).toMatchObject({
      cron: true,
      suspendedNotice: null,
    });
    expect(read("srv-off")).toMatchObject({
      cron: true,
      suspendedNotice: "manual",
    });
    expect(read("srv-crash")).toMatchObject({
      cron: false,
      suspendedNotice: "crashLoop",
      type: "web_service",
    });
    expect(read("srv-billing")).toMatchObject({
      suspendedNotice: "byPlatform",
    });
    expect(read("srv-free")).toMatchObject({ suspendedNotice: "freeUsage" });
    expect(read("srv-bandwidth")).toMatchObject({
      suspendedNotice: "bandwidth",
    });
  });

  // w3/m643: the frame's title is the ready notice's, which names the
  // current workspace's plan for an owner's suspension.
  it.each([
    ["hobby", "byYou"],
    ["pro", "manual"],
  ])("titles an owner's suspension on %s as %s", (plan, key) => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          {
            id: "srv-off",
            type: "web_service",
            repo: "",
            suspended: "suspended",
            suspenders: ["user"],
          },
        ]),
      useCachedServiceSource,
      plan,
    );
    expect(read("srv-off")).toMatchObject({ suspendedNotice: key });
  });

  it("says an image pulled with a registry credential names it", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          {
            id: "srv-img",
            type: "web_service",
            repo: null,
            registryCredentialId: "rgc-private",
          },
        ]),
      useCachedServiceSource,
    );
    expect(read("srv-img")).toEqual({
      repository: false,
      registryCredential: true,
      cron: false,
      suspendedNotice: null,
      autoDeployDisabledReason: null,
      sleeping: false,
      type: "web_service",
      id: "srv-img",
      repo: null,
      branch: null,
      url: null,
    });
  });

  it("prefers the service's own cached read", () => {
    const read = setup((cache) => {
      cache.writeQuery({
        query: ServerDocument,
        variables: { id: "srv-a" },
        data: {
          server: {
            __typename: "Service",
            id: "srv-a",
            repo: "https://github.com/acme/app",
            registryCredentialId: "rgc-docker",
          },
        } as never,
      });
    }, useCachedServiceSource);
    expect(read("srv-a")).toEqual({
      repository: true,
      registryCredential: true,
      cron: false,
      suspendedNotice: null,
      autoDeployDisabledReason: null,
      sleeping: false,
      type: null,
      id: "srv-a",
      repo: "https://github.com/acme/app",
      branch: null,
      url: null,
    });
  });

  it("reads autoDeployDisabledReason for active non-cron services only (w35/m1083)", () => {
    const read = setup((cache) => {
      for (const server of [
        {
          __typename: "Service",
          id: "srv-rb",
          type: "web_service",
          repo: "https://github.com/acme/app",
          autoDeploy: false,
          autoDeployDisabledReason: "rollback",
          suspended: "not_suspended",
        },
        {
          __typename: "Service",
          id: "srv-susp",
          type: "web_service",
          repo: "https://github.com/acme/app",
          autoDeploy: false,
          autoDeployDisabledReason: "rollback",
          suspended: "suspended",
        },
        {
          __typename: "Service",
          id: "srv-cron",
          type: "cron_job",
          repo: "https://github.com/acme/app",
          autoDeploy: false,
          autoDeployDisabledReason: "rollback",
          suspended: "not_suspended",
        },
      ]) {
        cache.writeQuery({
          query: ServerDocument,
          variables: { id: server.id },
          data: { server } as never,
        });
      }
    }, useCachedServiceSource);
    expect(read("srv-rb")?.autoDeployDisabledReason).toBe("rollback");
    expect(read("srv-susp")?.autoDeployDisabledReason).toBeNull();
    expect(read("srv-cron")?.autoDeployDisabledReason).toBeNull();
  });

  // w3/112: the frame lays the row's items out in their own words, so it
  // wraps where the ready row does; the list carries the branch for it.
  it("reads the id, repository, branch and URL the row will show", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          {
            id: "srv-web",
            type: "web_service",
            repo: "https://github.com/acme/app",
            branch: "main",
            url: "https://app.onbex.co",
            registryCredentialId: null,
          },
        ]),
      useCachedServiceSource,
    );
    expect(read("srv-web")).toMatchObject({
      repository: true,
      id: "srv-web",
      repo: "https://github.com/acme/app",
      branch: "main",
      url: "https://app.onbex.co",
    });
  });

  // w1/205: a sleeping Free web service's header has Render's sleeping line
  // under its facts, and its frame reserves it from the list's phase, type,
  // plan and suspension. A paid service parked at zero or a suspended one
  // has no line.
  it("says which services are asleep", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          {
            id: "srv-asleep",
            type: "web_service",
            plan: "free",
            phase: "Hibernated",
            suspended: "not_suspended",
            repo: "",
          },
          {
            id: "srv-awake",
            type: "web_service",
            plan: "free",
            phase: "Running",
            suspended: "not_suspended",
            repo: "",
          },
          {
            id: "srv-paid",
            type: "web_service",
            plan: "starter",
            phase: "Hibernated",
            suspended: "not_suspended",
            repo: "",
          },
          {
            id: "srv-suspended",
            type: "web_service",
            plan: "free",
            phase: "Hibernated",
            suspended: "suspended",
            suspenders: ["user"],
            repo: "",
          },
        ]),
      useCachedServiceSource,
    );
    expect(read("srv-asleep")).toMatchObject({ sleeping: true });
    expect(read("srv-awake")).toMatchObject({ sleeping: false });
    expect(read("srv-paid")).toMatchObject({ sleeping: false });
    expect(read("srv-suspended")).toMatchObject({ sleeping: false });
  });

  it("stays undecided until a cached read has answered repo", () => {
    const read = setup((cache) => {
      // The type alone, as a list from before w3/094 wrote it.
      writeServer(cache, "srv-a", "web_service");
      writeServices(cache, [{ id: "srv-b", type: "web_service" }]);
    }, useCachedServiceSource);
    expect(read("srv-a")).toBeNull();
    expect(read("srv-b")).toBeNull();
    expect(read("srv-other")).toBeNull();
  });
});

// w3/124: the Metrics frame draws the instance filter the Application card
// shows while the service runs instances, and the Shell frame draws the
// cards the Shell page will.
describe("useCachedRunsInstances (w3/124)", () => {
  it("says which listed services run instances now", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          { id: "srv-run", suspended: "not_suspended", phase: "Running" },
          { id: "srv-sus", suspended: "suspended", phase: "Running" },
          { id: "srv-zzz", suspended: "not_suspended", phase: "Hibernated" },
        ]),
      useCachedRunsInstances,
    );
    expect(read("srv-run")).toBe(true);
    expect(read("srv-sus")).toBe(false);
    expect(read("srv-zzz")).toBe(false);
    expect(read("srv-other")).toBeNull();
  });

  it("stays undecided until a cached read has answered its phase", () => {
    const read = setup(
      (cache) => writeServer(cache, "srv-a", "web_service"),
      useCachedRunsInstances,
    );
    expect(read("srv-a")).toBeNull();
  });
});

describe("useCachedServiceShellAccess (w3/124)", () => {
  it("reads the service's own SSH address when its read is cached", () => {
    const read = setup((cache) => {
      for (const [id, sshAddress] of [
        ["srv-ssh", "srv-ssh@ssh.oregon.bex.co"],
        ["srv-none", null],
      ] as const) {
        cache.writeQuery({
          query: ServerDocument,
          variables: { id },
          data: {
            server: {
              __typename: "Service",
              id,
              type: "web_service",
              plan: "starter",
              suspended: "not_suspended",
              sshAddress,
            },
          } as never,
        });
      }
    }, useCachedServiceShellAccess);
    expect(read("srv-ssh")).toEqual({ eligible: true });
    expect(read("srv-none")).toEqual({
      eligible: false,
      upgrade: false,
      remedy: { reason: "services.sshUnavailableHint", action: null },
    });
  });

  it("predicts the address from the list's type, plan and suspension", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          {
            id: "srv-paid",
            type: "background_worker",
            plan: "starter",
            suspended: "not_suspended",
          },
          {
            id: "srv-free",
            type: "web_service",
            plan: "free",
            suspended: "not_suspended",
          },
          {
            id: "srv-new",
            type: "web_service",
            plan: "starter",
            suspended: "not_suspended",
            revision: "",
          },
        ]),
      useCachedServiceShellAccess,
    );
    expect(read("srv-paid")).toEqual({ eligible: true });
    // No release has gone live: the Web Shell, refused (w1/201).
    expect(read("srv-new")).toEqual({ eligible: true, unreleased: true });
    // A Free service's Shell is Render's upgrade dialog (w1/m693).
    expect(read("srv-free")).toEqual({ eligible: false, upgrade: true });
    expect(read("srv-other")).toBeNull();
  });
});

describe("useCachedUpgradeDialog (w1/m693)", () => {
  it("reads the list's type and plan, and is false until they are known", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          { id: "srv-free", type: "web_service", plan: "free" },
          { id: "srv-paid", type: "web_service", plan: "starter" },
          { id: "srv-cron", type: "cron_job", plan: "free" },
        ]),
      useCachedUpgradeDialog,
    );
    expect(read("srv-free")).toBe(true);
    expect(read("srv-paid")).toBe(false);
    expect(read("srv-cron")).toBe(false);
    expect(read("srv-other")).toBe(false);
  });
});

describe("useCachedFreeSpinDown (w4/m727)", () => {
  it("reads the list's type, plan and suspension", () => {
    const read = setup(
      (cache) =>
        writeServices(cache, [
          {
            id: "srv-free",
            type: "web_service",
            plan: "free",
            suspended: "not_suspended",
          },
          {
            id: "srv-paid",
            type: "web_service",
            plan: "starter",
            suspended: "not_suspended",
          },
          {
            id: "srv-held",
            type: "web_service",
            plan: "free",
            suspended: "suspended",
          },
          {
            id: "srv-site",
            type: "static_site",
            plan: "free",
            suspended: "not_suspended",
          },
        ]),
      useCachedFreeSpinDown,
    );
    expect(read("srv-free")).toBe(true);
    expect(read("srv-paid")).toBe(false);
    expect(read("srv-held")).toBe(false);
    expect(read("srv-site")).toBe(false);
  });

  it("draws no notice while nothing cached knows the service", () => {
    const read = setup(() => {}, useCachedFreeSpinDown);
    expect(read("srv-unknown")).toBe(false);
  });
});

// w4/m728: the Metrics frame draws the Free upgrade card when the cached
// service is on Free, suspended or not, and never for a static site.
describe("useCachedFreeMetricsCard (w4/m728)", () => {
  it("reads the type and plan from the list or the service's own read", () => {
    const read = setup((cache) => {
      writeServices(cache, [
        {
          id: "srv-free",
          type: "web_service",
          plan: "free",
          suspended: "suspended",
        },
        { id: "srv-paid", type: "web_service", plan: "starter" },
        { id: "srv-site", type: "static_site", plan: "free" },
      ]);
      writeServer(cache, "srv-own", "web_service");
    }, useCachedFreeMetricsCard);
    expect(read("srv-free")).toBe(true);
    expect(read("srv-paid")).toBe(false);
    expect(read("srv-site")).toBe(false);
    // Its own read names no plan yet: undecided, so no card.
    expect(read("srv-own")).toBe(false);
    expect(read("srv-unknown")).toBe(false);
  });
});

// w1/168: the service header's frame lays its latest deploy out from the
// cache, and holds the deploy's Instances fact where the ready header opens
// with it: the newest deploy is one Render's most-recent-deploy bar shows,
// for a service that scales out.
describe("useCachedLatestDeploy (w1/168)", () => {
  function writeLatest(cache: InMemoryCache, id: string, status: string) {
    cache.writeQuery({
      query: DeploysDocument,
      variables: latestDeployVariables(id),
      data: {
        deploys: [{ __typename: "Deploy", id: `dep-${id}`, status }],
      } as never,
    });
  }
  function writeAutoscaling(cache: InMemoryCache, id: string) {
    cache.writeQuery({
      query: AutoscalingConfigDocument,
      variables: { id },
      data: {
        autoscalingConfig: {
          __typename: "Autoscaling",
          enabled: true,
          minInstances: 2,
        },
      } as never,
    });
  }

  it("counts instances for a scaled-out service whose newest deploy is rolling or failed", () => {
    const read = setup((cache) => {
      writeServices(cache, [
        { id: "srv-two", type: "web_service", replicas: 2 },
        { id: "srv-failed", type: "background_worker", replicas: 3 },
        { id: "srv-auto", type: "private_service", replicas: 1 },
      ]);
      writeLatest(cache, "srv-two", "update_in_progress");
      writeLatest(cache, "srv-failed", "build_failed");
      writeLatest(cache, "srv-auto", "queued");
      writeAutoscaling(cache, "srv-auto");
    }, useCachedLatestDeploy);
    expect(read("srv-two")).toEqual({
      status: "update_in_progress",
      instances: true,
    });
    expect(read("srv-failed")).toEqual({
      status: "build_failed",
      instances: true,
    });
    expect(read("srv-auto")).toEqual({ status: "queued", instances: true });
  });

  it("counts none where the ready header opens without the fact", () => {
    const read = setup((cache) => {
      writeServices(cache, [
        { id: "srv-live", type: "web_service", replicas: 2 },
        { id: "srv-one", type: "web_service", replicas: 1 },
        { id: "srv-static", type: "static_site", replicas: 2 },
        { id: "srv-unread", type: "web_service", replicas: 2 },
      ]);
      writeLatest(cache, "srv-live", "live");
      writeLatest(cache, "srv-one", "update_in_progress");
      writeLatest(cache, "srv-static", "update_in_progress");
    }, useCachedLatestDeploy);
    expect(read("srv-live")).toEqual({ status: "live", instances: false });
    expect(read("srv-one")).toEqual({
      status: "update_in_progress",
      instances: false,
    });
    expect(read("srv-static")).toEqual({
      status: "update_in_progress",
      instances: false,
    });
    // No cached newest deploy: the frame keeps its bar.
    expect(read("srv-unread")).toBeNull();
    expect(read("srv-unknown")).toBeNull();
  });
});
