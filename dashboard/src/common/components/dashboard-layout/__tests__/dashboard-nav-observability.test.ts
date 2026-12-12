import { describe, expect, it } from "vitest";
import { NAV_GROUPS } from "@/common/components/dashboard-layout/dashboard-nav";
import { isNavItemActive } from "@/common/components/dashboard-layout/nav-active";

describe("Integrations > Observability in the sidebar (w6/m1004)", () => {
  it("lists Observability first in Integrations, then Webhooks and Notifications, as Render's sidebar does", () => {
    const integrations = NAV_GROUPS.find(
      (g) => g.labelKey === "common.navIntegrationsGroup",
    );
    expect(integrations?.items.map((i) => i.to)).toEqual([
      "/observability",
      "/webhooks",
      "/notifications",
    ]);
  });

  it("stays selected on its own page and its section anchor's path", () => {
    expect(isNavItemActive("/observability", "/observability")).toBe(true);
    expect(isNavItemActive("/webhooks", "/observability")).toBe(false);
  });
});
