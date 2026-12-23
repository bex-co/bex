import { lazy, Suspense } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { CatchBoundary } from "@tanstack/react-router";
import { DeferredMount } from "../deferred-mount";

// w39/m4: a panel that loads as it is scrolled to must not take the page, and
// what was typed on it, away when its chunk went with an older deploy.
function renderPage(error: Error) {
  const Panel = lazy(() => Promise.reject(error));
  render(
    <CatchBoundary
      getResetKey={() => "page"}
      errorComponent={() => <p>Error page</p>}
    >
      <input aria-label="Name" />
      <DeferredMount eager>
        <Suspense fallback="Loading">
          <Panel />
        </Suspense>
      </DeferredMount>
    </CatchBoundary>,
  );
}

beforeEach(() => {
  // React and the boundary report the intentional failure.
  vi.spyOn(console, "error").mockImplementation(() => {});
  vi.spyOn(console, "warn").mockImplementation(() => {});
});
afterEach(() => vi.restoreAllMocks());

it("shows a missing chunk in the panel's own place", async () => {
  renderPage(new TypeError("Importing a module script failed."));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Something went wrong while loading. Refresh the page to try again.",
  );
  expect(screen.getByRole("textbox", { name: "Name" })).toBeInTheDocument();
  expect(screen.queryByText("Error page")).toBeNull();
});

it("leaves any other error to the page's boundary", async () => {
  renderPage(new Error("a bug in the panel"));
  expect(await screen.findByText("Error page")).toBeInTheDocument();
});
