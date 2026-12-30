import { useEffect, useRef } from "react";
import { Check, type LucideIcon } from "lucide-react";
import { DropdownMenuItem } from "@/common/components/ui/dropdown-menu";
import { isTransientReadError } from "@/common/lib/resource-read-state";
import { shownName } from "@/common/lib/utils/shown-name";
import { cn } from "@/common/lib/utils/utils";
import { useDatabases } from "@/features/databases/hooks/use-databases";
import type { DatabaseView } from "@/features/databases/types";
import { useWorkspacePlacement } from "@/features/environments/hooks/use-workspace-placement";
import { inEnvironment } from "@/features/environments/lib/link-id";
import { rowEnvironment } from "@/features/environments/lib/move-candidates";
import { useKeyValues } from "@/features/keyvalue/hooks/use-key-values";
import type { KeyValueView } from "@/features/keyvalue/types";
import { ResourceLink } from "@/features/projects/components/resource-link";
import {
  toDatabaseRow,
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
import { useSandboxGroups } from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import { useServices } from "@/features/services/hooks/use-services";
import type { ServiceView } from "@/features/services/types";
import { SwitcherErrorItem, SwitcherLoadingItem } from "./switcher-items";

// A chunk of its own, loaded once a resource's crumb is hovered, focused or
// opened: the topbar is on every page, whose entry chunk has little room left.

/** Each list is read once as the menu opens, over the cached rows. */
const ONCE = { poll: false, refresh: true };

/** The page's own resource as its own read has it: the one of its kind, null
 *  while that read is pending or found nothing. */
export interface SwitcherResource {
  service?: ServiceView | null;
  database?: DatabaseView | null;
  keyValue?: KeyValueView | null;
}

export interface ResourceSwitcherProps {
  /** The page's own resource. */
  currentId: string;
  /** Its name, as the crumb shows it. */
  name: string;
  /** Listed even where the lists were read before it existed
   *  (w3-routine/234). */
  current: SwitcherResource;
  /** The environment it is in; null for one in none. */
  environmentId: string | null;
}

/**
 * What Render's menu lists: the services, Postgres and Key Value instances of
 * the resource's environment, or for one in none those in none and the sandbox
 * groups in none; the last deployed or changed first.
 */
function useSwitcherRows({
  currentId,
  current: { service, database, keyValue },
  environmentId,
}: ResourceSwitcherProps) {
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
          ? !environment
          : environment !== undefined &&
              inEnvironment(environmentId, environment.id);
      });
  listed.sort(
    (a, b) =>
      compareNullable(
        parseTimestamp(a.updatedAt),
        parseTimestamp(b.updatedAt),
        "descending",
        (left, right) => left - right,
      ) || tieBreak(a, b),
  );

  const unlisted = listed.some((row) => row.id === currentId)
    ? []
    : [
        ...(service ? [toServiceRow(service)] : []),
        ...(database ? [toDatabaseRow(database)] : []),
        ...(keyValue ? [toKeyValueRow(keyValue)] : []),
      ];

  return {
    rows: [...unlisted, ...listed],
    loading:
      [services, databases, keyValues, sandboxGroups].some(
        (list) => list.loading,
      ) ||
      (!placement && !placementError),
    // A list the caller may not read is a settled answer, not a missing one.
    incomplete: [
      services.error,
      databases.error,
      keyValues.error,
      sandboxGroups.error,
      placementError,
    ].some((error) => error && isTransientReadError(error)),
  };
}

/** The menu's rows. They mount as it opens, so opening it again retries a
 *  list that failed. */
export function ResourceSwitcherRows(props: ResourceSwitcherProps) {
  const { rows, loading, incomplete } = useSwitcherRows(props);
  if (loading) return <SwitcherLoadingItem />;
  return (
    <>
      {rows.map((row) => {
        const selected = row.id === props.currentId;
        return (
          <SwitcherRow
            key={row.id}
            row={row}
            icon={resourceIcon(row)}
            name={selected ? props.name : shownName(row.name, row.id)}
            selected={selected}
          />
        );
      })}
      {incomplete ? <SwitcherErrorItem /> : null}
    </>
  );
}

/** One resource, with its type's icon; the page's own is checked. */
function SwitcherRow({
  row,
  icon: Icon,
  name,
  selected,
}: {
  row: ResourceRow;
  icon: LucideIcon;
  name: string;
  selected: boolean;
}) {
  const item = useRef<HTMLDivElement>(null);
  // Render's menu opens on the current row: it takes the focus, so the arrow
  // keys start from it, and a long list scrolls to it. The scroll waits a
  // frame, for the menu to be placed and its height to be known.
  useEffect(() => {
    if (!selected) return;
    item.current?.focus({ preventScroll: true });
    const frame = requestAnimationFrame(() =>
      item.current?.scrollIntoView({ block: "nearest" }),
    );
    return () => cancelAnimationFrame(frame);
  }, [selected]);

  return (
    <DropdownMenuItem ref={item} asChild>
      <ResourceLink
        row={row}
        aria-current={selected ? "page" : undefined}
        className={cn("min-w-0", selected && "font-medium")}
      >
        <Icon aria-hidden="true" />
        <span className="truncate">{name}</span>
        {selected ? (
          <Check aria-hidden="true" className="ml-auto text-primary" />
        ) : null}
      </ResourceLink>
    </DropdownMenuItem>
  );
}
