import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { EnvGroupView } from "@/features/env-groups/types";
import i18n from "@/i18n/init";

// Control the data/behavior the panel sees by mocking the feature hooks.
const mockUseEnvGroups = vi.fn();
const mockCreateGroup = vi.fn();
const mockDeleteGroup = vi.fn();
const mockLinkGroup = vi.fn();
const mockUnlinkGroup = vi.fn();
// The service's own env-var keys, used to mark linked-group keys the service
// overrides (w6/067). Empty by default = no overrides.
const mockUseEnvVarKeys = vi.fn();
// The service's own secret-file names, used to mark a linked group's file of the
// same name (w2/m94/t002). Empty by default = no overrides.
const mockUseSecretFileNames = vi.fn();
// Link order (precedence) as the service read reports it; undefined = an older
// API that does not report it, which must claim no precedence at all.
let mockLinkedEnvGroupIds: string[] | undefined;
// The resolved Server relationship (w4/220): undefined = unresolved, null =
// known Workspace, a string = that Environment. Defaults to known Workspace.
let mockServiceEnvironmentId: string | null | undefined;
// The service's kind and Auto-Deploy setting, which pick the Link control's
// choices and default (w4/m740). Defaults to a repo-backed web service with
// Auto-Deploy off.
let serviceKind: Record<string, unknown>;
// Server read state; `service: false` models a read with no service yet.
const serverState = {
  present: true,
  loading: false,
  error: undefined as Error | undefined,
  refetch: vi.fn(),
};

vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: (id: string) => ({
    service: serverState.present
      ? {
          id,
          name: id,
          linkedEnvGroupIds: mockLinkedEnvGroupIds,
          environmentId: mockServiceEnvironmentId,
          ...serviceKind,
        }
      : null,
    loading: serverState.loading,
    error: serverState.error,
    refetch: serverState.refetch,
  }),
}));

// The scope index the panel reads to learn which Environment the service lives
// in, so a create from an in-Environment service opens the dialog in that
// scope (w4/m111 t002). Mutable so a test can place the service in an env.
const scopeState = {
  projects: [],
  environments: [] as Array<{ id: string; name: string }>,
  byId: new Map<string, { id: string; name: string }>(),
  serviceEnvironmentById: new Map<string, string>(),
  loading: false,
  ready: true,
  error: undefined as Error | undefined,
  retry: vi.fn(),
};

vi.mock("@/features/env-groups/hooks/use-env-group-scope-index", () => ({
  useEnvGroupScopeIndex: () => scopeState,
  useWorkspaceEnvironmentIndex: () => scopeState,
}));

vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: (...a: unknown[]) => mockUseEnvVarKeys(...a),
}));

vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: (...a: unknown[]) => mockUseSecretFileNames(...a),
}));

vi.mock(
  "@/features/env-groups/hooks/use-env-groups",
  async (importOriginal) => {
    const actual =
      await importOriginal<
        typeof import("@/features/env-groups/hooks/use-env-groups")
      >();
    return {
      ...actual,
      useEnvGroups: (...a: unknown[]) => mockUseEnvGroups(...a),
      useEnvGroupMutations: () => ({
        createGroup: mockCreateGroup,
        deleteGroup: mockDeleteGroup,
        linkGroup: mockLinkGroup,
        unlinkGroup: mockUnlinkGroup,
        busy: false,
      }),
    };
  },
);

import { EnvGroupsPanel } from "@/features/services/components/env-groups-panel";

function groupsResult(
  groups: EnvGroupView[],
  over: Partial<{ loading: boolean; error: Error | undefined }> = {},
) {
  return {
    groups,
    loading: false,
    error: undefined,
    refetch: vi.fn().mockResolvedValue(groups),
    ...over,
  };
}

beforeEach(() => {
  serviceKind = {
    type: "web_service",
    repo: "https://github.com/acme/web",
    imagePath: null,
    buildSourceId: null,
    autoDeploy: false,
    suspended: false,
  };
  scopeState.ready = true;
  scopeState.error = undefined;
  scopeState.serviceEnvironmentById = new Map();
  scopeState.environments = [];
  scopeState.loading = false;
  scopeState.retry.mockReset();
  mockServiceEnvironmentId = null;
  serverState.present = true;
  serverState.loading = false;
  serverState.error = undefined;
  serverState.refetch.mockReset().mockResolvedValue([]);
  mockUseEnvGroups.mockReset();
  mockCreateGroup.mockReset().mockResolvedValue(true);
  mockDeleteGroup.mockReset().mockResolvedValue(true);
  mockLinkGroup.mockReset().mockResolvedValue(true);
  mockUnlinkGroup.mockReset().mockResolvedValue(true);
  mockUseEnvVarKeys.mockReset().mockReturnValue({
    keys: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  });
  mockUseSecretFileNames.mockReset().mockReturnValue({
    names: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  });
  mockLinkedEnvGroupIds = undefined;
});

describe("EnvGroupsPanel", () => {
  it("renders the empty state when there are no groups", () => {
    mockUseEnvGroups.mockReturnValue(groupsResult([]));
    render(<EnvGroupsPanel serviceId="web" />);
    expect(
      screen.getByText(/No workspace environment groups yet/),
    ).toBeInTheDocument();
  });

  it("lists groups with their var keys + file names and a Link action when not linked", () => {
    mockUseEnvGroups.mockReturnValue(
      groupsResult([
        {
          id: "eg1",
          name: "shared",
          ownerId: "tea-1",
          environmentId: null,
          createdAt: null,
          updatedAt: null,
          revision: null,
          availability: null,
          serviceLinks: ["other"],
          envVarKeys: ["FOO", "BAR"],
          secretFileNames: ["cert.pem"],
        },
      ]),
    );
    render(<EnvGroupsPanel serviceId="web" />);

    expect(screen.getByText("shared")).toBeInTheDocument();
    expect(screen.getByText("FOO")).toBeInTheDocument();
    expect(screen.getByText("BAR")).toBeInTheDocument();
    expect(screen.getByText("cert.pem")).toBeInTheDocument();
    // not linked to "web" => shows Link, not the Linked badge; the control
    // names its group (w4/537) after the choice it shows (w4/m740)
    expect(
      screen.getByRole("button", { name: "Link only: shared" }),
    ).toBeInTheDocument();
    expect(screen.queryByText("Linked")).not.toBeInTheDocument();
  });

  it("shows the Linked badge + Unlink action when the current service is a member", () => {
    mockUseEnvGroups.mockReturnValue(
      groupsResult([
        {
          id: "eg1",
          name: "shared",
          ownerId: "tea-1",
          environmentId: null,
          createdAt: null,
          updatedAt: null,
          revision: null,
          availability: null,
          serviceLinks: ["web"],
          envVarKeys: [],
          secretFileNames: [],
        },
      ]),
    );
    render(<EnvGroupsPanel serviceId="web" />);
    expect(screen.getByText("Linked")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Unlink/ })).toBeInTheDocument();
  });

  it("links the current service to a group", async () => {
    mockUseEnvGroups.mockReturnValue(
      groupsResult([
        {
          id: "eg1",
          name: "shared",
          ownerId: "tea-1",
          environmentId: null,
          createdAt: null,
          updatedAt: null,
          revision: null,
          availability: null,
          serviceLinks: [],
          envVarKeys: [],
          secretFileNames: [],
        },
      ]),
    );
    const user = userEvent.setup();
    render(<EnvGroupsPanel serviceId="web" />);

    await user.click(screen.getByRole("button", { name: /^Link / }));
    await waitFor(() =>
      expect(mockLinkGroup).toHaveBeenCalledWith("eg1", "web", {
        deployMode: "NO_DEPLOY",
        groupName: "shared",
        target: "service",
        triggers: null,
      }),
    );
  });

  // Render's Link control (w4/m740): each kind of service gets its own
  // choices, preselected from its Auto-Deploy setting, and a choice from the
  // menu links at once with its DeployMode.
  describe("the Link control", () => {
    const oneGroup = () =>
      mockUseEnvGroups.mockReturnValue(
        groupsResult([
          {
            id: "eg1",
            name: "shared",
            ownerId: "tea-1",
            environmentId: null,
            createdAt: null,
            updatedAt: null,
            revision: null,
            availability: null,
            serviceLinks: [],
            envVarKeys: [],
            secretFileNames: [],
          },
        ]),
      );
    const menuItems = async (user: ReturnType<typeof userEvent.setup>) => {
      await user.click(
        screen.getByRole("button", { name: "More ways to link shared" }),
      );
      return screen.getAllByRole("menuitem").map((item) => item.textContent);
    };

    it("preselects Link, rebuild, and deploy with Auto-Deploy on and links with the picked choice", async () => {
      serviceKind.autoDeploy = true;
      oneGroup();
      const user = userEvent.setup();
      render(<EnvGroupsPanel serviceId="web" />);

      expect(
        screen.getByRole("button", {
          name: "Link, rebuild, and deploy: shared",
        }),
      ).toBeInTheDocument();
      expect(await menuItems(user)).toEqual([
        "Link, rebuild, and deploy",
        "Link and deploy",
        "Link only",
      ]);
      await user.click(
        screen.getByRole("menuitem", { name: "Link and deploy" }),
      );
      expect(mockLinkGroup).toHaveBeenCalledWith("eg1", "web", {
        deployMode: "DEPLOY_ONLY",
        groupName: "shared",
        target: "service",
        triggers: "deploy",
      });
    });

    it.each([
      {
        kind: "an image-backed web service",
        fields: { repo: null, imagePath: "nginx:1", autoDeploy: null },
        face: "Link and deploy",
        items: ["Link and deploy", "Link only"],
      },
      {
        kind: "a service built from a build source",
        fields: { repo: null, buildSourceId: "bds-1", autoDeploy: null },
        face: "Link and deploy",
        items: ["Link and deploy", "Link only"],
      },
      {
        kind: "a static site with Auto-Deploy on",
        fields: { type: "static_site", autoDeploy: true },
        face: "Link and deploy",
        items: ["Link and deploy", "Link only"],
      },
      {
        kind: "a repo-built cron job with Auto-Deploy off",
        fields: { type: "cron_job" },
        face: "Link only",
        items: [
          "Link, rebuild, and apply on next run",
          "Link and apply on next run",
          "Link only",
        ],
      },
    ])("offers $kind Render's choices", async ({ fields, face, items }) => {
      Object.assign(serviceKind, fields);
      oneGroup();
      const user = userEvent.setup();
      render(<EnvGroupsPanel serviceId="web" />);

      expect(
        screen.getByRole("button", { name: `${face}: shared` }),
      ).toBeInTheDocument();
      expect(await menuItems(user)).toEqual(items);
    });

    it("gives a suspended service one plain Link, which links only", async () => {
      serviceKind.suspended = true;
      serviceKind.autoDeploy = true;
      oneGroup();
      const user = userEvent.setup();
      render(<EnvGroupsPanel serviceId="web" />);

      expect(
        screen.queryByRole("button", { name: "More ways to link shared" }),
      ).toBeNull();
      await user.click(screen.getByRole("button", { name: "Link: shared" }));
      expect(mockLinkGroup).toHaveBeenCalledWith(
        "eg1",
        "web",
        expect.objectContaining({ deployMode: "NO_DEPLOY" }),
      );
    });
  });

  // Render's Unlink asks first, with the unlink's choices beside Cancel.
  it("asks before unlinking and unlinks with the chosen mode", async () => {
    serviceKind.autoDeploy = true;
    mockUseEnvGroups.mockReturnValue(
      groupsResult([
        {
          id: "eg1",
          name: "shared",
          ownerId: "tea-1",
          environmentId: null,
          createdAt: null,
          updatedAt: null,
          revision: null,
          availability: null,
          serviceLinks: ["web"],
          envVarKeys: [],
          secretFileNames: [],
        },
      ]),
    );
    const user = userEvent.setup();
    render(<EnvGroupsPanel serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Unlink shared" }));
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Unlink Environment Group");
    expect(dialog).toHaveTextContent("Are you sure you want to unlink shared?");
    expect(mockUnlinkGroup).not.toHaveBeenCalled();

    await user.click(
      screen.getByRole("button", { name: "More ways to unlink shared" }),
    );
    expect(
      screen.getAllByRole("menuitem").map((item) => item.textContent),
    ).toEqual([
      "Unlink, rebuild, and deploy",
      "Unlink and deploy",
      "Unlink only",
    ]);
    await user.click(screen.getByRole("menuitem", { name: "Unlink only" }));
    expect(mockUnlinkGroup).toHaveBeenCalledWith("eg1", "web", {
      deployMode: "NO_DEPLOY",
      groupName: "shared",
      target: "service",
      triggers: null,
    });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("creates a group after validating the name", async () => {
    mockUseEnvGroups.mockReturnValue(groupsResult([]));
    const user = userEvent.setup();
    render(<EnvGroupsPanel serviceId="web" />);

    await user.click(screen.getByRole("button", { name: /Create group/ }));
    const nameInput = screen.getByLabelText("Group name");

    // blank name => no mutation
    await user.type(nameInput, "   ");
    expect(
      screen.getByRole("button", { name: "Create Environment Group" }),
    ).toBeDisabled();
    expect(mockCreateGroup).not.toHaveBeenCalled();

    await user.clear(nameInput);
    await user.type(nameInput, "shared");
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );
    expect(mockCreateGroup).toHaveBeenCalledWith({
      name: "shared",
      envVars: [],
      secretFiles: [],
      serviceIds: ["web"],
      // A workspace-scoped service creates a workspace-scoped group, exactly
      // as before w4/m111 — the scope is now explicit on the wire.
      environmentId: null,
    });
  });

  // w4/m111 t002: from an in-Environment service, Create group used to
  // pre-check the ONE link bex-api would refuse — the dialog defaulted to
  // workspace scope while the only offered service lived in an Environment,
  // so the create failed with ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH no matter
  // what the user clicked. The dialog now opens in the service's own scope.
  it("creates in the service's own Environment, keeping the pre-checked link", async () => {
    scopeState.environments = [{ id: "evm-qa", name: "qa-env" }];
    scopeState.serviceEnvironmentById = new Map([["web", "evm-qa"]]);
    mockServiceEnvironmentId = "evm-qa";
    try {
      mockUseEnvGroups.mockReturnValue(groupsResult([]));
      mockCreateGroup.mockResolvedValue("evg-1");
      const user = userEvent.setup();
      render(<EnvGroupsPanel serviceId="web" />);

      await user.click(screen.getByRole("button", { name: /Create group/ }));
      await user.type(
        screen.getByLabelText("Group name"),
        "qa-20260917-p3-evg2",
      );
      // The service is still offered and still checked — it is compatible now.
      expect(screen.getByRole("checkbox", { name: /web/ })).toBeChecked();
      await user.click(
        screen.getByRole("button", { name: "Create Environment Group" }),
      );

      expect(mockCreateGroup).toHaveBeenCalledWith({
        name: "qa-20260917-p3-evg2",
        envVars: [],
        secretFiles: [],
        serviceIds: ["web"],
        environmentId: "evm-qa",
      });
    } finally {
      scopeState.environments = [];
      scopeState.serviceEnvironmentById = new Map();
    }
  });

  it("marks a linked group's keys that the service's own variables override (w6/067)", () => {
    mockUseEnvVarKeys.mockReturnValue({
      keys: [{ id: "SHARED_KEY", key: "SHARED_KEY" }],
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });
    mockUseEnvGroups.mockReturnValue(
      groupsResult([
        {
          id: "eg1",
          name: "shared",
          ownerId: "tea-1",
          environmentId: null,
          createdAt: null,
          updatedAt: null,
          revision: null,
          availability: null,
          serviceLinks: ["web"],
          envVarKeys: ["GROUP_ONLY", "SHARED_KEY"],
          secretFileNames: [],
        },
      ]),
    );
    render(<EnvGroupsPanel serviceId="web" />);

    // The colliding key is struck through with a title explaining why; the
    // group-only key stays unmarked.
    const shared = screen.getByText("SHARED_KEY");
    expect(shared.tagName).toBe("S");
    expect(shared.closest("[title]")).toHaveAttribute(
      "title",
      "Overridden by this service's own SHARED_KEY environment variable",
    );
    expect(screen.getByText("GROUP_ONLY").tagName).not.toBe("S");
    expect(
      screen.getByText(
        "Struck-through keys are overridden by this service's own environment variables.",
      ),
    ).toBeInTheDocument();
  });

  it("does not mark keys on a group that is not linked to this service (w6/067)", () => {
    mockUseEnvVarKeys.mockReturnValue({
      keys: [{ id: "SHARED_KEY", key: "SHARED_KEY" }],
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });
    mockUseEnvGroups.mockReturnValue(
      groupsResult([
        {
          id: "eg1",
          name: "shared",
          ownerId: "tea-1",
          environmentId: null,
          createdAt: null,
          updatedAt: null,
          revision: null,
          availability: null,
          serviceLinks: ["other"],
          envVarKeys: ["SHARED_KEY"],
          secretFileNames: [],
        },
      ]),
    );
    render(<EnvGroupsPanel serviceId="web" />);

    // An unlinked group feeds nothing into this service, so nothing shadows.
    expect(screen.getByText("SHARED_KEY").tagName).not.toBe("S");
    expect(
      screen.queryByText(/overridden by this service/i),
    ).not.toBeInTheDocument();
  });

  it("does not expose workspace-destructive group deletion", () => {
    mockUseEnvGroups.mockReturnValue(
      groupsResult([
        {
          id: "eg1",
          name: "shared",
          ownerId: "tea-1",
          environmentId: null,
          createdAt: null,
          updatedAt: null,
          revision: null,
          availability: null,
          serviceLinks: [],
          envVarKeys: [],
          secretFileNames: [],
        },
      ]),
    );
    render(<EnvGroupsPanel serviceId="web" />);
    expect(
      screen.queryByRole("button", { name: "Delete" }),
    ).not.toBeInTheDocument();
    expect(mockDeleteGroup).not.toHaveBeenCalled();
  });
});

// Group-vs-group precedence (w2/m94/t003, from w1/091). linkedEnvGroupIds
// [B, A] means A wins: the operator emits each linked group's Secret as an
// envFrom source in that order and Kubernetes lets the LAST source win. bex-api
// keeps the list oldest-created first, so A is the more recently created group,
// which wins as on Render (w4/m355). At filing time the page listed A above B
// by accident, not by rule, and marked neither key.
describe("EnvGroupsPanel group-vs-group precedence", () => {
  function twoLinkedGroups() {
    return groupsResult([
      {
        id: "egB",
        name: "beta",
        ownerId: "tea-1",
        environmentId: null,
        createdAt: null,
        updatedAt: null,
        revision: null,
        availability: null,
        serviceLinks: ["web"],
        envVarKeys: ["MESSAGE"],
        secretFileNames: ["qa.txt"],
      },
      {
        id: "egA",
        name: "alpha",
        ownerId: "tea-1",
        environmentId: null,
        createdAt: null,
        updatedAt: null,
        revision: null,
        availability: null,
        serviceLinks: ["web"],
        envVarKeys: ["MESSAGE"],
        secretFileNames: ["qa.txt"],
      },
    ]);
  }

  it("orders linked groups by precedence and marks the loser's key and file", () => {
    // A created after B => A wins and is shown first.
    mockLinkedEnvGroupIds = ["egB", "egA"];
    mockUseEnvGroups.mockReturnValue(twoLinkedGroups());
    render(<EnvGroupsPanel serviceId="web" />);

    const names = screen
      .getAllByRole("link")
      .map((node) => node.textContent?.trim());
    expect(names.indexOf("alpha")).toBeLessThan(names.indexOf("beta"));

    // Exactly one MESSAGE badge is struck through — beta's — and its tooltip
    // names alpha as the winner.
    const struck = document.querySelectorAll("s");
    const strikeText = Array.from(struck).map((node) => node.textContent);
    expect(strikeText).toContain("MESSAGE");
    expect(strikeText).toContain("qa.txt");
    expect(
      document.querySelectorAll(
        '[title="Overridden by alpha, which was created later"]',
      ),
    ).toHaveLength(2);
    // The winner is not marked.
    expect(strikeText).toHaveLength(2);
    // w4/480: the strikethrough and the hover title are visual only, so the
    // reason is also text a screen reader reads next to the key.
    for (const node of Array.from(struck)) {
      expect(node.parentElement?.textContent).toContain(
        "(Overridden by alpha, which was created later)",
      );
    }
    for (const badge of Array.from(
      document.querySelectorAll('[data-slot="badge"]'),
    )) {
      if (!badge.querySelector("s")) {
        expect(badge.textContent).not.toMatch(/Overridden/);
      }
    }
  });

  it("claims no precedence when the API does not report link order", () => {
    mockLinkedEnvGroupIds = undefined;
    mockUseEnvGroups.mockReturnValue(twoLinkedGroups());
    render(<EnvGroupsPanel serviceId="web" />);
    // Marking one at random would be worse than marking neither: before m94 the
    // page implied a winner it had not computed.
    expect(document.querySelectorAll("s")).toHaveLength(0);
  });

  it("names the creation rule in Chinese too (w4/m355)", async () => {
    mockLinkedEnvGroupIds = ["egB", "egA"];
    mockUseEnvGroups.mockReturnValue(twoLinkedGroups());
    await i18n.changeLanguage("zh");
    try {
      render(<EnvGroupsPanel serviceId="web" />);
      expect(
        document.querySelectorAll('[title="已被较晚创建的 alpha 覆盖"]'),
      ).toHaveLength(2);
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  it("lets the service's own secret file beat every linked group's", () => {
    mockLinkedEnvGroupIds = ["egB", "egA"];
    mockUseEnvGroups.mockReturnValue(twoLinkedGroups());
    mockUseSecretFileNames.mockReturnValue({
      names: [{ id: "qa.txt", name: "qa.txt" }],
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });
    render(<EnvGroupsPanel serviceId="web" />);

    // Both groups' qa.txt lose to the service's own file, so the service-wins
    // tooltip replaces the group-vs-group one on the winning group too.
    expect(
      document.querySelectorAll(
        '[title="Overridden by this service\'s own qa.txt secret file"]',
      ),
    ).toHaveLength(2);
  });

  // w4/217: an unlinked group from another environment showed an enabled Link
  // that bex-api always refused with a scope mismatch.
  describe("scope-compatible groups only (w4/217)", () => {
    const group = (id: string, environmentId: string | null): EnvGroupView =>
      ({
        id,
        name: id,
        ownerId: "tea-1",
        environmentId,
        availability: null,
        serviceLinks: [],
        envVarKeys: [],
        secretFileNames: [],
      }) as unknown as EnvGroupView;

    it("offers the service's own environment's groups and workspace groups (w8/179)", async () => {
      scopeState.serviceEnvironmentById = new Map([["web", "evm-source"]]);
      scopeState.environments = [
        { id: "evm-source", name: "source" },
        { id: "evm-target", name: "target" },
      ];
      mockServiceEnvironmentId = "evm-source";
      mockUseEnvGroups.mockReturnValue({
        groups: [
          group("evg-source", "evm-source"),
          group("evg-target", "evm-target"),
          group("evg-workspace", null),
        ],
        loading: false,
        error: undefined,
      });
      render(<EnvGroupsPanel serviceId="web" />);
      expect(await screen.findByText("evg-source")).toBeInTheDocument();
      expect(screen.queryByText("evg-target")).toBeNull();
      expect(screen.getByText("evg-workspace")).toBeInTheDocument();
      expect(screen.getByText("Available to link (2)")).toBeInTheDocument();
    });

    it("says no group shares the environment, not that every group is linked", async () => {
      scopeState.serviceEnvironmentById = new Map([["web", "evm-source"]]);
      scopeState.environments = [
        { id: "evm-source", name: "source" },
        { id: "evm-target", name: "target" },
      ];
      mockServiceEnvironmentId = "evm-source";
      mockUseEnvGroups.mockReturnValue({
        groups: [group("evg-target", "evm-target")],
        loading: false,
        error: undefined,
      });
      render(<EnvGroupsPanel serviceId="web" />);
      expect(
        await screen.findByText(
          /No unlinked groups share this service's environment/,
        ),
      ).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /Link/ })).toBeNull();
    });

    it("flags a linked group scoped to another environment, naming both (w4/m238)", async () => {
      scopeState.environments = [
        { id: "evm-prod", name: "Production" },
        { id: "evm-staging", name: "Staging" },
      ];
      scopeState.byId = new Map(scopeState.environments.map((e) => [e.id, e]));
      scopeState.serviceEnvironmentById = new Map([["web", "evm-staging"]]);
      mockServiceEnvironmentId = "evm-staging";
      mockUseEnvGroups.mockReturnValue(
        groupsResult([
          {
            ...group("evg-prod", "evm-prod"),
            name: "prod-group",
            serviceLinks: ["web"],
          },
          {
            ...group("evg-staging", "evm-staging"),
            name: "staging-group",
            serviceLinks: ["web"],
          },
        ]),
      );
      render(<EnvGroupsPanel serviceId="web" />);
      expect(
        await screen.findByText(
          /Scoped to Production, but this service is in Staging/,
        ),
      ).toBeInTheDocument();
      // The in-scope linked group stays silent.
      expect(
        screen.queryByText(/Scoped to Staging, but this service is in/),
      ).toBeNull();
    });

    it("shows no out-of-scope notice while the scope read is pending (w4/m238)", async () => {
      scopeState.ready = false;
      scopeState.environments = [{ id: "evm-prod", name: "Production" }];
      scopeState.byId = new Map(scopeState.environments.map((e) => [e.id, e]));
      mockServiceEnvironmentId = "evm-staging";
      mockUseEnvGroups.mockReturnValue(
        groupsResult([
          {
            ...group("evg-prod", "evm-prod"),
            name: "prod-group",
            serviceLinks: ["web"],
          },
        ]),
      );
      render(<EnvGroupsPanel serviceId="web" />);
      expect(await screen.findByText("prod-group")).toBeInTheDocument();
      expect(screen.queryByText(/Scoped to Production/)).toBeNull();
    });

    it("offers nothing until the scope resolves, and retries a failed lookup", async () => {
      mockUseEnvGroups.mockReturnValue({
        groups: [group("evg-workspace", null)],
        loading: false,
        error: undefined,
      });
      scopeState.ready = false;
      const { unmount } = render(<EnvGroupsPanel serviceId="web" />);
      expect(
        await screen.findByText(/Checking which groups share/),
      ).toBeInTheDocument();
      expect(screen.queryByText("evg-workspace")).toBeNull();
      unmount();

      scopeState.error = new Error("index failed");
      render(<EnvGroupsPanel serviceId="web" />);
      await userEvent
        .setup()
        .click(await screen.findByRole("button", { name: "Try again" }));
      expect(scopeState.retry).toHaveBeenCalled();
      expect(screen.queryByText("evg-workspace")).toBeNull();
    });
  });
});

// w4/220: the scope index is a copied workspace snapshot, so a service created
// after it was primed has no entry there. The resolved Server relationship is
// authoritative for the current service; a missing entry never reads as
// Workspace.
describe("EnvGroupsPanel authoritative service environment (w4/220)", () => {
  const group = (id: string, environmentId: string | null): EnvGroupView =>
    ({
      id,
      name: id,
      ownerId: "tea-1",
      environmentId,
      availability: null,
      serviceLinks: [],
      envVarKeys: [],
      secretFileNames: [],
    }) as unknown as EnvGroupView;

  function primeIndexWithoutCurrentService() {
    scopeState.environments = [
      { id: "evm-staging", name: "staging" },
      { id: "evm-production", name: "production" },
    ];
    // Primed before the service existed: only an older sibling is indexed.
    scopeState.serviceEnvironmentById = new Map([["srv-older", "evm-staging"]]);
  }

  function threeScopes() {
    mockUseEnvGroups.mockReturnValue(
      groupsResult([
        group("evg-staging", "evm-staging"),
        group("evg-clone", null),
        group("evg-production", "evm-production"),
      ]),
    );
  }

  it("offers the staging and workspace groups and creates in staging when Server reports staging", async () => {
    primeIndexWithoutCurrentService();
    mockServiceEnvironmentId = "evm-staging";
    threeScopes();
    mockCreateGroup.mockResolvedValue("evg-new");
    const user = userEvent.setup();
    render(<EnvGroupsPanel serviceId="web" />);

    expect(screen.getByText("evg-staging")).toBeInTheDocument();
    // A workspace group links to a service in an Environment too (w8/179).
    expect(screen.getByText("evg-clone")).toBeInTheDocument();
    expect(screen.queryByText("evg-production")).toBeNull();
    expect(screen.getByText("Available to link (2)")).toBeInTheDocument();
    const link = screen.getAllByRole("button", { name: /^Link / })[0];
    expect(link).toBeEnabled();
    await user.click(link);
    expect(mockLinkGroup).toHaveBeenCalledWith(
      "evg-staging",
      "web",
      expect.objectContaining({ groupName: "evg-staging" }),
    );

    await user.click(screen.getByRole("button", { name: /Create group/ }));
    expect(screen.getByRole("combobox")).toHaveTextContent("staging");
    expect(screen.getByRole("checkbox", { name: /web/ })).toBeChecked();
    await user.type(screen.getByLabelText("Group name"), "fresh");
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );
    expect(mockCreateGroup).toHaveBeenCalledWith({
      name: "fresh",
      envVars: [],
      secretFiles: [],
      serviceIds: ["web"],
      environmentId: "evm-staging",
    });
    expect(scopeState.retry).not.toHaveBeenCalled();
  });

  it("keeps known Workspace behavior even over a stale index entry", async () => {
    primeIndexWithoutCurrentService();
    // The index still says staging; Server says the service is workspace-scoped.
    scopeState.serviceEnvironmentById = new Map([["web", "evm-staging"]]);
    mockServiceEnvironmentId = null;
    threeScopes();
    mockCreateGroup.mockResolvedValue("evg-new");
    const user = userEvent.setup();
    render(<EnvGroupsPanel serviceId="web" />);

    expect(screen.getByText("evg-clone")).toBeInTheDocument();
    expect(screen.queryByText("evg-staging")).toBeNull();
    expect(screen.getByText("Available to link (1)")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Create group/ }));
    expect(screen.getByRole("combobox")).toHaveTextContent(
      "Workspace (no Environment)",
    );
    expect(screen.getByRole("checkbox", { name: /web/ })).toBeChecked();
    await user.type(screen.getByLabelText("Group name"), "ws");
    await user.click(
      screen.getByRole("button", { name: "Create Environment Group" }),
    );
    expect(mockCreateGroup).toHaveBeenCalledWith(
      expect.objectContaining({ serviceIds: ["web"], environmentId: null }),
    );
  });

  it("waits while the relationship is unresolved, keeping linked rows usable", async () => {
    primeIndexWithoutCurrentService();
    mockServiceEnvironmentId = undefined;
    serverState.present = false;
    serverState.loading = true;
    mockUseEnvGroups.mockReturnValue(
      groupsResult([
        { ...group("evg-linked", "evm-staging"), serviceLinks: ["web"] },
        group("evg-clone", null),
      ]),
    );
    const user = userEvent.setup();
    render(<EnvGroupsPanel serviceId="web" />);

    expect(
      screen.getByText(/Checking which groups share/).closest("[role]"),
    ).toHaveAttribute("role", "status");
    expect(screen.queryByText("evg-clone")).toBeNull();
    expect(screen.queryByRole("button", { name: /^Link / })).toBeNull();
    // The linked row and its Unlink stay available during the gate.
    await user.click(screen.getByRole("button", { name: /Unlink/ }));
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: /: evg-linked$/,
      }),
    );
    expect(mockUnlinkGroup).toHaveBeenCalledWith(
      "evg-linked",
      "web",
      expect.objectContaining({ groupName: "evg-linked" }),
    );

    await user.click(screen.getByRole("button", { name: /Create group/ }));
    expect(
      screen.getByText("Loading environments and services…"),
    ).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryByText(/Workspace \(no Environment\)/)).toBeNull();
    expect(
      screen.getByRole("button", { name: "Create Environment Group" }),
    ).toBeDisabled();
  });

  it("offers a retry when the Server read fails, never a Workspace default", async () => {
    primeIndexWithoutCurrentService();
    mockServiceEnvironmentId = undefined;
    serverState.present = false;
    serverState.error = new Error("server failed");
    threeScopes();
    const user = userEvent.setup();
    render(<EnvGroupsPanel serviceId="web" />);

    expect(screen.getByRole("alert")).toHaveTextContent(
      "Couldn't check which groups this service can link",
    );
    expect(screen.queryByText("evg-clone")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(scopeState.retry).toHaveBeenCalledTimes(1);
    expect(serverState.refetch).toHaveBeenCalledTimes(1);
  });

  it("refreshes once, then offers retry, when the service's environment is missing from the index", async () => {
    primeIndexWithoutCurrentService();
    mockServiceEnvironmentId = "evm-new";
    threeScopes();
    const user = userEvent.setup();
    render(<EnvGroupsPanel serviceId="web" />);

    // One automatic refresh of the authorized index…
    await waitFor(() => expect(scopeState.retry).toHaveBeenCalledTimes(1));
    // …and while it still lacks the environment, nothing is offered.
    expect(
      await screen.findByText(/isn't in the loaded environment list/),
    ).toBeInTheDocument();
    expect(screen.queryByText("evg-clone")).toBeNull();
    expect(screen.queryByText("evg-staging")).toBeNull();
    expect(screen.queryByRole("button", { name: /^Link / })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(scopeState.retry).toHaveBeenCalledTimes(2);

    await user.click(screen.getByRole("button", { name: /Create group/ }));
    expect(
      screen.getByText(
        "Couldn't load the environment or services. Retry before creating the group.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(
      screen.getByRole("button", { name: "Create Environment Group" }),
    ).toBeDisabled();
  });
});
