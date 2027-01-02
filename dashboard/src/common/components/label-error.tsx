import { useTranslations } from "@/common/hooks/use-translations";
import { isInvalidLabel } from "@/common/lib/utils/resource-label";

/**
 * The inline refusal under a free-form name field, shown before submit so the
 * server's English `DISPLAY_NAME_*` toast is unreachable from the form. Wire
 * the field with `aria-invalid={isInvalidLabel(v)}` and `aria-describedby={id}`.
 */
export function LabelError({
  id,
  value,
  taken = false,
}: {
  id: string;
  value: string;
  /** What the field says while another one has the name (`useTakenName`). */
  taken?: string | false;
}) {
  const { t } = useTranslations();
  const reason = isInvalidLabel(value) ? t("common.labelInvalid") : taken;
  if (!reason) return null;
  return (
    <p id={id} role="alert" className="text-xs text-destructive">
      {reason}
    </p>
  );
}
