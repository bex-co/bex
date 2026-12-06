import { DeployMode } from "@/graphql/schema-types";
import type en from "@/features/services/locales/en";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import {
  deriveServiceType,
  isCronType,
  isStaticSiteType,
} from "@/features/services/lib/service-type";
import type { ServiceTypeKey, ServiceView } from "@/features/services/types";

/**
 * Render's apply choices for a change that reaches a service's release: the
 * Environment page's Link control and Unlink dialog (w4/m740), read from its
 * dashboard bundle (`xt`, `At`, `St`, `Dt` in `VariablesActionButtons`,
 * docs/render-artifacts/env-groups-live-parity.md § Link, unlink and delete).
 * Render builds its save button's choices with the same function, so the
 * Environment editor's save button reads them from here too (w1/m700,
 * docs/render-artifacts/service-environment-page.md § Save choices).
 */

/** The verb a choice's label starts with ("Link only", "Save only"). */
export type DeployChoiceVerb = "link" | "unlink" | "save";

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

export type TargetKind = ServiceTypeKey | "buildSource";

/**
 * The kind Render's toasts name the target by, lowercased (`j` in its
 * `evcommon` chunk): "web service", "cron job", "build source", and "service"
 * for a type it has no name for (w4/773, w4/793).
 */
export function targetKind(target: DeployChoiceTarget): TargetKind {
  return target.kind === "buildSource"
    ? "buildSource"
    : deriveServiceType(target.type ?? "");
}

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
  save: {
    rebuildDeploy: "services.environmentSaveRebuild",
    deploy: "services.environmentSaveDeploy",
    rebuild: "services.environmentSaveBuild",
    rebuildApply: "services.environmentSaveRebuildApply",
    apply: "services.environmentSaveApply",
    only: "services.environmentSaveOnly",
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

function makeChoice(
  verb: DeployChoiceVerb,
  id: DeployMode,
  slot: DeployChoiceSlot,
): DeployChoice {
  return { id, labelKey: LABELS[verb][slot], triggers: TRIGGERS[slot] };
}

/**
 * Render's choices for target, in Render's order. A suspended service gets
 * none: Render shows one plain button, which sends NO_DEPLOY.
 */
export function deployChoices(
  target: DeployChoiceTarget,
  verb: DeployChoiceVerb,
): DeployChoice[] {
  const choice = (id: DeployMode, slot: DeployChoiceSlot) =>
    makeChoice(verb, id, slot);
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
 * NO_DEPLOY with it off. Auto-Deploy is off by its owner's choice on a
 * repo-backed service and on one built from a build source: an image-backed
 * service reports it off for want of a branch, never by its owner's choice, so
 * it keeps the first choice, as bex-api's own default does. A build source and
 * a suspended service get NO_DEPLOY.
 */
export function defaultDeployChoice(
  target: DeployChoiceTarget,
  choices: DeployChoice[],
): DeployMode {
  if (target.kind === "buildSource") return DeployMode.NoDeploy;
  return (deploysOnChange(target) && choices[0]?.id) || DeployMode.NoDeploy;
}

/**
 * Whether a change to the service deploys it unless its owner picks otherwise
 * (Render's `autoDeploy`): Auto-Deploy on, or an image-backed service, whose
 * off is a default for want of a branch, never its owner's choice. A service
 * built from a build source has no repository of its own either, but its
 * Auto-Deploy is its owner's choice, which its build source's builds honor
 * (ADR097), so its off counts (w1/m700's production walk).
 */
export function deploysOnChange(
  service: Partial<Pick<ServiceView, "autoDeploy" | "repo" | "buildSourceId">>,
): boolean {
  return (
    service.autoDeploy === true || (!service.repo && !service.buildSourceId)
  );
}

/**
 * What the Environment editor saves: a service or build source, or an
 * environment group, which Render offers all three of a service's choices
 * (`EditableEnvGroup`, no service passed to `xt`). `autoDeploy` is Render's
 * `autoDeployEnabled`: some linked service that is not suspended deploys on a
 * change.
 */
export type SaveChoiceTarget =
  DeployChoiceTarget | { kind: "envGroup"; autoDeploy: boolean };

/**
 * An environment group's `autoDeploy` (Render's `kt`): some service it is
 * linked to, not suspended, deploys on a change.
 */
export function groupDeploysOnChange(
  services: readonly Pick<
    ServiceView,
    "id" | "suspended" | "autoDeploy" | "repo" | "buildSourceId"
  >[],
  linkedIds: readonly string[],
): boolean {
  return services.some(
    (service) =>
      linkedIds.includes(service.id) &&
      !service.suspended &&
      deploysOnChange(service),
  );
}

/** Render's save choices for target, in Render's order (w1/m700). */
export function saveChoices(target: SaveChoiceTarget): DeployChoice[] {
  if (target.kind !== "envGroup") return deployChoices(target, "save");
  // bex-api rebuilds or rolls each linked service as its own kind allows.
  return [
    makeChoice("save", DeployMode.BuildAndDeploy, "rebuildDeploy"),
    makeChoice("save", DeployMode.DeployOnly, "deploy"),
    makeChoice("save", DeployMode.NoDeploy, "only"),
  ];
}

/** The main button's choice (Render's `St`) for target. */
export function defaultSaveChoice(
  target: SaveChoiceTarget,
  choices: DeployChoice[],
): DeployMode {
  if (target.kind !== "envGroup") return defaultDeployChoice(target, choices);
  return (target.autoDeploy && choices[0]?.id) || DeployMode.NoDeploy;
}

/** The environment save mode bex-api runs for a choice. */
export type EnvironmentSaveChoice = "only" | "deploy" | "rebuild";

/**
 * The save mode a choice sends. A static site's "Save and deploy" is Render's
 * BUILD_AND_DEPLOY, which bex-api's deploy mode already is for a site (its
 * deploy rebuilds it); every other BUILD_AND_DEPLOY rebuilds.
 */
export function saveModeOf(
  target: SaveChoiceTarget,
  mode: DeployMode,
): EnvironmentSaveChoice {
  if (mode === DeployMode.NoDeploy) return "only";
  if (mode === DeployMode.DeployOnly) return "deploy";
  return target.kind === "service" && isStaticSiteType(target.type ?? "")
    ? "deploy"
    : "rebuild";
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
 * Nothing started ("Link only", a suspended service) stays on the page, and
 * so does a choice that deploys nothing, whatever came back ("Save only",
 * w1/208).
 */
export function startedLocation(
  target: DeployChoiceTarget,
  id: string,
  mode: DeployMode,
  started: DeployChoiceStarted | null | undefined,
): StartedLocation | null {
  if (mode === DeployMode.NoDeploy) return null;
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
