import { DeployMode } from "@/graphql/schema-types";
import type en from "@/features/services/locales/en";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import {
  isCronType,
  isStaticSiteType,
} from "@/features/services/lib/service-type";
import type { ServiceView } from "@/features/services/types";

/**
 * Render's apply choices for a change that reaches a service's release: the
 * Environment page's Link control and Unlink dialog (w4/m740), read from its
 * dashboard bundle (`xt`, `At`, `St`, `Dt` in `VariablesActionButtons`,
 * docs/render-artifacts/env-groups-live-parity.md § Link, unlink and delete).
 * Render builds its save button's choices with the same function, so the save
 * button can reuse this one rather than a second builder (w1/m700).
 */

/** The verb a choice's label starts with ("Link only", "Unlink only"). */
export type DeployChoiceVerb = "link" | "unlink";

/** What a choice's label says it does after the verb. */
type DeployChoiceSlot =
  "rebuildDeploy" | "deploy" | "rebuild" | "rebuildApply" | "apply" | "only";

export interface DeployChoice {
  /** What the choice sends (Render's ids map one to one, `Dt`). */
  id: DeployMode;
  labelKey: keyof typeof en;
  /**
   * What the toast says the choice starts, as Render's (`bt`): "deploy" when
   * its label says deploy, "build" when it says rebuild, nothing otherwise.
   */
  triggers: "deploy" | "build" | null;
}

/**
 * The service, or build source, the change is applied to. Its name is what a
 * refused change's warning names (w4/777).
 */
export type DeployChoiceTarget =
  | { kind: "buildSource"; name?: string }
  | ({ kind: "service" } & Partial<
      Pick<
        ServiceView,
        | "name"
        | "type"
        | "repo"
        | "imagePath"
        | "buildSourceId"
        | "autoDeploy"
        | "suspended"
      >
    >);

const LABELS: Record<
  DeployChoiceVerb,
  Record<DeployChoiceSlot, keyof typeof en>
> = {
  link: {
    rebuildDeploy: "services.linkChoiceRebuildDeploy",
    deploy: "services.linkChoiceDeploy",
    rebuild: "services.linkChoiceRebuild",
    rebuildApply: "services.linkChoiceRebuildApply",
    apply: "services.linkChoiceApply",
    only: "services.linkChoiceOnly",
  },
  unlink: {
    rebuildDeploy: "services.unlinkChoiceRebuildDeploy",
    deploy: "services.unlinkChoiceDeploy",
    rebuild: "services.unlinkChoiceRebuild",
    rebuildApply: "services.unlinkChoiceRebuildApply",
    apply: "services.unlinkChoiceApply",
    only: "services.unlinkChoiceOnly",
  },
};

const TRIGGERS: Record<DeployChoiceSlot, DeployChoice["triggers"]> = {
  rebuildDeploy: "deploy",
  deploy: "deploy",
  rebuild: "build",
  rebuildApply: "build",
  apply: null,
  only: null,
};

/**
 * Render's choices for target, in Render's order. A suspended service gets
 * none: Render shows one plain button, which sends NO_DEPLOY.
 */
export function deployChoices(
  target: DeployChoiceTarget,
  verb: DeployChoiceVerb,
): DeployChoice[] {
  const choice = (id: DeployMode, slot: DeployChoiceSlot): DeployChoice => ({
    id,
    labelKey: LABELS[verb][slot],
    triggers: TRIGGERS[slot],
  });
  const only = choice(DeployMode.NoDeploy, "only");
  if (target.kind === "buildSource") {
    return [choice(DeployMode.BuildAndDeploy, "rebuild"), only];
  }
  if (target.suspended) return [];
  const type = target.type ?? "";
  if (isStaticSiteType(type)) {
    return [choice(DeployMode.BuildAndDeploy, "deploy"), only];
  }
  // Render offers a rebuild only to a service that builds its own repository,
  // bex-api's test too: not an image-backed one, nor one built from a build
  // source.
  const buildable = Boolean(target.repo) && !target.buildSourceId;
  const cron = isCronType(type);
  return [
    ...(buildable
      ? [
          choice(
            DeployMode.BuildAndDeploy,
            cron ? "rebuildApply" : "rebuildDeploy",
          ),
        ]
      : []),
    choice(DeployMode.DeployOnly, cron ? "apply" : "deploy"),
    only,
  ];
}

/**
 * The preselected choice (Render's `St`): the first with Auto-Deploy on,
 * NO_DEPLOY with it off. Auto-Deploy is off only on a repo-backed service
 * whose owner turned it off: an image-backed service reports it off for want
 * of a branch, never by its owner's choice, so it keeps the first choice, as
 * bex-api's own default does. A build source and a suspended service get
 * NO_DEPLOY.
 */
export function defaultDeployChoice(
  target: DeployChoiceTarget,
  choices: DeployChoice[],
): DeployMode {
  if (target.kind === "buildSource") return DeployMode.NoDeploy;
  const autoDeployOn = target.autoDeploy === true || !target.repo;
  return (autoDeployOn && choices[0]?.id) || DeployMode.NoDeploy;
}

/** What a change answered it started: GraphQL's EnvGroupLinkResult. */
export interface DeployChoiceStarted {
  deployId?: string | null;
  buildId?: string | null;
}

/** The page a started deploy or build opens on. */
export type StartedLocation =
  | {
      to:
        | "/services/$serviceId/deploys/$deployId"
        | "/static/$serviceId/deploys/$deployId";
      params: { serviceId: string; deployId: string };
    }
  | {
      to: "/build-sources/$buildSourceId/builds/$buildId";
      params: { buildSourceId: string; buildId: string };
    };

/**
 * Where Render's dashboard lands after a choice started something (`JO` in its
 * `index` chunk, read 2026-12-02, w4/773): a service opens the deploy the
 * change returned; a cron job only its rebuild ("Link, rebuild, and apply on
 * next run"), never "Link and apply on next run"; a build source its build.
 * Nothing started ("Link only", a suspended service) stays on the page.
 */
export function startedLocation(
  target: DeployChoiceTarget,
  id: string,
  mode: DeployMode,
  started: DeployChoiceStarted | null | undefined,
): StartedLocation | null {
  if (target.kind === "buildSource") {
    return started?.buildId
      ? {
          to: "/build-sources/$buildSourceId/builds/$buildId",
          params: { buildSourceId: id, buildId: started.buildId },
        }
      : null;
  }
  const deployId = started?.deployId;
  if (!deployId) return null;
  const type = target.type ?? "";
  if (isCronType(type) && mode !== DeployMode.BuildAndDeploy) return null;
  return {
    to: `${serviceBaseForType(type)}/$serviceId/deploys/$deployId`,
    params: { serviceId: id, deployId },
  };
}
