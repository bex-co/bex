import { useCallback, useState } from "react";

// Render's client-side table paging, as its dashboard bundle has it
// (`datatablePagination` and `PaginationBar`, read signed out 2026-12-09;
// w4/m989): pages of 25, 50 or 100 rows, 25 first, and the bar only once the
// rows pass the first page size.

const PAGE_SIZES = [25, 50, 100] as const;

/** Render's page-size choices for `total` rows: every size below it, and the
 *  first that shows them all. */
function pageSizeOptions(sizes: readonly number[], total: number): number[] {
  return sizes.filter((_, i) => i === 0 || sizes[i - 1] < total);
}

export interface PaginationOptions {
  /** The page-size choices, the first being the default. Render's tables use 25, 50, 100. */
  sizes?: readonly number[];
  /** Show the bar from this many rows. Default: once the rows pass the first page size. */
  barFromRows?: number;
}

export interface PaginationBarProps {
  pageIndex: number;
  pageSize: number;
  pageSizes: readonly number[];
  totalItems: number;
  onPageIndexChange: (pageIndex: number) => void;
  onPageSizeChange: (pageSize: number) => void;
}

/**
 * Pages `rows` as Render's tables do. `resetPageIndex` goes back to the first
 * page, which Render does when the search or the sort changes; `bar` is null
 * while every row fits on the first page.
 */
export function usePagination<T>(
  rows: readonly T[],
  { sizes = PAGE_SIZES, barFromRows }: PaginationOptions = {},
) {
  const [pageIndex, setPageIndex] = useState(0);
  const [pageSize, setPageSize] = useState<number>(sizes[0]);
  // A row added or removed goes back to the first page, as Render's does.
  const [rowCount, setRowCount] = useState(rows.length);
  if (rowCount !== rows.length) {
    setRowCount(rows.length);
    setPageIndex(0);
  }
  const resetPageIndex = useCallback(() => setPageIndex(0), []);
  const bar: PaginationBarProps | null =
    rows.length >= (barFromRows ?? sizes[0] + 1)
      ? {
          pageIndex,
          pageSize,
          pageSizes: pageSizeOptions(sizes, rows.length),
          totalItems: rows.length,
          onPageIndexChange: setPageIndex,
          onPageSizeChange: (size) => {
            setPageSize(size);
            setPageIndex(0);
          },
        }
      : null;
  return {
    pageRows: rows.slice(pageIndex * pageSize, (pageIndex + 1) * pageSize),
    resetPageIndex,
    bar,
  };
}
