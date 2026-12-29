import type { ReactNode } from "react";
import { quotedName } from "@/common/lib/utils/shown-name";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Badge } from "@/common/components/ui/badge";
import {
  type Translate,
  useTranslations,
} from "@/common/hooks/use-translations";
import {
  ReplicaChangeLines,
  ServiceChangeLines,
} from "./blueprint-sync-actions";
import {
  describeActionResource,
  maintenanceModeChanges,
  serviceEnvRows,
} from "../lib/sync-action-format";
import { BlueprintRegionsNote } from "./blueprint-regions-note";
import { EstimatedPricingPanel } from "./estimated-pricing-panel";
import { blueprintKindLabel } from "@/features/blueprints/lib/kind-labels";
import type { en } from "@/i18n";
import type {
  BlueprintEstimatedPricing,
  BlueprintPlanAction,
  BlueprintPreviewPlan,
} from "../types";

/** One named group of planned resources in a blueprint review. */
function PlanGroup({ label, names }: { label: string; names: string[] }) {
  if (names.length === 0) return null;
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <span className="text-sm text-muted-foreground">{label}:</span>
      {names.map((n) => (
        <Badge key={n} variant="secondary" className="text-xs">
          {n}
        </Badge>
      ))}
    </div>
  );
}

// The backend's per-resource classification (w6/m125, w4/m133) in the order a
// reviewer reads it: what will be provisioned, what will change, what comes
// under this Blueprint unchanged (w36/m950), what cannot apply, then what is
// already in place. Detach has its own alert below.
const OPERATION_ORDER = [
  "create",
  "update",
  "associate",
  "error",
  "noop",
] as const;
type ListedOperation = (typeof OPERATION_ORDER)[number];

const OPERATION_LABEL: Record<ListedOperation, keyof typeof en> = {
  create: "blueprints.previewOpCreate",
  update: "blueprints.previewOpUpdate",
  associate: "blueprints.previewOpAssociate",
  error: "blueprints.previewOpError",
  noop: "blueprints.previewOpNoop",
};

const OPERATION_VARIANT: Record<
  ListedOperation,
  "default" | "secondary" | "destructive" | "outline"
> = {
  create: "default",
  update: "secondary",
  associate: "secondary",
  error: "destructive",
  noop: "outline",
};

/** One planned resource: its operation, name, kind, and what changes. */
function PlanActionRow({
  action,
  operation,
  prompts,
}: {
  action: BlueprintPlanAction;
  operation: ListedOperation;
  prompts?: ReactNode;
}) {
  const { t } = useTranslations();
  const kind = blueprintKindLabel(action.kind);
  const envRows = (action.changedFields ?? []).flatMap((field) =>
    serviceEnvRows(action, field),
  );
  const maintenance = action.changedFields?.find(maintenanceModeChanges);
  const disk = action.changedFields?.find((field) => field.diskChange);
  const replicaChanges = action.changedFields?.find(
    (field) => field.path === "readReplicas",
  )?.replicaChanges;
  const fields = (action.changedFields ?? [])
    .map((field) => field.path)
    .filter(Boolean);
  return (
    <li className="space-y-0.5">
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant={OPERATION_VARIANT[operation]} className="text-xs">
          {t(OPERATION_LABEL[operation])}
        </Badge>
        {operation === "update" && action.associate && (
          <Badge variant={OPERATION_VARIANT.associate} className="text-xs">
            {t(OPERATION_LABEL.associate)}
          </Badge>
        )}
        <span className="text-sm font-medium">
          {quotedName(action.displayName || action.name)}
        </span>
        {kind && (
          <span className="text-xs text-muted-foreground">{t(kind)}</span>
        )}
      </div>
      {operation === "update" && fields.length > 0 && (
        <p className="break-words text-xs text-muted-foreground">
          {t("blueprints.previewChangedFields", { fields: fields.join(", ") })}
        </p>
      )}
      {operation === "update" && replicaChanges && (
        <p className="break-words text-sm">
          <ReplicaChangeLines
            changes={replicaChanges}
            database={action.name}
            href={describeActionResource(action).href}
          />
        </p>
      )}
      {operation === "update" &&
        (envRows.length > 0 || maintenance || disk) && (
          <p className="break-words text-sm">
            <ServiceChangeLines
              action={action}
              changes={envRows}
              maintenance={maintenance}
              disk={disk}
            />
          </p>
        )}
      {envRows.length === 0 && operation === "update" && action.message && (
        <p className="break-words text-xs text-muted-foreground">
          {action.message}
        </p>
      )}
      {operation === "error" && action.message && (
        <p className="break-words text-xs text-destructive">{action.message}</p>
      )}
      {prompts}
    </li>
  );
}

/** The summary's headline: how many resources, and environments, change. */
function planHeadline(
  t: Translate,
  resources: number,
  environments: number,
): string {
  if (environments === 0) {
    return resources === 0
      ? t("blueprints.previewNoChanges")
      : t("blueprints.previewValid", { count: resources });
  }
  if (resources === 0) {
    return t("blueprints.previewValidEnvironments", { count: environments });
  }
  return t("blueprints.previewValidWithEnvironments", {
    count: resources,
    environments: t("blueprints.previewEnvironmentCount", {
      count: environments,
    }),
  });
}

/**
 * The parsed-plan summary shared by the create page's review step and the
 * detail page's pre-sync dialog (w8/m21): the per-resource plan, the count of
 * real changes, where the regions the file names run (w10/m1021), the detach
 * alert, and the estimated-pricing panel. Page-specific
 * states (not-found, invalid, prompts) stay with their pages.
 *
 * The headline counts only actions that change something, so a sync that would
 * apply nothing says so instead of "1 resource to sync" (w4/m138). A plan
 * without per-action results (an older bex-api) falls back to the name groups.
 */
export function BlueprintPlanSummary({
  plan,
  pricing,
  note,
  renderActionPrompts,
  promptIntro,
  promptFooter,
}: {
  plan: BlueprintPreviewPlan | null | undefined;
  pricing: BlueprintEstimatedPricing | null | undefined;
  note?: ReactNode;
  /** Optional per-action sync:false prompts rendered inline under each row (w6/195). */
  renderActionPrompts?: (action: BlueprintPlanAction) => ReactNode;
  /** Helper copy shown under the headline when inline prompts are present. */
  promptIntro?: ReactNode;
  /** Warning or summary shown beneath the action list when inline prompts are present. */
  promptFooter?: ReactNode;
}) {
  const { t } = useTranslations();
  const actions = plan?.actions ?? null;
  const detached = (actions ?? []).filter(
    (action) => action.operation === "detach",
  );
  const changed = (actions ?? []).filter(
    (action) => action.operation !== "noop",
  );
  // An environment the sync creates or whose settings it changes (w9/095) is
  // counted apart from the resources.
  const environments = changed.filter(
    (action) => action.kind === "environment",
  ).length;
  const changes = actions
    ? changed.length - environments
    : (plan?.totalActions ?? 0);
  const listed = OPERATION_ORDER.flatMap((operation) =>
    (actions ?? [])
      .filter((action) => action.operation === operation)
      .map((action) => ({ action, operation })),
  );
  return (
    <>
      <div className="space-y-3 rounded-md border p-4">
        <p className="text-sm font-medium">
          {planHeadline(t, changes, environments)}
        </p>
        {promptIntro}
        {actions ? (
          <ul className="space-y-2">
            {listed.map(({ action, operation }) => (
              <PlanActionRow
                key={`${action.kind}:${action.name}:${action.sourcePath}`}
                action={action}
                operation={operation}
                prompts={renderActionPrompts?.(action)}
              />
            ))}
          </ul>
        ) : (
          <>
            <PlanGroup
              label={t("blueprints.previewServices")}
              names={(plan?.services ?? []).filter(Boolean)}
            />
            <PlanGroup
              label={t("blueprints.previewDatabases")}
              names={(plan?.databases ?? []).filter(Boolean)}
            />
            <PlanGroup
              label={t("blueprints.previewKeyValue")}
              names={(plan?.keyValue ?? []).filter(Boolean)}
            />
            <PlanGroup
              label={t("blueprints.previewEnvGroups")}
              names={(plan?.envGroups ?? []).filter(Boolean)}
            />
          </>
        )}
        {promptFooter}
        <BlueprintRegionsNote regions={plan?.regions} />
        {note}
      </div>
      {detached.length > 0 && (
        <Alert>
          <AlertTitle>{t("blueprints.detachPreviewTitle")}</AlertTitle>
          <AlertDescription>
            <p>{t("blueprints.detachWarning")}</p>
            <p>{t("blueprints.detachEstimateNote")}</p>
            <ul className="mt-2 space-y-1">
              {detached.map((resource) => (
                <li
                  key={`${resource.kind}:${resource.resourceId ?? resource.name}`}
                >
                  <span className="font-medium">
                    {quotedName(resource.name)}
                  </span>
                  {resource.resourceId && (
                    <>
                      {" "}
                      <code className="ml-1 break-all text-xs">
                        {resource.resourceId}
                      </code>
                    </>
                  )}
                </li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      )}
      <EstimatedPricingPanel pricing={pricing} />
    </>
  );
}
