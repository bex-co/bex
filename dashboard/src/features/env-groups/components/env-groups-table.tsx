import { useEffect, useMemo, useRef } from "react";
import { Link } from "@tanstack/react-router";
import { LocalDateTime } from "@/common/components/local-time";
import {
  Table,
  TableBody,
  TableCell,
  TableRow,
} from "@/common/components/ui/table";
import { useTranslations } from "@/common/hooks/use-translations";
import { EnvGroupCount } from "@/features/env-groups/components/env-group-count";
import { EnvGroupsTableHeader } from "@/features/env-groups/components/env-groups-table-header";
import { envGroupCount } from "@/features/env-groups/lib/contents-hidden";
import { environmentNameIn } from "@/features/env-groups/lib/scope";
import type { EnvGroupView } from "@/features/env-groups/types";
import {
  DEFAULT_ENV_GROUP_SORT,
  ENV_GROUP_SORT_KEYS,
  ENV_GROUP_SORT_STORAGE_KEY,
  sortEnvGroupRows,
  usePersistedSort,
} from "@/features/projects/lib/resource-sort";

/**
 * Environment Groups in Render's sortable Env Groups table (`JI`, w3/m721):
 * the name over its id and linked-service count, its Environment, conditional
 * variable and secret file counts (each omitted when no listed group has any),
 * and when it last changed. The Environment Groups list and a Blueprint's
 * Resources page (w3/m680), where Render draws the same table, share it; the
 * list puts it in a border.
 */
export function EnvGroupsTable({
  groups,
  scope,
  activeIndex,
}: {
  groups: readonly EnvGroupView[];
  /** The workspace's environments and projects, which name each scope. */
  scope: Parameters<typeof environmentNameIn>[0];
  /** Keyboard-highlighted row index from the list search input (w35/m1086). */
  activeIndex?: number;
}) {
  const { t } = useTranslations();
  const activeRowRef = useRef<HTMLTableRowElement | null>(null);
  const [sort, toggleSort] = usePersistedSort(
    ENV_GROUP_SORT_STORAGE_KEY,
    ENV_GROUP_SORT_KEYS,
    DEFAULT_ENV_GROUP_SORT,
  );

  useEffect(() => {
    if (activeIndex === undefined) return;
    activeRowRef.current?.scrollIntoView?.({
      behavior: "auto",
      block: "nearest",
    });
  }, [activeIndex]);
  const showEnvVars = groups.some((group) => group.envVarKeys.length > 0);
  const showSecretFiles = groups.some(
    (group) => group.secretFileNames.length > 0,
  );
  const effectiveSort =
    (sort.key === "varKeys" && !showEnvVars) ||
    (sort.key === "fileKeys" && !showSecretFiles)
      ? DEFAULT_ENV_GROUP_SORT
      : sort;

  const sortedEntries = useMemo(() => {
    const entries = groups.map((group) => ({
      id: group.id,
      name: group.name,
      envVarCount: envGroupCount(group, "envVarKeys"),
      secretFileCount: envGroupCount(group, "secretFileNames"),
      updatedAt: group.updatedAt,
      // Sort workspace-scoped groups as null (last), matching Render's kxe.
      environmentLabel: group.environmentId
        ? (environmentNameIn(scope, group.environmentId) ??
          t("envGroups.unknownEnvironment", { id: group.environmentId }))
        : null,
      displayEnvironment: group.environmentId
        ? (environmentNameIn(scope, group.environmentId) ??
          t("envGroups.unknownEnvironment", { id: group.environmentId }))
        : t("envGroups.workspaceScope"),
      group,
    }));
    return sortEnvGroupRows(entries, effectiveSort);
  }, [groups, scope, effectiveSort, t]);

  return (
    <Table>
      <EnvGroupsTableHeader
        showEnvVars={showEnvVars}
        showSecretFiles={showSecretFiles}
        sort={effectiveSort}
        onSort={toggleSort}
      />
      <TableBody>
        {sortedEntries.map(({ group, displayEnvironment }, index) => {
          const isActive = activeIndex === index;
          return (
            <TableRow
              key={group.id}
              ref={isActive ? activeRowRef : undefined}
              data-state={isActive ? "selected" : undefined}
              aria-selected={activeIndex !== undefined ? isActive : undefined}
            >
              <TableCell className="min-w-48">
                <Link
                  to="/env-groups/$groupId"
                  params={{ groupId: group.id }}
                  className="font-medium hover:underline"
                >
                  {group.name}
                </Link>
                <p className="whitespace-nowrap font-mono text-xs text-muted-foreground">
                  {group.id} ·{" "}
                  {t("envGroups.serviceCount", {
                    count: group.serviceLinks.length,
                  })}
                </p>
              </TableCell>
              {/* One line, as the column's label: the table scrolls on a
                  phone rather than wrapping a row taller (w3/m680). */}
              <TableCell className="min-w-40 whitespace-nowrap">
                {displayEnvironment}
              </TableCell>
              {showEnvVars ? (
                <TableCell className="text-right tabular-nums">
                  <EnvGroupCount group={group} of="envVarKeys" />
                </TableCell>
              ) : null}
              {showSecretFiles ? (
                <TableCell className="text-right tabular-nums">
                  <EnvGroupCount group={group} of="secretFileNames" />
                </TableCell>
              ) : null}
              <TableCell className="whitespace-nowrap text-right text-muted-foreground">
                <LocalDateTime value={group.updatedAt} />
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}
