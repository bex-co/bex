import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";

/**
 * Render's Publish Directory help, its three examples as inline code:
 * "The relative path of the directory containing built assets to publish.
 * Examples: ./build, dist and frontend/build."
 *
 * A leaf module so the Settings skeleton draws it without importing the
 * editable rows and their combobox (w36/m1146).
 */
export function PublishDirectoryHint() {
  const { t } = useTranslations();
  const example = (path: string) => (
    <code className="bg-muted rounded px-1 py-0.5 font-mono text-xs">
      {path}
    </code>
  );
  return (
    <>
      {withNodes(
        {
          build: example("./build"),
          dist: example("dist"),
          frontend: example("frontend/build"),
        },
        (values) => t("services.publishPathHint", values),
      )}
    </>
  );
}
