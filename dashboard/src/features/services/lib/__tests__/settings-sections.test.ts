import { describe, expect, it } from "vitest";
import {
  hasRegistryCredentialRow,
  logStreamPlan,
  serviceSettingsSections,
  SETTINGS_ROW_ANCHORS,
} from "@/features/services/lib/settings-sections";

const REPO = "https://github.com/acme/app";

// Render's order per type (docs/render-artifacts/service-settings-page.md,
// w1/m1125), with a workspace whose plan allows Log Stream.
describe("serviceSettingsSections", () => {
  it.each([
    [
      "web_service",
      [
        "general",
        "build",
        "deploy",
        "domains",
        "networking",
        "edge-caching",
        "notifications",
        "service-log-stream",
        "health-checks",
        "maintenance",
        "delete-or-suspend",
      ],
    ],
    [
      "private_service",
      [
        "general",
        "build",
        "deploy",
        "notifications",
        "service-log-stream",
        "delete-or-suspend",
      ],
    ],
    [
      "background_worker",
      [
        "general",
        "build",
        "deploy",
        "notifications",
        "service-log-stream",
        "delete-or-suspend",
      ],
    ],
    [
      "static_site",
      [
        "general",
        "build",
        "deploy",
        "domains",
        "networking",
        "notifications",
        "delete-or-suspend",
      ],
    ],
    [
      "cron_job",
      [
        "general",
        "compute",
        "build",
        "deploy",
        "service-log-stream",
        "notifications",
        "delete-or-suspend",
      ],
    ],
  ])("lists a repo-backed %s's sections in Render's order", (type, want) => {
    expect(
      serviceSettingsSections({ type, repo: REPO }, { logStream: true }),
    ).toEqual(want);
  });

  it.each(["web_service", "static_site", "cron_job"])(
    "opens an image-backed %s's Image section before its own Deploy",
    (type) => {
      const sections = serviceSettingsSections({ type, repo: null });
      expect(sections).not.toContain("build");
      expect(sections.indexOf("deploy")).toBe(sections.indexOf("source") + 1);
    },
  );

  it.each([
    "web_service",
    "private_service",
    "background_worker",
    "static_site",
    "cron_job",
  ])("gives a %s no section Render folds into another or lacks", (type) => {
    for (const repo of [REPO, null]) {
      const sections: string[] = serviceSettingsSections(
        { type, repo, runtime: "docker", builder: "dockerfile" },
        { logStream: true },
      );
      for (const gone of [
        "deploy-hook",
        "registry-credential",
        "static-site",
        "suspend",
        "danger-zone",
      ]) {
        expect(sections).not.toContain(gone);
      }
      expect(sections.at(-1)).toBe("delete-or-suspend");
      expect(
        sections.filter((section) => section === "delete-or-suspend"),
      ).toHaveLength(1);
    }
  });

  it("keeps Log Stream off a plan without it", () => {
    for (const type of ["web_service", "cron_job"]) {
      expect(serviceSettingsSections({ type, repo: REPO })).not.toContain(
        "service-log-stream",
      );
    }
  });
});

// Anchors that name a row since w1/m1125 and w1/m1200 land in its section:
// a static site's old Static Site section is Build's Publish Directory row.
describe("SETTINGS_ROW_ANCHORS", () => {
  it("sends #static-site to Build, where Publish Directory is a row", () => {
    expect(SETTINGS_ROW_ANCHORS["static-site"]).toBe("build");
    expect(
      serviceSettingsSections({ type: "static_site", repo: REPO }),
    ).toContain(SETTINGS_ROW_ANCHORS["static-site"]);
  });
});

describe("hasRegistryCredentialRow", () => {
  it.each([
    ["a repo-backed Docker build", { builder: "dockerfile" }, true],
    ["a native build", { runtime: "node", builder: "native" }, false],
    ["an image-backed service", { repo: null, runtime: "image" }, false],
    ["a build-source-linked one", { buildSourceId: "bds-1" }, false],
    ["a static site", { type: "static_site" }, false],
  ])("answers for %s", (_, overrides, want) => {
    expect(
      hasRegistryCredentialRow({
        type: "web_service",
        repo: REPO,
        runtime: "docker",
        ...overrides,
      }),
    ).toBe(want);
  });
});

// Before bex-api's eligibility is read, the plan decides Log Stream's place
// (w1/m1125): Pro and up, as a drop override's minimum plan is Pro.
describe("logStreamPlan", () => {
  it.each([
    ["hobby", false],
    ["pro", true],
    ["scale", true],
    ["enterprise", true],
    ["", false],
    [null, false],
    [undefined, false],
  ] as const)("on %s is %s", (plan, want) => {
    expect(logStreamPlan(plan)).toBe(want);
  });
});
