import * as React from "react";

import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils.ts";

const TAB_STOPS =
  'a[href], button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex^="-"])';

/**
 * Whether the box runs wider than it shows and Tab reaches nothing inside it.
 * The box is then a tab stop itself, so the arrow keys can scroll it (WCAG
 * 2.1.1). Chrome and Firefox do this on their own; Safari does not. A loading
 * frame, hidden from assistive technology, never is one.
 */
function useScrollTabStop(box: React.RefObject<HTMLDivElement | null>) {
  const [tabStop, setTabStop] = React.useState(false);
  React.useEffect(() => {
    const element = box.current;
    if (!element) return;
    const observer = new ResizeObserver(() =>
      setTabStop(
        element.scrollWidth > element.clientWidth &&
          !element.querySelector(TAB_STOPS) &&
          !element.closest('[aria-hidden="true"]'),
      ),
    );
    observer.observe(element);
    for (const table of element.children) observer.observe(table);
    return () => observer.disconnect();
  }, [box]);
  return tabStop;
}

function Table({ className, ...props }: React.ComponentProps<"table">) {
  const { t } = useTranslations();
  const box = React.useRef<HTMLDivElement>(null);
  const tabStop = useScrollTabStop(box);
  return (
    <div
      ref={box}
      data-slot="table-container"
      className="relative w-full overflow-x-auto focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      {...(tabStop && {
        role: "group",
        "aria-label": t("common.scrollableTable"),
        tabIndex: 0,
      })}
    >
      <table
        data-slot="table"
        className={cn("w-full caption-bottom text-sm", className)}
        {...props}
      />
    </div>
  );
}

function TableHeader({ className, ...props }: React.ComponentProps<"thead">) {
  return (
    <thead
      data-slot="table-header"
      className={cn("[&_tr]:border-b", className)}
      {...props}
    />
  );
}

function TableBody({ className, ...props }: React.ComponentProps<"tbody">) {
  return (
    <tbody
      data-slot="table-body"
      className={cn("[&_tr:last-child]:border-0", className)}
      {...props}
    />
  );
}

function TableFooter({ className, ...props }: React.ComponentProps<"tfoot">) {
  return (
    <tfoot
      data-slot="table-footer"
      className={cn(
        "bg-muted/50 border-t font-medium [&>tr]:last:border-b-0",
        className,
      )}
      {...props}
    />
  );
}

function TableRow({ className, ...props }: React.ComponentProps<"tr">) {
  return (
    <tr
      data-slot="table-row"
      className={cn(
        "hover:bg-muted/50 data-[state=selected]:bg-muted border-b transition-colors",
        className,
      )}
      {...props}
    />
  );
}

// The body's overflow-wrap:anywhere makes a word's min-content one glyph, so
// auto layout crushed a column beside fixed-width neighbours (w4/685). Words
// stay whole here; a too-wide table scrolls in its container instead.
const CELL_WRAP = "wrap-break-word";

function TableHead({ className, ...props }: React.ComponentProps<"th">) {
  return (
    <th
      data-slot="table-head"
      className={cn(
        CELL_WRAP,
        "text-foreground h-9 px-2 text-left align-middle font-medium [&:has([role=checkbox])]:pr-0 [&>[role=checkbox]]:translate-y-[2px]",
        className,
      )}
      {...props}
    />
  );
}

function TableCell({ className, ...props }: React.ComponentProps<"td">) {
  return (
    <td
      data-slot="table-cell"
      className={cn(
        CELL_WRAP,
        "p-2 align-middle [&:has([role=checkbox])]:pr-0 [&>[role=checkbox]]:translate-y-[2px]",
        className,
      )}
      {...props}
    />
  );
}

function TableCaption({
  className,
  ...props
}: React.ComponentProps<"caption">) {
  return (
    <caption
      data-slot="table-caption"
      className={cn("text-muted-foreground mt-4 text-sm", className)}
      {...props}
    />
  );
}

export {
  Table,
  TableHeader,
  TableBody,
  TableFooter,
  TableHead,
  TableRow,
  TableCell,
  TableCaption,
};
