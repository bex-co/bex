import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { useOidcRecommendedProviders } from "@/features/services/hooks/use-oidc-recommendation";
import { useCachedEnvironmentFrame } from "@/features/services/hooks/use-cached-environment-frame";

// The two lists as the page's hooks hold them: each test sets whether a read
// has answered and what it listed.
const lists = vi.hoisted(() => ({
  keys: [] as Array<{ id: string; key: string; managedBy?: string | null }>,
  keysLoading: false,
  files: [] as Array<{ id: string; name: string }>,
  filesLoading: false,
}));

vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({
    keys: lists.keys,
    loading: lists.keysLoading,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealEnvVar: () => vi.fn(),
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({
    names: lists.files,
    loading: lists.filesLoading,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealSecretFile: () => vi.fn(),
}));
vi.mock("@/features/services/hooks/use-environment-draft-save", () => ({
  useEnvironmentDraftSave: () => ({ save: vi.fn(), saving: false }),
}));

import { ServiceEnvironmentEditor } from "../service-environment-editor";
import { ServiceEnvironmentSkeleton } from "@/features/services/components/service-environment-skeleton";

const keys = (n: number) =>
  Array.from({ length: n }, (_, i) => ({
    id: `KEY_${i}`,
    key: `KEY_${i}`,
    managedBy: "",
  }));

/** The editor's two cards in their loading state. */
function loadingCards() {
  const root = createRootRoute();
  const route = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => (
      <ServiceEnvironmentEditor
        serviceId="web"
        service={{
          type: "background_worker",
          repo: "https://github.com/acme/worker",
          imagePath: null,
          buildSourceId: null,
          autoDeploy: true,
          suspended: false,
        }}
      />
    ),
  });
  const router = createRouter({
    routeTree: root.addChildren([route]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

/** Each card's list as it loads, and its header action buttons. */
async function editorCards() {
  const view = loadingCards();
  await screen.findByText("Environment Variables");
  const cards = [
    ...view.container.querySelectorAll<HTMLElement>('[data-slot="card"]'),
  ];
  const result = cards.map((card) => ({
    list: card.querySelector('[data-slot="card-content"]')!.innerHTML,
    actions: card.querySelector('[data-slot="card-header"] button') !== null,
    headerActionText:
      card.querySelector('[data-slot="card-action"]')?.textContent ?? "",
  }));
  view.unmount();
  return result;
}

function frameCards(cached: ReturnType<typeof useCachedEnvironmentFrame>) {
  vi.mocked(useCachedEnvironmentFrame).mockReturnValue(cached);
  const { container, unmount } = render(<ServiceEnvironmentSkeleton />);
  const region = container.querySelector(
    '[data-skeleton-region="environment-editor"]',
  )!;
  const cards = [
    ...region.querySelectorAll<HTMLElement>('[data-slot="card"]'),
  ].map((card) => ({
    list: card.querySelector('[data-slot="card-content"]')!.innerHTML,
    actions: card.querySelector('[data-slot="card-action"]') !== null,
    headerActionText:
      card.querySelector('[data-slot="card-action"]')?.textContent ?? "",
    rows: card.querySelectorAll("[data-env-row-skeleton]").length,
    empty: card.querySelector("[data-env-empty-skeleton]"),
  }));
  unmount();
  return cards;
}

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  lists.keys = [];
  lists.keysLoading = false;
  lists.files = [];
  lists.filesLoading = false;
});

describe("the Environment cards while they load (w1/211)", () => {
  it("draws a one-variable, no-file service's own lists, in the card and in the route frame alike", async () => {
    // The lists are read (from the cache after an earlier visit); the cards
    // still wait for the providers read.
    lists.keys = keys(1);
    vi.mocked(useOidcRecommendedProviders).mockReturnValue({
      providers: [],
      loading: true,
    });
    const [env, files] = await editorCards();
    const [frameEnv, frameFiles] = frameCards({
      env: 1,
      files: 0,
      secretFilesAccess: "default",
    });

    expect(frameEnv.rows).toBe(1);
    expect(frameFiles.empty).not.toBeNull();
    expect(frameFiles.empty).toHaveTextContent("No secret files");
    // Markup for markup, so the two cannot drift.
    expect(env.list).toBe(frameEnv.list);
    expect(files.list).toBe(frameFiles.list);
    // An editable empty Secret Files card starts directly in edit mode with
    // Add secret file and Upload files in the header (w35/006).
    expect(files.actions).toBe(true);
    expect(frameFiles.actions).toBe(true);
    expect(files.headerActionText).toContain("Add secret file");
    expect(files.headerActionText).toContain("Upload files");
    expect(frameFiles.headerActionText).toContain("Add secret file");
    expect(frameFiles.headerActionText).toContain("Upload files");
    expect(frameEnv.actions).toBe(true);
    expect(frameEnv.headerActionText).toContain("Edit");
  });

  it("aligns empty-card header actions for editable vs read-only members (w35/006)", async () => {
    vi.mocked(useOidcRecommendedProviders).mockReturnValue({
      providers: [],
      loading: true,
    });
    const [env, files] = await editorCards();
    const [frameEnv, frameFiles] = frameCards({ env: 0, files: 0 });

    expect(env.list).toBe(frameEnv.list);
    expect(files.list).toBe(frameFiles.list);
    expect(env.headerActionText).toContain("Add variable");
    expect(frameEnv.headerActionText).toContain("Add variable");
    expect(files.headerActionText).toContain("Add secret file");
    expect(files.headerActionText).toContain("Upload files");
    expect(frameFiles.headerActionText).toContain("Add secret file");
    expect(frameFiles.headerActionText).toContain("Upload files");

    // Read-only member: empty cards stay out of edit mode.
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "VIEWER", canCreate: false }),
    );
    const [roEnv, roFiles] = await editorCards();
    const [roFrameEnv, roFrameFiles] = frameCards({ env: 0, files: 0 });
    expect(roEnv.headerActionText).toContain("Edit");
    expect(roFrameEnv.headerActionText).toContain("Edit");
    expect(roFiles.actions).toBe(false);
    expect(roFrameFiles.actions).toBe(false);
  });

  it("draws two variables and one secret file while no list is read", async () => {
    lists.keysLoading = true;
    lists.filesLoading = true;
    const [env, files] = await editorCards();
    const [frameEnv, frameFiles] = frameCards({});

    expect(frameEnv.rows).toBe(2);
    expect(frameFiles.rows).toBe(1);
    expect(env.list).toBe(frameEnv.list);
    expect(files.list).toBe(frameFiles.list);
    expect(files.actions).toBe(true);
    expect(frameFiles.actions).toBe(true);
  });

  it("draws a long list in Render's compact box with Show more under it", async () => {
    lists.keys = keys(12);
    lists.files = [{ id: "a.pem", name: "a.pem" }];
    vi.mocked(useOidcRecommendedProviders).mockReturnValue({
      providers: [],
      loading: true,
    });
    const [env] = await editorCards();
    const [frameEnv] = frameCards({ env: 12, files: 1 });

    expect(env.list).toBe(frameEnv.list);
    const box = document.createElement("div");
    box.innerHTML = frameEnv.list;
    expect(box.querySelector(".max-h-\\[490px\\]")).not.toBeNull();
    expect(box).toHaveTextContent("Show more");
  });

  it("lays out the empty state's frame in the ready empty state's classes", async () => {
    // Ready: nothing to wait for, no variables and no secret files.
    const view = loadingCards();
    const ready = (await screen.findByText("No secret files")).parentElement!;
    const readyParts = {
      box: ready.className,
      title: ready.children[0].className,
      body: ready.children[1].className,
    };
    expect(ready.children).toHaveLength(2);
    expect(within(ready).queryByRole("button")).toBeNull();
    view.unmount();

    const [, frameFiles] = frameCards({ env: 0, files: 0 });
    const frame = frameFiles.empty!.children[0] as HTMLElement;
    expect(frame.className).toBe(readyParts.box);
    expect(frame.children).toHaveLength(2);
    expect(frame.children[0].className.startsWith(readyParts.title)).toBe(true);
    expect(frame.children[1].className.startsWith(readyParts.body)).toBe(true);
  });
});

describe("the Environment page's introduction while it loads (w3-routine/267)", () => {
  it.each([
    ["static_site", /^Everything this site's builds read\./],
    ["web_service", /^Everything this service reads at runtime\./],
    [undefined, /^Everything this service reads at runtime\./],
  ])("reserves the page's own text for %s", (serviceType, text) => {
    vi.mocked(useCachedEnvironmentFrame).mockReturnValue({ serviceType });
    const { container } = render(<ServiceEnvironmentSkeleton />);
    expect(
      container.querySelector('[data-skeleton-region="description"]')!
        .textContent,
    ).toMatch(text);
  });
});
