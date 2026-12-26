import { useState } from "react";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { useSlackDestination } from "@/features/notifications/hooks/use-slack-destination";
import type { OwnerNotificationSettingsView } from "@/features/notifications/hooks/use-owner-notification-settings";
import { EMAIL_ROW_CLASS } from "@/features/notifications/components/workspace-notifications-card-skeleton";
import { failedWriteKey } from "@/common/lib/graphql-error";

/** The message a Connect Slack callback failure code reads as. */
function resultMessageKey(code: string) {
  switch (code) {
    case "invalid_state":
    case "expired_state":
    case "wrong_user":
      return "notifications.slackErrorRestart";
    case "not_admin":
      return "notifications.slackErrorNotAdmin";
    // The browser's sign-in is missing or no longer one the workspace allows.
    case "login_required":
      return "notifications.slackErrorLoginRequired";
    case "slack_error":
      return "notifications.slackErrorDeclined";
    default:
      return "notifications.slackErrorFailed";
  }
}

interface SlackDestinationRowProps {
  ownerId: string;
  settings: OwnerNotificationSettingsView;
  /** Only an admin connects or disconnects; everyone else reads the state. */
  readOnly: boolean;
  /** What the OAuth callback redirected back with: "connected" or a code. */
  result: string | null;
  onResultSeen: () => void;
}

/**
 * Notification Destination → Slack (w6/m1034), beside the email switch as on
 * Render's page: Connect Slack, or the connected Slack workspace and #channel
 * with Disconnect behind a confirm, or Reconnect when Slack refused a post.
 * The webhook URL is never shown, because bex-api never sends it.
 */
export function SlackDestinationRow({
  ownerId,
  settings,
  readOnly,
  result,
  onResultSeen,
}: SlackDestinationRowProps) {
  const { t } = useTranslations();
  const { connect, disconnect, busy } = useSlackDestination(ownerId);
  const [confirming, setConfirming] = useState(false);
  const [errorKey, setErrorKey] = useState<
    | "notifications.slackConnectFailed"
    | "notifications.slackDisconnectFailed"
    | "common.outcomeUnknown"
    | null
  >(null);

  // A platform without a Slack app has nothing to offer, and a workspace that
  // never connected one has nothing to show.
  if (!settings.slackAvailable && !settings.slackConnected) return null;

  async function handleConnect() {
    setErrorKey(null);
    try {
      await connect();
    } catch (err) {
      setErrorKey(failedWriteKey(err, "notifications.slackConnectFailed"));
    }
  }

  async function handleDisconnect() {
    setErrorKey(null);
    try {
      await disconnect();
      setConfirming(false);
      toast.success(t("notifications.slackDisconnected"));
    } catch (err) {
      setConfirming(false);
      setErrorKey(failedWriteKey(err, "notifications.slackDisconnectFailed"));
    }
  }

  const channel = settings.slackChannelName ?? "";
  const team = settings.slackTeamName ?? "";

  return (
    <div className="space-y-3">
      {result ? (
        <Alert variant={result === "connected" ? "default" : "destructive"}>
          <AlertDescription className="flex flex-wrap items-center gap-3">
            <span>
              {result === "connected"
                ? t("notifications.slackResultConnected")
                : t(resultMessageKey(result))}
            </span>
            <Button size="sm" variant="outline" onClick={onResultSeen}>
              {t("notifications.slackResultDismiss")}
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}
      <div className={EMAIL_ROW_CLASS} data-testid="slack-destination">
        <div className="space-y-0.5">
          <p className="text-sm font-medium">{t("notifications.slackLabel")}</p>
          <p className="text-muted-foreground text-sm">
            {settings.slackConnected
              ? settings.slackBroken
                ? t("notifications.slackBrokenHint", { team, channel })
                : t("notifications.slackConnectedHint", { team, channel })
              : t("notifications.slackHint")}
          </p>
        </div>
        {readOnly ? null : (
          <div className="flex shrink-0 gap-2">
            {!settings.slackConnected || settings.slackBroken ? (
              <Button
                variant="outline"
                size="sm"
                disabled={busy || !settings.slackAvailable}
                onClick={() => void handleConnect()}
              >
                {busy ? <Loader2 className="animate-spin" /> : null}
                {settings.slackConnected
                  ? t("notifications.slackReconnect")
                  : t("notifications.slackConnect")}
              </Button>
            ) : null}
            {settings.slackConnected ? (
              <Button
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() => setConfirming(true)}
              >
                {t("notifications.slackDisconnect")}
              </Button>
            ) : null}
          </div>
        )}
      </div>
      {errorKey ? (
        <Alert variant="destructive">
          <AlertDescription>{t(errorKey)}</AlertDescription>
        </Alert>
      ) : null}
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={t("notifications.slackDisconnectTitle")}
        description={t("notifications.slackDisconnectBody", { channel })}
        cancelLabel={t("notifications.slackDisconnectCancel")}
        confirmLabel={
          <>
            {busy ? <Loader2 className="animate-spin" /> : null}
            {t("notifications.slackDisconnect")}
          </>
        }
        pending={busy}
        closeOnConfirm={false}
        onConfirm={() => void handleDisconnect()}
      />
    </div>
  );
}
