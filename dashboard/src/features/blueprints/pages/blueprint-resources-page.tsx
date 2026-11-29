import { useMemo } from "react";
import { useApolloClient } from "@apollo/client/react";
import { Loader2 } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { GithubIcon } from "@/common/components/github-icon";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
import { ResourceLoadError } from "@/common/components/resource-load-error";
import {
  BlueprintBuildSourcesFrame,
  BlueprintEnvGroupsFrame,
  BlueprintResourcesFrame,
  BlueprintResourceTableFrame,
} from "@/common/components/route-skeletons";
import { useBlueprintDetail } from "@/features/blueprints/lib/blueprint-detail";
import {
  blueprintResourceTables,
  blueprintResourcesShape,
  isBlueprintServiceType,
  type BlueprintResourceTables,
} from "@/features/blueprints/lib/resource-tables";
import { BlueprintErrorFile } from "@/features/blueprints/components/blueprint-error-file";
import { BlueprintBuildSourcesTable } from "@/features/blueprints/components/blueprint-build-sources-table";
import { groupBuildSources } from "@/features/blueprints/lib/build-source-groups";
import { useBlueprintSyncs } from "@/features/blueprints/hooks/use-blueprint-syncs";
import { useBlueprintSync } from "@/features/blueprints/hooks/use-blueprint-sync";
import type {
  BlueprintResource,
  BlueprintValidationError,
} from "@/features/blueprints/types";
import { ResourceTable } from "@/features/projects/components/resource-table";
import { BulkResourceToolbar } from "@/features/projects/components/bulk-resource-toolbar";
import { useResourceSelection } from "@/features/projects/hooks/use-resource-selection";
import { useProjects } from "@/features/projects/hooks/use-projects";
import {
  toDatabaseRow,
  toKeyValueRow,
  toServiceRow,
} from "@/features/projects/hooks/use-grouped-resources";
import { MoveDisabledContext } from "@/features/projects/lib/move-disabled";
import type { ResourceRow } from "@/features/projects/types";
import { useServices } from "@/features/services/hooks/use-services";
import { useServiceLifecycle } from "@/features/services/hooks/use-service-lifecycle";
import { repoBrowseUrl } from "@/features/services/lib/repo";
import { useConnectGitAccount } from "@/features/git/hooks/use-connect-git";
import { useDatabases } from "@/features/databases/hooks/use-databases";
import { useKeyValues } from "@/features/keyvalue/hooks/use-key-values";
import { useBuildSourcesList } from "@/features/build-sources/hooks/use-build-sources-list";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import { useEnvGroupScopeIndex } from "@/features/env-groups/hooks/use-env-group-scope-index";
import { EnvGroupsTable } from "@/features/env-groups/components/env-groups-table";

/**
 * A Blueprint's Resources page, Render's bare `/blueprint/<id>` and
 * `/resources` (w3/m677), drawn as Render's is (w3/m680): its services,
 * Postgres and Key Value in the Overview's resource table, with each row's
 * menu and the selection toolbar, neither offering Move; its build sources in
 * the Build Sources table; its environment groups in the Environment Groups
 * table; each table only when it has rows. A Blueprint managing nothing reads
 * Render's "No resources managed by this Blueprint", and one whose newest
 * sync failed on its file lists the file's problems instead, as Render's page
 * does while its file does not validate.
 */
export function BlueprintResourcesPage() {
  const { blueprint } = useBlueprintDetail();
  const tables = useMemo(
    () => blueprintResourceTables(blueprint.resources),
    [blueprint.resources],
  );
  const { syncs, loading } = useBlueprintSyncs(blueprint.id);
  const newest = syncs.at(0);

  if (loading && !newest) {
    return <BlueprintResourcesFrame shape={blueprintResourcesShape(tables)} />;
  }
  if (newest?.state === "error") {
    if (isRepoInaccessibleReason(newest.failureReason)) {
      return <BlueprintRepoInaccessible repo={blueprint.repo} />;
    }
    return (
      <FailedSyncResources
        blueprintId={blueprint.id}
        repo={blueprint.repo}
        syncId={newest.id}
        tables={tables}
      />
    );
  }
  return <BlueprintResourceTables tables={tables} />;
}

/**
 * The page while the newest sync is a failed one: Render's inaccessible-repo
 * notice when the repository could not be reached, that sync's errors under
 * Render's sentence when they are the file's (located at a line or a field),
 * else the tables, as a sync that failed after planning (a deploy, a busy
 * Blueprint) leaves the file valid.
 */
function FailedSyncResources({
  blueprintId,
  repo,
  syncId,
  tables,
}: {
  blueprintId: string;
  repo: string;
  syncId: string;
  tables: BlueprintResourceTables;
}) {
  const { sync, loading } = useBlueprintSync(blueprintId, syncId);
  if (!sync && loading) {
    return <BlueprintResourcesFrame shape={blueprintResourcesShape(tables)} />;
  }
  if (isRepoInaccessibleReason(sync?.failureReason)) {
    return <BlueprintRepoInaccessible repo={repo} />;
  }
  const errors = sync?.errors ?? [];
  if (errors.some(isFileError))
    return (
      <BlueprintFileProblems errors={errors} commitId={sync?.commitId ?? ""} />
    );
  return <BlueprintResourceTables tables={tables} />;
}

/**
 * Whether a sync's machine-readable fetch failure code means the repository is
 * gone or unreadable (w3/143), matching Render's `AN` notice on Resources.
 */
function isRepoInaccessibleReason(
  reason: string | null | undefined,
): boolean {
  return (
    reason === "repo_not_found_or_no_access" || reason === "access_denied"
  );
}

/**
 * Render's `AN` notice when a Blueprint's repository cannot be accessed
 * (w3/143): heading, linked repository URL, explanation and bex's GitHub
 * connect control, in place of the resource tables.
 */
function BlueprintRepoInaccessible({ repo }: { repo: string }) {
  const { t } = useTranslations();
  const { connect, busy } = useConnectGitAccount({ newTab: true });
  const href = repoBrowseUrl(repo, null);
  return (
    <Card data-testid="blueprint-repo-inaccessible">
      <CardContent className="space-y-3 text-sm">
        <p className="font-medium text-destructive">
          {t("blueprints.resourcesRepoInaccessibleHeading")}
        </p>
        {repo ? (
          <p className="break-all">
            {href ? (
              <a
                href={href}
                target="_blank"
                rel="noreferrer"
                className="underline decoration-muted-foreground/60 underline-offset-2 hover:decoration-foreground"
              >
                {repo}
              </a>
            ) : (
              repo
            )}
          </p>
        ) : null}
        <p className="text-muted-foreground">
          {t("blueprints.resourcesRepoInaccessibleBody")}
        </p>
        <div>
          <Button
            type="button"
            variant="outline"
            disabled={busy}
            onClick={() => void connect()}
          >
            {busy ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <GithubIcon className="size-4" />
            )}
            {t("git.connectButton")}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}

/** An error the Blueprint file has: one bex-api placed at a line or a field. */
function isFileError(error: BlueprintValidationError): boolean {
  return error.line > 0 || error.path !== "";
}

/**
 * Render's "There was a problem syncing with your Blueprint file:" ("were a
 * few problems" for several) over each located error and the Blueprint file
 * with erroring lines marked (w3/m680, w3/m719).
 */
function BlueprintFileProblems({
  errors,
  commitId,
}: {
  errors: BlueprintValidationError[];
  commitId: string;
}) {
  const { t } = useTranslations();
  const { blueprint } = useBlueprintDetail();
  return (
    <Card data-testid="blueprint-file-problems">
      <CardContent className="space-y-3 text-sm">
        <p className="text-muted-foreground">
          {t("blueprints.resourcesFileProblems", { count: errors.length })}
        </p>
        <BlueprintErrorFile
          errors={errors}
          blueprint={blueprint}
          commitId={commitId}
        />
      </CardContent>
    </Card>
  );
}

/** The page's tables, each only when it has rows, or Render's empty card. */
function BlueprintResourceTables({
  tables,
}: {
  tables: BlueprintResourceTables;
}) {
  const { t } = useTranslations();
  if (
    tables.resources.length === 0 &&
    tables.buildSources.length === 0 &&
    tables.envGroups.length === 0
  ) {
    return (
      <Card data-testid="blueprint-resources-empty">
        <CardContent className="text-sm text-muted-foreground">
          {t("blueprints.resourcesEmpty")}
        </CardContent>
      </Card>
    );
  }
  return (
    // Render's disableMove: a Blueprint's resources are not moved from here.
    <MoveDisabledContext.Provider value>
      <div className="space-y-8">
        {tables.resources.length > 0 ? (
          <BlueprintServicesTable resources={tables.resources} />
        ) : null}
        {tables.buildSources.length > 0 ? (
          <BlueprintBuildSources resources={tables.buildSources} />
        ) : null}
        {tables.envGroups.length > 0 ? (
          <BlueprintEnvGroups resources={tables.envGroups} />
        ) : null}
      </div>
    </MoveDisabledContext.Provider>
  );
}

/** The ids of `resources`, which pick a Blueprint's rows out of a list. */
function idsOf(resources: readonly BlueprintResource[]): Set<string> {
  return new Set(resources.map((resource) => resource.id));
}

/**
 * The Blueprint's services, Postgres and Key Value, in the file's order, in
 * the resource table the Overview uses (`projectMetadata`: status, runtime,
 * region, updated), read from the workspace's own lists so each row is the
 * Overview's, with its live status and menu. A resource a list lacks is gone
 * since the Blueprint was read, and is left out.
 */
function BlueprintServicesTable({
  resources,
}: {
  resources: BlueprintResource[];
}) {
  const client = useApolloClient();
  const services = useServices();
  const databases = useDatabases();
  const keyValues = useKeyValues();
  const { pending, run } = useServiceLifecycle({
    refetch: services.refetch,
  });
  const reads = [
    resources.some((r) => isBlueprintServiceType(r.type)) && services,
    resources.some((r) => r.type === "postgres") && databases,
    resources.some((r) => r.type === "key_value") && keyValues,
  ].filter((read) => read !== false);

  const rows = useMemo((): ResourceRow[] => {
    const byId = new Map<string, ResourceRow>([
      ...services.services.map((s) => [s.id, toServiceRow(s)] as const),
      ...databases.databases.map((d) => [d.id, toDatabaseRow(d)] as const),
      ...keyValues.keyValues.map((k) => [k.id, toKeyValueRow(k)] as const),
    ]);
    return resources.flatMap((resource) => byId.get(resource.id) ?? []);
  }, [resources, services.services, databases.databases, keyValues.keyValues]);
  const selection = useResourceSelection(rows);

  const unread = reads.find((read) => read.error && !read.loading);
  if (reads.some((read) => read.loading) && rows.length < resources.length) {
    return <BlueprintResourceTableFrame rows={resources.length} />;
  }
  if (unread && rows.length < resources.length) {
    return <ResourceLoadError onRetry={() => void unread.refetch()} />;
  }
  if (rows.length === 0) return null;

  // A deleted datastore leaves the Blueprint's resources too.
  const deleted = (refetch: () => Promise<unknown>) => () => {
    void refetch();
    void client.refetchQueries({ include: ["Blueprint"] });
  };
  return (
    <div className="space-y-3">
      <BulkResourceToolbar selection={selection} />
      <ResourceTable
        rows={rows}
        projectMetadata
        servicePending={pending}
        onRunServiceAction={run}
        onDatabaseDeleted={deleted(databases.refetch)}
        onKeyValueDeleted={deleted(keyValues.refetch)}
        selectedKeys={selection.selected}
        onSelectedKeysChange={selection.setSelected}
      />
    </div>
  );
}

/** The Blueprint's build sources in Render's Build Sources table. */
function BlueprintBuildSources({
  resources,
}: {
  resources: BlueprintResource[];
}) {
  const { buildSources, loading, error, refetch } = useBuildSourcesList();
  const { projects } = useProjects({ poll: false });
  const groups = useMemo(() => {
    const ids = idsOf(resources);
    const names = new Map(projects.map((p) => [p.id, p.name]));
    return groupBuildSources(
      buildSources.filter((source) => ids.has(source.id)),
      (projectId) => names.get(projectId),
    );
  }, [resources, buildSources, projects]);

  if (buildSources.length === 0 && loading) {
    return <BlueprintBuildSourcesFrame rows={resources.length} />;
  }
  if (buildSources.length === 0 && error) {
    return <ResourceLoadError onRetry={() => void refetch()} />;
  }
  if (groups.length === 0) return null;
  return <BlueprintBuildSourcesTable groups={groups} />;
}

/** The Blueprint's environment groups in Render's Env Groups table. */
function BlueprintEnvGroups({ resources }: { resources: BlueprintResource[] }) {
  const { groups, loading, error, refetch } = useEnvGroups();
  const scope = useEnvGroupScopeIndex();
  const managed = useMemo(() => {
    const ids = idsOf(resources);
    return groups.filter((group) => ids.has(group.id));
  }, [resources, groups]);

  if (groups.length === 0 && loading) {
    return <BlueprintEnvGroupsFrame rows={resources.length} />;
  }
  if (groups.length === 0 && error) {
    return <ResourceLoadError onRetry={() => void refetch()} />;
  }
  if (managed.length === 0) return null;
  return <EnvGroupsTable groups={managed} scope={scope} />;
}
