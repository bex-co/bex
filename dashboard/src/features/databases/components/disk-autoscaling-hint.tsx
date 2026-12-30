import { useTranslations } from "@/common/hooks/use-translations";
import { DATASTORE_DOCS_HREF } from "@/common/lib/datastore-plan";
import { INLINE_LINK_CLASS } from "@/common/lib/inline-link";

const STORAGE_DOCS_HREF = `${DATASTORE_DOCS_HREF.database}#storage`;

/**
 * What disk autoscaling does to the storage, and the bill, once it is on, as
 * Render prints it beside the switch on the Plan page and in New Postgres
 * (w3-routine/305). `id` names the sentence alone, for the switch's
 * `aria-describedby`; a loading frame, which reserves the words, has none.
 */
export function DiskAutoscalingHint({ id }: { id?: string }) {
  const { t } = useTranslations();
  return (
    <>
      <span id={id}>{t("databases.diskAutoscalingHint")}</span>{" "}
      <a
        href={STORAGE_DOCS_HREF}
        target="_blank"
        rel="noreferrer"
        className={INLINE_LINK_CLASS}
      >
        {t("workspaces.paywallLearnMore")}
      </a>
    </>
  );
}
