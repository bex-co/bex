import type { ReactNode } from "react";
import { describe, it, expect, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { BlueprintBuildSourcesFrame } from "@/common/components/route-skeletons";
import type { BuildSourceGroup } from "@/features/blueprints/lib/build-source-groups";
import type {
  BuildSourceLatestBuildView,
  BuildSourceView,
} from "@/features/build-sources/types";
import { BlueprintBuildSourcesTable } from "../blueprint-build-sources-table";

vi.mock("@tanstack/react-router", () => ({
  Link: ({
    to,
    params,
    children,
    ...rest
  }: {
    to: string;
    params?: Record<string, string>;
    children: ReactNode;
    [key: string]: unknown;
  }) => {
    const href = Object.entries(params ?? {}).reduce(
      (path, [k, v]) => path.replace(`$${k}`, v),
      to,
    );
    return (
      <a href={href} {...rest}>
        {children}
      </a>
    );
  },
}));

function makeSource(
  overrides: Partial<BuildSourceView> & { id: string; name: string },
): BuildSourceView {
  return {
    ownerId: "tea-ws1",
    projectId: null,
    kind: "git",
    dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
    git: {
      repoUrl: "https://github.com/acme/mono",
      branch: "main",
      runtime: "node",
      buildCommand: "npm ci",
      rootDir: null,
      dockerfilePath: null,
      dockerContext: null,
      registryCredentialId: null,
      buildFilter: null,
    },
    image: null,
    serviceLinks: [{ id: "srv-api", name: "api" }],
    latestBuild: null,
    createdAt: "2026-11-01T00:00:00Z",
    updatedAt: "2026-11-02T00:00:00Z",
    cursor: overrides.id,
    ...overrides,
  };
}

function makeBuild(
  overrides: Partial<BuildSourceLatestBuildView> & {
    id: string;
    status: string;
  },
): BuildSourceLatestBuildView {
  return {
    createdAt: "2026-11-28T12:00:00Z",
    updatedAt: "2026-11-28T12:05:00Z",
    ...overrides,
  };
}

describe("BlueprintBuildSourcesTable (w3/142)", () => {
  it("renders Latest build with status icon, build link, and latestBuild.createdAt in Updated", () => {
    const groups: BuildSourceGroup[] = [
      {
        project: null,
        sources: [
          makeSource({
            id: "bds-unbuilt",
            name: "unbuilt-src",
            serviceLinks: [],
            updatedAt: "2026-11-02T00:00:00Z",
            latestBuild: null,
          }),
        ],
      },
      {
        project: { id: "prj-1", name: "shop" },
        sources: [
          makeSource({
            id: "bds-ok",
            name: "web-src",
            projectId: "prj-1",
            updatedAt: "2026-11-02T00:00:00Z",
            latestBuild: makeBuild({
              id: "bld-ok1",
              status: "succeeded",
              createdAt: "2026-11-28T15:30:00Z",
            }),
          }),
          makeSource({
            id: "bds-fail",
            name: "worker-src",
            projectId: "prj-1",
            updatedAt: "2026-11-02T00:00:00Z",
            latestBuild: makeBuild({
              id: "bld-fail1",
              status: "failed",
              createdAt: "2026-11-27T09:00:00Z",
            }),
          }),
          makeSource({
            id: "bds-run",
            name: "cron-src",
            projectId: "prj-1",
            latestBuild: makeBuild({
              id: "bld-run1",
              status: "inProgress",
              createdAt: "2026-11-28T16:00:00Z",
            }),
          }),
        ],
      },
    ];

    render(<BlueprintBuildSourcesTable groups={groups} />);

    const table = screen.getByRole("table");
    expect(
      within(table)
        .getAllByRole("columnheader")
        .map((th) => th.textContent),
    ).toEqual(["Build Source Name", "Latest build", "Source", "Updated"]);

    // Linked latest builds open /build-sources/<id>/builds/<buildId> and announce status.
    const okLink = screen.getByRole("link", { name: /bld-ok1/ });
    expect(okLink).toHaveAttribute(
      "href",
      "/build-sources/bds-ok/builds/bld-ok1",
    );
    expect(okLink).toHaveAttribute("title", "Succeeded");

    const failLink = screen.getByRole("link", { name: /bld-fail1/ });
    expect(failLink).toHaveAttribute(
      "href",
      "/build-sources/bds-fail/builds/bld-fail1",
    );
    expect(failLink).toHaveAttribute("title", "Failed");

    const runLink = screen.getByRole("link", { name: /bld-run1/ });
    expect(runLink).toHaveAttribute(
      "href",
      "/build-sources/bds-run/builds/bld-run1",
    );
    expect(runLink).toHaveAttribute("title", "Building");

    // Updated uses latestBuild.createdAt, NOT source.updatedAt.
    const okRow = okLink.closest("tr")!;
    const okTime = within(okRow).getByRole("time");
    expect(okTime).toHaveAttribute("dateTime", "2026-11-28T15:30:00Z");

    // Unbuilt source renders "—" for both Latest build and Updated (never source.updatedAt).
    const unbuiltRow = screen
      .getByRole("link", { name: "unbuilt-src" })
      .closest("tr")!;
    const unbuiltCells = within(unbuiltRow).getAllByRole("cell");
    expect(unbuiltCells[1].textContent).toBe("—");
    expect(unbuiltCells[3].textContent).toBe("—");
    expect(within(unbuiltRow).queryByRole("time")).toBeNull();
  });

  it("collapses and re-expands project rows independently", async () => {
    const user = userEvent.setup();
    const groups: BuildSourceGroup[] = [
      {
        project: null,
        sources: [makeSource({ id: "bds-u", name: "tools" })],
      },
      {
        project: { id: "prj-1", name: "shop" },
        sources: [
          makeSource({ id: "bds-w", name: "web-src", projectId: "prj-1" }),
        ],
      },
    ];

    render(<BlueprintBuildSourcesTable groups={groups} />);

    const shopToggle = screen.getByRole("button", { name: "shop" });
    const ungroupedToggle = screen.getByRole("button", { name: "Ungrouped" });
    expect(shopToggle).toHaveAttribute("aria-expanded", "true");
    expect(ungroupedToggle).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("link", { name: "web-src" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "tools" })).toBeInTheDocument();

    await user.click(shopToggle);
    expect(shopToggle).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("link", { name: "web-src" })).toBeNull();
    expect(screen.getByRole("link", { name: "tools" })).toBeInTheDocument();

    await user.click(shopToggle);
    expect(shopToggle).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("link", { name: "web-src" })).toBeInTheDocument();
  });

  it("keeps the pending frame's columns and row height aligned with the ready table", () => {
    const { container } = render(<BlueprintBuildSourcesFrame rows={2} />);
    const headers = Array.from(container.querySelectorAll("thead th")).map(
      (th) => ({
        text: th.textContent,
        className: th.className,
      }),
    );
    expect(headers.map((h) => h.text)).toEqual([
      "Build Source Name",
      "Latest build",
      "Source",
      "Updated",
    ]);
    expect(headers[2].className).toContain("hidden md:table-cell");
    expect(headers[3].className).toContain("hidden sm:table-cell");

    const bodyRows = Array.from(container.querySelectorAll("tbody tr"));
    expect(bodyRows).toHaveLength(3); // 1 group row + 2 build source rows
    expect(bodyRows[0].querySelector("td")).toHaveAttribute("colspan", "4");
    for (const row of bodyRows.slice(1)) {
      const cells = Array.from(row.querySelectorAll("td"));
      expect(cells).toHaveLength(4);
      expect(cells[0].querySelector(".min-h-\\[22px\\]")).not.toBeNull();
      expect(cells[1].querySelector(".min-h-\\[22px\\]")).not.toBeNull();
    }
  });
});
