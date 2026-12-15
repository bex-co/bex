import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { useTranslations } from "@/common/hooks/use-translations";
import { DeleteServiceRow } from "@/features/services/components/delete-service-row";
import {
  SuspendServiceRow,
  type SuspendServiceRowProps,
} from "@/features/services/components/suspend-service-row";

/**
 * The last section of every service's Settings page, as on Render: one
 * "Delete or suspend" section holding the delete row, then the suspend (or
 * resume) row (docs/render-artifacts/service-settings-page.md, w1/m1125).
 * Each row keeps its own confirmation and its protected-environment guard.
 */
export function DeleteOrSuspendSection(props: SuspendServiceRowProps) {
  const { t } = useTranslations();
  return (
    <Card className="border-destructive/50">
      <CardHeader>
        <CardTitle>{t("services.deleteOrSuspendTitle")}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-6">
        <DeleteServiceRow service={props.service} />
        <SuspendServiceRow {...props} />
      </CardContent>
    </Card>
  );
}
