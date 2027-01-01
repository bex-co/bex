import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import i18n from "@/i18n/init";
import { SERVICE_TYPE_LABEL } from "@/features/services/lib/service-type";
import { GlobalSearchDialog } from "../global-search-dialog";
import { NAV_GROUPS, visibleNavGroups } from "../dashboard-nav";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { a11yViolations } from "@/test/axe";
import { mockCapabilities } from "@/test/mocks/capabilities";

// The dialog resolves resources through its feature hooks + the router; mock
// them so the test drives only the service-result rendering. Only services are
// populated (with distinct types); the other kinds stay empty.
const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async () => ({
  Link: (await import("@/test/mocks/navigating-link")).linkThrough(navigate),
}));
// The caller's role as the capability check last answered (null: unknown).
const role = vi.hoisted(() => ({ admin: true as boolean | null }));
vi.mock("@/features/capabilities/hooks/use-workspace-admin", () => ({
  useWorkspaceAdmin: () => role.admin,
}));
// The documents bex offers: none, unless a test says so.
const offered = vi.hoisted(() => ({ documents: [] as { id: string }[] }));
vi.mock("@/features/documents/hooks/use-documents", () => ({
  useDocuments: () => offered,
}));
// Mutable per test: each list carries its rows and whether its first read is
// still pending.
const lists = vi.hoisted(() => ({
  services: {
    rows: [] as object[],
    loading: false,
    error: undefined as unknown,
  },
  databases: {
    rows: [] as object[],
    loading: false,
    error: undefined as unknown,
  },
  keyValues: {
    rows: [] as object[],
    loading: false,
    error: undefined as unknown,
  },
  projects: {
    rows: [] as object[],
    loading: false,
    error: undefined as unknown,
  },
  envGroups: {
    rows: [] as object[],
    loading: false,
    error: undefined as unknown,
  },
  blueprints: {
    rows: [] as object[],
    loading: false,
    error: undefined as unknown,
  },
  buildSources: {
    rows: [] as object[],
    loading: false,
    error: undefined as unknown,
  },
  webhooks: {
    rows: [] as object[],
    loading: false,
    error: undefined as unknown,
  },
  sandboxGroups: {
    rows: [] as object[],
    loading: false,
    error: undefined as unknown,
  },
}));
// The options each polling list hook was last read with.
const pollOptions = vi.hoisted(() => new Map<string, unknown>());
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: (options?: unknown) => {
    pollOptions.set("useServices", options);
    return {
      services: lists.services.rows.map((row) => ({
        phase: "Running",
        ...row,
      })),
      loading: lists.services.loading,
      error: lists.services.error,
    };
  },
}));
vi.mock("@/features/databases/hooks/use-databases", () => ({
  useDatabases: (options?: unknown) => {
    pollOptions.set("useDatabases", options);
    return {
      databases: lists.databases.rows.map((row) => ({
        status: "available",
        ...row,
      })),
      loading: lists.databases.loading,
      error: lists.databases.error,
    };
  },
}));
vi.mock("@/features/keyvalue/hooks/use-key-values", () => ({
  useKeyValues: (options?: unknown) => {
    pollOptions.set("useKeyValues", options);
    return {
      keyValues: lists.keyValues.rows.map((row) => ({
        status: "available",
        ...row,
      })),
      loading: lists.keyValues.loading,
      error: lists.keyValues.error,
    };
  },
}));
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: (options?: unknown) => {
    pollOptions.set("useProjects", options);
    return {
      projects: lists.projects.rows,
      loading: lists.projects.loading,
      error: lists.projects.error,
    };
  },
}));
vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroups: (options?: unknown) => {
    pollOptions.set("useEnvGroups", options);
    return {
      groups: lists.envGroups.rows,
      loading: lists.envGroups.loading,
      error: lists.envGroups.error,
    };
  },
}));
vi.mock("@/features/blueprints/hooks/use-blueprints", () => ({
  useBlueprints: (options?: unknown) => {
    pollOptions.set("useBlueprints", options);
    return {
      blueprints: lists.blueprints.rows,
      loading: lists.blueprints.loading,
      error: lists.blueprints.error,
    };
  },
}));
vi.mock("@/features/build-sources/hooks/use-build-sources-list", () => ({
  useBuildSourcesList: () => ({
    buildSources: lists.buildSources.rows,
    loading: lists.buildSources.loading,
    error: lists.buildSources.error,
  }),
}));
vi.mock("@/features/webhooks/hooks/use-webhooks", () => ({
  useWebhooks: (options?: unknown) => {
    pollOptions.set("useWebhooks", options);
    return {
      endpoints: lists.webhooks.rows.map((row) => ({ enabled: true, ...row })),
      loading: lists.webhooks.loading,
      error: lists.webhooks.error,
    };
  },
}));
vi.mock("@/features/sandbox-groups/hooks/use-sandbox-groups", () => ({
  useSandboxGroups: () => ({
    groups: lists.sandboxGroups.rows,
    loading: lists.sandboxGroups.loading,
    error: lists.sandboxGroups.error,
  }),
}));

// Where each resource is, and the environments; null until it is read.
const NOWHERE = vi.hoisted(() => ({ projects: [], environments: [] }));
const where = vi.hoisted(() => ({
  placement: null as object | null,
  error: undefined as unknown,
}));
vi.mock("@/features/environments/hooks/use-workspace-placement", () => ({
  useWorkspacePlacement: () => ({
    placement: where.placement,
    error: where.error,
  }),
}));

// The sidebar's feature gates, mutable per test (w21/031). `router` is what
// useRouterNavAvailable answers: the flag AND the companion-service probe
// (w21/042), which has its own test.
const flags = vi.hoisted(() => ({ agents: true, router: true }));
vi.mock("@/config/use-growthbook", () => ({
  useAgentsFeatureEnabled: () => flags.agents,
}));
vi.mock("../use-router-nav-available", () => ({
  useRouterNavAvailable: () => flags.router,
}));

const SERVICES = [
  { id: "srv-web", name: "web-app", type: "web_service" },
  { id: "srv-cron", name: "nightly", type: "cron_job" },
  { id: "srv-priv", name: "internal-api", type: "private_service" },
];

beforeEach(() => {
  navigate.mockReset();
  pollOptions.clear();
  role.admin = true;
  where.placement = NOWHERE;
  where.error = undefined;
  flags.agents = true;
  flags.router = true;
  for (const list of Object.values(lists)) {
    list.rows = [];
    list.loading = false;
    list.error = undefined;
  }
  lists.services.rows = SERVICES;
});

function typeQuery(value: string) {
  const input = screen.getByRole("combobox");
  input.focus();
  fireEvent.change(input, { target: { value } });
  return input;
}

describe("GlobalSearchDialog", () => {
  // w4/049: the palette must name each service by its specific type + icon, not
  // collapse every service to a generic "Service" + Globe (sibling of w4/047).
  it("labels each service result by its specific type, not a generic Service", () => {
    render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
    typeQuery("srv-");

    expect(screen.getByText("Web Service")).toBeInTheDocument();
    expect(screen.getByText("Cron Job")).toBeInTheDocument();
    expect(screen.getByText("Private Service")).toBeInTheDocument();
    // The generic collapse label must be gone.
    expect(screen.queryByText("Service")).not.toBeInTheDocument();

    // Per-type icons replace the old hardcoded Globe2: the cron row gets a
    // clock, and no result carries the old generic glyph. cmdk portals the
    // dialog to document.body, so query the whole document, not the root.
    expect(document.querySelector(".lucide-clock")).not.toBeNull();
    expect(document.querySelector(".lucide-globe-2")).toBeNull();
  });

  // w36/m1148: opening the palette starts no background poll. Each list is read
  // once more as it opens (w39/m8); the projects come with their placement.
  it("reads every resource list without polling", () => {
    render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
    expect(Object.fromEntries(pollOptions)).toEqual({
      useServices: { poll: false, refresh: true },
      useDatabases: { poll: false, refresh: true },
      useKeyValues: { poll: false, refresh: true },
      useProjects: { poll: false },
      useEnvGroups: { poll: false, refresh: true },
      useBlueprints: { poll: false, refresh: true },
      useWebhooks: { poll: false, refresh: true },
    });
  });

  // w21/031: the palette's pages come from the sidebar's own list behind the
  // same gates, so a sidebar destination is never missing from ⌘K.
  describe("Navigation follows the sidebar (w21/031)", () => {
    /** Whether searching for a page by its name offers it. */
    const offers = (label: string) => {
      typeQuery(label);
      return screen.queryByRole("option", { name: label }) !== null;
    };

    it("finds every enabled sidebar destination plus the two Settings entries", () => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      const expected = visibleNavGroups(NAV_GROUPS, {
        agentsEnabled: true,
        routerAvailable: true,
      })
        .flatMap((group) => group.items)
        .map((item) => i18n.t(item.labelKey))
        .filter((label) => label !== i18n.t("common.navSettings"));
      for (const label of expected) {
        expect(offers(label), label).toBe(true);
      }
      expect(offers("Workspace Settings")).toBe(true);
      expect(offers("Account Settings")).toBe(true);
    });

    // w9/m620: Billing is a destination only for a role that may view
    // billing details (Admin, Developer, Billing), as on Render.
    it("drops Billing for a role confirmed unable to view billing details, and keeps it while checking", () => {
      const billing = (flags: { billingDenied?: boolean }) =>
        visibleNavGroups(NAV_GROUPS, {
          agentsEnabled: true,
          routerAvailable: true,
          ...flags,
        })
          .flatMap((group) => group.items)
          .some((item) => item.to === "/billing");
      expect(billing({})).toBe(true);
      expect(billing({ billingDenied: false })).toBe(true);
      expect(billing({ billingDenied: true })).toBe(false);

      vi.mocked(useCapabilities).mockReturnValue(
        mockCapabilities({ role: "CONTRIBUTOR", canViewBilling: false }),
      );
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      expect(offers(i18n.t("common.navUsage"))).toBe(false);
      vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
    });

    it("finds Agents and Automations by name, in en and zh", async () => {
      const { rerender } = render(
        <GlobalSearchDialog open onOpenChange={vi.fn()} />,
      );
      fireEvent.change(screen.getByRole("combobox"), {
        target: { value: "agents" },
      });
      expect(
        screen.getByRole("option", { name: /Agents/ }),
      ).toBeInTheDocument();
      fireEvent.change(screen.getByRole("combobox"), {
        target: { value: "automations" },
      });
      expect(
        screen.getByRole("option", { name: /Automations/ }),
      ).toBeInTheDocument();

      await act(async () => {
        await i18n.changeLanguage("zh");
      });
      rerender(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      fireEvent.change(screen.getByRole("combobox"), {
        target: { value: "智能体" },
      });
      expect(
        screen.getByRole("option", { name: /智能体/ }),
      ).toBeInTheDocument();
      await act(async () => {
        await i18n.changeLanguage("en");
      });
    });

    it("hides Agents, Automations and Router when their flags are off", () => {
      flags.agents = false;
      flags.router = false;
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      expect(["Agents", "Automations", "Router"].filter(offers)).toEqual([]);
    });

    // w21/042: Router is offered only where the sidebar offers it. With the
    // gate closed (flag off, or the companion service absent) searching for it
    // finds nothing; with it open the page is there.
    it("finds Router only where the workspace is offered it", () => {
      flags.router = false;
      const { unmount } = render(
        <GlobalSearchDialog open onOpenChange={vi.fn()} />,
      );
      fireEvent.change(screen.getByRole("combobox"), {
        target: { value: "router" },
      });
      expect(screen.queryByRole("option", { name: /Router/ })).toBeNull();
      unmount();

      flags.router = true;
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      fireEvent.change(screen.getByRole("combobox"), {
        target: { value: "router" },
      });
      expect(
        screen.getByRole("option", { name: /Router/ }),
      ).toBeInTheDocument();
    });
  });

  // w21/018: a renamed service's original name sits beside the current one with
  // real whitespace, so the option's accessible name does not glue them.
  it("separates a renamed service's names in its accessible name", () => {
    lists.services.rows = [
      {
        id: "srv-r",
        name: "eden-dash-v3",
        immutableName: "block-eden-mono",
        type: "web_service",
      },
    ];
    render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
    typeQuery("eden-dash");
    expect(
      screen.getByRole("option", { name: /eden-dash-v3 block-eden-mono/ }),
    ).toBeInTheDocument();
  });

  // w4/229: with cached, unrelated services and a Blueprint list still on its
  // first read, "discourse" declared "No matching pages or resources." until
  // the Blueprint arrived.
  const EMPTY = "No matching pages or resources.";
  const MATCHES = {
    services: { id: "srv-d", name: "discourse-web", type: "web_service" },
    databases: { id: "dpg-d", name: "discourse-db" },
    keyValues: { id: "red-d", name: "discourse-cache" },
    projects: {
      id: "prj-d",
      name: "discourse-project",
      serviceIds: [],
      databaseIds: [],
      keyValueIds: [],
    },
    envGroups: { id: "evg-d", name: "discourse-env" },
    blueprints: { id: "blp-d", name: "discourse_docker" },
    buildSources: {
      id: "bds-d",
      name: "discourse-build",
      kind: "git",
      git: { repoUrl: "https://github.com/acme/discourse", branch: "main" },
      image: null,
    },
    webhooks: { id: "whk-d", name: "discourse-hook" },
    sandboxGroups: { id: "sbg-d", name: "discourse-boxes" },
  } as const;

  const environment = (
    id: string,
    name: string,
    serviceIds: string[] = [],
  ) => ({
    id,
    name,
    projectId: "prj-1",
    serviceIds,
    databaseIds: [] as string[],
    keyValueIds: [] as string[],
    envGroupIds: [] as string[],
  });

  it.each(Object.keys(MATCHES) as (keyof typeof MATCHES)[])(
    "shows Loading, never the empty message, while %s is pending — then its match",
    (kind) => {
      lists[kind].loading = true;
      const { rerender } = render(
        <GlobalSearchDialog open onOpenChange={vi.fn()} />,
      );
      const input = typeQuery("discourse");

      expect(screen.getByText("Loading…")).toBeInTheDocument();
      expect(screen.queryByText(EMPTY)).toBeNull();

      lists[kind].loading = false;
      lists[kind].rows = [...lists[kind].rows, MATCHES[kind]];
      rerender(<GlobalSearchDialog open onOpenChange={vi.fn()} />);

      expect(screen.getByText(MATCHES[kind].name)).toBeInTheDocument();
      expect(screen.queryByText("Loading…")).toBeNull();
      expect(screen.queryByText(EMPTY)).toBeNull();
      expect(input).toHaveValue("discourse");
      expect(input).toHaveFocus();
    },
  );

  it("shows Loading, never the empty message, while the environments are pending", () => {
    where.placement = null;
    const { rerender } = render(
      <GlobalSearchDialog open onOpenChange={vi.fn()} />,
    );
    typeQuery("staging");
    expect(screen.getByText("Loading…")).toBeInTheDocument();
    expect(screen.queryByText(EMPTY)).toBeNull();

    where.error = codedGraphQLError("FORBIDDEN");
    rerender(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
    expect(screen.getByText(EMPTY)).toBeInTheDocument();

    where.error = new Error("Failed to fetch");
    rerender(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
    expect(
      screen.getByText("Some resources couldn't be loaded."),
    ).toBeInTheDocument();
    expect(screen.queryByText(EMPTY)).toBeNull();
  });

  it("keeps an already-matching cached row selectable beside Loading", () => {
    lists.blueprints.loading = true;
    render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
    typeQuery("web-app");

    const row = screen.getByRole("option", { name: /web-app/ });
    expect(row).toHaveAttribute("aria-selected", "true");
    expect(row).not.toHaveAttribute("aria-disabled", "true");
    expect(screen.getByRole("option", { name: "Loading…" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    expect(screen.queryByText(EMPTY)).toBeNull();
  });

  it("declares no matches only once every list has settled", () => {
    render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
    typeQuery("QA_NO_MATCH");

    expect(screen.getByText(EMPTY)).toBeInTheDocument();
    expect(screen.queryByText("Loading…")).toBeNull();
    // No floating heading beside it (w6/046).
    expect(document.querySelector("[cmdk-group-heading]")).toBeNull();
  });

  it("says when a list could not be loaded, beside the matches from the others (w39/m1)", () => {
    const incomplete = "Some resources couldn't be loaded.";
    lists.services.error = new Error("Failed to fetch");
    lists.databases.rows = [{ id: "dpg-1", name: "orders" }];
    render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
    typeQuery("orders");
    expect(screen.getByText("orders")).toBeInTheDocument();
    expect(screen.getByText(incomplete)).toBeInTheDocument();

    typeQuery("zzz-nothing");
    expect(screen.getByText(incomplete)).toBeInTheDocument();
    expect(screen.queryByText(EMPTY)).toBeNull();
  });

  it("does not call a list the caller may not read a failure (w39/m1)", () => {
    lists.blueprints.error = codedGraphQLError("FORBIDDEN");
    render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
    typeQuery("zzz-nothing");
    expect(screen.getByText(EMPTY)).toBeInTheDocument();
  });

  // w4/312: cmdk names the results listbox "Suggestions" unless the wrapper
  // passes its own label, so the name must follow the selected language.
  it("names the results list in the selected language", async () => {
    render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
    expect(
      screen.getByRole("listbox", { name: "Suggestions" }),
    ).toBeInTheDocument();
    await act(() => i18n.changeLanguage("zh"));
    expect(screen.getByRole("listbox", { name: "建议" })).toBeInTheDocument();
    await act(() => i18n.changeLanguage("en"));
  });

  // w4/711: Render's search shortcuts, read from its dashboard bundle
  // (docs/render-artifacts/search-shortcuts.md), jump to a Settings section
  // or a docs page; a shortcut to a page the palette already lists lends that
  // page its keywords instead.
  describe("Render's search shortcuts (w4/711)", () => {
    const optionNames = () =>
      screen.queryAllByRole("option").map((o) => o.textContent ?? "");

    function enter(input: HTMLElement) {
      fireEvent.keyDown(input, { key: "Enter" });
    }

    it("lands on Account Settings at the API keys card for 'API keys' + Enter", () => {
      const onOpenChange = vi.fn();
      render(<GlobalSearchDialog open onOpenChange={onOpenChange} />);
      const input = typeQuery("API keys");

      const row = screen.getByRole("option", { name: /^API Keys/ });
      expect(row).toHaveAttribute("aria-selected", "true");
      expect(row).toHaveTextContent("Provision API keys");
      enter(input);

      expect(onOpenChange).toHaveBeenCalledWith(false);
      expect(navigate).toHaveBeenCalledWith({
        to: "/settings",
        hash: "api-keys",
      });
    });

    it.each([
      ["git", "Git credentials", "/settings", "integrations"],
      ["audit", "Audit Logs", "/workspace/settings", "audit-logs"],
      ["otel", "Metrics Stream", "/observability", "metrics-stream"],
      ["log streams", "Log Streams", "/observability", "log-streams"],
      ["ssh", "SSH Keys", "/settings", "ssh-public-keys"],
      ["CLI tokens", "CLI Tokens", "/settings", "cli-tokens"],
      [
        "registry",
        "Container Registry Credentials",
        "/workspace/settings",
        "registry-credentials",
      ],
    ])("%s + Enter opens %s at %s#%s", (query, name, to, hash) => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      const input = typeQuery(query);
      expect(screen.getAllByRole("option")[0]).toHaveTextContent(
        new RegExp(`^${name}`),
      );
      enter(input);
      expect(navigate).toHaveBeenCalledWith({ to, hash });
    });

    // w4/m1211: the page is offered only while bex has a document, and never
    // under the name of a report that Render has and bex does not.
    it("finds Compliance and documents only while there is a document", () => {
      const WORDS = ["dpa", "gdpr", "compliance", "documents", "privacy"];
      const hits = (words: string[]) =>
        words.filter((word) => {
          typeQuery(word);
          return optionNames().some((n) => /^Compliance and documents/.test(n));
        });
      const first = render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      expect(hits(WORDS)).toEqual([]);
      first.unmount();

      offered.documents = [{ id: "handbook" }];
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      expect(hits(WORDS)).toEqual(WORDS);
      expect(hits(["soc 2", "iso 27001", "iso", "hipaa"])).toEqual([]);
      enter(typeQuery("data processing"));
      expect(navigate).toHaveBeenCalledWith({ to: "/documents" });
      offered.documents = [];
    });

    it.each([
      ["environment variables", "https://bex.co/docs/platform/secrets"],
      ["custom domain", "https://bex.co/docs/platform/custom-domains"],
      ["mcp", "https://bex.co/docs/mcp-server"],
      ["build reuse", "https://bex.co/docs/platform/build-sources"],
    ])("opens the docs for %s in a new tab, over the search", (query, href) => {
      const onOpenChange = vi.fn();
      render(<GlobalSearchDialog open onOpenChange={onOpenChange} />);
      const input = typeQuery(query);
      const docs = screen
        .getAllByRole("option")
        .findIndex((o) => o.querySelector(".lucide-book-open"));
      for (let i = 0; i < docs; i++)
        fireEvent.keyDown(input, { key: "ArrowDown" });
      const link = screen.getAllByRole("option")[docs];
      expect(link).toHaveAttribute("href", href);
      expect(link).toHaveAttribute("target", "_blank");
      const clicked = vi.fn((event: MouseEvent) => event.preventDefault());
      link.addEventListener("click", clicked);
      enter(input);
      expect(clicked).toHaveBeenCalledOnce();
      expect(navigate).not.toHaveBeenCalled();
      // As on Render: the page it opened is in another tab.
      expect(onOpenChange).not.toHaveBeenCalled();
      expect(input).toHaveValue(query);
    });

    it.each([
      ["sbx-", "Open sandbox", "/sandboxes/$sandboxId", "sandboxId"],
      ["snp-", "Open snapshot", "/sandbox-snapshots/$snapshotId", "snapshotId"],
    ])(
      "opens a pasted %s id of 24 characters, and offers nothing for 23 (w39/m9)",
      (prefix, description, to, param) => {
        const id = prefix.padEnd(24, "x");
        render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
        typeQuery(id.slice(0, 23));
        expect(screen.queryAllByRole("option")).toEqual([]);
        const input = typeQuery(` ${id} `);
        expect(
          screen.getByRole("option", { name: `${id} ${description}` }),
        ).toBeInTheDocument();
        enter(input);
        expect(navigate).toHaveBeenCalledWith({ to, params: { [param]: id } });
      },
    );

    it("matches Render's keywords: 'token' finds the three credentials", () => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("token");
      const names = optionNames();
      for (const name of ["API Keys", "SSH Keys", "CLI Tokens"]) {
        expect(names.some((n) => n.startsWith(name))).toBe(true);
      }
    });

    // Render answers no shortcut below three characters, so the open palette
    // and a two-letter query list the pages alone, as before.
    it("offers no shortcut to an empty or two-character query", () => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      expect(optionNames().some((n) => n.startsWith("API Keys"))).toBe(false);
      typeQuery("ap");
      expect(optionNames().some((n) => n.startsWith("API Keys"))).toBe(false);
      typeQuery("api");
      expect(optionNames().some((n) => n.startsWith("API Keys"))).toBe(true);
    });

    it.each([
      ["home", "Projects", "/"],
      ["invoice", "Billing", "/billing"],
      ["secrets", "Environment Groups", "/env-groups"],
      ["integration", "Webhooks", "/webhooks"],
      ["members", "Workspace Settings", "/workspace/settings"],
      ["profile", "Account Settings", "/settings"],
    ])("'%s' finds the %s page by Render's keywords", (query, name, to) => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      const input = typeQuery(query);
      expect(screen.getAllByRole("option")[0]).toHaveTextContent(name);
      enter(input);
      expect(navigate).toHaveBeenCalledWith({ to });
    });

    // Audit Logs is only on an Admin's Workspace Settings.
    it.each([false, null])(
      "offers Audit Logs only to an Admin (admin: %s)",
      (admin) => {
        role.admin = admin;
        render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
        typeQuery("audit");
        expect(screen.queryByRole("option", { name: /Audit Logs/ })).toBeNull();
        expect(
          screen.getByText("No matching pages or resources."),
        ).toBeInTheDocument();
      },
    );

    it("names and finds shortcuts in the selected language", async () => {
      await act(() => i18n.changeLanguage("zh"));
      try {
        render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
        typeQuery("审计日志");
        expect(
          screen.getByRole("option", { name: /审计日志 导出审计日志/ }),
        ).toBeInTheDocument();
        // Render's keywords stay English: they are the product's own terms.
        typeQuery("api key");
        expect(
          screen.getByRole("option", { name: /API 密钥 创建 API 密钥/ }),
        ).toBeInTheDocument();
      } finally {
        await act(() => i18n.changeLanguage("en"));
      }
    });
  });

  // w4/342: every service row shows its kind, so typing that kind must find
  // it. The filter read only names and ids: "Cron Job" said "No matching pages
  // or resources." beside three listed cron jobs, and "cron" missed the one
  // whose name lacks it.
  describe("finds services by their displayed kind", () => {
    // Neutral ids, so only the kind label can produce a match.
    const KINDS = [
      { id: "srv-k1", name: "web-app", type: "web_service" },
      { id: "srv-k2", name: "nightly", type: "cron_job" },
      { id: "srv-k3", name: "backup-cron", type: "cron_job" },
      { id: "srv-k4", name: "internal-api", type: "private_service" },
      { id: "srv-k5", name: "queue", type: "background_worker" },
      { id: "srv-k6", name: "docs", type: "static_site" },
    ];
    const shown = () =>
      KINDS.map((s) => s.name).filter((name) => screen.queryByText(name));

    beforeEach(() => {
      lists.services.rows = KINDS;
    });

    it.each([
      ["Web Service", ["web-app"]],
      ["Cron Job", ["nightly", "backup-cron"]],
      ["cron", ["nightly", "backup-cron"]],
      ["Private Service", ["internal-api"]],
      ["Background Worker", ["queue"]],
      ["Static Site", ["docs"]],
    ])("%s returns exactly its services", (query, names) => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery(query);
      expect(shown()).toEqual(names);
      expect(screen.queryByText(EMPTY)).toBeNull();
    });

    it("matches the kind word in the selected language", async () => {
      await act(() => i18n.changeLanguage("zh"));
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery(i18n.t(SERVICE_TYPE_LABEL.cron));
      expect(shown()).toEqual(["nightly", "backup-cron"]);
      await act(() => i18n.changeLanguage("en"));
    });
  });

  describe("Build Sources search (w2/m613, w2/m614)", () => {
    it("finds build sources by name, repo URL, or image URL and navigates to /build-sources/$buildSourceId", () => {
      lists.buildSources.rows = [
        {
          id: "bds-1",
          name: "monorepo-api",
          kind: "git",
          git: {
            repoUrl: "https://github.com/acme/payments",
            branch: "release",
          },
          image: null,
        },
        {
          id: "bds-2",
          name: "edge-proxy",
          kind: "image",
          git: null,
          image: { imageUrl: "ghcr.io/acme/envoy:1.30" },
        },
      ];
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);

      typeQuery("acme/payments");
      expect(
        screen.getByRole("option", { name: /monorepo-api.*Build Source/ }),
      ).toBeInTheDocument();
      expect(screen.queryByText("edge-proxy")).toBeNull();

      typeQuery("envoy:1.30");
      const imageRow = screen.getByRole("option", {
        name: /edge-proxy.*Build Source/,
      });
      fireEvent.click(imageRow);
      expect(navigate).toHaveBeenCalledWith({
        to: "/build-sources/$buildSourceId",
        params: { buildSourceId: "bds-2" },
      });
    });
  });

  // w39/m7: Render's headings, order and limits (its dashboard bundle,
  // docs/render-artifacts/search-shortcuts.md § Resources).
  describe("groups results as Render does (w39/m7)", () => {
    const day = (n: number) => new Date(Date.UTC(2026, 0, n)).toISOString();
    const optionNames = () =>
      screen.getAllByRole("option").map((o) => o.textContent ?? "");
    const headings = () =>
      [...document.querySelectorAll("[cmdk-group-heading]")].map(
        (heading) => heading.textContent,
      );
    const manyServices = (count: number) =>
      Array.from({ length: count }, (_, i) => ({
        id: `srv-${i}`,
        name: `shop-${i}`,
        type: "web_service",
        updatedAt: day(i + 1),
      }));

    it("lists every kind under Render's headings, in Render's order", () => {
      lists.services.rows = [MATCHES.services];
      for (const [kind, row] of Object.entries(MATCHES))
        lists[kind as keyof typeof MATCHES].rows = [row];
      where.placement = {
        projects: [],
        environments: [environment("evm-d", "discourse-staging")],
      };
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("discourse");
      expect(headings()).toEqual([
        "Services",
        "Projects",
        "Environments",
        "Environment Groups",
        "Blueprints",
        "Webhooks",
        "Sandbox Groups",
        "Build Sources",
      ]);
    });

    it("mixes the Services kinds newest first, by a service's last deploy, and an exact name gets no lead", () => {
      lists.services.rows = [
        {
          id: "srv-1",
          name: "api",
          type: "web_service",
          updatedAt: day(9),
          lastDeployedAt: day(1),
        },
        {
          id: "srv-2",
          name: "storefront-api",
          type: "web_service",
          lastDeployedAt: day(5),
        },
      ];
      lists.databases.rows = [
        { id: "dpg-1", name: "api-db", updatedAt: day(7) },
      ];
      lists.keyValues.rows = [
        { id: "red-1", name: "api-cache", updatedAt: day(3) },
      ];
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("api");
      const services = screen.getByRole("group", { name: "Services" });
      expect(
        within(services)
          .getAllByRole("option")
          .map((o) => o.querySelector(".truncate")?.textContent),
      ).toEqual(["api-db", "storefront-api", "api-cache", "api"]);
    });

    it("dates a project by its newest member", () => {
      const project = (id: string, serviceIds: string[]) => ({
        id,
        name: id,
        serviceIds,
        databaseIds: [],
        keyValueIds: [],
      });
      lists.services.rows = [
        { id: "srv-old", name: "a", type: "web_service", updatedAt: day(1) },
        { id: "srv-new", name: "b", type: "web_service", updatedAt: day(8) },
      ];
      lists.projects.rows = [
        project("prj-empty", []),
        project("prj-old", ["srv-old"]),
        project("prj-new", ["srv-old", "srv-new"]),
      ];
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("prj-");
      expect(
        optionNames().map((n) => n.match(/^prj-(old|new|empty)/)?.[0]),
      ).toEqual(["prj-new", "prj-old", "prj-empty"]);
    });

    it("shows 50 matches without a button", () => {
      lists.services.rows = manyServices(50);
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("shop");
      expect(optionNames()).toHaveLength(50);
      expect(screen.queryByRole("button", { name: /Show all/ })).toBeNull();
    });

    it("cuts 51 to the newest 50 until Show all, for that query alone", () => {
      lists.services.rows = manyServices(51);
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      const input = typeQuery("shop");
      expect(optionNames()).toHaveLength(50);
      expect(screen.queryByText("shop-0")).toBeNull();

      fireEvent.click(
        screen.getByRole("button", { name: "Show all 51 services" }),
      );
      expect(optionNames()).toHaveLength(51);
      expect(screen.getByText("shop-0")).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /Show all/ })).toBeNull();
      expect(input).toHaveFocus();

      typeQuery("shop-");
      expect(optionNames()).toHaveLength(50);
      expect(
        screen.getByRole("button", { name: "Show all 51 services" }),
      ).toBeInTheDocument();
    });

    it("expands on Enter without opening the highlighted result", async () => {
      const user = userEvent.setup();
      const onOpenChange = vi.fn();
      lists.services.rows = manyServices(51);
      render(<GlobalSearchDialog open onOpenChange={onOpenChange} />);
      typeQuery("shop");
      screen.getByRole("button", { name: "Show all 51 services" }).focus();
      await user.keyboard("{Enter}");
      expect(optionNames()).toHaveLength(51);
      expect(navigate).not.toHaveBeenCalled();
      expect(onOpenChange).not.toHaveBeenCalled();
    });
  });

  // w39/m8: a result is a link, so it opens in a new tab as any link does.
  describe("a result is a link (w39/m8)", () => {
    /** Clicks on the row, kept from jsdom, which cannot open a tab. */
    function rowClicks(name: RegExp) {
      const row = screen.getByRole("option", { name });
      const clicks: MouseEvent[] = [];
      window.addEventListener(
        "click",
        (event) => {
          clicks.push(event);
          event.preventDefault();
        },
        { once: true },
      );
      return { row, clicks };
    }

    it.each([{ ctrlKey: true }, { metaKey: true }, { shiftKey: true }])(
      "leaves the search and its query in place for a click with %o",
      (modifier) => {
        const onOpenChange = vi.fn();
        render(<GlobalSearchDialog open onOpenChange={onOpenChange} />);
        const input = typeQuery("web-app");
        const { row, clicks } = rowClicks(/^web-app/);
        expect(row).toHaveAttribute("href", "/services/srv-web");
        // Not prevented, the press would take focus from the field.
        expect(fireEvent.mouseDown(row, modifier)).toBe(false);
        fireEvent.click(row, modifier);
        expect(clicks).toHaveLength(1);
        expect(navigate).not.toHaveBeenCalled();
        expect(onOpenChange).not.toHaveBeenCalled();
        expect(input).toHaveValue("web-app");
      },
    );

    it.each([{ ctrlKey: true }, { metaKey: true }])(
      "clicks the highlighted result with the same modifier on Enter with %o",
      (modifier) => {
        const onOpenChange = vi.fn();
        render(<GlobalSearchDialog open onOpenChange={onOpenChange} />);
        const input = typeQuery("web-app");
        const { row, clicks } = rowClicks(/^web-app/);
        fireEvent.keyDown(input, { key: "Enter", ...modifier });
        expect(clicks).toHaveLength(1);
        expect(clicks[0].target).toBe(row);
        expect(clicks[0]).toMatchObject(modifier);
        expect(navigate).not.toHaveBeenCalled();
        expect(onOpenChange).not.toHaveBeenCalled();
        expect(input).toHaveValue("web-app");
      },
    );

    it.each([{ isComposing: true }, { keyCode: 229 }])(
      "does nothing on the Enter that ends an input method's composition (%o)",
      (composing) => {
        const onOpenChange = vi.fn();
        render(<GlobalSearchDialog open onOpenChange={onOpenChange} />);
        const input = typeQuery("web-app");
        fireEvent.keyDown(input, { key: "Enter", ...composing });
        expect(navigate).not.toHaveBeenCalled();
        expect(onOpenChange).not.toHaveBeenCalled();
      },
    );

    it("opens a static site at its own address, without a bounce", () => {
      lists.services.rows = [
        { id: "srv-s", name: "docs-site", type: "static_site" },
      ];
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("docs-site");
      expect(
        screen.getByRole("option", { name: /^docs-site/ }),
      ).toHaveAttribute("href", "/static/srv-s");
    });
  });

  // w39/m8: what each kind's row shows, from Render's dashboard bundle.
  describe("shows where a result lives, when it changed and its status (w39/m8)", () => {
    const ago = (days: number) =>
      new Date(Date.now() - days * 86_400_000 - 60_000).toISOString();
    const PROJECT = {
      id: "prj-1",
      name: "shop",
      serviceIds: ["srv-1", "srv-2"],
      databaseIds: ["dpg-1"],
      keyValueIds: [],
    };
    const names = (query: string) => {
      typeQuery(query);
      return screen
        .getAllByRole("option")
        .map((o) => (o.textContent ?? "").replace(/\s+/g, " ").trim());
    };

    beforeEach(() => {
      lists.services.rows = [
        {
          id: "srv-1",
          name: "api",
          type: "web_service",
          phase: "Running",
          updatedAt: ago(1),
          lastDeployedAt: ago(3),
        },
        {
          id: "srv-2",
          name: "api",
          type: "web_service",
          suspended: true,
          updatedAt: ago(5),
        },
        { id: "srv-3", name: "api-loose", type: "cron_job", phase: "Running" },
      ];
      lists.databases.rows = [
        { id: "dpg-1", name: "orders", status: "available", updatedAt: ago(2) },
      ];
      lists.keyValues.rows = [
        { id: "red-1", name: "cache", status: "creating", updatedAt: ago(4) },
      ];
      lists.projects.rows = [
        PROJECT,
        {
          ...PROJECT,
          id: "prj-2",
          name: "bare",
          serviceIds: [],
          databaseIds: [],
        },
      ];
      lists.envGroups.rows = [
        { id: "evg-1", name: "secrets-in", updatedAt: ago(6) },
        { id: "evg-2", name: "secrets-out", updatedAt: ago(7) },
      ];
      lists.blueprints.rows = [
        { id: "exs-1", name: "stack", status: "in_sync", lastSync: ago(8) },
      ];
      lists.buildSources.rows = [
        {
          id: "bds-1",
          name: "builder-in",
          projectId: "prj-1",
          updatedAt: ago(9),
        },
        {
          id: "bds-2",
          name: "builder-out",
          projectId: null,
          updatedAt: ago(9),
        },
      ];
      where.placement = {
        projects: [PROJECT],
        environments: [
          {
            ...environment("evm-1", "Production", ["srv-1"]),
            databaseIds: ["dpg-1"],
            envGroupIds: ["evg-1"],
          },
          environment("evm-2", "Staging", ["srv-2"]),
          { ...environment("evm-3", "Orphan"), projectId: "prj-gone" },
        ],
      };
      lists.webhooks.rows = [
        {
          id: "whk-1",
          name: "hook-ok",
          latestStatus: "delivered",
          latestSentAt: ago(1),
        },
        {
          id: "whk-2",
          name: "hook-off",
          enabled: false,
          latestStatus: "failed",
          latestSentAt: ago(2),
        },
        { id: "whk-3", name: "hook-new", latestStatus: "" },
      ];
      lists.sandboxGroups.rows = [
        { id: "sbg-1", name: "pool-a", updatedAt: ago(4) },
      ];
    });

    it("tells two services of one name apart, a suspended one included", () => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      const rows = names("api").filter((n) => n.startsWith("api"));
      expect(rows[0]).toBe("api Web Service shop / Production 3d Running");
      expect(rows[1]).toBe("api Web Service shop / Staging 5d Suspended");
      expect(rows[2]).toMatch(/^api-loose Cron Job Ungrouped services /);
    });

    it.each([
      ["orders", ["orders Database shop / Production 2d Available"]],
      ["cache", ["cache Key Value Ungrouped services 4d Creating"]],
      [
        "secrets-",
        [
          "secrets-in Environment Group shop / Production 6d",
          "secrets-out Environment Group — 7d",
        ],
      ],
      [
        "builder-",
        ["builder-in Build Source shop 9d", "builder-out Build Source — 9d"],
      ],
      ["exs-1", ["stack Blueprint 8d In Sync"]],
      ["prj-1", ["shop Project 3 services 2d All resources running"]],
      ["prj-2", ["bare Project 0 services Never No resources yet"]],
      [
        "staging",
        ["shop / Staging Environment 1 service 5d All resources running"],
      ],
      ["orphan", ["Orphan Environment 0 services Never No resources yet"]],
      ["hook-ok", ["hook-ok Webhook 1d Successful"]],
      ["hook-off", ["hook-off Webhook 2d Disabled"]],
      ["hook-new", ["hook-new Webhook Never"]],
      ["pool-a", ["pool-a Sandbox Group 4d Ready"]],
    ])("%s", (query, rows) => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      expect(names(query)).toEqual(rows);
    });

    it("shows no place while it is unread, rather than Ungrouped services", () => {
      where.placement = null;
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      expect(names("orders")).toEqual([
        "orders Database 2d Available",
        "Loading…",
      ]);
      expect(names("builder-in")).toEqual([
        "builder-in Build Source 9d",
        "Loading…",
      ]);
      expect(screen.queryByText("Ungrouped services")).toBeNull();
    });

    it("claims no status for a project while a list of its members is unread", () => {
      lists.databases.rows = [];
      lists.databases.error = new Error("Failed to fetch");
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      expect(names("prj-1")).toEqual(["shop Project 3 services 3d"]);
    });

    it("has no accessibility violation", async () => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("a");
      expect(await a11yViolations(document.body)).toEqual([]);
    });
  });

  // w39/m9: the kinds bex left out, and Render's filter strip.
  describe("finds environments, webhooks and sandbox groups (w39/m9)", () => {
    beforeEach(() => {
      where.placement = {
        projects: [{ id: "prj-1", name: "shop" }],
        environments: [environment("evm-1", "Staging")],
      };
      lists.webhooks.rows = [{ id: "whk-1", name: "deploy-hook" }];
      lists.sandboxGroups.rows = [{ id: "sbg-1", name: "Default" }];
    });

    it.each([
      [
        "staging",
        "/project/$projectId/environment/$environmentId",
        { projectId: "prj-1", environmentId: "evm-1" },
      ],
      ["deploy-hook", "/webhook/$webhookId", { webhookId: "whk-1" }],
      [
        "default",
        "/sandbox-groups/$sandboxGroupId",
        { sandboxGroupId: "sbg-1" },
      ],
    ])("%s + Enter opens it", (query, to, params) => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      const input = typeQuery(query);
      expect(screen.getAllByRole("option")).toHaveLength(1);
      fireEvent.keyDown(input, { key: "Enter" });
      expect(navigate).toHaveBeenCalledWith({ to, params });
    });

    it("does not find an environment by its project's name", () => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("shop");
      expect(screen.getByText(EMPTY)).toBeInTheDocument();
    });

    it.each(["sandbox", "snapshots"])("finds the groups by %s", (query) => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery(query);
      expect(
        screen.getByRole("option", { name: /^Default Sandbox Group/ }),
      ).toBeInTheDocument();
    });
  });

  // jsdom lays nothing out: scrollTop only holds what is assigned to it, and
  // the setup's scrollIntoView records the rows cmdk scrolls to.
  describe("keeps the selected result in view (w39/005)", () => {
    const scrolledTo = () =>
      vi
        .mocked(Element.prototype.scrollIntoView)
        .mock.contexts.map((row) => (row as Element).getAttribute("href"));
    const selected = () =>
      screen.getByRole("option", { selected: true }).getAttribute("href");
    const scrollDown = () => {
      const list = screen.getByRole("listbox");
      list.scrollTop = 500;
      return list;
    };

    beforeEach(() => {
      lists.services.rows = [
        { id: "srv-1", name: "shop-api", type: "web_service" },
        { id: "srv-2", name: "shop-loki", type: "web_service" },
      ];
      lists.webhooks.rows = [{ id: "whk-1", name: "shop-hook" }];
      vi.mocked(Element.prototype.scrollIntoView).mockClear();
    });

    it("starts a changed query at the top, not at the result selected before", () => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("loki");
      expect(selected()).toBe("/services/srv-2");
      const list = scrollDown();
      vi.mocked(Element.prototype.scrollIntoView).mockClear();
      typeQuery("shop");
      expect(selected()).toBe("/services/srv-1");
      expect(list.scrollTop).toBe(0);
      expect(scrolledTo()).not.toContain("/services/srv-2");
    });

    it("starts at the top when the first result stays the same", () => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("sho");
      const list = scrollDown();
      typeQuery("shop");
      expect(selected()).toBe("/services/srv-1");
      expect(list.scrollTop).toBe(0);
    });

    it("starts at the top on a change of filter", async () => {
      const user = userEvent.setup();
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("shop");
      const list = scrollDown();
      await user.click(screen.getByRole("tab", { name: "Webhooks" }));
      expect(selected()).toBe("/webhook/whk-1");
      expect(list.scrollTop).toBe(0);
    });

    it("stays in place on Show all", () => {
      lists.services.rows = Array.from({ length: 51 }, (_, i) => ({
        id: `srv-${i}`,
        name: `shop-${i}`,
        type: "web_service",
      }));
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("shop");
      const list = scrollDown();
      fireEvent.click(
        screen.getByRole("button", { name: "Show all 51 services" }),
      );
      expect(list.scrollTop).toBe(500);
    });

    it("scrolls to the result an arrow key selects, not the one before it", async () => {
      const user = userEvent.setup();
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("shop");
      vi.mocked(Element.prototype.scrollIntoView).mockClear();
      await user.keyboard("{ArrowDown}");
      expect(selected()).toBe("/services/srv-2");
      expect(scrolledTo()).toEqual(["/services/srv-2"]);
    });
  });

  describe("the filter strip (w39/m9)", () => {
    const tab = (name: string) => screen.getByRole("tab", { name });
    const results = () =>
      screen.getAllByRole("option").map((o) => o.getAttribute("href"));
    const selected = () =>
      screen.getByRole("option", { selected: true }).getAttribute("href");

    beforeEach(() => {
      lists.services.rows = [
        { id: "srv-1", name: "deploy-api", type: "web_service" },
      ];
      lists.webhooks.rows = [
        { id: "whk-1", name: "deploy-hook" },
        { id: "whk-2", name: "deploy-hook-2" },
      ];
    });

    it("has a tab per heading, one without matches disabled, only over a query's results", () => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      expect(screen.queryByRole("tablist")).toBeNull();
      typeQuery("deploy");
      expect(
        screen.getByRole("tablist", { name: "Filter results by kind" }),
      ).toBeInTheDocument();
      expect(screen.getAllByRole("tab").map((x) => x.textContent)).toEqual([
        "All",
        "Shortcuts",
        "Services",
        "Projects",
        "Environments",
        "Environment Groups",
        "Blueprints",
        "Webhooks",
        "Sandbox Groups",
        "Build Sources",
      ]);
      expect(
        screen
          .getAllByRole("tab")
          .filter((x) => !(x as HTMLButtonElement).disabled)
          .map((x) => x.textContent),
      ).toEqual(["All", "Services", "Webhooks"]);
      expect(tab("All")).toHaveAttribute("aria-selected", "true");
      typeQuery("QA_NO_MATCH");
      expect(screen.queryByRole("tablist")).toBeNull();
    });

    it("narrows to a kind on a click, and the arrow keys then move through it alone", async () => {
      const user = userEvent.setup();
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      const input = typeQuery("deploy");
      expect(results()).toHaveLength(3);
      await user.click(tab("Webhooks"));
      expect(results()).toEqual(["/webhook/whk-1", "/webhook/whk-2"]);
      expect(input).toHaveFocus();
      expect(selected()).toBe("/webhook/whk-1");
      await user.keyboard("{ArrowDown}{ArrowDown}");
      expect(selected()).toBe("/webhook/whk-2");

      // Back to All starts from the first result again.
      await user.click(tab("All"));
      expect(selected()).toBe("/services/srv-1");
    });

    it("takes Left, Right, Home, End and Enter without opening a result", async () => {
      const user = userEvent.setup();
      const onOpenChange = vi.fn();
      render(<GlobalSearchDialog open onOpenChange={onOpenChange} />);
      const input = typeQuery("deploy");
      await user.tab();
      expect(tab("All")).toHaveFocus();
      const steps = [
        ["{ArrowLeft}", "Webhooks"],
        ["{ArrowRight}", "All"],
        ["{ArrowRight}", "Services"],
        ["{End}", "Webhooks"],
        ["{Home}", "All"],
        ["{End}", "Webhooks"],
        ["{Enter}", "Webhooks"],
      ];
      for (const [key, name] of steps) {
        await user.keyboard(key);
        await vi.waitFor(() => expect(tab(name)).toHaveFocus());
        expect(tab(name)).toHaveAttribute("aria-selected", "true");
      }
      expect(navigate).not.toHaveBeenCalled();
      expect(onOpenChange).not.toHaveBeenCalled();

      await user.keyboard("{ArrowDown}");
      expect(input).toHaveFocus();
      expect(selected()).toBe("/webhook/whk-2");
      await user.keyboard("{Enter}");
      expect(navigate).toHaveBeenCalledWith({
        to: "/webhook/$webhookId",
        params: { webhookId: "whk-2" },
      });
    });

    it("shows All while the chosen kind has no match, and the kind again once it has", async () => {
      const user = userEvent.setup();
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("deploy");
      await user.click(tab("Webhooks"));
      typeQuery("deploy-api");
      expect(tab("All")).toHaveAttribute("aria-selected", "true");
      expect(results()).toEqual(["/services/srv-1"]);
      typeQuery("deploy");
      expect(tab("Webhooks")).toHaveAttribute("aria-selected", "true");
      expect(results()).toEqual(["/webhook/whk-1", "/webhook/whk-2"]);
    });

    it("forgets the chosen kind when All is clicked while it shows All", async () => {
      const user = userEvent.setup();
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("deploy");
      await user.click(tab("Webhooks"));
      typeQuery("deploy-api");
      await user.click(tab("All"));
      typeQuery("deploy");
      expect(tab("All")).toHaveAttribute("aria-selected", "true");
      expect(results()).toHaveLength(3);
    });

    it("opens again on All and the first result", async () => {
      const user = userEvent.setup();
      const { rerender } = render(
        <GlobalSearchDialog open onOpenChange={vi.fn()} />,
      );
      typeQuery("deploy");
      await user.click(tab("Webhooks"));
      rerender(<GlobalSearchDialog open={false} onOpenChange={vi.fn()} />);
      rerender(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("deploy");
      expect(screen.getAllByRole("option")[0]).toHaveAttribute(
        "aria-selected",
        "true",
      );
      expect(tab("All")).toHaveAttribute("aria-selected", "true");
    });

    it("returns to All when the query is cleared", async () => {
      const user = userEvent.setup();
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("deploy");
      await user.click(tab("Webhooks"));
      typeQuery(" ");
      expect(screen.queryByRole("tablist")).toBeNull();
      expect(screen.queryByRole("option")).toBeNull();
      typeQuery("deploy");
      expect(tab("All")).toHaveAttribute("aria-selected", "true");
    });

    it("keeps a kind that is still loading enabled", async () => {
      const user = userEvent.setup();
      lists.webhooks.rows = [];
      lists.webhooks.loading = true;
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("deploy");
      expect(tab("Blueprints")).toBeDisabled();
      await user.click(tab("Webhooks"));
      expect(screen.getAllByRole("option").map((o) => o.textContent)).toEqual([
        "Loading…",
      ]);
      await user.click(tab("Services"));
      expect(results()).toEqual(["/services/srv-1"]);
    });

    it("has no accessibility violation", async () => {
      render(<GlobalSearchDialog open onOpenChange={vi.fn()} />);
      typeQuery("deploy");
      expect(await a11yViolations(document.body)).toEqual([]);
    });
  });
});
