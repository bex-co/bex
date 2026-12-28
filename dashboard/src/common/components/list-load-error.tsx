import { useState, type ReactNode } from "react";
import { ResourceLoadError } from "@/common/components/resource-load-error";
import { Button } from "@/common/components/ui/button";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { isUnauthenticatedError } from "@/common/apollo/auth-error-link";
import { listReadFailure } from "@/common/lib/list-read-failure";
import { cn } from "@/common/lib/utils/utils";
import { withSupport } from "@/common/lib/with-support";

function failureBody(error: unknown, t: Translate): ReactNode {
  switch (listReadFailure(error)) {
    case "forbidden":
      return t("common.listForbiddenBody");
    case "unavailable":
      return t("common.unavailableMessage");
    case "rate-limited":
      return t("common.listRateLimitedBody");
    case "offline":
      return t("common.listOfflineBody");
    case "unknown":
      return withSupport((link) => t("common.listFailedBody", link));
  }
}

/**
 * What a page draws in place of a list it could not read and has no rows of,
 * as Render's Overview, Blueprints and Environment Groups do (w6/478,
 * docs/render-artifacts/resource-not-found.md): what failed, why by the
 * error's kind, and Try again, which stays busy until `onRetry` settles. Draw
 * it once the read has settled; a failed refresh of rows on screen gets
 * `RefreshErrorNotice` instead (w39/m1).
 */
export function ListLoadError({
  title,
  error,
  onRetry,
  card = false,
}: {
  title: string;
  error: unknown;
  /** Reads the failed lists again. */
  onRetry: () => Promise<unknown>;
  /** One section's failure, drawn as a card among the page's others. */
  card?: boolean;
}) {
  const { t } = useTranslations();
  const [retrying, setRetrying] = useState(false);

  if (isUnauthenticatedError(error)) {
    return <ResourceLoadError variant="unauthenticated" />;
  }

  async function retry() {
    setRetrying(true);
    try {
      await onRetry();
    } finally {
      setRetrying(false);
    }
  }

  return (
    <div className={cn(card && "bg-card rounded-xl border")}>
      <div className="mx-auto w-full max-w-[500px] space-y-8 px-4 py-20">
        <div role="alert" className="space-y-2">
          <p className="text-xl font-semibold tracking-tight text-pretty">
            {title}
          </p>
          <p className="text-muted-foreground text-sm leading-6">
            {failureBody(error, t)}
          </p>
        </div>
        <Button
          loading={retrying}
          aria-label={t("common.tryAgain")}
          aria-busy={retrying || undefined}
          onClick={() => void retry()}
        >
          {t("common.tryAgain")}
        </Button>
      </div>
    </div>
  );
}
