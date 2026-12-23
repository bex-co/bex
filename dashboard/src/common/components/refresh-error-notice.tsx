import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";

/**
 * The line a page shows over the answer it kept when a background refresh of
 * it failed (`useKeptAnswer`'s `stale`, w39/m1). Render it only while stale:
 * the next good poll takes it away.
 */
export function RefreshErrorNotice({
  message,
  onRetry,
  className,
}: {
  /** The page's own sentence, in place of the shared one. */
  message?: string;
  onRetry?: () => unknown;
  className?: string;
}) {
  const { t } = useTranslations();
  return (
    <div
      role="alert"
      className={cn(
        "flex flex-wrap items-center gap-2 rounded-md border border-dashed px-3 py-2 text-sm text-muted-foreground",
        className,
      )}
    >
      <span>{message ?? t("common.refreshError")}</span>
      {onRetry ? (
        <Button variant="outline" size="sm" onClick={() => void onRetry()}>
          {t("common.tryAgain")}
        </Button>
      ) : null}
    </div>
  );
}
