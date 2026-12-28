import type { ReactNode } from "react";
import { ChevronDown } from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { TableHead } from "@/common/components/ui/table";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import type { SortDirection } from "@/features/projects/lib/resource-sort";

export interface SortableTableHeadProps {
  /** Column title (or visually hidden label when `srOnlyLabel` is set). */
  label: ReactNode;
  /** Render the label screen-reader-only (the icon column's Type header). */
  srOnlyLabel?: boolean;
  /** Whether this column is currently sorted, and in which direction. */
  sortDirection?: SortDirection | null;
  /** Called when the user clicks or activates this header. Omit for static frames. */
  onSort?: () => void;
  /** Right-align button content for numeric/timestamp columns. */
  alignRight?: boolean;
  /**
   * A static head (no `onSort`) in a touch region's loading frame: the label
   * stands in a box at the height style.css grows the ready head's button to
   * there (44px), so the frame's header row is the ready row's height.
   */
  touch?: boolean;
  className?: string;
}

/**
 * Accessible sortable table column header matching Render's `DataTable` (`ue`):
 * sets `aria-sort` on the `<th>`, renders a native `<button type="button">`
 * with a full-strength focus ring and a direction chevron that stays visible
 * on the active column and previews ascending on hover.
 */
export function SortableTableHead({
  label,
  srOnlyLabel = false,
  sortDirection = null,
  onSort,
  alignRight = false,
  touch = false,
  className,
}: SortableTableHeadProps) {
  if (!onSort) {
    return (
      <TableHead className={className}>
        <span
          className={cn(
            touch && ["inline-flex items-center", TOUCH_TARGET_HEIGHT],
            srOnlyLabel && "sr-only",
          )}
        >
          {label}
        </span>
      </TableHead>
    );
  }

  return (
    <TableHead aria-sort={sortDirection ?? "none"} className={className}>
      <SortHeaderButton
        label={label}
        srOnlyLabel={srOnlyLabel}
        sortDirection={sortDirection}
        onSort={onSort}
        alignRight={alignRight}
      />
    </TableHead>
  );
}

/**
 * The header's button: its label and the direction chevron. A list that is
 * not a table (Render's stacked DataTable, w1/222) sorts with it too.
 */
export function SortHeaderButton({
  label,
  srOnlyLabel = false,
  sortDirection = null,
  onSort,
  alignRight = false,
}: Pick<
  SortableTableHeadProps,
  "label" | "srOnlyLabel" | "sortDirection" | "alignRight"
> & { onSort: () => void }) {
  const active = sortDirection !== null;
  return (
    <button
      type="button"
      onClick={onSort}
      className={cn(
        // At most the cell's width, as Render's header fills its cell: a
        // title too long for a narrow column is cut short instead of running
        // into the next one.
        "group/column-header inline-flex max-w-full items-center gap-1 rounded-sm text-left font-medium text-inherit transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
        alignRight && "ml-auto flex-row-reverse justify-end text-right",
      )}
    >
      <span className={cn(srOnlyLabel && "sr-only", "truncate")}>{label}</span>
      <ChevronDown
        aria-hidden="true"
        className={cn(
          "size-3.5 shrink-0 text-muted-foreground transition-transform",
          active
            ? sortDirection === "ascending"
              ? "visible -rotate-180"
              : "visible"
            : "invisible group-hover/column-header:visible group-hover/column-header:-rotate-180 group-focus-within/column-header:visible",
        )}
      />
    </button>
  );
}

/**
 * A list's first column title as Render's DataTable draws it: the title,
 * then the row count in a small neutral badge, whose words ("3 total rows")
 * a screen reader reads instead of the bare number. In a narrow column the
 * title is cut short and the count stays.
 */
export function CountedColumnTitle({
  title,
  count,
}: {
  title: string;
  count: number;
}) {
  const { t, i18n } = useTranslations();
  return (
    <span className="flex min-w-0 items-center gap-2">
      <span className="truncate">{title}</span>
      <Badge
        variant="secondary"
        aria-hidden="true"
        data-testid="row-count"
        className="h-4 rounded-sm px-1 py-0 text-[0.625rem] tabular-nums"
      >
        {count.toLocaleString(i18n.language)}
      </Badge>
      {/* Keeps the words apart from the title in its accessible name; a
          flex container draws no whitespace-only text. */}{" "}
      <span className="sr-only">{t("common.rowCount", { count })}</span>
    </span>
  );
}
