import { TableHeader, TableRow } from "@/common/components/ui/table";
import { useTranslations } from "@/common/hooks/use-translations";
import { SortableTableHead } from "@/features/projects/components/sortable-table-head";
import type {
  EnvGroupSortKey,
  SortState,
} from "@/features/projects/lib/resource-sort";

export interface EnvGroupsTableHeaderProps {
  /** Omit the Env Vars column when no listed group has any env vars (w3/m721). */
  showEnvVars?: boolean;
  /** Omit the Secret Files column when no listed group has any secret files (w3/m721). */
  showSecretFiles?: boolean;
  /** Active sort state when rendered in a live interactive table. */
  sort?: SortState<EnvGroupSortKey>;
  /** Sort click handler; omit in static pending skeletons. */
  onSort?: (key: EnvGroupSortKey) => void;
}

/**
 * The Environment Groups list's column labels, shared by the ready table and
 * its loading preview so both lay out the same columns (w4/m220, w3/m721).
 * Labels never wrap: in the horizontally scrolling mobile table, wrapping let
 * the count columns shrink to one character, stacking "Env Vars" vertically in
 * a 200px header.
 */
export function EnvGroupsTableHeader({
  showEnvVars = true,
  showSecretFiles = true,
  sort,
  onSort,
}: EnvGroupsTableHeaderProps = {}) {
  const { t } = useTranslations();
  const directionFor = (key: EnvGroupSortKey) =>
    sort?.key === key ? sort.direction : null;
  const handlerFor = (key: EnvGroupSortKey) =>
    onSort ? () => onSort(key) : undefined;

  return (
    <TableHeader>
      <TableRow>
        <SortableTableHead
          label={t("envGroups.colName")}
          sortDirection={directionFor("name")}
          onSort={handlerFor("name")}
          className="whitespace-nowrap"
        />
        <SortableTableHead
          label={t("envGroups.colEnvironment")}
          sortDirection={directionFor("environment")}
          onSort={handlerFor("environment")}
          className="whitespace-nowrap"
        />
        {showEnvVars ? (
          <SortableTableHead
            label={t("envGroups.colEnvVars")}
            sortDirection={directionFor("varKeys")}
            onSort={handlerFor("varKeys")}
            alignRight
            className="whitespace-nowrap text-right"
          />
        ) : null}
        {showSecretFiles ? (
          <SortableTableHead
            label={t("envGroups.colSecretFiles")}
            sortDirection={directionFor("fileKeys")}
            onSort={handlerFor("fileKeys")}
            alignRight
            className="whitespace-nowrap text-right"
          />
        ) : null}
        <SortableTableHead
          label={t("envGroups.colUpdated")}
          sortDirection={directionFor("updatedAt")}
          onSort={handlerFor("updatedAt")}
          alignRight
          className="whitespace-nowrap text-right"
        />
      </TableRow>
    </TableHeader>
  );
}
