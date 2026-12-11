import { describe, expect, it } from "vitest";
import {
  runsBuildCommand,
  secretFilesAccess,
  supportsMaxShutdownDelay,
  supportsScaling,
  supportsScalingType,
} from "@/features/services/lib/service-type";
import type { ServiceView } from "@/features/services/types";

describe("runsBuildCommand (w33/m972)", () => {
  // bex-api refuses a Build Command on a Dockerfile or buildpack build, which
  // runs none, so Settings offers one only where the build runs it.
  it.each([
    [{ runtime: "node", builder: "native" }, true],
    [{ runtime: null, builder: null }, true], // a static site's own build
    [{ runtime: "docker", builder: "dockerfile" }, false],
    [{ runtime: null, builder: "dockerfile" }, false],
    [{ runtime: null, builder: "buildpack" }, false],
  ])("%o => %s", (service, want) => {
    expect(runsBuildCommand(service)).toBe(want);
  });
});

describe("supportsMaxShutdownDelay", () => {
  it.each([
    ["web_service", true],
    ["private_service", true],
    ["background_worker", true],
    ["cron_job", false],
    ["static_site", false],
  ])("returns %s => %s", (type, want) => {
    expect(supportsMaxShutdownDelay({ type } as ServiceView)).toBe(want);
  });
});

describe("supportsScaling (m101/t002)", () => {
  it.each([
    ["web_service", true],
    ["private_service", true],
    ["background_worker", true],
    ["cron_job", false],
    ["static_site", false],
  ])("returns %s => %s", (type, want) => {
    expect(supportsScaling({ type } as ServiceView)).toBe(want);
  });

  it.each([
    ["web", true],
    ["private", true],
    ["worker", true],
    ["cron", false],
    ["static", false],
    [null, false],
  ] as const)("type key %s => %s", (type, want) => {
    expect(supportsScalingType(type)).toBe(want);
  });
});

// Render's Secret Files card picks its kind from the service: an image
// service "run-time-only", a static site "build-time-only", every other one
// the default (index-cUtRrPdm.js, read 2026-12-01; w4/m738). Its create form
// also counts a service a build source builds as run-time-only.
describe("secretFilesAccess (w4/m738)", () => {
  it.each([
    [{ type: "web_service", runtime: "node" }, "default"],
    [{ type: "web_service", runtime: "docker" }, "default"],
    [{ type: "background_worker", runtime: "python" }, "default"],
    [{ type: "cron_job", runtime: null }, "default"],
    [{ type: "web_service", runtime: "image" }, "run-time-only"],
    [{ type: "cron_job", runtime: "image" }, "run-time-only"],
    [
      { type: "private_service", runtime: "node", buildSourceId: "bld-1" },
      "run-time-only",
    ],
    [{ type: "static_site", runtime: null }, "build-time-only"],
  ] as const)("%o => %s", (service, want) => {
    expect(secretFilesAccess(service)).toBe(want);
  });
});
