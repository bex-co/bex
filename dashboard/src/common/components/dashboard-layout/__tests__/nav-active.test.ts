import { describe, it, expect } from "vitest";
import { isNavItemActive } from "../nav-active";

describe("isNavItemActive", () => {
  describe('the "Projects" item (to: "/")', () => {
    it.each([
      "/",
      "/new",
      "/new/",
      "/project/prj-1",
      "/services/eden-cms-v2",
      "/services/new",
      "/databases/orders-db",
      "/keyvalue/sessions-cache",
      "/keyvalue/new",
      "/new/database",
    ])("is active on %s", (pathname) => {
      expect(isNavItemActive(pathname, "/")).toBe(true);
    });

    it.each([
      "/usage",
      "/settings",
      "/new/workspace",
      "/organization/org-1/new/workspace",
    ])(
      "is not active on %s",
      (pathname) => {
        expect(isNavItemActive(pathname, "/")).toBe(false);
      },
    );
  });

  describe("other items", () => {
    it("matches the exact path", () => {
      expect(isNavItemActive("/usage", "/usage")).toBe(true);
    });

    it("matches a sub-path", () => {
      expect(isNavItemActive("/settings/team", "/settings")).toBe(true);
    });

    // Render's singular Blueprint URLs sit under Blueprints: the create page
    // and the Create Blueprint page (w3/m681).
    it.each(["/blueprint/new", "/blueprint/generate"])(
      "keeps Blueprints active on %s",
      (pathname) => {
        expect(isNavItemActive(pathname, "/blueprints")).toBe(true);
      },
    );

    // Render's Billing navigation selects on `/i/*`, `/usage/*`, and
    // `/pending-invoice/*` (w3/149).
    it.each([
      "/billing",
      "/billing/update-plan",
      "/i/in_123/view",
      "/usage/in_123/view",
      "/pending-invoice/November/2026/view",
    ])("keeps Billing active on %s", (pathname) => {
      expect(isNavItemActive(pathname, "/billing")).toBe(true);
    });

    it("keeps Sandbox Groups active on /sandbox-group/new (w3/156)", () => {
      expect(isNavItemActive("/sandbox-group/new", "/sandbox-groups")).toBe(
        true,
      );
      expect(isNavItemActive("/sandbox-group/new", "/")).toBe(false);
    });

    it("doesn't match an unrelated path", () => {
      expect(isNavItemActive("/", "/usage")).toBe(false);
      expect(isNavItemActive("/usagex", "/usage")).toBe(false);
    });
  });
});
