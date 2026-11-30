import { PageFrame, PageHeader } from "@/common/components/page-frame";
import {
  ReservedBadge,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  CHOOSER_CARDS,
  CHOOSER_CLASS,
} from "@/features/environments/lib/service-chooser";
import { cn } from "@/common/lib/utils/utils";

/**
 * The service-type chooser while its route loads (`/new` in w3/154, and
 * `/project/<id>/environment/<envId>/new` in w1/m684): the ready page's
 * heading, and each card at its ready box, its own words reserved so it wraps
 * as it will in this language. It lives apart from the page, which stays in
 * its lazy chunk (w3/066).
 */
export function ServiceChooserPageSkeleton() {
  const { t } = useTranslations();
  return (
    <PageFrame
      width="wide"
      pending="service-chooser"
      header={
        <PageHeader
          title={t("environments.chooserTitle", {
            type: t("environments.chooserTypeService"),
          })}
          description={t("environments.chooserDescription")}
        />
      }
    >
      <div className={CHOOSER_CLASS.grid} data-skeleton-region="type-cards">
        {CHOOSER_CARDS.map(({ kind, buttonKey, beta }) => (
          <div key={kind} className="flex">
            <div className={CHOOSER_CLASS.card}>
              <div className="space-y-3">
                <div className={CHOOSER_CLASS.title}>
                  <Skeleton className="mt-0.5 size-5 shrink-0" />
                  <div className="relative font-semibold">
                    <ReservedText>
                      {t(`environments.chooserCard.${kind}.title`)}
                    </ReservedText>
                  </div>
                  {beta ? (
                    <ReservedBadge variant="secondary">
                      {t("common.betaBadge")}
                    </ReservedBadge>
                  ) : null}
                </div>
                <p className={cn(CHOOSER_CLASS.description, "relative")}>
                  <ReservedText>
                    {t(`environments.chooserCard.${kind}.description`)}
                  </ReservedText>
                </p>
              </div>
              <div className={cn(CHOOSER_CLASS.link, "relative")}>
                <ReservedText>{t(buttonKey)}</ReservedText>
                <span className="size-4" />
              </div>
            </div>
          </div>
        ))}
      </div>
    </PageFrame>
  );
}
