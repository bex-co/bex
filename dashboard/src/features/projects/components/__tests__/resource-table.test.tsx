import { useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ResourceTable } from "../resource-table";
import type { ResourceRow } from "../../types";
import { toServiceRow } from "../../hooks/use-grouped-resources";
import {
  RESOURCE_SORT_STORAGE_KEY,
  resetUnsavedSortStateForTests,
} from "../../lib/resource-sort";
import { formatRelativeAge } from "@/features/services/lib/format";
import { toServiceView } from "@/features/services/lib/status";
import { translator } from "@/test/translator";
import { memoryStorage } from "@/test/mocks/storage";
import i18n, { ensureLanguage } from "@/i18n/init";

vi.mock("@tanstack/react-router", async () => {
  const { PlainLink } = await import("@/test/mocks/router-link");
  return { Link: PlainLink };
});
vi.mock("@/features/services/components/service-status-badge", () => ({
  ServiceStatusBadge: () => <span>Running</span>,
}));
vi.mock("@/features/services/components/service-row-actions", () => ({
  ServiceRowActions: () => <button>service options</button>,
}));
vi.mock("@/features/databases/components/database-status-badge", () => ({
  DatabaseStatusBadge: () => <span>Available</span>,
}));
vi.mock("@/features/databases/components/database-row-actions", () => ({
  DatabaseRowActions: () => <button>database options</button>,
}));
vi.mock("@/features/keyvalue/components/key-value-status-badge", () => ({
  KeyValueStatusBadge: () => <span>Available</span>,
}));
vi.mock("@/features/keyvalue/components/key-value-row-actions", () => ({
  KeyValueRowActions: () => <button>key value options</button>,
}));

const createdAt = "2020-01-01T00:00:00Z";
const updatedAt = "2026-07-01T00:00:00Z";
/** bex's data center, which the dashboard names in its own language. */
const FSN1 = { id: "fsn1", name: "Falkenstein, Germany" };
/** A data center this dashboard does not know: shown as the API names it. */
const ELSEWHERE = { id: "xyz9", name: "Elsewhere, Mars" };
const rows: ResourceRow[] = [
  {
    kind: "service",
    id: "srv-api",
    name: "API",
    createdAt,
    updatedAt,
    runtime: "Node",
    dataCenter: ELSEWHERE,
    blueprintId: "exs-bp1",
    service: {
      id: "srv-api",
      name: "API",
      type: "web_service",
      phase: "Running",
      suspended: false,
    } as never,
  },
  {
    kind: "database",
    id: "dpg-main",
    name: "Main DB",
    createdAt,
    updatedAt: null,
    runtime: "PostgreSQL 16",
    dataCenter: null,
    blueprintId: null,
    database: {
      id: "dpg-main",
      name: "Main DB",
      status: "available",
      suspended: "not_suspended",
    } as never,
  },
  {
    kind: "keyvalue",
    id: "red-cache",
    name: "Cache",
    createdAt,
    updatedAt: "2026-07-02T00:00:00Z",
    runtime: "Valkey 8.1",
    dataCenter: ELSEWHERE,
    blueprintId: null,
    keyValue: {
      id: "red-cache",
      name: "Cache",
      status: "available",
      suspended: false,
    } as never,
  },
  {
    kind: "envgroup",
    id: "evg-shared",
    name: "Shared config",
    createdAt,
    updatedAt,
    runtime: null,
    dataCenter: null,
    blueprintId: null,
    envGroup: { id: "evg-shared", name: "Shared config" } as never,
  },
];

const commonProps = {
  servicePending: null,
  onRunServiceAction: vi.fn(),
};

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  resetUnsavedSortStateForTests();
});

describe("ResourceTable", () => {
  it("renders Render's unified ServicesTable columns: Type icon, Service Name, Blueprint badge, Status, Runtime pill, Data center (Render's Region), Updated", () => {
    render(<ResourceTable rows={rows} {...commonProps} />);

    expect(
      screen.getByRole("columnheader", { name: "Type" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Service Name" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Status" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Runtime" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Data center" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("columnheader", { name: "Region" })).toBeNull();
    expect(
      screen.getByRole("columnheader", { name: "Updated" }),
    ).toBeInTheDocument();

    // Runtime is rendered as a pill badge.
    const nodePill = screen.getByText("Node").closest('[data-slot="badge"]');
    expect(nodePill).not.toBeNull();
    expect(nodePill).toHaveClass("rounded-full");
    expect(screen.getByText("PostgreSQL 16")).toBeInTheDocument();
    expect(screen.getByText("Valkey 8.1")).toBeInTheDocument();

    // Blueprint badge appears only beside Blueprint-managed rows and links to the Blueprint.
    const apiRow = screen.getByRole("row", { name: /API/ });
    const bpLink = within(apiRow).getByRole("link", { name: "Blueprint" });
    expect(bpLink).toHaveAttribute("href", "/blueprints/exs-bp1");
    const dbRow = screen.getByRole("row", { name: /Main DB/ });
    expect(within(dbRow).queryByRole("link", { name: "Blueprint" })).toBeNull();

    expect(screen.getAllByLabelText("Not available").length).toBeGreaterThan(0);
    expect(
      screen.getAllByText(formatRelativeAge(updatedAt, translator("en")))
        .length,
    ).toBeGreaterThan(0);
    expect(
      screen.queryByText(formatRelativeAge(createdAt, translator("en"))),
    ).not.toBeInTheDocument();
  });

  // w4/549: an env group has no status, runtime or data center, so its dashes
  // say the columns don't apply; a datastore's missing data center is still
  // missing.
  it("reads an env group's empty cells as not applicable", () => {
    render(<ResourceTable rows={rows} {...commonProps} />);
    const group = screen.getByRole("row", { name: /Shared config/ });
    expect(within(group).getAllByLabelText("Not applicable")).toHaveLength(3);
    expect(within(group).queryByLabelText("Not available")).toBeNull();
    const database = screen.getByRole("row", { name: /Main DB/ });
    // Its data center and update time are genuinely missing.
    expect(within(database).getAllByLabelText("Not available")).toHaveLength(2);
  });

  // w4/047 + w3/m721: the leading icon cell names each service's SPECIFIC kind
  // as its accessible label and tooltip, never collapsing to "Service".
  it("renders each service's specific type icon label and tooltip", async () => {
    const user = userEvent.setup();
    const typed: ResourceRow[] = [
      {
        kind: "service",
        id: "srv-web",
        name: "Web",
        createdAt,
        updatedAt,
        runtime: "Node",
        dataCenter: FSN1,
        service: { id: "srv-web", name: "Web", type: "web_service" } as never,
      },
      {
        kind: "service",
        id: "srv-cron",
        name: "Cron",
        createdAt,
        updatedAt,
        runtime: "Node",
        dataCenter: FSN1,
        service: { id: "srv-cron", name: "Cron", type: "cron_job" } as never,
      },
      {
        kind: "service",
        id: "srv-priv",
        name: "Priv",
        createdAt,
        updatedAt,
        runtime: "Node",
        dataCenter: FSN1,
        service: {
          id: "srv-priv",
          name: "Priv",
          type: "private_service",
        } as never,
      },
    ];
    render(<ResourceTable rows={typed} {...commonProps} />);

    const webIcon = screen.getByRole("img", { name: "Web Service" });
    expect(webIcon).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "Cron Job" })).toBeInTheDocument();
    expect(
      screen.getByRole("img", { name: "Private Service" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("img", { name: "Service" })).toBeNull();

    await user.hover(webIcon);
    expect(await screen.findByRole("tooltip")).toHaveTextContent("Web Service");
  });

  // w34-routine/595: as on Render, a service's Updated cell and its place are
  // its last deploy's. A rename moves updatedAt and neither of them; a service
  // that never deployed shows updatedAt.
  it("shows and sorts a service by its last deploy, and by updatedAt when it never deployed", () => {
    const service = (
      name: string,
      updatedAt: string,
      lastDeployedAt: string | null,
    ) =>
      toServiceRow(
        toServiceView({
          id: `srv-${name}`,
          name,
          type: "web_service",
          updatedAt,
          lastDeployedAt,
        } as never),
      );
    render(
      <ResourceTable
        rows={[
          service("renamed", "2026-07-20T00:00:00Z", "2026-05-01T00:00:00Z"),
          service("never", "2026-06-01T00:00:00Z", null),
          service("deployed", "2026-07-01T00:00:00Z", "2026-07-01T00:00:09Z"),
        ]}
        {...commonProps}
      />,
    );

    const age = (at: string) => formatRelativeAge(at, translator("en"))!;
    const [, ...body] = screen.getAllByRole("row");
    expect(
      body.map((row) => within(row).getByRole("link").textContent),
    ).toEqual(["deployed", "never", "renamed"]);
    expect(
      within(body[1]).getByText(age("2026-06-01T00:00:00Z")),
    ).toBeInTheDocument();
    expect(
      within(body[2]).getByText(age("2026-05-01T00:00:00Z")),
    ).toBeInTheDocument();
  });

  it("sorts every column with aria-sort, remembers the choice in localStorage, and keeps selection stable", async () => {
    const user = userEvent.setup();
    function SelectableTable() {
      const [selected, setSelected] = useState<Set<string>>(() => new Set());
      return (
        <>
          <output aria-label="selection">
            {[...selected].sort().join(",")}
          </output>
          <ResourceTable
            rows={rows.slice(0, 3)}
            selectedKeys={selected}
            onSelectedKeysChange={setSelected}
            {...commonProps}
          />
        </>
      );
    }

    const { unmount } = render(<SelectableTable />);
    const rowOrder = () =>
      screen
        .getAllByRole("row")
        .slice(1)
        .map((r) => within(r).getAllByRole("link")[0].textContent);

    // Default sort is Updated descending (Cache Jul 2 → API Jul 1 → Main DB null last).
    expect(
      screen.getByRole("columnheader", { name: "Updated" }),
    ).toHaveAttribute("aria-sort", "descending");
    expect(rowOrder()).toEqual(["Cache", "API", "Main DB"]);

    // Select API before sorting.
    await user.click(screen.getByRole("checkbox", { name: "Select API" }));
    expect(screen.getByLabelText("selection")).toHaveTextContent(
      "service:srv-api",
    );

    // Click Service Name → ascending, then click again → descending.
    const nameHeader = screen.getByRole("columnheader", {
      name: "Service Name",
    });
    const nameButton = within(nameHeader).getByRole("button", {
      name: "Service Name",
    });
    await user.click(nameButton);
    expect(nameHeader).toHaveAttribute("aria-sort", "ascending");
    expect(rowOrder()).toEqual(["API", "Cache", "Main DB"]);

    await user.click(nameButton);
    expect(nameHeader).toHaveAttribute("aria-sort", "descending");
    expect(rowOrder()).toEqual(["Main DB", "Cache", "API"]);

    // Selection remains bound to service:srv-api after re-sorting.
    expect(screen.getByRole("checkbox", { name: "Select API" })).toBeChecked();
    expect(screen.getByLabelText("selection")).toHaveTextContent(
      "service:srv-api",
    );

    // Persisted in localStorage and restored on remount.
    expect(localStorage.getItem(RESOURCE_SORT_STORAGE_KEY)).toBe(
      JSON.stringify({ sortKey: "name", sortDirection: "descending" }),
    );
    unmount();
    render(<ResourceTable rows={rows.slice(0, 3)} {...commonProps} />);
    expect(
      screen.getByRole("columnheader", { name: "Service Name" }),
    ).toHaveAttribute("aria-sort", "descending");
    expect(rowOrder()).toEqual(["Main DB", "Cache", "API"]);
  });

  it("selects one row and the full visible set with stable kind:id identity", async () => {
    const user = userEvent.setup();
    function SelectableTable() {
      const [selected, setSelected] = useState<Set<string>>(() => new Set());
      return (
        <>
          <output aria-label="selection">
            {[...selected].sort().join(",")}
          </output>
          <ResourceTable
            rows={rows.slice(0, 2)}
            selectedKeys={selected}
            onSelectedKeysChange={setSelected}
            {...commonProps}
          />
        </>
      );
    }
    render(<SelectableTable />);

    await user.click(screen.getByRole("checkbox", { name: "Select API" }));
    expect(screen.getByLabelText("selection")).toHaveTextContent(
      "service:srv-api",
    );
    await user.click(
      screen.getByRole("checkbox", { name: "Select all visible resources" }),
    );
    expect(screen.getByLabelText("selection")).toHaveTextContent(
      "database:dpg-main,service:srv-api",
    );
  });

  // w10/m1021: the Data center column, where Render's table has Region, names
  // the data center the API answers (ADR128): in the dashboard language for
  // an id it knows, as the API names it otherwise.
  it("names fsn1 in the dashboard language", async () => {
    const fsn1: ResourceRow[] = [{ ...rows[0], dataCenter: FSN1 }];
    const { unmount } = render(<ResourceTable rows={fsn1} {...commonProps} />);
    expect(screen.getByText("Falkenstein, Germany")).toBeInTheDocument();
    unmount();

    await ensureLanguage("ja");

    await i18n.changeLanguage("ja");
    try {
      render(<ResourceTable rows={fsn1} {...commonProps} />);
      expect(
        screen.getByText("ファルケンシュタイン（ドイツ）"),
      ).toBeInTheDocument();
      expect(screen.queryByText("Falkenstein, Germany")).toBeNull();
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  it("shows the API's name for a data center it does not know", () => {
    render(<ResourceTable rows={rows} {...commonProps} />);
    const api = screen.getByRole("row", { name: /API/ });
    expect(within(api).getByText("Elsewhere, Mars")).toBeInTheDocument();
    expect(screen.getAllByText("Elsewhere, Mars")).toHaveLength(2);
    expect(screen.queryByText("xyz9")).toBeNull();
    expect(screen.queryByText("Falkenstein, Germany")).toBeNull();
  });

  // w22/m603 + w3/m721: Render lists an environment's sandbox groups with its
  // services: icon tooltip "Sandbox Group", status Ready, the Default badge on
  // the workspace's default group, its data center, no runtime, and no row Options menu.
  it("renders a sandbox group row as Render lists one", () => {
    const groupRow = (id: string, isDefault: boolean): ResourceRow => ({
      kind: "sandboxgroup",
      id,
      name: id === "sbg-default" ? "agents" : "batch",
      createdAt,
      updatedAt,
      runtime: null,
      dataCenter: FSN1,
      sandboxGroup: { id, isDefault } as never,
    });
    render(
      <ResourceTable
        rows={[groupRow("sbg-default", true), groupRow("sbg-other", false)]}
        selectedKeys={new Set()}
        onSelectedKeysChange={vi.fn()}
        {...commonProps}
      />,
    );

    const agents = screen.getByRole("row", { name: /agents/ });
    expect(
      within(agents).getByRole("link", { name: "agents" }),
    ).toHaveAttribute("href", "/sandbox-groups/sbg-default");
    expect(
      within(agents).getByRole("img", { name: "Sandbox Group" }),
    ).toBeInTheDocument();
    expect(within(agents).getByText("Default")).toBeInTheDocument();
    expect(within(agents).getByText("Ready")).toBeInTheDocument();
    expect(
      within(agents).getByText("Falkenstein, Germany"),
    ).toBeInTheDocument();
    // Only the runtime does not apply; nothing is missing.
    expect(within(agents).getAllByLabelText("Not applicable")).toHaveLength(1);
    expect(within(agents).queryByLabelText("Not available")).toBeNull();
    // Selectable, with no per-row actions.
    expect(within(agents).queryAllByRole("button")).toEqual([]);
    expect(
      within(agents).getByRole("checkbox", { name: "Select agents" }),
    ).toBeInTheDocument();

    const batch = screen.getByRole("row", { name: /batch/ });
    expect(within(batch).queryByText("Default")).toBeNull();
    expect(within(batch).getByText("Ready")).toBeInTheDocument();
  });

  // w1/177: Render's env groups table (`hiddenColumnKeys: ["environment"]`)
  // takes no selection: an env group moves from its own page.
  it("draws the env groups table without checkboxes, even when given a selection", () => {
    const group: ResourceRow = {
      kind: "envgroup",
      id: "evg-shared",
      name: "Shared config",
      createdAt,
      updatedAt,
      runtime: null,
      dataCenter: null,
      envGroup: {
        id: "evg-shared",
        name: "Shared config",
        ownerId: "tea-1",
        environmentId: "evm-1",
        createdAt,
        updatedAt,
        revision: "1",
        availability: null,
        serviceLinks: [],
        envVarKeys: [],
        secretFileNames: [],
      },
    };
    render(
      <ResourceTable
        rows={[group]}
        envGroupColumns
        selectedKeys={new Set(["envgroup:evg-shared"])}
        onSelectedKeysChange={vi.fn()}
        {...commonProps}
      />,
    );
    expect(screen.queryAllByRole("checkbox")).toEqual([]);
    expect(
      screen.getAllByRole("columnheader").map((head) => head.textContent),
    ).toEqual(["Env Group Name", "Updated", "Actions"]);
    expect(
      screen.getByRole("row", { name: /Shared config/ }),
    ).not.toHaveAttribute("data-state");
  });

  it("draws a dash, not 0, for a group whose names are hidden", () => {
    const row = (id: string, revision: string, envVarKeys: string[]) => ({
      key: `envgroup:${id}`,
      kind: "envgroup" as const,
      id,
      name: id,
      createdAt: null,
      updatedAt: null,
      runtime: null,
      dataCenter: null,
      envGroup: {
        id,
        name: id,
        ownerId: "tea-1",
        environmentId: "evm-1",
        createdAt: null,
        updatedAt: null,
        revision,
        availability: null,
        serviceLinks: [],
        envVarKeys,
        secretFileNames: [],
      },
    });
    render(
      <ResourceTable
        rows={[
          row("evg-hidden", "", []),
          row("evg-shown", "1", ["A"]),
          row("evg-empty", "1", []),
        ]}
        envGroupColumns
        {...commonProps}
      />,
    );
    const count = (id: string) =>
      within(
        screen.getByRole("link", { name: id }).closest("tr")!,
      ).getAllByRole("cell")[1]!;
    expect(within(count("evg-hidden")).getByLabelText("Hidden")).toBeVisible();
    expect(count("evg-shown")).toHaveTextContent("1");
    expect(count("evg-empty")).toHaveTextContent("0");
  });

  it("omits unused Env Vars and Secret Files columns in envGroupColumns mode", () => {
    const makeGroupRow = (
      id: string,
      envVarKeys: string[],
      secretFileNames: string[],
    ): ResourceRow => ({
      kind: "envgroup",
      id,
      name: id,
      createdAt,
      updatedAt,
      runtime: null,
      dataCenter: null,
      envGroup: {
        id,
        name: id,
        ownerId: "tea-1",
        environmentId: "evm-1",
        createdAt,
        updatedAt,
        revision: "1",
        availability: null,
        serviceLinks: [],
        envVarKeys,
        secretFileNames,
      },
    });

    const { rerender } = render(
      <ResourceTable
        rows={[makeGroupRow("evg-empty", [], [])]}
        envGroupColumns
        {...commonProps}
      />,
    );
    expect(
      screen.getByRole("columnheader", { name: "Env Group Name" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("columnheader", { name: "Env Vars" })).toBeNull();
    expect(
      screen.queryByRole("columnheader", { name: "Secret Files" }),
    ).toBeNull();

    rerender(
      <ResourceTable
        rows={[makeGroupRow("evg-vars", ["API_KEY"], [])]}
        envGroupColumns
        {...commonProps}
      />,
    );
    expect(
      screen.getByRole("columnheader", { name: "Env Vars" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("columnheader", { name: "Secret Files" }),
    ).toBeNull();

    rerender(
      <ResourceTable
        rows={[makeGroupRow("evg-both", ["API_KEY"], ["cert.pem"])]}
        envGroupColumns
        {...commonProps}
      />,
    );
    expect(
      screen.getByRole("columnheader", { name: "Env Vars" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Secret Files" }),
    ).toBeInTheDocument();
  });

  // w3-routine/214: sibling EnvGroupTableRow shares Render's Env Groups row
  // layout and must not clip the 24-char evg- ID + linked-services count at max-w-64.
  it("renders the env group ID and linked-services subtitle untruncated on one line in envGroupColumns mode", () => {
    const groupRow: ResourceRow = {
      kind: "envgroup",
      id: "evg-dbeqqeho11ns7394187g",
      name: "shared-config",
      createdAt,
      updatedAt,
      runtime: null,
      dataCenter: null,
      envGroup: {
        id: "evg-dbeqqeho11ns7394187g",
        name: "shared-config",
        ownerId: "tea-1",
        environmentId: "evm-1",
        createdAt,
        updatedAt,
        revision: "1",
        availability: null,
        serviceLinks: [],
        envVarKeys: [],
        secretFileNames: [],
      },
    };
    const { container } = render(
      <ResourceTable rows={[groupRow]} envGroupColumns {...commonProps} />,
    );

    expect(
      container.querySelector('[data-slot="table-container"]'),
    ).toHaveClass("overflow-x-auto");
    const subtitle = screen.getByText(
      "evg-dbeqqeho11ns7394187g · 0 linked services",
    );
    expect(subtitle.tagName).toBe("P");
    expect(subtitle).toHaveClass(
      "whitespace-nowrap",
      "font-mono",
      "text-xs",
      "text-muted-foreground",
    );
    expect(subtitle).not.toHaveClass("max-w-64");
    expect(subtitle).not.toHaveClass("truncate");
  });
});
