import {
  eventReasonKey,
  evictionReason,
  healthCheckResult,
  restartExitKey,
  UNHEALTHY_WITHOUT_RESULT,
} from "../../../../../dashboard/src/features/services/lib/event-reason";
import type { Translate } from "../../../common/vocabulary";
import { translator } from "../../../translations/__tests__/translator";
import { en } from "../../../translations/en";
import { eventReason } from "../reason";
import type { TimelineEvent } from "../timeline";

const event = (
  type: string,
  reasonCode: string | null,
  details: TimelineEvent["details"] = {},
): TimelineEvent => ({
  id: "evt-one",
  cursor: "cursor-one",
  type,
  timestamp: "2026-01-01T10:00:00Z",
  // bex-api sends "" for each text that an event does not have.
  details: {
    memoryLimit: "",
    evictionReason: "",
    unhealthy: null,
    exitCode: null,
    ...details,
    reasonCode,
  },
});

describe("an event's reason", () => {
  const t = translator("en");

  it("names the exit status of a cron run, a job and an instance", () => {
    const say = (type: string) =>
      eventReason(event(type, "non_zero_exit", { exitCode: 7 }), t);
    expect(say("cron_job_run_ended")).toBe("The run exited with status 7.");
    expect(say("job_run_ended")).toBe("The job exited with status 7.");
    expect(say("server_failed")).toBe(
      "The instance's process exited with status 7 and was restarted.",
    );
  });

  it("names the memory limit an instance was killed at, when it is known", () => {
    const say = (memoryLimit: string) =>
      eventReason(event("server_failed", "oom_killed", { memoryLimit }), t);
    expect(say("512Mi")).toBe(
      "The instance ran out of memory (512 MB limit) and was restarted.",
    );
    expect(say("2Gi")).toContain("(2 GB limit)");
    expect(say("")).toBe("The instance ran out of memory and was restarted.");
  });

  it("says what a health check got back, and how the instance took the restart", () => {
    const unhealthy = "HTTP health check failed with status code 503";
    expect(
      eventReason(event("server_failed", "readiness_failed", { unhealthy }), t),
    ).toBe(`A running instance failed its health check: ${unhealthy}.`);
    expect(
      eventReason(
        event("server_failed", "health_check_restart", {
          unhealthy,
          exitCode: 1,
        }),
        t,
      ),
    ).toBe(
      `The instance kept failing its health check and was restarted. Last result: ${unhealthy}.\nIts process exited with status 1 when it was restarted.`,
    );
  });

  it("shows a reason it has no sentence for by its name", () => {
    expect(eventReason(event("server_failed", "future_reason"), t)).toBe(
      "Reason: Future reason",
    );
    // A kind of event is not a reason, though the catalog has its key.
    expect(eventReason(event("server_failed", "instance"), t)).toBe(
      "Reason: Instance",
    );
    // Without its status the sentence would have a hole in it.
    expect(eventReason(event("server_failed", "non_zero_exit"), t)).toBe(
      "Reason: Non zero exit",
    );
  });

  it("says nothing without a reason", () => {
    expect(eventReason(event("server_available", ""), t)).toBe(null);
    expect(eventReason({ ...event("", ""), details: null }, t)).toBe(null);
  });

  it("chooses the dashboard's sentence for every kind of event", () => {
    const chosen: Translate = (key) =>
      key.replace("events.reasons.", "services.eventsReason.");
    const codes = Object.entries(en.events.reasons).flatMap(([code, value]) =>
      typeof value === "string" ? [code] : [],
    );
    expect(codes.length).toBeGreaterThan(10);
    for (const type of [
      "server_failed",
      "build_ended",
      "job_run_ended",
      "cron_job_run_ended",
      "deploy_ended",
    ])
      for (const code of codes)
        for (const exitCode of [0, 1, 137])
          for (const memoryLimit of ["", "8G"])
            for (const evicted of ["", "Too many files."])
              for (const unhealthy of [
                null,
                UNHEALTHY_WITHOUT_RESULT,
                "HTTP health check failed (timed out after 5 seconds)",
              ]) {
                const result =
                  healthCheckResult(type, code, unhealthy) ??
                  evictionReason(type, code, evicted);
                expect(
                  eventReason(
                    event(type, code, {
                      exitCode,
                      memoryLimit,
                      evictionReason: evicted,
                      unhealthy,
                    }),
                    chosen,
                  ),
                ).toBe(
                  [
                    eventReasonKey(type, code, memoryLimit, result),
                    restartExitKey(type, code, exitCode),
                  ]
                    .filter(Boolean)
                    .join("\n"),
                );
              }
  });
});
