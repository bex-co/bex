import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import i18n from "@/i18n/init";
import de from "@/features/services/locales/de";
import es from "@/features/services/locales/es";
import ja from "@/features/services/locales/ja";
import ko from "@/features/services/locales/ko";
import pt from "@/features/services/locales/pt";
import ru from "@/features/services/locales/ru";
import zh from "@/features/services/locales/zh";
import {
  ServiceSourceCard,
  ServiceSourceRows,
} from "@/features/services/components/service-source-card";
import { SettingsSectionSkeleton } from "@/features/services/components/service-settings-skeleton";
import type { SourceMutationResult } from "@/features/services/hooks/use-source-mutation";
import type { BranchCheck } from "@/features/git/lib/branch-lookup";

const navigate = vi.fn();
let currentBase: "/services" | "/static" = "/services";

const setImage = vi.fn(async (): Promise<SourceMutationResult> => ({
  ok: true,
  deployId: "dep-img-1",
}));
const setRepo = vi.fn(async (): Promise<SourceMutationResult> => ({
  ok: true,
  deployId: "dep-git-1",
}));
const linkBuildSource = vi.fn(async (): Promise<SourceMutationResult> => ({
  ok: true,
  deployId: "dep-bds-1",
}));
let repoLastError: string | null = null;
let imageLastError: string | null = null;
let linkLastError: string | null = null;
let buildSourcesError: Error | undefined;
const buildSources = [
  {
    id: "bds-mono",
    name: "Mono",
    source: "https://github.com/acme/mono",
    kind: "git",
    nativeRuntime: "node",
  },
  {
    id: "bds-docker",
    name: "Docker",
    source: "https://github.com/acme/d",
    native: false,
  },
];

const repos = [
  {
    id: 1,
    fullName: "acme/api",
    htmlUrl: "https://github.com/acme/api",
    cloneUrl: "https://github.com/acme/api.git",
    accountLogin: "acme",
    private: true,
    defaultBranch: "main",
  },
  {
    id: 2,
    fullName: "puncsky/site",
    htmlUrl: "https://github.com/puncsky/site",
    cloneUrl: "https://github.com/puncsky/site.git",
    accountLogin: "puncsky",
    private: false,
    defaultBranch: "trunk",
  },
];

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigate,
  Link: ({
    to,
    params,
    children,
    ...rest
  }: {
    to: string;
    params?: Record<string, string>;
    children?: React.ReactNode;
    [key: string]: unknown;
  }) => {
    const href = Object.entries(params ?? {}).reduce(
      (acc, [key, value]) => acc.replace(`$${key}`, value),
      to,
    );
    return (
      <a href={href} {...rest}>
        {children}
      </a>
    );
  },
}));
vi.mock("@/features/services/lib/service-base", () => ({
  useServiceBase: () => currentBase,
}));
vi.mock(
  "@/features/services/hooks/use-build-sources",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/services/hooks/use-build-sources")
    >()),
    useBuildSources: () =>
      buildSourcesError
        ? { sources: [], loading: false, error: buildSourcesError }
        : { sources: buildSources, loading: false },
    useBuildSource: (id: string | null) => ({
      source: buildSources.find((source) => source.id === id) ?? null,
      loading: false,
    }),
  }),
);
vi.mock("@/features/services/hooks/use-link-build-source", () => ({
  useLinkBuildSource: () => ({
    linkBuildSource,
    busy: false,
    lastError: linkLastError,
  }),
}));
vi.mock("@/features/services/hooks/use-set-image", () => ({
  useSetImage: () => ({ setImage, busy: false, lastError: imageLastError }),
}));
vi.mock("@/features/services/hooks/use-set-repo", () => ({
  useSetRepo: () => ({ setRepo, busy: false, lastError: repoLastError }),
}));
vi.mock("@/features/services/hooks/use-repos", () => ({
  useRepos: () => ({
    repos,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
// Render's branch lookup before Update Source saves (w2/m863): a repository
// bex cannot read unless a test answers otherwise.
const checkBranch = vi.fn(
  async (_repo: string, _branch: string): Promise<BranchCheck> => ({
    status: "unchecked",
  }),
);
vi.mock("@/features/git/hooks/use-branch-lookup", () => ({
  useBranchLookup: () => ({ checkBranch, refBranch: async () => null }),
}));
vi.mock("@/features/services/hooks/use-repo-branches", () => ({
  useRepoBranches: () => ({ branches: ["main", "release"], loading: false }),
}));
vi.mock("@/features/git/hooks/use-git-connection", () => ({
  // ServiceSourcePicker's disconnected gate reads the singular view.
  useGitConnection: () => ({
    connection: { connected: true, accountLogin: "acme", installUrl: "" },
    loading: false,
    refetch: vi.fn(),
  }),
  // GitCredentialsMenu (w8/m31), rendered in the picker's GitHub tab header.
  useGitConnections: () => ({
    connections: [
      {
        accountLogin: "acme",
        installationId: 42,
        createdAt: "",
        installUrl: "https://github.com/settings/installations/42",
      },
    ],
    connected: true,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/git/hooks/use-connect-git", () => ({
  useConnectGitAccount: () => ({ connect: vi.fn(), busy: false }),
}));
vi.mock("@/features/git/hooks/use-disconnect-git", () => ({
  useDisconnectGit: () => ({ disconnect: vi.fn(), busy: false }),
}));
vi.mock("@/features/capabilities/hooks/use-capabilities", async () => {
  const { mockCapabilities } = await import("@/test/mocks/capabilities");
  return {
    useCapabilities: () => mockCapabilities({ canCreate: true }),
  };
});
// Render's image check (w1/m673) reads a registry through Apollo, which this
// test does not render; the stand-in answers at once.
vi.mock(
  "@/features/services/hooks/use-image-check",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/services/hooks/use-image-check")
    >()),
    useImageCheck: (await import("@/test/image-check")).fakeUseImageCheck,
  }),
);
vi.mock("@/features/services/components/registry-credential-select", () => ({
  RegistryCredentialSelect: () => null,
}));
vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credential",
  () => ({
    useRegistryCredential: () => ({
      credential: { name: "Private registry" },
      loading: false,
    }),
  }),
);

beforeEach(() => {
  currentBase = "/services";
  navigate.mockClear();
  setImage.mockClear();
  setRepo.mockClear();
  checkBranch.mockClear();
  linkBuildSource.mockClear();
  repoLastError = null;
  imageLastError = null;
  linkLastError = null;
  buildSourcesError = undefined;
});

describe("ServiceSourceCard", () => {
  it("keeps the source draft open and navigates nowhere when the backend rejects access", async () => {
    const user = userEvent.setup();
    setRepo.mockResolvedValueOnce({ ok: false });
    render(
      <ServiceSourceCard
        serviceId="srv-1"
        serviceType="web_service"
        repo="https://github.com/acme/api"
        branch="main"
        runtime="docker"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit" }));
    const input = screen.getByDisplayValue("https://github.com/acme/api");
    await user.clear(input);
    await user.type(input, "https://github.com/unconnected/private");
    await user.click(screen.getByRole("button", { name: "Deploy" }));

    await waitFor(() =>
      expect(setRepo).toHaveBeenCalledWith("srv-1", {
        repo: "https://github.com/unconnected/private",
        branch: "main",
        runtime: "docker",
        deploy: true,
      }),
    );
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(input).toHaveValue("https://github.com/unconnected/private");
    expect(setImage).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
  });

  // w10/m490: a repository the GitHub app connected and can no longer read
  // (moved to an account without the app, or its grant revoked) gets no
  // pushes, and the card says so instead of looking connected.
  it("warns when the GitHub app can no longer read the repository, and only then", () => {
    const props = {
      serviceId: "srv-1",
      repo: "https://github.com/acme/api",
      branch: "main",
      imagePath: null,
      registryCredentialId: null,
      buildSourceId: null,
      startCommand: null,
    };
    const { rerender } = render(
      <ServiceSourceCard {...props} repoAccessLost />,
    );
    const warning = screen.getByTestId("source-repo-access-lost");
    expect(warning).toHaveTextContent(
      "bex's GitHub app can't read this repository",
    );
    expect(warning).toHaveTextContent("install the GitHub app on that account");

    rerender(<ServiceSourceCard {...props} repoAccessLost={false} />);
    expect(
      screen.queryByTestId("source-repo-access-lost"),
    ).not.toBeInTheDocument();

    rerender(
      <ServiceSourceCard
        {...props}
        repo={null}
        imagePath="ghcr.io/acme/api:1"
        repoAccessLost
      />,
    );
    expect(
      screen.queryByTestId("source-repo-access-lost"),
    ).not.toBeInTheDocument();
  });

  it("shows a repo and branch, repoints both from the grouped picker, deploys, and navigates", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-1"
        serviceType="web_service"
        repo="https://github.com/acme/api"
        branch="main"
        runtime="docker"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
      />,
    );

    expect(screen.getByText("github.com · acme / api")).toBeInTheDocument();
    expect(screen.getByText("main")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Edit" }));

    expect(
      screen.getByText(/Submitting starts a new deploy/i),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Deploy" })).toBeDisabled();
    await user.click(screen.getByRole("tab", { name: "GitHub" }));
    expect(screen.getByText("acme")).toBeInTheDocument();
    expect(screen.getByText("puncsky")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /puncsky\/site/i }));

    const branch = screen.getByRole("combobox", { name: "Branch" });
    expect(branch).toHaveValue("trunk");
    await user.clear(branch);
    await user.type(branch, "release");
    await user.click(screen.getByRole("button", { name: "Deploy" }));

    await waitFor(() =>
      expect(setRepo).toHaveBeenCalledWith("srv-1", {
        repo: "https://github.com/puncsky/site",
        branch: "release",
        runtime: "docker",
        deploy: true,
      }),
    );
    expect(navigate).toHaveBeenCalledWith({
      to: "/services/$serviceId/deploys/$deployId",
      params: { serviceId: "srv-1", deployId: "dep-git-1" },
    });
  });

  // A service on a repository the workspace's GitHub connection grants used
  // to open Update Source on the Public Git URL tab with its private URL in
  // the field, as if it had been pasted there, and nothing on the GitHub tab.
  describe("a repository the workspace's GitHub connection grants", () => {
    const connected = (overrides: { repo?: string; branch?: string } = {}) => (
      <ServiceSourceCard
        serviceId="srv-1"
        serviceType="web_service"
        repo={overrides.repo ?? "https://github.com/acme/api"}
        branch={overrides.branch ?? "main"}
        runtime="docker"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
        pushDeliveryMethod="github_app"
      />
    );

    it("opens on the GitHub tab with the repository selected and nothing to save", async () => {
      const user = userEvent.setup();
      render(connected());
      await user.click(screen.getByRole("button", { name: "Edit" }));

      expect(screen.getByRole("tab", { name: "GitHub" })).toHaveAttribute(
        "aria-selected",
        "true",
      );
      expect(
        screen.getByRole("button", { name: /acme\/api/i }),
      ).toHaveAttribute("aria-pressed", "true");
      expect(
        screen.getByRole("button", { name: /puncsky\/site/i }),
      ).toHaveAttribute("aria-pressed", "false");
      expect(screen.getByRole("combobox", { name: "Branch" })).toHaveValue(
        "main",
      );
      expect(screen.getByRole("button", { name: "Deploy" })).toBeDisabled();

      // Its URL is not offered as a public one.
      await user.click(screen.getByRole("tab", { name: /Public Git/ }));
      expect(
        screen.getByRole("textbox", {
          name: /Git repository URL|Repository URL/,
        }),
      ).toHaveValue("");
      expect(screen.getByRole("button", { name: "Deploy" })).toBeDisabled();
    });

    it("changes the branch alone, keeping the URL the service stores", async () => {
      const user = userEvent.setup();
      render(connected({ repo: "https://github.com/acme/api.git" }));
      await user.click(screen.getByRole("button", { name: "Edit" }));

      // The stored clone URL ends in .git; GitHub's page URL does not.
      expect(
        screen.getByRole("button", { name: /acme\/api/i }),
      ).toHaveAttribute("aria-pressed", "true");
      const branch = screen.getByRole("combobox", { name: "Branch" });
      await user.clear(branch);
      await user.type(branch, "release");
      await user.click(screen.getByRole("button", { name: "Deploy" }));

      await waitFor(() =>
        expect(setRepo).toHaveBeenCalledWith("srv-1", {
          repo: "https://github.com/acme/api.git",
          branch: "release",
          runtime: "docker",
          deploy: true,
        }),
      );
    });

    it("picking the same repository again changes nothing, and another one is a change", async () => {
      const user = userEvent.setup();
      render(
        connected({
          repo: "https://github.com/acme/api.git",
          branch: "release",
        }),
      );
      await user.click(screen.getByRole("button", { name: "Edit" }));
      const save = screen.getByRole("button", { name: "Deploy" });

      // Its own repository keeps the branch it deploys, not the default one.
      await user.click(screen.getByRole("button", { name: /acme\/api/i }));
      expect(screen.getByRole("combobox", { name: "Branch" })).toHaveValue(
        "release",
      );
      expect(save).toBeDisabled();

      await user.click(screen.getByRole("button", { name: /puncsky\/site/i }));
      expect(
        screen.getByRole("button", { name: /acme\/api/i }),
      ).toHaveAttribute("aria-pressed", "false");
      expect(screen.getByRole("combobox", { name: "Branch" })).toHaveValue(
        "trunk",
      );
      await user.click(save);
      await waitFor(() =>
        expect(setRepo).toHaveBeenCalledWith("srv-1", {
          repo: "https://github.com/puncsky/site",
          branch: "trunk",
          runtime: "docker",
          deploy: true,
        }),
      );
    });
  });

  // A disabled primary action with no reason beside it read as a broken form,
  // and an enabled one never said what it was about to save. The idle line
  // names the button beside it: "No changes to save." outlived the rename of
  // the button to Deploy (w3/110).
  it("says why Deploy is disabled, then what it will deploy", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-1"
        serviceType="web_service"
        repo="https://github.com/acme/api"
        branch="main"
        runtime="docker"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
        pushDeliveryMethod="github_app"
      />,
    );
    await user.click(screen.getByRole("button", { name: "Edit" }));
    const save = screen.getByRole("button", { name: "Deploy" });
    expect(save).toBeDisabled();
    expect(save).toHaveAccessibleDescription("No changes to deploy.");

    const branch = screen.getByRole("combobox", { name: "Branch" });
    await user.clear(branch);
    await user.type(branch, "release");
    expect(save).toBeEnabled();
    expect(screen.queryByText("No changes to deploy.")).toBeNull();
    expect(save).toHaveAccessibleDescription("New source: acme/api · release");
  });

  // The choice is a check mark on one row of a list that scrolls and filters.
  // Filtered out of sight, the footer is the only thing that still names it.
  it("still names the picked repository when a search hides its row", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-1"
        serviceType="web_service"
        repo="https://github.com/acme/api"
        branch="main"
        runtime="docker"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
        pushDeliveryMethod="github_app"
      />,
    );
    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("button", { name: /puncsky\/site/i }));
    await user.type(
      screen.getByRole("textbox", { name: "Search repositories…" }),
      "zzzz",
    );
    expect(screen.queryByRole("button", { name: /puncsky\/site/i })).toBeNull();
    const save = screen.getByRole("button", { name: "Deploy" });
    expect(save).toBeEnabled();
    expect(save).toHaveAccessibleDescription(
      "New source: puncsky/site · trunk",
    );
  });

  it("names a typed URL with its host, which a GitHub pick does not need", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-1"
        serviceType="web_service"
        repo="https://github.com/acme/api"
        branch="main"
        runtime="docker"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
        pushDeliveryMethod="github_app"
      />,
    );
    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("tab", { name: /Public Git/ }));
    await user.type(
      screen.getByRole("textbox", {
        name: /Git repository URL|Repository URL/,
      }),
      "https://forge.example/acme/api.git",
    );
    expect(
      screen.getByRole("button", { name: "Deploy" }),
    ).toHaveAccessibleDescription(
      "New source: forge.example · acme / api · main",
    );
  });

  // The Branch field came and went with each keystroke of the URL, and the
  // buttons under it moved with it. It stays, and waits for a repository.
  it("keeps the Branch field in place, disabled until there is a repository", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-1"
        serviceType="web_service"
        repo="https://github.com/acme/api"
        branch="main"
        runtime="docker"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
        pushDeliveryMethod="github_app"
      />,
    );
    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("tab", { name: /Public Git/ }));
    const url = screen.getByRole("textbox", {
      name: /Git repository URL|Repository URL/,
    });
    const branch = () => screen.getByRole("combobox", { name: "Branch" });
    const save = screen.getByRole("button", { name: "Deploy" });
    expect(branch()).toBeDisabled();
    expect(save).toHaveAccessibleDescription("Enter a repository URL.");

    await user.type(url, "not a repository");
    expect(branch()).toBeDisabled();
    expect(save).toHaveAccessibleDescription(
      "Complete the fields above to continue.",
    );
    await user.clear(url);
    await user.type(url, "https://github.com/elsewhere/public");
    expect(branch()).toBeEnabled();
    expect(save).toBeEnabled();
  });

  // Each source is a different height. The dialog's height is `auto` before
  // and after a switch, which CSS does not ease between, so it is animated
  // from the height it had, once the browser reports the new one.
  it("eases the dialog from one source's height to the next, unless motion is reduced", async () => {
    const user = userEvent.setup();
    const height = vi
      .spyOn(HTMLElement.prototype, "offsetHeight", "get")
      .mockImplementation(function (this: HTMLElement) {
        if (!this.matches('[role="dialog"]')) return 0;
        const selected = this.querySelector(
          '[role="tab"][aria-selected="true"]',
        );
        return selected?.textContent === "GitHub" ? 696 : 438;
      });
    const animate = vi.fn();
    const originalAnimate = Element.prototype.animate;
    Element.prototype.animate = animate;
    const resized: (() => void)[] = [];
    const OriginalResizeObserver = globalThis.ResizeObserver;
    globalThis.ResizeObserver = class {
      constructor(callback: ResizeObserverCallback) {
        resized.push(() => callback([], this as unknown as ResizeObserver));
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    };
    const layout = () => act(() => resized.forEach((report) => report()));
    const matchMedia = window.matchMedia;
    try {
      render(
        <ServiceSourceCard
          serviceId="srv-1"
          serviceType="web_service"
          repo="https://github.com/acme/api"
          branch="main"
          runtime="docker"
          imagePath={null}
          registryCredentialId={null}
          buildSourceId={null}
          startCommand={null}
          pushDeliveryMethod="github_app"
        />,
      );
      await user.click(screen.getByRole("button", { name: "Edit" }));
      const dialog = screen.getByRole("dialog");
      layout();
      expect(animate).not.toHaveBeenCalled();

      await user.click(screen.getByRole("tab", { name: /Public Git/ }));
      layout();
      expect(animate).toHaveBeenCalledWith(
        [{ height: "696px" }, { height: "438px" }],
        { duration: 200, easing: "ease-out" },
      );
      expect(animate.mock.contexts[0]).toBe(dialog);

      animate.mockClear();
      window.matchMedia = (query) =>
        ({
          matches: query.includes("prefers-reduced-motion"),
          media: query,
          addEventListener: vi.fn(),
          removeEventListener: vi.fn(),
        }) as unknown as MediaQueryList;
      await user.click(screen.getByRole("tab", { name: "GitHub" }));
      layout();
      expect(animate).not.toHaveBeenCalled();
    } finally {
      height.mockRestore();
      window.matchMedia = matchMedia;
      globalThis.ResizeObserver = OriginalResizeObserver;
      Element.prototype.animate = originalAnimate;
    }
  });

  // Once the repository list is at its minimum, a native runtime's two command
  // fields can still run past the footer on a short screen. The body's lower
  // edge fades while the end of its fields is out of its view (w3/110).
  it("fades the body's lower edge while fields run on below it", async () => {
    const user = userEvent.setup();
    const observers: {
      report: (isIntersecting: boolean) => void;
      root: Element | Document | null | undefined;
      targets: Element[];
    }[] = [];
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        targets: Element[] = [];
        constructor(
          callback: IntersectionObserverCallback,
          options?: IntersectionObserverInit,
        ) {
          observers.push({
            root: options?.root,
            targets: this.targets,
            report: (isIntersecting) =>
              callback(
                [{ isIntersecting } as IntersectionObserverEntry],
                this as unknown as IntersectionObserver,
              ),
          });
        }
        observe(target: Element) {
          this.targets.push(target);
        }
        unobserve() {}
        disconnect() {}
        takeRecords() {
          return [];
        }
      },
    );
    try {
      render(
        <ServiceSourceCard
          serviceId="srv-1"
          serviceType="web_service"
          repo="https://github.com/acme/api"
          branch="main"
          runtime="node"
          imagePath={null}
          registryCredentialId={null}
          buildSourceId={null}
          startCommand="npm start"
          pushDeliveryMethod="github_app"
        />,
      );
      await user.click(screen.getByRole("button", { name: "Edit" }));
      const observer = observers.at(-1);
      expect(observer).toBeDefined();
      // Observed from the body, at the end of every field it holds.
      const body = observer!.root as HTMLElement;
      const end = observer!.targets[0]!;
      expect(body).toContainElement(
        screen.getByRole("textbox", { name: "Start Command" }),
      );
      expect(end.parentElement).toBe(body);
      expect(body.lastElementChild).toBe(end);
      expect(body).not.toHaveAttribute("data-more-below");

      act(() => observer!.report(false));
      expect(body).toHaveAttribute("data-more-below");
      expect(body.className).toContain("mask-image");

      act(() => observer!.report(true));
      expect(body).not.toHaveAttribute("data-more-below");
      expect(body.className).not.toContain("mask-image");
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("asks for a repository on the GitHub tab before one is picked", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-2"
        serviceType="web_service"
        repo={null}
        branch={null}
        imagePath="nginx:stable"
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("tab", { name: "GitHub" }));
    expect(
      screen.getByRole("button", { name: "Deploy" }),
    ).toHaveAccessibleDescription("Select a repository.");
    await user.click(screen.getByRole("button", { name: /acme\/api/i }));
    expect(screen.queryByText("Select a repository.")).toBeNull();
    expect(screen.getByRole("button", { name: "Deploy" })).toBeEnabled();
  });

  it("opens a repository the GitHub connection does not grant as its URL", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-1"
        serviceType="web_service"
        repo="https://github.com/elsewhere/public"
        branch="main"
        runtime="docker"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
        pushDeliveryMethod="manual_webhook"
      />,
    );
    await user.click(screen.getByRole("button", { name: "Edit" }));

    expect(screen.getByRole("tab", { name: /Public Git/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(
      screen.getByDisplayValue("https://github.com/elsewhere/public"),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("tab", { name: "GitHub" }));
    for (const row of [/acme\/api/i, /puncsky\/site/i]) {
      expect(screen.getByRole("button", { name: row })).toHaveAttribute(
        "aria-pressed",
        "false",
      );
    }
  });

  it("repoints an image, forwards its registry credential, deploys, and navigates", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-2"
        serviceType="web_service"
        repo={null}
        branch={null}
        imagePath="nginx:stable"
        registryCredentialId="rgc-1"
        buildSourceId={null}
        startCommand={null}
      />,
    );

    expect(screen.getByText("nginx:stable")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Edit" }));
    const input = screen.getByDisplayValue("nginx:stable");
    await user.clear(input);
    await user.type(input, "nginx:1.27");
    await user.click(screen.getByRole("button", { name: "Connect" }));

    await waitFor(() =>
      expect(setImage).toHaveBeenCalledWith(
        "srv-2",
        "nginx:1.27",
        "rgc-1",
        true,
      ),
    );
    expect(navigate).toHaveBeenCalledWith({
      to: "/services/$serviceId/deploys/$deployId",
      params: { serviceId: "srv-2", deployId: "dep-img-1" },
    });
  });

  // w1/m673: Render's Update Image saves only an image its check says is
  // deployable, and checks the current one as it opens.
  it("holds Connect while the image is checked and after it fails", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-2"
        serviceType="web_service"
        repo={null}
        branch={null}
        imagePath="nginx:stable"
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Edit" }));
    // The current image is deployable: it says so, and nothing is to save.
    expect(
      document.getElementById("update-source-image-message"),
    ).toHaveTextContent(
      "This is a public image that can be accessed without credentials.",
    );
    const input = screen.getByDisplayValue("nginx:stable");
    const connect = screen.getByRole("button", { name: "Connect" });

    await user.clear(input);
    await user.type(input, "ghcr.io/acme/slow:1");
    expect(connect).toBeDisabled();
    expect(connect).toHaveAccessibleDescription("Checking the image…");

    await user.clear(input);
    await user.type(input, "ghcr.io/acme/private:1");
    expect(connect).toBeDisabled();
    expect(screen.getByRole("alert")).toHaveTextContent(
      /No public image found/,
    );
    await user.click(connect);
    expect(setImage).not.toHaveBeenCalled();

    await user.clear(input);
    await user.type(input, "nginx:1.27");
    expect(connect).toBeEnabled();
  });

  it("switches an image-backed service to a connected Docker repo and deploys", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-3"
        serviceType="web_service"
        repo={null}
        branch={null}
        imagePath="nginx:stable"
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("tab", { name: "GitHub" }));
    await user.click(screen.getByRole("button", { name: /acme\/api/i }));
    await user.click(screen.getByRole("button", { name: "Deploy" }));

    await waitFor(() =>
      expect(setRepo).toHaveBeenCalledWith("srv-3", {
        repo: "https://github.com/acme/api",
        branch: "main",
        runtime: "docker",
        deploy: true,
      }),
    );
    expect(
      screen.queryByTestId("source-native-commands"),
    ).not.toBeInTheDocument();
  });

  // w32/052 + w4/m593: an image service that built natively defaults back to a
  // native runtime and requires both build and start commands.
  it("asks an image service that built natively for its commands to switch back to Git", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-5"
        serviceType="web_service"
        repo=""
        branch=""
        imagePath="nginx:stable"
        registryCredentialId={null}
        buildSourceId={null}
        startCommand=""
        builder="native"
        buildCommand=""
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit" }));
    expect(
      screen.queryByTestId("source-native-commands"),
    ).not.toBeInTheDocument();
    await user.click(screen.getByRole("tab", { name: "GitHub" }));
    await user.click(screen.getByRole("button", { name: /acme\/api/i }));

    expect(screen.getByTestId("source-native-commands")).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Branch" })).toHaveValue(
      "main",
    );
    const deploy = screen.getByRole("button", { name: "Deploy" });
    expect(deploy).toBeDisabled();
    await user.type(screen.getByLabelText("Build Command"), "yarn");
    expect(deploy).toBeDisabled();
    await user.type(screen.getByLabelText("Start Command"), "node app.js");
    await user.click(deploy);

    await waitFor(() =>
      expect(setRepo).toHaveBeenCalledWith("srv-5", {
        repo: "https://github.com/acme/api",
        branch: "main",
        runtime: "node",
        buildCommand: "yarn",
        startCommand: "node app.js",
        deploy: true,
      }),
    );
  });

  // Settings has no Runtime row, as Render's has none (w4/851): Build ›
  // Source › Edit is the only place a runtime changes ("Under Source, click
  // Edit", render.com/docs/native-runtimes), for every type that has one, and
  // a native runtime is saved with its build and start commands (a cron job's
  // Command) in the same deploy.
  describe("changes the runtime of every repository-backed type (w4/851)", () => {
    const cases = [
      {
        change: "Docker to native",
        from: {
          runtime: "docker",
          builder: "dockerfile",
          build: null,
          start: null,
        },
        option: "Python 3",
        to: "python",
        commands: ["pip install -r requirements.txt", "gunicorn app:app"],
      },
      {
        change: "native to Docker",
        from: {
          runtime: "node",
          builder: "native",
          build: "npm ci",
          start: "node server.js",
        },
        option: "Docker",
        to: "docker",
        commands: null,
      },
      {
        change: "one native runtime to another",
        from: {
          runtime: "node",
          builder: "native",
          build: "npm install",
          start: "npm start",
        },
        option: "Go",
        to: "go",
        commands: ["go build -o app .", "./app"],
      },
    ] as const;
    const types = [
      ["web_service", "Start Command", "startCommand"],
      ["private_service", "Start Command", "startCommand"],
      ["background_worker", "Start Command", "startCommand"],
      ["cron_job", "Command", "command"],
    ] as const;

    it.each(
      types.flatMap(([type, startLabel, startKey]) =>
        cases.map((c) => ({ type, startLabel, startKey, ...c })),
      ),
    )(
      "$type: $change",
      async ({ type, startLabel, startKey, from, option, to, commands }) => {
        const user = userEvent.setup();
        render(
          <ServiceSourceCard
            serviceId="srv-rt"
            serviceType={type}
            repo="https://github.com/acme/api"
            branch="main"
            runtime={from.runtime}
            builder={from.builder}
            imagePath={null}
            registryCredentialId={null}
            buildSourceId={null}
            buildCommand={from.build}
            startCommand={from.start}
          />,
        );

        await user.click(screen.getByRole("button", { name: "Edit" }));
        await user.click(screen.getByRole("combobox", { name: "Runtime" }));
        await user.click(screen.getByRole("option", { name: option }));

        if (commands === null) {
          expect(
            screen.queryByTestId("source-native-commands"),
          ).not.toBeInTheDocument();
        } else {
          // The new runtime's defaults, in Render's two required fields.
          expect(screen.getByLabelText("Build Command")).toHaveValue(
            commands[0],
          );
          expect(screen.getByLabelText(startLabel)).toHaveValue(commands[1]);
        }
        await user.click(screen.getByRole("button", { name: "Deploy" }));

        await waitFor(() =>
          expect(setRepo).toHaveBeenCalledWith("srv-rt", {
            repo: "https://github.com/acme/api",
            branch: "main",
            runtime: to,
            ...(commands && {
              buildCommand: commands[0],
              [startKey]: commands[1],
            }),
            deploy: true,
          }),
        );
      },
    );
  });

  // w4/m593: cron jobs label the native command "Command" and submit `command`.
  it("labels a cron job's native command field as Command and deploys on submit", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-cron"
        serviceType="cron_job"
        repo="https://github.com/acme/api"
        branch="main"
        runtime="node"
        builder="native"
        buildCommand="npm ci"
        startCommand="node cron.js"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        pushDeliveryMethod="github_app"
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit" }));
    const cmd = screen.getByLabelText("Command");
    expect(cmd).toHaveValue("node cron.js");
    await user.clear(cmd);
    await user.type(cmd, "node nightly.js");
    await user.click(screen.getByRole("button", { name: "Deploy" }));

    await waitFor(() =>
      expect(setRepo).toHaveBeenCalledWith("srv-cron", {
        repo: "https://github.com/acme/api",
        branch: "main",
        runtime: "node",
        buildCommand: "npm ci",
        command: "node nightly.js",
        deploy: true,
      }),
    );
    expect(navigate).toHaveBeenCalledWith({
      to: "/services/$serviceId/deploys/$deployId",
      params: { serviceId: "srv-cron", deployId: "dep-git-1" },
    });
  });

  // An <input> drops line breaks from its value (w3-routine/304).
  it.each([
    ["web_service", "Start Command", "startCommand"],
    ["cron_job", "Command", "command"],
  ])(
    "keeps the line breaks of a %s's commands when each is edited",
    async (serviceType, startLabel, startKey) => {
      const user = userEvent.setup();
      render(
        <ServiceSourceCard
          serviceId="srv-lines"
          serviceType={serviceType}
          repo="https://github.com/acme/api"
          branch="main"
          runtime="node"
          builder="native"
          buildCommand={"cd app\nnpm ci"}
          startCommand={"cd app\nnpm start"}
          imagePath={null}
          registryCredentialId={null}
          buildSourceId={null}
          pushDeliveryMethod="github_app"
        />,
      );

      await user.click(screen.getByRole("button", { name: "Edit" }));
      await user.type(screen.getByLabelText("Build Command"), " -q");
      await user.type(screen.getByLabelText(startLabel), " -s");
      await user.click(screen.getByRole("button", { name: "Deploy" }));

      await waitFor(() =>
        expect(setRepo).toHaveBeenCalledWith(
          "srv-lines",
          expect.objectContaining({
            buildCommand: "cd app\nnpm ci -q",
            [startKey]: "cd app\nnpm start -s",
          }),
        ),
      );
    },
  );

  // w4/m593: static sites show only Git tabs, reconfirm Build Command (optional)
  // + Publish Directory (required), deploy on submit, and navigate under /static.
  it("limits static-site Update Source to Git tabs, validates Publish Directory, and deploys under /static", async () => {
    currentBase = "/static";
    const user = userEvent.setup();
    render(
      <ServiceSourceCard
        serviceId="srv-site"
        serviceType="static_site"
        repo="https://github.com/acme/api"
        branch="main"
        buildCommand="npm run build"
        publishPath="dist"
        rootDir=""
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
        pushDeliveryMethod="github_app"
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit" }));
    expect(
      screen.getByText(/Select a Git repository to back this static site/i),
    ).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "GitHub" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: /Public Git/ })).toBeInTheDocument();
    expect(
      screen.queryByRole("tab", { name: /Existing Image/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("tab", { name: /Build source/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("combobox", { name: "Runtime" }),
    ).not.toBeInTheDocument();

    const build = screen.getByLabelText("Build Command");
    const publish = screen.getByLabelText("Publish Directory");
    const deploy = screen.getByRole("button", { name: "Deploy" });
    expect(build).toHaveValue("npm run build");
    expect(publish).toHaveValue("dist");
    expect(deploy).toBeDisabled();

    // Clearing Build Command is allowed (optional), clearing Publish Directory is refused.
    await user.clear(build);
    await user.paste("cd site\nnpm run build");
    expect(build).toHaveValue("cd site\nnpm run build");
    await user.clear(build);
    expect(deploy).toBeEnabled();

    await user.clear(publish);
    expect(deploy).toBeDisabled();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Enter a publish directory.",
    );
    expect(publish).toBeInvalid();
    expect(publish).toHaveAccessibleDescription("Enter a publish directory.");

    // Escaping repo root via ../ is rejected inline.
    await user.type(publish, "../outside");
    expect(deploy).toBeDisabled();
    expect(screen.getByRole("alert")).toBeInTheDocument();

    await user.clear(publish);
    await user.type(publish, "public");
    expect(deploy).toBeEnabled();
    await user.click(deploy);

    await waitFor(() =>
      expect(setRepo).toHaveBeenCalledWith("srv-site", {
        repo: "https://github.com/acme/api",
        branch: "main",
        buildCommand: "",
        publishPath: "public",
        deploy: true,
      }),
    );
    expect(navigate).toHaveBeenCalledWith({
      to: "/static/$serviceId/deploys/$deployId",
      params: { serviceId: "srv-site", deployId: "dep-git-1" },
    });
  });

  // Suspended service or unbuilt build source: server saves cleanly and returns
  // deployId: null — dialog closes without navigating.
  it("closes without navigating when the backend saves without opening a deploy", async () => {
    const user = userEvent.setup();
    setRepo.mockResolvedValueOnce({ ok: true, deployId: null });
    render(
      <ServiceSourceCard
        serviceId="srv-susp"
        serviceType="web_service"
        repo="https://github.com/acme/api"
        branch="main"
        runtime="docker"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
        pushDeliveryMethod="github_app"
      />,
    );

    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("button", { name: /puncsky\/site/i }));
    await user.click(screen.getByRole("button", { name: "Deploy" }));

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(navigate).not.toHaveBeenCalled();
  });
});

// w4/275: bex-api sends an image-backed service's repo as "", which the
// dirty check read as a repository, so an untouched image draft enabled
// Connect and re-saved the same image.
// Render looks a branch up before Update Source saves it, and saves the
// repository's spelling (w2/m863).
// w3-routine/241: a repository-backed service's Source opens its Build card,
// as Render's Build section does, instead of a second card titled Build.
describe("ServiceSourceRows", () => {
  const props = {
    serviceId: "srv-1",
    serviceType: "web_service",
    repo: "https://github.com/acme/api",
    branch: "release",
    runtime: "node",
    imagePath: null,
    registryCredentialId: null,
    buildSourceId: null,
    startCommand: "npm start",
  };

  it("draws Source with its help, the repository and Edit, then Branch, and no card", async () => {
    const user = userEvent.setup();
    const { container } = render(<ServiceSourceRows {...props} />);
    const [source, branch] = [...container.children];

    expect(container.querySelector('[data-slot="card"]')).toBeNull();
    expect(container.querySelector("h2")).toBeNull();
    expect(source).toHaveAttribute("id", "source");
    expect(source).toHaveTextContent(
      /^SourceThe build source for your Web Servicegithub\.com · acme \/ apiEdit$/,
    );
    expect(branch).toHaveTextContent(/^Branchrelease$/);

    await user.click(screen.getByRole("button", { name: "Edit" }));
    expect(
      screen.getByRole("dialog", { name: "Update Source" }),
    ).toBeInTheDocument();
  });

  it("warns when the GitHub app can no longer read the repository, and only then", () => {
    const { rerender } = render(
      <ServiceSourceRows {...props} repoAccessLost />,
    );
    expect(screen.getByTestId("source-repo-access-lost")).toHaveTextContent(
      "bex's GitHub app can't read this repository",
    );

    rerender(<ServiceSourceRows {...props} repoAccessLost={false} />);
    expect(
      screen.queryByTestId("source-repo-access-lost"),
    ).not.toBeInTheDocument();
  });
});

describe("ServiceSourceCard — the Branch check (w2/m863)", () => {
  const NOT_FOUND =
    "Branch not found in this repository. Choose another branch.";
  const FAILED = "Couldn't check that branch. Try again.";
  const props = {
    serviceId: "srv-1",
    serviceType: "web_service",
    repo: "https://github.com/acme/api",
    branch: "main",
    runtime: "docker",
    imagePath: null,
    registryCredentialId: null,
    buildSourceId: null,
    startCommand: null,
  };

  async function typeBranch(
    user: ReturnType<typeof userEvent.setup>,
    value: string,
  ) {
    await user.click(screen.getByRole("button", { name: "Edit" }));
    const branch = screen.getByRole("combobox", { name: "Branch" });
    await user.clear(branch);
    await user.type(branch, value);
    return branch;
  }

  it("refuses a branch the repository lacks with Render's sentence, and holds Deploy until it changes", async () => {
    checkBranch.mockResolvedValueOnce({ status: "missing" });
    const user = userEvent.setup();
    render(<ServiceSourceCard {...props} />);
    const branch = await typeBranch(user, "nope");
    await user.click(screen.getByRole("button", { name: "Deploy" }));

    expect(await screen.findByText(NOT_FOUND)).toBeInTheDocument();
    // The branches the combobox already listed answer first.
    expect(checkBranch).toHaveBeenCalledWith(
      "https://github.com/acme/api",
      "nope",
      ["main", "release"],
    );
    expect(setRepo).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Deploy" })).toBeDisabled();
    expect(branch).toBeInvalid();
    expect(branch).toHaveAccessibleDescription(NOT_FOUND);

    await user.type(branch, "s");
    expect(screen.queryByText(NOT_FOUND)).not.toBeInTheDocument();
    expect(branch).toBeValid();
    expect(branch).not.toHaveAccessibleDescription();
    expect(screen.getByRole("button", { name: "Deploy" })).toBeEnabled();
  });

  it("deploys the repository's spelling of a typed branch", async () => {
    checkBranch.mockResolvedValueOnce({ status: "found", name: "release" });
    const user = userEvent.setup();
    render(<ServiceSourceCard {...props} />);
    await typeBranch(user, "Release");
    await user.click(screen.getByRole("button", { name: "Deploy" }));

    await waitFor(() =>
      expect(setRepo).toHaveBeenCalledWith("srv-1", {
        repo: "https://github.com/acme/api",
        branch: "release",
        runtime: "docker",
        deploy: true,
      }),
    );
  });

  it("says a failed lookup, and lets Deploy try again", async () => {
    checkBranch
      .mockResolvedValueOnce({ status: "failed" })
      .mockResolvedValueOnce({ status: "found", name: "dev" });
    const user = userEvent.setup();
    render(<ServiceSourceCard {...props} />);
    await typeBranch(user, "dev");
    await user.click(screen.getByRole("button", { name: "Deploy" }));

    expect(await screen.findByText(FAILED)).toBeInTheDocument();
    expect(setRepo).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Deploy" }));
    await waitFor(() =>
      expect(setRepo).toHaveBeenCalledWith(
        "srv-1",
        expect.objectContaining({ branch: "dev" }),
      ),
    );
  });

  it("keeps a typed branch when the repository cannot be read", async () => {
    const user = userEvent.setup();
    render(<ServiceSourceCard {...props} />);
    await typeBranch(user, "feature/x");
    await user.click(screen.getByRole("button", { name: "Deploy" }));

    await waitFor(() =>
      expect(setRepo).toHaveBeenCalledWith(
        "srv-1",
        expect.objectContaining({ branch: "feature/x" }),
      ),
    );
    expect(checkBranch).toHaveBeenCalledTimes(1);
  });
});

describe("ServiceSourceCard — unchanged image source (w4/275)", () => {
  const card = (repo: string | null) => (
    <ServiceSourceCard
      serviceId="srv-4"
      serviceType="web_service"
      repo={repo}
      branch={repo === null ? null : ""}
      imagePath="docker.io/library/busybox:1.37.0"
      registryCredentialId={null}
      buildSourceId={null}
      startCommand={null}
    />
  );
  const connect = () => screen.getByRole("button", { name: "Connect" });

  it.each([
    ["an empty-string repo", ""],
    ["a null repo", null],
  ])(
    "keeps Connect disabled for %s until the image really changes",
    async (_label, repo) => {
      const user = userEvent.setup();
      render(card(repo));

      await user.click(screen.getByRole("button", { name: "Edit" }));
      const input = screen.getByDisplayValue(
        "docker.io/library/busybox:1.37.0",
      );
      expect(connect()).toBeDisabled();
      expect(connect()).toHaveAccessibleDescription("No changes to connect.");

      await user.type(input, "  ");
      expect(connect()).toBeDisabled();

      await user.clear(input);
      expect(connect()).toBeDisabled();

      await user.type(input, "docker.io/library/busybox:1.36.1");
      expect(connect()).toBeEnabled();

      await user.click(screen.getByRole("button", { name: "Cancel" }));
      await user.click(screen.getByRole("button", { name: "Edit" }));
      expect(
        screen.getByDisplayValue("docker.io/library/busybox:1.37.0"),
      ).toBeInTheDocument();
      expect(connect()).toBeDisabled();
      expect(setImage).not.toHaveBeenCalled();
    },
  );

  it("keeps a refused image change open for a retry", async () => {
    const user = userEvent.setup();
    setImage.mockResolvedValueOnce({ ok: false });
    render(card(""));

    await user.click(screen.getByRole("button", { name: "Edit" }));
    const input = screen.getByDisplayValue("docker.io/library/busybox:1.37.0");
    await user.clear(input);
    await user.type(input, "docker.io/library/busybox:1.36.1");
    await user.click(connect());

    await waitFor(() =>
      expect(setImage).toHaveBeenCalledWith(
        "srv-4",
        "docker.io/library/busybox:1.36.1",
        undefined,
        true,
      ),
    );
    expect(
      screen.getByDisplayValue("docker.io/library/busybox:1.36.1"),
    ).toBeInTheDocument();
    expect(connect()).toBeEnabled();
    expect(navigate).not.toHaveBeenCalled();
  });

  it("still enables a switch from an empty-string repo image service to a repo", async () => {
    const user = userEvent.setup();
    render(card(""));

    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("tab", { name: "GitHub" }));
    await user.click(screen.getByRole("button", { name: /acme\/api/i }));
    expect(screen.getByRole("button", { name: "Deploy" })).toBeEnabled();
  });
});

// w2/m254 t008 + w4/m593: Update Source links a service to a build source and deploys.
describe("ServiceSourceCard — build sources", () => {
  const card = (buildSourceId: string | null) => (
    <ServiceSourceCard
      serviceId="srv-5"
      serviceType="web_service"
      repo={buildSourceId ? null : "https://github.com/acme/api"}
      branch={buildSourceId ? null : "main"}
      runtime="docker"
      imagePath={null}
      registryCredentialId={null}
      buildSourceId={buildSourceId}
      startCommand="node server.js"
    />
  );

  it("shows the linked build source and what it builds from", () => {
    render(card("bds-mono"));
    expect(screen.getByText("Build source")).toBeInTheDocument();
    expect(screen.getByText("Mono")).toBeInTheDocument();
    expect(screen.getByText("github.com · acme / mono")).toBeInTheDocument();
  });

  it("links a native build source with the service's start command, deploys, and navigates", async () => {
    const user = userEvent.setup();
    render(card(null));
    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("tab", { name: "Build source" }));
    await user.click(screen.getByRole("combobox", { name: "Build source" }));
    await user.click(screen.getByRole("option", { name: /Mono/ }));
    const start = screen.getByLabelText("Start Command");
    expect(start).toHaveValue("node server.js");
    await user.clear(start);
    const save = screen.getByRole("button", { name: "Deploy" });
    expect(save).toBeDisabled();
    await user.type(start, "npm start");
    await user.click(save);
    await waitFor(() =>
      expect(linkBuildSource).toHaveBeenCalledWith(
        "srv-5",
        "bds-mono",
        "npm start",
        true,
      ),
    );
    expect(navigate).toHaveBeenCalledWith({
      to: "/services/$serviceId/deploys/$deployId",
      params: { serviceId: "srv-5", deployId: "dep-bds-1" },
    });
  });

  it("sends an edited start command with its line breaks and its last space", async () => {
    const user = userEvent.setup();
    render(card(null));
    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("tab", { name: "Build source" }));
    await user.click(screen.getByRole("combobox", { name: "Build source" }));
    await user.click(screen.getByRole("option", { name: /Mono/ }));
    await user.clear(screen.getByLabelText("Start Command"));
    await user.paste("cd app\nprintf '%s' tail\\ ");
    await user.click(screen.getByRole("button", { name: "Deploy" }));
    await waitFor(() =>
      expect(linkBuildSource).toHaveBeenCalledWith(
        "srv-5",
        "bds-mono",
        "cd app\nprintf '%s' tail\\ ",
        true,
      ),
    );
  });

  it("unlinks by switching to a public Git repository", async () => {
    const user = userEvent.setup();
    render(card("bds-mono"));
    await user.click(screen.getByRole("button", { name: "Edit" }));
    expect(screen.getByRole("tab", { name: "Build source" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    const save = screen.getByRole("button", { name: "Deploy" });
    expect(save).toBeDisabled();
    await user.click(screen.getByRole("tab", { name: /Public Git/ }));
    await user.type(
      screen.getByRole("textbox", {
        name: /Git repository URL|Repository URL/,
      }),
      "https://github.com/acme/api",
    );
    await user.click(save);
    await waitFor(() =>
      expect(setRepo).toHaveBeenCalledWith("srv-5", {
        repo: "https://github.com/acme/api",
        branch: "main",
        runtime: "docker",
        deploy: true,
      }),
    );
    expect(linkBuildSource).not.toHaveBeenCalled();
  });

  it("says the list failed rather than that there are no sources", async () => {
    buildSourcesError = new Error("network");
    const user = userEvent.setup();
    render(card(null));
    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("tab", { name: "Build source" }));
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Couldn't load this workspace's build sources",
    );
  });

  it("links a Docker build source without a start command", async () => {
    const user = userEvent.setup();
    render(card(null));
    await user.click(screen.getByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("tab", { name: "Build source" }));
    await user.click(screen.getByRole("combobox", { name: "Build source" }));
    await user.click(screen.getByRole("option", { name: /Docker/ }));
    expect(screen.queryByLabelText("Start Command")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Deploy" }));
    await waitFor(() =>
      expect(linkBuildSource).toHaveBeenCalledWith(
        "srv-5",
        "bds-docker",
        undefined,
        true,
      ),
    );
  });

  it("displays linked Build Source name, kind badge, copyable ID, and Builds from source (w2/m612 t005)", () => {
    render(
      <ServiceSourceCard
        serviceId="srv-linked"
        serviceType="web_service"
        repo={null}
        branch={null}
        imagePath={null}
        registryCredentialId={null}
        buildSourceId="bds-mono"
        startCommand="node server.js"
      />,
    );
    expect(screen.getByRole("link", { name: "Mono" })).toHaveAttribute(
      "href",
      "/build-sources/bds-mono",
    );
    expect(screen.getByText("Git repository")).toBeInTheDocument();
    expect(screen.getByText("bds-mono")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Copy Build Source ID" }),
    ).toBeInTheDocument();
    expect(screen.getByText("github.com · acme / mono")).toBeInTheDocument();
  });
});

// w1/234: an image-backed service's card reads Render's Settings > Image >
// Source row, a "Source" value under "The image source for your
// <userFacingType>", in every language the dashboard ships; its loading frame
// reserves the same words. ("The image URL and credential used for your …"
// over "Image URL" is Render's Workflow service section, not a service's.)
describe("ServiceSourceCard — Image and Build settings (w1/266)", () => {
  const catalogs = { de, es, ja, ko, pt, ru, zh };
  const IMAGE = "ghcr.io/acme/app:1.2.3";
  afterEach(async () => {
    await act(async () => {
      await i18n.changeLanguage("en");
    });
  });

  function renderCard(
    serviceType: string,
    registryCredentialId: string | null = null,
  ) {
    return render(
      <ServiceSourceCard
        serviceId="srv-img"
        serviceType={serviceType}
        repo={null}
        branch={null}
        imagePath={IMAGE}
        registryCredentialId={registryCredentialId}
        buildSourceId={null}
        startCommand={null}
      />,
    );
  }

  /** The card's description and its value's label, as the card shows them. */
  function words(container: HTMLElement) {
    return {
      title: container.querySelector('[data-slot="card-title"]')?.textContent,
      description: container.querySelector('[data-slot="card-description"]')
        ?.textContent,
      label: container.querySelector("dt")?.textContent,
    };
  }

  function renderFrame(type: string) {
    return render(
      <SettingsSectionSkeleton
        section="source"
        service={{ type, repo: null, imagePath: IMAGE }}
      />,
    );
  }

  it.each([
    ["web_service", "Web Service"],
    ["private_service", "Private Service"],
    ["background_worker", "Background Worker"],
    ["cron_job", "Cron Job"],
  ])("names a %s by its type, as its frame does", (serviceType, type) => {
    const { container } = renderCard(serviceType);
    const ready = words(container);
    expect(ready).toEqual({
      title: "Image",
      description: `The image source for your ${type}`,
      label: "Source",
    });
    expect(screen.getByText(IMAGE, { selector: "dd" })).toBeInTheDocument();
    expect(screen.getByText("No credentials")).toBeInTheDocument();
    expect(words(renderFrame(serviceType).container)).toEqual(ready);
  });

  it.each([
    ["en", "Image", "Source", "The image source for your Web Service"],
    ["de", "Image", "Quelle", "Die Image-Quelle für deinen Web Service"],
    ["es", "Imagen", "Origen", "El origen de la imagen de tu Web Service"],
    ["ja", "イメージ", "ソース", "Web Service のイメージソース"],
    ["ko", "이미지", "소스", "Web Service의 이미지 소스"],
    ["pt", "Imagem", "Origem", "A origem da imagem do seu Web Service"],
    [
      "ru",
      "Образ",
      "Источник",
      "Источник образа, который использует ваш Web Service",
    ],
    ["zh", "镜像", "源代码", "你的Web 服务的镜像源"],
  ])("%s", async (lng, title, label, description) => {
    const catalog = catalogs[lng as keyof typeof catalogs];
    if (catalog) {
      i18n.addResourceBundle(lng, "translation", catalog, true, true);
    }
    await act(async () => {
      await i18n.changeLanguage(lng);
    });

    expect(words(renderCard("web_service").container)).toEqual({
      title,
      description,
      label,
    });
    expect(words(renderFrame("web_service").container)).toEqual({
      title,
      description,
      label,
    });
  });

  it("shows an attached credential by name as a read-only value", () => {
    renderCard("web_service", "rgc-private");
    expect(
      screen.getByText("Credential", { selector: "dt" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Private registry")).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).toBeNull();
  });

  it("uses Build and the same service-type help for repository and linked sources", () => {
    const repo = render(
      <ServiceSourceCard
        serviceId="srv-repo"
        serviceType="web_service"
        repo="https://github.com/acme/api"
        branch="main"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
      />,
    );
    expect(words(repo.container)).toEqual({
      title: "Build",
      description: "The build source for your Web Service",
      label: "Source",
    });

    const linked = render(
      <ServiceSourceCard
        serviceId="srv-linked"
        serviceType="web_service"
        repo={null}
        branch={null}
        imagePath={null}
        registryCredentialId={null}
        buildSourceId="bds-mono"
        startCommand="node server.js"
      />,
    );
    expect(words(linked.container)).toEqual({
      title: "Build",
      description: "The build source for your Web Service",
      label: "Build source",
    });
  });
});
