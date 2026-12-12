import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { useState } from "react";
import { toast } from "sonner";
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
// link naming no view it can load opening the default filters with Render's
// info toast (w2/086).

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
// The project the route's loader read.
const project: {
  project: {
    serviceIds: string[];
    databaseIds: string[];
    keyValueIds: string[];
  } | null;
  loading: boolean;
} = { project: null, loading: false };
vi.mock("@/features/projects/hooks/use-project", () => ({
  useProject: () => project,
}));
// The view's actions, and whether the page asked to hear Edit view's Done.
const actions: { onSaved?: unknown } = {};
vi.mock("@/features/logs/components/observability-view-actions", () => ({
  ObservabilityViewActions: ({
    view,
    onSaved,
  }: {
    view: SavedSearch;
    onSaved?: unknown;
  }) => {
    actions.onSaved = onSaved;
    return <span>actions for {view.name}</span>;
  },
}));
vi.mock("sonner", () => ({
  toast: { info: vi.fn(), success: vi.fn(), error: vi.fn() },
}));
const viewProps: ProjectMetricsViewProps[] = [];
// How many times the page mounted its body: it opens a view's choices once
// per mount.
const mounts = { count: 0 };
vi.mock("../project-metrics-view", () => ({
  ProjectMetricsView: (props: ProjectMetricsViewProps) => {
    viewProps.push(props);
    useState(() => ++mounts.count);
    return <span>charts</span>;
  },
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
  vi.mocked(toast.info).mockClear();
  viewProps.length = 0;
  mounts.count = 0;
  useSavedSearches.mockClear();
  project.project = {
    serviceIds: ["srv-web"],
    databaseIds: ["dpg-main"],
    keyValueIds: [],
  };
  project.loading = false;
  savedSearches.loading = false;
  savedSearches.views = [
    view("svs-app", "Application Logs", SavedSearchType.ApplicationLogs),
    view("svs-met", "Staging metrics", SavedSearchType.Metrics, STAGING),
  ];
});

describe("ProjectMetricsViewPage", () => {
  it("opens the view's own document over the whole project", () => {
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
    // No region: every resource runs in bex's one data center (ADR128 D5).
    expect(props.scope).toEqual({
      project: "prj-observed",
      filterDocument: STAGING,
    });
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

  // Render's metrics page reads only `savedSearchId` and its save only
  // remounts it (`ProjectMetrics-*.js`); the log pages write `r` (w2/102).
  it("writes no range into the URL, neither for the view's stored range nor on Edit view's Done", () => {
    savedSearches.views = [
      view("svs-met", "Staging metrics", SavedSearchType.Metrics, {
        ...STAGING,
        timeRange: { relative: "24h" },
      }),
    ];
    const onSearchChange = vi.fn();
    render(
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{ savedSearchId: "svs-met" }}
        onSearchChange={onSearchChange}
      />,
    );
    expect(screen.getByText("actions for Staging metrics")).toBeInTheDocument();
    expect(actions.onSaved).toBeUndefined();
    expect(onSearchChange).not.toHaveBeenCalled();
  });

  it.each([
    ["an id the project does not have", "svs-gone"],
    ["a log view's id", "svs-app"],
  ])(
    "opens %s on the default filters with Render's info toast",
    (_, savedSearchId) => {
      render(
        <ProjectMetricsViewPage
          projectId="prj-observed"
          search={{ savedSearchId }}
          onSearchChange={() => undefined}
        />,
      );
      expect(toast.info).toHaveBeenCalledTimes(1);
      expect(toast.info).toHaveBeenCalledWith(
        "Couldn't load that saved search. Showing default filters.",
        { id: `missing-view:${savedSearchId}` },
      );
      // Headed by the type's name, with no view to edit, copy or delete.
      expect(
        screen.getByRole("heading", { name: "Service Metrics" }),
      ).toBeInTheDocument();
      expect(screen.queryByText(/^actions for/)).not.toBeInTheDocument();
      expect(viewProps.at(-1)!.scope).toEqual({
        project: "prj-observed",
        filterDocument: { filters: [], version: 1 },
      });
    },
  );

  it("toasts once however often the page renders again", () => {
    const page = () => (
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{ savedSearchId: "svs-gone" }}
        onSearchChange={() => undefined}
      />
    );
    const { rerender } = render(page());
    rerender(page());
    expect(toast.info).toHaveBeenCalledTimes(1);
  });

  it("opens the default filters with no toast when the URL names no view", () => {
    savedSearches.views = [];
    render(
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{}}
        onSearchChange={() => undefined}
      />,
    );
    expect(toast.info).not.toHaveBeenCalled();
    expect(viewProps.at(-1)!.scope.filterDocument).toEqual({
      filters: [],
      version: 1,
    });
  });

  it("leaves a project with no resources to the charts' own empty state", () => {
    project.project = { serviceIds: [], databaseIds: [], keyValueIds: [] };
    render(
      <ProjectMetricsViewPage
        projectId="prj-observed"
        search={{ savedSearchId: "svs-met" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(screen.getByText("charts")).toBeInTheDocument();
    expect(toast.info).not.toHaveBeenCalled();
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
