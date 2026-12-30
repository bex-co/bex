import { describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import { PlainLink } from "@/test/mocks/router-link";
import type { BuildDeployRefView } from "@/features/build-sources/types";
import { BuildLinkedServices } from "../build-linked-services";

// Render's Linked Services tab in a Build Source build's drawer (w2/091): each
// deploy that ships the build, newest first, as Service, Trigger and Deployed,
// with a search over the services and triggers and Render's empty state.

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: PlainLink,
}));

function deploy(over: Partial<BuildDeployRefView>): BuildDeployRefView {
  return {
    serviceId: "srv-1",
    deployId: "dep-1",
    serviceName: "storefront",
    serviceType: "web_service",
    createdAt: "2026-12-08T10:00:00Z",
    triggerType: "new_commit",
    triggerUserAgent: null,
    ...over,
  };
}

// A commit build's chosen service, an auto-build's fan-out to a worker, a
// redeploy through the API from a named client, and an older service read
// without a name.
const DEPLOYS = [
  deploy({ deployId: "dep-api", triggerType: "manual" }),
  deploy({
    serviceId: "srv-2",
    deployId: "dep-worker",
    serviceName: "jobs",
    serviceType: "background_worker",
    createdAt: "2026-12-08T12:00:00Z",
  }),
  deploy({
    serviceId: "srv-3",
    deployId: "dep-cli",
    serviceName: "admin",
    createdAt: "2026-12-08T11:00:00Z",
    triggerType: "api",
    triggerUserAgent: "render-cli/2.1.0",
  }),
  deploy({
    serviceId: "srv-4",
    deployId: "dep-old",
    serviceName: null,
    createdAt: "2026-12-07T09:00:00Z",
    triggerType: "other",
  }),
];

function rows() {
  return within(screen.getByRole("table"))
    .getAllByRole("row")
    .slice(1)
    .map((row) =>
      within(row)
        .getAllByRole("cell")
        .slice(0, 2)
        .map((cell) => cell.textContent),
    );
}

function renderList(deploys: BuildDeployRefView[]) {
  return render(
    <BuildLinkedServices
      deploys={deploys}
      serviceNames={new Map([["srv-4", "legacy-api"]])}
    />,
  );
}

describe("BuildLinkedServices", () => {
  it("lists each deploy, newest first, as Render's Service, Trigger and Deployed", () => {
    renderList(DEPLOYS);

    expect(
      screen.getByRole("heading", { name: "Linked Services" }),
    ).toBeInTheDocument();
    expect(
      screen.getAllByRole("columnheader").map((head) => head.textContent),
    ).toEqual(["Service", "Trigger", "Deployed"]);
    expect(rows()).toEqual([
      ["jobs", "Auto-Deploy"],
      ["admin", "render-cli/2.1.0"],
      ["storefront", "Manual"],
      ["legacy-api", "—"],
    ]);
    // The service links to its page; the row links nowhere else, as Render's.
    const first = within(screen.getAllByRole("row")[1]);
    expect(first.getByRole("link", { name: "jobs" })).toHaveAttribute(
      "href",
      "/services/srv-2",
    );
    expect(first.getAllByRole("link")).toHaveLength(1);
    expect(first.getByText(/ago$/).closest("time")).toHaveAttribute(
      "datetime",
      "2026-12-08T12:00:00Z",
    );
  });

  it("names an API deploy with no recorded client API", () => {
    renderList([deploy({ triggerType: "api", triggerUserAgent: null })]);
    expect(rows()).toEqual([["storefront", "API"]]);
  });

  it("sorts by service and by time from their headers", async () => {
    const user = userEvent.setup();
    renderList(DEPLOYS);

    await user.click(screen.getByRole("button", { name: "Service" }));
    expect(rows().map(([name]) => name)).toEqual([
      "admin",
      "jobs",
      "legacy-api",
      "storefront",
    ]);
    await user.click(screen.getByRole("button", { name: "Deployed" }));
    expect(rows().map(([name]) => name)).toEqual([
      "legacy-api",
      "storefront",
      "admin",
      "jobs",
    ]);
    // Trigger is not a sort, as on Render.
    expect(
      screen.queryByRole("button", { name: "Trigger" }),
    ).not.toBeInTheDocument();
  });

  it("searches the services and triggers, and resets a search that matches none", async () => {
    const user = userEvent.setup();
    renderList(DEPLOYS);
    const search = screen.getByRole("searchbox", { name: "Search services…" });

    await user.type(search, "auto-deploy");
    expect(rows()).toEqual([["jobs", "Auto-Deploy"]]);
    await user.clear(search);
    await user.type(search, "LEGACY");
    expect(rows()).toEqual([["legacy-api", "—"]]);

    await user.clear(search);
    await user.type(search, "nothing here");
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(screen.getByText("No matching results")).toBeInTheDocument();
    await press(user, screen.getByRole("button", { name: "Reset search" }));
    expect(search).toHaveFocus();
    expect(search).toHaveValue("");
    expect(rows()).toHaveLength(4);
  });

  it("shows Render's empty state when no service deployed the build", () => {
    renderList([]);
    expect(screen.getByText("No linked services")).toBeInTheDocument();
    expect(
      screen.getByText("Services that deploy this build will appear here."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("searchbox")).not.toBeInTheDocument();
  });
});
