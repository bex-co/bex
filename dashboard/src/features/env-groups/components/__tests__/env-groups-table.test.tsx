import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { EnvGroupsContentSkeleton } from "@/common/components/route-skeletons";
import { EnvGroupsTable } from "@/features/env-groups/components/env-groups-table";
import type { EnvGroupView } from "@/features/env-groups/types";
import {
  ENV_GROUP_SORT_STORAGE_KEY,
  resetUnsavedSortStateForTests,
} from "@/features/projects/lib/resource-sort";

vi.mock("@tanstack/react-router", () => ({
  Link: ({
    children,
    params,
    className,
  }: {
    children?: ReactNode;
    params?: { groupId?: string };
    className?: string;
  }) => (
    <a href={`/env-groups/${params?.groupId ?? ""}`} className={className}>
      {children}
    </a>
  ),
}));

const SCOPE = {
  byId: new Map([
    ["env-prod", { name: "Production", projectId: "prj-1" }],
    ["env-stage", { name: "Staging", projectId: "prj-1" }],
  ]),
  projects: [{ id: "prj-1", name: "storefront" }],
};

function makeGroup(overrides: Partial<EnvGroupView> = {}): EnvGroupView {
  return {
    id: "evg-1",
    name: "shared-config",
    ownerId: "tea-1",
    environmentId: "env-prod",
    revision: "1",
    availability: null,
    envVarKeys: [],
    secretFileNames: [],
    serviceLinks: [],
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-06-01T00:00:00Z",
    ...overrides,
  };
}

function rowNames(): string[] {
  return screen
    .getAllByRole("row")
    .slice(1)
    .map((row) => within(row).getByRole("link").textContent ?? "");
}

describe("EnvGroupsTable", () => {
  beforeEach(() => {
    const backing = new Map<string, string>();
    vi.mocked(window.localStorage.getItem).mockImplementation(
      (key: string) => backing.get(key) ?? null,
    );
    vi.mocked(window.localStorage.setItem).mockImplementation(
      (key: string, value: string) => {
        backing.set(key, String(value));
      },
    );
    vi.mocked(window.localStorage.removeItem).mockImplementation(
      (key: string) => {
        backing.delete(key);
      },
    );
    vi.mocked(window.localStorage.clear).mockImplementation(() => {
      backing.clear();
    });
    resetUnsavedSortStateForTests();
  });

  it("omits both Env Vars and Secret Files columns when every group has zero of each", () => {
    render(
      <EnvGroupsTable
        groups={[makeGroup({ id: "evg-empty", name: "empty-group" })]}
        scope={SCOPE}
      />,
    );

    expect(
      screen.getByRole("columnheader", { name: "Env Group Name" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Environment" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Updated" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("columnheader", { name: "Env Vars" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("columnheader", { name: "Secret Files" }),
    ).not.toBeInTheDocument();
  });

  it("shows only Env Vars when at least one group has env vars and none have secret files", () => {
    render(
      <EnvGroupsTable
        groups={[
          makeGroup({ id: "evg-1", name: "with-vars", envVarKeys: ["API_KEY"] }),
          makeGroup({ id: "evg-2", name: "empty-group" }),
        ]}
        scope={SCOPE}
      />,
    );

    expect(
      screen.getByRole("columnheader", { name: "Env Vars" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("columnheader", { name: "Secret Files" }),
    ).not.toBeInTheDocument();
  });

  it("shows only Secret Files when at least one group has secret files and none have env vars", () => {
    render(
      <EnvGroupsTable
        groups={[
          makeGroup({
            id: "evg-1",
            name: "with-files",
            secretFileNames: ["tls.crt"],
          }),
        ]}
        scope={SCOPE}
      />,
    );

    expect(
      screen.queryByRole("columnheader", { name: "Env Vars" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Secret Files" }),
    ).toBeInTheDocument();
  });

  it("sorts visible columns interactively, keeps workspace-scoped groups last on Environment, and remembers the sort", async () => {
    const user = userEvent.setup();
    const groups = [
      makeGroup({
        id: "evg-ws",
        name: "gamma-workspace",
        environmentId: null,
        envVarKeys: ["A", "B"],
        secretFileNames: ["a.pem"],
        updatedAt: "2026-06-01T00:00:00Z",
      }),
      makeGroup({
        id: "evg-prod",
        name: "beta-prod",
        environmentId: "env-prod",
        envVarKeys: ["A", "B", "C"],
        secretFileNames: [],
        updatedAt: "2026-06-03T00:00:00Z",
      }),
      makeGroup({
        id: "evg-stage",
        name: "alpha-stage",
        environmentId: "env-stage",
        envVarKeys: ["A"],
        secretFileNames: ["b.pem", "c.pem"],
        updatedAt: "2026-06-02T00:00:00Z",
      }),
    ];

    const { unmount } = render(<EnvGroupsTable groups={groups} scope={SCOPE} />);

    // Default: Updated descending
    expect(
      screen.getByRole("columnheader", { name: "Updated" }),
    ).toHaveAttribute("aria-sort", "descending");
    expect(rowNames()).toEqual(["beta-prod", "alpha-stage", "gamma-workspace"]);

    // Sort by Environment ascending: workspace-scoped stays last
    await user.click(screen.getByRole("button", { name: "Environment" }));
    expect(
      screen.getByRole("columnheader", { name: "Environment" }),
    ).toHaveAttribute("aria-sort", "ascending");
    expect(rowNames()).toEqual(["beta-prod", "alpha-stage", "gamma-workspace"]);

    // Toggle Environment descending: workspace-scoped still stays last
    await user.click(screen.getByRole("button", { name: "Environment" }));
    expect(rowNames()).toEqual(["alpha-stage", "beta-prod", "gamma-workspace"]);

    // Sort by Secret Files ascending, then descending
    await user.click(screen.getByRole("button", { name: "Secret Files" }));
    expect(rowNames()).toEqual(["beta-prod", "gamma-workspace", "alpha-stage"]);
    await user.click(screen.getByRole("button", { name: "Secret Files" }));
    expect(rowNames()).toEqual(["alpha-stage", "gamma-workspace", "beta-prod"]);

    expect(window.localStorage.getItem(ENV_GROUP_SORT_STORAGE_KEY)).toBe(
      JSON.stringify({ sortKey: "fileKeys", sortDirection: "descending" }),
    );

    // Remounting with groups that have 0 secret files falls back cleanly to Updated descending
    unmount();
    render(
      <EnvGroupsTable
        groups={groups.map((g) => ({ ...g, secretFileNames: [] }))}
        scope={SCOPE}
      />,
    );
    expect(
      screen.queryByRole("columnheader", { name: "Secret Files" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Updated" }),
    ).toHaveAttribute("aria-sort", "descending");
    expect(rowNames()).toEqual(["beta-prod", "alpha-stage", "gamma-workspace"]);
  });

  it("draws a dash, not 0, for a group whose names are hidden, and sorts it last", async () => {
    const user = userEvent.setup();
    render(
      <EnvGroupsTable
        groups={[
          makeGroup({ id: "evg-hidden", name: "hidden-group", revision: "" }),
          makeGroup({ id: "evg-empty", name: "empty-group" }),
          makeGroup({
            id: "evg-two",
            name: "two-vars",
            envVarKeys: ["A", "B"],
          }),
        ]}
        scope={SCOPE}
      />,
    );
    const count = (name: string) =>
      within(screen.getByRole("link", { name }).closest("tr")!).getAllByRole(
        "cell",
      )[2]!;

    expect(
      within(count("hidden-group")).getByLabelText("Hidden"),
    ).toBeVisible();
    expect(count("hidden-group")).not.toHaveTextContent("0");
    expect(count("empty-group")).toHaveTextContent("0");
    await user.click(screen.getByRole("button", { name: "Env Vars" }));
    expect(rowNames()).toEqual(["empty-group", "two-vars", "hidden-group"]);
  });

  // w3-routine/214: every 24-char evg- ID + " · N linked services" is ~318px in
  // monospace, so capping the subtitle at max-w-64 (256px) clipped every row.
  it("renders the full ID and linked-services subtitle on one line without max-w-64 truncation and matches the skeleton row geometry", () => {
    const { container } = render(
      <EnvGroupsTable
        groups={[
          makeGroup({
            id: "evg-dbeqqeho11ns7394187g",
            name: "qa-20261025-b5p1-grp",
            serviceLinks: [],
          }),
          makeGroup({
            id: "evg-dcbkl54qgklc73fjb0og",
            name: "api-shared",
            serviceLinks: ["srv-1", "srv-2"],
          }),
        ]}
        scope={SCOPE}
      />,
    );

    const tableContainer = container.querySelector(
      '[data-slot="table-container"]',
    );
    expect(tableContainer).toHaveClass("overflow-x-auto");

    const zeroSubtitle = screen.getByText(
      "evg-dbeqqeho11ns7394187g · 0 linked services",
    );
    expect(zeroSubtitle.tagName).toBe("P");
    expect(zeroSubtitle).toHaveClass(
      "whitespace-nowrap",
      "font-mono",
      "text-xs",
      "text-muted-foreground",
    );
    expect(zeroSubtitle).not.toHaveClass("max-w-64");
    expect(zeroSubtitle).not.toHaveClass("truncate");

    const twoSubtitle = screen.getByText(
      "evg-dcbkl54qgklc73fjb0og · 2 linked services",
    );
    expect(twoSubtitle).toHaveClass("whitespace-nowrap", "font-mono", "text-xs");
    expect(twoSubtitle).not.toHaveClass("max-w-64");
    expect(twoSubtitle).not.toHaveClass("truncate");

    // EnvGroupsTableRowsSkeleton stays matched to the single-line 20px name +
    // 16px subtitle row height.
    const { container: skeletonContainer } = render(
      <EnvGroupsContentSkeleton />,
    );
    const firstSkeletonCell = skeletonContainer.querySelector("tbody tr td");
    const skeletonLines = firstSkeletonCell?.querySelectorAll(
      '[data-slot="skeleton"]',
    );
    expect(skeletonLines).toHaveLength(2);
    expect(skeletonLines?.[0]).toHaveClass("h-5");
    expect(skeletonLines?.[1]).toHaveClass("h-4");
  });
});
