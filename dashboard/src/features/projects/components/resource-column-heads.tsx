import { useTranslations } from "@/common/hooks/use-translations";
import { SortableTableHead } from "@/features/projects/components/sortable-table-head";
import type {
  ResourceSortKey,
  SortState,
} from "@/features/projects/lib/resource-sort";

export interface ResourceColumnHeadsProps {
  /** Active sort state when rendered in a live interactive table. */
  sort?: SortState<ResourceSortKey>;
  /** Sort click handler; omit in static pending skeletons. */
  onSort?: (key: ResourceSortKey) => void;
  /** A static frame in a touch region, where each ready head's sort button
   *  grows to 44px (see `SortableTableHead`). */
  touch?: boolean;
}

/**
 * Render's unified `ServicesTable` columns (w3/m721): Type icon, Service Name,
 * Status, Runtime, Data center (Render's Region, w10/m1021), and Updated. Shared with every pending frame that
 * previews the resource table (Overview, project environment, Blueprint
 * Resources), so pending and ready lay out the exact same columns at every
 * viewport width.
 */
export function ResourceColumnHeads({
  sort,
  onSort,
  touch,
}: ResourceColumnHeadsProps = {}) {
  const { t } = useTranslations();
  const directionFor = (key: ResourceSortKey) =>
    sort?.key === key ? sort.direction : null;
  const handlerFor = (key: ResourceSortKey) =>
    onSort ? () => onSort(key) : undefined;

  return (
    <>
      <SortableTableHead
        label={t("projects.colType")}
        srOnlyLabel
        sortDirection={directionFor("type")}
        touch={touch}
        onSort={handlerFor("type")}
        className="w-8 pr-0"
      />
      <SortableTableHead
        label={t("projects.colServiceName")}
        sortDirection={directionFor("name")}
        touch={touch}
        onSort={handlerFor("name")}
      />
      <SortableTableHead
        label={t("projects.colStatus")}
        sortDirection={directionFor("status")}
        touch={touch}
        onSort={handlerFor("status")}
      />
      <SortableTableHead
        label={t("projects.colRuntime")}
        sortDirection={directionFor("runtime")}
        touch={touch}
        onSort={handlerFor("runtime")}
        className="hidden md:table-cell"
      />
      <SortableTableHead
        label={t("common.dataCenterLabel")}
        sortDirection={directionFor("dataCenter")}
        touch={touch}
        onSort={handlerFor("dataCenter")}
        className="hidden lg:table-cell"
      />
      <SortableTableHead
        label={t("projects.colUpdated")}
        sortDirection={directionFor("updatedAt")}
        touch={touch}
        onSort={handlerFor("updatedAt")}
        className="hidden sm:table-cell"
      />
    </>
  );
}
