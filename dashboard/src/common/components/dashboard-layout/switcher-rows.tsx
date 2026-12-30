import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { Webhook } from "lucide-react";
import { isTransientReadError } from "@/common/lib/resource-read-state";
import { shownName } from "@/common/lib/utils/shown-name";
import { useDatabases } from "@/features/databases/hooks/use-databases";
import type { DatabaseView } from "@/features/databases/types";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import type { EnvGroupView } from "@/features/env-groups/types";
import { useWorkspacePlacement } from "@/features/environments/hooks/use-workspace-placement";
import { inEnvironment } from "@/features/environments/lib/link-id";
import { rowEnvironment } from "@/features/environments/lib/move-candidates";
import { useKeyValues } from "@/features/keyvalue/hooks/use-key-values";
import type { KeyValueView } from "@/features/keyvalue/types";
import { ResourceLink } from "@/features/projects/components/resource-link";
import {
  toDatabaseRow,
  toEnvGroupRow,
  toKeyValueRow,
  toSandboxGroupRow,
  toServiceRow,
} from "@/features/projects/hooks/use-grouped-resources";
import { resourceIcon } from "@/features/projects/lib/resource-icon";
import {
  compareNullable,
  parseTimestamp,
  tieBreak,
} from "@/features/projects/lib/resource-sort";
import type { ResourceRow } from "@/features/projects/types";
import {
  useSandboxGroups,
  type SandboxGroupDetail,
} from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import { useServices } from "@/features/services/hooks/use-services";
import type { ServiceView } from "@/features/services/types";
import { useWebhooks } from "@/features/webhooks/hooks/use-webhooks";
import type { WebhookEndpointView } from "@/features/webhooks/types";
import {
  SwitcherErrorItem,
  SwitcherLoadingItem,
  SwitcherRow,
} from "./switcher-items";

// The breadcrumb menus whose rows read a list. A chunk of its own, loaded once
// such a crumb is hovered, focused or opened: the topbar is on every page,
// whose entry chunk has little room left.

/** Each list is read once as the menu opens, over the cached rows. */
const ONCE = { poll: false, refresh: true };

/** The latest of the times `at` names first, as Render orders these menus. */
function latestFirst<T extends { id: string; name: string }>(
  rows: T[],
  at: (row: T) => string | null,
): T[] {
  return [...rows].sort(
    (a, b) =>
      compareNullable(
        parseTimestamp(at(a)),
        parseTimestamp(at(b)),
        "descending",
        (left, right) => left - right,
      ) || tieBreak(a, b),
  );
}

/** `rows`, led by the page's own where they were read before it existed
 *  (w3-routine/234). */
function withCurrent<T extends { id: string }>(
  current: T | undefined,
  rows: T[],
): T[] {
  return current && !rows.some((row) => row.id === current.id)
    ? [current, ...rows]
    : rows;
}

/** The menu's rows once they are read, and whether some are missing. They
 *  mount as it opens, so opening it again retries a list that failed. */
function ReadRows({
  loading,
  errors,
  children,
}: {
  loading: boolean;
  /** Each list's. One the caller may not read is a settled answer. */
  errors: Array<Error | undefined>;
  children: ReactNode;
}) {
  if (loading) return <SwitcherLoadingItem />;
  return (
    <>
      {children}
      {errors.some((error) => error && isTransientReadError(error)) ? (
        <SwitcherErrorItem />
      ) : null}
    </>
  );
}

/** One resource, with its type's icon. */
function ResourceItem({
  row,
  currentId,
  name,
}: {
  row: ResourceRow;
  currentId: string;
  /** The page's own resource's name, as its crumb shows it. */
  name: string;
}) {
  const selected = row.id === currentId;
  return (
    <SwitcherRow
      icon={resourceIcon(row)}
      name={selected ? name : shownName(row.name, row.id)}
      selected={selected}
      link={(props) => <ResourceLink row={row} {...props} />}
    />
  );
}

/** The page's own resource as its own read has it: the one of its kind, null
 *  while that read is pending or found nothing. */
export interface SwitcherResource {
  service?: ServiceView | null;
  database?: DatabaseView | null;
  keyValue?: KeyValueView | null;
  sandboxGroup?: SandboxGroupDetail | null;
}

/**
 * Render's "Switch Service" menu: the services, Postgres and Key Value
 * instances of the resource's environment, or for one in none those in none
 * and every sandbox group; the last deployed or changed first. The latter is
 * its "Switch Sandbox Group" menu too, wherever the group is.
 */
export function ResourceRows({
  currentId,
  name,
  current: { service, database, keyValue, sandboxGroup },
  environmentId,
}: {
  /** The page's own resource. */
  currentId: string;
  /** Its name, as the crumb shows it. */
  name: string;
  current: SwitcherResource;
  /** The environment to list; null for what is in none. */
  environmentId: string | null;
}) {
  const services = useServices(ONCE);
  const databases = useDatabases(ONCE);
  const keyValues = useKeyValues(ONCE);
  const sandboxGroups = useSandboxGroups({ enabled: environmentId === null });
  const { placement, error: placementError } = useWorkspacePlacement();

  const environmentOf = rowEnvironment(placement?.environments ?? []);
  // Without the placement no row is known to belong here.
  const listed = !placement
    ? []
    : [
        ...services.services.map(toServiceRow),
        ...databases.databases.map(toDatabaseRow),
        ...keyValues.keyValues.map(toKeyValueRow),
        ...sandboxGroups.groups.map(toSandboxGroupRow),
      ].filter((row) => {
        if (row.id === currentId) return true;
        const environment = environmentOf(row);
        return environmentId === null
          ? !environment || row.kind === "sandboxgroup"
          : environment !== undefined &&
              inEnvironment(environmentId, environment.id);
      });
  const [current] = [
    ...(service ? [toServiceRow(service)] : []),
    ...(database ? [toDatabaseRow(database)] : []),
    ...(keyValue ? [toKeyValueRow(keyValue)] : []),
    ...(sandboxGroup ? [toSandboxGroupRow(sandboxGroup)] : []),
  ];

  return (
    <ReadRows
      loading={
        [services, databases, keyValues, sandboxGroups].some(
          (list) => list.loading,
        ) ||
        (!placement && !placementError)
      }
      errors={[
        services.error,
        databases.error,
        keyValues.error,
        sandboxGroups.error,
        placementError,
      ]}
    >
      {withCurrent(
        current,
        latestFirst(listed, (row) => row.updatedAt),
      ).map((row) => (
        <ResourceItem
          key={row.id}
          row={row}
          currentId={currentId}
          name={name}
        />
      ))}
    </ReadRows>
  );
}

/** Render's "Switch Environment Groups" menu: the groups of the group's
 *  environment, or for one in none all the workspace's; the last changed
 *  first. */
export function EnvGroupRows({ current }: { current: EnvGroupView }) {
  const { groups, loading, error } = useEnvGroups(ONCE);
  const { environmentId } = current;
  const listed = groups.filter(
    (group) =>
      group.id === current.id ||
      !environmentId ||
      inEnvironment(group.environmentId, environmentId),
  );
  return (
    <ReadRows loading={loading} errors={[error]}>
      {withCurrent(
        current,
        latestFirst(listed, (group) => group.updatedAt),
      ).map((group) => (
        <ResourceItem
          key={group.id}
          row={toEnvGroupRow(group)}
          currentId={current.id}
          name={current.name}
        />
      ))}
    </ReadRows>
  );
}

/** Render's "Switch Webhook" menu: the workspace's, the last created first. */
export function WebhookRows({
  current,
  name,
}: {
  current: WebhookEndpointView;
  /** Its name, as the crumb shows it. */
  name: string;
}) {
  const { endpoints, loading, error } = useWebhooks(ONCE);
  return (
    <ReadRows loading={loading} errors={[error]}>
      {withCurrent(
        current,
        latestFirst(endpoints, (endpoint) => endpoint.createdAt),
      ).map((endpoint) => {
        const selected = endpoint.id === current.id;
        return (
          <SwitcherRow
            key={endpoint.id}
            icon={Webhook}
            name={selected ? name : endpoint.name.trim() || endpoint.url}
            selected={selected}
            link={(props) => (
              <Link
                to="/webhook/$webhookId"
                params={{ webhookId: endpoint.id }}
                {...props}
              />
            )}
          />
        );
      })}
    </ReadRows>
  );
}
