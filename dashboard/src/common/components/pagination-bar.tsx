import { ChevronLeft, ChevronRight } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import type { PaginationBarProps } from "@/common/hooks/use-pagination";
import { useStepFocus } from "@/common/hooks/use-step-focus";
import { useTranslations } from "@/common/hooks/use-translations";

/** Render's bar under a paged table: the page size and the rows shown on the
 *  left, the page and Previous / Next on the right. */
export function PaginationBar({
  pageIndex,
  pageSize,
  pageSizes,
  totalItems,
  onPageIndexChange,
  onPageSizeChange,
}: PaginationBarProps) {
  const { t } = useTranslations();
  const [steps, step] = useStepFocus();
  const pageCount = Math.max(Math.ceil(totalItems / pageSize), 1);
  const start = Math.min(pageSize * pageIndex + 1, totalItems);
  const end = Math.min(pageSize * (pageIndex + 1), totalItems);
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
      <div className="flex items-center gap-3">
        <Select
          value={String(pageSize)}
          onValueChange={(value) => onPageSizeChange(Number(value))}
        >
          <SelectTrigger
            size="sm"
            aria-label={t("common.paginationPageSize")}
            className="border-0 shadow-none"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {pageSizes.map((size) => (
              <SelectItem key={size} value={String(size)}>
                {t("common.paginationPerPage", { size })}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <span className="text-muted-foreground">
          {t("common.paginationRange", { start, end, total: totalItems })}
        </span>
      </div>
      <div className="flex items-center gap-2">
        <Select
          value={String(pageIndex)}
          onValueChange={(value) => onPageIndexChange(Number(value))}
        >
          <SelectTrigger
            size="sm"
            aria-label={t("common.paginationCurrentPage")}
            className="border-0 shadow-none"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {Array.from({ length: pageCount }, (_, page) => (
              <SelectItem key={page} value={String(page)}>
                {t("common.paginationPage", { page: page + 1 })}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <div aria-hidden="true" className="bg-border h-6 w-px" />
        <div ref={steps} className="flex gap-2">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("common.paginationPrevious")}
            disabled={pageIndex === 0}
            onClick={() => step(() => onPageIndexChange(pageIndex - 1))}
          >
            <ChevronLeft aria-hidden="true" />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("common.paginationNext")}
            disabled={pageIndex >= pageCount - 1}
            onClick={() => step(() => onPageIndexChange(pageIndex + 1))}
          >
            <ChevronRight aria-hidden="true" />
          </Button>
        </div>
      </div>
    </div>
  );
}
