import { Plus } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
import { ReservedButton } from "@/common/components/reserved-skeleton";
import { ProjectEnvironmentSectionSkeleton } from "@/common/components/route-skeletons";
import { useTranslations } from "@/common/hooks/use-translations";
import { useEnvironments } from "@/features/environments/hooks/use-environments";
import { EnvironmentSection } from "@/features/environments/components/environment-section";
import type { ServiceView } from "@/features/services/types";
import type {
  PendingLifecycle,
  RunServiceAction,
} from "@/features/services/hooks/use-service-lifecycle";
import type { DatabaseView } from "@/features/databases/types";
import type { KeyValueView } from "@/features/keyvalue/types";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import { useSandboxGroups } from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import type {
  ProjectResourceCatalog,
  ProjectResourceFamily,
} from "@/features/projects/lib/resource-filter";
import { useCatalogRetry } from "@/common/hooks/use-catalog-retry";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { inEnvironment } from "@/features/environments/lib/link-id";

export interface EnvironmentsPanelProps {
  projectId: string;
  /** The project's name, which each section's ••• menu names. */
  projectName: string;
  services: ServiceView[];
  databases: DatabaseView[];
  keyValues: KeyValueView[];
  /**
   * How many services, Postgres and Key Value instances the project's read
   * named, which sizes the loading table before the environments answer.
   */
  resourceCount?: number;
  /** The single project read names these before the environments answer. */
  environmentIds?: readonly string[];
  /** Which of the service, database and key value lists have answered (w4/m227); the panel adds Env Groups. */
  catalog?: ProjectResourceCatalog;
  servicePending: PendingLifecycle | null;
  onRunServiceAction: RunServiceAction;
  /** The section Render's environment URL names, outlined while set. */
  focusedId?: string | null;
  /** Opens the new-environment dialog, from the Add environment card. */
  onAddEnvironment?: () => void;
  /** Why Add environment is unavailable to this caller, if it is. */
  addEnvironmentReason?: string;
}

/**
 * Every environment of a project, each as its own section in the project's
 * order, as Render's project page stacks them (w1/m682); a project with one
 * environment shows Render's Add environment card under it. Every project
 * resource is in one of its environments, as on Render (w1/m764), so the
 * sections are the whole page: a member a read ever returns outside them is
 * not drawn.
 */
export function EnvironmentsPanel({
  projectId,
  projectName,
  services,
  databases,
  keyValues,
  resourceCount,
  environmentIds,
  servicePending,
  onRunServiceAction,
  catalog,
  focusedId = null,
  onAddEnvironment = () => undefined,
  addEnvironmentReason,
}: EnvironmentsPanelProps) {
  const { t } = useTranslations();
  const { environments, loading, error } = useEnvironments(projectId);
  const {
    groups: envGroups,
    loading: envGroupsLoading,
    error: envGroupsError,
    refetch: refetchEnvGroups,
  } = useEnvGroups();
  // The environments' sandbox groups (w22/m603). Not a catalog family: a
  // bex-api without sandboxes refuses the query, and its groups are none, so
  // a section reads exactly as it does without them.
  const { groups: sandboxGroups } = useSandboxGroups();
  const base = catalog ?? NO_CATALOG;
  const { retry, retrying } = useCatalogRetry(() =>
    Promise.all([base.retry(), envGroupsError ? refetchEnvGroups() : null]),
  );
  const pendingFamilies: ProjectResourceFamily[] = envGroupsLoading
    ? [...base.pending, "envgroups"]
    : base.pending;
  const failedFamilies: ProjectResourceFamily[] = envGroupsError
    ? [...base.failed, "envgroups"]
    : base.failed;
  const unread = {
    pending: pendingFamilies,
    failed: failedFamilies,
    onRetry: () => void retry(),
    retrying,
  };

  // The only environment's shape (w1/249): its section, then the Add
  // environment card, so neither the card nor what follows it moves.
  if (loading) {
    const assignedGroups = sandboxGroups.filter((group) => group.environmentId);
    // For an older or partial read without environment ids, an assigned group
    // could belong here. Only reserve an empty card when membership is known.
    const sandboxRows = environmentIds
      ? assignedGroups.filter((group) =>
          environmentIds.some((id) => inEnvironment(group.environmentId, id)),
        ).length
      : assignedGroups.length === 0
        ? 0
        : undefined;
    const rows =
      resourceCount === undefined ||
      (resourceCount === 0 &&
        (sandboxRows === undefined || environmentIds?.length === 0))
        ? undefined
        : resourceCount + (sandboxRows ?? 0);
    return (
      <div className="space-y-16">
        <ProjectEnvironmentSectionSkeleton
          rows={rows}
          offerMove={
            services.length +
              databases.length +
              keyValues.length +
              sandboxGroups.length >
            0
          }
        />
        <AddEnvironmentCardSkeleton />
      </div>
    );
  }
  if (error && environments.length === 0) {
    return (
      <p className="text-sm text-muted-foreground">
        {t("environments.errorBody")}
      </p>
    );
  }

  return (
    <div className="space-y-16">
      {/* A failed refresh over data already shown (errorPolicy "all" keeps it)
          reads inline: replacing the sections would unmount their open
          dialogs and drafts, the same loss a poll skeleton caused (w1/m153). */}
      {error && environments.length > 0 ? (
        <p role="alert" className="text-sm text-muted-foreground">
          {t("environments.refreshErrorBody")}
        </p>
      ) : null}
      {environments.length === 0 ? (
        <Card>
          <CardContent className="py-6 text-center text-sm text-muted-foreground">
            {t("environments.emptyBody")}
          </CardContent>
        </Card>
      ) : null}
      {environments.map((environment) => (
        <EnvironmentSection
          key={environment.id}
          environment={environment}
          projectName={projectName}
          services={services}
          databases={databases}
          keyValues={keyValues}
          servicePending={servicePending}
          onRunServiceAction={onRunServiceAction}
          envGroups={envGroups}
          sandboxGroups={sandboxGroups}
          unread={unread}
          focused={inEnvironment(focusedId, environment.id)}
        />
      ))}
      {environments.length <= 1 ? (
        <AddEnvironmentCard
          onClick={onAddEnvironment}
          reason={addEnvironmentReason}
        />
      ) : null}
    </div>
  );
}

/**
 * Render's card under a project's only environment: a wide dashed button
 * that opens the new-environment dialog.
 */
function AddEnvironmentCard({
  onClick,
  reason,
}: {
  onClick: () => void;
  reason?: string;
}) {
  const { t } = useTranslations();
  return (
    <PermissionTooltip reason={reason}>
      <Button
        variant="outline"
        className={ADD_ENVIRONMENT_CARD_CLASS}
        disabled={reason !== undefined}
        onClick={onClick}
      >
        <Plus aria-hidden="true" />
        {t("projects.addEnvironment")}
      </Button>
    </PermissionTooltip>
  );
}

function AddEnvironmentCardSkeleton() {
  const { t } = useTranslations();
  return (
    <div className="grid" data-skeleton-item="add-environment-card">
      <ReservedButton variant="outline" className={ADD_ENVIRONMENT_CARD_CLASS}>
        <Plus aria-hidden="true" />
        {t("projects.addEnvironment")}
      </ReservedButton>
    </div>
  );
}

const ADD_ENVIRONMENT_CARD_CLASS = "h-auto w-full border-dashed py-16";

const NO_CATALOG: ProjectResourceCatalog = {
  pending: [],
  failed: [],
  retry: async () => undefined,
};
