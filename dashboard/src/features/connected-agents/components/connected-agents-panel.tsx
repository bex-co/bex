import { AlertTriangle, Bot } from "lucide-react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
} from "@/common/components/ui/card";
import { Table, TableBody } from "@/common/components/ui/table";
import {
  PanelCenteredState,
  PanelTableHeader,
  PanelTableFrame,
} from "@/common/components/panel-states";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { useTranslations } from "@/common/hooks/use-translations";
import { useConnectedAgents } from "@/features/connected-agents/hooks/use-connected-agents";
import { ConnectedAgentRow } from "@/features/connected-agents/components/connected-agent-row";
import { connectedAgentsColumns } from "@/features/connected-agents/lib/connected-agents-columns";

/**
 * Settings → Security & Compliance "Connected agents" card (w4/m18): every
 * OAuth2 client the signed-in human has authorized — the revocation surface
 * the m16 remembered-consent flow shipped without. Account-scoped (the
 * subject is whoever's Kratos session this request carries), not
 * workspace-scoped, so it needs no workspace switcher wiring.
 *
 * `#cli-tokens` is where the CLI's logout warning sends a token it could not
 * revoke (`<dashboard>/settings#cli-tokens`, upstream `cmd/logout.go`): the
 * bex CLI's grant is listed and revoked here (w32/054).
 */
export function ConnectedAgentsPanel() {
  const { t } = useTranslations();
  const { agents, loading, error, revoke, revoking } = useConnectedAgents();
  const columns = connectedAgentsColumns(t);

  return (
    <Card id="cli-tokens" className={SECTION_NAVIGATION_TARGET_CLASS}>
      <CardHeader>
        <CardTitle as="h3">{t("connectedAgents.title")}</CardTitle>
        <CardDescription>{t("connectedAgents.description")}</CardDescription>
      </CardHeader>
      <CardContent>
        {error ? (
          <PanelCenteredState
            icon={<AlertTriangle />}
            title={t("connectedAgents.errorTitle")}
            body={t("connectedAgents.errorBody")}
          />
        ) : loading ? (
          <PanelTableFrame columns={columns} />
        ) : agents.length === 0 ? (
          <PanelCenteredState
            icon={<Bot />}
            title={t("connectedAgents.emptyTitle")}
            body={t("connectedAgents.emptyBody")}
          />
        ) : (
          <Table>
            <PanelTableHeader columns={columns} />
            <TableBody>
              {agents.map((agent) => (
                <ConnectedAgentRow
                  key={agent.clientId}
                  agent={agent}
                  onRevoke={revoke}
                  revoking={revoking === agent.clientId}
                />
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}
