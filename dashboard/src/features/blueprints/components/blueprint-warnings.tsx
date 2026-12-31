import { AlertTriangle } from "lucide-react";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { useTranslations } from "@/common/hooks/use-translations";
import { BlueprintErrorList } from "@/features/blueprints/components/blueprint-error-list";
import type { BlueprintValidationError } from "@/features/blueprints/types";

/**
 * What a plan warns about in a Blueprint file that applies, such as a key that
 * does nothing, each where the file has it, in the list its errors use
 * (w8-routine/601). bex's own: Render's dashboard shows a plan's errors alone
 * (docs/render-artifacts/blueprint-pages.md § Still apart). Nothing for a file
 * with no warning.
 */
export function BlueprintWarnings({
  warnings,
}: {
  warnings: BlueprintValidationError[] | undefined;
}) {
  const { t } = useTranslations();
  if (!warnings?.length) return null;
  return (
    <Alert role="status" className="border-amber-500/40 bg-amber-500/10">
      <AlertTriangle className="text-amber-500" aria-hidden="true" />
      <AlertTitle>{t("blueprints.fileWarnings")}</AlertTitle>
      <AlertDescription className="min-w-0 [overflow-wrap:anywhere]">
        <BlueprintErrorList errors={[]} details={warnings} />
      </AlertDescription>
    </Alert>
  );
}
