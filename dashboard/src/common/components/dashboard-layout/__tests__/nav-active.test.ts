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
      "/i",
      "/usage",
      "/pending-invoice",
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

    // Render's direct sandbox and snapshot link URLs sit under Sandbox Groups
    // (w3-routine/221).
    it.each(["/sandboxes/sbx-123", "/sandbox-snapshots/snp-123"])(
      "keeps Sandbox Groups active on %s (w3-routine/221)",
      (pathname) => {
        expect(isNavItemActive(pathname, "/sandbox-groups")).toBe(true);
        expect(isNavItemActive(pathname, "/")).toBe(false);
      },
    );

    it("does not match bare or colliding /sandboxes or /sandbox-snapshots paths as Sandbox Groups (w3-routine/221)", () => {
      expect(isNavItemActive("/sandboxes", "/sandbox-groups")).toBe(false);
      expect(isNavItemActive("/sandbox-snapshots", "/sandbox-groups")).toBe(
        false,
      );
      expect(isNavItemActive("/sandboxesx/1", "/sandbox-groups")).toBe(false);
      expect(isNavItemActive("/sandbox-snapshotsx/1", "/sandbox-groups")).toBe(
        false,
      );
    });

    // Render's singular webhook detail URLs sit under Webhooks (w3-routine/220).
    it.each([
      "/webhook/whk-1",
      "/webhook/whk-1/activity",
      "/webhook/whk-1/settings",
      "/webhook/new",
    ])("keeps Webhooks active on %s (w3-routine/220)", (pathname) => {
      expect(isNavItemActive(pathname, "/webhooks")).toBe(true);
      expect(isNavItemActive(pathname, "/")).toBe(false);
    });

    it("does not match /webhookx/* or bare /webhook as Webhooks (w3-routine/220)", () => {
      expect(isNavItemActive("/webhookx/1", "/webhooks")).toBe(false);
      expect(isNavItemActive("/webhook", "/webhooks")).toBe(false);
    });

    // Render's workspace New Environment Group URL sits under Environment
    // Groups, while project-scoped new env-group stays under Projects
    // (w3-routine/220).
    it("keeps Environment Groups active on /new/env-group and Projects on project-scoped new env-group (w3-routine/220)", () => {
      expect(isNavItemActive("/new/env-group", "/env-groups")).toBe(true);
      expect(isNavItemActive("/new/env-group", "/")).toBe(false);
      expect(
        isNavItemActive(
          "/project/prj-1/environment/evm-1/new/env-group",
          "/",
        ),
      ).toBe(true);
      expect(
        isNavItemActive(
          "/project/prj-1/environment/evm-1/new/env-group",
          "/env-groups",
        ),
      ).toBe(false);
    });

    it("doesn't match an unrelated path", () => {
      expect(isNavItemActive("/", "/usage")).toBe(false);
      expect(isNavItemActive("/usagex", "/usage")).toBe(false);
    });
  });
});
