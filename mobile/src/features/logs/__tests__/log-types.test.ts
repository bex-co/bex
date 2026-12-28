import { hasRequestLines, logTypes } from "../log-types";

describe("the log lines a service can have", () => {
  it("go by its type, and an unknown type rules none out", () => {
    expect(logTypes("static_site")).toEqual(["build"]);
    expect(logTypes("cron_job")).toEqual(["app", "build"]);
    for (const type of ["private_service", "background_worker"])
      expect(logTypes(type)).toEqual(["app", "build", "predeploy"]);
    for (const type of ["web_service", "future_type", null, undefined])
      expect(logTypes(type)).toEqual(["app", "build", "predeploy", "request"]);
  });

  it("have requests only for a web service on a plan above Hobby", () => {
    expect(hasRequestLines("web_service", "pro")).toBe(true);
    expect(hasRequestLines(undefined, null)).toBe(true);
    expect(hasRequestLines("web_service", "hobby")).toBe(false);
    for (const type of [
      "static_site",
      "private_service",
      "background_worker",
      "cron_job",
    ])
      expect(hasRequestLines(type, "pro")).toBe(false);
  });
});
