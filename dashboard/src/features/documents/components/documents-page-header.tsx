import { PageHeader } from "@/common/components/page-frame";
import { useTranslations } from "@/common/hooks/use-translations";

/** The Compliance and Documents page's heading, shared by the page and its pending frame. */
export function DocumentsPageHeader() {
  const { t } = useTranslations();
  return (
    <PageHeader
      title={t("documents.pageTitle")}
      description={t("documents.intro")}
    />
  );
}
