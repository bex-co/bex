import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { EnvGroupView } from "@/features/env-groups/types";
import i18n from "@/i18n/init";
import { ADMIN_ONLY_REASON, adminOnlyAs } from "@/test/mocks/admin-only";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import { menuItemIcons } from "@/test/menu-icons";

// Control the data/behavior the panel sees by mocking the feature hooks.
const mockUseEnvGroups = vi.fn();
const mockDeleteGroup = vi.fn();
const mockLinkGroup = vi.fn();
const mockUnlinkGroup = vi.fn();
const mockRevealGroupVar = vi.fn();
const mockRevealGroupFile = vi.fn();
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
// in, so it offers only the groups that service can link (w4/217). Mutable so
// a test can place the service in an env.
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
  useRevealEnvVar: () => vi.fn(),
}));

vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: (...a: unknown[]) => mockUseSecretFileNames(...a),
  useRevealSecretFile: () => vi.fn(),
}));

// Create environment group navigates; env-groups-panel-create.test.tsx
// follows it into New Environment Group.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => vi.fn(),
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
    };
  },
);
vi.mock("@/features/env-groups/hooks/use-env-group-mutations", () => ({
  useRevealEnvGroupVar: () => mockRevealGroupVar,
  useRevealEnvGroupSecretFile: () => mockRevealGroupFile,
  useEnvGroupMutations: () => ({
    deleteGroup: mockDeleteGroup,
    linkGroup: mockLinkGroup,
    unlinkGroup: mockUnlinkGroup,
    busy: false,
  }),
}));

import { EnvGroupsPanel } from "@/features/services/components/env-groups-panel";
import { ServiceEnvironmentSkeleton } from "@/features/services/components/service-environment-skeleton";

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
  mockDeleteGroup.mockReset().mockResolvedValue(true);
  mockLinkGroup.mockReset().mockResolvedValue(true);
  mockUnlinkGroup.mockReset().mockResolvedValue(true);
  mockRevealGroupVar.mockReset().mockResolvedValue("group-secret");
  mockRevealGroupFile.mockReset().mockResolvedValue("group-file-content");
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
  it("says a group's contents are hidden, with the reason on a linked one, instead of calling it empty", () => {
    adminOnlyAs("developer");
    const hidden = (id: string, serviceLinks: string[]): EnvGroupView => ({
      id,
      name: id,
      ownerId: "tea-1",
      environmentId: null,
      createdAt: null,
      updatedAt: null,
      revision: "",
      availability: null,
      serviceLinks,
      envVarKeys: [],
      secretFileNames: [],
    });
    mockUseEnvGroups.mockReturnValue(
      groupsResult([hidden("evg-linked", ["web"]), hidden("evg-avail", [])]),
    );
    render(<EnvGroupsPanel serviceId="web" />);

    const row = (name: string) =>
      screen.getByRole("link", { name }).closest("li")!;
    expect(row("evg-linked")).toHaveTextContent(
      `Variables and secret files are hidden. ${ADMIN_ONLY_REASON}`,
    );
    expect(row("evg-avail")).toHaveTextContent(
      "Variables and secret files are hidden.",
    );
    expect(screen.queryByText("No variables or files yet.")).toBeNull();
    // A long list of groups to link asks bex-api nothing per row.
    expect(useAdminOnlyActions).not.toHaveBeenCalledWith(
      "envGroup",
      "evg-avail",
    );
  });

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
        target: expect.objectContaining({
          kind: "service",
          id: "web",
          type: "web_service",
        }),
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
        target: expect.objectContaining({
          kind: "service",
          id: "web",
          type: "web_service",
        }),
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
        kind: "a service built from a build source with Auto-Deploy on",
        fields: { repo: null, buildSourceId: "bds-1", autoDeploy: true },
        face: "Link and deploy",
        items: ["Link and deploy", "Link only"],
      },
      {
        // No repository, but its Auto-Deploy is its owner's choice, so off
        // leads with Link only, as Render's `St` (w1/m700's production walk).
        kind: "a service built from a build source with Auto-Deploy off",
        fields: { repo: null, buildSourceId: "bds-1", autoDeploy: false },
        face: "Link only",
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

    // Render's split button draws its mode's icon beside each choice (`Mt`,
    // w1/209), the same as the Environment save menu's.
    it("marks each choice with its mode's icon", async () => {
      serviceKind.autoDeploy = true;
      oneGroup();
      const user = userEvent.setup();
      render(<EnvGroupsPanel serviceId="web" />);

      await menuItems(user);
      expect(menuItemIcons()).toEqual([
        ["Link, rebuild, and deploy", "lucide-hammer", "true"],
        ["Link and deploy", "lucide-rocket", "true"],
        ["Link only", "lucide-clock", "true"],
      ]);
    });

    // A phone leaves the row less than a long choice needs ("Vincular,
    // refazer o build e fazer deploy"), so the face's words wrap inside it,
    // as the Environment save button's do (w1/m700), instead of pushing the
    // page sideways (w1/213).
    it("wraps a long choice inside its face, beside its menu button", () => {
      serviceKind.autoDeploy = true;
      oneGroup();
      render(<EnvGroupsPanel serviceId="web" />);

      const face = screen.getByRole("button", {
        name: "Link, rebuild, and deploy: shared",
      });
      expect(face).toHaveClass("h-auto", "min-w-0", "whitespace-normal");
      expect(face).not.toHaveClass("whitespace-nowrap");
      // The menu button sits beside the face and grows with it.
      const menu = screen.getByRole("button", {
        name: "More ways to link shared",
      });
      expect(menu.parentElement).toBe(face.parentElement);
      expect(menu).toHaveClass("h-auto");
      // The control takes at most two thirds of the row, and the group's
      // name breaks in the rest.
      expect(face.closest("li")).toHaveClass(
        "grid-cols-[minmax(0,1fr)_fit-content(66%)]",
      );
      expect(screen.getByRole("link", { name: "shared" })).toHaveClass(
        "shrink",
        "whitespace-normal",
      );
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
    expect(menuItemIcons()).toEqual([
      ["Unlink, rebuild, and deploy", "lucide-hammer", "true"],
      ["Unlink and deploy", "lucide-rocket", "true"],
      ["Unlink only", "lucide-clock", "true"],
    ]);
    await user.click(screen.getByRole("menuitem", { name: "Unlink only" }));
    expect(mockUnlinkGroup).toHaveBeenCalledWith("eg1", "web", {
      deployMode: "NO_DEPLOY",
      groupName: "shared",
      target: expect.objectContaining({
        kind: "service",
        id: "web",
        type: "web_service",
      }),
      triggers: null,
    });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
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

// The card's lists while the workspace's groups load are the route frame's,
// one linked group and one to link in the ready rows' geometry, so the card
// keeps its height when they arrive (w1/210).
describe("EnvGroupsPanel loading lists (w1/210)", () => {
  const group = (id: string, links: string[]): EnvGroupView => ({
    id,
    name: id,
    ownerId: "tea-1",
    environmentId: null,
    createdAt: null,
    updatedAt: null,
    revision: null,
    availability: null,
    serviceLinks: links,
    envVarKeys: ["APP_MODE"],
    secretFileNames: [],
  });
  const loadingLists = () => {
    mockUseEnvGroups.mockReturnValue(groupsResult([], { loading: true }));
    const { container, unmount } = render(<EnvGroupsPanel serviceId="web" />);
    const lists = container.querySelector<HTMLElement>(
      '[data-env-groups-skeleton="service"]',
    );
    return { lists, unmount };
  };

  it("draws the route frame's lists, not a list of its own", () => {
    const { lists, unmount } = loadingLists();
    expect(lists).not.toBeNull();
    const html = lists!.outerHTML;
    unmount();

    const frame = render(<ServiceEnvironmentSkeleton />).container;
    const region = frame.querySelector(
      '[data-skeleton-region="environment-groups"]',
    );
    expect(region!.querySelector("[data-env-groups-skeleton]")!.outerHTML).toBe(
      html,
    );
  });

  it("lays out each row as the ready row is laid out", () => {
    const { lists, unmount } = loadingLists();
    const skeletonRows = [
      ...lists!.querySelectorAll<HTMLElement>("[data-env-group-row-skeleton]"),
    ];
    // One linked group, then one to link.
    expect(skeletonRows).toHaveLength(2);
    const loading = {
      lists: lists!.className,
      sections: [...lists!.children].map((section) => section.className),
      boxes: skeletonRows.map((row) => row.parentElement!.className),
      rows: skeletonRows.map((row) => row.className),
      names: skeletonRows.map((row) => row.children[0].className),
      actions: skeletonRows.map((row) => row.children[1].className),
    };
    // The linked row reserves its badge and Unlink at their own words.
    expect(within(skeletonRows[0]).getByText("Linked")).toBeInTheDocument();
    expect(within(skeletonRows[0]).getByText("Unlink")).toBeInTheDocument();
    expect(within(skeletonRows[1]).queryByText("Linked")).toBeNull();
    unmount();

    mockUseEnvGroups.mockReturnValue(
      groupsResult([group("linked", ["web"]), group("available", [])]),
    );
    const { container } = render(<EnvGroupsPanel serviceId="web" />);
    const rows = [...container.querySelectorAll("li")];
    expect(rows).toHaveLength(2);
    const sections = [...container.querySelectorAll("section")];
    expect({
      lists: sections[0].parentElement!.className,
      sections: sections.map((section) => section.className),
      boxes: rows.map((row) => row.parentElement!.className),
      rows: rows.map((row) => row.className),
      // The name and the control sit in a `contents` wrapper.
      names: rows.map((row) => row.children[0].children[0].className),
      actions: rows.map((row) => row.children[1].className),
    }).toEqual(loading);
  });

  // The row to link reserves the face of a repository-built service with
  // Auto-Deploy on, in the ready face's classes, so its words wrap on a phone
  // where the ready ones do (w1/213).
  it("reserves the Link face in the ready face's classes", () => {
    const { lists, unmount } = loadingLists();
    const toLink = lists!.querySelectorAll<HTMLElement>(
      "[data-env-group-row-skeleton]",
    )[1];
    const label = within(toLink).getByText("Link, rebuild, and deploy");
    const reserved = {
      label: label.className,
      face: [...label.parentElement!.classList],
    };
    unmount();

    serviceKind.autoDeploy = true;
    mockUseEnvGroups.mockReturnValue(groupsResult([group("available", [])]));
    render(<EnvGroupsPanel serviceId="web" />);
    const face = screen.getByRole("button", {
      name: "Link, rebuild, and deploy: available",
    });
    expect(reserved.label).toBe(face.querySelector("span")!.className);
    expect(reserved.face).toEqual(expect.arrayContaining([...face.classList]));
  });

  it("reserves the badge and Unlink in the page's language", async () => {
    await i18n.changeLanguage("zh");
    try {
      const { lists } = loadingLists();
      const row = lists!.querySelector<HTMLElement>(
        "[data-env-group-row-skeleton]",
      )!;
      expect(within(row).getByText("取消关联")).toBeInTheDocument();
      expect(within(row).queryByText("Unlink")).toBeNull();
    } finally {
      await i18n.changeLanguage("en");
    }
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

  it("offers the staging and workspace groups when Server reports staging", async () => {
    primeIndexWithoutCurrentService();
    mockServiceEnvironmentId = "evm-staging";
    threeScopes();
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

    expect(scopeState.retry).not.toHaveBeenCalled();
  });

  it("keeps known Workspace behavior even over a stale index entry", () => {
    primeIndexWithoutCurrentService();
    // The index still says staging; Server says the service is workspace-scoped.
    scopeState.serviceEnvironmentById = new Map([["web", "evm-staging"]]);
    mockServiceEnvironmentId = null;
    threeScopes();
    render(<EnvGroupsPanel serviceId="web" />);

    expect(screen.getByText("evg-clone")).toBeInTheDocument();
    expect(screen.queryByText("evg-staging")).toBeNull();
    expect(screen.getByText("Available to link (1)")).toBeInTheDocument();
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
  });
});
