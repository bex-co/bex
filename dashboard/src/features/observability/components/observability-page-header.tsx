import { PageHeader } from "@/common/components/page-frame";
import { useTranslations } from "@/common/hooks/use-translations";

/** The Integrations › Observability page's heading, shared by the page and its pending frame. */
export function ObservabilityPageHeader() {
  const { t } = useTranslations();
  return <PageHeader title={t("observability.pageTitle")} />;
}
