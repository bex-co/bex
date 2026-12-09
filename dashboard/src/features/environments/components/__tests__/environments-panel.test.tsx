import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { EnvironmentsPanel } from "@/features/environments/components/environments-panel";
import { namesSection } from "@/features/environments/lib/sections";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { ServiceView } from "@/features/services/types";
import type { SandboxGroupItem } from "@/features/sandbox-groups/hooks/use-sandbox-groups";

const environmentsState: {
  environments: EnvironmentView[];
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<unknown>;
} = {
  environments: [],
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => undefined),
};
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => environmentsState,
}));
vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroups: () => ({ groups: [], loading: false, error: undefined }),
}));
const sandboxGroupsState: { groups: SandboxGroupItem[] } = { groups: [] };
vi.mock("@/features/sandbox-groups/hooks/use-sandbox-groups", () => ({
  useSandboxGroups: () => sandboxGroupsState,
}));

// Stub the sections so this test targets the panel's own stacking and states;
// a section has its own tests and reaches Apollo directly.
vi.mock("@/features/environments/components/environment-section", () => ({
  EnvironmentSection: ({
    environment,
    focused,
  }: {
    environment: EnvironmentView;
    focused?: boolean;
  }) => (
    <div data-testid="env-section" data-focused={focused ? "" : undefined}>
      {environment.name}
    </div>
  ),
}));

const empty: EnvironmentView = {
  id: "evm-1",
  projectId: "prj-1",
  name: "staging",
  ownerId: "tea-1",
  createdAt: null,
  serviceIds: [],
  databaseIds: [],
  keyValueIds: [],
  envGroupIds: [],
  protectedStatus: "unprotected",
  networkIsolationEnabled: false,
  ipAllowListEntries: [],
};
const environment = (id: string, name: string, extra = {}) => ({
  ...empty,
  id,
  name,
  ...extra,
});

// An environment id's 20-character xid suffix.
const XID = "davm6imde41s73canq0g";

// A service of the project's that a read returns in none of its
// environments: none is left since w1/m764, and none is drawn.
const projectOnly = {
  id: "srv-loose",
  name: "loose-api",
  type: "web_service",
  createdAt: null,
} as unknown as ServiceView;

function renderPanel(
  props: Partial<React.ComponentProps<typeof EnvironmentsPanel>> = {},
) {
  return render(
    <EnvironmentsPanel
      projectName="shop"
      projectId="prj-1"
      services={[]}
      databases={[]}
      keyValues={[]}
      servicePending={null}
      onRunServiceAction={vi.fn()}
      {...props}
    />,
  );
}

const sectionNames = () =>
  screen.getAllByTestId("env-section").map((section) => section.textContent);

beforeEach(() => {
  environmentsState.environments = [];
  environmentsState.loading = false;
  environmentsState.error = undefined;
  sandboxGroupsState.groups = [];
});

describe("EnvironmentsPanel", () => {
  // Render's project page stacks every environment (w1/m682).
  it("stacks every environment in the project's order", () => {
    environmentsState.environments = [
      environment("evm-1", "production"),
      environment("evm-2", "staging"),
      environment("evm-3", "preview"),
    ];
    renderPanel();
    expect(sectionNames()).toEqual(["production", "staging", "preview"]);
    // More than one environment: no Add environment card.
    expect(
      screen.queryByRole("button", { name: "Add environment" }),
    ).toBeNull();
  });

  it("shows Render's Add environment card under a project's only environment", async () => {
    const user = userEvent.setup();
    const onAddEnvironment = vi.fn();
    environmentsState.environments = [environment("evm-1", "production")];
    renderPanel({ onAddEnvironment });
    await user.click(screen.getByRole("button", { name: "Add environment" }));
    expect(onAddEnvironment).toHaveBeenCalledTimes(1);
  });

  it("disables the Add environment card with the role's reason", () => {
    environmentsState.environments = [environment("evm-1", "production")];
    renderPanel({ addEnvironmentReason: "Viewers can't create resources." });
    expect(
      screen.getByRole("button", { name: "Add environment" }),
    ).toBeDisabled();
  });

  // Every project resource is in one of its environments (w1/m764): the
  // sections are the whole page, with no Unassigned section after them.
  it("draws only the environments' sections, whatever a read returns", () => {
    environmentsState.environments = [
      environment("evm-1", "production", { serviceIds: ["srv-in"] }),
      environment("evm-2", "staging"),
    ];
    const { container } = renderPanel({ services: [projectOnly] });
    expect(sectionNames()).toEqual(["production", "staging"]);
    expect(screen.queryByRole("region")).toBeNull();
    expect(container).not.toHaveTextContent(/Unassigned|loose-api/);
  });

  it("leaves a failed list to the sections, with no section of its own (w4/m227)", () => {
    environmentsState.environments = [
      environment("evm-1", "production"),
      environment("evm-2", "staging"),
    ];
    renderPanel({
      catalog: {
        pending: [],
        failed: ["services"],
        retry: async () => undefined,
      },
    });
    expect(sectionNames()).toEqual(["production", "staging"]);
    expect(screen.queryByRole("region")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("outlines the section the environment URL names, whichever id spelling it uses", () => {
    environmentsState.environments = [
      environment("evm-1", "production"),
      environment(`evm-${XID}`, "staging"),
    ];
    // A pre-w2/m165 link spells the same environment `env-`.
    const { rerender } = renderPanel({ focusedId: `env-${XID}` });
    const focused = () =>
      screen
        .getAllByTestId("env-section")
        .filter((section) => section.hasAttribute("data-focused"))
        .map((section) => section.textContent);
    expect(focused()).toEqual(["staging"]);

    rerender(
      <EnvironmentsPanel
        projectName="shop"
        projectId="prj-1"
        services={[]}
        databases={[]}
        keyValues={[]}
        servicePending={null}
        onRunServiceAction={vi.fn()}
        focusedId="evm-unknown"
      />,
    );
    expect(focused()).toEqual([]);
  });

  it("shows the empty state when the project has no environments", () => {
    renderPanel();
    expect(screen.getByText(/No environments yet/)).toBeInTheDocument();
    expect(screen.queryByTestId("env-section")).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Add environment" }),
    ).toBeVisible();
  });

  it("previews a section while environments load", () => {
    environmentsState.loading = true;
    const { container } = renderPanel();
    expect(
      container.querySelector('[data-skeleton-item="environment-section"]'),
    ).not.toBeNull();
    expect(screen.queryByTestId("env-section")).toBeNull();
  });

  // The project's read names its resources before the environments answer, so
  // the loading table has a row for each (w1/249). Three stand in where there
  // is no count.
  it.each([
    [1, 1],
    [2, 2],
    [4, 4],
    [undefined, 3],
  ])(
    "sizes the loading table for a resource count of %s (rows: %i)",
    (resourceCount, rows) => {
      environmentsState.loading = true;
      const { container } = renderPanel({ resourceCount });
      expect(
        container.querySelectorAll('[data-skeleton-item="resource-row"]'),
      ).toHaveLength(rows);
    },
  );

  it.each([false, true])(
    "reserves the empty section instead of table rows (workspace has a service: %s)",
    (offerMove) => {
      environmentsState.loading = true;
      const { container } = renderPanel({
        resourceCount: 0,
        services: offerMove ? [projectOnly] : [],
      });
      const emptyCard = container.querySelector(
        '[data-skeleton-item="empty-environment"]',
      );
      expect(emptyCard).toBeInTheDocument();
      expect(emptyCard).toHaveTextContent("Create new service");
      if (offerMove) {
        expect(emptyCard).toHaveTextContent("Move existing services");
      } else {
        expect(emptyCard).not.toHaveTextContent("Move existing services");
      }
      expect(
        container.querySelector('[data-skeleton-item="resource-row"]'),
      ).toBeNull();
    },
  );

  it("counts sandbox groups assigned to the project before the environments answer", () => {
    environmentsState.loading = true;
    sandboxGroupsState.groups = [
      { id: "sg-in", environmentId: "evm-1" } as SandboxGroupItem,
      { id: "sg-out", environmentId: "evm-other" } as SandboxGroupItem,
    ];
    const { container } = renderPanel({
      resourceCount: 0,
      environmentIds: ["evm-1"],
    });
    expect(
      container.querySelectorAll('[data-skeleton-item="resource-row"]'),
    ).toHaveLength(1);
    expect(
      container.querySelector('[data-skeleton-item="empty-environment"]'),
    ).toBeNull();
  });

  // Or what follows a one-environment project's section drops by the card.
  it("holds the Add environment card's box while environments load", () => {
    environmentsState.environments = [environment("evm-1", "production")];
    const ready = renderPanel();
    const card = screen.getByRole("button", { name: "Add environment" });
    const classes = card.className.split(" ");
    ready.unmount();

    environmentsState.loading = true;
    const { container } = renderPanel();
    const held = container.querySelector(
      '[data-skeleton-item="add-environment-card"] .invisible',
    );
    expect(held).toHaveClass(...classes);
    expect(held).toHaveTextContent("Add environment");
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows an error state when the query fails", () => {
    environmentsState.error = new Error("boom");
    renderPanel();
    expect(
      screen.getByText(/Something went wrong loading environments/),
    ).toBeInTheDocument();
  });

  // w1/m153: a refresh that fails over environments already on screen keeps
  // the sections (and whatever dialog or draft they hold) and says so inline.
  it("keeps the sections mounted and shows the error inline when a refresh fails over cached data", () => {
    environmentsState.environments = [environment("evm-1", "staging")];
    environmentsState.error = new Error("poll failed");
    renderPanel();

    expect(screen.getByTestId("env-section")).toHaveTextContent("staging");
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Couldn't refresh environments. Showing the last loaded data.",
    );
  });
});

describe("namesSection", () => {
  it("knows the project's environments, in either id spelling, and nothing else", () => {
    const environments = [{ id: "evm-1" }, { id: `evm-${XID}` }];
    expect(namesSection(environments, `evm-${XID}`)).toBe(true);
    expect(namesSection(environments, `env-${XID}`)).toBe(true);
    // The retired Unassigned section (w1/m764).
    expect(namesSection(environments, "unassigned")).toBe(false);
    expect(namesSection(environments, "evm-3")).toBe(false);
  });
});
