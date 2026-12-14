import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  mockCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";
import { memoryStorage } from "@/test/mocks/storage";
import { useOidcRecommendedProviders } from "@/features/services/hooks/use-oidc-recommendation";
import type { OidcProvider } from "@/features/services/lib/oidc-recommendation";
import { FAKE } from "@/features/services/lib/__tests__/oidc-fakes";

// Render's Managed OIDC recommendation in a service's Environment editor
// (w1/m701): which cards show it, when, and that it reads only what the
// editor holds and changes nothing.

const save = vi.fn();
const revealEnv = vi.fn();
const revealFile = vi.fn();
let envKeys: Array<{ id: string; key: string }> = [];
let fileNames: Array<{ id: string; name: string }> = [];

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() },
}));
vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({
    keys: envKeys,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealEnvVar: () => revealEnv,
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({
    names: fileNames,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealSecretFile: () => revealFile,
}));
vi.mock("@/features/services/hooks/use-environment-draft-save", () => ({
  useEnvironmentDraftSave: () => ({ save, saving: false }),
}));
// m699's External URL warning, answered without a datastore list.
vi.mock("@/features/services/hooks/use-external-url-fix", () => ({
  useExternalUrlFix: () => "redis://red-fake:6379",
}));
const trackEvent = vi.hoisted(() => vi.fn());
vi.mock("@/common/lib/telemetry", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/common/lib/telemetry")>()),
  trackEvent,
}));

import { ServiceEnvironmentEditor } from "../service-environment-editor";

type EditorService = NonNullable<
  Parameters<typeof ServiceEnvironmentEditor>[0]["service"]
>;
const WEB: EditorService = {
  type: "web_service",
  repo: "https://github.com/acme/web",
  imagePath: null,
  buildSourceId: null,
  autoDeploy: true,
  suspended: false,
};
const STATIC: EditorService = { ...WEB, type: "static_site" };

const TITLE = "Use OIDC for more secure authentication";

function enable(providers: OidcProvider[], loading = false) {
  vi.mocked(useOidcRecommendedProviders).mockReturnValue({
    providers,
    loading,
  });
}

function renderEditor(
  service: EditorService | null = WEB,
  externalUrlScope?: { ownerId: string; region: string },
) {
  const root = createRootRoute();
  const route = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => (
      <ServiceEnvironmentEditor
        serviceId="srv-web"
        service={service}
        externalUrlScope={externalUrlScope}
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

/** The card a heading names. */
async function card(title: string) {
  const heading = await screen.findByRole("heading", { name: title });
  return heading.closest<HTMLElement>("[data-slot=card]")!;
}

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  envKeys = [
    { id: "OPENAI_API_KEY", key: "OPENAI_API_KEY" },
    { id: "PORT", key: "PORT" },
  ];
  fileNames = [{ id: "notes.txt", name: "notes.txt" }];
  save.mockReset().mockResolvedValue({ rolledOut: false });
  revealEnv.mockReset().mockResolvedValue("not-a-key");
  revealFile.mockReset().mockResolvedValue("plain text");
  trackEvent.mockReset();
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("ServiceEnvironmentEditor: the OIDC recommendation", () => {
  it("shows under the variables card for a saved key's name, for an enabled provider", async () => {
    enable(["openai", "aws"]);
    renderEditor();
    const variables = await card("Environment Variables");
    expect(within(variables).getByText(TITLE)).toBeInTheDocument();
    expect(
      within(variables).getByRole("link", { name: "Set up OIDC" }),
    ).toHaveAttribute("href", "https://bex.co/docs/platform/oidc#openai-setup");
    // The banner sits after the rows, as Render's does.
    const rows = within(variables).getByText("PORT");
    expect(
      rows.compareDocumentPosition(within(variables).getByRole("status")) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(within(await card("Secret Files")).queryByText(TITLE)).toBeNull();
  });

  it("names only the providers bex-api enables, and none while it enables none", async () => {
    envKeys = [
      { id: "OPENAI_API_KEY", key: "OPENAI_API_KEY" },
      { id: "AWS_ACCESS_KEY_ID", key: "AWS_ACCESS_KEY_ID" },
    ];
    enable(["aws"]);
    const { unmount } = renderEditor();
    expect(
      await screen.findByText(/long-lived AWS keys\./),
    ).toBeInTheDocument();
    unmount();

    enable([]);
    renderEditor();
    await card("Environment Variables");
    expect(screen.queryByText(TITLE)).toBeNull();
  });

  it("never shows before the service's kind is known", async () => {
    enable(["openai", "anthropic", "aws", "gcp"]);
    renderEditor(null);
    await card("Environment Variables");
    expect(screen.getByText("OPENAI_API_KEY")).toBeInTheDocument();
    expect(screen.queryByText(TITLE)).toBeNull();
  });

  // Render turns it off on a static site's editable cards alone: its
  // read-only cards, for a member who may not change the values, show it
  // (w1/212).
  it("on a static site, shows only for a member who may not change the values", async () => {
    enable(["openai", "anthropic", "aws", "gcp"]);
    const { unmount } = renderEditor(STATIC);
    await card("Environment Variables");
    expect(screen.getByText("OPENAI_API_KEY")).toBeInTheDocument();
    expect(screen.queryByText(TITLE)).toBeNull();
    unmount();

    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    renderEditor(STATIC);
    const variables = await card("Environment Variables");
    expect(
      within(variables).getByText(/long-lived OpenAI API keys\./),
    ).toBeVisible();
    expect(within(await card("Secret Files")).queryByText(TITLE)).toBeNull();
    // A static site's cards read the list, so they wait for it.
    for (const args of vi.mocked(useOidcRecommendedProviders).mock.calls) {
      expect(args).toEqual([false]);
    }
  });

  // A role still being checked is not a denial: the banner waits for the
  // answer rather than showing and going.
  it("on a static site, shows none while the role is being checked", async () => {
    enable(["openai"]);
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canCreate: false, loaded: false, loading: true }),
    );
    renderEditor(STATIC);
    await card("Environment Variables");
    expect(screen.getByText("OPENAI_API_KEY")).toBeInTheDocument();
    expect(screen.queryByText(TITLE)).toBeNull();
  });

  // Before the service's kind is known the editor reads the providers
  // ahead, so the cards wait for the same read whatever it later shows.
  it("reads the enabled list ahead, before the service's kind is known", async () => {
    enable(["openai", "anthropic", "aws", "gcp"]);
    renderEditor(null);
    await card("Environment Variables");

    expect(
      vi.mocked(useOidcRecommendedProviders).mock.calls.length,
    ).toBeGreaterThan(0);
    for (const args of vi.mocked(useOidcRecommendedProviders).mock.calls) {
      expect(args).toEqual([false]);
    }
  });

  it("shows under the secret files card for a service account's key file", async () => {
    envKeys = [];
    fileNames = [{ id: "gcp-sa.json", name: "gcp-sa.json" }];
    enable(["gcp"]);
    renderEditor();
    const files = await card("Secret Files");
    expect(
      within(files).getByText(/long-lived Google Cloud keys\./),
    ).toBeVisible();
    expect(
      within(await card("Environment Variables")).queryByText(TITLE),
    ).toBeNull();
  });

  it("keeps both cards in their frame until the enabled providers are read", async () => {
    enable([], true);
    renderEditor();
    await card("Environment Variables");
    expect(screen.queryByText("OPENAI_API_KEY")).toBeNull();
    expect(screen.queryByText("notes.txt")).toBeNull();
  });

  it("judges a typed value in the draft, its class beating its key name", async () => {
    envKeys = [];
    enable(["openai", "anthropic"]);
    const user = userEvent.setup();
    renderEditor();
    await user.click(
      await screen.findByRole("button", { name: "Add variable" }),
    );
    await user.type(screen.getByRole("textbox", { name: "Key" }), "LLM_KEY");
    expect(screen.queryByText(TITLE)).toBeNull();
    // A pasted value, as a user moving a key in would.
    await user.click(
      screen.getByRole("textbox", { name: "Value for LLM_KEY" }),
    );
    await user.paste(FAKE.anthropic);
    expect(
      await screen.findByText(/long-lived Anthropic API keys\./),
    ).toBeInTheDocument();

    // An OpenRouter key under an OpenAI name is another provider's.
    const key = screen.getByRole("textbox", { name: "Key" });
    await user.clear(key);
    await user.type(key, "OPENAI_API_KEY");
    const value = screen.getByRole("textbox", {
      name: "Value for OPENAI_API_KEY",
    });
    await user.clear(value);
    await user.click(value);
    await user.paste(FAKE.openRouter);
    await waitFor(() => expect(screen.queryByText(TITLE)).toBeNull());
  });

  it("a revealed value counts in the read view", async () => {
    envKeys = [{ id: "SECRET", key: "SECRET" }];
    revealEnv.mockResolvedValue(FAKE.aws);
    enable(["aws"]);
    const user = userEvent.setup();
    renderEditor();
    await card("Environment Variables");
    expect(screen.queryByText(TITLE)).toBeNull();
    await user.click(screen.getByRole("button", { name: "Reveal SECRET" }));
    expect(await screen.findByText(/long-lived AWS keys\./)).toBeVisible();
  });

  // The External URL warning (w1/m699) sits inside its row; the
  // recommendation sits under the whole list, so the two never share a row.
  it("sits under the rows, apart from a row's External URL warning", async () => {
    envKeys = [{ id: "OPENAI_API_KEY", key: "OPENAI_API_KEY" }];
    enable(["openai"]);
    const user = userEvent.setup();
    renderEditor(WEB, { ownerId: "tea-own", region: "oregon" });
    await user.click(
      within(await card("Environment Variables")).getByRole("button", {
        name: "Edit",
      }),
    );
    await user.click(screen.getByRole("button", { name: "Add variable" }));
    await user.type(
      screen.getAllByRole("textbox", { name: "Key" }).at(-1)!,
      "REDIS_URL",
    );
    await user.click(
      screen.getByRole("textbox", { name: "Value for REDIS_URL" }),
    );
    await user.paste("rediss://red-fake:fake@red-fake.kv.bex.test:6379");
    const useInternal = await screen.findByRole("button", {
      name: "Use Internal URL",
    });
    const banner = screen.getByRole("status");
    expect(banner).toHaveTextContent(TITLE);
    // The warning is inside the row that holds the URL; the banner is in no
    // row, after the last one.
    const row = screen
      .getByRole("textbox", { name: "Value for REDIS_URL" })
      .closest<HTMLElement>(".grid")!;
    expect(row).toContainElement(useInternal);
    expect(row).not.toContainElement(banner);
    expect(
      row.compareDocumentPosition(banner) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    const list = row.parentElement!;
    expect(list).not.toContainElement(banner);
  });

  it("dismissing changes no variable, saves nothing and starts no edit", async () => {
    enable(["openai"]);
    const user = userEvent.setup();
    renderEditor();
    await user.click(await screen.findByRole("button", { name: "Dismiss" }));
    expect(screen.queryByText(TITLE)).toBeNull();
    expect(save).not.toHaveBeenCalled();
    expect(screen.getByText("OPENAI_API_KEY")).toBeInTheDocument();
    expect(
      within(await card("Environment Variables")).getByRole("button", {
        name: "Edit",
      }),
    ).toBeEnabled();
    expect(screen.queryByText(/unsaved/i)).toBeNull();
  });

  // The check runs on values in the browser alone (w1/m701): the providers
  // read takes nothing from the cards, and nothing is fetched, logged or
  // counted when a credential-shaped value appears.
  it("sends, logs and counts nothing about what the cards hold", async () => {
    const fetchSpy = vi.fn();
    vi.stubGlobal("fetch", fetchSpy);
    const consoleSpies = (
      ["log", "info", "warn", "error", "debug"] as const
    ).map((method) => vi.spyOn(console, method));
    const beacon = vi.fn();
    Object.defineProperty(navigator, "sendBeacon", {
      value: beacon,
      configurable: true,
    });
    envKeys = [];
    enable(["openai", "anthropic", "aws", "gcp"]);
    const user = userEvent.setup();
    renderEditor();
    await user.click(
      await screen.findByRole("button", { name: "Add variable" }),
    );
    await user.type(screen.getByRole("textbox", { name: "Key" }), "TOKEN");
    await user.click(screen.getByRole("textbox", { name: "Value for TOKEN" }));
    await user.paste(FAKE.openai);
    expect(await screen.findByText(TITLE)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Dismiss" }));

    // Every call the providers read got is the skip flag alone.
    for (const args of vi.mocked(useOidcRecommendedProviders).mock.calls) {
      expect(args).toEqual([false]);
    }
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(beacon).not.toHaveBeenCalled();
    expect(trackEvent).not.toHaveBeenCalled();
    const said = JSON.stringify(consoleSpies.map((spy) => spy.mock.calls));
    expect(said).not.toContain(FAKE.openai.slice(0, 12));
    expect(said).not.toContain("T3Blbk");
    for (const spy of consoleSpies) spy.mockRestore();
    // What the browser keeps is the provider's id, never the value.
    expect(localStorage.getItem("bex-oidc-recommendation-dismissed")).toBe(
      '["openai"]',
    );
  });
});
