import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { Layers, Search } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Input } from "@/common/components/ui/input";
import { NoEnvGroupsLine } from "@/features/environments/components/environment-settings-layout";
import { EnvGroupsTableSkeleton } from "@/features/environments/components/environment-settings-skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { NoMatchingResources } from "@/features/environments/components/no-matching-resources";
import { ResourceTable } from "@/features/projects/components/resource-table";
import { toEnvGroupRow } from "@/features/projects/hooks/use-grouped-resources";
import { matchesResourceQuery } from "@/features/projects/lib/resource-filter";
import { environmentCreateLink } from "@/features/environments/lib/environment-create-links";
import type { RunServiceAction } from "@/features/services/hooks/use-service-lifecycle";

const noop = () => undefined;
/** An env groups table runs no service action; the table still takes one. */
const noServiceAction: RunServiceAction = async () => ({ status: "error" });

/**
 * Render's Environment Groups card (w1/m683): the environment's env groups in
 * a searchable table (Render's Env Groups columns without Environment), and
 * New Env Group, which opens Render's New Environment Group page in this
 * environment (w1/m684). A role that cannot create here sees New Env Group
 * disabled with the reason.
 */
export function EnvironmentEnvGroupsCard({
  environment,
  createReason,
}: {
  environment: EnvironmentView;
  createReason?: string;
}) {
  const { t } = useTranslations();
  const { groups, loading, error } = useEnvGroups({ poll: false });
  const [query, setQuery] = useState("");

  const rows = useMemo(() => {
    const members = new Set(environment.envGroupIds);
    return groups.filter((group) => members.has(group.id)).map(toEnvGroupRow);
  }, [groups, environment.envGroupIds]);
  const visible = rows.filter((row) => matchesResourceQuery(row, query));
  const pending =
    loading && rows.length === 0 && environment.envGroupIds.length > 0;

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("environments.envGroupsCardTitle")}</CardTitle>
        <CardAction>
          <PermissionTooltip reason={createReason}>
            {createReason !== undefined ? (
              <Button variant="outline" size="sm" disabled>
                <Layers />
                {t("environments.envGroupsNew")}
              </Button>
            ) : (
              <Button asChild variant="outline" size="sm">
                <Link
                  {...environmentCreateLink("env-group", {
                    projectId: environment.projectId,
                    environmentId: environment.id,
                  })}
                >
                  <Layers />
                  {t("environments.envGroupsNew")}
                </Link>
              </Button>
            )}
          </PermissionTooltip>
        </CardAction>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="relative">
          <Search
            aria-hidden="true"
            className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
          />
          <Input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={t("environments.envGroupsSearch")}
            aria-label={t("environments.envGroupsSearch")}
            className="pl-9"
          />
        </div>
        {pending ? (
          <EnvGroupsTableSkeleton rows={environment.envGroupIds.length} />
        ) : error && rows.length === 0 && environment.envGroupIds.length > 0 ? (
          <p className="text-sm text-destructive">
            {t("environments.resourcesUnavailable")}
          </p>
        ) : rows.length === 0 ? (
          <NoEnvGroupsLine>{t("environments.envGroupsNone")}</NoEnvGroupsLine>
        ) : visible.length > 0 ? (
          <ResourceTable
            rows={visible}
            envGroupColumns
            servicePending={null}
            onRunServiceAction={noServiceAction}
            onDatabaseDeleted={noop}
            onKeyValueDeleted={noop}
          />
        ) : (
          <NoMatchingResources />
        )}
      </CardContent>
    </Card>
  );
}
