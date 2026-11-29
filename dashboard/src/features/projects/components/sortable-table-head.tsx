import type { ReactNode } from "react";
import { ChevronDown } from "lucide-react";
import { TableHead } from "@/common/components/ui/table";
import { cn } from "@/common/lib/utils/utils";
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
  className,
}: SortableTableHeadProps) {
  if (!onSort) {
    return (
      <TableHead className={className}>
        <span className={cn(srOnlyLabel && "sr-only")}>{label}</span>
      </TableHead>
    );
  }

  const active = sortDirection !== null;
  return (
    <TableHead aria-sort={sortDirection ?? "none"} className={className}>
      <button
        type="button"
        onClick={onSort}
        className={cn(
          "group/column-header inline-flex items-center gap-1 rounded-sm text-left font-medium text-inherit transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
          alignRight && "ml-auto flex-row-reverse justify-end text-right",
        )}
      >
        <span className={cn(srOnlyLabel && "sr-only", "truncate")}>
          {label}
        </span>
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
    </TableHead>
  );
}
