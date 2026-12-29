import type { ReactNode } from "react";
import { ChevronDown, Pencil } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Skeleton } from "@/common/components/ui/skeleton";
import { cn } from "@/common/lib/utils/utils";

/** A row's control before its pencil is pressed: the saved value at full
 *  contrast on a quiet surface, unlike a placeholder or a locked field.
 *  Appearance's theme rows read the same way before Edit (w3/097). */
export const READ_MODE_CLASS =
  "disabled:cursor-default disabled:opacity-100 bg-muted/40";

/** A read-only row keeps the pencil's column, so every field in a card ends
 *  on the same right edge (Region ran 44px past its editable neighbours). */
export function PencilSpacer() {
  return (
    <span aria-hidden="true" data-touch-spacer="" className="size-9 shrink-0" />
  );
}

/**
 * An `EditableFieldRow` before its value is known: the real label and
 * hint (static copy, so they wrap exactly as the ready row does), then the
 * same control row — an empty disabled input, or a select-trigger-shaped box
 * holding a value placeholder — beside the pencil slot. It renders no value
 * and binds no mutation; route skeletons place it inside an `inert` card.
 *
 * Lives apart from `editable-field-row.tsx` so eager skeletons never import
 * `Combobox`/`Command`/`cmdk`, `Select`, or `ConfirmDialog` (w36/m1146 t003).
 *
 * `select` previews the select variant, whose value label wraps: it reserves
 * `narrowLines` 20px lines below `sm` (a long option label such as the
 * recommended maxmemory policy wraps there) and one line from `sm`.
 * `readOnly` previews a row the caller may not edit: the disabled look and
 * the pencil's empty column, as the loaded row draws them, with its
 * `disabledReason` under them.
 */
export function EditableFieldRowPreview({
  label,
  hint,
  select,
  readOnly = false,
  disabledReason,
}: {
  label: string;
  hint?: ReactNode;
  select?: { narrowLines: 1 | 2 };
  readOnly?: boolean;
  disabledReason?: ReactNode;
}) {
  return (
    <div className="space-y-2" data-slot="editable-field-row-preview">
      <div>
        <div className="flex items-center gap-2 text-sm font-medium">
          {label}
        </div>
        {hint != null && (
          <div className="text-muted-foreground mt-1 text-sm">{hint}</div>
        )}
      </div>
      <div
        className={cn(
          "flex items-center gap-2",
          select && "flex-wrap sm:flex-nowrap",
        )}
      >
        {select ? (
          <div
            data-slot="select-trigger-preview"
            className="border-input flex min-h-8 min-w-0 flex-1 items-center justify-between gap-2 rounded-md border px-3 py-2 text-sm opacity-50 shadow-xs"
          >
            <span className="min-w-0 flex-1">
              <span className="flex h-5 items-center">
                <Skeleton className="h-3.5 w-40 max-w-full" />
              </span>
              {select.narrowLines === 2 && (
                <span className="flex h-5 items-center sm:hidden">
                  <Skeleton className="h-3.5 w-24" />
                </span>
              )}
            </span>
            <ChevronDown className="text-muted-foreground size-4 shrink-0 opacity-50" />
          </div>
        ) : (
          // The read-mode look the loaded row has, so the two match.
          <Input
            disabled
            aria-label={label}
            className={cn("flex-1", !readOnly && READ_MODE_CLASS)}
          />
        )}
        {readOnly ? (
          <PencilSpacer />
        ) : (
          <Button size="icon" variant="ghost" disabled aria-hidden="true">
            <Pencil />
          </Button>
        )}
      </div>
      {readOnly && disabledReason != null && (
        <p
          data-slot="editable-field-reason"
          className="text-muted-foreground text-sm"
        >
          {disabledReason}
        </p>
      )}
    </div>
  );
}
