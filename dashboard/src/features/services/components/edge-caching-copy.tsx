import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";

/**
 * Render's help under Cacheable File Types, with `Cache-Control` set as code
 * as Render sets it (w1/m1127). The section and its loading frame draw it, so
 * the frame's line wraps where the page's does.
 */
export function EdgeCachingFileTypesHelp() {
  const { t } = useTranslations();
  return withNodes(
    {
      header: (
        <code className="font-mono text-xs whitespace-nowrap">
          Cache-Control
        </code>
      ),
    },
    (values) => t("services.edgeCachingFileTypesHelp", values),
  );
}
