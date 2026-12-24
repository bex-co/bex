import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@tanstack/react-start/server", () => ({
  getRequest: () => new Request("http://localhost:5173/auth/login"),
}));

import { getDashboardOriginOnServer } from "../origin.server";

describe("getDashboardOriginOnServer", () => {
  afterEach(() => vi.unstubAllEnvs());

  it.each([
    ["https://dashboard.bex.co", "https://dashboard.bex.co"],
    ["https://dashboard.bex.co/", "https://dashboard.bex.co"],
    ["", "http://localhost:5173"],
    ["not a url", "http://localhost:5173"],
  ])("with BEX_DASHBOARD_URL=%j answers %s", (configured, origin) => {
    vi.stubEnv("BEX_DASHBOARD_URL", configured);
    expect(getDashboardOriginOnServer()).toBe(origin);
  });
});
