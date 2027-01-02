import { describe, expect, it } from "vitest";
import {
  GROWTHBOOK_FEATURE_KEYS,
  isAgentsDashboardEnabled,
  isGrowthBookFeatureEnabled,
} from "../growthbook";

describe("growthbook config", () => {
  it("enables dashboard agents for every selected workspace", () => {
    expect(isAgentsDashboardEnabled("tea-other")).toBe(true);
    expect(isAgentsDashboardEnabled("")).toBe(false);
    expect(isAgentsDashboardEnabled(null)).toBe(false);
    expect(isAgentsDashboardEnabled(undefined)).toBe(false);
  });

  it("returns false for unknown feature keys", () => {
    expect(
      isGrowthBookFeatureEnabled(
        "missing-feature" as (typeof GROWTHBOOK_FEATURE_KEYS)["agents"],
        { workspaceId: "tea-other" },
      ),
    ).toBe(false);
  });
});
