import { describe, expect, it } from "vitest";
import {
  defaultDeployChoice,
  defaultSaveChoice,
  deployChoices,
  groupDeploysOnChange,
  saveChoices,
  saveModeOf,
  startedLocation,
  type DeployChoiceTarget,
  type SaveChoiceTarget,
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
    // A service built from a build source has no repo, but its Auto-Deploy
    // is its owner's choice, as on Render (w1/m700's production walk).
    [
      "a service built from a build source with auto-deploy on: the first choice",
      { kind: "service", buildSourceId: "bds-1", repo: "", autoDeploy: true },
      "DEPLOY_ONLY",
    ],
    [
      "a service built from a build source with auto-deploy off: link only",
      { kind: "service", buildSourceId: "bds-1", repo: "", autoDeploy: false },
      "NO_DEPLOY",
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

// w1/m700: the Environment editor's save button reads the same choices with
// Render's "Save" wording, adds an environment group's, and sends each as the
// save mode bex-api runs.
describe("saveChoices", () => {
  const saveLabels = (target: SaveChoiceTarget) =>
    saveChoices(target).map((choice) => en[choice.labelKey].message);

  it.each<[string, SaveChoiceTarget, string[]]>([
    [
      "a repo-built web service",
      repoWeb,
      ["Save, rebuild, and deploy", "Save and deploy", "Save only"],
    ],
    [
      "an image-backed service",
      { kind: "service", type: "web_service", imagePath: "nginx:1" },
      ["Save and deploy", "Save only"],
    ],
    [
      "a static site",
      { ...repoWeb, type: "static_site" },
      ["Save and deploy", "Save only"],
    ],
    [
      "a repo-built cron job",
      { ...repoWeb, type: "cron_job" },
      [
        "Save, rebuild, and apply on next run",
        "Save and apply on next run",
        "Save only",
      ],
    ],
    [
      "a build source",
      { kind: "buildSource" },
      ["Save and rebuild", "Save only"],
    ],
    [
      "an environment group",
      { kind: "envGroup", autoDeploy: false },
      ["Save, rebuild, and deploy", "Save and deploy", "Save only"],
    ],
    ["a suspended service", { ...repoWeb, suspended: true }, []],
  ])("offers %s Render's save choices", (_, target, want) => {
    expect(saveLabels(target)).toEqual(want);
  });

  it.each<[string, SaveChoiceTarget, DeployMode]>([
    [
      "a group that deploys on a change",
      { kind: "envGroup", autoDeploy: true },
      DeployMode.BuildAndDeploy,
    ],
    [
      "a group that does not",
      { kind: "envGroup", autoDeploy: false },
      DeployMode.NoDeploy,
    ],
    ["a build source", { kind: "buildSource" }, DeployMode.NoDeploy],
    [
      "a service with Auto-Deploy off",
      { ...repoWeb, autoDeploy: false },
      DeployMode.NoDeploy,
    ],
  ])("starts %s on Render's default", (_, target, want) => {
    expect(defaultSaveChoice(target, saveChoices(target))).toBe(want);
  });

  it("sends each choice as the save mode that does what it says", () => {
    const modes = (target: SaveChoiceTarget) =>
      saveChoices(target).map((choice) => saveModeOf(target, choice.id));
    expect(modes(repoWeb)).toEqual(["rebuild", "deploy", "only"]);
    expect(modes({ ...repoWeb, type: "cron_job" })).toEqual([
      "rebuild",
      "deploy",
      "only",
    ]);
    // A site's deploy rebuilds it already: Render's BUILD_AND_DEPLOY.
    expect(modes({ ...repoWeb, type: "static_site" })).toEqual([
      "deploy",
      "only",
    ]);
    expect(modes({ kind: "buildSource" })).toEqual(["rebuild", "only"]);
    expect(modes({ kind: "envGroup", autoDeploy: true })).toEqual([
      "rebuild",
      "deploy",
      "only",
    ]);
  });
});

describe("groupDeploysOnChange", () => {
  const service = (
    id: string,
    over: Partial<{
      suspended: boolean;
      autoDeploy: boolean | null;
      repo: string | null;
      buildSourceId: string | null;
    }>,
  ) => ({
    id,
    suspended: false,
    autoDeploy: true,
    repo: "https://github.com/acme/web",
    buildSourceId: null,
    ...over,
  });

  it("is on when a linked service that is not suspended deploys on a change", () => {
    expect(
      groupDeploysOnChange(
        [service("srv-a", {}), service("srv-b", { autoDeploy: false })],
        ["srv-a"],
      ),
    ).toBe(true);
    // An image-backed service deploys on a change.
    expect(
      groupDeploysOnChange(
        [service("srv-a", { repo: null, autoDeploy: null })],
        ["srv-a"],
      ),
    ).toBe(true);
  });

  it("is off when every linked service has Auto-Deploy off or is suspended, or none is linked", () => {
    const services = [
      service("srv-off", { autoDeploy: false }),
      service("srv-parked", { suspended: true }),
      service("srv-unlinked", {}),
      // Built from a build source, with its owner's Auto-Deploy off.
      service("srv-built-off", {
        repo: "",
        buildSourceId: "bds-1",
        autoDeploy: false,
      }),
    ];
    expect(groupDeploysOnChange(services, ["srv-off", "srv-parked"])).toBe(
      false,
    );
    expect(groupDeploysOnChange(services, ["srv-built-off"])).toBe(false);
    expect(groupDeploysOnChange(services, [])).toBe(false);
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
    // Render opens nothing after a choice that deploys nothing, whatever the
    // answer carries ("Save only", w1/208).
    [
      "Save only stays even with a deploy in the answer",
      repoWeb,
      DeployMode.NoDeploy,
      { deployId: "dep-1" },
      null,
    ],
    [
      "a build source's Save only stays even with a build in the answer",
      { kind: "buildSource" },
      DeployMode.NoDeploy,
      { buildId: "bld-1" },
      null,
    ],
  ])("%s", (_, target, mode, started, want) => {
    expect(startedLocation(target, "srv-1", mode, started)).toEqual(want);
  });
});
