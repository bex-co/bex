import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState, type ReactNode } from "react";
import { ProjectMetricsViewPage } from "../project-metrics-view-page";
import type { ProjectMetricsViewProps } from "../project-metrics-view";
import type { SavedSearch } from "@/features/projects/hooks/use-saved-searches";
import { SavedSearchType } from "@/graphql/definitions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  ACTIVITY_REASON,
  billingCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

// A project's Service Metrics view page (w3/m508): a METRICS saved search by
// its URL id, its filter document what the page opens on (w2/m854), and a
// not-found state that links the project's own.

const savedSearches: { views: SavedSearch[]; loading: boolean } = {
  views: [],
  loading: false,
};
const useSavedSearches = vi.fn();
vi.mock("@/features/projects/hooks/use-saved-searches", () => ({
  useSavedSearches: (projectId: string) => {
    useSavedSearches(projectId);
    return { ...savedSearches, error: undefined };
  },
}));
// The project's regions (w8/427), the one holding the most first.
const projectRegions = { regions: ["oregon"], loading: false, failed: false };
vi.mock("@/features/projects/hooks/use-project-regions", () => ({
  useProjectRegions: () => projectRegions,
}));
vi.mock("@/features/logs/components/observability-view-actions", () => ({
  ObservabilityViewActions: ({ view }: { view: SavedSearch }) => (
    <span>actions for {view.name}</span>
  ),
}));
const viewProps: ProjectMetricsViewProps[] = [];
// How many times the page mounted its body: it opens a view's choices once
// per mount.
const mounts = { count: 0 };
vi.mock("../project-metrics-view", () => ({
  ProjectMetricsView: (props: ProjectMetricsViewProps) => {
    viewProps.push(props);
    useState(() => ++mounts.count);
    return (
      <>
        <span>charts</span>
        {props.regionPicker}
      </>
    );
  },
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({
    to,
    params,
    search,
    children,
  }: {
    to: string;
    params: Record<string, string>;
    search: Record<string, string>;
    children: ReactNode;
  }) => (
    <a
      href={`${to.replace(/\$(\w+)/g, (_, key: string) => params[key])}?savedSearchId=${search.savedSearchId}`}
    >
      {children}
    </a>
  ),
}));

const view = (
  id: string,
  name: string,
  type: SavedSearchType,
  filters: Record<string, unknown> = { filters: [], version: 1 },
): SavedSearch => ({ __typename: "SavedSearch", id, name, type, filters });

const STAGING = {
  filters: [{ field: "ENVIRONMENT", operator: "IS", values: ["evm-staging"] }],
  version: 1,
};

beforeEach(() => {
  viewProps.length = 0;
  mounts.count = 0;
  useSavedSearches.mockClear();
  projectRegions.regions = ["oregon"];
  projectRegions.loading = false;
  projectRegions.failed = false;
  savedSearches.loading = false;
  savedSearches.views = [
    view("svs-app", "Application Logs", SavedSearchType.ApplicationLogs),
    view("svs-met", "Staging metrics", SavedSearchType.Metrics, STAGING),
  ];
});

describe("ProjectMetricsViewPage", () => {
  it("opens the view's own document in the project's region", () => {
    render(
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{ savedSearchId: "svs-met" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      screen.getByRole("heading", { name: "Staging metrics" }),
    ).toBeInTheDocument();
    expect(screen.getByText("actions for Staging metrics")).toBeInTheDocument();
    const props = viewProps.at(-1)!;
    expect(props.scope).toEqual({
      project: "prj-observed",
      filterDocument: STAGING,
      region: "oregon",
    });
    expect(props.regionPicker).toBeNull();
    expect(props.regionsFailed).toBe(false);
  });

  it("opens the view again on the choices Edit view saves, and only then", () => {
    // A new element each time, so the page renders again with the list.
    const page = () => (
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{ savedSearchId: "svs-met" }}
        onSearchChange={() => undefined}
      />
    );
    const { rerender } = render(page());
    expect(mounts.count).toBe(1);
    // The list read again: the same document in a new object.
    savedSearches.views = savedSearches.views.map((v) => ({
      ...v,
      filters: structuredClone(v.filters),
    }));
    rerender(page());
    expect(mounts.count).toBe(1);
    // Edit view saved new choices.
    const saved = {
      ...STAGING,
      display: { aggregationMethod: "MAX", requestGroupBy: "STATUS_CODE" },
    };
    savedSearches.views = savedSearches.views.map((v) =>
      v.id === "svs-met" ? { ...v, filters: saved } : v,
    );
    rerender(page());
    expect(mounts.count).toBe(2);
    expect(viewProps.at(-1)!.scope.filterDocument).toEqual(saved);
  });

  it("tells the page when the project's regions could not be read", () => {
    projectRegions.regions = [];
    projectRegions.failed = true;
    render(
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{ savedSearchId: "svs-met" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(viewProps.at(-1)!.regionsFailed).toBe(true);
    expect(viewProps.at(-1)!.scope.region).toBeUndefined();
  });

  it("charts one region at a time, picked as Render's Region picker picks it (w8/427)", async () => {
    projectRegions.regions = ["virginia", "frankfurt"];
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    render(
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{ savedSearchId: "svs-met" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(viewProps.at(-1)!.scope.region).toBe("virginia");
    await user.click(
      screen.getByRole("combobox", { name: "Region: Virginia, USA" }),
    );
    await user.click(
      screen.getByRole("option", { name: "Frankfurt, Germany" }),
    );
    expect(viewProps.at(-1)!.scope).toEqual({
      project: "prj-observed",
      filterDocument: STAGING,
      region: "frankfurt",
    });
  });

  it("says a log view's id is not a metrics view, and links the project's own", () => {
    render(
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(screen.getByText("View not found")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Open Staging metrics" }),
    ).toHaveAttribute(
      "href",
      "/project/prj-observed/observability/metrics?savedSearchId=svs-met",
    );
    expect(viewProps).toHaveLength(0);
  });

  it("holds its own skeleton while the views load", () => {
    savedSearches.loading = true;
    savedSearches.views = [];
    const { container } = render(
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{ savedSearchId: "svs-met" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      container.querySelector('[data-route-skeleton="project-metrics-view"]'),
    ).not.toBeNull();
  });
});

// w9/m621: Render's role table gives the Billing role no "View service
// metrics"; bex-api refuses a project's metrics to it (can_view_activity). A
// Viewer reads the view as an Admin does.
describe("ProjectMetricsViewPage per role (w9/m621)", () => {
  it("a Billing member sees the page's title and why, and nothing is read", () => {
    vi.mocked(useCapabilities).mockReturnValue(billingCapabilities());
    render(
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{ savedSearchId: "svs-met" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      screen.getByRole("heading", { name: "Service Metrics" }),
    ).toBeInTheDocument();
    expect(screen.getByText(ACTIVITY_REASON)).toBeInTheDocument();
    expect(screen.queryByText("charts")).not.toBeInTheDocument();
    expect(viewProps).toHaveLength(0);
    expect(useSavedSearches).not.toHaveBeenCalled();
  });

  it("a Viewer reads the view", () => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    render(
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{ savedSearchId: "svs-met" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      screen.getByRole("heading", { name: "Staging metrics" }),
    ).toBeInTheDocument();
    expect(screen.getByText("charts")).toBeInTheDocument();
    expect(screen.queryByText(ACTIVITY_REASON)).not.toBeInTheDocument();
  });
});
