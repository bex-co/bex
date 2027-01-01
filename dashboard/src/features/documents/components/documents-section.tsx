import { ExternalLink, FileText } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { CardSkeleton } from "@/common/components/detail-skeletons";
import { ListLoadError } from "@/common/components/list-load-error";
import { PanelCenteredState } from "@/common/components/panel-states";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatDateLongUtc } from "@/common/lib/format/format-date-time";
import {
  useDocuments,
  type OfferedDocument,
} from "@/features/documents/hooks/use-documents";
import { useOpenDocument } from "@/features/documents/hooks/use-open-document";
import { documentCopy } from "@/features/documents/lib/document-copy";

/**
 * Compliance and Documents › Documents (w4/m1211): a card for each document
 * bex offers, as on Render's page. An empty list says that there are none, and
 * promises none.
 */
export function DocumentsSection() {
  const { t } = useTranslations();
  const { documents, loading, error, refetch } = useDocuments();

  if (error) {
    return (
      <ListLoadError
        title={t("documents.loadErrorTitle")}
        error={error}
        onRetry={refetch}
      />
    );
  }
  return (
    <section aria-labelledby="documents-title" className="space-y-4">
      <h2 id="documents-title" className="text-base font-semibold">
        {t("documents.sectionTitle")}
      </h2>
      {loading && documents.length === 0 ? (
        <CardSkeleton rows={2} />
      ) : documents.length === 0 ? (
        <Card>
          <CardContent>
            <PanelCenteredState
              icon={<FileText />}
              title={t("documents.emptyTitle")}
              body={t("documents.emptyBody")}
            />
          </CardContent>
        </Card>
      ) : (
        <ul className="space-y-4">
          {documents.map((document) => (
            <li key={document.id}>
              <DocumentCard document={document} />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function DocumentCard({ document }: { document: OfferedDocument }) {
  const { t, i18n } = useTranslations();
  const { open, opening } = useOpenDocument();
  const { name, description } = documentCopy(document, t);
  return (
    <Card>
      <CardHeader>
        <CardTitle as="h3" className="leading-snug">
          {name}
        </CardTitle>
        <CardDescription>
          <time dateTime={document.date}>
            {formatDateLongUtc(document.date, i18n.language)}
          </time>
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <p className="max-w-prose text-sm text-pretty">{description}</p>
        <Button
          variant="outline"
          size="sm"
          loading={opening}
          aria-label={t("documents.viewNamed", { name })}
          onClick={() => void open(document.id)}
        >
          {t("documents.view")}
          <ExternalLink />
        </Button>
      </CardContent>
    </Card>
  );
}
