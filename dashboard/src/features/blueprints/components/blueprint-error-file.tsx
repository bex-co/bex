import { useMemo } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { BlueprintErrorList } from "@/features/blueprints/components/blueprint-error-list";
import { useBlueprintFileAtCommit } from "@/features/blueprints/hooks/use-blueprint-file-at-commit";
import { buildBlueprintErrorFileRows } from "@/features/blueprints/lib/error-file-rows";
import type {
  BlueprintValidationError,
  BlueprintView,
} from "@/features/blueprints/types";

/**
 * Inline Blueprint YAML error viewer (Render's `rL` component, w3/m719):
 * fetches the Blueprint file at `commitId` (falling back to `blueprint.branch`),
 * lists document-level / out-of-range errors above, and renders the YAML with
 * 1-based line numbers and each erroring line highlighted inline. Degrades
 * cleanly to `BlueprintErrorList` when the file is unavailable or the viewer
 * lacks `can_view_sensitive`.
 */
export function BlueprintErrorFile({
  errors,
  blueprint,
  commitId,
}: {
  errors: readonly BlueprintValidationError[];
  blueprint: Pick<BlueprintView, "id" | "ownerId" | "repo" | "branch" | "path">;
  commitId?: string | null;
}) {
  const { t } = useTranslations();
  const hasLineError = errors.some((e) => e.line > 0);
  const { manifest } = useBlueprintFileAtCommit({
    blueprintId: blueprint.id,
    ownerId: blueprint.ownerId,
    repo: blueprint.repo,
    branch: blueprint.branch,
    path: blueprint.path,
    commitId,
    enabled: hasLineError,
  });

  const parsed = useMemo(
    () => (manifest ? buildBlueprintErrorFileRows(manifest, errors) : null),
    [manifest, errors],
  );

  if (!parsed || parsed.rows.length === 0) {
    return (
      <BlueprintErrorList
        className="text-sm text-destructive"
        errors={errors.map((e) => e.error)}
        details={[...errors]}
      />
    );
  }

  return (
    <div className="space-y-4">
      {parsed.unlocated.length > 0 ? (
        <BlueprintErrorList
          className="text-sm text-destructive"
          errors={parsed.unlocated.map((e) => e.error)}
          details={parsed.unlocated}
        />
      ) : null}
      <div
        role="region"
        aria-label={t("blueprints.errorFileRegionLabel")}
        data-testid="blueprint-error-file"
        className="overflow-x-auto rounded-md border bg-muted/40 py-2 font-mono text-xs"
      >
        <table className="w-full border-collapse">
          <tbody>
            {parsed.rows.map((row) => {
              if (row.kind === "gap") {
                return (
                  <tr
                    key={`gap-${row.fromLine}-${row.toLine}`}
                    className="text-muted-foreground"
                  >
                    <td className="sticky left-0 select-none bg-muted/40 px-3 py-0.5 text-right tabular-nums">
                      …
                    </td>
                    <td className="px-3 py-0.5">…</td>
                  </tr>
                );
              }
              const hasError = row.errors.length > 0;
              const errorText = row.errors.map((e) => e.error).join("; ");
              return (
                <tr
                  key={row.lineNumber}
                  data-line={row.lineNumber}
                  data-error-line={hasError ? "true" : undefined}
                  className={cn(
                    hasError && "bg-destructive/15 text-destructive",
                  )}
                >
                  <td
                    className={cn(
                      "sticky left-0 select-none whitespace-nowrap border-r px-3 py-0.5 text-right align-top tabular-nums",
                      hasError
                        ? "border-destructive/30 bg-destructive/15 font-semibold text-destructive"
                        : "border-border bg-muted/40 text-muted-foreground",
                    )}
                  >
                    {row.lineNumber}
                  </td>
                  <td className="w-full px-3 py-0.5 align-top">
                    <pre
                      data-error={hasError ? errorText : undefined}
                      className="whitespace-pre-wrap [overflow-wrap:anywhere]"
                    >
                      <code>{row.text}</code>
                      {hasError ? (
                        <span className="ml-6 select-none font-sans font-medium text-destructive">
                          <span className="sr-only">
                            {" "}
                            {t("blueprints.errorFileLineSrError")}{" "}
                          </span>
                          {errorText}
                        </span>
                      ) : null}
                    </pre>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
