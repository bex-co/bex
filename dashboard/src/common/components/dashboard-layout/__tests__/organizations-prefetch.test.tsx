import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useOrganizations } from "@/features/organizations/hooks/use-organizations";
import { useFirstResource } from "@/features/projects/hooks/use-first-resource";
import { DashboardLayout } from "..";

// The sidebar (and the workspace switcher in it) stands for the closed
// mobile Sheet: it mounts nothing.
vi.mock("../dashboard-sidebar", () => ({ DashboardSidebar: () => null }));
vi.mock("../dashboard-header", () => ({ DashboardHeader: () => null }));

beforeEach(() => {
  vi.mocked(useOrganizations).mockClear();
  vi.mocked(useFirstResource).mockClear();
});

// w4/706: the org pages' pending frames and loader read the caller's role from
// the `organizations` list, so the shell fetches it at every width, not only
// through the switcher a phone's closed sidebar never mounts.
describe("DashboardLayout's organizations fetch", () => {
  it("reads the caller's organizations with the sidebar unmounted", () => {
    render(
      <DashboardLayout>
        <h1>Page</h1>
      </DashboardLayout>,
    );
    expect(screen.getByRole("heading", { name: "Page" })).toBeInTheDocument();
    expect(useOrganizations).toHaveBeenCalled();
  });
});

// w1/m686: a create page's frame draws its Project row by the same rule as the
// form, so the shell reads that rule before anyone opens a create page. It is
// also the one copy that polls; the layouts pages nest inside it add none.
describe("DashboardLayout's first resource read", () => {
  it("watches for the workspace's first resource, once", () => {
    render(
      <DashboardLayout>
        <DashboardLayout>
          <h1>Page</h1>
        </DashboardLayout>
      </DashboardLayout>,
    );
    expect(screen.getByRole("heading", { name: "Page" })).toBeInTheDocument();
    expect(useFirstResource).toHaveBeenCalledExactlyOnceWith({ poll: true });
  });
});
