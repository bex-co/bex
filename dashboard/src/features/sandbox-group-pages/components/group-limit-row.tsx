import { useId } from "react";
import { Input } from "@/common/components/ui/input";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { READ_MODE_CLASS } from "@/features/services/components/editable-field-row-preview";

/**
 * The group's concurrency limit on its Settings page, as Render's has it
 * (w1/229): the row's label and Render's help over a read-only input, with no
 * Edit, since Render's dashboard does not change the limit. It changes through
 * REST, GraphQL, MCP and the SDKs. The input reads like the name row's before
 * its pencil is pressed and keeps that pencil's column, so both rows end on the
 * same right edge. The loading frame draws this row with no limit, so the two
 * match; its input is disabled there, drawn the same, so a frame under
 * aria-hidden takes no focus.
 */
export function SandboxGroupLimitRow({ limit }: { limit?: number }) {
  const { t } = useTranslations();
  const id = useId();
  const helpId = `${id}-help`;
  return (
    <div className="space-y-2">
      <div>
        <label
          htmlFor={id}
          className="flex items-center gap-2 text-sm font-medium"
        >
          {t("sandboxGroups.fieldConcurrencyLimit")}
        </label>
        <div id={helpId} className="text-muted-foreground mt-1 text-sm">
          {t("sandboxGroupPages.limitHelp")}
        </div>
      </div>
      <div className="flex items-center gap-2">
        <Input
          id={id}
          readOnly
          disabled={limit === undefined}
          value={limit?.toString() ?? ""}
          aria-describedby={helpId}
          className={cn("flex-1", READ_MODE_CLASS)}
        />
        <span
          aria-hidden="true"
          data-touch-spacer=""
          className="size-9 shrink-0"
        />
      </div>
    </div>
  );
}
