import type { ReactNode } from "react";

/**
 * One column of a row in Render's stacked DataTable, which a table that does
 * not fit (a phone) becomes: the column's title, then the row's value. Goes in
 * the row's `<dl>`.
 */
export function StackedField({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <div className="flex min-h-10 items-center gap-x-4 border-b py-2 last:border-b-0">
      <dt className="text-muted-foreground w-28 shrink-0 text-xs font-medium break-words">
        {label}
      </dt>
      <dd className="min-w-0 flex-1 break-words">{children}</dd>
    </div>
  );
}
