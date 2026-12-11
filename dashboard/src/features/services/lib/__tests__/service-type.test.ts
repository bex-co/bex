import { describe, expect, it } from "vitest";
import {
  publiclyRoutable,
  secretFilesAccess,
  servesRequestLogs,
  supportsMaxShutdownDelay,
  supportsScaling,
  supportsScalingType,
} from "@/features/services/lib/service-type";
import type { ServiceView } from "@/features/services/types";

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

// The dashboard's public-routing predicate must agree with the control
// plane's allowlist (TypePubliclyRoutable in lego/types/v1alpha1/app_types.go:
// "", web_service and static_site only — a type it does not recognize fails
// closed, so the operator builds no Ingress for it). A fail-open mirror would
// offer a URL, custom domains and networking sections the backend refuses
// (errNoPublicIngress) for a service whose wire type the UI does not know.
describe("publiclyRoutable mirrors TypePubliclyRoutable", () => {
  it.each([
    ["", true],
    ["web_service", true],
    ["static_site", true],
    ["private_service", false],
    ["background_worker", false],
    ["cron_job", false],
    ["unknown", false],
    ["docker_image", false],
    ["web_service ", false],
  ])("returns %s => %s", (type, want) => {
    expect(publiclyRoutable(type)).toBe(want);
  });
});

// Render's explorer gives a web service Application and Request logs and
// every other type its application logs alone, a static site included
// (w4/613, w4/828). An unknown type is application logs alone too: the
// backend serves no request logs for a type it does not recognize.
describe("servesRequestLogs", () => {
  it.each([
    ["web_service", true],
    ["", true],
    ["static_site", false],
    ["private_service", false],
    ["background_worker", false],
    ["cron_job", false],
    ["unknown", false],
  ])("returns %s => %s", (type, want) => {
    expect(servesRequestLogs(type)).toBe(want);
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
