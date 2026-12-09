import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook } from "@testing-library/react";
import { SavedSearchType } from "@/graphql/definitions";
import { useOpenView } from "../use-open-view";

// A project view opens on its type's page (w3/m507); after a delete it takes
// the deleted view's history entry, as Render's page does (w2/098).

const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigate,
}));

beforeEach(() => navigate.mockReset());

describe("useOpenView", () => {
  it("opens a view on its type's page, adding a history entry", () => {
    const { result } = renderHook(() => useOpenView("prj-1"));
    void result.current({ id: "svs-req", type: SavedSearchType.RequestLogs });
    expect(navigate).toHaveBeenCalledWith({
      to: "/project/$projectId/observability/logs/request",
      params: { projectId: "prj-1" },
      search: { savedSearchId: "svs-req" },
      replace: false,
    });
  });

  it("replaces the history entry when asked, the overview too", () => {
    const { result } = renderHook(() => useOpenView("prj-1"));
    void result.current(
      { id: "svs-met", type: SavedSearchType.Metrics },
      { replace: true },
    );
    void result.current(null, { replace: true });
    expect(navigate.mock.calls).toEqual([
      [
        {
          to: "/project/$projectId/observability/metrics",
          params: { projectId: "prj-1" },
          search: { savedSearchId: "svs-met" },
          replace: true,
        },
      ],
      [
        {
          to: "/project/$projectId",
          params: { projectId: "prj-1" },
          replace: true,
        },
      ],
    ]);
  });
});
