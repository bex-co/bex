import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import {
  Kind,
  parse,
  type FragmentDefinitionNode,
  type OperationDefinitionNode,
  type SelectionSetNode,
} from "graphql";
import { describe, expect, it } from "vitest";

/**
 * Every service mutation reads the deploy it started, or says here why it does
 * not (w7/m1098). A save that drops its deploy leaves the owner on a page that
 * has not noticed it until the next poll.
 */
const ASKS_FOR_IT = "It answers the deploy itself.";
const STARTS_NONE = "It never starts a deploy.";
const HELD = "It is saved for the next deploy, as on Render.";
const EDITOR_PATCHES =
  "The Environment page saves through PatchServiceEnvironment, which reports its deploy.";
const EXEMPT: Record<string, string> = {
  TriggerDeploy: ASKS_FOR_IT,
  RestartServer: ASKS_FOR_IT,
  RollbackService: ASKS_FOR_IT,
  CancelDeploy: ASKS_FOR_IT,
  SetBranch: HELD,
  SetRegistryCredential: HELD,
  SetEnvVars: EDITOR_PATCHES,
  SetEnvVar: EDITOR_PATCHES,
  DeleteEnvVar: EDITOR_PATCHES,
  SetSecretFile: EDITOR_PATCHES,
  DeleteSecretFile: EDITOR_PATCHES,
  SetAutoDeploy: STARTS_NONE,
  SetAutoDeployTrigger: STARTS_NONE,
  SetAutoscaling: STARTS_NONE,
  DisableAutoscaling: STARTS_NONE,
  ScaleService: STARTS_NONE,
  SetBuildFilter: STARTS_NONE,
  CancelCronJobRun: STARTS_NONE,
  RunCronJob: STARTS_NONE,
  AddCustomDomain: STARTS_NONE,
  DeleteCustomDomain: STARTS_NONE,
  VerifyCustomDomain: STARTS_NONE,
  SetSubdomainPolicy: STARTS_NONE,
  RegenerateDeployHook: STARTS_NONE,
  RestoreDiskSnapshot: STARTS_NONE,
  SetDisplayName: STARTS_NONE,
  SetCacheProfile: STARTS_NONE,
  PurgeServiceCache: STARTS_NONE,
  SetServiceIpAllowList: STARTS_NONE,
  SetMaintenanceMode: STARTS_NONE,
  SetNotificationsToSend: STARTS_NONE,
  SuspendService: STARTS_NONE,
  DeleteService: STARTS_NONE,
  CreateShellSession: STARTS_NONE,
  SetStaticRoutes: STARTS_NONE,
  SetStaticHeaders: STARTS_NONE,
};

/** What an answer calls the deploy: on the service or the disk, and on the environment patch. */
const DEPLOY_FIELDS = new Set(["latestDeployId", "deployId"]);

const API_DIR = join(import.meta.dirname, "..");
const definitions = readdirSync(API_DIR)
  .filter((file) => file.endsWith(".graphql"))
  .flatMap(
    (file) => parse(readFileSync(join(API_DIR, file), "utf8")).definitions,
  );
const fragments = new Map(
  definitions
    .filter(
      (def): def is FragmentDefinitionNode =>
        def.kind === Kind.FRAGMENT_DEFINITION,
    )
    .map((def) => [def.name.value, def.selectionSet]),
);

function readsDeploy(set: SelectionSetNode | undefined): boolean {
  return (set?.selections ?? []).some((sel) => {
    if (sel.kind === Kind.FRAGMENT_SPREAD)
      return readsDeploy(fragments.get(sel.name.value));
    if (sel.kind === Kind.FIELD && DEPLOY_FIELDS.has(sel.name.value))
      return true;
    return readsDeploy(sel.selectionSet);
  });
}

const mutations = definitions.filter(
  (def): def is OperationDefinitionNode =>
    def.kind === Kind.OPERATION_DEFINITION && def.operation === "mutation",
);

describe("the deploy a service mutation started", () => {
  it.each(mutations.map((def) => [def.name!.value, def] as const))(
    "%s reads it, or is exempt with a reason",
    (name, def) => {
      const reports = readsDeploy(def.selectionSet);
      expect(
        reports !== name in EXEMPT,
        reports
          ? `${name} reads latestDeployId now: take it out of EXEMPT`
          : `${name} reads no latestDeployId: select ...StartedDeployFields and open that deploy where Render does, or add it to EXEMPT with the reason`,
      ).toBe(true);
    },
  );

  it("exempts only mutations that exist", () => {
    const known = new Set(mutations.map((def) => def.name!.value));
    expect(Object.keys(EXEMPT).filter((name) => !known.has(name))).toEqual([]);
  });
});
