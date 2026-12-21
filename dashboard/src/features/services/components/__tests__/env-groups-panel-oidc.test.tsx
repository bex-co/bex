import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { EnvGroupView } from "@/features/env-groups/types";
import { memoryStorage } from "@/test/mocks/storage";
import { useOidcRecommendedProviders } from "@/features/services/hooks/use-oidc-recommendation";
import type { OidcProvider } from "@/features/services/lib/oidc-recommendation";

// Render's Managed OIDC recommendation under each environment group linked
// on a service's Environment page (w1/212): Render draws a linked group's
// variables and files as read-only tables, each judged by its names under
// its own banner, on every kind of service, static sites included.

const revealEnv = vi.fn();
const revealFile = vi.fn();
const revealGroupVar = vi.fn();
const revealGroupFile = vi.fn();
let groups: EnvGroupView[] = [];
let serviceType = "web_service";

vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: (id: string) => ({
    service: {
      id,
      name: id,
      type: serviceType,
      repo: "https://github.com/acme/web",
      imagePath: null,
      buildSourceId: null,
      autoDeploy: false,
      suspended: false,
      environmentId: null,
      linkedEnvGroupIds: groups
        .filter((group) => group.serviceLinks.includes(id))
        .map((group) => group.id),
    },
    loading: false,
    error: undefined,
    refetch: vi.fn().mockResolvedValue([]),
  }),
}));
vi.mock("@/features/env-groups/hooks/use-env-group-scope-index", () => {
  const scope = {
    projects: [],
    environments: [],
    byId: new Map(),
    serviceEnvironmentById: new Map(),
    loading: false,
    ready: true,
    error: undefined,
    retry: vi.fn(),
  };
  return {
    useEnvGroupScopeIndex: () => scope,
    useWorkspaceEnvironmentIndex: () => scope,
  };
});
vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({
    keys: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealEnvVar: () => revealEnv,
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({
    names: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useRevealSecretFile: () => revealFile,
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => vi.fn(),
}));
vi.mock(
  "@/features/env-groups/hooks/use-env-groups",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/env-groups/hooks/use-env-groups")
    >()),
    useEnvGroups: () => ({
      groups,
      loading: false,
      error: undefined,
      refetch: vi.fn().mockResolvedValue(groups),
    }),
  }),
);
vi.mock("@/features/env-groups/hooks/use-env-group-mutations", () => ({
  useRevealEnvGroupVar: () => revealGroupVar,
  useRevealEnvGroupSecretFile: () => revealGroupFile,
  useEnvGroupMutations: () => ({
    deleteGroup: vi.fn(),
    linkGroup: vi.fn(),
    unlinkGroup: vi.fn(),
    busy: false,
  }),
}));

import { EnvGroupsPanel } from "@/features/services/components/env-groups-panel";

const TITLE = "Use OIDC for more secure authentication";

function group(
  id: string,
  over: Partial<Pick<EnvGroupView, "envVarKeys" | "secretFileNames">> & {
    linked?: boolean;
  } = {},
): EnvGroupView {
  return {
    id,
    name: id,
    ownerId: "tea-1",
    environmentId: null,
    createdAt: null,
    updatedAt: null,
    revision: null,
    availability: null,
    serviceLinks: over.linked === false ? [] : ["srv-web"],
    envVarKeys: over.envVarKeys ?? [],
    secretFileNames: over.secretFileNames ?? [],
  };
}

function enable(providers: OidcProvider[], loading = false) {
  vi.mocked(useOidcRecommendedProviders).mockReturnValue({
    providers,
    loading,
  });
}

/** A group's row, by the link its name is. */
function row(name: string) {
  return screen.getByRole("link", { name }).closest<HTMLElement>("li")!;
}

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  revealEnv.mockReset();
  revealFile.mockReset();
  revealGroupVar.mockReset();
  revealGroupFile.mockReset();
  serviceType = "web_service";
  groups = [
    group("ai-keys", { envVarKeys: ["OPENAI_API_KEY", "PORT"] }),
    group("plain", { envVarKeys: ["LOG_LEVEL"] }),
  ];
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("EnvGroupsPanel: the OIDC recommendation under a linked group", () => {
  it("shows under a linked group holding OPENAI_API_KEY, after its keys", () => {
    enable(["openai"]);
    render(<EnvGroupsPanel serviceId="srv-web" />);

    const linked = row("ai-keys");
    const banner = within(linked).getByRole("status");
    expect(banner).toHaveTextContent(TITLE);
    expect(banner).toHaveTextContent(/long-lived OpenAI API keys\./);
    expect(
      within(banner).getByRole("link", { name: "Set up OIDC" }),
    ).toHaveAttribute("href", "https://bex.co/docs/platform/oidc#openai-setup");
    // Under the group's keys, as Render's sits under its table.
    expect(
      within(linked).getByText("PORT").compareDocumentPosition(banner) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    // Only the group that holds the key gets one.
    expect(within(row("plain")).queryByText(TITLE)).toBeNull();
    expect(screen.getAllByText(TITLE)).toHaveLength(1);
  });

  it("shows none for a provider bex-api does not enable", () => {
    enable(["aws", "anthropic", "gcp"]);
    const { unmount } = render(<EnvGroupsPanel serviceId="srv-web" />);
    expect(within(row("ai-keys")).getByText("OPENAI_API_KEY")).toBeVisible();
    expect(screen.queryByText(TITLE)).toBeNull();
    unmount();

    // None enabled, as on production until w1/m701 t007.
    enable([]);
    render(<EnvGroupsPanel serviceId="srv-web" />);
    expect(within(row("ai-keys")).getByText("OPENAI_API_KEY")).toBeVisible();
    expect(screen.queryByText(TITLE)).toBeNull();
  });

  it("shows on a static site's linked groups too", () => {
    serviceType = "static_site";
    enable(["openai"]);
    render(<EnvGroupsPanel serviceId="srv-web" />);
    expect(within(row("ai-keys")).getByRole("status")).toHaveTextContent(
      /long-lived OpenAI API keys\./,
    );
  });

  it("shows none under a group only available to link", () => {
    groups = [
      group("ai-keys", { envVarKeys: ["OPENAI_API_KEY"], linked: false }),
    ];
    enable(["openai"]);
    render(<EnvGroupsPanel serviceId="srv-web" />);
    expect(within(row("ai-keys")).getByText("OPENAI_API_KEY")).toBeVisible();
    expect(screen.queryByText(TITLE)).toBeNull();
  });

  // Render's two tables: the variables' banner, then the files'.
  it("judges the variables and the secret files apart, a banner each", () => {
    groups = [
      group("cloud", {
        envVarKeys: ["AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"],
        secretFileNames: ["gcp-service-account.json"],
      }),
    ];
    enable(["aws", "gcp"]);
    render(<EnvGroupsPanel serviceId="srv-web" />);
    const banners = within(row("cloud")).getAllByRole("status");
    expect(banners.map((banner) => banner.textContent)).toEqual([
      expect.stringMatching(/long-lived AWS keys\./),
      expect.stringMatching(/long-lived Google Cloud keys\./),
    ]);
  });

  it("a temporary AWS credential in the group drops AWS", () => {
    groups = [
      group("aws", {
        envVarKeys: [
          "AWS_ACCESS_KEY_ID",
          "AWS_SECRET_ACCESS_KEY",
          "AWS_SESSION_TOKEN",
        ],
      }),
    ];
    enable(["aws"]);
    render(<EnvGroupsPanel serviceId="srv-web" />);
    expect(within(row("aws")).getByText("AWS_SESSION_TOKEN")).toBeVisible();
    expect(screen.queryByText(TITLE)).toBeNull();
  });

  it("keeps the lists in their frame until the enabled providers are read", () => {
    enable(["openai"], true);
    const { container } = render(<EnvGroupsPanel serviceId="srv-web" />);
    expect(screen.queryByText("ai-keys")).toBeNull();
    expect(
      container.querySelector("[data-env-groups-skeleton=service]"),
    ).not.toBeNull();
  });

  // The names alone decide here: the card loads no value, and the providers
  // read takes nothing from the groups.
  it("loads no value and sends nothing about the groups", () => {
    enable(["openai"]);
    render(<EnvGroupsPanel serviceId="srv-web" />);
    expect(screen.getByText(TITLE)).toBeInTheDocument();
    expect(revealEnv).not.toHaveBeenCalled();
    expect(revealFile).not.toHaveBeenCalled();
    expect(revealGroupVar).not.toHaveBeenCalled();
    expect(revealGroupFile).not.toHaveBeenCalled();
    for (const args of vi.mocked(useOidcRecommendedProviders).mock.calls) {
      expect(args).toEqual([false]);
    }
  });

  it("dismissing hides it and changes nothing in the group", async () => {
    enable(["openai"]);
    const user = userEvent.setup();
    render(<EnvGroupsPanel serviceId="srv-web" />);
    await user.click(screen.getByRole("button", { name: "Dismiss" }));
    expect(screen.queryByText(TITLE)).toBeNull();
    expect(within(row("ai-keys")).getByText("OPENAI_API_KEY")).toBeVisible();
    expect(localStorage.getItem("bex-oidc-recommendation-dismissed")).toBe(
      '["openai"]',
    );
  });
});
