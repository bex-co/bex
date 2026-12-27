import { CheckCircle2, Loader2, XCircle } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { classifyResourceHealth } from "@/features/projects/lib/resource-health";
import type { ResourceRow } from "@/features/projects/types";

/** A project's status, rolled up from its resources' own. */
export function ProjectHealth({
  rows,
  className,
}: {
  rows: ResourceRow[];
  className?: string;
}) {
  const { t } = useTranslations();
  const health = rows.map(classifyResourceHealth);
  const attention = health.filter((status) => status === "attention").length;
  const converging = health.filter((status) => status === "converging").length;

  if (rows.length === 0) {
    return (
      <span className={cn("text-muted-foreground", className)}>
        {t("projects.cardEmpty")}
      </span>
    );
  }
  if (attention > 0) {
    return (
      <span
        className={cn("flex items-center gap-1.5 text-destructive", className)}
      >
        <XCircle className="size-4" />
        {t("projects.cardUnhealthy", { count: attention })}
      </span>
    );
  }
  if (converging > 0) {
    return (
      <span
        className={cn(
          "flex items-center gap-1.5 text-muted-foreground",
          className,
        )}
      >
        <Loader2 className="size-4 animate-spin" />
        {t("projects.cardInProgress", { count: converging })}
      </span>
    );
  }
  return (
    <span
      className={cn(
        "flex items-center gap-1.5 text-emerald-700 dark:text-emerald-400",
        className,
      )}
    >
      <CheckCircle2 className="size-4" />
      {t("projects.cardHealthy")}
    </span>
  );
}
