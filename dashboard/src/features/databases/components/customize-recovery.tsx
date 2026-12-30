import { useState } from "react";
import { useQuery } from "@apollo/client/react";
import { Loader2 } from "lucide-react";
import { DatabaseRecoverySourceDocument } from "@/graphql/definitions";
import { Button } from "@/common/components/ui/button";
import {
  DialogDescription,
  DialogFooter,
  DialogForm,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { ComputePlanList } from "@/common/components/compute-plan-list";
import { PlanTierSlots } from "@/common/components/datastore-plan-preview";
import { PlanCatalogUnavailable } from "@/common/components/plan-catalog-unavailable";
import { ReadUnavailable } from "@/common/components/read-unavailable";
import { useCatalogRetry } from "@/common/hooks/use-catalog-retry";
import { useTranslations } from "@/common/hooks/use-translations";
import { useDatabaseInstanceTypes } from "@/features/databases/hooks/use-database-instance-types";
import { useEnvironments } from "@/features/environments/hooks/use-environments";
import { useProtectedPlacement } from "@/features/environments/hooks/use-protected-placement";
import { useProjects } from "@/features/projects/hooks/use-projects";
import { DatadogFields } from "@/features/databases/components/datadog-fields";
import { DEFAULT_DATADOG_SITE } from "@/features/databases/lib/datadog";
import type { RecoverInput } from "@/features/databases/hooks/use-recovery";

/** What Customize Recovery restores with; no environment keeps the source's. */
export type CustomRecoveryChoice = Required<Pick<RecoverInput, "plan">> &
  Pick<RecoverInput, "environmentId" | "datadogApiKey" | "datadogSite">;

interface Placement {
  projectId: string | null;
  environmentId: string | null;
}

const NO_PROJECT = "none";

/**
 * Render's Customize Recovery, the restore dialog's step after No to Copy
 * Existing Settings (render.com/docs/postgresql-backups, read 2026-12-01): a
 * compute plan and a project for the new database. Only bex-api's
 * `recoveryPlans` are offered, the source's plan and every higher tier,
 * because Render refuses "a lower tier plan than the original database"
 * (w6/m732). Both pickers start at the source's settings. bex-api places a
 * recovery sent without an environment in the source's, so No project is
 * offered only where the source has none. Render's recovery form also takes
 * its create form's Datadog API Key and Datadog Region (`NewDatabase-*.js`,
 * `isRecovery`; w6/m1098): a key is sent with the region, and an empty key
 * sends neither, so the copy takes the source's, as Copy Existing Settings
 * does.
 */
export function CustomizeRecovery({
  databaseId,
  recoveryPlans,
  recovering,
  onBack,
  onStart,
}: {
  databaseId: string;
  recoveryPlans: string[];
  recovering: boolean;
  onBack: () => void;
  onStart: (choice: CustomRecoveryChoice) => void;
}) {
  const { t } = useTranslations();
  const sourceQuery = useQuery(DatabaseRecoverySourceDocument, {
    variables: { id: databaseId },
  });
  const sourceRetry = useCatalogRetry(sourceQuery.refetch);
  const source = sourceQuery.data?.database ?? null;
  const catalog = useDatabaseInstanceTypes();
  const offered = catalog.instanceTypes.filter((type) =>
    recoveryPlans.includes(type.id),
  );

  const [chosenPlan, setChosenPlan] = useState<string | null>(null);
  const [chosenPlacement, setChosenPlacement] = useState<Placement | null>(
    null,
  );
  const sourcePlacement: Placement = {
    projectId: source?.projectId ?? null,
    environmentId: source?.environmentId ?? null,
  };
  const plan =
    chosenPlan ??
    (source?.plan && recoveryPlans.includes(source.plan)
      ? source.plan
      : (recoveryPlans[0] ?? null));
  const placement = chosenPlacement ?? sourcePlacement;
  const [datadogApiKey, setDatadogApiKey] = useState("");
  const [chosenSite, setDatadogSite] = useState<string | null>(null);
  const datadogSite = chosenSite ?? source?.datadogSite ?? DEFAULT_DATADOG_SITE;
  const keepsSourcePlacement =
    placement.projectId === sourcePlacement.projectId &&
    placement.environmentId === sourcePlacement.environmentId;
  const canStart =
    source != null &&
    plan != null &&
    offered.some((type) => type.id === plan) &&
    (placement.environmentId != null || keepsSourcePlacement) &&
    !recovering;

  const start = () => {
    if (!canStart || plan == null) return;
    onStart({
      plan,
      ...(keepsSourcePlacement || placement.environmentId == null
        ? {}
        : { environmentId: placement.environmentId }),
      ...(datadogApiKey.trim()
        ? { datadogApiKey: datadogApiKey.trim(), datadogSite }
        : {}),
    });
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle>{t("databases.recoveryCustomize")}</DialogTitle>
        <DialogDescription>
          {t("databases.recoveryCustomizeBody")}
        </DialogDescription>
      </DialogHeader>
      <DialogForm onSubmit={start}>
        <div className="min-w-0 space-y-4">
          <div className="space-y-2">
            <p className="text-sm font-medium">
              {t("databases.recoveryCustomizePlan")}
            </p>
            {catalog.loading && catalog.instanceTypes.length === 0 ? (
              <PlanTierSlots count={Math.max(recoveryPlans.length, 1)} />
            ) : offered.length === 0 ? (
              <PlanCatalogUnavailable
                onRetry={() => void catalog.retry()}
                retrying={catalog.retrying}
              />
            ) : (
              <ComputePlanList
                instanceTypes={offered}
                value={plan ?? ""}
                ariaLabel={t("databases.recoveryCustomizePlan")}
                onChange={setChosenPlan}
              />
            )}
          </div>
          {sourceQuery.error && !source ? (
            <ReadUnavailable
              message={t("databases.recoveryCustomizeSourceUnavailable")}
              onRetry={() => void sourceRetry.retry()}
              retrying={sourceRetry.retrying}
            />
          ) : (
            <RecoveryPlacementField
              placement={placement}
              offerNoProject={source != null && source.environmentId == null}
              disabled={source == null}
              onChange={setChosenPlacement}
            />
          )}
          <DatadogFields
            apiKey={datadogApiKey}
            site={datadogSite}
            onApiKeyChange={setDatadogApiKey}
            onSiteChange={setDatadogSite}
            keyHint={t("databases.datadogKeyHelp")}
            siteHint={t("databases.datadogSiteHelp")}
          />
          <p className="text-sm text-muted-foreground">
            {t("databases.datadogRecoveryHint")}
          </p>
          <p className="text-sm text-muted-foreground">
            {t("databases.recoveryAllowListCopied")}
          </p>
        </div>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onBack}>
            {t("databases.recoveryCustomizeBack")}
          </Button>
          <Button type="submit" disabled={!canStart}>
            {recovering ? <Loader2 className="animate-spin" /> : null}
            {t("databases.recoveryRestoreConfirm")}
          </Button>
        </DialogFooter>
      </DialogForm>
    </>
  );
}

/**
 * The new database's project and environment, Render's "project" choice.
 * A project scopes the environment list, and choosing another project asks
 * for one of its environments. A protected environment a confirmed non-Admin
 * cannot create in is listed disabled (w3/m281).
 */
function RecoveryPlacementField({
  placement,
  offerNoProject,
  disabled,
  onChange,
}: {
  placement: Placement;
  offerNoProject: boolean;
  disabled: boolean;
  onChange: (placement: Placement) => void;
}) {
  const { t } = useTranslations();
  const { projects } = useProjects({ poll: false });
  const { environments } = useEnvironments(placement.projectId, {
    poll: false,
  });
  const restriction = useProtectedPlacement();
  const projectListed = projects.some((p) => p.id === placement.projectId);
  const environmentListed = environments.some(
    (e) => e.id === placement.environmentId,
  );
  return (
    <div className="space-y-2">
      <p className="text-sm font-medium">{t("environments.assignmentTitle")}</p>
      <div className="grid gap-2 sm:grid-cols-2">
        <Select
          disabled={disabled}
          value={placement.projectId ?? (offerNoProject ? NO_PROJECT : "")}
          onValueChange={(value) =>
            onChange({
              projectId: value === NO_PROJECT ? null : value,
              environmentId: null,
            })
          }
        >
          <SelectTrigger
            aria-label={t("environments.assignmentProject")}
            className="w-full"
          >
            <SelectValue
              placeholder={t("databases.recoveryCustomizeProjectPick")}
            />
          </SelectTrigger>
          <SelectContent>
            {offerNoProject ? (
              <SelectItem value={NO_PROJECT}>
                {t("environments.assignmentProjectNone")}
              </SelectItem>
            ) : null}
            {projects.map((project) => (
              <SelectItem key={project.id} value={project.id}>
                {project.name}
              </SelectItem>
            ))}
            {placement.projectId && !projectListed ? (
              <SelectItem value={placement.projectId}>
                {t("environments.assignmentSelectedLoading")}
              </SelectItem>
            ) : null}
          </SelectContent>
        </Select>
        <Select
          disabled={disabled || placement.projectId == null}
          value={placement.environmentId ?? ""}
          onValueChange={(value) =>
            onChange({ projectId: placement.projectId, environmentId: value })
          }
        >
          <SelectTrigger
            aria-label={t("environments.assignmentEnvironment")}
            className="w-full"
          >
            <SelectValue
              placeholder={t("databases.recoveryCustomizeEnvironmentPick")}
            />
          </SelectTrigger>
          <SelectContent>
            {environments.map((environment) => {
              const restricted = restriction.restricts(environment);
              return (
                <SelectItem
                  key={environment.id}
                  value={environment.id}
                  disabled={restricted}
                >
                  {restricted
                    ? t("environments.protectedOptionAdminOnly", {
                        environment: environment.name,
                      })
                    : environment.name}
                </SelectItem>
              );
            })}
            {placement.environmentId && !environmentListed ? (
              <SelectItem value={placement.environmentId}>
                {t("environments.assignmentSelectedLoading")}
              </SelectItem>
            ) : null}
          </SelectContent>
        </Select>
      </div>
    </div>
  );
}
