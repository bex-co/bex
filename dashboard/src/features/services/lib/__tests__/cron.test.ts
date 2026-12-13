import { describe, expect, it } from "vitest";

import { readRepoVectors } from "@/test/repo-vectors";

import { cronScheduleProblem, isValidCron } from "@/features/services/lib/cron";

// The one acceptance table for a cron schedule. bex-api's checkCronSchedule is
// tested against the same file (lego/backend/internal/apps/
// cron_schedule_vectors_test.go), and its answers are the source of truth: each
// row's code is bex-api's refusal code, null for a schedule it accepts. The form
// must accept exactly what the server accepts (w1/m145) and refuse it for the
// same reason (w5/m118).
const VECTORS = readRepoVectors<{ schedule: string; code: string | null }>(
  "lego/backend/internal/apps/testdata/cron-schedule-vectors.json",
);

// The problem cronScheduleProblem names for each of bex-api's refusal codes.
const PROBLEM_FOR_CODE: Record<string, "format" | "never_fires"> = {
  SCHEDULE_INVALID: "format",
  SCHEDULE_NEVER_FIRES: "never_fires",
};

describe("the shared cron vectors", () => {
  it.each(VECTORS.map((v) => [v.schedule, v.code] as const))(
    "cronScheduleProblem(%j) answers bex-api's %s",
    (schedule, code) => {
      const want = code === null ? null : PROBLEM_FOR_CODE[code];
      expect(want, `unmapped bex-api code ${code}`).not.toBeUndefined();
      expect(cronScheduleProblem(schedule)).toBe(want);
      expect(isValidCron(schedule)).toBe(code === null);
    },
  );

  it("is checked against a non-trivial table", () => {
    const count = (code: string | null) =>
      VECTORS.filter((v) => v.code === code).length;
    expect(count(null)).toBeGreaterThanOrEqual(10);
    expect(count("SCHEDULE_INVALID")).toBeGreaterThanOrEqual(10);
    expect(count("SCHEDULE_NEVER_FIRES")).toBeGreaterThanOrEqual(5);
  });
});

// The vector table above already runs every row through cronScheduleProblem;
// these pin which refusal each draft gets, which the
// settings editor computes on every keystroke (w5/070: classifying "*/0 * * * *"
// used to expand the zero step forever).
describe("cronScheduleProblem", () => {
  it("calls a schedule robfig cannot parse a format error, never a never-firing one", () => {
    for (const schedule of [
      "*/0 * * * *",
      "0 0 1-99999999 * *",
      "9007199254740993 * * * *",
      "* * 32 * *",
      "* * * 13 *",
      "5-2 * * * *",
      "0 0 99 2 *",
      "* * *",
      "",
    ]) {
      expect(cronScheduleProblem(schedule), schedule).toBe("format");
    }
  });

  it("calls a schedule that parses but has no date to fire on never_fires", () => {
    for (const schedule of [
      "0 0 31 2 *",
      "0 0 30,31 2 *",
      "0 0 31 2,4,6,9,11 *",
      "0 0 31 2 ?",
      "0 0 31 2 */1",
      ", * * * *",
    ]) {
      expect(cronScheduleProblem(schedule), schedule).toBe("never_fires");
    }
  });
});
