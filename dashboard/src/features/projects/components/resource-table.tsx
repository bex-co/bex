import { shownName } from "@/common/lib/utils/shown-name";
import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import { Layers } from "lucide-react";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table.tsx";
import { Badge } from "@/common/components/ui/badge.tsx";
import { Checkbox } from "@/common/components/ui/checkbox";
import { Skeleton } from "@/common/components/ui/skeleton.tsx";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";
import { dataCenterLabel } from "@/common/lib/data-center";
import { RelativeAge } from "@/common/components/relative-time";
import { canonicalBlueprintLinkId } from "@/features/blueprints/lib/link-id";
import { ServiceStatusBadge } from "@/features/services/components/service-status-badge";
import { ServiceRowActions } from "@/features/services/components/service-row-actions";
import { DatabaseStatusBadge } from "@/features/databases/components/database-status-badge";
import { DatabaseExpiryHint } from "@/features/databases/components/database-expiry";
import { DatabaseRowActions } from "@/features/databases/components/database-row-actions";
import { KeyValueStatusBadge } from "@/features/keyvalue/components/key-value-status-badge";
import { SandboxGroupStatusBadge } from "@/features/sandbox-groups/components/sandbox-group-status-badge";
import { KeyValueRowActions } from "@/features/keyvalue/components/key-value-row-actions";
import { ResourceColumnHeads } from "@/features/projects/components/resource-column-heads";
import { ResourceLink } from "@/features/projects/components/resource-link";
import { ResourceTypeIcon } from "@/features/projects/components/resource-type-icon";
import { SortableTableHead } from "@/features/projects/components/sortable-table-head";
import {
  DEFAULT_ENV_GROUP_SORT,
  DEFAULT_RESOURCE_SORT,
  ENV_GROUP_SORT_KEYS,
  ENV_GROUP_SORT_STORAGE_KEY,
  RESOURCE_SORT_KEYS,
  RESOURCE_SORT_STORAGE_KEY,
  resourceTypeLabelKey,
  sortEnvGroupRows,
  sortResourceRows,
  usePersistedSort,
} from "@/features/projects/lib/resource-sort";
import {
  resourceSelectionKey,
  type ResourceRow,
} from "@/features/projects/types";
import type {
  PendingLifecycle,
  RunServiceAction,
} from "@/features/services/hooks/use-service-lifecycle";
import { EnvGroupCount } from "@/features/env-groups/components/env-group-count";
import { envGroupCount } from "@/features/env-groups/lib/contents-hidden";

export interface ResourceTableProps {
  rows: ResourceRow[];
  loading?: boolean;
  servicePending: PendingLifecycle | null;
  onRunServiceAction: RunServiceAction;
  /**
   * An environment section's env groups table (w1/m682, w3/m721): Render's Env
   * Groups list columns without its Environment column — Env Group Name,
   * conditional Env Vars / Secret Files counts, and Updated. Every row is an
   * env group, and, as on Render, none is selectable (w1/177).
   */
  envGroupColumns?: boolean;
  /** Supplying both selection props enables accessible row/select-visible-all
   *  checkboxes, except in the env groups table. */
  selectedKeys?: ReadonlySet<string>;
  onSelectedKeysChange?: (keys: Set<string>) => void;
}

const NAME_LINK = "block max-w-40 truncate hover:underline sm:max-w-56";

/**
 * Render-shaped mixed-resource table (`ServicesTable`, `eL`) shared across
 * Overview, project environments, and Blueprint Resources (w3/m721), plus an
 * environment's sortable env groups table (`JI`) when `envGroupColumns` is set.
 */
export function ResourceTable({
  rows,
  loading,
  servicePending,
  onRunServiceAction,
  envGroupColumns = false,
  selectedKeys,
  onSelectedKeysChange,
}: ResourceTableProps) {
  const { t } = useTranslations();
  const [resourceSort, toggleResourceSort] = usePersistedSort(
    RESOURCE_SORT_STORAGE_KEY,
    RESOURCE_SORT_KEYS,
    DEFAULT_RESOURCE_SORT,
  );
  const [envGroupSort, toggleEnvGroupSort] = usePersistedSort(
    ENV_GROUP_SORT_STORAGE_KEY,
    ENV_GROUP_SORT_KEYS,
    DEFAULT_ENV_GROUP_SORT,
  );

  const showEnvVars =
    envGroupColumns &&
    rows.some((row) => (row.envGroup?.envVarKeys.length ?? 0) > 0);
  const showSecretFiles =
    envGroupColumns &&
    rows.some((row) => (row.envGroup?.secretFileNames.length ?? 0) > 0);

  const sortedRows = useMemo(() => {
    if (envGroupColumns) {
      const effectiveSort =
        envGroupSort.key === "environment" ||
        (envGroupSort.key === "varKeys" && !showEnvVars) ||
        (envGroupSort.key === "fileKeys" && !showSecretFiles)
          ? DEFAULT_ENV_GROUP_SORT
          : envGroupSort;
      return sortEnvGroupRows(
        rows.map((row) => ({
          id: row.id,
          name: row.name,
          envVarCount: row.envGroup
            ? envGroupCount(row.envGroup, "envVarKeys")
            : 0,
          secretFileCount: row.envGroup
            ? envGroupCount(row.envGroup, "secretFileNames")
            : 0,
          updatedAt: row.updatedAt,
          environmentLabel: null,
          row,
        })),
        effectiveSort,
      ).map((entry) => entry.row);
    }
    return sortResourceRows(
      rows,
      resourceSort,
      (row) => t(resourceTypeLabelKey(row)),
      (dataCenter) => dataCenterLabel(dataCenter, t),
    );
  }, [
    envGroupColumns,
    envGroupSort,
    resourceSort,
    rows,
    showEnvVars,
    showSecretFiles,
    t,
  ]);

  const selectable =
    !envGroupColumns && selectedKeys != null && onSelectedKeysChange != null;
  const visibleKeys = sortedRows.map(resourceSelectionKey);
  const selectedVisibleCount = selectable
    ? visibleKeys.filter((key) => selectedKeys.has(key)).length
    : 0;
  const allVisibleSelected =
    sortedRows.length > 0 && selectedVisibleCount === sortedRows.length;
  const someVisibleSelected = selectedVisibleCount > 0 && !allVisibleSelected;

  function selectVisible(checked: boolean) {
    if (!selectable) return;
    const next = new Set(selectedKeys);
    for (const key of visibleKeys) {
      if (checked) next.add(key);
      else next.delete(key);
    }
    onSelectedKeysChange(next);
  }

  return (
    <Table>
      <TableHeader>
        <TableRow>
          {selectable ? (
            <TableHead className="w-10">
              <Checkbox
                aria-label={t("projects.selectAllVisible")}
                checked={
                  someVisibleSelected ? "indeterminate" : allVisibleSelected
                }
                disabled={sortedRows.length === 0}
                onCheckedChange={(checked) => selectVisible(checked === true)}
              />
            </TableHead>
          ) : null}
          {envGroupColumns ? (
            <>
              <SortableTableHead
                label={t("envGroups.colName")}
                sortDirection={
                  envGroupSort.key === "name" ? envGroupSort.direction : null
                }
                onSort={() => toggleEnvGroupSort("name")}
              />
              {showEnvVars ? (
                <SortableTableHead
                  label={t("envGroups.colEnvVars")}
                  sortDirection={
                    envGroupSort.key === "varKeys"
                      ? envGroupSort.direction
                      : null
                  }
                  onSort={() => toggleEnvGroupSort("varKeys")}
                  alignRight
                  className="whitespace-nowrap text-right"
                />
              ) : null}
              {showSecretFiles ? (
                <SortableTableHead
                  label={t("envGroups.colSecretFiles")}
                  sortDirection={
                    envGroupSort.key === "fileKeys"
                      ? envGroupSort.direction
                      : null
                  }
                  onSort={() => toggleEnvGroupSort("fileKeys")}
                  alignRight
                  className="whitespace-nowrap text-right"
                />
              ) : null}
              <SortableTableHead
                label={t("envGroups.colUpdated")}
                sortDirection={
                  envGroupSort.key === "updatedAt"
                    ? envGroupSort.direction
                    : null
                }
                onSort={() => toggleEnvGroupSort("updatedAt")}
                alignRight
                className="hidden whitespace-nowrap text-right sm:table-cell"
              />
            </>
          ) : (
            <ResourceColumnHeads
              sort={resourceSort}
              onSort={toggleResourceSort}
            />
          )}
          <TableHead className="w-0 text-right">
            <span className="sr-only">{t("projects.colActions")}</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {loading
          ? Array.from({ length: 2 }).map((_, i) => (
              <ResourceSkeletonRow key={i} selectable={selectable} />
            ))
          : sortedRows.map((row) => {
              const key = resourceSelectionKey(row);
              const checked = selectedKeys?.has(key) ?? false;
              const onCheckedChange = selectable
                ? (next: boolean) => {
                    const keys = new Set(selectedKeys);
                    if (next) keys.add(key);
                    else keys.delete(key);
                    onSelectedKeysChange(keys);
                  }
                : undefined;
              return envGroupColumns ? (
                <EnvGroupTableRow
                  key={key}
                  row={row}
                  showEnvVars={showEnvVars}
                  showSecretFiles={showSecretFiles}
                />
              ) : (
                <ResourceTableRow
                  key={key}
                  row={row}
                  checked={checked}
                  onCheckedChange={onCheckedChange}
                  servicePending={servicePending}
                  onRunServiceAction={onRunServiceAction}
                />
              );
            })}
      </TableBody>
    </Table>
  );
}

/**
 * One env group in an environment section's env groups table (w1/m682,
 * w3/m721), as Render's Env Groups list (`JI`) draws it: the name over its id
 * and linked-service count, optional variable and secret file counts (omitted
 * when every listed group has 0), and when it last changed.
 */
function EnvGroupTableRow({
  row,
  showEnvVars,
  showSecretFiles,
}: {
  row: ResourceRow;
  showEnvVars: boolean;
  showSecretFiles: boolean;
}) {
  const { t } = useTranslations();
  const group = row.envGroup;
  return (
    <TableRow>
      <TableCell className="min-w-0 font-medium">
        <ResourceLink row={row} className={NAME_LINK} />
        <p className="whitespace-nowrap font-mono text-xs font-normal text-muted-foreground">
          {row.id}
          {group
            ? ` · ${t("envGroups.serviceCount", { count: group.serviceLinks.length })}`
            : null}
        </p>
      </TableCell>
      {showEnvVars ? (
        <TableCell className="text-right tabular-nums">
          {group ? (
            <EnvGroupCount group={group} of="envVarKeys" />
          ) : (
            <UnknownValue />
          )}
        </TableCell>
      ) : null}
      {showSecretFiles ? (
        <TableCell className="text-right tabular-nums">
          {group ? (
            <EnvGroupCount group={group} of="secretFileNames" />
          ) : (
            <UnknownValue />
          )}
        </TableCell>
      ) : null}
      <TableCell className="hidden whitespace-nowrap text-right tabular-nums text-muted-foreground sm:table-cell">
        <RelativeAge value={row.updatedAt} fallback={<UnknownValue />} />
      </TableCell>
      {/* An env group has no row menu (ResourceActions). */}
      <TableCell />
    </TableRow>
  );
}

function ResourceTableRow({
  row,
  checked,
  onCheckedChange,
  servicePending,
  onRunServiceAction,
}: {
  row: ResourceRow;
  checked: boolean;
  onCheckedChange?: (checked: boolean) => void;
  servicePending: PendingLifecycle | null;
  onRunServiceAction: RunServiceAction;
}) {
  const { t } = useTranslations();
  return (
    <TableRow data-state={checked ? "selected" : undefined}>
      {onCheckedChange ? (
        <TableCell className="w-10">
          <Checkbox
            aria-label={t("projects.selectResource", {
              name: shownName(row.name, row.id),
            })}
            checked={checked}
            onCheckedChange={(value) => onCheckedChange(value === true)}
          />
        </TableCell>
      ) : null}
      <TableCell className="w-8 pr-0">
        <ResourceTypeIcon row={row} />
      </TableCell>
      <TableCell className="min-w-0 font-medium">
        <div className="flex min-w-0 items-center gap-2">
          <ResourceLink row={row} className={NAME_LINK} />
          {row.kind === "sandboxgroup" && row.sandboxGroup?.isDefault ? (
            <Badge variant="secondary">{t("sandboxGroups.defaultBadge")}</Badge>
          ) : null}
          {row.blueprintId ? (
            <BlueprintManagedBadge blueprintId={row.blueprintId} />
          ) : null}
        </div>
      </TableCell>
      <TableCell>
        <ResourceStatus row={row} />
      </TableCell>
      <TableCell className="hidden md:table-cell">
        {row.runtime ? (
          <Badge
            variant="outline"
            className="max-w-36 rounded-full font-normal"
          >
            <span className="truncate" title={row.runtime}>
              {row.runtime}
            </span>
          </Badge>
        ) : (
          <UnknownValue
            notApplicable={
              row.kind === "envgroup" || row.kind === "sandboxgroup"
            }
          />
        )}
      </TableCell>
      <TableCell className="hidden text-muted-foreground lg:table-cell">
        {row.dataCenter !== null ? (
          dataCenterLabel(row.dataCenter, t)
        ) : (
          <UnknownValue notApplicable={row.kind === "envgroup"} />
        )}
      </TableCell>
      <TableCell className="hidden tabular-nums text-muted-foreground sm:table-cell">
        <RelativeAge value={row.updatedAt} fallback={<UnknownValue />} />
      </TableCell>
      <TableCell className="text-right">
        <ResourceActions
          row={row}
          servicePending={servicePending}
          onRunServiceAction={onRunServiceAction}
        />
      </TableCell>
    </TableRow>
  );
}

/**
 * Render's Blueprint indicator (`Rn`) beside Service Name: a compact linked
 * Blueprint badge with a tooltip linking straight to the managing Blueprint.
 */
function BlueprintManagedBadge({ blueprintId }: { blueprintId: string }) {
  const { t } = useTranslations();
  const linkId = canonicalBlueprintLinkId(blueprintId);
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Badge variant="outline" asChild>
          <Link
            to="/blueprints/$blueprintId"
            params={{ blueprintId: linkId }}
            className="px-1.5 font-normal text-muted-foreground hover:text-foreground sm:px-2"
          >
            <Layers aria-hidden="true" />
            <span className="sr-only sm:not-sr-only">
              {t("projects.blueprintBadge")}
            </span>
          </Link>
        </Badge>
      </TooltipTrigger>
      <TooltipContent>{t("projects.blueprintManagedTooltip")}</TooltipContent>
    </Tooltip>
  );
}

function ResourceStatus({ row }: { row: ResourceRow }) {
  if (row.kind === "service" && row.service)
    return <ServiceStatusBadge service={row.service} />;
  if (row.kind === "database" && row.database)
    return (
      <span className="inline-flex items-center gap-2">
        <DatabaseStatusBadge database={row.database} />
        {row.database.expiresAt ? (
          <DatabaseExpiryHint expiresAt={row.database.expiresAt} />
        ) : null}
      </span>
    );
  if (row.kind === "keyvalue" && row.keyValue)
    return <KeyValueStatusBadge keyValue={row.keyValue} />;
  if (row.kind === "sandboxgroup") return <SandboxGroupStatusBadge />;
  return <UnknownValue notApplicable={row.kind === "envgroup"} />;
}

function ResourceActions({
  row,
  servicePending,
  onRunServiceAction,
}: Pick<ResourceTableProps, "servicePending" | "onRunServiceAction"> & {
  row: ResourceRow;
}) {
  if (row.kind === "service" && row.service) {
    return (
      <ServiceRowActions
        service={row.service}
        pending={servicePending?.id === row.id ? servicePending.action : null}
        onRun={onRunServiceAction}
      />
    );
  }
  if (row.kind === "database" && row.database) {
    return <DatabaseRowActions database={row.database} />;
  }
  if (row.kind === "keyvalue" && row.keyValue) {
    return <KeyValueRowActions keyValue={row.keyValue} />;
  }
  // An env group has no row menu, and Render offers none on a sandbox group
  // row: it moves with the selection toolbar and is managed on its own page.
  // The menu's slot stays, so the row is as tall as its neighbours and the
  // loading frame's rows, at every width (w22/031).
  return (
    <span
      aria-hidden="true"
      data-touch-spacer=""
      className="inline-block size-8 align-middle"
    />
  );
}

/**
 * A dash for a value the row lacks. An environment group has no status,
 * runtime or data center at all, and a sandbox group no runtime, so its dash says
 * the column doesn't apply rather than that something failed to load (w4/549).
 */
function UnknownValue({ notApplicable = false }: { notApplicable?: boolean }) {
  const { t } = useTranslations();
  return (
    <span
      className="text-muted-foreground"
      aria-label={t(
        notApplicable
          ? "projects.metadataNotApplicable"
          : "projects.metadataUnavailable",
      )}
    >
      —
    </span>
  );
}

function ResourceSkeletonRow({ selectable }: { selectable: boolean }) {
  return (
    <TableRow>
      {selectable ? (
        <TableCell className="w-10">
          <Skeleton className="size-4" />
        </TableCell>
      ) : null}
      <TableCell className="w-8 pr-0">
        <Skeleton className="size-4 rounded-sm" />
      </TableCell>
      <TableCell>
        <Skeleton className="h-4 w-32" />
      </TableCell>
      <TableCell>
        <Skeleton className="h-5 w-16 rounded-md" />
      </TableCell>
      <TableCell className="hidden md:table-cell">
        <Skeleton className="h-5 w-16 rounded-full" />
      </TableCell>
      <TableCell className="hidden lg:table-cell">
        <Skeleton className="h-4 w-14" />
      </TableCell>
      <TableCell className="hidden sm:table-cell">
        <Skeleton className="h-4 w-10" />
      </TableCell>
      <TableCell className="text-right">
        <Skeleton className="ml-auto size-8 rounded-md" />
      </TableCell>
    </TableRow>
  );
}
