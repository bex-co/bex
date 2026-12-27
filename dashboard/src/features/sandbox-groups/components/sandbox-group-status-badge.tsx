import { Badge } from "@/common/components/ui/badge";
import { useTranslations } from "@/common/hooks/use-translations";

/** A sandbox group has no lifecycle of its own: Render shows every group as
 *  Ready, in the same variant as a running service. */
export function SandboxGroupStatusBadge() {
  const { t } = useTranslations();
  return <Badge variant="default">{t("sandboxGroups.statusReady")}</Badge>;
}
