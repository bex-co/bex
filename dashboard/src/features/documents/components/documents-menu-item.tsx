import { Link } from "@tanstack/react-router";
import { FileText } from "lucide-react";
import { DropdownMenuItem } from "@/common/components/ui/dropdown-menu";
import { useTranslations } from "@/common/hooks/use-translations";
import { useDocuments } from "@/features/documents/hooks/use-documents";

/**
 * The Help menu's Compliance and documents, there only while bex offers a
 * document (w4/m1211). The menu mounts it on opening, so a page nobody asks
 * for help on sends no read.
 */
export function DocumentsMenuItem() {
  const { t } = useTranslations();
  const { documents } = useDocuments();
  if (documents.length === 0) return null;
  return (
    <DropdownMenuItem asChild>
      <Link to="/documents">
        <FileText />
        {t("common.searchShortcutDocuments")}
      </Link>
    </DropdownMenuItem>
  );
}
