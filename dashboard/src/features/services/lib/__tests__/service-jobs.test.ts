import { describe, expect, it } from "vitest";
import {
  hasJobsPage,
  jobLogsExpired,
  serviceJobLogRange,
  serviceJobState,
} from "@/features/services/lib/service-jobs";

// Render's One-Off Jobs page (docs/render-artifacts/one-off-jobs-page.md):
// the `Jobs` chunk decides a job's state from its timestamps first.
describe("serviceJobState", () => {
  it("reads Pending before a start and Running after it, until a finish", () => {
    expect(
      serviceJobState({ status: "pending", startedAt: null, finishedAt: null }),
    ).toBe("pending");
    expect(
      serviceJobState({
        status: "running",
        startedAt: "2026-12-11T10:00:00Z",
        finishedAt: null,
      }),
    ).toBe("running");
  });

  it("reads a finished job's own status", () => {
    const done = {
      startedAt: "2026-12-11T10:00:00Z",
      finishedAt: "2026-12-11T10:01:00Z",
    };
    expect(serviceJobState({ ...done, status: "succeeded" })).toBe("succeeded");
    expect(serviceJobState({ ...done, status: "failed" })).toBe("failed");
    expect(serviceJobState({ ...done, status: "canceled" })).toBe("canceled");
    expect(serviceJobState({ ...done, status: "" })).toBe("unknown");
  });

  it("calls a canceled job that never started Canceled once it finished", () => {
    expect(
      serviceJobState({
        status: "canceled",
        startedAt: null,
        finishedAt: "2026-12-11T10:01:00Z",
      }),
    ).toBe("canceled");
  });
});

describe("serviceJobLogRange", () => {
  it("is live while the job has not finished", () => {
    expect(
      serviceJobLogRange({
        createdAt: "2026-12-11T10:00:00Z",
        finishedAt: null,
      }),
    ).toEqual({ id: "live" });
  });

  it("opens a minute before the job was created to a minute after it finished", () => {
    expect(
      serviceJobLogRange({
        createdAt: "2026-12-11T10:00:00Z",
        finishedAt: "2026-12-11T10:05:00Z",
      }),
    ).toMatchObject({
      id: "custom",
      startTime: "2026-12-11T09:59:00.000Z",
      endTime: "2026-12-11T10:06:00.000Z",
    });
  });
});

describe("hasJobsPage", () => {
  it("is Render's four types, and not a static site or an unknown type", () => {
    expect(
      (["web", "private", "worker", "cron"] as const).map(hasJobsPage),
    ).toEqual([true, true, true, true]);
    expect(hasJobsPage("static")).toBe(false);
    expect(hasJobsPage("unknown")).toBe(false);
    expect(hasJobsPage(null)).toBe(false);
  });
});

describe("jobLogsExpired", () => {
  const now = Date.parse("2026-12-12T00:00:00Z");
  it("holds once the job is older than the retention, and never without one", () => {
    const at = (days: number) => ({
      createdAt: new Date(now - days * 864e5).toISOString(),
    });
    expect(jobLogsExpired(at(8), 7, now)).toBe(true);
    expect(jobLogsExpired(at(6), 7, now)).toBe(false);
    expect(jobLogsExpired(at(400), undefined, now)).toBe(false);
    expect(jobLogsExpired({ createdAt: "" }, 7, now)).toBe(false);
  });
});
