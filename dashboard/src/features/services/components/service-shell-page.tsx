import { ServiceTabDescription } from "@/features/services/components/service-tab-description";
import { Link } from "@tanstack/react-router";
import { KeyRound, SquareTerminal, Terminal } from "lucide-react";
import { ConnectionField } from "@/common/components/connection-field";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { ServiceShellCardsSkeleton } from "@/common/components/route-skeletons";
import { useTranslations } from "@/common/hooks/use-translations";
import { AddSshKeyCta } from "@/features/ssh-keys/components/add-ssh-key-cta";
import { RequiresSshKey } from "@/features/ssh-keys/components/requires-ssh-key";
import { useServer } from "@/features/services/hooks/use-server";
import { sshRemedy } from "@/features/services/lib/ssh-remedy";
import {
  ShellRefusal,
  WebShellPanel,
} from "@/features/services/components/web-shell-panel";
import { ShellSampleTerminal } from "@/features/services/components/shell-sample-terminal";
import { ServiceUpgradeDialog } from "@/features/services/components/service-upgrade-dialog";
import { opensUpgradeDialog } from "@/features/services/lib/free-upgrade";
import { useShellGate } from "@/features/services/hooks/use-shell-gate";
import { useShellInstance } from "@/features/services/hooks/use-shell-instance";
import { shellPath, sshCommand } from "@/features/services/lib/shell-instance";

/**
 * Render's Shell page hosts an in-browser terminal alongside the copy-ready SSH
 * command; bex matches this (w2/m55, docs/ADR035-ssh.md § Browser Web Shell).
 * The terminal streams only over the isolated gateway's authenticated
 * WebSocket, gated by a short-lived can_operate exec ticket — no SSH private key
 * or Kubernetes exec credential ever reaches the browser, and bex-api never
 * gains pods/exec. `sshAddress` presence is the eligibility signal both paths
 * share (paid, non-suspended web/private/worker with the gateway configured).
 * Who may use them is the service's shell decision (w4/726): a caller it
 * refuses, such as a Developer in a protected environment, reads why in the
 * terminal's place and in place of the SSH command, before any connection.
 * A Free service follows Render's order instead (w1/m693): a caller the
 * decision refuses reads why, and anyone else gets Render's upgrade dialog
 * over a sample terminal. bex-api refuses its shell ticket either way.
 * The terminal's box fills the window, and Maximize gives it all of it,
 * kept in `?mode=maximize` (w1/m763).
 */
export function ServiceShellPage({
  serviceId,
  instance: param,
  onInstanceChange,
  maximized = false,
  onMaximizedChange,
}: {
  serviceId: string;
  /** The instance the URL names, by its id's last segment (w1/m691). */
  instance: string | undefined;
  /** Replaces the URL with the one naming this instance, or none. */
  onInstanceChange: (instance: string | undefined) => void;
  /** The URL says `?mode=maximize`. */
  maximized?: boolean;
  /** Replaces the URL with `mode` set or removed. */
  onMaximizedChange?: (maximized: boolean) => void;
}) {
  const { service, loading } = useServer(serviceId, { poll: false });
  const { t } = useTranslations();
  const eligible = Boolean(service?.sshAddress);
  // A Free service opens Render's upgrade dialog over a sample terminal
  // (w1/m693), suspended or not.
  const upgrade = opensUpgradeDialog(service);
  const unavailable = !loading && !eligible;
  // A suspended service says exactly why, and links to that remedy.
  const remedyFor = unavailable && service ? sshRemedy(service) : null;
  const remedy = remedyFor?.action ? remedyFor : null;
  // Render names the permission before the plan, so a Free service asks for
  // the decision too.
  const shell = useShellGate(eligible || upgrade ? serviceId : null);
  // Native SSH is refused by the same rule, so its command gives way to the
  // reason — denied or blocked (a state the verb would refuse); a check still
  // running or unavailable keeps it, as it is only text.
  const sshRefused =
    eligible && (shell.gate.kind === "denied" || shell.gate.kind === "blocked");
  const instance = useShellInstance({
    serviceId,
    param,
    skip: !eligible,
    announce: shell.gate.kind === "ready",
    onParamChange: onInstanceChange,
  });
  const command = service?.sshAddress
    ? sshCommand(service.sshAddress, instance.named)
    : "";

  if (upgrade) {
    const denied = shell.gate.kind === "denied";
    return (
      <div className="space-y-6">
        <ServiceTabDescription>
          {t("services.shellDescription")}
        </ServiceTabDescription>
        {denied ? (
          <ShellRefusal reason={shell.reason} sample />
        ) : (
          <ShellSampleTerminal serviceId={serviceId} />
        )}
        {/* Opens once the decision allows the caller, so a refused one never
            sees it come and go. */}
        {denied || shell.gate.kind === "checking" ? null : (
          <ServiceUpgradeDialog serviceId={serviceId} feature="shell" />
        )}
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <ServiceTabDescription>
        {t("services.shellDescription")}
      </ServiceTabDescription>

      {loading && !service ? (
        <ServiceShellCardsSkeleton maximized={maximized} />
      ) : null}

      {eligible ? (
        // The terminal's box measures what follows it in this card.
        <Card data-shell-card="">
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Terminal className="size-4" />
              {t("services.shellWebTitle")}
            </CardTitle>
            <CardDescription>
              {t("services.shellWebDescription")}
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <WebShellPanel
              serviceId={serviceId}
              instance={instance}
              shell={shell}
              maximized={maximized}
              onMaximizedChange={onMaximizedChange}
            />
            {sshRefused ? null : (
              // The SSH command it points to is refused by the same rule.
              <p className="text-muted-foreground text-sm">
                {t("services.shellSshFallback")}
              </p>
            )}
          </CardContent>
        </Card>
      ) : null}

      {loading && !service ? null : (
        // A message, not a workspace: it keeps a reading measure instead of a
        // card stretched half empty across a wide screen.
        <Card className="max-w-3xl">
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <SquareTerminal className="size-4" />
              {unavailable
                ? t("services.shellUnavailableTitle")
                : t("services.shellConnectionTitle")}
            </CardTitle>
            <CardDescription>
              {remedy
                ? t(remedy.reason)
                : unavailable
                  ? t("services.shellUnavailableBody")
                  : sshRefused
                    ? shell.reason
                    : t("services.shellConnectionDescription")}
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            {command && !sshRefused ? (
              // Gate the copy-ready `ssh` command behind key registration
              // (w2/m66): with no key it fails, so show the add-key CTA instead.
              // The in-browser Web Shell card above is the zero-setup second door
              // (session-auth, no key), so this CTA needs no secondary action.
              <RequiresSshKey
                surface="service-shell"
                fallback={
                  <AddSshKeyCta
                    surface="service-shell"
                    returnTo={shellPath(serviceId, instance.named)}
                  />
                }
              >
                <ConnectionField
                  label={t("services.shellCommand")}
                  value={command}
                  copiedText={t("services.sshCopied")}
                  copyErrorText={t("services.sshCopyError")}
                />
                <p className="text-muted-foreground text-sm">
                  {t("services.shellSessionLifecycle")}
                </p>
              </RequiresSshKey>
            ) : null}

            {remedy?.action ? (
              // The fix for this service is its plan or its suspension, not
              // an SSH key (w4/143).
              <Button asChild variant="outline" size="sm">
                <Link
                  to={
                    remedy.action.path === "plan"
                      ? "/services/$serviceId/compute"
                      : "/services/$serviceId/settings"
                  }
                  params={{ serviceId }}
                  hash={
                    remedy.action.path === "settings" ? "suspend" : undefined
                  }
                >
                  {t(remedy.action.label)}
                </Link>
              </Button>
            ) : (
              <Button asChild variant="outline" size="sm">
                <Link to="/settings" hash="ssh-public-keys">
                  <KeyRound />
                  {t("services.shellManageKeys")}
                </Link>
              </Button>
            )}
          </CardContent>
        </Card>
      )}
    </div>
  );
}
