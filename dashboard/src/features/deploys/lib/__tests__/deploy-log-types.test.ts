import { describe, expect, it } from "vitest";
import { deployLogTypes } from "../deploy-log-types";

// w4/826: Render's `log-filters-*.js` gives a deploy the types `static ?
// [build] : isImageBacked ? [app] : [app, build]`, image-backed being the
// service's `externalImage` (`DeployContainer-*.js`).
describe("deployLogTypes", () => {
  it.each([
    ["a static site", { type: "static_site", imagePath: null }, ["build"]],
    [
      "a prebuilt image's web service",
      { type: "web_service", imagePath: "docker.io/library/nginx:1.27" },
      ["app"],
    ],
    [
      "a prebuilt image's cron job",
      { type: "cron_job", imagePath: "ghcr.io/acme/job:latest" },
      ["app"],
    ],
    [
      "a repo-backed web service",
      { type: "web_service", imagePath: "" },
      ["app", "build"],
    ],
    [
      "a repo-backed background worker",
      { type: "background_worker", imagePath: null },
      ["app", "build"],
    ],
    ["a service not read yet", undefined, ["app", "build"]],
  ])("%s", (_, service, want) => {
    expect(deployLogTypes(service)).toEqual(want);
  });
});
