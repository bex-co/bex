import { expect } from "vitest";

/** Where a redirect to one of the dashboard's own pages goes, after checking
 * that it names a path (never a scheme or host) and is not stored. */
export function localLocation(response: Response): URL {
  const location = response.headers.get("location") ?? "";
  expect(location).toMatch(/^\/(?![/\\])/);
  expect(response.headers.get("cache-control")).toBe("no-store");
  return new URL(location, "https://dashboard.bex.co");
}
