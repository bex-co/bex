import { useTranslations } from "@/common/hooks/use-translations";
import { envGroupCount } from "@/features/env-groups/lib/contents-hidden";

/** `envGroupCount` in a table's cell: a dash, named "Hidden", for null. */
export function EnvGroupCount({
  group,
  of,
}: {
  group: Parameters<typeof envGroupCount>[0];
  of: Parameters<typeof envGroupCount>[1];
}) {
  const { t } = useTranslations();
  const count = envGroupCount(group, of);
  if (count !== null) return count;
  return (
    <span
      className="text-muted-foreground"
      aria-label={t("envGroups.countHidden")}
    >
      —
    </span>
  );
}
