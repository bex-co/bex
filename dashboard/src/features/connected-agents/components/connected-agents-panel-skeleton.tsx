import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { PanelTableFrame } from "@/common/components/panel-states";
import { ReservedButton } from "@/common/components/reserved-skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { connectedAgentsColumns } from "@/features/connected-agents/lib/connected-agents-columns";

/**
 * ConnectedAgentsPanel's frame before it mounts (w3/067): its static title and
 * description, the "Disconnect all" button's box, then the table frame the
 * panel draws while it loads. An account with no listed agent settles to the
 * shorter empty state, and each agent past the first is a row: both are
 * data-dependent.
 */
export function ConnectedAgentsPanelSkeleton() {
  const { t } = useTranslations();
  return (
    <Card aria-hidden="true" data-testid="connected-agents-panel-skeleton">
      <CardHeader>
        <CardTitle as="h3">{t("connectedAgents.title")}</CardTitle>
        <CardDescription>{t("connectedAgents.description")}</CardDescription>
        <CardAction>
          <ReservedButton variant="outline" size="sm">
            {t("connectedAgents.disconnectAll")}
          </ReservedButton>
        </CardAction>
      </CardHeader>
      <CardContent>
        <PanelTableFrame columns={connectedAgentsColumns(t)} />
      </CardContent>
    </Card>
  );
}
