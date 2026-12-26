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

/** bex's page on what Free can and can't do, Render's `/docs/free`
 *  (w37/m889). */
const FREE_LIMITS_DOCS_URL =
  "https://bex.co/docs/platform/free-and-plan-limits";

const LINK_CLASS =
  "text-foreground font-medium underline underline-offset-4 hover:text-primary";

/** "See remaining free usage, or learn about free service limits.", each link
 *  in place wherever the language puts it. */
function useFreeUsageSentence(link: {
  usage: (label: string) => React.ReactNode;
  limits: (label: string) => React.ReactNode;
}) {
  const { t } = useTranslations();
  return withNodes(
    {
      usage: link.usage(t("services.freeUsageNoticeLink")),
      limits: link.limits(t("services.freeUsageNoticeLimitsLink")),
    },
    (values) => t("services.freeUsageNotice", values),
  );
}

/**
 * Render's notice under a Free service's compute plan on Settings → General
 * (w4/m727): its first link opens the Billing page's included usage, Render's
 * `/billing#free-usage`, and its second the Free docs page in a new tab
 * (w37/m889).
 */
export function FreeUsageNotice() {
  const sentence = useFreeUsageSentence({
    usage: (label) => (
      <Link to="/billing" hash="free-usage" className={LINK_CLASS}>
        {label}
      </Link>
    ),
    limits: (label) => (
      <a
        href={FREE_LIMITS_DOCS_URL}
        target="_blank"
        rel="noreferrer"
        className={LINK_CLASS}
      >
        {label}
      </a>
    ),
  });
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
  const label = (text: string) => <span className="font-medium">{text}</span>;
  const sentence = useFreeUsageSentence({ usage: label, limits: label });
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
