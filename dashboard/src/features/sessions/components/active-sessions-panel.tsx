import { AlertTriangle, Loader2, Monitor } from "lucide-react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardAction,
  CardContent,
} from "@/common/components/ui/card";
import { Table, TableBody } from "@/common/components/ui/table";
import { Button } from "@/common/components/ui/button";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import {
  PanelCenteredState,
  PanelTableHeader,
} from "@/common/components/panel-states";
import { focusAfterPress } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { useActiveSessions } from "@/features/sessions/hooks/use-active-sessions";
import { orderSessions } from "@/features/sessions/lib/order-sessions";
import { SessionRow } from "@/features/sessions/components/session-row";
import { ActiveSessionsTableFrame } from "@/features/sessions/components/active-sessions-panel-skeleton";
import { activeSessionsColumns } from "@/features/sessions/lib/active-sessions-columns";

/**
 * Settings → Security & Compliance "Active sessions" card (w4/m18, folded from
 * inbox w4/006): every browser Kratos currently recognizes as this human, plus
 * a one-click "sign out other sessions" — the Kratos-owned counterpart of the
 * OAuth-scoped Connected Agents card. Account-scoped, no workspace wiring.
 */
export function ActiveSessionsPanel() {
  const { t } = useTranslations();
  const {
    sessions,
    loading,
    error,
    revoke,
    revoking,
    signOutOthers,
    signingOutOthers,
  } = useActiveSessions();

  const hasOtherSessions = sessions.some((s) => !s.current);
  const columns = activeSessionsColumns(t);

  async function handleSignOutOthers() {
    // The button stays off with no other session left.
    const focusNext = focusAfterPress();
    if (await signOutOthers()) focusNext();
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle as="h3">{t("activeSessions.title")}</CardTitle>
        <CardDescription>{t("activeSessions.description")}</CardDescription>
        <CardAction>
          <ConfirmDialog
            trigger={
              <Button
                variant="outline"
                size="sm"
                disabled={!hasOtherSessions || signingOutOthers}
              >
                {signingOutOthers ? <Loader2 className="animate-spin" /> : null}
                {t("activeSessions.signOutOthers")}
              </Button>
            }
            title={t("activeSessions.signOutOthersConfirmTitle")}
            description={t("activeSessions.signOutOthersConfirmBody")}
            cancelLabel={t("activeSessions.revokeCancel")}
            confirmLabel={t("activeSessions.signOutOthers")}
            onConfirm={() => void handleSignOutOthers()}
          />
        </CardAction>
      </CardHeader>
      <CardContent>
        {error ? (
          <PanelCenteredState
            icon={<AlertTriangle />}
            title={t("activeSessions.errorTitle")}
            body={t("activeSessions.errorBody")}
          />
        ) : loading ? (
          <ActiveSessionsTableFrame />
        ) : sessions.length === 0 ? (
          <PanelCenteredState
            icon={<Monitor />}
            title={t("activeSessions.emptyTitle")}
            body={t("activeSessions.emptyBody")}
          />
        ) : (
          <Table>
            <PanelTableHeader columns={columns} />
            <TableBody>
              {orderSessions(sessions).map((session) => (
                <SessionRow
                  key={session.id}
                  session={session}
                  onRevoke={revoke}
                  revoking={revoking === session.id}
                />
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}
