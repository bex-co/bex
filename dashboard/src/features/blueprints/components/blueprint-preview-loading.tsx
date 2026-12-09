import { Loader2 } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";

export function BlueprintPreviewLoading({ path }: { path?: string }) {
  const { t } = useTranslations();
  return (
    <div className="flex items-center gap-2 text-sm text-muted-foreground">
      <Loader2 className="size-4 animate-spin" aria-hidden="true" />
      {t("blueprints.previewLoading", { path: path || "render.yaml" })}
    </div>
  );
}
