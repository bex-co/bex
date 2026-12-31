import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { RepoView } from "@/features/services/hooks/use-repos";
import type { ServiceType } from "@/features/services/lib/create-context";
import type { GitRuntime } from "@/features/services/lib/runtime";

const instanceTypesState: {
  instanceTypes: { id: string; name: string; available: boolean }[];
} = {
  instanceTypes: [],
};
vi.mock("@/features/services/hooks/use-instance-types", () => ({
  useInstanceTypes: () => instanceTypesState,
}));

const buildSourcesMock: {
  sources: Array<{
    id: string;
    name: string;
    source: string;
    kind: "git" | "image";
    branch?: string | null;
    region?: string | null;
    nativeRuntime: "node" | "python" | null;
  }>;
  loading: boolean;
  error: Error | undefined;
} = {
  sources: [],
  loading: false,
  error: undefined,
};
vi.mock(
  "@/features/services/hooks/use-build-sources",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/services/hooks/use-build-sources")
    >()),
    useBuildSources: () => buildSourcesMock,
  }),
);

vi.mock("@/features/services/hooks/use-service-name-draft", () => ({
  useServiceNameDraft: () => ({
    name: "service",
    nameValid: true,
    nameTaken: false,
    nameSuggestion: null,
    checkingName: false,
    editName: vi.fn(),
    acceptSuggestion: vi.fn(),
  }),
}));

vi.mock("@/features/services/hooks/use-image-check", async () => ({
  useImageCheck: (await import("@/test/image-check")).fakeUseImageCheck,
}));

let detectionFailure = false;
vi.mock("@/features/services/hooks/use-repo-runtime-detection", () => ({
  useRepoRuntimeDetection: ({
    repo,
    rootDir,
  }: {
    repo: string | null;
    rootDir: string;
  }) => {
    if (!repo || detectionFailure || rootDir === "unknown") {
      return { runtime: null, answer: null };
    }
    const runtime: GitRuntime = rootDir === "services/python" ? "python" : "go";
    return { runtime, answer: null };
  },
}));

const envGroupsMock: {
  groups: Array<{ id: string; name: string; environmentId: string | null }>;
  loading: boolean;
  error: Error | undefined;
} = { groups: [], loading: false, error: undefined };
vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroups: () => ({ ...envGroupsMock, refetch: vi.fn() }),
}));

import { useNewServiceForm } from "@/features/services/hooks/use-new-service-form";
import { buildCreateServiceInput } from "@/features/services/lib/create-service-input";

const REPO: RepoView = {
  id: 1,
  fullName: "acme/mono",
  private: false,
  defaultBranch: "main",
  htmlUrl: "https://github.com/acme/mono",
  cloneUrl: "https://github.com/acme/mono.git",
  accountLogin: "acme",
};

describe("useNewServiceForm runtime detection", () => {
  beforeEach(() => {
    detectionFailure = false;
    instanceTypesState.instanceTypes = [];
  });

  it("auto-selects on repo pick and re-infers when Root Directory changes", async () => {
    const { result } = renderHook(() => useNewServiceForm({}));

    act(() => result.current.setSource({ selectedRepo: REPO }));
    await waitFor(() => expect(result.current.form.runtime).toBe("go"));
    expect(result.current.form.buildCommand).toBe("go build -o app .");
    expect(result.current.form.startCommand).toBe("./app");

    act(() => result.current.setRootDir("services/python"));
    await waitFor(() => expect(result.current.form.runtime).toBe("python"));
    expect(result.current.form.buildCommand).toBe(
      "pip install -r requirements.txt",
    );
  });

  it("never clobbers an explicit runtime choice with a later result", async () => {
    const { result } = renderHook(() => useNewServiceForm({}));
    act(() => result.current.setSource({ selectedRepo: REPO }));
    await waitFor(() => expect(result.current.form.runtime).toBe("go"));

    act(() => result.current.build.setRuntime("ruby"));
    act(() => result.current.setRootDir("services/python"));
    await waitFor(() =>
      expect(result.current.form.rootDir).toBe("services/python"),
    );
    expect(result.current.form.runtime).toBe("ruby");
    expect(result.current.form.buildCommand).toBe("bundle install");
  });

  it.each([
    ["build command", "setBuildCommand", "make custom", "buildCommand"],
    ["start command", "setStartCommand", "./custom", "startCommand"],
  ] as const)(
    "never clobbers an explicit %s with a later result",
    async (_label, setter, customValue, field) => {
      const { result } = renderHook(() => useNewServiceForm({}));
      act(() => result.current.setSource({ selectedRepo: REPO }));
      await waitFor(() => expect(result.current.form.runtime).toBe("go"));

      act(() => result.current.build[setter](customValue));
      act(() => result.current.setRootDir("services/python"));
      await waitFor(() =>
        expect(result.current.form.rootDir).toBe("services/python"),
      );
      expect(result.current.form.runtime).toBe("go");
      expect(result.current.form[field]).toBe(customValue);
    },
  );

  it("moves an image-tab selection back to GitHub when Static Site is chosen", () => {
    const { result } = renderHook(() => useNewServiceForm({}));
    act(() => result.current.setTab("image"));
    expect(result.current.form.tab).toBe("image");

    // A static site has no image source (ADR029) — the type switch resets the
    // tab exactly as a manual tab switch would.
    act(() => result.current.setServiceType("static_site"));
    expect(result.current.form.serviceType).toBe("static_site");
    expect(result.current.form.tab).toBe("github");
    expect(result.current.form.selectedRepo).toBeNull();

    // Image-valid types keep whatever tab is selected.
    act(() => result.current.setTab("image"));
    act(() => result.current.setServiceType("background_worker"));
    expect(result.current.form.tab).toBe("image");
  });

  it("leaves the current selection untouched when detection fails", async () => {
    const { result, rerender } = renderHook(() => useNewServiceForm({}));
    act(() => result.current.setSource({ selectedRepo: REPO }));
    await waitFor(() => expect(result.current.form.runtime).toBe("go"));

    detectionFailure = true;
    act(() => result.current.setRootDir("unknown"));
    rerender();
    expect(result.current.form.runtime).toBe("go");
    expect(result.current.form.buildCommand).toBe("go build -o app .");
  });
});

// w3-routine/332: only Branch and Root Directory followed the repository, so
// the next one was built with the last one's paths and commands.
describe("useNewServiceForm for another repository", () => {
  const OTHER: RepoView = {
    ...REPO,
    id: 2,
    fullName: "acme/other",
    htmlUrl: "https://github.com/acme/other",
    cloneUrl: "https://github.com/acme/other.git",
  };
  beforeEach(() => {
    detectionFailure = false;
    instanceTypesState.instanceTypes = [
      { id: "free", name: "Free", available: true },
      { id: "starter", name: "Starter", available: true },
    ];
    envGroupsMock.groups = [
      { id: "evg-shared", name: "shared", environmentId: null },
    ];
  });

  const renderPicked = (selectedRepo: RepoView) => {
    const view = renderHook(() => useNewServiceForm({ projectId: "prj-link" }));
    act(() => view.result.current.setSource({ selectedRepo }));
    return view.result;
  };

  it("starts every setting afresh, and keeps them all for the same one", () => {
    const result = renderPicked(REPO);
    const settings: Parameters<typeof result.current.set>[0] = {
      imageCommand: "serve",
      buildSourceStartCommand: "serve",
      buildSourceDockerCommand: "serve",
      registryCredentialId: "rgc-1",
      dockerContext: "old",
      planOverride: "starter",
      autoDeploy: false,
      schedule: "0 1 * * *",
      command: "old-job",
      publishPath: "old/dist",
      staticBuildCommand: "old-build",
      buildFilterPaths: ["old/**"],
      buildFilterIgnored: ["*.md"],
      healthCheckPath: "/old",
      preDeployCommand: "migrate",
      disk: { mountPath: "/old", sizeGB: 10 },
      envGroups: ["evg-shared"],
      envVars: [{ key: "OLD", value: "1" }],
      secretFiles: [{ name: "old", content: "1" }],
      projectId: "prj-typed",
      environmentId: "env-typed",
    };
    act(() => result.current.set(settings));
    act(() => result.current.build.setRuntime("docker"));
    act(() => result.current.build.setDockerfilePath("old/Dockerfile"));
    act(() => result.current.build.setStartCommand("old-command"));
    act(() => result.current.setSource({ selectedRepo: { ...REPO } }));
    expect(result.current.form).toMatchObject({
      ...settings,
      plan: "starter",
      runtime: "docker",
      dockerfilePath: "old/Dockerfile",
      startCommand: "old-command",
    });

    act(() => result.current.setSource({ selectedRepo: OTHER }));
    expect(result.current.form).toEqual(renderPicked(OTHER).current.form);
    expect(result.current.form).toMatchObject({
      projectId: "prj-link",
      runtime: "go",
    });
  });

  it("starts from the default runtime when the next repository's is not known", () => {
    const result = renderPicked(REPO);
    expect(result.current.form.runtime).toBe("go");
    detectionFailure = true;
    act(() => result.current.setSource({ selectedRepo: OTHER }));
    expect(result.current.form).toMatchObject({
      runtime: "node",
      buildCommand: "npm install",
      startCommand: "npm start",
    });
  });
});

describe("useNewServiceForm plan eligibility (w6/025 paid-only workers)", () => {
  beforeEach(() => {
    instanceTypesState.instanceTypes = [
      { id: "free", name: "Free", available: true },
      { id: "starter", name: "Starter", available: true },
      { id: "standard", name: "Standard", available: true },
    ];
  });

  it("defaults a background worker to the first paid tier and offers no Free", () => {
    const { result } = renderHook(() =>
      useNewServiceForm({ type: "background_worker" }),
    );
    expect(result.current.form.plan).toBe("starter");
    expect(result.current.instanceTypes.map((it) => it.id)).toEqual([
      "starter",
      "standard",
    ]);
  });

  it("never carries a Free selection into a worker submission, and restores it on switching back", () => {
    const { result } = renderHook(() => useNewServiceForm({}));
    expect(result.current.form.plan).toBe("free"); // web default: catalog head

    act(() => result.current.set({ planOverride: "free" }));
    act(() => result.current.setServiceType("background_worker"));
    expect(result.current.form.plan).toBe("starter");

    act(() => result.current.setServiceType("web_service"));
    expect(result.current.form.plan).toBe("free");
  });

  // w2/m250: a paused tier stays in the grid but is never the default nor a
  // surviving override, so the form never submits it.
  it("never submits a paused tier", () => {
    instanceTypesState.instanceTypes = [
      { id: "free", name: "Free", available: true },
      { id: "starter", name: "Starter", available: false },
      { id: "standard", name: "Standard", available: true },
    ];
    const { result } = renderHook(() =>
      useNewServiceForm({ type: "background_worker" }),
    );
    expect(result.current.form.plan).toBe("standard");
    expect(result.current.instanceTypes.map((it) => it.id)).toEqual([
      "starter",
      "standard",
    ]);

    act(() => result.current.set({ planOverride: "starter" }));
    expect(result.current.form.plan).toBe("standard");
  });
});

// w4/226: Public Git URL → Existing Image kept a typed Root Directory hidden
// in the draft and sent it with the image create, which the API refuses.
describe("useNewServiceForm source switch keeps Git-only Root Directory local", () => {
  it("omits the staged root from an image create and restores it on return", () => {
    const { result } = renderHook(() => useNewServiceForm({}));
    act(() => result.current.setTab("git"));
    act(() =>
      result.current.setSource({ gitUrl: "https://github.com/bex-co/bex" }),
    );
    act(() => result.current.setRootDir("examples/hello-go"));

    act(() => result.current.setTab("image"));
    act(() =>
      result.current.setSource({ image: "docker.io/library/busybox:1.37" }),
    );
    act(() => result.current.set({ imageCommand: "httpd -f" }));
    const image = JSON.parse(
      JSON.stringify(buildCreateServiceInput(result.current.form)),
    );
    expect(image).not.toHaveProperty("rootDir");
    expect(image).toMatchObject({
      image: "docker.io/library/busybox:1.37",
      startCommand: "httpd -f",
    });

    act(() => result.current.setTab("git"));
    expect(result.current.form.rootDir).toBe("examples/hello-go");
    expect(buildCreateServiceInput(result.current.form).rootDir).toBe(
      "examples/hello-go",
    );
  });
});

// w4/240: a GitHub/Image round trip cleared the Public Git Branch while the
// URL, Root Directory and Publish Directory survived.
describe("useNewServiceForm Public Git Branch draft", () => {
  const URL = "https://github.com/bex-co/bex";
  const BRANCH = "copilot/fix-inconsistent-outdated-docs";

  function renderGitDraft(branch: string) {
    const { result } = renderHook(() =>
      useNewServiceForm({ type: "static_site" }),
    );
    act(() => result.current.setTab("git"));
    act(() => result.current.setSource({ gitUrl: URL }));
    act(() => result.current.set({ publishPath: "." }));
    act(() => result.current.setRootDir("examples/static-site"));
    act(() => result.current.setBranch(branch));
    return result;
  }

  it.each(["github", "image"] as const)(
    "restores the branch after a %s round trip with the same URL",
    (away) => {
      const result = renderGitDraft(BRANCH);
      act(() => result.current.setTab(away));
      act(() => result.current.setTab("git"));
      expect(result.current.form).toMatchObject({
        gitUrl: URL,
        branch: BRANCH,
        rootDir: "examples/static-site",
        publishPath: ".",
      });
      expect(
        JSON.parse(
          JSON.stringify(buildCreateServiceInput(result.current.form)),
        ),
      ).toMatchObject({ repo: URL, branch: BRANCH });
    },
  );

  it("keeps an intentionally blank branch blank", () => {
    const result = renderGitDraft("");
    act(() => result.current.setTab("github"));
    act(() => result.current.setTab("git"));
    expect(result.current.form.branch).toBe("");
  });

  it("never carries the Git branch into a GitHub repository selection", () => {
    const result = renderGitDraft(BRANCH);
    act(() => result.current.setTab("github"));
    expect(result.current.form.branch).toBe("");
    act(() => result.current.setSource({ selectedRepo: REPO }));
    expect(buildCreateServiceInput(result.current.form)).toMatchObject({
      repo: REPO.cloneUrl,
      branch: "main",
    });
  });

  it("does not restore one repository's branch to a different URL", () => {
    const result = renderGitDraft(BRANCH);
    act(() => result.current.setTab("github"));
    act(() =>
      result.current.setSource({ gitUrl: "https://github.com/acme/other" }),
    );
    act(() => result.current.setTab("git"));
    expect(result.current.form.branch).toBe("");
  });
});

describe("useNewServiceForm Build Source selection (w2/m612)", () => {
  beforeEach(() => {
    buildSourcesMock.sources = [
      {
        id: "bds-node",
        name: "Mono Node",
        source: "https://github.com/acme/mono",
        kind: "git",
        branch: "main",
        region: "oregon",
        nativeRuntime: "node",
      },
      {
        id: "bds-python",
        name: "Mono Python",
        source: "https://github.com/acme/mono",
        kind: "git",
        branch: "main",
        nativeRuntime: "python",
      },
      {
        id: "bds-image",
        name: "Prebuilt",
        source: "nginx:1.27",
        kind: "image",
        nativeRuntime: null,
      },
    ];
  });

  const renderOn = (buildSourceId: string, type?: ServiceType) => {
    const { result } = renderHook(() => useNewServiceForm({ type }));
    act(() => result.current.setTab("build-source"));
    act(() => result.current.setSource({ buildSourceId }));
    return result;
  };
  const PYTHON_START = "gunicorn app:app";

  it("prefills native start command on Build Source select and resets tab when switching to static_site", () => {
    const result = renderOn("bds-node");
    expect(result.current.form.selectedBuildSource?.id).toBe("bds-node");
    expect(result.current.form.buildSourceStartCommand).toBe("npm start");

    act(() => result.current.setServiceType("static_site"));
    expect(result.current.form.tab).toBe("github");
  });

  // w3-routine/334: a Python service was created to run `npm start`.
  it("starts another Build Source on its own Start Command and no settings, and keeps them for the same one", () => {
    const result = renderOn("bds-node");
    act(() =>
      result.current.set({
        buildSourceStartCommand: "node old.js",
        healthCheckPath: "/old",
      }),
    );
    act(() => result.current.setSource({ buildSourceId: "bds-node" }));
    act(() => result.current.setTab("github"));
    act(() => result.current.setTab("build-source"));
    expect(result.current.form).toMatchObject({
      buildSourceStartCommand: "node old.js",
      healthCheckPath: "/old",
    });

    for (const [buildSourceId, startCommand] of [
      ["bds-python", PYTHON_START],
      ["bds-image", ""],
      ["bds-node", "npm start"],
    ]) {
      act(() => result.current.setSource({ buildSourceId }));
      expect(result.current.form).toMatchObject({
        buildSourceStartCommand: startCommand,
        healthCheckPath: "",
      });
    }
  });

  it("keeps a cleared Start Command empty", () => {
    const result = renderOn("bds-node");
    act(() => result.current.set({ buildSourceStartCommand: "" }));
    expect(result.current.form.buildSourceStartCommand).toBe("");
  });

  it("gives a cron job its Build Source's own Command, over nothing set before", () => {
    const result = renderOn("", "cron_job");
    act(() => result.current.set({ schedule: "0 1 * * *" }));
    act(() => result.current.setSource({ buildSourceId: "bds-node" }));
    expect(result.current.form).toMatchObject({
      schedule: "0 1 * * *",
      command: "npm start",
    });
    act(() => result.current.setSource({ buildSourceId: "bds-python" }));
    expect(result.current.form.command).toBe(PYTHON_START);

    // A repository's Command has no default.
    act(() => result.current.setTab("github"));
    expect(result.current.form.command).toBe("");
  });
});

// w3-routine/334. The stand-in cannot read a "private" image without a
// credential.
describe("useNewServiceForm Existing Image", () => {
  const renderImage = (image: string) => {
    const { result } = renderHook(() => useNewServiceForm({}));
    act(() => result.current.setTab("image"));
    act(() => result.current.setSource({ image }));
    return result;
  };
  const SETTINGS = { imageCommand: "serve", healthCheckPath: "/old" };

  it("keeps the settings for another tag, and starts afresh for another image", () => {
    const result = renderImage("ghcr.io/acme/web:1");
    act(() => result.current.set(SETTINGS));
    act(() => result.current.setSource({ image: "ghcr.io/acme/web:2" }));
    expect(result.current.form).toMatchObject(SETTINGS);

    act(() => result.current.setSource({ image: "ghcr.io/acme/worker:1" }));
    expect(result.current.form).toMatchObject({
      imageCommand: "",
      healthCheckPath: "",
    });
  });

  it("keeps the settings and the credential of an image that could not be read for the one that corrects it", () => {
    const result = renderImage("ghcr.io/acme/private-wbe:1");
    act(() => result.current.set(SETTINGS));
    expect(result.current.imageCheck.status).toBe("failed");
    act(() => result.current.setSource({ image: "ghcr.io/acme/private-web" }));
    act(() => result.current.setSource({ imageRegistryCredentialId: "rgc-1" }));
    expect(result.current.imageCheck.status).toBe("deployable");
    const read = { ...SETTINGS, registryCredentialId: "rgc-1" };
    expect(result.current.form).toMatchObject(read);

    act(() => result.current.setSource({ image: "ghcr.io/acme/private-api" }));
    expect(result.current.form).toMatchObject({
      healthCheckPath: "",
      registryCredentialId: "rgc-1",
    });
  });

  it("leaves a repository's Root Directory with its tab", () => {
    const { result } = renderHook(() => useNewServiceForm({}));
    act(() => result.current.setTab("git"));
    act(() => result.current.setRootDir("apps/web"));
    act(() => result.current.setTab("image"));
    act(() => result.current.setSource({ image: "nginx" }));
    act(() => result.current.setTab("build-source"));
    act(() => result.current.setSource({ buildSourceId: "bds-node" }));
    act(() => result.current.setTab("git"));
    expect(result.current.form.rootDir).toBe("apps/web");
  });
});

// w4/731: a linked group the chosen Environment cannot link leaves the
// draft, but only once the groups' read has settled.
describe("useNewServiceForm Linked Environment Groups (w4/731)", () => {
  beforeEach(() => {
    envGroupsMock.groups = [
      { id: "evg-shared", name: "shared", environmentId: null },
      { id: "evg-prod", name: "prod", environmentId: "env-production" },
    ];
    envGroupsMock.loading = false;
    envGroupsMock.error = undefined;
  });

  it("drops a group the new Environment cannot link and keeps a workspace group", () => {
    const { result } = renderHook(() =>
      useNewServiceForm({ environmentId: "env-production" }),
    );
    act(() => result.current.set({ envGroups: ["evg-prod", "evg-shared"] }));
    expect(result.current.form.envGroups).toEqual(["evg-prod", "evg-shared"]);
    act(() => result.current.set({ environmentId: "env-staging" }));
    expect(result.current.form.envGroups).toEqual(["evg-shared"]);
  });

  it.each([
    ["loading", { loading: true }],
    ["failed", { error: new Error("read failed") }],
  ])("keeps the draft while the groups' read is %s", (_, state) => {
    Object.assign(envGroupsMock, { groups: [] }, state);
    const { result } = renderHook(() => useNewServiceForm({}));
    act(() => result.current.set({ envGroups: ["evg-prod"] }));
    expect(result.current.form.envGroups).toEqual(["evg-prod"]);
  });
});
