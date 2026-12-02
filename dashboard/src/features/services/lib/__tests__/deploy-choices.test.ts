import { describe, expect, it } from "vitest";
import {
  defaultDeployChoice,
  deployChoices,
  startedLocation,
  type DeployChoiceTarget,
  type StartedLocation,
} from "@/features/services/lib/deploy-choices";
import { DeployMode } from "@/graphql/schema-types";
import en from "@/features/services/locales/en";

// Render's choices per kind of service, the DeployMode each sends and its
// default, as its dashboard bundle reads (`xt`, `At`, `St`, `Dt`;
// docs/render-artifacts/env-groups-live-parity.md, w4/m740).
const repoWeb = {
  kind: "service",
  type: "web_service",
  repo: "https://github.com/acme/web",
} as const;

const labels = (target: DeployChoiceTarget, verb: "link" | "unlink") =>
  deployChoices(target, verb).map((choice) => en[choice.labelKey].message);

describe("deployChoices", () => {
  it.each<[string, DeployChoiceTarget, string[]]>([
    [
      "a repo-built web service",
      repoWeb,
      ["Link, rebuild, and deploy", "Link and deploy", "Link only"],
    ],
    [
      "a private service or background worker likewise",
      { ...repoWeb, type: "background_worker" },
      ["Link, rebuild, and deploy", "Link and deploy", "Link only"],
    ],
    [
      "an image-backed service",
      { kind: "service", type: "web_service", imagePath: "nginx:1" },
      ["Link and deploy", "Link only"],
    ],
    [
      "a service built from a build source",
      { kind: "service", type: "web_service", buildSourceId: "bds-1" },
      ["Link and deploy", "Link only"],
    ],
    [
      "a static site",
      { ...repoWeb, type: "static_site" },
      ["Link and deploy", "Link only"],
    ],
    [
      "a repo-built cron job",
      { ...repoWeb, type: "cron_job" },
      [
        "Link, rebuild, and apply on next run",
        "Link and apply on next run",
        "Link only",
      ],
    ],
    [
      "an image-backed cron job",
      { kind: "service", type: "cron_job", imagePath: "busybox" },
      ["Link and apply on next run", "Link only"],
    ],
    [
      "a build source",
      { kind: "buildSource" },
      ["Link and rebuild", "Link only"],
    ],
    ["a suspended service", { ...repoWeb, suspended: true }, []],
  ])("offers %s Render's choices", (_, target, want) => {
    expect(labels(target, "link")).toEqual(want);
  });

  it("words the Unlink dialog's choices with its verb", () => {
    expect(labels(repoWeb, "unlink")).toEqual([
      "Unlink, rebuild, and deploy",
      "Unlink and deploy",
      "Unlink only",
    ]);
    expect(labels({ ...repoWeb, type: "cron_job" }, "unlink")).toEqual([
      "Unlink, rebuild, and apply on next run",
      "Unlink and apply on next run",
      "Unlink only",
    ]);
    expect(labels({ kind: "buildSource" }, "unlink")).toEqual([
      "Unlink and rebuild",
      "Unlink only",
    ]);
  });

  it("sends Render's DeployMode for each choice (Dt)", () => {
    const ids = (target: DeployChoiceTarget) =>
      deployChoices(target, "link").map((choice) => choice.id);
    expect(ids(repoWeb)).toEqual([
      "BUILD_AND_DEPLOY",
      "DEPLOY_ONLY",
      "NO_DEPLOY",
    ]);
    // A static site's "Link and deploy" is Render's `deploy` id: a rebuild.
    expect(ids({ ...repoWeb, type: "static_site" })).toEqual([
      "BUILD_AND_DEPLOY",
      "NO_DEPLOY",
    ]);
    expect(ids({ kind: "buildSource" })).toEqual([
      "BUILD_AND_DEPLOY",
      "NO_DEPLOY",
    ]);
  });

  it("says what each choice starts, as Render's toast does", () => {
    const triggers = (target: DeployChoiceTarget) =>
      deployChoices(target, "link").map((choice) => choice.triggers);
    expect(triggers(repoWeb)).toEqual(["deploy", "deploy", null]);
    expect(triggers({ ...repoWeb, type: "cron_job" })).toEqual([
      "build",
      null,
      null,
    ]);
    expect(triggers({ kind: "buildSource" })).toEqual(["build", null]);
  });
});

describe("defaultDeployChoice", () => {
  it.each<[string, DeployChoiceTarget, string]>([
    [
      "auto-deploy on: the first choice",
      { ...repoWeb, autoDeploy: true },
      "BUILD_AND_DEPLOY",
    ],
    [
      "auto-deploy off: link only",
      { ...repoWeb, autoDeploy: false },
      "NO_DEPLOY",
    ],
    [
      "an image-backed service, whose auto-deploy reads off for want of a branch: the first choice",
      { kind: "service", imagePath: "nginx:1", autoDeploy: null },
      "DEPLOY_ONLY",
    ],
    [
      "a static site with auto-deploy on: Link and deploy",
      { ...repoWeb, type: "static_site", autoDeploy: true },
      "BUILD_AND_DEPLOY",
    ],
    ["a build source: link only", { kind: "buildSource" }, "NO_DEPLOY"],
    [
      "a suspended service: link only",
      { ...repoWeb, autoDeploy: true, suspended: true },
      "NO_DEPLOY",
    ],
  ])("%s", (_, target, want) => {
    expect(defaultDeployChoice(target, deployChoices(target, "link"))).toBe(
      want,
    );
  });
});

// Where Render's dashboard lands after a choice started something (`JO`,
// w4/773): a service's deploy, a cron job's rebuild only, a build source's
// build, and nowhere when nothing started.
describe("startedLocation", () => {
  const deploy = (base: "/services" | "/static"): StartedLocation => ({
    to: `${base}/$serviceId/deploys/$deployId`,
    params: { serviceId: "srv-1", deployId: "dep-1" },
  });
  it.each<
    [
      string,
      DeployChoiceTarget,
      DeployMode,
      { deployId?: string | null; buildId?: string | null } | null,
      StartedLocation | null,
    ]
  >([
    [
      "a web service's rebuild opens its deploy",
      repoWeb,
      DeployMode.BuildAndDeploy,
      { deployId: "dep-1" },
      deploy("/services"),
    ],
    [
      "a private service's deploy opens it",
      { ...repoWeb, type: "private_service" },
      DeployMode.DeployOnly,
      { deployId: "dep-1" },
      deploy("/services"),
    ],
    [
      "a background worker's deploy opens it",
      { ...repoWeb, type: "background_worker" },
      DeployMode.DeployOnly,
      { deployId: "dep-1" },
      deploy("/services"),
    ],
    [
      "a static site's deploy opens under /static",
      { ...repoWeb, type: "static_site" },
      DeployMode.BuildAndDeploy,
      { deployId: "dep-1" },
      deploy("/static"),
    ],
    [
      "a cron job's rebuild opens it",
      { ...repoWeb, type: "cron_job" },
      DeployMode.BuildAndDeploy,
      { deployId: "dep-1" },
      deploy("/services"),
    ],
    [
      "a cron job's apply on next run stays",
      { ...repoWeb, type: "cron_job" },
      DeployMode.DeployOnly,
      { deployId: "dep-1" },
      null,
    ],
    [
      "Link only stays",
      repoWeb,
      DeployMode.NoDeploy,
      { deployId: null, buildId: null },
      null,
    ],
    [
      "an answer with nothing started stays",
      repoWeb,
      DeployMode.BuildAndDeploy,
      null,
      null,
    ],
    [
      "a build source's rebuild opens its build",
      { kind: "buildSource" },
      DeployMode.BuildAndDeploy,
      { buildId: "bld-1" },
      {
        to: "/build-sources/$buildSourceId/builds/$buildId",
        params: { buildSourceId: "srv-1", buildId: "bld-1" },
      },
    ],
    [
      "a build source's Link only stays",
      { kind: "buildSource" },
      DeployMode.NoDeploy,
      { buildId: null },
      null,
    ],
  ])("%s", (_, target, mode, started, want) => {
    expect(startedLocation(target, "srv-1", mode, started)).toEqual(want);
  });
});
