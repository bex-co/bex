import { ExternalLink } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { DATASTORE_VIEW_DOCS_CLASS } from "@/common/lib/datastore-plan";

/**
 * Render's View docs: in a datastore's header, and in the title bar of its
 * New Postgres and New Key Value pages (`titleRight` in `NewDatabase-*.js` and
 * `NewRedis-*.js`, read 2026-12-28).
 */
export function DatastoreViewDocsLink({ href }: { href: string }) {
  const { t } = useTranslations();
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      className={DATASTORE_VIEW_DOCS_CLASS}
    >
      {t("common.datastoreViewDocs")}
      <ExternalLink aria-hidden="true" />
    </a>
  );
}
