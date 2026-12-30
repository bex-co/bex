import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { SandboxGroupDetailProvider } from "@/features/sandbox-group-pages/lib/group-detail";

const toasts = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
}));
vi.mock("sonner", () => ({ toast: toasts }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({
    to,
    search,
    children,
    ...rest
  }: {
    to: string;
    search?: Record<string, string>;
    children: ReactNode;
  }) => (
    <a href={`${to}?${new URLSearchParams(search ?? {}).toString()}`} {...rest}>
      {children}
    </a>
  ),
}));

const state = vi.hoisted(() => ({
  snapshots: {} as Record<string, unknown>,
  snapshotCalls: [] as Record<string, unknown>[],
  started: {} as Record<string, unknown>,
  remove: vi.fn(),
  sources: {} as Record<string, unknown>,
  versions: {} as Record<string, unknown>,
  byId: null as Record<string, unknown> | null,
  byIdCalls: [] as (string | null)[],
}));

vi.mock(
  "@/features/sandbox-group-pages/hooks/use-group-pages",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/sandbox-group-pages/hooks/use-group-pages")
    >()),
    useGroupSnapshots: (q: Record<string, unknown>) => {
      state.snapshotCalls.push(q);
      return state.snapshots;
    },
    useSandboxesStartedFrom: () => state.started,
    useDeleteSnapshot: () => ({ remove: state.remove, pending: false }),
    useSnapshotDetails: () => ({
      snapshot: null,
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    }),
    useGroupImageSources: () => state.sources,
    useImageVersions: () => state.versions,
    useImageVersion: (_group: string, _owner: string, id: string | null) => {
      state.byIdCalls.push(id);
      return state.byId;
    },
  }),
);

import { SnapshotsPage } from "@/features/sandbox-group-pages/components/snapshots-page";
import { ImagesPage } from "@/features/sandbox-group-pages/components/images-page";
import type { ImageDrawerTab } from "@/features/sandbox-group-pages/lib/drawer-tabs";

const GROUP = {
  __typename: "SandboxGroup" as const,
  id: "sbg-dc44tha9086ovmjtv6c0",
  name: "agents",
  region: "oregon",
  dataCenter: {
    __typename: "DataCenter" as const,
    id: "fsn1",
    name: "Falkenstein, Germany",
  },
  isDefault: false,
  environmentId: null,
  concurrencyLimit: 20,
  ownerId: "tea-a",
  createdAt: null,
  updatedAt: null,
  credentialCount: 0,
};

function snapshot(
  id: string,
  status: string,
  over: Record<string, unknown> = {},
) {
  return {
    __typename: "SandboxSnapshot" as const,
    id,
    sandboxGroupId: GROUP.id,
    name: `snap-${id.slice(-1)}`,
    kind: "filesystem",
    status,
    sourceSandboxId: "sbx-0000000000000000000a",
    planSpec: {
      __typename: "SandboxPlanSpec" as const,
      name: "1c-2g",
      cpus: 1,
      memoryGb: 2,
    },
    sizeBytes: 1024,
    failureCode: null,
    requestedAt: "2026-11-26T10:00:00Z",
    capturedAt: status === "available" ? "2026-11-26T10:01:00Z" : null,
    expiresAt: "2026-12-03T10:00:00Z",
    ttlSeconds: 604800,
    ...over,
  };
}

function wrap(children: ReactNode) {
  return (
    <SandboxGroupDetailProvider value={{ group: GROUP, refetch: vi.fn() }}>
      {children}
    </SandboxGroupDetailProvider>
  );
}

function refusal(message: string, code: string) {
  return new CombinedGraphQLErrors({
    errors: [{ message, extensions: { code } }],
  });
}

describe("SnapshotsPage (w1/m658)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    state.snapshotCalls = [];
    state.snapshots = {
      snapshots: [
        snapshot("snp-0000000000000000000a", "available", {
          ttlSeconds: 0,
          expiresAt: "9999-12-31T23:59:59Z",
        }),
        snapshot("snp-0000000000000000000b", "failed", {
          failureCode: "DEADLINE_EXCEEDED",
        }),
        snapshot("snp-0000000000000000000c", "creating"),
      ],
      cursor: null,
      hasMore: false,
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    };
    state.started = { sandboxes: [], loading: false, error: undefined };
    state.remove = vi.fn().mockResolvedValue(undefined);
  });

  it("lists Render's statuses, failure texts and Never", () => {
    render(
      wrap(
        <SnapshotsPage
          openSnapshotId={undefined}
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    const table = screen.getAllByRole("table")[0];
    expect(within(table).getByText("Available")).toBeInTheDocument();
    expect(within(table).getByText("Capturing")).toBeInTheDocument();
    expect(within(table).getByText("Failed")).toBeInTheDocument();
    expect(
      within(table).getByText("This capture timed out."),
    ).toBeInTheDocument();
    expect(within(table).getByText("Never")).toBeInTheDocument();
  });

  it("searches the group's snapshots", async () => {
    render(
      wrap(
        <SnapshotsPage
          openSnapshotId={undefined}
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    await userEvent.type(
      screen.getByRole("searchbox", { name: "Search snapshots" }),
      "nightly",
    );
    await waitFor(() =>
      expect(state.snapshotCalls.at(-1)).toMatchObject({
        search: "nightly",
        groupId: GROUP.id,
      }),
    );
  });

  it("goes back to the search from Clear filters, by keyboard (w3-routine/338)", async () => {
    state.snapshots = { ...state.snapshots, snapshots: [] };
    render(
      wrap(
        <SnapshotsPage
          openSnapshotId={undefined}
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    const user = userEvent.setup();
    const search = screen.getByRole("searchbox", { name: "Search snapshots" });
    await user.type(search, "zzz");
    await press(user, screen.getByRole("button", { name: "Clear filters" }));
    expect(search).toHaveValue("");
    expect(search).toHaveFocus();
  });

  it("deletes a snapshot after its sudo phrase", async () => {
    render(
      wrap(
        <SnapshotsPage
          openSnapshotId="snp-0000000000000000000a"
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    const drawer = screen.getByRole("dialog");
    expect(within(drawer).getByText("Kept until deleted")).toBeInTheDocument();
    await userEvent.click(
      within(drawer).getByRole("button", { name: "Delete snapshot" }),
    );
    const confirm = await screen.findByRole("alertdialog");
    const button = within(confirm).getByRole("button", {
      name: "Delete snapshot",
    });
    expect(button).toBeDisabled();
    await userEvent.type(
      within(confirm).getByRole("textbox"),
      "sudo delete snapshot snap-a",
    );
    await userEvent.click(button);
    expect(state.remove).toHaveBeenCalledWith("snp-0000000000000000000a");
    expect(toasts.success).toHaveBeenCalledWith("Deleted snapshot snap-a");
  });

  // w8-routine/520: Render's banner under a failed snapshot's title, with
  // View in timeline (`Y_e`).
  it("links a failed snapshot to its event on its source sandbox's Events tab", () => {
    render(
      wrap(
        <SnapshotsPage
          openSnapshotId="snp-0000000000000000000b"
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    const drawer = screen.getByRole("dialog");
    expect(within(drawer).getByRole("alert")).toHaveTextContent(
      "This capture timed out. Create a new snapshot to try again. New sandboxes can't start from it.",
    );
    expect(
      within(drawer).getByRole("link", { name: "View in timeline" }),
    ).toHaveAttribute(
      "href",
      "/sandbox-groups/$sandboxGroupId?sandbox=sbx-0000000000000000000a&event=snp-0000000000000000000b",
    );
  });

  it("offers no View in timeline on a snapshot that did not fail", () => {
    render(
      wrap(
        <SnapshotsPage
          openSnapshotId="snp-0000000000000000000a"
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    const drawer = screen.getByRole("dialog");
    expect(within(drawer).queryByRole("alert")).toBeNull();
    expect(
      within(drawer).queryByRole("link", { name: "View in timeline" }),
    ).toBeNull();
  });

  // Render's page shows its server's reason for a refused delete, and "Couldn't
  // delete the snapshot. Try again." when there is none.
  it.each([
    [
      "bex-api's refusal of a capture still running",
      "c",
      refusal(
        "snapshot snp-0000000000000000000c is still being captured; delete it once it is available or failed",
        "snapshot_creating",
      ),
      "Snapshot snp-0000000000000000000c is still being captured; delete it once it is available or failed",
    ],
    [
      "bex-api's refusal of a finished one",
      "a",
      refusal("forbidden", "FORBIDDEN"),
      "Forbidden",
    ],
    [
      "that a capture still running was not deleted when the request never got through",
      "c",
      new TypeError("Failed to fetch"),
      "Couldn't delete the snapshot. Try again.",
    ],
  ])("shows %s", async (_what, letter, failure, shown) => {
    state.remove = vi.fn().mockRejectedValue(failure);
    render(
      wrap(
        <SnapshotsPage
          openSnapshotId={`snp-0000000000000000000${letter}`}
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    await userEvent.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "Delete snapshot",
      }),
    );
    const confirm = await screen.findByRole("alertdialog");
    await userEvent.type(
      within(confirm).getByRole("textbox"),
      `sudo delete snapshot snap-${letter}`,
    );
    await userEvent.click(
      within(confirm).getByRole("button", { name: "Delete snapshot" }),
    );
    expect(toasts.error).toHaveBeenCalledWith(shown);
  });

  it("starts an empty group with Render's snapshot starter code", () => {
    state.snapshots = { ...state.snapshots, snapshots: [] };
    render(
      wrap(
        <SnapshotsPage
          openSnapshotId={undefined}
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    expect(screen.getByText("Create your first snapshot")).toBeInTheDocument();
    expect(
      screen.getByText(
        `bex sandboxes create --from my-first-snapshot --group ${GROUP.id}`,
      ),
    ).toBeInTheDocument();
  });
});

function build(id: string, status: string, over: Record<string, unknown> = {}) {
  return {
    __typename: "SandboxImage" as const,
    id,
    sandboxGroupId: GROUP.id,
    name: "runtime",
    source: {
      __typename: "SandboxImageSource" as const,
      repository: "ghcr.io/acme",
      image: "runtime",
      reference: "v2",
    },
    sourceDigest: "sha256:" + "a".repeat(64),
    status,
    failureReason: null,
    createdAt: "2026-11-26T10:00:00Z",
    finishedAt: null,
    ...over,
  };
}

describe("ImagesPage (w1/m658)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    const failed = build("sbb-0000000000000000000b", "failed", {
      failureReason: "fetch source image: manifest unknown",
    });
    const ok = build("sbb-0000000000000000000a", "succeeded", {
      source: {
        __typename: "SandboxImageSource",
        repository: "ghcr.io/acme",
        image: "runtime",
        reference: "v1",
      },
    });
    state.sources = {
      sources: [
        {
          __typename: "SandboxBuildSource",
          name: "runtime",
          source: failed.source,
          latestBuild: failed,
          latestSucceededBuild: ok,
        },
        {
          __typename: "SandboxBuildSource",
          name: "tools",
          source: failed.source,
          latestBuild: build("sbb-0000000000000000000c", "running", {
            name: "tools",
          }),
          latestSucceededBuild: null,
        },
        {
          __typename: "SandboxBuildSource",
          name: "broken",
          source: failed.source,
          latestBuild: build("sbb-0000000000000000000d", "failed", {
            name: "broken",
          }),
          latestSucceededBuild: null,
        },
      ],
      cursor: null,
      hasMore: false,
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    };
    state.versions = {
      versions: [failed, ok],
      loading: false,
      error: undefined,
    };
    state.started = { sandboxes: [], loading: false, error: undefined };
    state.byId = null;
    state.byIdCalls = [];
  });

  it("reads each name's status from its builds, with Render's failure words", () => {
    render(
      wrap(
        <ImagesPage
          openImage={undefined}
          openTab="versions"
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    const table = screen.getAllByRole("table")[0];
    const rows = within(table).getAllByRole("row").slice(1);
    expect(within(rows[0]).getByText("Available")).toBeInTheDocument();
    expect(
      within(rows[0]).getByText(
        "bex couldn't find the image. Check the image name and tag.",
      ),
    ).toBeInTheDocument();
    expect(within(rows[1]).getByText("Importing")).toBeInTheDocument();
    expect(within(rows[2]).getByText("Unavailable")).toBeInTheDocument();
  });

  it.each<[ImageDrawerTab, string]>([
    ["versions", "Latest"],
    ["details", "Latest available version"],
    ["sandboxes", "No sandboxes have started from this image."],
  ])("opens the drawer's %s tab", (tab, text) => {
    render(
      wrap(
        <ImagesPage
          openImage="runtime"
          openTab={tab}
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    expect(
      within(screen.getByRole("dialog")).getByText(text),
    ).toBeInTheDocument();
  });

  // t009's production walk: the drawer drew a header and six detail rows with
  // no tab bar while the versions loaded, then a 38 px tab bar and a version
  // list appeared. It now draws the ready header, tabs and a version row.
  it("draws the drawer's header, tabs and a version row while the versions load", () => {
    state.versions = { versions: [], loading: true, error: undefined };
    const page = (
      <ImagesPage
        openImage="runtime"
        openTab="versions"
        onOpen={vi.fn()}
        onClose={vi.fn()}
      />
    );
    const { rerender } = render(wrap(page));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByRole("status")).toHaveTextContent("Loading");
    const shape = () => ({
      header: [
        ...dialog.querySelector("[data-slot=sheet-header]")!.children,
      ].map((line) => line.className.includes("items-center")),
      tabs: within(dialog)
        .getAllByRole("tab", { hidden: true })
        .map((tab) => tab.textContent),
      rows: [...dialog.querySelectorAll("ul > li")].map((li) => [
        li.className,
        li.children.length,
      ]),
    });
    const loading = shape();
    expect(loading.tabs).toEqual(["Versions", "Details", "Sandboxes"]);

    state.versions = {
      versions: [build("sbb-0000000000000000000a", "succeeded")],
      loading: false,
      error: undefined,
    };
    rerender(wrap(page));
    expect(within(dialog).queryByRole("status")).toBeNull();
    expect(shape().tabs).toEqual(loading.tabs);
    expect(shape().rows).toEqual(loading.rows);
    expect(shape().header).toHaveLength(loading.header.length);
  });

  it("goes back to the search from Clear filters, by keyboard (w3-routine/338)", async () => {
    state.sources = { ...state.sources, sources: [] };
    render(
      wrap(
        <ImagesPage
          openImage={undefined}
          openTab="versions"
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    const user = userEvent.setup();
    const search = screen.getByRole("searchbox", { name: "Search images" });
    await user.type(search, "zzz");
    await press(user, screen.getByRole("button", { name: "Clear filters" }));
    expect(search).toHaveValue("");
    expect(search).toHaveFocus();
  });

  it("starts an empty group with Render's import starter code", () => {
    state.sources = { ...state.sources, sources: [] };
    render(
      wrap(
        <ImagesPage
          openImage={undefined}
          openTab="versions"
          onOpen={vi.fn()}
          onClose={vi.fn()}
        />,
      ),
    );
    expect(screen.getByText("Import your first image")).toBeInTheDocument();
    expect(
      screen.getByText(
        /bex sandbox-groups images import ghcr.io\/acme\/agent-runtime:v1/,
      ),
    ).toBeInTheDocument();
  });

  describe("one version, Render's SandboxBuild (w22/066)", () => {
    const OK = "sbb-0000000000000000000a";
    const FAILED = "sbb-0000000000000000000b";

    function openImages(
      props: { openImage?: string; openVersion?: string } = {},
    ) {
      const onOpen = vi.fn();
      render(
        wrap(
          <ImagesPage
            openImage="runtime"
            openTab="versions"
            onOpen={onOpen}
            onClose={vi.fn()}
            {...props}
          />,
        ),
      );
      return { onOpen, drawer: screen.getByRole("dialog") };
    }

    /** Opens the drawer's actions menu and reads its one item. */
    async function menuItem(menu: string) {
      await userEvent.click(screen.getByRole("button", { name: menu }));
      return screen.findByRole("menuitem");
    }

    it("links each row of Versions to that version", () => {
      const { drawer } = openImages();
      const link = within(drawer).getByRole("link", { name: OK });
      const query = new URLSearchParams(
        link.getAttribute("href")!.split("?")[1],
      );
      expect([...query]).toEqual([
        ["image", "runtime"],
        ["version", OK],
      ]);
    });

    it("opens a version with its status, General and Source, and goes back", async () => {
      state.versions = {
        ...state.versions,
        versions: [
          build(OK, "succeeded", {
            createdAt: "2026-11-26T10:00:00Z",
            finishedAt: "2026-11-26T10:01:05Z",
          }),
        ],
      };
      const { onOpen, drawer } = openImages({ openVersion: OK });
      expect(within(drawer).getByRole("heading", { name: OK })).toBeVisible();
      expect(within(drawer).getByText("Latest")).toBeInTheDocument();
      expect(within(drawer).queryByRole("tab")).toBeNull();
      const rows = Object.fromEntries(
        [...drawer.querySelectorAll("dl > div")].map((row) => [
          row.querySelector("dt")!.textContent,
          row.querySelector("dd")!.textContent,
        ]),
      );
      expect(rows).toMatchObject({
        Digest: "aaaaaaa",
        Duration: "1m 5s",
        Image: "ghcr.io/acme/runtime:v2",
      });
      expect(rows.Started).not.toBe("—");
      expect(rows.Finished).not.toBe("—");
      expect(
        within(drawer).getByRole("button", { name: "Copy digest" }),
      ).toBeInTheDocument();

      await userEvent.click(
        within(drawer).getByRole("button", { name: "Back to runtime" }),
      );
      expect(onOpen).toHaveBeenCalledWith("runtime");
    });

    it("reads an older available version as Available, not Latest", () => {
      const older = "sbb-0000000000000000000c";
      state.versions = {
        ...state.versions,
        versions: [
          build(OK, "succeeded"),
          build(older, "succeeded", { createdAt: "2026-11-25T10:00:00Z" }),
        ],
      };
      const { drawer } = openImages({ openVersion: older });
      expect(within(drawer).getByText("Available")).toBeInTheDocument();
      expect(within(drawer).queryByText("Latest")).toBeNull();
      // A version still importing has neither a finish nor a duration.
      const rows = [...drawer.querySelectorAll("dl > div")].map(
        (row) => row.textContent,
      );
      expect(rows).toContain("Duration—");
    });

    it.each([
      [
        "fetch source image: manifest unknown",
        ["bex couldn't find the image. Check the image name and tag."],
      ],
      [
        "the registry fell over",
        ["An internal error stopped this import.", "the registry fell over"],
      ],
      [null, ["This import failed."]],
    ])("explains a failed import of %j", (reason, lines) => {
      state.versions = {
        ...state.versions,
        versions: [build(FAILED, "failed", { failureReason: reason })],
      };
      const { drawer } = openImages({ openVersion: FAILED });
      const alert = within(drawer).getByRole("alert");
      expect(
        [...alert.querySelectorAll("[data-slot=alert-description] > span")].map(
          (line) => line.textContent,
        ),
      ).toEqual(lines);
    });

    it.each([
      [OK, false],
      [FAILED, true],
    ])(
      "Create sandbox from this version on %s is disabled: %s",
      async (id, disabled) => {
        openImages({ openVersion: id });
        const item = await menuItem("Version actions");
        expect(item).toHaveTextContent("Create sandbox from this version");
        expect(item.hasAttribute("data-disabled")).toBe(disabled);
      },
    );

    it.each([
      ["runtime", false],
      ["broken", true],
    ])(
      "Create sandbox from latest version of %s is disabled: %s",
      async (name, disabled) => {
        if (name === "broken") {
          state.versions = {
            ...state.versions,
            versions: [build("sbb-0000000000000000000d", "failed", { name })],
          };
        }
        openImages({ openImage: name });
        const item = await menuItem("Image actions");
        expect(item).toHaveTextContent("Create sandbox from latest version");
        expect(item.hasAttribute("data-disabled")).toBe(disabled);
      },
    );

    it.each([
      [
        "Version actions",
        OK,
        "Create sandboxes from this version",
        "Create a sandbox from this version",
        `bex sandboxes create --image ${OK} --group ${GROUP.id} --wait`,
        [`const IMAGE_VERSION_ID = "${OK}";`, "// This version of runtime"],
      ],
      [
        "Image actions",
        undefined,
        "Create sandboxes from this image",
        "Create a sandbox from this image",
        `bex sandboxes create --image runtime --group ${GROUP.id} --wait`,
        [
          'const IMAGE_NAME = "runtime";',
          "// By name: the newest version that imported",
        ],
      ],
    ])(
      "%s opens Render's starter code",
      async (menu, openVersion, title, step, command, sdk) => {
        openImages({ openVersion });
        await userEvent.click(await menuItem(menu));
        const dialog = await screen.findByRole("dialog", { name: title });
        expect(
          within(dialog).getByRole("heading", { name: step }),
        ).toBeVisible();
        expect(within(dialog).getByText(command)).toBeInTheDocument();

        await userEvent.click(within(dialog).getByRole("tab", { name: "SDK" }));
        const code = within(dialog).getByText(/sandboxes\.create/).textContent;
        for (const line of sdk) expect(code).toContain(line);
        expect(code).toContain(`sandboxGroupId: SANDBOX_GROUP_ID`);
      },
    );

    it("reads a version off the page of versions by its id", () => {
      const far = "sbb-0000000000000000000z";
      state.byId = build(far, "succeeded");
      const { drawer } = openImages({ openVersion: far });
      expect(state.byIdCalls).toContain(far);
      expect(within(drawer).getByRole("heading", { name: far })).toBeVisible();
    });

    it("opens the image, not another image's version", () => {
      const other = "sbb-0000000000000000000y";
      state.byId = build(other, "succeeded", { name: "tools" });
      const { drawer } = openImages({ openVersion: other });
      expect(
        within(drawer).getByRole("heading", { name: "runtime" }),
      ).toBeVisible();
      expect(
        within(drawer).queryByRole("button", { name: "Back to runtime" }),
      ).toBeNull();
    });

    it("reads nothing by id for a version on the page", () => {
      openImages({ openVersion: OK });
      expect(state.byIdCalls.every((id) => id === null)).toBe(true);
    });
  });
});
