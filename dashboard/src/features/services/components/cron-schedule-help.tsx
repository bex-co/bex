import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { INLINE_LINK_CLASS } from "@/common/lib/inline-link";

/** Render's cron Schedule help links "cron expression." to Wikipedia. */
export const CRON_EXPRESSION_DOCS_URL =
  "https://en.wikipedia.org/wiki/Cron#Cron_expression";

/** Render's shared Schedule field help ("The schedule for the command as a cron expression."). */
export function CronScheduleHelp() {
  const { t } = useTranslations();
  return (
    <>
      {withNodes(
        {
          link: (
            <a
              href={CRON_EXPRESSION_DOCS_URL}
              target="_blank"
              rel="noreferrer"
              className={INLINE_LINK_CLASS}
            >
              {t("services.cronScheduleHelpLink")}
            </a>
          ),
        },
        (values) => t("services.cronScheduleHelp", values),
      )}
    </>
  );
}
