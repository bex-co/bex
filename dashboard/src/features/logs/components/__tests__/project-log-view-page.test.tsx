import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ProjectLogViewPage } from "../project-log-view-page";
import type { ProjectLogViewType } from "../../lib/project-log-views";
import type { ProjectLogViewerProps } from "../project-log-viewer";
import type { SavedSearch } from "@/features/projects/hooks/use-saved-searches";
import { SavedSearchType } from "@/graphql/definitions";
import { parseRangePreset } from "@/features/metrics/lib/range";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  LOGS_REASON,
  billingCapabilities,
  contributorCapabilities,
  mockCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

// A project's observability view page (w3/m505): the view comes from the
// project's saved searches by the URL's id, its name heads the page, its
// filter document is the scope, and its timeRange the default range. A link
// naming no view the page can load shows all logs under Render's warning
// (w2/086).

const savedSearches: {
  views: SavedSearch[];
  loading: boolean;
  error: Error | undefined;
} = { views: [], loading: false, error: undefined };
const useSavedSearches = vi.fn();
vi.mock("@/features/projects/hooks/use-saved-searches", () => ({
  useSavedSearches: (projectId: string) => {
    useSavedSearches(projectId);
    return savedSearches;
  },
}));
// The project's regions (w8/427), the one holding the most first.
const projectRegions = { regions: ["oregon"], loading: false, failed: false };
vi.mock("@/features/projects/hooks/use-project-regions", () => ({
  useProjectRegions: () => projectRegions,
}));
// The header's view actions (w3/m507) have their own test; here they only
// show which view they act on and in which region, and can report one
// leaving or one Edit view's Done saved.
const leaving: { report?: (id: string) => void } = {};
const editView: { saved?: (view: SavedSearch) => void } = {};
vi.mock("../observability-view-actions", () => ({
  ObservabilityViewActions: ({
    view,
    region,
    onLeaving,
    onSaved,
  }: {
    view: SavedSearch;
    region?: string;
    onLeaving: (id: string) => void;
    onSaved?: (view: SavedSearch) => void;
  }) => {
    leaving.report = onLeaving;
    editView.saved = onSaved;
    return (
      <span>
        actions for {view.name} in {region}
      </span>
    );
  },
}));
const viewerProps: ProjectLogViewerProps[] = [];
vi.mock("../project-log-viewer", () => ({
  ProjectLogViewer: (props: ProjectLogViewerProps) => {
    viewerProps.push(props);
    return (
      <>
        <button
          type="button"
          onClick={() => props.onRangeChange(parseRangePreset("24h")!)}
        >
          viewer
        </button>
        {props.regionPicker}
      </>
    );
  },
}));

const view = (
  id: string,
  name: string,
  type: SavedSearchType,
  filters: Record<string, unknown> = { filters: [], version: 1 },
): SavedSearch => ({ __typename: "SavedSearch", id, name, type, filters });

const APP_FILTERS = {
  filters: [],
  version: 1,
  timeRange: { relative: "4h" },
};

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  editView.saved = undefined;
  useSavedSearches.mockClear();
  viewerProps.length = 0;
  projectRegions.regions = ["oregon"];
  projectRegions.loading = false;
  projectRegions.failed = false;
  savedSearches.loading = false;
  savedSearches.error = undefined;
  savedSearches.views = [
    view(
      "svs-app",
      "Application Logs",
      SavedSearchType.ApplicationLogs,
      APP_FILTERS,
    ),
    view("svs-req", "Request Logs", SavedSearchType.RequestLogs),
  ];
});

describe("ProjectLogViewPage", () => {
  it("heads the page with the view and reads its scope at its default range", () => {
    const onSearchChange = vi.fn();
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={onSearchChange}
      />,
    );
    expect(screen.getByText("Observability view")).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Application Logs" }),
    ).toBeInTheDocument();
    const props = viewerProps.at(-1)!;
    expect(props.scope).toEqual({
      project: "prj-observed",
      filterDocument: APP_FILTERS,
      region: "oregon",
    });
    // One region: nothing to pick, so no picker, as on Render.
    expect(props.regionPicker).toBeNull();
    expect(
      screen.queryByRole("combobox", { name: /^Region/ }),
    ).not.toBeInTheDocument();
    expect(props.logType).toBe("app");
    expect(props.range.id).toBe("4h");

    fireEvent.click(screen.getByRole("button", { name: "viewer" }));
    expect(onSearchChange).toHaveBeenCalledWith({
      savedSearchId: "svs-app",
      r: "24h",
      rangeStart: undefined,
      rangeEnd: undefined,
    });
  });

  it("reads one region at a time, the one holding the most first, as Render's Region picker does (w8/427)", async () => {
    projectRegions.regions = ["frankfurt", "oregon"];
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(viewerProps.at(-1)!.scope.region).toBe("frankfurt");
    expect(
      screen.getByText("actions for Application Logs in frankfurt"),
    ).toBeInTheDocument();
    const picker = screen.getByRole("combobox", {
      name: "Region: Frankfurt, Germany",
    });

    await user.click(picker);
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["Frankfurt, Germany", "Oregon, USA"]);
    await user.click(screen.getByRole("option", { name: "Oregon, USA" }));

    expect(viewerProps.at(-1)!.scope).toEqual({
      project: "prj-observed",
      filterDocument: APP_FILTERS,
      region: "oregon",
    });
    expect(
      screen.getByRole("combobox", { name: "Region: Oregon, USA" }),
    ).toBeInTheDocument();
    // The Edit view's value pickers read the region the view reads.
    expect(
      screen.getByText("actions for Application Logs in oregon"),
    ).toBeInTheDocument();
  });

  it("reads the project's first region again once the picked one leaves it", async () => {
    projectRegions.regions = ["frankfurt", "oregon"];
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    const page = () => (
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />
    );
    const { rerender } = render(page());
    await user.click(screen.getByRole("combobox", { name: /^Region/ }));
    await user.click(screen.getByRole("option", { name: "Oregon, USA" }));
    expect(viewerProps.at(-1)!.scope.region).toBe("oregon");

    // The project's last oregon resource left it.
    projectRegions.regions = ["frankfurt"];
    rerender(page());
    expect(viewerProps.at(-1)!.scope.region).toBe("frankfurt");
    expect(viewerProps.at(-1)!.regionPicker).toBeNull();
  });

  it("holds its skeleton until the project's regions are known", () => {
    projectRegions.loading = true;
    projectRegions.regions = [];
    const { container } = render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      container.querySelector('[data-route-skeleton="project-log-view"]'),
    ).not.toBeNull();
    expect(viewerProps).toHaveLength(0);
  });

  it("says a project with no resources has none with logs, as Render's page does", () => {
    projectRegions.regions = [];
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      screen.getByText("This project has no resources with logs yet."),
    ).toBeInTheDocument();
    // Render's sentence stands in for the whole page.
    expect(screen.queryByRole("heading")).not.toBeInTheDocument();
    expect(viewerProps).toHaveLength(0);
  });

  it("reads with no region when the project's regions could not be read", () => {
    projectRegions.regions = [];
    projectRegions.failed = true;
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(viewerProps.at(-1)!.scope.region).toBeUndefined();
    expect(viewerProps.at(-1)!.regionPicker).toBeNull();
    expect(
      screen.queryByText("This project has no resources with logs yet."),
    ).not.toBeInTheDocument();
  });

  it("lets the URL's range win over the view's", () => {
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app", r: "7d" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(viewerProps.at(-1)!.range.id).toBe("7d");
  });

  // Render's page opens on a stored range only when it is one of a log
  // view's five (`V(P)`), else on its explorer's Last hour; a link's own
  // range still counts (w2/097).
  it.each([
    ["14d", "1h"],
    ["30d", "1h"],
    ["12h", "1h"],
    ["7d", "7d"],
  ])("opens a view stored with %s on %s", (stored, opened) => {
    savedSearches.views = [
      view("svs-app", "Application Logs", SavedSearchType.ApplicationLogs, {
        filters: [],
        version: 1,
        timeRange: { relative: stored },
      }),
    ];
    const { rerender } = render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(viewerProps.at(-1)!.range.id).toBe(opened);
    rerender(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app", r: "14d" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(viewerProps.at(-1)!.range.id).toBe("14d");
  });

  // Render's page writes a stored range among a log view's five into `r`
  // when the URL names none (`L && R(L)` in `ProjectLogs-*.js`, w2/102).
  it.each([
    ["writes a stored 4h into a URL naming no range", "4h", undefined, "4h"],
    ["leaves a URL's own r=7d", "4h", "7d" as const, undefined],
    [
      "writes no stored 14d, off a log view's five",
      "14d",
      undefined,
      undefined,
    ],
  ])("%s", (_, stored, r, written) => {
    const search = { savedSearchId: "svs-app", r };
    savedSearches.views = [
      view("svs-app", "Application Logs", SavedSearchType.ApplicationLogs, {
        filters: [],
        version: 1,
        timeRange: { relative: stored },
      }),
    ];
    const onSearchChange = vi.fn();
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={search}
        onSearchChange={onSearchChange}
      />,
    );
    expect(onSearchChange.mock.calls).toEqual(
      written
        ? [
            [
              {
                savedSearchId: "svs-app",
                r: written,
                rangeStart: undefined,
                rangeEnd: undefined,
                contextLine: undefined,
              },
            ],
          ]
        : [],
    );
  });

  it("writes no range for a view it cannot load", () => {
    const onSearchChange = vi.fn();
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-gone" }}
        onSearchChange={onSearchChange}
      />,
    );
    expect(onSearchChange).not.toHaveBeenCalled();
  });

  // Render's save writes the saved `timeRange.relative` into `r` (`se` in
  // `ProjectLogs-*.js`), so the page shows the range just saved even when
  // the URL named another; a view saved with none keeps the URL's (w2/102).
  it("moves a view opened on r=24h to the 7d Edit view's Done saved, and keeps it when Done saves none", () => {
    const search = { savedSearchId: "svs-app", r: "24h" as const };
    const onSearchChange = vi.fn();
    const { rerender } = render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={search}
        onSearchChange={onSearchChange}
      />,
    );
    expect(viewerProps.at(-1)!.range.id).toBe("24h");

    const saved = view(
      "svs-app",
      "Application Logs",
      SavedSearchType.ApplicationLogs,
      { filters: [], version: 1, timeRange: { relative: "7d" } },
    );
    act(() => editView.saved!(saved));
    expect(onSearchChange).toHaveBeenCalledExactlyOnceWith({
      savedSearchId: "svs-app",
      r: "7d",
      rangeStart: undefined,
      rangeEnd: undefined,
      contextLine: undefined,
    });
    savedSearches.views = [saved];
    rerender(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={onSearchChange.mock.calls[0][0]}
        onSearchChange={onSearchChange}
      />,
    );
    expect(viewerProps.at(-1)!.range.id).toBe("7d");

    act(() =>
      editView.saved!(
        view("svs-app", "Application Logs", SavedSearchType.ApplicationLogs),
      ),
    );
    expect(onSearchChange).toHaveBeenCalledTimes(1);
  });

  it("reads Request Logs as request lines", () => {
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.RequestLogs}
        search={{ savedSearchId: "svs-req" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(viewerProps.at(-1)!.logType).toBe("request");
    // No timeRange: the Logs tab's one-hour default, Render's r=1h.
    expect(viewerProps.at(-1)!.range.id).toBe("1h");
  });

  it.each([
    ["an id the project does not have", "svs-gone"],
    ["a view of another type", "svs-app"],
  ])(
    "shows all of the project's logs under Render's warning for %s",
    (_, savedSearchId) => {
      render(
        <ProjectLogViewPage
          projectId="prj-observed"
          viewType={SavedSearchType.RequestLogs}
          search={{ savedSearchId }}
          onSearchChange={() => undefined}
        />,
      );
      expect(
        screen.getByText("Couldn't load that saved search. Showing all logs."),
      ).toBeInTheDocument();
      // Headed by the type's name, with no view to edit, copy or delete.
      expect(
        screen.getByRole("heading", { name: "Request Logs" }),
      ).toBeInTheDocument();
      expect(screen.queryByText(/^actions for/)).not.toBeInTheDocument();
      const props = viewerProps.at(-1)!;
      expect(props.scope).toEqual({
        project: "prj-observed",
        filterDocument: { filters: [], version: 1 },
        region: "oregon",
      });
      expect(props.logType).toBe("request");
      expect(props.range.id).toBe("1h");
    },
  );

  it("falls back the same way when the project's views could not be read", () => {
    savedSearches.views = [];
    savedSearches.error = new Error("boom");
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      screen.getByText("Couldn't load that saved search. Showing all logs."),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Application Logs" }),
    ).toBeInTheDocument();
    expect(viewerProps.at(-1)!.scope.filterDocument).toEqual({
      filters: [],
      version: 1,
    });
  });

  it("shows all logs with no warning when the URL names no view", () => {
    savedSearches.views = [];
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{}}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      screen.queryByText(/Couldn't load that saved search/),
    ).not.toBeInTheDocument();
    expect(viewerProps.at(-1)!.scope.filterDocument).toEqual({
      filters: [],
      version: 1,
    });
  });

  it("keeps the warning off a view it can load", () => {
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      screen.queryByText(/Couldn't load that saved search/),
    ).not.toBeInTheDocument();
  });

  it("holds the page's own skeleton while the views load", () => {
    savedSearches.loading = true;
    savedSearches.views = [];
    const { container } = render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      container.querySelector('[data-route-skeleton="project-log-view"]'),
    ).not.toBeNull();
    for (const region of ["page-header", "log-toolbar", "log-panel"]) {
      expect(
        container.querySelector(`[data-skeleton-region="${region}"]`),
      ).not.toBeNull();
    }
  });

  it("carries the view's actions, and holds its skeleton while the view is deleted", () => {
    const { container, rerender } = render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      screen.getByText("actions for Application Logs in oregon"),
    ).toBeInTheDocument();

    // The trash button deleted the view: it leaves the list before the page
    // navigates away, and the page must not flash its no-view fallback.
    act(() => leaving.report!("svs-app"));
    savedSearches.views = savedSearches.views.filter((v) => v.id !== "svs-app");
    rerender(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={SavedSearchType.ApplicationLogs}
        search={{ savedSearchId: "svs-app" }}
        onSearchChange={() => undefined}
      />,
    );
    expect(
      screen.queryByText(/Couldn't load that saved search/),
    ).not.toBeInTheDocument();
    expect(
      container.querySelector('[data-route-skeleton="project-log-view"]'),
    ).not.toBeNull();
  });
});

// w9/145: Render's role table gives neither a Viewer nor a Billing member
// "View service logs"; a Contributor reads the view as an Admin does.
describe("ProjectLogViewPage per role", () => {
  const open = (viewType: ProjectLogViewType, savedSearchId: string) =>
    render(
      <ProjectLogViewPage
        projectId="prj-observed"
        viewType={viewType}
        search={{ savedSearchId }}
        onSearchChange={() => undefined}
      />,
    );

  it.each([
    [
      "a Viewer",
      viewerCapabilities,
      SavedSearchType.ApplicationLogs,
      "svs-app",
    ],
    [
      "a Billing member",
      billingCapabilities,
      SavedSearchType.RequestLogs,
      "svs-req",
    ],
  ] as const)(
    "%s sees the page's title and why, and no log is read",
    (_, capabilities, viewType, savedSearchId) => {
      vi.mocked(useCapabilities).mockReturnValue(capabilities());
      open(viewType, savedSearchId);

      expect(
        screen.getByRole("heading", {
          name:
            viewType === SavedSearchType.RequestLogs
              ? "Request Logs"
              : "Application Logs",
        }),
      ).toBeInTheDocument();
      expect(screen.getByText("Not available to your role")).toBeVisible();
      expect(screen.getByText(LOGS_REASON)).toBeVisible();
      expect(viewerProps).toHaveLength(0);
      expect(useSavedSearches).not.toHaveBeenCalled();
    },
  );

  it.each([
    ["a Contributor", contributorCapabilities],
    [
      "a role not yet confirmed",
      () =>
        mockCapabilities({ canViewLogs: false, loaded: false, loading: true }),
    ],
  ])("%s reads the view", (_, capabilities) => {
    vi.mocked(useCapabilities).mockReturnValue(capabilities());
    open(SavedSearchType.ApplicationLogs, "svs-app");

    expect(viewerProps.at(-1)?.scope.project).toBe("prj-observed");
    expect(screen.queryByText(LOGS_REASON)).not.toBeInTheDocument();
  });
});
