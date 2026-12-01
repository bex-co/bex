import { Link } from "@tanstack/react-router";
import { Info } from "lucide-react";
import { Skeleton } from "@/common/components/ui/skeleton";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { INLINE_NOTICE_CLASS } from "@/features/services/lib/inline-notice";

const ICON_CLASS = "text-muted-foreground size-4 shrink-0";
/** The sentence beside the icon, wrapping there however long it runs. */
const TEXT_CLASS = "min-w-0 flex-1";

/**
 * Render's notice at the top of a Free web service's Events and Deploys pages
 * (`qN` in its dashboard bundle, w4/m727): the service sleeps when idle, so a
 * request can wait 50 seconds or more (bex's activator holds one up to 90,
 * w8/178), and Upgrade now opens its Compute page. The caller decides when it
 * shows (`showsFreeSpinDownNotice`); its copy needs no data, so the pages'
 * loading frames draw it as is.
 */
export function FreeSpinDownNotice({ serviceId }: { serviceId: string }) {
  const { t } = useTranslations();
  return (
    <div
      role="note"
      data-free-notice="spin-down"
      className={INLINE_NOTICE_CLASS}
    >
      <Info aria-hidden="true" className={ICON_CLASS} />
      {/* Render's inline action follows the sentence, so on a phone the
          text wraps beside the icon and the link ends its last line. */}
      <span className={TEXT_CLASS}>
        {t("services.freeSpinDownNotice")}{" "}
        <Link
          to="/services/$serviceId/compute"
          params={{ serviceId }}
          className="text-primary font-medium underline-offset-4 hover:underline"
        >
          {t("services.freeSpinDownUpgrade")}
        </Link>
      </span>
    </div>
  );
}

/** "See remaining free usage.", its link in place wherever the language puts
 *  it. */
function useFreeUsageSentence(link: (label: string) => React.ReactNode) {
  const { t } = useTranslations();
  return withNodes(
    { link: link(t("services.freeUsageNoticeLink")) },
    (values) => t("services.freeUsageNotice", values),
  );
}

/**
 * Render's notice under a Free service's compute plan on Settings → General
 * (w4/m727): its link opens the Billing page's included usage, Render's
 * `/billing#free-usage`. Render's sentence goes on to link its Free docs page
 * ("or learn about free service limits"), which bex's docs do not have yet,
 * so that half is left out.
 */
export function FreeUsageNotice() {
  const sentence = useFreeUsageSentence((label) => (
    <Link
      to="/billing"
      hash="free-usage"
      className="text-foreground font-medium underline underline-offset-4 hover:text-primary"
    >
      {label}
    </Link>
  ));
  return (
    <div role="note" data-free-notice="usage" className={INLINE_NOTICE_CLASS}>
      <Info aria-hidden="true" className={ICON_CLASS} />
      <span className={TEXT_CLASS}>{sentence}</span>
    </div>
  );
}

/** FreeUsageNotice's loading frame: its box with the sentence laid out
 *  invisibly, so it wraps where the ready one does in every language. */
export function FreeUsageNoticeSkeleton() {
  const sentence = useFreeUsageSentence((label) => (
    <span className="font-medium">{label}</span>
  ));
  return (
    <div data-skeleton-item="free-usage-notice" className={INLINE_NOTICE_CLASS}>
      <Skeleton className="size-4 shrink-0 rounded-full" />
      <span className={TEXT_CLASS}>
        <span className="relative">
          <ReservedText>{sentence}</ReservedText>
        </span>
      </span>
    </div>
  );
}
