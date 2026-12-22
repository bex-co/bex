import { Info } from "lucide-react";

import { useTranslations } from "@/common/hooks/use-translations";
import { INLINE_NOTICE_CLASS } from "@/features/services/lib/inline-notice";
import { isCronType } from "@/features/services/lib/service-type";
import type { ServiceView } from "@/features/services/types";

/**
 * Render's notice on the Deploys and Events pages (and a cron job's Runs) of
 * a service whose repository is empty: it has not been deployed (a cron job:
 * run) and what to do about it.
 */
export function RepoEmptyNotice({
  service,
}: {
  service: Pick<ServiceView, "type">;
}) {
  const { t } = useTranslations();
  return (
    <div role="note" data-repo-empty-notice className={INLINE_NOTICE_CLASS}>
      <Info
        aria-hidden="true"
        className="text-muted-foreground size-4 shrink-0"
      />
      <span className="min-w-0 flex-1">
        {t(
          isCronType(service.type)
            ? "services.repoEmptyNoticeCron"
            : "services.repoEmptyNoticeService",
        )}
      </span>
    </div>
  );
}
