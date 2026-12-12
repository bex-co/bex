import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { codedGraphQLError } from "@/test/mocks/apollo";
import type { LinkedServicesQuery } from "@/graphql/definitions";
import type { BuildSourceView } from "@/features/build-sources/types";
import { ManualBuildDialog } from "../manual-build-menu";

// Render's Build a specific commit and Clear build cache & build (w2/m862):
// the commit a build builds, whether its cache is cleared, and the linked
// services it deploys to, as the one triggerBuild they send.

const NEWEST = "aa449532ec7b0f1d2e3c4b5a69788796a5b4c3d2";
const OLDER = "5cbf2d39423f0a1b2c3d4e5f60718293a4b5c6d7";

const api = vi.hoisted(() => ({
  commits: {
    data: undefined as unknown,
    error: undefined as Error | undefined,
  },
  commitVariables: null as Record<string, unknown> | null,
  mutate: vi.fn(),
  navigate: vi.fn(),
  refetchQueries: vi.fn(async (_options: { include: unknown[] }) => []),
}));

vi.mock("@apollo/client/react", () => ({
  useQuery: (
    doc: { definitions: Array<{ name?: { value?: string } }> },
    options: { variables: Record<string, unknown>; skip?: boolean },
  ) => {
    const name = doc.definitions[0]?.name?.value;
    const refetch = vi.fn(async () => ({}));
    if (name === "LinkedServices") {
      return { data: LINKED, loading: false, refetch };
    }
    if (name === "LinkedServiceRunningBuild") {
      return { data: { deploys: [] }, loading: false, refetch };
    }
    if (name === "artifactSourceRepoCommits") {
      api.commitVariables = options.variables;
      return { ...api.commits, loading: false, refetch };
    }
    if (name === "artifactSourceRepoCommit") {
      return { data: undefined, loading: false, refetch };
    }
    throw new Error(`unexpected query ${name}`);
  },
  useMutation: () => [api.mutate],
  useApolloClient: () => ({ refetchQueries: api.refetchQueries }),
}));
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => api.navigate,
}));

const SOURCE: BuildSourceView = {
  id: "bds-1",
  name: "shared-api",
  ownerId: "tea-1",
  projectId: null,
  kind: "git",
  dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
  git: {
    repoUrl: "https://github.com/acme/mono",
    branch: "main",
    runtime: "node",
    buildCommand: "npm ci",
    rootDir: null,
    dockerfilePath: null,
    dockerContext: null,
    registryCredentialId: null,
    buildFilter: null,
  },
  image: null,
  serviceLinks: [
    { id: "srv-web", name: "web" },
    { id: "srv-api", name: "api" },
  ],
  latestBuild: null,
  createdAt: "2026-12-01T00:00:00Z",
  updatedAt: "2026-12-01T00:00:00Z",
  cursor: "bds-1",
};

function linkedService(id: string, name: string) {
  return {
    __typename: "Service" as const,
    id,
    name,
    displayName: null,
    type: "web_service",
    plan: "starter",
    phase: "Running",
    suspended: "not_suspended",
    suspenders: [],
    autoDeploy: true,
    autoDeployTrigger: "commit",
  };
}

const LINKED: LinkedServicesQuery = {
  buildSource: {
    __typename: "BuildSource",
    id: "bds-1",
    name: "shared-api",
    serviceLinks: SOURCE.serviceLinks.map((link) => ({
      __typename: "BuildSourceServiceLink",
      ...link,
    })),
  },
  builds: [],
  services: [linkedService("srv-web", "web"), linkedService("srv-api", "api")],
};

function commit(id: string, message: string) {
  return {
    __typename: "GitCommit",
    id,
    shortId: id.slice(0, 7),
    message,
    url: `https://github.com/acme/mono/commit/${id}`,
    createdAt: "2026-12-07T09:30:00Z",
  };
}

function started(deploys: Array<[string, string]>) {
  return {
    data: {
      triggerBuild: {
        __typename: "Build",
        id: "bld-9",
        buildSourceId: "bds-1",
        cursor: "dep-9",
        createdAt: "2026-12-08T00:00:00Z",
        updatedAt: "2026-12-08T00:00:00Z",
        buildRun: { id: "dep-9", status: "created", commitId: OLDER },
        image: null,
        deploys: deploys.map(([serviceId, deployId]) => ({
          serviceId,
          deployId,
        })),
        skippedServices: [],
      },
    },
  };
}

const onClose = vi.fn();

function renderDialog(kind: "commit" | "clearCache") {
  return render(
    <ManualBuildDialog
      kind={kind}
      buildSource={SOURCE}
      branch="main"
      onClose={onClose}
    />,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  api.commits = {
    data: {
      buildSource: {
        id: "bds-1",
        repoCommits: [commit(NEWEST, "Newest"), commit(OLDER, "Older fix")],
      },
    },
    error: undefined,
  };
  api.commitVariables = null;
});

describe("Build a specific commit", () => {
  it("picks a commit from the source's branch, then builds it for the services chosen", async () => {
    const user = userEvent.setup();
    api.mutate.mockResolvedValue(started([["srv-api", "dep-api"]]));
    renderDialog("commit");

    expect(
      screen.getByRole("dialog", { name: "Build a specific commit" }),
    ).toHaveAccessibleDescription(
      "Choose a commit from any branch. Then choose the linked services to deploy it to.",
    );
    expect(api.commitVariables).toEqual({
      id: "bds-1",
      branch: "main",
      num: 10,
    });
    const next = screen.getByRole("button", { name: "Next" });
    expect(next).toBeDisabled();

    await user.click(screen.getByRole("radio", { name: /5cbf2d3/ }));
    await user.click(
      screen.getByRole("checkbox", { name: "Clear build cache" }),
    );
    await user.click(next);

    // The services step names the commit and starts with nothing selected:
    // the build may start alone.
    expect(
      screen.getByRole("dialog", { name: "Build a specific commit" }),
    ).toHaveAccessibleDescription(
      "bex builds commit 5cbf2d3 of shared-api once, then deploys it to each service you select.",
    );
    expect(
      screen.getByRole("checkbox", { name: "Deploy to api" }),
    ).not.toBeChecked();
    expect(screen.getByRole("button", { name: "Build commit" })).toBeEnabled();

    await user.click(screen.getByRole("checkbox", { name: "Deploy to api" }));
    await user.click(
      screen.getByRole("button", { name: "Build and deploy to 1 service" }),
    );

    expect(api.mutate).toHaveBeenCalledWith({
      variables: {
        buildSourceId: "bds-1",
        commitId: OLDER,
        clearCache: "clear",
        deploy: { serviceScope: "custom", serviceIds: ["srv-api"] },
      },
    });
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(api.navigate).toHaveBeenCalledWith({
      to: "/build-sources/$buildSourceId/builds/$buildId",
      params: { buildSourceId: "bds-1", buildId: "bld-9" },
    });
  });

  it("goes Back to the commit it chose, and builds it for no service", async () => {
    const user = userEvent.setup();
    api.mutate.mockResolvedValue(started([]));
    renderDialog("commit");

    await user.click(screen.getByRole("radio", { name: /5cbf2d3/ }));
    await user.click(screen.getByRole("button", { name: "Next" }));
    await user.click(screen.getByRole("button", { name: "Back" }));
    expect(screen.getByRole("radio", { name: /5cbf2d3/ })).toBeChecked();
    expect(
      screen.getByRole("checkbox", { name: "Clear build cache" }),
    ).not.toBeChecked();

    await user.click(screen.getByRole("button", { name: "Next" }));
    await user.click(screen.getByRole("button", { name: "Build commit" }));
    expect(api.mutate).toHaveBeenCalledWith({
      variables: {
        buildSourceId: "bds-1",
        commitId: OLDER,
        clearCache: "do_not_clear",
        deploy: { serviceScope: "none" },
      },
    });
    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });

  it("keeps a typed SHA for a repository whose commits bex cannot list", async () => {
    const user = userEvent.setup();
    api.commits = {
      data: undefined,
      error: codedGraphQLError("REPO_COMMITS_UNLISTABLE"),
    };
    renderDialog("commit");

    const next = screen.getByRole("button", { name: "Next" });
    await user.type(screen.getByRole("textbox"), "d832d0d");
    expect(next).toBeEnabled();
    await user.click(next);
    expect(
      screen.getByRole("dialog", { name: "Build a specific commit" }),
    ).toHaveAccessibleDescription(
      "bex builds commit d832d0d of shared-api once, then deploys it to each service you select.",
    );
  });
});

describe("Clear build cache & build", () => {
  it("opens on the linked services and builds the latest commit without the cache", async () => {
    const user = userEvent.setup();
    api.mutate.mockResolvedValue(started([]));
    renderDialog("clearCache");

    expect(
      screen.getByRole("dialog", { name: "Clear build cache & build" }),
    ).toHaveAccessibleDescription(
      "bex clears the build cache, builds the latest commit of shared-api once, then deploys it to each service you select.",
    );
    expect(screen.queryByRole("button", { name: "Back" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Build" }));
    expect(api.mutate).toHaveBeenCalledWith({
      variables: {
        buildSourceId: "bds-1",
        clearCache: "clear",
        deploy: { serviceScope: "none" },
      },
    });
    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });
});
