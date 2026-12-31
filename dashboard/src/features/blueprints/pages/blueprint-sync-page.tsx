import { useState, type ComponentProps } from "react";
import { Link, Navigate } from "@tanstack/react-router";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
import { Label } from "@/common/components/ui/label";
import { ResourceLoadError } from "@/common/components/resource-load-error";
import { BlueprintSyncPageSkeleton } from "@/common/components/route-skeletons";
import { useOwnHistoryState } from "@/common/hooks/use-own-history-state";
import { useTranslations } from "@/common/hooks/use-translations";
import { isNotFoundError } from "@/common/lib/graphql-error";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { BlueprintErrorFile } from "@/features/blueprints/components/blueprint-error-file";
import { BlueprintRegionsNote } from "@/features/blueprints/components/blueprint-regions-note";
import { BlueprintSecretInput } from "@/features/blueprints/components/blueprint-secret-input";
import { BlueprintSyncCard } from "@/features/blueprints/components/blueprint-sync-card";
import { BlueprintSyncActions } from "@/features/blueprints/components/blueprint-sync-actions";
import { BlueprintWarnings } from "@/features/blueprints/components/blueprint-warnings";
import { useBuildSourcesList } from "@/features/build-sources/hooks/use-build-sources-list";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  resolveBuildSourceHref,
  syncBuildSourceName,
} from "../lib/sync-action-format";
import {
  changingSyncActions,
  syncActionError,
} from "@/features/blueprints/lib/sync-state";
import { useBlueprintSync } from "@/features/blueprints/hooks/use-blueprint-sync";
import { useBlueprintDetail } from "@/features/blueprints/lib/blueprint-detail";
import {
  manualEnvVarKey,
  manualEnvVarResource,
} from "@/features/blueprints/lib/manual-env-var";
import { handedOverNoChangesPlan } from "@/features/blueprints/lib/manual-sync";
import type {
  BlueprintManualEnvVar,
  BlueprintSyncDetailView,
} from "@/features/blueprints/types";

// One paginated lookup per sync, only for sources outside the Blueprint.
// A skipped query can still hold cached rows while the workspace switches.
function WorkspaceSourceActions(
  props: ComponentProps<typeof BlueprintSyncActions>,
) {
  const { blueprint } = useBlueprintDetail();
  const { currentWorkspaceId } = useWorkspace();
  const enabled =
    !!currentWorkspaceId && currentWorkspaceId === blueprint.ownerId;
  const { buildSources, error } = useBuildSourcesList({ enabled });
  const ids = new Map<string, string>();
  if (enabled && !error) {
    for (const source of buildSources) {
      if (source.ownerId === currentWorkspaceId)
        ids.set(source.name, source.id);
    }
  }
  return <BlueprintSyncActions {...props} workspaceSourceIds={ids} />;
}

/** The page's heading: Render's `Sync: <short id>`, `Sync` with no commit. */
function SyncHeading({ commitId }: { commitId: string }) {
  const { t } = useTranslations();
  return (
    <h2 className="text-lg leading-7 font-semibold tracking-tight">
      {commitId
        ? t("blueprints.syncPageTitle", { sha: commitId.slice(0, 7) })
        : t("blueprints.syncPageTitleNoCommit")}
    </h2>
  );
}

/**
 * Approve for a waiting plan, with a field per sync:false value it asks for. A
 * blank one leaves its variable unset, in Create Blueprint's words
 * (w8-routine/606).
 */
function ApproveSync({
  required,
  approving,
  error,
  onApprove,
}: {
  required: BlueprintManualEnvVar[];
  approving: boolean;
  error: string | null;
  onApprove: (values: Record<string, string>) => Promise<void>;
}) {
  const { t } = useTranslations();
  // bex-api approves a Blueprint under can_create, as it syncs one.
  const gate = useCapabilityGate("canCreate");
  const [values, setValues] = useState<Record<string, string>>({});
  const anyBlank = required.some((v) => !values[manualEnvVarKey(v)]);
  return (
    <div className="space-y-4 border-t pt-4">
      {required.length > 0 ? (
        <div className="space-y-3">
          <p className="text-sm">{t("blueprints.promptHint")}</p>
          {required.map((v, i) => {
            const key = manualEnvVarKey(v);
            const id = `manual-env-${i}`;
            const label = t("blueprints.plannedManualEnvVarLabel", {
              service: manualEnvVarResource(t, v),
              key: v.key,
            });
            return (
              <div key={key} className="space-y-1">
                <Label htmlFor={id} className="break-all">
                  {label}
                </Label>
                <BlueprintSecretInput
                  id={id}
                  fieldLabel={label}
                  value={values[key] ?? ""}
                  onChange={(value) =>
                    setValues((prev) => ({ ...prev, [key]: value }))
                  }
                />
              </div>
            );
          })}
          {anyBlank ? (
            <p className="text-sm text-amber-600 dark:text-amber-500">
              {t("blueprints.promptEmptyWarning")}
            </p>
          ) : null}
        </div>
      ) : null}
      <PermissionTooltip reason={gate.denied ? gate.reason : undefined}>
        <Button
          size="sm"
          disabled={gate.denied || approving}
          onClick={() => void onApprove(values)}
        >
          {t("blueprints.plannedApprove")}
        </Button>
      </PermissionTooltip>
      {error && !approving ? (
        <p role="alert" className="text-sm text-destructive">
          {error}
        </p>
      ) : null}
    </div>
  );
}

/**
 * What a sync did, in Render's order (docs/render-artifacts/blueprint-pages.md
 * § A sync's page): its heading and card, the card of its actions with, while
 * it waits, where the regions its file names run (w10/m1021) and Approve, then
 * its errors, then the warnings of its plan. The actions' card shows when the
 * sync planned changes or has no errors, so a failed plan shows its errors
 * alone.
 */
function BlueprintSyncDetail({
  sync,
  approve,
}: {
  sync: BlueprintSyncDetailView;
  approve: {
    approving: boolean;
    error: string | null;
    onApprove: (values: Record<string, string>) => Promise<void>;
  };
}) {
  const { t } = useTranslations();
  const { blueprint, linkId } = useBlueprintDetail();
  const changes = changingSyncActions(sync.actions);
  const Actions =
    sync.actionsRecorded &&
    changes.some(({ action }) => {
      const name = syncBuildSourceName(action);
      return name && !resolveBuildSourceHref(name, blueprint.resources);
    })
      ? WorkspaceSourceActions
      : BlueprintSyncActions;
  // The run can repeat the failed action's message as a general error.
  // Keep it by the action, and always preserve located file diagnostics.
  const shown = new Set(
    sync.actionsRecorded ? changes.map(syncActionError) : [],
  );
  const errors = sync.errors.filter(
    (e) => e.line || e.column || e.path || !shown.has(e.error),
  );
  const hasErrors = errors.length > 0;
  const showActions =
    changes.length > 0 || !hasErrors || sync.state === "created";
  return (
    <>
      <SyncHeading commitId={sync.commitId} />
      <BlueprintSyncCard
        sync={sync}
        repo={blueprint.repo}
        blueprintId={linkId}
        showDetails={false}
      />
      {showActions ? (
        <Card data-testid="blueprint-sync-actions">
          <CardContent className="space-y-4">
            <Actions
              state={sync.state}
              actions={sync.actions}
              actionsRecorded={sync.actionsRecorded}
              hasErrors={hasErrors}
              resources={blueprint.resources}
            />
            {sync.state === "created" ? (
              <>
                <BlueprintRegionsNote regions={sync.regions} />
                <ApproveSync
                  key={sync.id}
                  required={sync.requiredManualEnvVars}
                  {...approve}
                />
              </>
            ) : null}
          </CardContent>
        </Card>
      ) : null}
      {hasErrors ? (
        <Card data-testid="blueprint-sync-errors">
          <CardContent className="space-y-3">
            <p className="text-sm text-muted-foreground">
              {t("blueprints.syncErrorsIntro", { count: errors.length })}
            </p>
            <BlueprintErrorFile
              errors={errors}
              blueprint={blueprint}
              commitId={sync.commitId}
            />
          </CardContent>
        </Card>
      ) : null}
      <BlueprintWarnings warnings={sync.warnings} />
      {sync.note ? (
        <p className="whitespace-pre-line text-sm text-muted-foreground">
          {sync.note}
        </p>
      ) : null}
    </>
  );
}

/**
 * One sync's page, Render's `/blueprint/<id>/sync/<syncId>` (w3/m678): read
 * until the sync settles, so the page follows it to its end, with Approve
 * while it waits.
 */
export function BlueprintSyncPage({ syncId }: { syncId: string }) {
  const { t } = useTranslations();
  const { blueprint, linkId } = useBlueprintDetail();
  const { sync, loading, error, refetch, approving, approveError, approve } =
    useBlueprintSync(blueprint.id, syncId, blueprint.ownerId);

  if (sync) {
    return (
      <BlueprintSyncDetail
        sync={sync}
        approve={{ approving, error: approveError, onApprove: approve }}
      />
    );
  }
  if (loading) return <BlueprintSyncPageSkeleton />;
  if (error && !isNotFoundError(error)) {
    return <ResourceLoadError onRetry={refetch} />;
  }
  return (
    <>
      <SyncHeading commitId="" />
      <p className="text-sm text-muted-foreground">
        {t("blueprints.syncNotFound")}{" "}
        <Link
          to="/blueprints/$blueprintId/syncs"
          params={{ blueprintId: linkId }}
          className="underline underline-offset-2"
        >
          {t("blueprints.resourcesViewSyncs")}
        </Link>
      </p>
    </>
  );
}

/**
 * Render's `/blueprint/<id>/sync` with no id (w3/m678): the plan Manual sync
 * just made, handed over in the navigation's state, when it saved no sync (a
 * plan with no changes, which reads Resources already up to date); with none,
 * Syncs.
 */
export function BlueprintPlannedSyncPage() {
  const { linkId } = useBlueprintDetail();
  const state = useOwnHistoryState(`/blueprints/${linkId}/sync`);
  if (!state) return <BlueprintSyncPageSkeleton />;
  if (!handedOverNoChangesPlan(state)) {
    return (
      <Navigate
        to="/blueprints/$blueprintId/syncs"
        params={{ blueprintId: linkId }}
        replace
      />
    );
  }
  return (
    <>
      <SyncHeading commitId="" />
      <Card data-testid="blueprint-sync-actions">
        <CardContent>
          <BlueprintSyncActions
            state=""
            actions={[]}
            actionsRecorded
            hasErrors={false}
          />
        </CardContent>
      </Card>
      <BlueprintWarnings warnings={state.blueprintPlanWarnings} />
    </>
  );
}
