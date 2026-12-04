import { Plus } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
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

  if (loading) return <ProjectEnvironmentSectionSkeleton />;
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
          allEnvironments={environments}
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
        className="h-auto w-full border-dashed py-16"
        disabled={reason !== undefined}
        onClick={onClick}
      >
        <Plus aria-hidden="true" />
        {t("projects.addEnvironment")}
      </Button>
    </PermissionTooltip>
  );
}

const NO_CATALOG: ProjectResourceCatalog = {
  pending: [],
  failed: [],
  retry: async () => undefined,
};
