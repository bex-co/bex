import { useTranslations } from "@/common/hooks/use-translations";

/**
 * Render's note on its Free Key Value plan (render.com/docs/free; the plan
 * picker's copy in Render's dashboard bundle), shown where Free is the plan:
 * the create page while Free is chosen, and the Compute section of an
 * in-memory Free store (w4/m726).
 */
export function FreeKeyValueNote() {
  const { t } = useTranslations();
  return (
    <p className="text-muted-foreground text-sm">
      {t("keyvalue.freePlanNote")}
    </p>
  );
}
